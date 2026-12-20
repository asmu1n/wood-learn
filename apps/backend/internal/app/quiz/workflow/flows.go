package workflow

import (
	"context"
	"embed"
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
	Topic         string     `json:"topic"`
	QuestionCount int        `json:"questionCount"`
	Difficulty    quiz.Level `json:"difficulty"`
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

type Flows struct {
	quiz           *core.Flow[generateQuizInput, *quiz.Quiz, struct{}]
	feedback       *core.Flow[FeedbackPromptInput, *quiz.Feedback, struct{}]
	imagePrompt    ai.Prompt
	imageGenerator port.ImageGenerator
	storage        port.ImageStore
}

// NewFlows 注册出题和复盘流程，绑定嵌入的提示词，并按出题请求启用联网检索。
func NewFlows(g *genkit.Genkit, websearch port.WebSearch, webTimeout time.Duration, imageGenerator port.ImageGenerator, storage port.ImageStore, opts ...ai.PromptExecuteOption) (*Flows, error) {
	registerPromptSchemas(g)
	generate := genkit.LookupDataPrompt[QuizPromptInput, *quiz.QuizContent](g, promptQuiz)
	feedback := genkit.LookupDataPrompt[FeedbackPromptInput, *quiz.Feedback](g, promptFeedback)
	image := genkit.LookupPrompt(g, promptImage)
	if generate == nil || feedback == nil || image == nil {
		return nil, errors.New("required quiz prompts are missing")
	}
	// 注册联网搜索工具
	web := registerWebTools(g, websearch, webTimeout)
	f := &Flows{imagePrompt: image, imageGenerator: imageGenerator, storage: storage}
	f.quiz = genkit.DefineFlow(g, "generateQuiz", func(ctx context.Context, input generateQuizInput) (*quiz.Quiz, error) {
		request := input.Request
		// 处理联网搜索
		retrieved := web.collect(ctx, request)
		// 将获取的所有信息传递给 LLM 生成问题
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
