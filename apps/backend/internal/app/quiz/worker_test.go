package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	knowledge "wood-learn/backend/internal/module/knowledge"
	domain "wood-learn/backend/internal/module/quiz"
)

func TestModelError(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("provider timeout: %w", context.DeadlineExceeded), "出题失败，模型响应超时"},
		{errors.New("internal provider detail"), "出题失败，请稍后重试"},
	} {
		if got := modelError(tc.err, "出题失败"); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestWorkerCancellationSkipsGenerationAndPersistence(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// 未注入模型和仓储，取消后不应访问这些依赖。
	w := &Worker{}
	if _, err := w.generateQuiz(ctx, domain.Request{}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("generateQuiz: %v", err)
	}
	if _, err := w.generateFeedback(ctx, domain.Quiz{}, domain.Score{}); !errors.Is(err, context.Canceled) {
		t.Errorf("generateFeedback: %v", err)
	}
	if err := w.finishTask(ctx, &domain.Task{}); !errors.Is(err, context.Canceled) {
		t.Errorf("finishTask: %v", err)
	}
	if err := w.finishReport(ctx, &domain.Submission{}); !errors.Is(err, context.Canceled) {
		t.Errorf("finishReport: %v", err)
	}
}

type reportRepo struct {
	domain.Repository
	saved domain.Submission
	err   error
}

func (r *reportRepo) FinishSubmission(_ context.Context, submission domain.Submission) error {
	r.saved = submission
	return r.err
}

func TestFailReport(t *testing.T) {
	repo := &reportRepo{}
	w := &Worker{repo: repo, log: slog.New(slog.DiscardHandler)}
	submission := &domain.Submission{Status: domain.Running, Feedback: &domain.Feedback{}}
	const message = "复盘生成失败，请稍后重试"
	err := w.failReport(t.Context(), submission, message)
	if err != nil || repo.saved.Status != domain.Failed || repo.saved.Feedback != nil || repo.saved.Error != message {
		t.Fatalf("failReport: %v, saved %+v", err, repo.saved)
	}
	repo.err = errors.New("lease lost")
	if err := w.finishReport(t.Context(), submission); !errors.Is(err, repo.err) {
		t.Fatalf("finishReport: %v", err)
	}
}

type pollingRepo struct {
	domain.Repository
	tasks, reports int
}

func (r *pollingRepo) ClaimTask(context.Context, time.Duration) (*domain.Task, error) {
	r.tasks++
	if r.tasks == 1 {
		return nil, nil
	}
	return &domain.Task{Request: domain.Request{DocumentID: "doc"}}, nil
}

type blockingDocuments struct{ knowledge.Repository }

func (blockingDocuments) OwnedDocument(ctx context.Context, ownerID, id string) (*knowledge.Document, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (r *pollingRepo) ClaimSubmission(context.Context, time.Duration) (*domain.Submission, error) {
	r.reports++
	if r.reports == 1 {
		return nil, nil
	}
	return &domain.Submission{}, nil
}

func (r *pollingRepo) Task(ctx context.Context, id string) (*domain.Task, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestWorkerIndependentPolling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		repo := &pollingRepo{}
		log := slog.New(slog.DiscardHandler)
		documents := knowledgeapp.NewService(blockingDocuments{}, nil, nil, nil, nil, 0, 0, nil, 0, log)
		opts := WorkerOptions{TaskConcurrency: 2, ReportConcurrency: 3}
		w := NewWorker(repo, nil, documents, nil, ImageOptions{}, opts, log)
		done := make(chan struct{})
		go func() { w.Run(ctx); close(done) }()
		synctest.Wait()
		time.Sleep(499 * time.Millisecond)
		synctest.Wait()
		if repo.tasks != 1 || repo.reports != 1 {
			t.Fatalf("early poll: tasks=%d reports=%d", repo.tasks, repo.reports)
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		// 出题和复盘均阻塞在读取资料时，各自都不能领取下一项。
		time.Sleep(time.Second)
		synctest.Wait()
		if repo.tasks != 1+opts.TaskConcurrency || repo.reports != 1+opts.ReportConcurrency {
			t.Fatalf("second poll: tasks=%d reports=%d", repo.tasks, repo.reports)
		}
		cancel()
		<-done
	})
}
