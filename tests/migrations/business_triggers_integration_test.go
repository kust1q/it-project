package migrations_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

type triggerFixture struct {
	t    *testing.T
	conn *sqlx.Conn
}

func (f triggerFixture) exec(query string) {
	f.t.Helper()
	if _, err := f.conn.ExecContext(f.t.Context(), query); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
}

func (f triggerFixture) check(query string) {
	f.t.Helper()
	var ok bool
	if err := f.conn.GetContext(f.t.Context(), &ok, query); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	if !ok {
		f.t.Fatalf("expected true: %s", query)
	}
}

func newTriggerFixture(t *testing.T) triggerFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sqlx.ConnectContext(t.Context(), "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	conn, err := db.Connx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := triggerFixture{t, conn}
	schema := fmt.Sprintf("business_triggers_%d", time.Now().UnixNano())
	f.exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		if _, err := db.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	f.exec("SET search_path TO " + schema)
	for _, pair := range migrationPairs(t) {
		if pair.version > 22 {
			break
		}
		data, err := os.ReadFile(pair.up)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(t.Context(), string(data)); err != nil {
			t.Fatalf("%s: %v", pair.up, err)
		}
	}
	f.exec(`
INSERT INTO categories(name) VALUES ('Menu');
INSERT INTO dishes(category_id, name, portion_weight, price)
VALUES (1, 'First', 200, 100), (1, 'Second', 200, 150);`)
	return f
}

func TestClearUnavailableDishOfDay(t *testing.T) {
	f := newTriggerFixture(t)
	const selected = `SELECT EXISTS (SELECT FROM dish_of_day WHERE dish_id = 1)`
	const empty = `SELECT NOT EXISTS (SELECT FROM dish_of_day)`
	f.exec(`INSERT INTO dish_of_day(dish_id) VALUES (1)`)
	f.exec(`UPDATE dishes SET is_archived = true WHERE id = 2`)
	f.check(selected)
	f.exec(`UPDATE dishes SET stopped_until = now() - interval '1 day' WHERE id = 1`)
	f.check(selected)

	f.exec("BEGIN")
	f.exec(`UPDATE dishes SET is_archived = true WHERE id = 1`)
	f.check(empty)
	f.exec("ROLLBACK")
	f.check(selected)
	f.exec(`UPDATE dishes SET stopped_until = now() + interval '1 day' WHERE id = 1`)
	f.check(empty)
}

func TestDisableEmptyPromotion(t *testing.T) {
	f := newTriggerFixture(t)
	f.exec(`
INSERT INTO promotions(name, discount_percent, starts_at, ends_at, is_enabled, applies_to_all)
VALUES ('Selected', 10, now(), now() + interval '1 day', true, false),
       ('Menu', 10, now(), now() + interval '1 day', true, true),
       ('Multiple', 10, now(), now() + interval '1 day', true, false);
INSERT INTO promotion_dishes(promotion_id, dish_id) VALUES (1,1), (2,1), (3,1), (3,2);`)
	const enabled = `SELECT is_enabled FROM promotions WHERE id = 1`
	const disabled = `SELECT NOT is_enabled FROM promotions WHERE id = 1`
	const remove = `DELETE FROM promotion_dishes WHERE promotion_id = 1`
	const noUpdates = `SELECT NOT EXISTS (
    SELECT FROM audit_log WHERE entity_type = 'promotions' AND upper(operation::text) = 'UPDATE')`

	f.exec(`DELETE FROM promotion_dishes WHERE promotion_id IN (2,3) AND dish_id = 1`)
	f.check(`SELECT count(*) = 2 FROM promotions WHERE id IN (2,3) AND is_enabled`)

	// Replacing the entire selection must not disable the promotion.
	f.exec("BEGIN")
	f.exec(remove)
	f.check(enabled)
	f.exec(`INSERT INTO promotion_dishes(promotion_id, dish_id) VALUES (1,2)`)
	f.exec("COMMIT")
	f.check(enabled)
	f.check(noUpdates)

	// Force the deferred trigger to run before rolling back its effects.
	f.exec("BEGIN")
	f.exec(remove)
	f.check(enabled)
	f.exec("SET CONSTRAINTS trg_disable_empty_promotion IMMEDIATE")
	f.check(disabled)
	f.exec("ROLLBACK")
	f.check(enabled)
	f.check(`SELECT EXISTS (SELECT FROM promotion_dishes WHERE promotion_id = 1 AND dish_id = 2)`)
	f.check(noUpdates)

	f.exec("BEGIN")
	f.exec(remove)
	f.exec("COMMIT")
	f.check(disabled)
	f.check(`SELECT count(*) = 1 FROM audit_log
WHERE entity_type = 'promotions' AND upper(operation::text) = 'UPDATE' AND entity_id = 1`)

	f.exec(`DELETE FROM dishes WHERE id = 2`)
	f.check(`SELECT NOT is_enabled FROM promotions WHERE id = 3`)
}
