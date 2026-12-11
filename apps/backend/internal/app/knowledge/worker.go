package knowledge

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	domain "wood-learn/backend/internal/module/knowledge"
	"wood-learn/backend/internal/port"
)

type Worker struct {
	jobs         domain.DocumentJobs
	parser       port.Parser
	indexer      *Indexer
	parseTimeout time.Duration
	indexTimeout time.Duration
	log          *slog.Logger
}

func NewWorker(jobs domain.DocumentJobs, parser port.Parser, indexer *Indexer,
	parseTimeout, indexTimeout time.Duration, log *slog.Logger,
) *Worker {
	return &Worker{
		jobs: jobs, parser: parser, indexer: indexer,
		parseTimeout: parseTimeout, indexTimeout: indexTimeout, log: log,
	}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for ctx.Err() == nil {
		processed, err := w.process(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "document worker failed", "event", "knowledge.worker_failed", "error", err)
		}
		if processed {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) process(ctx context.Context) (bool, error) {
	parsed, err := w.processDocument(ctx)
	if ctx.Err() != nil {
		return parsed, err
	}
	// 每轮也处理一项已到期的索引任务，覆盖重试、重启续跑和模型切换。
	indexed, indexErr := w.processEmbedding(ctx, "")
	return parsed || indexed, errors.Join(err, indexErr)
}

// processDocument 保存切片后，立即领取同一篇文档的索引任务。
func (w *Worker) processDocument(ctx context.Context) (bool, error) {
	job, err := w.jobs.ClaimDocument(ctx, w.parseTimeout+10*time.Second)
	if err != nil || job == nil {
		return false, err
	}
	parseCtx, cancel := context.WithTimeout(ctx, w.parseTimeout)

	start := time.Now()
	text, parseErr := w.parser.Text(parseCtx, job.Kind, job.Payload)
	parseContextErr := parseCtx.Err()
	cancel()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var chunks []string
	var failure, reason string
	switch {
	case parseContextErr != nil:
		failure = "文档解析超时"
		reason = "timeout"
	case parseErr != nil:
		failure = parseErr.Error()
		reason = "parse_error"
	default:
		chunks = split(text)
		if len(chunks) == 0 {
			failure = "未提取到可用文本"
			reason = "empty_text"
		}
	}
	saved, err := w.jobs.FinishDocument(ctx, *job, chunks, failure)
	if err != nil || !saved {
		return false, err
	}
	log := w.log.With("document_id", job.ID, "kind", job.Kind, "latency_ms", time.Since(start).Milliseconds())
	if failure != "" {
		log.WarnContext(ctx, "document parsing failed", "event", "knowledge.document_failed", "reason", reason)
		return true, nil
	}
	log.InfoContext(ctx, "document parsed", "event", "knowledge.document_parsed", "chunk_count", len(chunks))
	_, err = w.processEmbedding(ctx, job.ID)
	return true, err
}

// processEmbedding 先由插件写入本轮片段，再按租约发布可检索的版本。
func (w *Worker) processEmbedding(ctx context.Context, documentID string) (bool, error) {
	job, err := w.jobs.ClaimEmbedding(ctx, documentID, w.indexer.Fingerprint(), w.indexTimeout+10*time.Second)
	if err != nil || job == nil {
		return false, err
	}
	buildCtx, cancel := context.WithTimeout(ctx, w.indexTimeout)
	err = w.indexer.IndexDocument(buildCtx, *job)
	cancel()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err == nil {
		var updated bool
		updated, err = w.jobs.FinishEmbedding(ctx, *job, domain.Ready, 0, time.Time{})
		if err == nil && !updated {
			return true, nil
		}
	}
	if errors.Is(err, domain.ErrDocumentMissing) {
		return true, nil
	}
	if err == nil {
		w.log.InfoContext(ctx, "document embeddings ready", "event", "knowledge.embedding_ready",
			"document_id", job.DocumentID, "chunk_count", len(job.Chunks))
		return true, nil
	}

	failures := job.Failures + 1
	status := domain.Pending
	retryAt := time.Now().Add(5 * time.Second)
	if failures >= 3 {
		status = domain.Failed
		retryAt = time.Time{}
	}
	updated, updateErr := w.jobs.FinishEmbedding(ctx, *job, status, failures, retryAt)
	if updateErr != nil {
		return false, updateErr
	}
	if updated {
		w.log.WarnContext(ctx, "document embedding interrupted", "event", "knowledge.embedding_failed",
			"document_id", job.DocumentID, "status", status, "error", err)
	}
	return true, nil
}

func split(text string) []string {
	const size, overlap = 800, 120
	normalized := []rune(strings.Join(strings.Fields(text), " "))
	var chunks []string
	for start := 0; start < len(normalized); start += size - overlap {
		end := min(start+size, len(normalized))
		chunks = append(chunks, string(normalized[start:end]))
		if end == len(normalized) {
			break
		}
	}
	return chunks
}
