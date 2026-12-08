package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-sql-driver/mysql"

	"wood-learn/backend/ent"
)

func OpenMySQL(ctx context.Context, dsn string) (*ent.Client, error) {
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("database.dsn has invalid MySQL DSN syntax")
	}
	if config.DBName == "" {
		return nil, fmt.Errorf("database.dsn must specify a database")
	}
	config.ParseTime = true
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, fmt.Errorf("database.dsn has invalid MySQL connection options")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.MySQL, db)))

	if err := db.PingContext(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("connect to MySQL: %w", err)
	}
	if err := client.Schema.Create(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("migrate backend schema: %w", err)
	}
	return client, nil
}
