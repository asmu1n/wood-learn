package workflow

import (
	"context"
	"errors"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core"
	"github.com/firebase/genkit/go/genkit"

	"wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/port"
)

type generateQuizInput struct {
	Request  quiz.Request `json:"request"`
	Document []string     `json:"document,omitempty"`
}

type Flows struct {
	quiz     *core.Flow[generateQuizInput, *quiz.Quiz, struct{}]
	feedback *core.Flow[FeedbackPromptInput, *quiz.Feedback, struct{}]
	image    ai.Prompt
}

var _ port.QuizAI = (*Flows)(nil)

// NewFlows 注册出题和复盘流程，绑定嵌入的提示词，并按出题请求启用联网检索。
func NewFlows(g *genkit.Genkit, lookup port.WebLookup, webTimeout time.Duration, opts ...ai.PromptExecuteOption) (*Flows, error) {
	registerPromptSchemas(g)
	generate := genkit.LookupDataPrompt[QuizPromptInput, *quiz.QuizContent](g, promptQuiz)
	feedback := genkit.LookupDataPrompt[FeedbackPromptInput, *quiz.Feedback](g, promptFeedback)
	image := genkit.LookupPrompt(g, promptImage)
	if generate == nil || feedback == nil || image == nil {
		return nil, errors.New("required quiz prompts are missing")
	}

	web := registerWebTools(g, lookup, webTimeout)
	f := &Flows{image: image}
	f.quiz = genkit.DefineFlow(g, "generateQuiz", func(ctx context.Context, input generateQuizInput) (*quiz.Quiz, error) {
		request := input.Request
		retrieved := web.collect(ctx, request)
		out, _, err := generate.Execute(ctx, QuizPromptInput{
			Request: quizParameters{
				Topic: request.Topic, QuestionCount: request.QuestionCount, Difficulty: request.Difficulty,
			},
			References: retrieved.references,
			Document:   input.Document,
		}, opts...)
		if err != nil {
			return nil, err
		}
		if out == nil {
			return nil, errors.New("quiz prompt returned no quiz")
		}
		return &quiz.Quiz{QuizContent: *out, Sources: retrieved.sources, WebNotices: retrieved.notices}, nil
	})
	f.feedback = genkit.DefineFlow(g, "generateFeedback", func(ctx context.Context, input FeedbackPromptInput) (*quiz.Feedback, error) {
		out, _, err := feedback.Execute(ctx, input, opts...)
		if err == nil && out == nil {
			return nil, errors.New("feedback prompt returned no feedback")
		}
		return out, err
	})
	return f, nil
}

func (f *Flows) GenerateQuiz(ctx context.Context, request quiz.Request, document []string) (*quiz.Quiz, error) {
	return f.quiz.Run(ctx, generateQuizInput{Request: request, Document: document})
}

func (f *Flows) GenerateFeedback(ctx context.Context, paper quiz.Quiz, score quiz.Score) (*quiz.Feedback, error) {
	return f.feedback.Run(ctx, FeedbackPromptInput{Quiz: paper.QuizContent, Score: score})
}
