package quiz

import (
	"context"
	"errors"

	domain "wood-learn/backend/internal/module/quiz"
	userdomain "wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/port"
)

type ImageQuota struct {
	grants   domain.ImageGrants
	tx       port.TxManager
	userrepo userdomain.Repository
}

func NewImageQuota(grants domain.ImageGrants, tx port.TxManager, userrepo userdomain.Repository) *ImageQuota {
	return &ImageQuota{grants: grants, tx: tx, userrepo: userrepo}
}

// ReserveImages 持有用户行锁检查并写入配图额度，同一任务重试时沿用已保存的授权。
func (q *ImageQuota) ReserveImages(ctx context.Context, ownerID, taskID, day string, requested, limit int) (int, error) {
	var granted int
	err := q.tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
		if err := q.userrepo.LockOwner(ctx, ownerID); err != nil {
			return err
		}
		previous, err := q.grants.FindImageGrant(ctx, taskID)
		if err != nil {
			return err
		}
		if previous != nil {
			if previous.OwnerID != ownerID {
				return errors.New("image reservation owner mismatch")
			}
			granted = min(requested, previous.Granted)
			return nil
		}

		used, err := q.grants.UsedImageGrants(ctx, ownerID, day)
		if err != nil {
			return err
		}
		granted = min(requested, max(0, limit-used))
		if granted == 0 {
			return nil
		}
		return q.grants.CreateImageGrant(ctx, domain.ImageGrant{
			TaskID: taskID, OwnerID: ownerID, Day: day, Granted: granted,
		})
	})
	if err != nil {
		return 0, err
	}
	return granted, nil
}
