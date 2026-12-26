package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	"wood-learn/backend/internal/app/quiz/workflow"
	knowledgedomain "wood-learn/backend/internal/module/knowledge"
	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/pkg/pool"
)

type WorkerOptions struct {
	Timeout           time.Duration
	TaskConcurrency   int
	ReportConcurrency int
}

type Worker struct {
	repo       domain.Repository
	flow       *workflow.Flows
	opts       WorkerOptions
	log        *slog.Logger
	knowledge  *knowledgeapp.Service
	imageQuota *ImageQuota
	imageOpts  ImageOptions
}

const (
	quizPollDelay       = 500 * time.Millisecond
	documentLoadTimeout = 10 * time.Second
	leaseBuffer         = 20 * time.Second
)

func NewWorker(repo domain.Repository, flow *workflow.Flows, knowledge *knowledgeapp.Service, imageQuota *ImageQuota, imageOpts ImageOptions, opts WorkerOptions, log *slog.Logger) *Worker {
	return &Worker{
		repo: repo, flow: flow, knowledge: knowledge,
		imageQuota: imageQuota, imageOpts: imageOpts,
		opts: opts, log: log,
	}
}

func (w *Worker) taskLease() time.Duration {
	return w.opts.Timeout + w.knowledge.RetrievalTimeout() + w.imageOpts.Timeout + documentLoadTimeout + leaseBuffer
}

// Run 独立轮询出题和复盘，按各自的实例并发上限领取任务。
func (w *Worker) Run(ctx context.Context) {
	var workers sync.WaitGroup
	workers.Go(func() {
		pool.RunPolling(ctx, w.opts.TaskConcurrency, quizPollDelay, w.claimTask, w.processTask, func(ctx context.Context, err error) {
			if ctx.Err() == nil {
				w.log.ErrorContext(ctx, "quiz worker failed", "event", "quiz.task_worker_failed", "error_type", fmt.Sprintf("%T", err))
			}
		})
	})
	workers.Go(func() {
		pool.RunPolling(ctx, w.opts.ReportConcurrency, quizPollDelay, w.claimReport, w.processReport, func(ctx context.Context, err error) {
			if ctx.Err() == nil {
				w.log.ErrorContext(ctx, "quiz report worker failed", "event", "quiz.report_worker_failed", "error_type", fmt.Sprintf("%T", err))
			}
		})
	})
	workers.Wait()
}

func (w *Worker) claimTask(ctx context.Context) (*domain.Task, error) {
	return w.repo.ClaimTask(ctx, w.taskLease())
}

func (w *Worker) claimReport(ctx context.Context) (*domain.Submission, error) {
	return w.repo.ClaimSubmission(ctx, w.opts.Timeout+30*time.Second)
}

// generateQuiz 生成试卷，校验内容并分配题目 ID。
func (w *Worker) generateQuiz(
	ctx context.Context,
	req domain.Request,
	references []string,
) (*domain.Quiz, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	modelCtx, cancel := context.WithTimeout(ctx, w.opts.Timeout)
	defer cancel()
	generated, err := w.flow.GenerateQuiz(modelCtx, req, references)
	if ctxErr := modelCtx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, err
	}
	if err := validateAndNormalizeQuiz(generated, req); err != nil {
		return nil, err
	}

	return generated, nil
}

// 加载参考资料相关内容
func (w *Worker) loadReferences(ctx context.Context, ownerID string, req domain.Request) ([]string, *knowledgedomain.Source, error) {
	if req.DocumentID == "" {
		return nil, nil, nil
	}

	// 检查文档是否准备好了
	loadCtx, cancel := context.WithTimeout(ctx, documentLoadTimeout)
	doc, err := w.knowledge.ReadyDocument(loadCtx, ownerID, req.DocumentID)
	cancel()
	if err != nil {
		return nil, nil, err
	}

	// 查找文档相关的内容
	references, source := w.knowledge.References(ctx, ownerID, doc, req.Topic)

	return references, source, ctx.Err()
}

// processTask 收集参考资料，校验模型输出后按需配图。
func (w *Worker) processTask(ctx context.Context, task *domain.Task) error {
	// 加载参考资料
	references, source, err := w.loadReferences(ctx, task.OwnerID, task.Request)
	if err != nil {
		return w.failTask(ctx, task, "文档参考资料暂不可用")
	}

	// 生成并校验试卷
	generated, err := w.generateQuiz(ctx, task.Request, references)
	if err != nil {
		return w.failTask(ctx, task, modelError(err, "出题失败"))
	}

	// 按需配图并组装试卷
	if err := ctx.Err(); err != nil {
		return err
	}
	if task.Request.GenerateImages {
		generated.ImageKeys, generated.ImageNotices = w.generateImages(ctx, task.OwnerID, task.ID, generated.Questions)
	}
	generated.KnowledgeSource = source
	task.Status = domain.Completed
	task.Quiz = generated
	task.Error = ""

	return w.finishTask(ctx, task)
}

// processReport 根据已保存的题目和逐题成绩生成复盘建议。
func (w *Worker) processReport(ctx context.Context, submission *domain.Submission) error {
	task, err := w.repo.Task(ctx, submission.QuizID)
	if err != nil {
		return err
	}
	if task == nil || task.Quiz == nil {
		return fmt.Errorf("quiz %s is missing for submission %s", submission.QuizID, submission.ID)
	}

	feedback, err := w.generateFeedback(ctx, *task.Quiz, submission.Score)
	if err != nil {
		return w.failReport(ctx, submission, modelError(err, "复盘生成失败"))
	}
	submission.Status = domain.Completed
	submission.Feedback = feedback
	submission.Error = ""
	return w.finishReport(ctx, submission)
}

// 生成复盘内容
func (w *Worker) generateFeedback(ctx context.Context, quiz domain.Quiz, score domain.Score) (*domain.Feedback, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	modelCtx, cancel := context.WithTimeout(ctx, w.opts.Timeout)
	defer cancel()
	feedback, err := w.flow.GenerateFeedback(modelCtx, quiz, score)
	if ctxErr := modelCtx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, err
	}
	if !validFeedback(feedback) {
		return nil, errors.New("model returned incomplete feedback")
	}
	return feedback, nil
}

func (w *Worker) failReport(ctx context.Context, submission *domain.Submission, message string) error {
	submission.Status = domain.Failed
	submission.Feedback = nil
	submission.Error = message
	return w.finishReport(ctx, submission)
}

func (w *Worker) finishReport(ctx context.Context, submission *domain.Submission) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := w.repo.FinishSubmission(ctx, *submission); err != nil {
		return err
	}
	log := w.log.With("submission_id", submission.ID, "status", submission.Status)
	if submission.Status == domain.Failed {
		log.WarnContext(ctx, "quiz report generation failed", "event", "quiz.report_failed", "reason", submission.Error)
	} else {
		log.InfoContext(ctx, "quiz report generated", "event", "quiz.report_completed")
	}
	return nil
}

func modelError(err error, message string) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return message + "，模型响应超时"
	}
	return message + "，请稍后重试"
}

func (w *Worker) failTask(
	ctx context.Context,
	task *domain.Task,
	message string,
) error {
	task.Status = domain.Failed
	task.Quiz = nil
	task.Error = message
	return w.finishTask(ctx, task)
}

func (w *Worker) finishTask(ctx context.Context, task *domain.Task) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := w.repo.FinishTask(ctx, *task); err != nil {
		return err
	}
	log := w.log.With("task_id", task.ID, "status", task.Status)
	if task.Status == domain.Failed {
		log.WarnContext(ctx, "quiz generation failed", "event", "quiz.task_failed", "reason", task.Error)
	} else {
		log.InfoContext(ctx, "quiz generated", "event", "quiz.task_completed")
	}
	return nil
}
