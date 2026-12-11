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
	now := time.Now()
	client := s.db.Cli(ctx)
	query := client.KnowledgeDocument.Query().Where(
		knowledgedocument.ChunkCountGT(0),
		knowledgedocument.Or(
			knowledgedocument.And(knowledgedocument.EmbeddingStatusEQ(knowledgedocument.EmbeddingStatusReady), knowledgedocument.PublishedIndexRunIDEQ("")),
			// 正在处理的旧模型任务需先等租约释放或过期。
			knowledgedocument.And(
				knowledgedocument.EmbeddingFingerprintNEQ(fingerprint),
				knowledgedocument.Or(
					knowledgedocument.EmbeddingStatusNEQ(knowledgedocument.EmbeddingStatusProcessing),
					knowledgedocument.EmbeddingLeaseUntilLTE(now.UnixMilli()),
				),
			),
			knowledgedocument.And(
				knowledgedocument.EmbeddingStatusIn(knowledgedocument.EmbeddingStatusPending, knowledgedocument.EmbeddingStatusProcessing),
				knowledgedocument.EmbeddingLeaseUntilLTE(now.UnixMilli()),
			),
		),
	)
	if documentID != "" {
		query.Where(knowledgedocument.IDEQ(documentID))
	}
	row, err := query.Select(knowledgedocument.FieldID, knowledgedocument.FieldOwnerID, knowledgedocument.FieldStatus, knowledgedocument.FieldChunks,
		knowledgedocument.FieldEmbeddingFingerprint, knowledgedocument.FieldEmbeddingStatus,
		knowledgedocument.FieldEmbeddingRunID, knowledgedocument.FieldEmbeddingLeaseUntil, knowledgedocument.FieldEmbeddingFailures).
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
		knowledgedocument.EmbeddingRunIDEQ(row.EmbeddingRunID),
		knowledgedocument.EmbeddingStatusEQ(row.EmbeddingStatus),
		knowledgedocument.EmbeddingLeaseUntilEQ(row.EmbeddingLeaseUntil),
	).SetStatus(knowledgedocument.StatusProcessing).SetErrorMessage("").
		SetEmbeddingRunID(runID).SetEmbeddingFingerprint(fingerprint).SetEmbeddingStatus(knowledgedocument.EmbeddingStatusProcessing).
		SetEmbeddingLeaseUntil(lease).SetEmbeddingFailures(failures).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}
	return &knowledge.EmbeddingJob{
		RunID: runID, DocumentID: row.ID, OwnerID: row.OwnerID, Fingerprint: fingerprint, Chunks: row.Chunks, Lease: lease, Failures: failures,
	}, nil
}

// FinishEmbedding 用同一次更新发布 runID 和文档就绪状态。
func (s *KnowledgeRepository) FinishEmbedding(ctx context.Context, job knowledge.EmbeddingJob, status string, failures int, retryAt time.Time) (bool, error) {
	var availableAt int64
	if !retryAt.IsZero() {
		availableAt = retryAt.UnixMilli()
	}
	update := s.db.Cli(ctx).KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(job.DocumentID),
		knowledgedocument.EmbeddingRunIDEQ(job.RunID),
		knowledgedocument.OwnerIDEQ(job.OwnerID),
		knowledgedocument.StatusEQ(knowledgedocument.StatusProcessing),
		knowledgedocument.EmbeddingFingerprintEQ(job.Fingerprint),
		knowledgedocument.EmbeddingStatusEQ(knowledgedocument.EmbeddingStatusProcessing),
		knowledgedocument.EmbeddingLeaseUntilEQ(job.Lease),
		knowledgedocument.EmbeddingLeaseUntilGT(time.Now().UnixMilli()),
	).SetEmbeddingStatus(knowledgedocument.EmbeddingStatus(status)).
		SetEmbeddingLeaseUntil(availableAt).SetEmbeddingFailures(failures)
	switch status {
	case knowledge.Ready:
		update.SetPublishedIndexRunID(job.RunID).SetStatus(knowledgedocument.StatusReady)
	case knowledge.Failed:
		update.SetStatus(knowledgedocument.StatusFailed).SetErrorMessage(embeddingFailure)
	}
	count, err := update.Save(ctx)
	return count != 0, err
}
