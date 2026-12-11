package knowledge

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"

	domain "wood-learn/backend/internal/module/knowledge"
)

type batchEmbedder struct {
	batches chan []string
	release <-chan struct{}
}

func (batchEmbedder) Fingerprint() string { return "fixture" }

func (e batchEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	e.batches <- texts
	select {
	case <-e.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	vectors := make([][]float32, len(texts))
	for i, text := range texts {
		position, err := strconv.Atoi(text)
		if err != nil {
			return nil, err
		}
		vectors[i] = make([]float32, domain.EmbeddingDimensions)
		vectors[i][0] = float32(position)
	}
	return vectors, nil
}

func TestEmbedDocumentRunsThreeBatchesAndPreservesPositions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	batches := make(chan []string, 3)
	release := make(chan struct{})
	embedder := batchEmbedder{batches: batches, release: release}
	runtime := genkit.Init(ctx)
	action := defineEmbedder(runtime, embedder)
	chunks := make([]string, 23)
	for i := range chunks {
		chunks[i] = strconv.Itoa(i)
	}

	checks := make(chan error, 1)
	go func() {
		defer close(release)
		sizes := make(map[string]int)
		for range 3 {
			select {
			case batch := <-batches:
				sizes[batch[0]] = len(batch)
			case <-ctx.Done():
				checks <- ctx.Err()
				return
			}
		}
		if !reflect.DeepEqual(sizes, map[string]int{"0": 10, "10": 10, "20": 3}) {
			checks <- fmt.Errorf("batch sizes = %v", sizes)
			return
		}
		checks <- nil
	}()

	result, err := genkit.Embed(context.WithValue(ctx, documentEmbeddingKey{}, true), runtime, ai.WithEmbedder(action), ai.WithTextDocs(chunks...))
	if checkErr := <-checks; checkErr != nil {
		t.Fatal(checkErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	rows := result.Embeddings
	if len(rows) != len(chunks) {
		t.Fatalf("got %d embedded rows, err = %v", len(rows), err)
	}
	for i, row := range rows {
		if row.Embedding[0] != float32(i) {
			t.Fatalf("row %d has vector[0] %g", i, row.Embedding[0])
		}
	}
}
