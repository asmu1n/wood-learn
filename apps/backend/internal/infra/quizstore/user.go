package quizstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-sql-driver/mysql"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/quizsubmission"
	userent "wood-learn/backend/ent/user"
	"wood-learn/backend/ent/usersession"
	"wood-learn/backend/internal/module/user"
)

func (s *Store) FindOrCreateUser(ctx context.Context, identity user.WeChatIdentity) (string, error) {
	data, err := json.Marshal(identity)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	subject := hex.EncodeToString(hash[:])
	query := s.client.User.Query().Where(userent.WechatSubjectEQ(subject))
	id, err := query.OnlyID(ctx)
	if !ent.IsNotFound(err) {
		return id, err
	}
	row, err := s.client.User.Create().SetWechatSubject(subject).Save(ctx)
	if err == nil {
		return row.ID, nil
	}
	if !duplicateKey(err) {
		return "", err
	}
	return query.OnlyID(ctx)
}

func (s *Store) CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	return s.client.UserSession.Create().SetID(tokenHash).SetUserID(userID).SetExpiresAt(expiresAt).Exec(ctx)
}

func (s *Store) SessionUser(ctx context.Context, tokenHash string, now time.Time) (string, error) {
	session, err := s.client.UserSession.Query().
		Where(usersession.IDEQ(tokenHash), usersession.ExpiresAtGT(now)).
		Only(ctx)
	if ent.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return session.UserID, nil
}

func (s *Store) Profile(ctx context.Context, id string) (user.Profile, error) {
	account, err := s.client.User.Query().Where(userent.IDEQ(id)).
		Select(userent.FieldID, userent.FieldNickname, userent.FieldAvatarURL).Only(ctx)
	if err != nil {
		return user.Profile{}, err
	}
	totals := []struct {
		SubmissionCount int `json:"submission_count"`
		TotalXP         int `json:"total_xp"`
		CorrectCount    int `json:"correct_count"`
		QuestionCount   int `json:"question_count"`
		AverageAccuracy int `json:"average_accuracy"`
	}{}

	err = s.client.QuizSubmission.Query().Where(quizsubmission.OwnerIDEQ(id)).Aggregate(
		ent.As(ent.Count(), "submission_count"),
		ent.As(sumOrZero(quizsubmission.FieldExperienceGained), "total_xp"),
		ent.As(sumOrZero(quizsubmission.FieldCorrectCount), "correct_count"),
		ent.As(sumOrZero(quizsubmission.FieldQuestionCount), "question_count"),
		ent.As(func(selector *entsql.Selector) string {
			return "COALESCE(ROUND(AVG(100.0 * " + selector.C(quizsubmission.FieldCorrectCount) +
				" / NULLIF(" + selector.C(quizsubmission.FieldQuestionCount) + ", 0))), 0)"
		}, "average_accuracy"),
	).Scan(ctx, &totals)
	if err != nil {
		return user.Profile{}, err
	}
	total := totals[0]
	return user.Profile{
		ID: id, Nickname: account.Nickname, AvatarURL: account.AvatarURL,
		TotalXP: total.TotalXP, SubmissionCount: total.SubmissionCount, AverageAccuracy: total.AverageAccuracy,
		CorrectCount: total.CorrectCount, QuestionCount: total.QuestionCount,
	}, nil
}

func (s *Store) UpdateProfile(ctx context.Context, id string, patch user.ProfilePatch) error {
	return s.client.User.UpdateOneID(id).SetNillableNickname(patch.Nickname).
		SetNillableAvatarURL(patch.AvatarURL).Exec(ctx)
}

func sumOrZero(field string) ent.AggregateFunc {
	return func(selector *entsql.Selector) string {
		return "COALESCE(" + entsql.Sum(selector.C(field)) + ", 0)"
	}
}

// Lock the owner before making a decision that depends on their current resources.
func lockOwner(ctx context.Context, tx *ent.Tx, ownerID string) error {
	_, err := tx.User.Query().Where(userent.IDEQ(ownerID)).Unique(false).ForUpdate().OnlyID(ctx)
	return err
}

func duplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
