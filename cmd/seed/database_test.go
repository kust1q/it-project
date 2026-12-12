package main

import (
	"strings"
	"testing"
)

func TestSeedDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/application")
	t.Setenv("TEST_DATABASE_URL", "postgres://localhost/tests")
	for _, value := range []string{
		"", "  ", "postgres://localhost", "postgres:///seed",
		"http://localhost/seed", "postgres://localhost/seed?dbname=application",
		"postgres://user:secret%xx@localhost/seed",
	} {
		t.Setenv("SEED_DATABASE_URL", value)
		got, err := seedDatabaseURL()
		if err == nil || got != "" {
			t.Fatal("accepted missing or malformed seed URL")
		}
		if strings.Contains(err.Error(), "secret") {
			t.Fatal("error contains credentials")
		}
	}
	for _, value := range []string{
		"postgres://localhost:5432/demo?sslmode=disable",
		"postgresql://localhost/benchmark?search_path=seed_test",
	} {
		t.Setenv("SEED_DATABASE_URL", value)
		if got, err := seedDatabaseURL(); err != nil || got != value {
			t.Fatalf("valid URL rejected: %v", err)
		}
	}
}
