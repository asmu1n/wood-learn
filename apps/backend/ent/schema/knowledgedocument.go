package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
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
		// 旧文档仍可能保存为 pdf，新上传的格式由应用层校验。
		field.Enum("file_type").Values("txt", "md", "docx", "pdf").Immutable(),
		field.Int("size").Positive().Immutable(),
		field.Enum("status").Values("pending", "ready").Default("pending"),
		field.JSON("chunks", []string{}).Immutable().Sensitive(),
		field.Int("chunk_count").Positive().Immutable(),
		field.Int64("lease_until").Default(0),
		field.String("error_message").Default(""),
		field.String("index_run_id").MaxLen(36).Default(""),
		field.String("embedding_fingerprint").MaxLen(64).Default(""),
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
	}
}

func (KnowledgeDocument) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Checks(map[string]string{
		"knowledge_document_status": "status = 'pending' OR (status = 'ready' AND index_run_id <> '')",
		"knowledge_document_chunks": "chunk_count > 0 AND jsonb_array_length(chunks) = chunk_count",
	})}
}
