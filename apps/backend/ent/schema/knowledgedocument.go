package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

type KnowledgeDocument struct {
	ent.Schema
}

func (KnowledgeDocument) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").MaxLen(36).DefaultFunc(uuid.NewString).Immutable(),
		field.String("owner_id").MaxLen(36).Immutable(),
		field.String("file_name").MaxLen(255).Immutable(),
		field.Enum("file_type").Values("txt", "md", "docx", "pdf").Immutable(),
		field.Int("size").Positive().Immutable(),
		field.Enum("status").Values("pending", "processing", "ready", "failed").Default("pending"),
		field.Bytes("payload").Optional().Sensitive(),
		field.JSON("chunks", []string{}).Optional().Sensitive(),
		field.Int("chunk_count").Default(0).NonNegative(),
		field.Int64("lease_until").Default(0),
		field.String("error_message").Default(""),
		field.String("published_index_run_id").MaxLen(36).Default(""),
		field.String("embedding_run_id").MaxLen(36).Default(""),
		field.String("embedding_fingerprint").MaxLen(64).Default(""),
		field.Enum("embedding_status").Values("pending", "processing", "ready", "failed").Default("pending"),
		field.Int64("embedding_lease_until").Default(0),
		field.Int("embedding_failures").Default(0).NonNegative(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (KnowledgeDocument) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("embeddings", DocumentEmbedding.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.From("owner", User.Type).Ref("documents").Field("owner_id").Unique().Required().Immutable(),
	}
}

func (KnowledgeDocument) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("owner_id", "created_at", "id"),
		index.Fields("status", "lease_until", "created_at"),
		index.Fields("status", "embedding_fingerprint", "embedding_status", "embedding_lease_until"),
	}
}
