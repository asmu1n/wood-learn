package schema

import (
	"time"

	"wood-learn/backend/internal/module/quiz"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

type QuizTask struct {
	ent.Schema
}

func (QuizTask) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").MaxLen(36).DefaultFunc(uuid.NewString).Immutable(),
		field.JSON("request", quiz.Request{}).Immutable(),
		field.Enum("status").Values("pending", "running", "completed", "failed").Default("pending"),
		field.Int64("lease_until").Default(0),
		field.JSON("quiz", &quiz.Quiz{}).Optional(),
		field.String("error_message").Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (QuizTask) Edges() []ent.Edge {
	return []ent.Edge{edge.To("submissions", QuizSubmission.Type)}
}

func (QuizTask) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status", "lease_until", "created_at")}
}
