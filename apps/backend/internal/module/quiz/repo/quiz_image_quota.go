package repo

import (
	"context"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/imagegrant"
	"wood-learn/backend/internal/infra/database"
	"wood-learn/backend/internal/module/quiz"
)

func (s *QuizRepository) FindImageGrant(ctx context.Context, taskID string) (*quiz.ImageGrant, error) {
	row, err := s.db.Cli(ctx).ImageGrant.Get(ctx, taskID)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &quiz.ImageGrant{
		TaskID: row.ID, OwnerID: row.OwnerID, Day: row.QuotaDay, Granted: row.Granted,
	}, nil
}

func (s *QuizRepository) UsedImageGrants(ctx context.Context, ownerID, day string) (int, error) {
	return s.db.Cli(ctx).ImageGrant.Query().Where(
		imagegrant.OwnerIDEQ(ownerID), imagegrant.QuotaDayEQ(day),
	).Aggregate(database.SumOrZero(imagegrant.FieldGranted)).Int(ctx)
}

func (s *QuizRepository) CreateImageGrant(ctx context.Context, grant quiz.ImageGrant) error {
	return s.db.Cli(ctx).ImageGrant.Create().SetID(grant.TaskID).SetOwnerID(grant.OwnerID).
		SetQuotaDay(grant.Day).SetGranted(grant.Granted).Exec(ctx)
}
