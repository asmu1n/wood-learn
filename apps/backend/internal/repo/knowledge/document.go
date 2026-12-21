package repo

import (
	"context"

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
	knowledgedocument.FieldEmbeddingFailures, knowledgedocument.FieldIndexRunID,
}

func (s *KnowledgeRepository) CreateDocument(ctx context.Context, ownerID, name, kind string, size int, chunks []string) (*knowledge.Document, error) {
	row, err := s.db.Cli(ctx).KnowledgeDocument.Create().SetOwnerID(ownerID).
		SetFileName(name).SetFileType(knowledgedocument.FileType(kind)).
		SetSize(size).SetChunks(chunks).SetChunkCount(len(chunks)).Save(ctx)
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
		Select(knowledgedocument.FieldStatus, knowledgedocument.FieldIndexRunID).
		ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return knowledge.ErrDocumentMissing
	}
	if err != nil {
		return err
	}
	if row.Status != knowledgedocument.StatusReady || row.IndexRunID == "" {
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

// RetryIndex 仅重新开放当前用户已耗尽重试次数的任务。
func (s *KnowledgeRepository) RetryIndex(ctx context.Context, ownerID, id string) (bool, error) {
	count, err := s.db.Cli(ctx).KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(id), knowledgedocument.OwnerIDEQ(ownerID),
		knowledgedocument.StatusEQ(knowledgedocument.StatusPending),
		knowledgedocument.EmbeddingFailuresGTE(knowledge.MaxIndexFailures),
	).SetEmbeddingFailures(0).SetErrorMessage("").SetLeaseUntil(0).Save(ctx)
	return count > 0, err
}

func documentFromRow(row *ent.KnowledgeDocument) knowledge.Document {
	doc := knowledge.Document{
		ID: row.ID, FileName: row.FileName, FileType: string(row.FileType), Size: row.Size,
		Status: string(row.Status), Chunks: row.Chunks, ChunkCount: row.ChunkCount,
		Error: row.ErrorMessage, CreatedAt: row.CreatedAt.UTC(), EmbeddingFingerprint: row.EmbeddingFingerprint,
		RetryExhausted: row.EmbeddingFailures >= knowledge.MaxIndexFailures,
	}
	if row.Status == knowledgedocument.StatusReady {
		doc.PublishedIndexRunID = row.IndexRunID
	}
	return doc
}
