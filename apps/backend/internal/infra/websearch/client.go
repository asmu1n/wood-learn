package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/port"
)

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(cfg config.Tavily) *Client {
	return &Client{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:  cfg.APIKey,
		http: &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type result struct {
	URL        string `json:"url"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	RawContent string `json:"raw_content"`
}

func (c *Client) Search(ctx context.Context, query string) ([]port.WebArticle, error) {
	payload := struct {
		Query       string `json:"query"`
		SearchDepth string `json:"search_depth"`
		MaxResults  int    `json:"max_results"`
	}{Query: query, SearchDepth: "basic", MaxResults: 3}
	results, err := c.fetch(ctx, "/search", payload)
	if err != nil {
		return nil, err
	}
	articles := make([]port.WebArticle, 0, len(results))
	for _, result := range results {
		articles = append(articles, port.WebArticle{URL: result.URL, Title: result.Title, Text: result.Content})
	}
	return articles, nil
}

func (c *Client) Extract(ctx context.Context, urls []string) ([]port.WebArticle, error) {
	payload := struct {
		URLs         []string `json:"urls"`
		ExtractDepth string   `json:"extract_depth"`
		Format       string   `json:"format"`
	}{URLs: urls, ExtractDepth: "basic", Format: "text"}
	results, err := c.fetch(ctx, "/extract", payload)
	if err != nil {
		return nil, err
	}
	articles := make([]port.WebArticle, 0, len(results))
	for _, result := range results {
		articles = append(articles, port.WebArticle{URL: result.URL, Title: result.Title, Text: result.RawContent})
	}
	return articles, nil
}

func (c *Client) fetch(ctx context.Context, path string, payload any) ([]result, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Tavily %s returned HTTP %d", path, resp.StatusCode)
	}
	const limit = 2 * 1024 * 1024
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("Tavily response exceeded %d bytes", limit)
	}
	var body struct {
		Results []result `json:"results"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	return body.Results, nil
}
