package schema

import (
	"fmt"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"

	"wood-learn/backend/internal/module/knowledge"
)

type DocumentEmbedding struct {
	ent.Schema
}

func (DocumentEmbedding) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "document_chunk_vectors"}}
}

func (DocumentEmbedding) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		field.String("owner_id").MaxLen(36).Immutable(),
		field.String("index_run_id").MaxLen(36).Immutable(),
		field.JSON("metadata", map[string]any{}).Sensitive(),
		field.String("document_id").MaxLen(36).Immutable(),
		field.String("fingerprint").MaxLen(64).Immutable(),
		field.Int("position").NonNegative().Immutable(),
		field.Text("content").NotEmpty().Immutable().Sensitive(),
		field.Other("embedding", pgvector.Vector{}).
			SchemaType(map[string]string{dialect.Postgres: fmt.Sprintf("vector(%d)", knowledge.EmbeddingDimensions)}).
			Immutable().Sensitive(),
	}
}

func (DocumentEmbedding) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("document", KnowledgeDocument.Type).Ref("embeddings").Field("document_id").Unique().Required().Immutable(),
	}
}

func (DocumentEmbedding) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("document_id", "index_run_id", "position").Unique(),
	}
}
