package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

func TestRestaurantContactsMigration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Connx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	exec := func(query string) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	check := func(label, query string) {
		t.Helper()
		var ok bool
		if err := conn.GetContext(ctx, &ok, query); err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", label, ok, err)
		}
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(migrationDir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	schema := fmt.Sprintf("contacts_test_%d", time.Now().UnixNano())
	exec("CREATE SCHEMA " + schema)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = conn.ExecContext(cleanup, "ROLLBACK")
		if _, err := conn.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()
	exec("SET search_path TO " + schema)
	check("isolated schema", "SELECT current_schema()='"+schema+"'")
	up := read("002_restaurant_contacts.up.sql")
	down := read("002_restaurant_contacts.down.sql")
	exec(read("001_initial.up.sql"))
	exec(`
 INSERT INTO restaurant(name,address,phone,email) VALUES
 ('Both','A','+70000000001','a@example.test'),
 ('Phone','B','  +70000000002  ',NULL),
 ('Email','C',NULL,'c@example.test'),
 ('Missing','D',NULL,NULL),
 ('Empty','E','',''),
 ('Spaces','F','   ','  ');
 CREATE TEMP TABLE expected_restaurants AS
 SELECT id,name,description,address,opening_hours,
 CASE WHEN name IN ('Both','Phone') THEN phone END AS phone,
 CASE WHEN name IN ('Both','Email') THEN email END AS email
 FROM restaurant;`)

	const noLegacyColumns = `SELECT NOT EXISTS (
 SELECT FROM pg_attribute WHERE attrelid='restaurant'::regclass
 AND attname IN ('phone','email') AND NOT attisdropped)`
	checkUp := func() {
		t.Helper()
		check("legacy columns removed", noLegacyColumns)
		check("restaurant data preserved", `SELECT
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM restaurant r)=
 (SELECT jsonb_agg(to_jsonb(e)-'phone'-'email' ORDER BY id) FROM expected_restaurants e)`)
		check("contact owners, types, values and multiplicity", `
 WITH expected AS (
 SELECT id AS restaurant_id,'phone' AS type,phone AS value FROM expected_restaurants WHERE phone IS NOT NULL
 UNION ALL
 SELECT id,'email',email FROM expected_restaurants WHERE email IS NOT NULL
 ), actual AS (SELECT restaurant_id,type,value FROM restaurant_contacts)
 SELECT (SELECT count(*) FROM actual)=4
 AND NOT EXISTS (SELECT * FROM expected EXCEPT ALL SELECT * FROM actual)
 AND NOT EXISTS (SELECT * FROM actual EXCEPT ALL SELECT * FROM expected)`)
	}
	exec(up)
	checkUp()
	t.Log("002.up: 6 existing restaurants, 4 contacts")

	snapshot := func() string {
		t.Helper()
		var value string
		if err := conn.GetContext(ctx, &value, `SELECT jsonb_build_array(
 (SELECT jsonb_agg(r ORDER BY id) FROM restaurant r),
 (SELECT jsonb_agg(c ORDER BY id) FROM restaurant_contacts c))::text`); err != nil {
			t.Fatal(err)
		}
		return value
	}
	reject := func(kind, value, reason string) {
		t.Helper()
		var id int64
		if err := conn.GetContext(ctx, &id, `INSERT INTO restaurant_contacts(restaurant_id,type,value)
 SELECT id,$1,$2 FROM restaurant WHERE name='Both' RETURNING id`, kind, value); err != nil {
			t.Fatal(err)
		}
		before := snapshot()
		_, err := conn.ExecContext(ctx, down)
		var pgErr *pq.Error
		if !errors.As(err, &pgErr) || pgErr.Code != "P0001" || pgErr.Message != "cannot roll back: "+reason {
			t.Fatalf("unexpected rollback result for %s: %v", kind, err)
		}
		exec("ROLLBACK")
		check("legacy columns still absent", noLegacyColumns)
		if snapshot() != before {
			t.Fatalf("failed rollback changed data for %s", kind)
		}
		if _, err := conn.ExecContext(ctx, "DELETE FROM restaurant_contacts WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
		checkUp()
		t.Logf("002.down refused safely: %s", reason)
	}
	reject("phone", "+70000000003", "multiple contacts of the same type for a restaurant")
	reject("email", "second@example.test", "multiple contacts of the same type for a restaurant")
	reject("website", "https://example.test", "unsupported restaurant contact type")
	exec(down)
	check("contacts table removed", `SELECT to_regclass('restaurant_contacts') IS NULL`)
	check("legacy values restored", `SELECT
 (SELECT jsonb_agg(r ORDER BY id) FROM restaurant r)=
 (SELECT jsonb_agg(e ORDER BY id) FROM expected_restaurants e)`)
	exec(up)
	checkUp()
	t.Log("002.down and repeat 002.up: restored values and no duplicate contacts")
}
