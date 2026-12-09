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
		Select(knowledgedocument.FieldStatus).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return knowledge.ErrDocumentMissing
	}
	if err != nil {
		return err
	}
	if row.Status != knowledgedocument.StatusReady {
		return knowledge.ErrDocumentNotReady
	}
	return nil
}

func (s *KnowledgeRepository) OwnedDocument(ctx context.Context, ownerID, id string) (*knowledge.Document, error) {
	fields := append([]string{knowledgedocument.FieldChunks}, documentMetadata...)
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

// FinishDocument 仅在租约匹配时保存解析结果并清除上传原件。
func (s *KnowledgeRepository) FinishDocument(ctx context.Context, job knowledge.ParseJob, chunks []string, failure string) error {
	update := s.db.Cli(ctx).KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(job.ID),
		knowledgedocument.StatusEQ(knowledgedocument.StatusProcessing),
		knowledgedocument.LeaseUntilEQ(job.Lease),
	).ClearPayload().SetLeaseUntil(0)
	if failure != "" {
		update.SetStatus(knowledgedocument.StatusFailed).SetErrorMessage(failure)
	} else {
		update.SetStatus(knowledgedocument.StatusReady).SetChunks(chunks).SetChunkCount(len(chunks))
	}
	_, err := update.Save(ctx)
	return err
}

func documentFromRow(row *ent.KnowledgeDocument) knowledge.Document {
	return knowledge.Document{
		ID: row.ID, FileName: row.FileName, FileType: string(row.FileType), Size: row.Size,
		Status: string(row.Status), Chunks: row.Chunks, ChunkCount: row.ChunkCount,
		Error: row.ErrorMessage, CreatedAt: row.CreatedAt.UTC(),
	}
}
