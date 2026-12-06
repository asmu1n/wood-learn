package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type ImageGrant struct {
	ent.Schema
}

func (ImageGrant) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").MaxLen(36).Immutable(),
		field.String("owner_id").MaxLen(36).Immutable(),
		field.String("quota_day").MaxLen(10).Immutable(),
		field.Int("granted").Positive().Immutable(),
	}
}

func (ImageGrant) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).Ref("image_grants").Field("owner_id").Unique().Required().Immutable(),
	}
}

func (ImageGrant) Indexes() []ent.Index {
	return []ent.Index{index.Fields("owner_id", "quota_day")}
}
