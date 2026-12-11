package port

import (
	"context"
	"io"
)

type ImageStore interface {
	PutImage(context.Context, string, Image) (storedKey string, err error)
	OpenImage(context.Context, string) (io.ReadCloser, string, error)
}
