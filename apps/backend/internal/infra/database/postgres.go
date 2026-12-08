package database

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"wood-learn/backend/ent"
)

func OpenPostgres(ctx context.Context, dsn string) (*ent.Client, error) {
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("database.dsn has invalid PostgreSQL connection settings")
	}
	if config.Database == "" {
		return nil, fmt.Errorf("database.dsn must specify a database")
	}

	db := stdlib.OpenDB(*config)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))

	if err := db.PingContext(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		client.Close()
		return nil, fmt.Errorf("enable pgvector extension: %w", err)
	}
	if err := client.Schema.Create(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("migrate backend schema: %w", err)
	}
	return client, nil
}
