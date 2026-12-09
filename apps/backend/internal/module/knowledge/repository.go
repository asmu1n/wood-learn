package knowledge

import (
	"context"
	"time"
)

type Repository interface {
	CreateDocument(ctx context.Context, ownerID, name, kind string, payload []byte) (*Document, error)
	OwnedDocument(ctx context.Context, ownerID, id string) (*Document, error)
	ListDocuments(ctx context.Context, ownerID string, page, pageSize int) ([]Document, error)
	CountDocuments(ctx context.Context, ownerID string) (int, error)
	LockDocument(ctx context.Context, ownerID, id string) error
	LockReadyDocument(ctx context.Context, ownerID, id string) error
	DeleteDocument(ctx context.Context, ownerID, id string) error
	ClaimDocument(context.Context, time.Duration) (*ParseJob, error)
	FinishDocument(context.Context, ParseJob, []string, string) error
}
