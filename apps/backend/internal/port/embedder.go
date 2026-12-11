package port

import "context"

type Embedder interface {
	Embed(context.Context, []string) ([][]float32, error)
	Fingerprint() string
}
