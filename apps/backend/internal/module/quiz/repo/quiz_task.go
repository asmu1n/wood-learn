package repo

import (
	"context"
	"fmt"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqljson"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/quiztask"
	"wood-learn/backend/internal/infra/database"
	"wood-learn/backend/internal/module/quiz"
)

type QuizRepository struct {
	db database.Clients
}

var _ quiz.Repository = (*QuizRepository)(nil)
var _ quiz.ImageGrants = (*QuizRepository)(nil)

func NewQuizRepository(db database.Clients) *QuizRepository {
	return &QuizRepository{db: db}
}

func (s *QuizRepository) CreateTask(ctx context.Context, ownerID string, req quiz.Request) (string, error) {
	row, err := s.db.Cli(ctx).QuizTask.Create().SetOwnerID(ownerID).SetRequest(req).Save(ctx)
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func (s *QuizRepository) HasActiveDocumentTask(ctx context.Context, ownerID, documentID string) (bool, error) {
	return s.db.Cli(ctx).QuizTask.Query().Where(
		quiztask.OwnerIDEQ(ownerID), quiztask.StatusIn(quiztask.StatusPending, quiztask.StatusRunning),
		func(selector *entsql.Selector) {
			selector.Where(sqljson.ValueEQ(quiztask.FieldRequest, documentID, sqljson.Path("documentId")))
		},
	).Exist(ctx)
}

func (s *QuizRepository) Task(ctx context.Context, id string) (*quiz.Task, error) {
	row, err := s.db.Cli(ctx).QuizTask.Get(ctx, id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return taskFromRow(row), nil
}

func (s *QuizRepository) OwnedTask(ctx context.Context, ownerID, id string) (*quiz.Task, error) {
	row, err := s.db.Cli(ctx).QuizTask.Query().Where(quiztask.IDEQ(id), quiztask.OwnerIDEQ(ownerID)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return taskFromRow(row), nil
}

func (s *QuizRepository) ClaimTask(ctx context.Context, duration time.Duration) (*quiz.Task, error) {
	now := time.Now()
	row, err := s.db.Cli(ctx).QuizTask.Query().Where(quiztask.Or(
		quiztask.StatusEQ(quiztask.StatusPending),
		quiztask.And(quiztask.StatusEQ(quiztask.StatusRunning), quiztask.LeaseUntilLTE(now.UnixMilli())),
	)).Order(quiztask.ByCreatedAt(), quiztask.ByID()).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	claim := now.Add(duration).UnixMilli()
	// The old status and lease form a compare-and-swap across server instances.
	count, err := s.db.Cli(ctx).QuizTask.Update().Where(
		quiztask.IDEQ(row.ID), quiztask.StatusEQ(row.Status), quiztask.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(quiztask.StatusRunning).SetLeaseUntil(claim).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}
	row.Status = quiztask.StatusRunning
	row.LeaseUntil = claim
	return taskFromRow(row), nil
}

func (s *QuizRepository) FinishTask(ctx context.Context, task quiz.Task) error {
	update := s.db.Cli(ctx).QuizTask.Update().Where(
		quiztask.IDEQ(task.ID), quiztask.StatusEQ(quiztask.StatusRunning), quiztask.LeaseUntilEQ(task.Lease),
	).SetStatus(quiztask.Status(task.Status)).SetErrorMessage(task.Error).SetLeaseUntil(0)
	if task.Quiz != nil {
		update.SetQuiz(task.Quiz)
	}
	rowCount, err := update.Save(ctx)
	if err != nil {
		return err
	} else if rowCount == 0 {
		return fmt.Errorf("failed to finish task %s: not found or status mismatch", task.ID)
	}
	return nil
}

func taskFromRow(row *ent.QuizTask) *quiz.Task {
	return &quiz.Task{
		ID: row.ID, OwnerID: row.OwnerID, Request: row.Request, Status: quiz.Status(row.Status),
		Lease: row.LeaseUntil, Quiz: row.Quiz, Error: row.ErrorMessage,
	}
}
