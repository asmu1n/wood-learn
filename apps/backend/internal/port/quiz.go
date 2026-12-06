package port

import (
	"context"

	"wood-learn/backend/internal/module/quiz"
)

type QuizAI interface {
	GenerateQuiz(context.Context, quiz.Request, []string) (*quiz.Quiz, error)
	GenerateFeedback(context.Context, quiz.Quiz, quiz.Score) (*quiz.Feedback, error)
}
