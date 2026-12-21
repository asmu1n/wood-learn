package imagegen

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

// DashScopeImageGenerator 调用百炼生成图片并下载图片内容。
type DashScopeImageGenerator struct {
	cfg  config.Images
	http *http.Client
}

type imageRequest struct {
	Input      imageInput      `json:"input"`
	Model      string          `json:"model"`
	Parameters imageParameters `json:"parameters"`
}

type imageInput struct {
	Messages []imageRequestMessage `json:"messages"`
}

type imageRequestMessage struct {
	Content []imageRequestContent `json:"content"`
	Role    string                `json:"role"`
}

type imageRequestContent struct {
	Text string `json:"text"`
}

type imageParameters struct {
	N         int    `json:"n"`
	Size      string `json:"size"`
	Watermark bool   `json:"watermark"`
}

type imageResponse struct {
	Output imageOutput `json:"output"`
}

type imageOutput struct {
	Choices []imageChoice `json:"choices"`
}

type imageChoice struct {
	Message imageMessage `json:"message"`
}

type imageMessage struct {
	Content []imageContent `json:"content"`
}

type imageContent struct {
	Image string `json:"image"`
}

func NewImageGenerator(cfg config.Images) *DashScopeImageGenerator {
	return &DashScopeImageGenerator{cfg: cfg, http: &http.Client{
		Timeout: cfg.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (d *DashScopeImageGenerator) GenerateImage(ctx context.Context, prompt string) (port.Image, error) {
	data, err := json.Marshal(imageRequest{
		Model: d.cfg.Model,
		Input: imageInput{Messages: []imageRequestMessage{
			{Role: "user", Content: []imageRequestContent{{Text: prompt}}},
		}},
		Parameters: imageParameters{N: 1, Size: d.cfg.Size, Watermark: false},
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
	var response imageResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return port.Image{}, err
	}
	for _, choice := range response.Output.Choices {
		for _, item := range choice.Message.Content {
			if item.Image != "" {
				return d.download(ctx, item.Image)
			}
		}
	}
	return port.Image{}, fmt.Errorf("DashScope response has no image")
}

func (d *DashScopeImageGenerator) download(ctx context.Context, rawURL string) (port.Image, error) {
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
	if !isImageContentType(contentType) {
		return port.Image{}, fmt.Errorf("unsupported generated image format")
	}
	return port.Image{Data: data, ContentType: contentType}, nil
}

func (d *DashScopeImageGenerator) downloadAllowed(endpoint *url.URL) bool {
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

func (d *DashScopeImageGenerator) fetch(req *http.Request, limit int64) ([]byte, error) {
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

func isImageContentType(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
		return true
	default:
		return false
	}
}
