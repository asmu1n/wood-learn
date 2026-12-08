package workflow

import (
	"context"
	"embed"
	"errors"
	"html"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"

	"wood-learn/backend/internal/module/quiz"
)

const (
	promptQuiz     = "quiz-generate"
	promptFeedback = "quiz-feedback"
	promptImage    = "quiz-image"
)

//go:embed prompts/*.prompt
var PromptFS embed.FS

type QuizPromptInput struct {
	Request    quizParameters `json:"request"`
	References []reference    `json:"references,omitempty"`
	Document   []string       `json:"document,omitempty"`
}

type quizParameters struct {
	Topic         string `json:"topic"`
	QuestionCount int    `json:"questionCount"`
	Difficulty    string `json:"difficulty"`
}

type FeedbackPromptInput struct {
	Quiz  quiz.QuizContent `json:"quiz"`
	Score quiz.Score       `json:"score"`
}

type ImagePromptInput struct {
	Subject string `json:"subject"`
}

func registerPromptSchemas(g *genkit.Genkit) {
	genkit.DefineSchemasFor(g, QuizPromptInput{}, FeedbackPromptInput{}, ImagePromptInput{}, quiz.QuizContent{}, quiz.Feedback{})
}

func (f *Flows) RenderImagePrompt(ctx context.Context, subject string) (string, error) {
	// Escape marker characters in the subject before Dotprompt parses the message.
	rendered, err := f.image.Render(ctx, ImagePromptInput{Subject: html.EscapeString(subject)})
	if err != nil {
		return "", err
	}
	if len(rendered.Messages) != 1 || rendered.Messages[0].Role != ai.RoleUser {
		return "", errors.New("quiz image prompt must render one user message")
	}
	return html.UnescapeString(rendered.Messages[0].Text()), nil
}
