package schema

import (
	"fmt"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/pgvector/pgvector-go"

	"wood-learn/backend/internal/module/knowledge"
)

type DocumentEmbedding struct {
	ent.Schema
}

func (DocumentEmbedding) Fields() []ent.Field {
	return []ent.Field{
		field.String("document_id").MaxLen(36).Immutable(),
		field.String("fingerprint").MaxLen(64).Immutable(),
		field.Int("position").NonNegative().Immutable(),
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
		index.Fields("document_id", "fingerprint", "position").Unique(),
	}
}
