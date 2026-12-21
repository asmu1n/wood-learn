package port

import "context"

type Parser interface {
	Text(context.Context, string, []byte) (string, error)
}
