package workflow

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"html"

	"github.com/firebase/genkit/go/ai"

	"wood-learn/backend/internal/module/quiz"
)

// GenerateImage 为单道题生成配图并返回私有对象键。
func (f *Flows) GenerateImage(ctx context.Context, taskID string, question quiz.Question) (string, error) {
	subject := boundedSubject(question.KnowledgePoint + "。" + question.Stem)
	prompt, err := f.renderImagePrompt(ctx, subject)
	if err != nil {
		return "", err
	}
	image, err := f.imageGenerator.GenerateImage(ctx, prompt)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(prompt))
	key := fmt.Sprintf("quiz-images/%s/%s-%x", taskID, question.ID, digest[:12])
	return f.storage.PutImage(ctx, key, image)
}

func (f *Flows) renderImagePrompt(ctx context.Context, subject string) (string, error) {
	// Escape marker characters in the subject before Dotprompt parses the message.
	rendered, err := f.imagePrompt.Render(ctx, ImagePromptInput{Subject: html.EscapeString(subject)})
	if err != nil {
		return "", err
	}
	if len(rendered.Messages) != 1 || rendered.Messages[0].Role != ai.RoleUser {
		return "", errors.New("quiz image prompt must render one user message")
	}
	return html.UnescapeString(rendered.Messages[0].Text()), nil
}

func boundedSubject(text string) string {
	remaining := 500
	for idx := range text {
		if remaining == 0 {
			return text[:idx]
		}
		remaining--
	}
	return text
}
