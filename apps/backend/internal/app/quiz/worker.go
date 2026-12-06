package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/port"
)

type Worker struct {
	repo    domain.Repository
	model   port.QuizAI
	timeout time.Duration
	log     *slog.Logger
}

func NewWorker(repo domain.Repository, model port.QuizAI, timeout time.Duration, log *slog.Logger) *Worker {
	return &Worker{repo: repo, model: model, timeout: timeout, log: log}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for ctx.Err() == nil {
		taskProcessed, err := w.processTask(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.Error("process quiz task", "error", err)
		}
		reportProcessed, err := w.processReport(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.Error("process quiz report", "error", err)
		}
		if taskProcessed || reportProcessed {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) processTask(ctx context.Context) (bool, error) {
	task, err := w.repo.ClaimTask(ctx, w.timeout+30*time.Second)
	if err != nil || task == nil {
		return false, err
	}
	modelCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	generated, err := w.model.GenerateQuiz(modelCtx, task.Request)
	if err == nil {
		err = modelCtx.Err()
	}
	if err == nil {
		err = validateQuiz(generated, task.Request)
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	task.Status = domain.Completed
	task.Quiz = generated
	if err != nil {
		task.Status = domain.Failed
		task.Quiz = nil
		task.Error = modelError(err, modelCtx.Err(), "出题失败")
		w.log.Warn("quiz generation failed", "task_id", task.ID, "reason", task.Error)
	}
	err = w.repo.FinishTask(ctx, *task)
	return err == nil, err
}

func (w *Worker) processReport(ctx context.Context) (bool, error) {
	submission, err := w.repo.ClaimSubmission(ctx, w.timeout+30*time.Second)
	if err != nil || submission == nil {
		return false, err
	}
	task, err := w.repo.Task(ctx, submission.QuizID)
	if err != nil {
		return false, err
	}
	if task == nil || task.Quiz == nil {
		return false, fmt.Errorf("quiz %s is missing for submission %s", submission.QuizID, submission.ID)
	}

	modelCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	feedback, err := w.model.GenerateFeedback(modelCtx, *task.Quiz, submission.Score)
	if err == nil {
		err = modelCtx.Err()
	}
	if err == nil && !validFeedback(feedback) {
		err = errors.New("model returned incomplete feedback")
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	submission.Status = domain.Completed
	submission.Feedback = feedback
	if err != nil {
		submission.Status = domain.Failed
		submission.Feedback = nil
		submission.Error = modelError(err, modelCtx.Err(), "复盘生成失败")
		w.log.Warn("report generation failed", "submission_id", submission.ID, "reason", submission.Error)
	}
	err = w.repo.FinishSubmission(ctx, *submission)
	return err == nil, err
}

func modelError(err, ctxErr error, message string) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctxErr, context.DeadlineExceeded) {
		return message + "，模型响应超时"
	}
	return message + "，请稍后重试"
}

func validFeedback(feedback *domain.Feedback) bool {
	if feedback == nil || blank(feedback.Summary) || len(feedback.Recommendations) == 0 {
		return false
	}
	for _, recommendation := range feedback.Recommendations {
		if blank(recommendation) {
			return false
		}
	}
	return true
}

func validateQuiz(generated *domain.Quiz, request domain.Request) error {
	if generated == nil || blank(generated.Title) || blank(generated.Summary) || len(generated.Questions) != request.QuestionCount {
		return errors.New("model returned an incomplete quiz or wrong question count")
	}
	for i := range generated.Questions {
		question := &generated.Questions[i]
		if err := validateQuestion(*question, request.Difficulty); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
		question.ID = fmt.Sprintf("q%d", i+1)
	}
	return nil
}

func validateQuestion(question domain.GradedQuestion, difficulty string) error {
	if blank(question.Stem) || blank(question.Explanation) || blank(question.KnowledgePoint) ||
		!validDifficulty(question.Difficulty) || difficulty != "mixed" && question.Difficulty != difficulty {
		return errors.New("missing or invalid question details")
	}
	answerCount := len(question.CorrectOptionIDs)
	switch question.Type {
	case "single":
		if len(question.Options) != 4 || answerCount != 1 {
			return errors.New("single answer questions require four options and one correct answer")
		}
	case "multiple":
		if len(question.Options) != 4 || answerCount < 2 || answerCount >= len(question.Options) {
			return errors.New("multiple answer questions require four options and two or three correct answers")
		}
	case "judge":
		if len(question.Options) != 2 || answerCount != 1 {
			return errors.New("true/false questions require two options and one correct answer")
		}
	default:
		return errors.New("unknown question type")
	}
	options := make(map[string]bool, len(question.Options))
	for _, option := range question.Options {
		if blank(option.ID) || blank(option.Text) || options[option.ID] {
			return errors.New("empty or duplicate option")
		}
		options[option.ID] = true
	}
	for _, answer := range question.CorrectOptionIDs {
		if !options[answer] {
			return errors.New("correct answer references an unknown or duplicate option")
		}
		delete(options, answer)
	}
	return nil
}

func blank(value string) bool {
	return strings.TrimSpace(value) == ""
}
