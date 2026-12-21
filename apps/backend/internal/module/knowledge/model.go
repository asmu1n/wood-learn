package knowledge

import "time"

const (
	Pending          = "pending"
	MaxIndexFailures = 3
	Ready            = "ready"

	MaxBytes = 10 * 1024 * 1024
)

type Document struct {
	ID                   string    `json:"documentId"`
	FileName             string    `json:"fileName"`
	FileType             string    `json:"fileType"`
	Size                 int       `json:"size"`
	Status               string    `json:"status"`
	Chunks               []string  `json:"-"`
	PublishedIndexRunID  string    `json:"-"`
	EmbeddingFingerprint string    `json:"-"`
	RetryExhausted       bool      `json:"retryExhausted"`
	ChunkCount           int       `json:"chunkCount"`
	Error                string    `json:"error,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
}

type EmbeddingJob struct {
	RunID       string
	DocumentID  string
	OwnerID     string
	Fingerprint string
	Chunks      []string
	Lease       int64
	Failures    int
}

// 文档源数据
type Source struct {
	DocumentID string `json:"documentId"`
	FileName   string `json:"fileName"`
	ChunkCount int    `json:"chunkCount"`
}

const EmbeddingDimensions = 1024
