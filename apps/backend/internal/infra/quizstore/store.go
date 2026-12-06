package quizstore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-sql-driver/mysql"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/quizsubmission"
	"wood-learn/backend/ent/quiztask"
	"wood-learn/backend/internal/module/quiz"
)

type Store struct {
	client *ent.Client
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid MYSQL_DSN: %w", err)
	}
	if config.DBName == "" {
		return nil, fmt.Errorf("MYSQL_DSN must specify a database")
	}
	config.ParseTime = true
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, fmt.Errorf("configure MySQL: %w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.MySQL, db)))

	if err := db.PingContext(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("connect to MySQL: %w", err)
	}
	if err := client.Schema.Create(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("migrate quiz schema: %w", err)
	}
	return &Store{client: client}, nil
}

func (s *Store) Close() error {
	return s.client.Close()
}

func (s *Store) CreateTask(ctx context.Context, req quiz.Request) (string, error) {
	row, err := s.client.QuizTask.Create().SetRequest(req).Save(ctx)
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func (s *Store) Task(ctx context.Context, id string) (*quiz.Task, error) {
	row, err := s.client.QuizTask.Get(ctx, id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return taskFromRow(row), nil
}

func (s *Store) ClaimTask(ctx context.Context, duration time.Duration) (*quiz.Task, error) {
	now := time.Now()
	row, err := s.client.QuizTask.Query().Where(quiztask.Or(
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
	count, err := s.client.QuizTask.Update().Where(
		quiztask.IDEQ(row.ID), quiztask.StatusEQ(row.Status), quiztask.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(quiztask.StatusRunning).SetLeaseUntil(claim).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}
	row.Status = quiztask.StatusRunning
	row.LeaseUntil = claim
	return taskFromRow(row), nil
}

func (s *Store) FinishTask(ctx context.Context, task quiz.Task) error {
	update := s.client.QuizTask.Update().Where(
		quiztask.IDEQ(task.ID), quiztask.StatusEQ(quiztask.StatusRunning), quiztask.LeaseUntilEQ(task.Lease),
	).SetStatus(quiztask.Status(task.Status)).SetErrorMessage(task.Error).SetLeaseUntil(0)
	if task.Quiz != nil {
		update.SetQuiz(task.Quiz)
	}
	_, err := update.Save(ctx)
	return err
}

func taskFromRow(row *ent.QuizTask) *quiz.Task {
	return &quiz.Task{
		ID: row.ID, Request: row.Request, Status: quiz.Status(row.Status),
		Lease: row.LeaseUntil, Quiz: row.Quiz, Error: row.ErrorMessage,
	}
}

func (s *Store) CreateSubmission(ctx context.Context, quizID string, score quiz.Score) (string, error) {
	row, err := s.client.QuizSubmission.Create().SetQuizID(quizID).SetScore(score).Save(ctx)
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

func (s *Store) Submission(ctx context.Context, id string) (*quiz.Submission, error) {
	row, err := s.client.QuizSubmission.Get(ctx, id)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return submissionFromRow(row), nil
}

func (s *Store) ClaimSubmission(ctx context.Context, duration time.Duration) (*quiz.Submission, error) {
	now := time.Now()
	row, err := s.client.QuizSubmission.Query().Where(quizsubmission.Or(
		quizsubmission.StatusEQ(quizsubmission.StatusPending),
		quizsubmission.And(quizsubmission.StatusEQ(quizsubmission.StatusRunning), quizsubmission.LeaseUntilLTE(now.UnixMilli())),
	)).Order(quizsubmission.ByCreatedAt(), quizsubmission.ByID()).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	claim := now.Add(duration).UnixMilli()
	count, err := s.client.QuizSubmission.Update().Where(
		quizsubmission.IDEQ(row.ID), quizsubmission.StatusEQ(row.Status), quizsubmission.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(quizsubmission.StatusRunning).SetLeaseUntil(claim).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}
	row.Status = quizsubmission.StatusRunning
	row.LeaseUntil = claim
	return submissionFromRow(row), nil
}

func (s *Store) FinishSubmission(ctx context.Context, submission quiz.Submission) error {
	update := s.client.QuizSubmission.Update().Where(
		quizsubmission.IDEQ(submission.ID), quizsubmission.StatusEQ(quizsubmission.StatusRunning),
		quizsubmission.LeaseUntilEQ(submission.Lease),
	).SetStatus(quizsubmission.Status(submission.Status)).SetErrorMessage(submission.Error).SetLeaseUntil(0)
	if submission.Feedback != nil {
		update.SetFeedback(submission.Feedback)
	}
	_, err := update.Save(ctx)
	return err
}

func submissionFromRow(row *ent.QuizSubmission) *quiz.Submission {
	return &quiz.Submission{
		ID: row.ID, QuizID: row.QuizID, Status: quiz.Status(row.Status),
		Lease: row.LeaseUntil, Score: row.Score, Feedback: row.Feedback, Error: row.ErrorMessage,
	}
}
