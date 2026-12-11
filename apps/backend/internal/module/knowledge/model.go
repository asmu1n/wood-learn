package knowledge

import "time"

const (
	Pending    = "pending"
	Processing = "processing"
	Ready      = "ready"
	Failed     = "failed"
	MaxBytes   = 10 * 1024 * 1024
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
	EmbeddingStatus      string    `json:"-"`
	ChunkCount           int       `json:"chunkCount"`
	Error                string    `json:"error,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
}

type ParseJob struct {
	ID      string
	Kind    string
	Lease   int64
	Payload []byte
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

type Source struct {
	DocumentID string `json:"documentId"`
	FileName   string `json:"fileName"`
	ChunkCount int    `json:"chunkCount"`
}

const EmbeddingDimensions = 1024
