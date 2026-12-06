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

type QuizSubmission struct {
	ent.Schema
}

func (QuizSubmission) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").MaxLen(36).DefaultFunc(uuid.NewString).Immutable(),
		field.String("owner_id").MaxLen(36).Optional().Immutable(),
		field.String("idempotency_key").MaxLen(36).Optional().Immutable(),
		field.Int("experience_gained").NonNegative().Default(0).Immutable(),
		field.Int("correct_count").NonNegative().Default(0).Immutable(),
		field.Int("question_count").NonNegative().Default(0).Immutable(),
		field.String("quiz_id").MaxLen(36).Immutable(),
		field.Enum("status").Values("pending", "running", "completed", "failed").Default("pending"),
		field.Int64("lease_until").Default(0),
		field.JSON("score", quiz.Score{}).Immutable(),
		field.JSON("feedback", &quiz.Feedback{}).Optional(),
		field.String("error_message").Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (QuizSubmission) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).Ref("quiz_submissions").Field("owner_id").Unique().Immutable(),
		edge.From("quiz", QuizTask.Type).Ref("submissions").Field("quiz_id").Unique().Required().Immutable(),
	}
}

func (QuizSubmission) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status", "lease_until", "created_at"),
		index.Fields("owner_id", "idempotency_key").Unique(),
		index.Fields("owner_id", "created_at", "id"),
	}
}
