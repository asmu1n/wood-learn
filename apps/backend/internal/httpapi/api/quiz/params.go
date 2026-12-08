package quiz

import (
	"strings"

	"github.com/labstack/echo/v5"

	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/pkg/response"
)

type createTaskParams struct {
	Topic          string   `json:"topic"`
	QuestionCount  int      `json:"questionCount"`
	Difficulty     string   `json:"difficulty"`
	WebSearch      bool     `json:"webSearch"`
	SourceURLs     []string `json:"sourceUrls"`
	DocumentID     string   `json:"documentId"`
	GenerateImages bool     `json:"generateImages"`
}

func (p createTaskParams) request() domain.Request {
	return domain.Request(p)
}

type taskPathParams struct {
	TaskID string `param:"taskId" validate:"uuid_text"`
}

type quizPathParams struct {
	QuizID string `param:"quizId" validate:"uuid_text"`
}

type imagePathParams struct {
	QuizID     string `param:"quizId" validate:"uuid_text"`
	QuestionID string `param:"questionId"`
}

type submissionPathParams struct {
	SubmissionID string `param:"submissionId" validate:"uuid_text"`
}

type submitParams struct {
	Answers []answerParams `json:"answers"`
}

type answerParams struct {
	QuestionID        string   `json:"questionId"`
	SelectedOptionIDs []string `json:"selectedOptionIds"`
	DurationMS        *int64   `json:"durationMs"`
}

func (p submitParams) answers() []domain.Answer {
	if p.Answers == nil {
		return nil
	}
	answers := make([]domain.Answer, len(p.Answers))
	for i, answer := range p.Answers {
		answers[i] = domain.Answer(answer)
	}
	return answers
}

type submitHeaders struct {
	IdempotencyKey string `header:"Idempotency-Key" validate:"uuid_text,ne=00000000-0000-0000-0000-000000000000"`
}

func bindSubmissionKey(c *echo.Context) (string, error) {
	var headers submitHeaders
	if err := echo.BindHeaders(c, &headers); err != nil {
		return "", err
	}
	if err := c.Validate(&headers); err != nil {
		return "", response.NewBizErrorWithDetail(response.ParamsError, "Idempotency-Key 必须是非零 UUID")
	}
	return strings.ToLower(headers.IdempotencyKey), nil
}

type historyQueryParams struct {
	Page     string `query:"page"`
	PageSize string `query:"pageSize"`
}
