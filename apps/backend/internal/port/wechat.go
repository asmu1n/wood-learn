package port

import (
	"context"

	"wood-learn/backend/internal/module/user"
)

type WeChatLogin interface {
	ExchangeCode(context.Context, string) (user.WeChatIdentity, error)
}
