package repo

import (
	"context"
	"time"

	entsql "entgo.io/ent/dialect/sql"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/knowledgedocument"
	"wood-learn/backend/internal/infra/database"
	"wood-learn/backend/internal/module/knowledge"
)

type KnowledgeRepository struct {
	db database.Clients
}

var _ knowledge.Repository = (*KnowledgeRepository)(nil)

func NewKnowledgeRepository(db database.Clients) *KnowledgeRepository {
	return &KnowledgeRepository{db: db}
}

var documentMetadata = []string{
	knowledgedocument.FieldID, knowledgedocument.FieldFileName, knowledgedocument.FieldFileType,
	knowledgedocument.FieldSize, knowledgedocument.FieldStatus, knowledgedocument.FieldChunkCount,
	knowledgedocument.FieldErrorMessage, knowledgedocument.FieldCreatedAt,
	knowledgedocument.FieldEmbeddingStatus, knowledgedocument.FieldPublishedIndexRunID,
}

func (s *KnowledgeRepository) CreateDocument(ctx context.Context, ownerID, name, kind string, payload []byte) (*knowledge.Document, error) {
	row, err := s.db.Cli(ctx).KnowledgeDocument.Create().SetOwnerID(ownerID).
		SetFileName(name).SetFileType(knowledgedocument.FileType(kind)).
		SetSize(len(payload)).SetPayload(payload).Save(ctx)
	if err != nil {
		return nil, err
	}
	doc := documentFromRow(row)
	return &doc, nil
}

func (s *KnowledgeRepository) CountDocuments(ctx context.Context, ownerID string) (int, error) {
	return s.db.Cli(ctx).KnowledgeDocument.Query().Where(knowledgedocument.OwnerIDEQ(ownerID)).Count(ctx)
}

func (s *KnowledgeRepository) LockDocument(ctx context.Context, ownerID, id string) error {
	client, err := s.db.WriteClient(ctx)
	if err != nil {
		return err
	}
	_, err = client.KnowledgeDocument.Query().
		Where(knowledgedocument.IDEQ(id), knowledgedocument.OwnerIDEQ(ownerID)).Unique(false).ForUpdate().OnlyID(ctx)
	if ent.IsNotFound(err) {
		return knowledge.ErrDocumentMissing
	}
	return err
}

func (s *KnowledgeRepository) LockReadyDocument(ctx context.Context, ownerID, id string) error {
	client, err := s.db.WriteClient(ctx)
	if err != nil {
		return err
	}
	row, err := client.KnowledgeDocument.Query().
		Where(knowledgedocument.IDEQ(id), knowledgedocument.OwnerIDEQ(ownerID)).
		Select(knowledgedocument.FieldStatus, knowledgedocument.FieldEmbeddingStatus, knowledgedocument.FieldPublishedIndexRunID).
		ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return knowledge.ErrDocumentMissing
	}
	if err != nil {
		return err
	}
	if documentStatus(row) != knowledge.Ready {
		return knowledge.ErrDocumentNotReady
	}
	return nil
}

func (s *KnowledgeRepository) OwnedDocument(ctx context.Context, ownerID, id string) (*knowledge.Document, error) {
	fields := append([]string{knowledgedocument.FieldChunks, knowledgedocument.FieldEmbeddingFingerprint}, documentMetadata...)
	row, err := s.db.Cli(ctx).KnowledgeDocument.Query().
		Where(knowledgedocument.IDEQ(id), knowledgedocument.OwnerIDEQ(ownerID)).
		Select(fields...).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	doc := documentFromRow(row)
	return &doc, nil
}

func (s *KnowledgeRepository) ListDocuments(ctx context.Context, ownerID string, page, pageSize int) ([]knowledge.Document, error) {
	rows, err := s.db.Cli(ctx).KnowledgeDocument.Query().Where(knowledgedocument.OwnerIDEQ(ownerID)).
		Select(documentMetadata...).
		Order(knowledgedocument.ByCreatedAt(entsql.OrderDesc()), knowledgedocument.ByID(entsql.OrderDesc())).
		Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]knowledge.Document, 0, len(rows))
	for _, row := range rows {
		result = append(result, documentFromRow(row))
	}
	return result, nil
}

func (s *KnowledgeRepository) DeleteDocument(ctx context.Context, ownerID, id string) error {
	err := s.db.Cli(ctx).KnowledgeDocument.DeleteOneID(id).Where(knowledgedocument.OwnerIDEQ(ownerID)).Exec(ctx)
	if ent.IsNotFound(err) {
		return knowledge.ErrDocumentMissing
	}
	return err
}

func (s *KnowledgeRepository) ClaimDocument(ctx context.Context, duration time.Duration) (*knowledge.ParseJob, error) {
	now := time.Now()
	row, err := s.db.Cli(ctx).KnowledgeDocument.Query().Where(knowledgedocument.Or(
		knowledgedocument.StatusEQ(knowledgedocument.StatusPending),
		knowledgedocument.And(
			knowledgedocument.StatusEQ(knowledgedocument.StatusProcessing),
			knowledgedocument.ChunkCountEQ(0),
			knowledgedocument.LeaseUntilLTE(now.UnixMilli()),
		),
	)).Select(
		knowledgedocument.FieldID, knowledgedocument.FieldStatus, knowledgedocument.FieldLeaseUntil,
	).Order(knowledgedocument.ByCreatedAt(), knowledgedocument.ByID()).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lease := now.Add(duration).UnixMilli()
	count, err := s.db.Cli(ctx).KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(row.ID),
		knowledgedocument.StatusEQ(row.Status),
		knowledgedocument.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(knowledgedocument.StatusProcessing).SetLeaseUntil(lease).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}

	job, err := s.db.Cli(ctx).KnowledgeDocument.Query().Where(
		knowledgedocument.IDEQ(row.ID),
		knowledgedocument.StatusEQ(knowledgedocument.StatusProcessing),
		knowledgedocument.LeaseUntilEQ(lease),
	).Select(knowledgedocument.FieldID, knowledgedocument.FieldFileType, knowledgedocument.FieldPayload).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &knowledge.ParseJob{ID: job.ID, Kind: string(job.FileType), Lease: lease, Payload: job.Payload}, nil
}

// FinishDocument 保存切片并清除原件，文档在索引发布前继续处于处理中。
func (s *KnowledgeRepository) FinishDocument(ctx context.Context, job knowledge.ParseJob, chunks []string, failure string) (bool, error) {
	update := s.db.Cli(ctx).KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(job.ID),
		knowledgedocument.StatusEQ(knowledgedocument.StatusProcessing),
		knowledgedocument.LeaseUntilEQ(job.Lease),
	).ClearPayload().SetLeaseUntil(0)
	if failure != "" {
		update.SetStatus(knowledgedocument.StatusFailed).SetErrorMessage(failure)
	} else {
		update.SetChunks(chunks).SetChunkCount(len(chunks))
	}
	count, err := update.Save(ctx)
	return count != 0, err
}

func documentFromRow(row *ent.KnowledgeDocument) knowledge.Document {
	status := documentStatus(row)
	failure := row.ErrorMessage
	if status == knowledge.Failed && failure == "" && row.EmbeddingStatus == knowledgedocument.EmbeddingStatusFailed {
		failure = embeddingFailure
	}
	return knowledge.Document{
		ID: row.ID, FileName: row.FileName, FileType: string(row.FileType), Size: row.Size,
		Status: status, Chunks: row.Chunks, ChunkCount: row.ChunkCount,
		Error: failure, CreatedAt: row.CreatedAt.UTC(),
		PublishedIndexRunID: row.PublishedIndexRunID, EmbeddingFingerprint: row.EmbeddingFingerprint, EmbeddingStatus: string(row.EmbeddingStatus),
	}
}

// 兼容旧版本在解析完成后就标记 ready 的文档。
func documentStatus(row *ent.KnowledgeDocument) string {
	if row.Status == knowledgedocument.StatusReady {
		if row.EmbeddingStatus == knowledgedocument.EmbeddingStatusFailed {
			return knowledge.Failed
		}
		if row.EmbeddingStatus != knowledgedocument.EmbeddingStatusReady || row.PublishedIndexRunID == "" {
			return knowledge.Processing
		}
	}
	return string(row.Status)
}
