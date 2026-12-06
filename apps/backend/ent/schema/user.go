package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

type User struct {
	ent.Schema
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").MaxLen(36).DefaultFunc(uuid.NewString).Immutable(),
		field.String("wechat_subject").MaxLen(64).NotEmpty().Immutable(),
		field.String("nickname").MaxLen(400).Default(""),
		field.String("avatar_url").MaxLen(500).Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("sessions", UserSession.Type),
		edge.To("documents", KnowledgeDocument.Type),
		edge.To("image_grants", ImageGrant.Type),
		edge.To("quiz_tasks", QuizTask.Type),
		edge.To("quiz_submissions", QuizSubmission.Type),
	}
}

func (User) Indexes() []ent.Index {
	return []ent.Index{index.Fields("wechat_subject").Unique()}
}
