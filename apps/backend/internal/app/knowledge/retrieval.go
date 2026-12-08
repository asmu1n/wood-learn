package knowledge

import (
	"context"
	"errors"

	domain "wood-learn/backend/internal/module/knowledge"
)

type Embedder interface {
	Embed(context.Context, []string) ([][]float32, error)
	Fingerprint() string
}

type EmbeddingIndex interface {
	Positions(ctx context.Context, ownerID, documentID, fingerprint string) ([]int, error)
	Save(ctx context.Context, ownerID, documentID, fingerprint string, embeddings []domain.ChunkEmbedding) error
	Nearest(ctx context.Context, ownerID, documentID, fingerprint string, vector []float32, limit int) ([]int, error)
}

type Retriever struct {
	embedder Embedder
	index    EmbeddingIndex
}

func NewRetriever(embedder Embedder, index EmbeddingIndex) *Retriever {
	return &Retriever{embedder: embedder, index: index}
}

// Search 先按当前 Embedding 指纹补齐缺失的向量，再对文档片段排序。
func (r *Retriever) Search(ctx context.Context, ownerID, documentID, query string, chunks []string, limit int) ([]int, error) {
	if len(chunks) == 0 || limit <= 0 {
		return nil, errors.New("semantic retrieval requires chunks and a positive limit")
	}
	queryEmbedding, err := r.embedder.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	fingerprint := r.embedder.Fingerprint()
	positions, err := r.index.Positions(ctx, ownerID, documentID, fingerprint)
	if err != nil {
		return nil, err
	}
	if len(positions) != len(chunks) {
		if err := r.indexMissing(ctx, ownerID, documentID, fingerprint, chunks, positions); err != nil {
			return nil, err
		}
	}
	limit = min(limit, len(chunks))
	nearest, err := r.index.Nearest(ctx, ownerID, documentID, fingerprint, queryEmbedding[0], limit)
	if err != nil {
		return nil, err
	}
	if len(nearest) != limit {
		return nil, errors.New("incomplete semantic search result")
	}
	for _, position := range nearest {
		if position < 0 || position >= len(chunks) {
			return nil, errors.New("invalid semantic search position")
		}
	}
	return nearest, nil
}

func (r *Retriever) indexMissing(ctx context.Context, ownerID, documentID, fingerprint string, chunks []string, positions []int) error {
	indexed := make(map[int]bool, len(positions))
	for _, position := range positions {
		indexed[position] = true
	}

	const batchSize = 10
	for start := 0; start < len(chunks); start += batchSize {
		inputs := make([]string, 0, batchSize)
		batch := make([]domain.ChunkEmbedding, 0, batchSize)
		for position := start; position < min(start+batchSize, len(chunks)); position++ {
			if !indexed[position] {
				inputs = append(inputs, chunks[position])
				batch = append(batch, domain.ChunkEmbedding{Position: position})
			}
		}
		if len(inputs) == 0 {
			continue
		}
		vectors, err := r.embedder.Embed(ctx, inputs)
		if err != nil {
			return err
		}
		for i := range batch {
			batch[i].Values = vectors[i]
		}
		if err := r.index.Save(ctx, ownerID, documentID, fingerprint, batch); err != nil {
			return err
		}
	}
	return nil
}
