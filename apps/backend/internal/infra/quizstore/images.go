package quizstore

import (
	"context"
	"fmt"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/imagegrant"
)

func (s *Store) ReserveImages(ctx context.Context, ownerID, taskID, day string, requested, limit int) (int, error) {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// Serialize quota allocation per owner, including across backend processes.
	if err := lockOwner(ctx, tx, ownerID); err != nil {
		return 0, err
	}
	previous, err := tx.ImageGrant.Get(ctx, taskID)
	if err == nil {
		if previous.OwnerID != ownerID {
			return 0, fmt.Errorf("image reservation owner mismatch")
		}
		return min(requested, previous.Granted), tx.Commit()
	}
	if !ent.IsNotFound(err) {
		return 0, err
	}

	used, err := tx.ImageGrant.Query().Where(
		imagegrant.OwnerIDEQ(ownerID), imagegrant.QuotaDayEQ(day),
	).Aggregate(sumOrZero(imagegrant.FieldGranted)).Int(ctx)
	if err != nil {
		return 0, err
	}
	granted := min(requested, max(0, limit-used))
	if granted > 0 {
		if err := tx.ImageGrant.Create().SetID(taskID).SetOwnerID(ownerID).
			SetQuotaDay(day).SetGranted(granted).Exec(ctx); err != nil {
			return 0, err
		}
	}
	return granted, tx.Commit()
}
