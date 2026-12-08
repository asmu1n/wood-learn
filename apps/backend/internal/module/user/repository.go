package user

import (
	"context"
	"time"
)

type Repository interface {
	FindOrCreateUser(context.Context, WeChatIdentity) (string, error)
	CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	SessionUser(ctx context.Context, tokenHash string, now time.Time) (string, error)
	Profile(context.Context, string) (Profile, error)
	UpdateProfile(ctx context.Context, id string, patch ProfilePatch) error
}

type OwnerLocker interface {
	LockOwner(ctx context.Context, ownerID string) error
}
