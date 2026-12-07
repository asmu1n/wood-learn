package knowledge

import (
	"context"
	"errors"
	"time"
)

const (
	Pending    = "pending"
	Processing = "processing"
	Ready      = "ready"
	Failed     = "failed"
	MaxBytes   = 10 * 1024 * 1024
)

var (
	ErrDocumentLimit    = errors.New("document limit reached")
	ErrDocumentMissing  = errors.New("document not found")
	ErrDocumentNotReady = errors.New("document is not ready")
	ErrDocumentInUse    = errors.New("document has an active quiz task")
)

type Document struct {
	ID         string    `json:"documentId"`
	FileName   string    `json:"fileName"`
	FileType   string    `json:"fileType"`
	Size       int       `json:"size"`
	Status     string    `json:"status"`
	Chunks     []string  `json:"-"`
	ChunkCount int       `json:"chunkCount"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type ParseJob struct {
	ID      string
	Kind    string
	Lease   int64
	Payload []byte
}

type Source struct {
	DocumentID string `json:"documentId"`
	FileName   string `json:"fileName"`
	ChunkCount int    `json:"chunkCount"`
}

type Repository interface {
	CreateDocument(ctx context.Context, ownerID, name, kind string, payload []byte, limit int) (*Document, error)
	OwnedDocument(ctx context.Context, ownerID, id string) (*Document, error)
	ListDocuments(ctx context.Context, ownerID string, page, pageSize int) ([]Document, error)
	DeleteDocument(ctx context.Context, ownerID, id string, cleanup func(context.Context) error) error
	ClaimDocument(context.Context, time.Duration) (*ParseJob, error)
	FinishDocument(context.Context, ParseJob, []string, string) error
}
