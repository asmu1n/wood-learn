package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	entsql "entgo.io/ent/dialect/sql"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/quizsubmission"
	"wood-learn/backend/ent/quiztask"
	"wood-learn/backend/internal/module/quiz"
)

func (s *QuizRepository) SaveSubmission(ctx context.Context, submission quiz.Submission) (*quiz.Submission, bool, error) {
	// The score, history entry and XP award share one row and one insert.
	create := s.db.Cli(ctx).QuizSubmission.Create().
		SetOwnerID(submission.OwnerID).
		SetQuizID(submission.QuizID).
		SetIdempotencyKey(submission.IdempotencyKey).
		SetScore(submission.Score).
		SetCorrectCount(submission.Score.CorrectCount).
		SetQuestionCount(submission.Score.QuestionCount).
		SetExperienceGained(submission.ExperienceGained).
		SetCreatedAt(time.Now().UTC().Truncate(time.Second))
	create.OnConflict(entsql.ConflictColumns(quizsubmission.FieldOwnerID, quizsubmission.FieldIdempotencyKey), entsql.DoNothing())
	row, err := create.Save(ctx)
	if err == nil {
		return submissionFromRow(row), true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	row, err = s.db.Cli(ctx).QuizSubmission.Query().Where(
		quizsubmission.OwnerIDEQ(submission.OwnerID),
		quizsubmission.IdempotencyKeyEQ(submission.IdempotencyKey),
	).Only(ctx)
	if err != nil {
		return nil, false, err
	}
	return submissionFromRow(row), false, nil
}

func (s *QuizRepository) OwnedSubmission(ctx context.Context, ownerID, id string) (*quiz.Submission, error) {
	row, err := s.db.Cli(ctx).QuizSubmission.Query().
		Where(quizsubmission.IDEQ(id), quizsubmission.OwnerIDEQ(ownerID)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return submissionFromRow(row), nil
}

func (s *QuizRepository) History(ctx context.Context, ownerID string, page, pageSize int) (quiz.HistoryPage, error) {
	result := quiz.HistoryPage{Page: page, PageSize: pageSize, Items: []quiz.HistoryItem{}}
	client, err := s.db.SnapshotClient(ctx)
	if err != nil {
		return result, err
	}
	query := client.QuizSubmission.Query().Where(quizsubmission.OwnerIDEQ(ownerID))
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return result, err
	}
	rows, err := query.
		Order(quizsubmission.ByCreatedAt(entsql.OrderDesc()), quizsubmission.ByID(entsql.OrderDesc())).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		WithQuiz(func(query *ent.QuizTaskQuery) {
			query.Select(quiztask.FieldID, quiztask.FieldQuiz)
		}).
		All(ctx)
	if err != nil {
		return result, err
	}
	result.Total = total
	for _, row := range rows {
		result.Items = append(result.Items, quiz.HistoryItem{
			SubmissionID: row.ID, QuizID: row.QuizID, Title: row.Edges.Quiz.Quiz.Title,
			CorrectCount: row.CorrectCount, QuestionCount: row.QuestionCount,
			ExperienceGained: row.ExperienceGained, ReportStatus: quiz.Status(row.Status), CreatedAt: row.CreatedAt.UTC(),
		})
	}
	return result, nil
}

func (s *QuizRepository) ClaimSubmission(ctx context.Context, duration time.Duration) (*quiz.Submission, error) {
	now := time.Now()
	row, err := s.db.Cli(ctx).QuizSubmission.Query().Where(quizsubmission.Or(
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
	count, err := s.db.Cli(ctx).QuizSubmission.Update().Where(
		quizsubmission.IDEQ(row.ID), quizsubmission.StatusEQ(row.Status), quizsubmission.LeaseUntilEQ(row.LeaseUntil),
	).SetStatus(quizsubmission.StatusRunning).SetLeaseUntil(claim).Save(ctx)
	if err != nil || count == 0 {
		return nil, err
	}
	row.Status = quizsubmission.StatusRunning
	row.LeaseUntil = claim
	return submissionFromRow(row), nil
}

func (s *QuizRepository) FinishSubmission(ctx context.Context, submission quiz.Submission) error {
	update := s.db.Cli(ctx).QuizSubmission.Update().Where(
		quizsubmission.IDEQ(submission.ID), quizsubmission.StatusEQ(quizsubmission.StatusRunning),
		quizsubmission.LeaseUntilEQ(submission.Lease),
	).SetStatus(quizsubmission.Status(submission.Status)).SetErrorMessage(submission.Error).SetLeaseUntil(0)
	if submission.Feedback != nil {
		update.SetFeedback(submission.Feedback)
	}
	count, err := update.Save(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("failed to finish submission %s: missing submission, changed status or lost lease", submission.ID)
	}
	return nil
}

func submissionFromRow(row *ent.QuizSubmission) *quiz.Submission {
	return &quiz.Submission{
		ID: row.ID, OwnerID: row.OwnerID, QuizID: row.QuizID, IdempotencyKey: row.IdempotencyKey,
		ExperienceGained: row.ExperienceGained, CreatedAt: row.CreatedAt.UTC(), Status: quiz.Status(row.Status),
		Lease: row.LeaseUntil, Score: row.Score, Feedback: row.Feedback, Error: row.ErrorMessage,
	}
}
