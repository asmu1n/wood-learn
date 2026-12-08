package middleware

import (
	"context"
	"strings"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/pkg/response"
)

const userKey = "woodlearn.auth.user"

type Authenticator interface {
	Authenticate(ctx context.Context, token string) (string, error)
}

// AuthRequired 校验 Bearer 会话，并把用户 ID 写入请求上下文。
func AuthRequired(authenticator Authenticator) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			parts := strings.Fields(c.Request().Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				return response.NewBizError(response.NotLogin)
			}
			id, err := authenticator.Authenticate(c.Request().Context(), parts[1])
			if err != nil {
				return err
			}
			if id == "" {
				return response.NewBizError(response.NotLogin)
			}
			c.Set(userKey, id)
			c.Response().Header().Set("Cache-Control", "no-store")
			return next(c)
		}
	}
}

// GetLoginUserID 读取当前登录用户，缺少身份时返回未登录错误。
func GetLoginUserID(c *echo.Context) (string, error) {
	id, _ := c.Get(userKey).(string)
	if id == "" {
		return "", response.NewBizError(response.NotLogin)
	}
	return id, nil
}
