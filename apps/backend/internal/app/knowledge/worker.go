package knowledge

import (
	"context"
	"errors"
	"log/slog"
	"time"

	domain "wood-learn/backend/internal/module/knowledge"
	"wood-learn/backend/internal/pkg/pool"
)

const (
	documentWorkerCount = 2
	documentPollDelay   = 500 * time.Millisecond
)

type WorkerPool struct {
	jobs         domain.DocumentJobs
	indexer      *Indexer
	indexTimeout time.Duration
	log          *slog.Logger
}

func NewWorkerPool(jobs domain.DocumentJobs, indexer *Indexer, indexTimeout time.Duration, log *slog.Logger) *WorkerPool {
	return &WorkerPool{jobs: jobs, indexer: indexer, indexTimeout: indexTimeout, log: log}
}

func (w *WorkerPool) Run(ctx context.Context) {
	pool.RunPolling(ctx, documentWorkerCount, documentPollDelay, w.claimEmbedding, w.processEmbedding, w.logWorkerError)
}

// 从数据库查询待执行的向量化任务
func (w *WorkerPool) claimEmbedding(ctx context.Context) (*domain.EmbeddingJob, error) {
	return w.jobs.ClaimEmbedding(ctx, "", w.indexer.Fingerprint(), w.indexTimeout+10*time.Second)
}

func (w *WorkerPool) logWorkerError(ctx context.Context, err error) {
	if err != nil && ctx.Err() == nil {
		w.log.ErrorContext(ctx, "document worker failed", "event", "knowledge.worker_failed", "error", err)
	}
}

// processEmbedding 先由插件写入本轮片段，再按租约发布可检索的版本。
func (w *WorkerPool) processEmbedding(ctx context.Context, job *domain.EmbeddingJob) error {
	buildCtx, cancel := context.WithTimeout(ctx, w.indexTimeout)
	err := w.indexer.IndexDocument(buildCtx, *job)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		var updated bool
		updated, err = w.jobs.UpdateEmbeddingStatus(ctx, *job, domain.Ready, 0, time.Time{})
		if err == nil && !updated {
			return nil
		}
	}
	if errors.Is(err, domain.ErrDocumentMissing) {
		return nil
	}
	if err == nil {
		w.log.InfoContext(ctx, "document embeddings ready", "event", "knowledge.embedding_ready",
			"document_id", job.DocumentID, "chunk_count", len(job.Chunks))
		return nil
	}

	failures := job.Failures + 1
	retryAt := time.Now().Add(5 * time.Second)
	if failures >= domain.MaxIndexFailures {
		retryAt = time.Time{}
	}
	updated, updateErr := w.jobs.UpdateEmbeddingStatus(ctx, *job, domain.Pending, failures, retryAt)
	if updateErr != nil {
		return updateErr
	}
	if updated {
		w.log.WarnContext(ctx, "document embedding interrupted", "event", "knowledge.embedding_failed",
			"document_id", job.DocumentID, "failures", failures, "error", err)
	}
	return nil
}
