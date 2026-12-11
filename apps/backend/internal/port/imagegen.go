package port

import (
	"context"
)

type Image struct {
	Data        []byte
	ContentType string
}

type ImageGenerator interface {
	GenerateImage(context.Context, string) (Image, error)
}
