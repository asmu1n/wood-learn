package user

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidLoginCode = errors.New("invalid WeChat login code")
	ErrLoginUnavailable = errors.New("WeChat login is unavailable")
)

type WeChatIdentity struct {
	AppID  string
	OpenID string
}

type Profile struct {
	ID              string `json:"id"`
	Nickname        string `json:"nickname"`
	AvatarURL       string `json:"avatarUrl"`
	AverageAccuracy int    `json:"averageAccuracy"`
	TotalXP         int    `json:"totalXp"`
	SubmissionCount int    `json:"submissionCount"`
	CorrectCount    int    `json:"correctCount"`
	QuestionCount   int    `json:"questionCount"`
}

type ProfilePatch struct {
	Nickname  *string `json:"nickname"`
	AvatarURL *string `json:"avatarUrl"`
}

type Repository interface {
	FindOrCreateUser(context.Context, WeChatIdentity) (string, error)
	CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	SessionUser(ctx context.Context, tokenHash string, now time.Time) (string, error)
	Profile(context.Context, string) (Profile, error)
	UpdateProfile(ctx context.Context, id string, patch ProfilePatch) error
}
