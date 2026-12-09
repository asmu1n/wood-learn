package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	knowledgedomain "wood-learn/backend/internal/module/knowledge"
	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/port"
)

type Worker struct {
	repo      domain.Repository
	model     port.QuizAI
	timeout   time.Duration
	log       *slog.Logger
	knowledge *knowledgeapp.Service
	images    *Images
	wake      chan struct{}
}

func NewWorker(repo domain.Repository, model port.QuizAI, knowledge *knowledgeapp.Service, images *Images, timeout time.Duration, log *slog.Logger) *Worker {
	return &Worker{repo: repo, model: model, knowledge: knowledge, images: images, timeout: timeout, log: log, wake: make(chan struct{}, 1)}
}

func (w *Worker) Wake(context.Context) {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for ctx.Err() == nil {
		taskProcessed, err := w.processTask(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "quiz worker failed", "event", "quiz.task_worker_failed", "error_type", fmt.Sprintf("%T", err))
		}
		reportProcessed, err := w.processReport(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "quiz report worker failed", "event", "quiz.report_worker_failed", "error_type", fmt.Sprintf("%T", err))
		}
		if taskProcessed || reportProcessed {
			continue
		}

		// 阻塞等待错误、定时唤醒、手动唤醒
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.wake:
		}
	}
}

// processTask 领取出题租约，收集参考资料，校验模型输出后按需配图。
func (w *Worker) processTask(ctx context.Context) (bool, error) {
	lease := w.timeout + 30*time.Second
	if w.knowledge != nil {
		lease += w.knowledge.RetrievalTimeout()
	}
	if w.images != nil {
		lease += w.images.timeout
	}
	// 去数据库查询有哪些等待执行的任务
	task, err := w.repo.ClaimTask(ctx, lease)
	if err != nil || task == nil {
		return false, err
	}
	var references []string
	var source *knowledgedomain.Source
	if task.Request.DocumentID != "" {
		loadCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		// 去数据库查询预留对应的文档
		doc, err := w.knowledge.ReadyDocument(loadCtx, task.OwnerID, task.Request.DocumentID)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			task.Status = domain.Failed
			task.Error = "文档参考资料暂不可用"
			return w.finishTask(ctx, task)
		}
		references, source = w.knowledge.References(ctx, task.OwnerID, doc, task.Request.Topic)
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	modelCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	generated, err := w.model.GenerateQuiz(modelCtx, task.Request, references)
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
	if err == nil {
		generated.KnowledgeSource = source
		cancel()
		w.images.attach(ctx, task, generated)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
	}
	if err != nil {
		task.Status = domain.Failed
		task.Quiz = nil
		task.Error = modelError(err, modelCtx.Err(), "出题失败")
	}
	return w.finishTask(ctx, task)
}

func (w *Worker) finishTask(ctx context.Context, task *domain.Task) (bool, error) {
	if err := w.repo.FinishTask(ctx, *task); err != nil {
		return false, err
	}
	log := w.log.With("task_id", task.ID, "status", task.Status)
	if task.Status == domain.Failed {
		log.WarnContext(ctx, "quiz generation failed", "event", "quiz.task_failed", "reason", task.Error)
	} else {
		log.InfoContext(ctx, "quiz generated", "event", "quiz.task_completed")
	}
	return true, nil
}

// processReport 根据已保存的题目和逐题成绩生成复盘建议。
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
	}
	if err := w.repo.FinishSubmission(ctx, *submission); err != nil {
		return false, err
	}
	log := w.log.With("submission_id", submission.ID, "status", submission.Status)
	if submission.Status == domain.Failed {
		log.WarnContext(ctx, "quiz report generation failed", "event", "quiz.report_failed", "reason", submission.Error)
	} else {
		log.InfoContext(ctx, "quiz report generated", "event", "quiz.report_completed")
	}
	return true, nil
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
