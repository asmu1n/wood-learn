package objectstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/port"
)

type R2 struct {
	client    *s3.Client
	bucket    string
	keyPrefix string
}

func NewR2(cfg config.R2) *R2 {
	client := s3.New(s3.Options{
		Region:       "auto",
		BaseEndpoint: aws.String(cfg.APIEndpoint()),
		Credentials: aws.NewCredentialsCache(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		),
		UsePathStyle: true,
		HTTPClient: &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &R2{client: client, bucket: cfg.Bucket, keyPrefix: strings.Trim(cfg.KeyPrefix, "/")}
}

func (s *R2) PutImage(ctx context.Context, key string, img port.Image) (string, error) {
	if s.keyPrefix != "" {
		key = s.keyPrefix + "/" + key
	}
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          bytes.NewReader(img.Data),
		ContentType:   aws.String(img.ContentType),
		ContentLength: aws.Int64(int64(len(img.Data))),
	})
	if err != nil {
		return "", fmt.Errorf("r2 put image: %w", err)
	}
	return key, nil
}

func (s *R2) OpenImage(ctx context.Context, key string) (io.ReadCloser, string, error) {
	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, "", fmt.Errorf("r2 get image: %w", err)
	}
	contentType := aws.ToString(output.ContentType)
	if !isImageContentType(contentType) {
		output.Body.Close()
		return nil, "", fmt.Errorf("stored object has an unsupported content type")
	}
	return output.Body, contentType, nil
}

func isImageContentType(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
		return true
	default:
		return false
	}
}
