package repo

import (
	"context"
	"time"

	"github.com/google/uuid"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/knowledgedocument"
	"wood-learn/backend/internal/module/knowledge"
)

var _ knowledge.DocumentJobs = (*KnowledgeRepository)(nil)

const embeddingFailure = "文档向量化失败"

// ClaimEmbedding 领取指定文档的索引租约。documentID 为空时领取最早可执行的索引任务。
func (s *KnowledgeRepository) ClaimEmbedding(ctx context.Context, documentID, fingerprint string, duration time.Duration) (*knowledge.EmbeddingJob, error) {
	client := s.db.Cli(ctx)
	now := time.Now()
	query := client.KnowledgeDocument.Query().Where(
		knowledgedocument.LeaseUntilLTE(now.UnixMilli()),
		knowledgedocument.Or(
			knowledgedocument.And(
				knowledgedocument.StatusEQ(knowledgedocument.StatusPending),
				knowledgedocument.EmbeddingFailuresLT(knowledge.MaxIndexFailures),
			),
			// 更换模型后，同一份切片可重新建立索引。
			knowledgedocument.EmbeddingFingerprintNEQ(fingerprint),
		),
	)
	if documentID != "" {
		query.Where(knowledgedocument.IDEQ(documentID))
	}
	row, err := query.Select(knowledgedocument.FieldID, knowledgedocument.FieldOwnerID, knowledgedocument.FieldStatus, knowledgedocument.FieldChunks,
		knowledgedocument.FieldEmbeddingFingerprint,
		knowledgedocument.FieldIndexRunID, knowledgedocument.FieldLeaseUntil, knowledgedocument.FieldEmbeddingFailures).
		Order(knowledgedocument.ByCreatedAt(), knowledgedocument.ByID()).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	failures := row.EmbeddingFailures
	if row.EmbeddingFingerprint != fingerprint {
		failures = 0
	}
	runID := uuid.NewString()
	lease := now.Add(duration).UnixMilli()
	count, err := client.KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(row.ID),
		knowledgedocument.StatusEQ(row.Status),
		knowledgedocument.EmbeddingFingerprintEQ(row.EmbeddingFingerprint),
		knowledgedocument.IndexRunIDEQ(row.IndexRunID),
		knowledgedocument.EmbeddingFailuresEQ(row.EmbeddingFailures),
		knowledgedocument.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(knowledgedocument.StatusPending).SetErrorMessage("").
		SetIndexRunID(runID).SetEmbeddingFingerprint(fingerprint).
		SetLeaseUntil(lease).SetEmbeddingFailures(failures).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}
	return &knowledge.EmbeddingJob{
		RunID: runID, DocumentID: row.ID, OwnerID: row.OwnerID, Fingerprint: fingerprint, Chunks: row.Chunks, Lease: lease, Failures: failures,
	}, nil
}

// UpdateEmbeddingStatus 用同一次更新发布 runID 和文档就绪状态。
func (s *KnowledgeRepository) UpdateEmbeddingStatus(ctx context.Context, job knowledge.EmbeddingJob, status string, failures int, retryAt time.Time) (bool, error) {
	var availableAt int64
	if !retryAt.IsZero() {
		availableAt = retryAt.UnixMilli()
	}
	update := s.db.Cli(ctx).KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(job.DocumentID),
		knowledgedocument.IndexRunIDEQ(job.RunID),
		knowledgedocument.OwnerIDEQ(job.OwnerID),
		knowledgedocument.StatusEQ(knowledgedocument.StatusPending),
		knowledgedocument.EmbeddingFingerprintEQ(job.Fingerprint),
		knowledgedocument.LeaseUntilEQ(job.Lease),
		knowledgedocument.LeaseUntilGT(time.Now().UnixMilli()),
	).
		SetLeaseUntil(availableAt).SetEmbeddingFailures(failures)
	switch status {
	case knowledge.Ready:
		update.SetErrorMessage("").SetStatus(knowledgedocument.StatusReady)
	case knowledge.Pending:
		update.SetErrorMessage(embeddingFailure)
	}
	count, err := update.Save(ctx)
	return count != 0, err
}
