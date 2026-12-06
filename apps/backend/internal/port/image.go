package port

import (
	"context"
	"io"
)

type Image struct {
	Data        []byte
	ContentType string
}

type ImageGenerator interface {
	GenerateImage(context.Context, string) (Image, error)
}

type ImageStore interface {
	PutImage(context.Context, string, Image) (storedKey string, err error)
	OpenImage(context.Context, string) (io.ReadCloser, string, error)
}

func IsImageContentType(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
		return true
	default:
		return false
	}
}
