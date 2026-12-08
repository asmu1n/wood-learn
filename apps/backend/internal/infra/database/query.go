package database

import (
	entsql "entgo.io/ent/dialect/sql"
	"errors"
	"github.com/go-sql-driver/mysql"

	"wood-learn/backend/ent"
)

func SumOrZero(field string) ent.AggregateFunc {
	return func(selector *entsql.Selector) string {
		return "COALESCE(" + entsql.Sum(selector.C(field)) + ", 0)"
	}
}

func IsDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
