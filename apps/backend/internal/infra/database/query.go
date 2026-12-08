package database

import (
	entsql "entgo.io/ent/dialect/sql"

	"wood-learn/backend/ent"
)

func SumOrZero(field string) ent.AggregateFunc {
	return func(selector *entsql.Selector) string {
		return "COALESCE(" + entsql.Sum(selector.C(field)) + ", 0)"
	}
}
