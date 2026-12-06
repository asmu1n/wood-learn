package quizimage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/port"
)

type DashScope struct {
	cfg  config.Images
	http *http.Client
}

func NewDashScope(cfg config.Images) *DashScope {
	return &DashScope{cfg: cfg, http: &http.Client{
		Timeout: cfg.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (d *DashScope) GenerateImage(ctx context.Context, prompt string) (port.Image, error) {
	content := []map[string]string{{"text": prompt}}
	messages := []map[string]any{{"role": "user", "content": content}}
	data, err := json.Marshal(map[string]any{
		"model":      d.cfg.Model,
		"input":      map[string]any{"messages": messages},
		"parameters": map[string]any{"size": d.cfg.Size, "n": 1, "watermark": false},
	})
	if err != nil {
		return port.Image{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.cfg.Endpoint, bytes.NewReader(data))
	if err != nil {
		return port.Image{}, err
	}
	req.Header.Set("Authorization", "Bearer "+d.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	raw, err := d.fetch(req, 256*1024)
	if err != nil {
		return port.Image{}, err
	}
	var output struct {
		Output struct {
			Choices []struct {
				Message struct {
					Content []struct {
						Image string `json:"image"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"output"`
	}
	if err := json.Unmarshal(raw, &output); err != nil {
		return port.Image{}, err
	}
	for _, choice := range output.Output.Choices {
		for _, item := range choice.Message.Content {
			if item.Image != "" {
				return d.download(ctx, item.Image)
			}
		}
	}
	return port.Image{}, fmt.Errorf("DashScope response has no image")
}

func (d *DashScope) download(ctx context.Context, rawURL string) (port.Image, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.User != nil || !d.downloadAllowed(parsed) {
		return port.Image{}, fmt.Errorf("image download endpoint is not allowed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return port.Image{}, err
	}
	data, err := d.fetch(req, 12*1024*1024)
	if err != nil {
		return port.Image{}, err
	}
	contentType := http.DetectContentType(data)
	if !port.IsImageContentType(contentType) {
		return port.Image{}, fmt.Errorf("unsupported generated image format")
	}
	return port.Image{Data: data, ContentType: contentType}, nil
}

func (d *DashScope) downloadAllowed(endpoint *url.URL) bool {
	host := strings.ToLower(endpoint.Hostname())
	for _, suffix := range d.cfg.DownloadHosts {
		suffix = strings.ToLower(suffix)
		if host == suffix || (net.ParseIP(suffix) == nil && strings.HasSuffix(host, "."+suffix)) {
			return endpoint.Scheme == "https" ||
				(endpoint.Scheme == "http" && net.ParseIP(host).IsLoopback())
		}
	}
	return false
}

func (d *DashScope) fetch(req *http.Request, limit int64) ([]byte, error) {
	res, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image upstream returned HTTP %d", res.StatusCode)
	}
	output, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(output)) > limit {
		return nil, fmt.Errorf("image upstream response exceeded the size limit")
	}
	return output, nil
}
