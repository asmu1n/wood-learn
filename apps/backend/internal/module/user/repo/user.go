package repo

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	entsql "entgo.io/ent/dialect/sql"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/quizsubmission"
	userent "wood-learn/backend/ent/user"
	"wood-learn/backend/ent/usersession"
	"wood-learn/backend/internal/infra/database"
	"wood-learn/backend/internal/module/user"
)

type UserRepository struct {
	db database.Clients
}

var _ user.Repository = (*UserRepository)(nil)

func NewUserRepository(db database.Clients) *UserRepository {
	return &UserRepository{db: db}
}

func (s *UserRepository) FindOrCreateUser(ctx context.Context, identity user.WeChatIdentity) (string, error) {
	data, err := json.Marshal(identity)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	subject := hex.EncodeToString(hash[:])
	query := s.db.Cli(ctx).User.Query().Where(userent.WechatSubjectEQ(subject))
	id, err := query.OnlyID(ctx)
	if !ent.IsNotFound(err) {
		return id, err
	}
	id, err = s.db.Cli(ctx).User.Create().SetWechatSubject(subject).
		OnConflict(entsql.ConflictColumns(userent.FieldWechatSubject), entsql.DoNothing()).
		ID(ctx)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return query.OnlyID(ctx)
}

func (s *UserRepository) CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	return s.db.Cli(ctx).UserSession.Create().SetID(tokenHash).SetUserID(userID).SetExpiresAt(expiresAt).Exec(ctx)
}

func (s *UserRepository) SessionUser(ctx context.Context, tokenHash string, now time.Time) (string, error) {
	session, err := s.db.Cli(ctx).UserSession.Query().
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

func (s *UserRepository) Profile(ctx context.Context, id string) (user.Profile, error) {
	account, err := s.db.Cli(ctx).User.Query().Where(userent.IDEQ(id)).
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

	err = s.db.Cli(ctx).QuizSubmission.Query().Where(quizsubmission.OwnerIDEQ(id)).Aggregate(
		ent.As(ent.Count(), "submission_count"),
		ent.As(database.SumOrZero(quizsubmission.FieldExperienceGained), "total_xp"),
		ent.As(database.SumOrZero(quizsubmission.FieldCorrectCount), "correct_count"),
		ent.As(database.SumOrZero(quizsubmission.FieldQuestionCount), "question_count"),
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

func (s *UserRepository) UpdateProfile(ctx context.Context, id string, patch user.ProfilePatch) error {
	return s.db.Cli(ctx).User.UpdateOneID(id).SetNillableNickname(patch.Nickname).
		SetNillableAvatarURL(patch.AvatarURL).Exec(ctx)
}

var _ user.OwnerLocker = (*UserRepository)(nil)

// LockOwner 在调用方写事务结束前持有用户行锁，让同一用户的配额和文档检查顺序执行。
func (s *UserRepository) LockOwner(ctx context.Context, ownerID string) error {
	client, err := s.db.WriteClient(ctx)
	if err != nil {
		return err
	}
	_, err = client.User.Query().Where(userent.IDEQ(ownerID)).Unique(false).ForUpdate().OnlyID(ctx)
	return err
}
