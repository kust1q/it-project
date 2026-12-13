package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"project/internal/repository/postgres"
)

func seedDatabaseURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("SEED_DATABASE_URL"))
	if raw == "" {
		return "", errors.New("SEED_DATABASE_URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		u.Hostname() == "" || strings.TrimSpace(strings.TrimPrefix(u.Path, "/")) == "" || u.Fragment != "" {
		return "", errors.New("SEED_DATABASE_URL must specify a PostgreSQL host and database")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", errors.New("invalid SEED_DATABASE_URL parameters")
	}
	for key := range query {
		switch strings.ToLower(key) {
		case "host", "hostaddr", "port", "dbname", "service":
			return "", errors.New("specify the host, port and database only in the URL authority and path")
		}
	}
	return raw, nil
}

func openSeedRepository(ctx context.Context) (*postgres.PostgresRepository, error) {
	dsn, err := seedDatabaseURL()
	if err != nil {
		return nil, err
	}
	timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	db, err := sqlx.ConnectContext(timeout, "postgres", dsn)
	if err != nil {
		return nil, errors.New("could not connect to PostgreSQL using SEED_DATABASE_URL; check address, credentials and TLS settings")
	}
	repo := postgres.NewRepository(db)
	if err := repo.CheckSeedTarget(timeout); err != nil {
		_ = repo.Close()
		return nil, err
	}
	return repo, nil
}
