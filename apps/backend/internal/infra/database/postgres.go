package database

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"wood-learn/backend/ent"
)

type Postgres struct {
	Client *ent.Client
	Pool   *pgxpool.Pool
}

func (p *Postgres) Close() {
	defer p.Pool.Close()
	_ = p.Client.Close()
}

func OpenPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("database.dsn has invalid PostgreSQL connection settings")
	}
	if config.ConnConfig.Database == "" {
		return nil, fmt.Errorf("database.dsn must specify a database")
	}

	// 多客户端共享数据库连接池，统一限制物理连接数。
	config.MaxConns = 10
	config.MaxConnLifetime = 3 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("initialize PostgreSQL pool: %w", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	postgres := &Postgres{Client: client, Pool: pool}

	if err := db.PingContext(ctx); err != nil {
		postgres.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		postgres.Close()
		return nil, fmt.Errorf("enable pgvector extension: %w", err)
	}
	if err := client.Schema.Create(ctx); err != nil {
		postgres.Close()
		return nil, fmt.Errorf("migrate backend schema: %w", err)
	}
	return postgres, nil
}
