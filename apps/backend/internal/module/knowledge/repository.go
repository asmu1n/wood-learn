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
}

type DocumentJobs interface {
	ClaimDocument(ctx context.Context, duration time.Duration) (*ParseJob, error)
	FinishDocument(ctx context.Context, job ParseJob, chunks []string, failure string) (bool, error)
	ClaimEmbedding(ctx context.Context, documentID, fingerprint string, duration time.Duration) (*EmbeddingJob, error)
	FinishEmbedding(ctx context.Context, job EmbeddingJob, status string, failures int, retryAt time.Time) (bool, error)
}
