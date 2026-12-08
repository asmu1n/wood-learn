package semantic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"wood-learn/backend/internal/config"
)

const collections = "/api/v2/tenants/default_tenant/databases/default_database/collections"

type Index struct {
	client       *http.Client
	chromaURL    string
	embeddingURL string
	model        string
	dimensions   int
	apiKey       string
	fingerprint  string
}

func New(cfg config.RAG) *Index {
	base := strings.TrimRight(cfg.Embedding.BaseURL, "/")
	fingerprint := sha256.Sum256(fmt.Appendf(nil, "%s\n%s\n%d", base, cfg.Embedding.Model, cfg.Embedding.Dimensions))
	return &Index{
		client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		chromaURL:    strings.TrimRight(cfg.ChromaURL, "/") + collections,
		embeddingURL: base + "/embeddings",
		model:        cfg.Embedding.Model,
		dimensions:   cfg.Embedding.Dimensions,
		apiKey:       cfg.Embedding.APIKey,
		fingerprint:  fmt.Sprintf("%x", fingerprint),
	}
}

type collection struct {
	ID       string         `json:"id"`
	Metadata map[string]any `json:"metadata"`
}

func collectionName(ownerID, documentID string) string {
	sum := sha256.Sum256([]byte(ownerID + "\x00" + documentID))
	return fmt.Sprintf("wood-doc-%x", sum[:16])
}

func (i *Index) Search(ctx context.Context, ownerID, documentID, query string, chunks []string, limit int) ([]int, error) {
	if len(chunks) == 0 || limit <= 0 || i.apiKey == "" {
		return nil, errors.New("semantic retrieval requires chunks, a positive limit and an embedding key")
	}
	id, err := i.ensureCollection(ctx, ownerID, documentID)
	if err != nil {
		return nil, err
	}
	endpoint := i.chromaURL + "/" + url.PathEscape(id)
	var count int
	if err := i.request(ctx, "Chroma count", http.MethodGet, endpoint+"/count", "", nil, &count); err != nil {
		return nil, err
	}
	if count < 0 || count > len(chunks) {
		return nil, errors.New("Chroma returned an invalid chunk count")
	}
	vector, err := i.embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	if count != len(chunks) {
		if err := i.indexChunks(ctx, endpoint, chunks, count); err != nil {
			return nil, err
		}
	}
	var result struct {
		IDs [][]string `json:"ids"`
	}
	limit = min(limit, len(chunks))
	payload := map[string]any{"query_embeddings": vector, "n_results": limit, "include": []string{}}
	if err := i.request(ctx, "Chroma query", http.MethodPost, endpoint+"/query", "", payload, &result); err != nil {
		return nil, err
	}
	if len(result.IDs) != 1 || len(result.IDs[0]) != limit {
		return nil, errors.New("Chroma returned an incomplete query result")
	}
	positions := make([]int, 0, limit)
	seen := make(map[int]bool, limit)
	for _, chunkID := range result.IDs[0] {
		position, err := strconv.Atoi(chunkID)
		if err != nil || position < 0 || position >= len(chunks) || seen[position] {
			return nil, errors.New("Chroma returned an invalid chunk ID")
		}
		seen[position] = true
		positions = append(positions, position)
	}
	return positions, nil
}

func (i *Index) ensureCollection(ctx context.Context, ownerID, documentID string) (string, error) {
	name := collectionName(ownerID, documentID)
	var result collection
	err := i.request(ctx, "Chroma get collection", http.MethodGet, i.chromaURL+"/"+name, "", nil, &result)
	switch {
	case err == nil:
		if result.Metadata["embedding_fingerprint"] == i.fingerprint && result.ID != "" {
			return result.ID, nil
		}
		if err := i.Delete(ctx, ownerID, documentID); err != nil {
			return "", err
		}
	case !isNotFound(err):
		return "", err
	}
	payload := map[string]any{
		"name":          name,
		"get_or_create": true,
		"metadata":      map[string]string{"embedding_fingerprint": i.fingerprint},
		"configuration": map[string]any{"hnsw": map[string]string{"space": "cosine"}},
	}
	result = collection{}
	if err := i.request(ctx, "Chroma create collection", http.MethodPost, i.chromaURL, "", payload, &result); err != nil {
		return "", err
	}
	if result.ID == "" || result.Metadata["embedding_fingerprint"] != i.fingerprint {
		return "", errors.New("Chroma returned an unexpected collection configuration")
	}
	return result.ID, nil
}

func (i *Index) Delete(ctx context.Context, ownerID, documentID string) error {
	err := i.request(ctx, "Chroma delete collection", http.MethodDelete, i.chromaURL+"/"+collectionName(ownerID, documentID), "", nil, nil)
	if isNotFound(err) {
		return nil
	}
	return err
}

func (i *Index) indexChunks(ctx context.Context, endpoint string, chunks []string, count int) error {
	indexed := make(map[string]bool, count)
	if count > 0 {
		var existing struct {
			IDs []string `json:"ids"`
		}
		payload := map[string]any{"include": []string{}, "limit": len(chunks)}
		if err := i.request(ctx, "Chroma get chunks", http.MethodPost, endpoint+"/get", "", payload, &existing); err != nil {
			return err
		}
		for _, id := range existing.IDs {
			indexed[id] = true
		}
	}
	const batchSize = 10
	for start := 0; start < len(chunks); start += batchSize {
		end := min(start+batchSize, len(chunks))
		inputs := make([]string, 0, end-start)
		ids := make([]string, 0, end-start)
		for position := start; position < end; position++ {
			id := strconv.Itoa(position)
			if !indexed[id] {
				ids = append(ids, id)
				inputs = append(inputs, chunks[position])
			}
		}
		if len(inputs) == 0 {
			continue
		}
		vectors, err := i.embed(ctx, inputs)
		if err != nil {
			return err
		}
		payload := map[string]any{"ids": ids, "embeddings": vectors}
		if err := i.request(ctx, "Chroma upsert", http.MethodPost, endpoint+"/upsert", "", payload, nil); err != nil {
			return err
		}
	}
	return nil
}

func (i *Index) embed(ctx context.Context, inputs []string) ([][]float32, error) {
	payload := map[string]any{"model": i.model, "input": inputs, "dimensions": i.dimensions, "encoding_format": "float"}
	var result struct {
		Data []struct {
			Index     *int      `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := i.request(ctx, "DashScope embeddings", http.MethodPost, i.embeddingURL, i.apiKey, payload, &result); err != nil {
		return nil, err
	}
	if len(result.Data) != len(inputs) {
		return nil, errors.New("DashScope returned an incomplete embedding batch")
	}
	vectors := make([][]float32, len(inputs))
	for _, item := range result.Data {
		if item.Index == nil || *item.Index < 0 || *item.Index >= len(vectors) || vectors[*item.Index] != nil || len(item.Embedding) != i.dimensions {
			return nil, errors.New("DashScope returned an invalid embedding")
		}
		vectors[*item.Index] = item.Embedding
	}
	return vectors, nil
}

type statusError struct {
	operation string
	code      int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s returned HTTP %d", e.operation, e.code)
}

func isNotFound(err error) bool {
	var status *statusError
	return errors.As(err, &status) && status.code == http.StatusNotFound
}

func (i *Index) request(ctx context.Context, operation, method, endpoint, token string, payload, result any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("%s: could not encode request", operation)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("%s: invalid request", operation)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := i.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", operation, ctx.Err())
		}
		return fmt.Errorf("%s: HTTP request failed (%T)", operation, errors.Unwrap(err))
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &statusError{operation: operation, code: res.StatusCode}
	}
	if result == nil {
		_, err := io.Copy(io.Discard, io.LimitReader(res.Body, 8<<20))
		if err != nil {
			return fmt.Errorf("%s: could not read response", operation)
		}
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(result); err != nil {
		return fmt.Errorf("%s: invalid response", operation)
	}
	return nil
}
