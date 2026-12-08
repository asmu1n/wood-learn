package knowledge

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	domain "wood-learn/backend/internal/module/knowledge"
)

type Parser interface {
	Text(context.Context, string, []byte) (string, error)
}

type Worker struct {
	repo    domain.Repository
	parser  Parser
	timeout time.Duration
	log     *slog.Logger
}

func NewWorker(repo domain.Repository, parser Parser, timeout time.Duration, log *slog.Logger) *Worker {
	return &Worker{repo: repo, parser: parser, timeout: timeout, log: log}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for ctx.Err() == nil {
		processed, err := w.process(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "document worker failed", "event", "knowledge.worker_failed", "error_type", fmt.Sprintf("%T", err))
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

// process 领取文档解析租约，提取并切分文本，再将结果写回当前租约对应的任务。
func (w *Worker) process(ctx context.Context) (bool, error) {
	job, err := w.repo.ClaimDocument(ctx, w.timeout+10*time.Second)
	if err != nil || job == nil {
		return false, err
	}
	parseCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	start := time.Now()
	text, parseErr := w.parser.Text(parseCtx, job.Kind, job.Payload)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var chunks []string
	var failure, reason string
	switch {
	case parseCtx.Err() != nil:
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
	if err := w.repo.FinishDocument(ctx, *job, chunks, failure); err != nil {
		return false, err
	}
	log := w.log.With("document_id", job.ID, "kind", job.Kind, "latency_ms", time.Since(start).Milliseconds())
	if failure != "" {
		log.WarnContext(ctx, "document parsing failed", "event", "knowledge.document_failed", "reason", reason)
	} else {
		log.InfoContext(ctx, "document parsed", "event", "knowledge.document_ready", "chunk_count", len(chunks))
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
