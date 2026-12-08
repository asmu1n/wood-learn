package embedding

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/module/knowledge"
)

type DashScope struct {
	client      *http.Client
	url         string
	model       string
	key         string
	fingerprint string
}

func NewDashScope(cfg config.RAG) *DashScope {
	base := strings.TrimRight(cfg.Embedding.BaseURL, "/")
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\n%s\n%d", base, cfg.Embedding.Model, knowledge.EmbeddingDimensions))
	return &DashScope{
		client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		url:         base + "/embeddings",
		model:       cfg.Embedding.Model,
		key:         cfg.Embedding.APIKey,
		fingerprint: fmt.Sprintf("%x", sum),
	}
}

func (d *DashScope) Fingerprint() string { return d.fingerprint }

func (d *DashScope) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	payload, err := json.Marshal(struct {
		Model      string   `json:"model"`
		Input      []string `json:"input"`
		Dimensions int      `json:"dimensions"`
		Format     string   `json:"encoding_format"`
	}{d.model, inputs, knowledge.EmbeddingDimensions, "float"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("invalid DashScope embedding request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+d.key)
	res, err := d.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("DashScope embedding request failed (%T)", errors.Unwrap(err))
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("DashScope embeddings returned HTTP %d", res.StatusCode)
	}
	var result struct {
		Data []struct {
			Index     *int      `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&result); err != nil {
		return nil, errors.New("invalid DashScope embedding response")
	}
	if len(result.Data) != len(inputs) {
		return nil, errors.New("DashScope returned an incomplete embedding batch")
	}

	vectors := make([][]float32, len(inputs))
	for _, item := range result.Data {
		if item.Index == nil || *item.Index < 0 || *item.Index >= len(vectors) ||
			vectors[*item.Index] != nil || len(item.Embedding) != knowledge.EmbeddingDimensions {
			return nil, errors.New("DashScope returned an invalid embedding")
		}
		vectors[*item.Index] = item.Embedding
	}
	return vectors, nil
}
