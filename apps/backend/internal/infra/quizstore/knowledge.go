package quizstore

import (
	"context"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqljson"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/knowledgedocument"
	"wood-learn/backend/ent/quiztask"
	"wood-learn/backend/internal/module/knowledge"
)

var documentMetadata = []string{
	knowledgedocument.FieldID, knowledgedocument.FieldFileName, knowledgedocument.FieldFileType,
	knowledgedocument.FieldSize, knowledgedocument.FieldStatus, knowledgedocument.FieldChunkCount,
	knowledgedocument.FieldErrorMessage, knowledgedocument.FieldCreatedAt,
}

func (s *Store) CreateDocument(ctx context.Context, ownerID, name, kind string, payload []byte, limit int) (*knowledge.Document, error) {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := lockOwner(ctx, tx, ownerID); err != nil {
		return nil, err
	}
	count, err := tx.KnowledgeDocument.Query().Where(knowledgedocument.OwnerIDEQ(ownerID)).Count(ctx)
	if err != nil {
		return nil, err
	}
	if count >= limit {
		return nil, knowledge.ErrDocumentLimit
	}
	row, err := tx.KnowledgeDocument.Create().SetOwnerID(ownerID).
		SetFileName(name).SetFileType(knowledgedocument.FileType(kind)).
		SetSize(len(payload)).SetPayload(payload).Save(ctx)
	if err != nil {
		return nil, err
	}
	doc := documentFromRow(row)
	return &doc, tx.Commit()
}

func (s *Store) OwnedDocument(ctx context.Context, ownerID, id string) (*knowledge.Document, error) {
	fields := append([]string{knowledgedocument.FieldChunks}, documentMetadata...)
	row, err := s.client.KnowledgeDocument.Query().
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

func (s *Store) ListDocuments(ctx context.Context, ownerID string, page, pageSize int) ([]knowledge.Document, error) {
	rows, err := s.client.KnowledgeDocument.Query().Where(knowledgedocument.OwnerIDEQ(ownerID)).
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

func (s *Store) DeleteDocument(ctx context.Context, ownerID, id string, cleanup func(context.Context) error) error {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockOwner(ctx, tx, ownerID); err != nil {
		return err
	}
	owned := tx.KnowledgeDocument.Query().
		Where(knowledgedocument.IDEQ(id), knowledgedocument.OwnerIDEQ(ownerID))
	exists, err := owned.Exist(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return knowledge.ErrDocumentMissing
	}
	active, err := tx.QuizTask.Query().Where(
		quiztask.OwnerIDEQ(ownerID), quiztask.StatusIn(quiztask.StatusPending, quiztask.StatusRunning),
		func(selector *entsql.Selector) {
			selector.Where(sqljson.ValueEQ(quiztask.FieldRequest, id, sqljson.Path("documentId")))
		},
	).Exist(ctx)
	if err != nil {
		return err
	}
	if active {
		return knowledge.ErrDocumentInUse
	}
	if cleanup != nil {
		if err := cleanup(ctx); err != nil {
			return err
		}
	}
	if err := tx.KnowledgeDocument.DeleteOneID(id).Where(knowledgedocument.OwnerIDEQ(ownerID)).Exec(ctx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ClaimDocument(ctx context.Context, duration time.Duration) (*knowledge.ParseJob, error) {
	now := time.Now()
	row, err := s.client.KnowledgeDocument.Query().Where(knowledgedocument.Or(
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
	count, err := s.client.KnowledgeDocument.Update().Where(
		knowledgedocument.IDEQ(row.ID),
		knowledgedocument.StatusEQ(row.Status),
		knowledgedocument.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(knowledgedocument.StatusProcessing).SetLeaseUntil(lease).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}

	job, err := s.client.KnowledgeDocument.Query().Where(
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

func (s *Store) FinishDocument(ctx context.Context, job knowledge.ParseJob, chunks []string, failure string) error {
	update := s.client.KnowledgeDocument.Update().Where(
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
