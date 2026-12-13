package migrations_test

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

const migrationDir = "../../internal/migrations"

type migrationPair struct {
	version  uint64
	up, down string
}

func migrationPairs(t *testing.T) []migrationPair {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(migrationDir, "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	var pairs []migrationPair
	seen := map[uint64]bool{}
	for _, path := range files {
		name := filepath.Base(path)
		if !strings.HasSuffix(name, ".up.sql") && !strings.HasSuffix(name, ".down.sql") {
			continue
		}
		base := strings.TrimSuffix(strings.TrimSuffix(name, ".up.sql"), ".down.sql")
		up, down := filepath.Join(migrationDir, base+".up.sql"), filepath.Join(migrationDir, base+".down.sql")
		if _, err := os.Stat(up); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(down); err != nil {
			t.Fatal(err)
		}
		if path != up {
			continue
		}
		prefix, desc, ok := strings.Cut(base, "_")
		v, err := strconv.ParseUint(prefix, 10, 64)
		if !ok || desc == "" || err != nil || seen[v] {
			t.Fatalf("invalid or duplicate migration version: %s", name)
		}
		seen[v] = true
		pairs = append(pairs, migrationPair{v, up, down})
	}
	if len(pairs) == 0 {
		t.Fatal("no SQL migrations")
	}
	slices.SortFunc(pairs, func(a, b migrationPair) int {
		return cmp.Compare(a.version, b.version)
	})
	return pairs
}

func TestMigrationRoundTrip(t *testing.T) {
	pairs := migrationPairs(t)
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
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
	schema := fmt.Sprintf("roundtrip_%d", time.Now().UnixNano())
	if _, err := conn.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = conn.ExecContext(cleanup, "ROLLBACK")
		if _, err := db.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()
	if _, err := conn.ExecContext(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	var current string
	if err := conn.GetContext(ctx, &current, "SELECT current_schema()"); err != nil || current != schema {
		t.Fatalf("schema %q: %v", current, err)
	}
	apply := func(file string) {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		t.Log(file)
	}
	inventory := func() []string {
		t.Helper()
		var objects []string
		err := conn.SelectContext(ctx, &objects, `
 WITH rel AS (SELECT oid,relkind,relname FROM pg_class WHERE relnamespace=current_schema()::regnamespace)
 SELECT concat(relkind,':',relname) AS item FROM rel
 UNION ALL SELECT concat('column:',relname,'.',attname,':',format_type(atttypid,atttypmod),':',attnotnull)
 FROM rel JOIN pg_attribute ON attrelid=rel.oid WHERE attnum>0 AND NOT attisdropped AND relkind='r'
 UNION ALL SELECT concat('constraint:',relname,'.',conname) FROM rel JOIN pg_constraint ON conrelid=rel.oid
 UNION ALL SELECT concat('trigger:',relname,'.',tgname) FROM rel JOIN pg_trigger ON tgrelid=rel.oid WHERE NOT tgisinternal
 UNION ALL SELECT concat('routine:',oid::regprocedure) FROM pg_proc WHERE pronamespace=current_schema()::regnamespace
 UNION ALL SELECT concat('type:',typname) FROM pg_type WHERE typnamespace=current_schema()::regnamespace
 ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		return objects
	}
	check := func(file string, want []string) {
		t.Helper()
		got := inventory()
		if !slices.Equal(got, want) {
			for _, v := range got {
				if !slices.Contains(want, v) {
					t.Errorf("%s: unexpected %s", file, v)
				}
			}
			for _, v := range want {
				if !slices.Contains(got, v) {
					t.Errorf("%s: missing %s", file, v)
				}
			}
			t.Fatalf("%s: inventory mismatch (%d vs %d)", file, len(got), len(want))
		}
	}
	snapshots := [][]string{inventory()}
	if len(snapshots[0]) != 0 {
		t.Fatal("new schema not empty")
	}
	for _, p := range pairs {
		apply(p.up)
		snapshots = append(snapshots, inventory())
	}
	for i := len(pairs) - 1; i >= 0; i-- {
		p := pairs[i]
		apply(p.down)
		check(p.down, snapshots[i])
		if p.version == 10 {
			var valid bool
			if err := conn.GetContext(ctx, &valid, `SELECT convalidated FROM pg_constraint WHERE conrelid='dish_views'::regclass AND conname='dish_views_dish_id_fkey'`); err != nil || valid {
				t.Fatalf("expected NOT VALID after 010.down: %v", err)
			}
		}
	}
	for i, p := range pairs {
		apply(p.up)
		check(p.up, snapshots[i+1])
	}
	t.Logf("%d up, %d down, %d up, %d final catalog entries", len(pairs), len(pairs), len(pairs), len(snapshots[len(pairs)]))
}
