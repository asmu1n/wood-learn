package auth

import (
	"strings"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/app/user"
	"wood-learn/backend/internal/pkg/response"
)

const userKey = "woodlearn.auth.user"

func Require(service *user.Service) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			parts := strings.Fields(c.Request().Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				return response.NewBizError(response.NotLogin)
			}
			id, err := service.Authenticate(c.Request().Context(), parts[1])
			if err != nil {
				return err
			}
			c.Set(userKey, id)
			c.Response().Header().Set("Cache-Control", "no-store")
			return next(c)
		}
	}
}

func UserID(c *echo.Context) string {
	id, _ := c.Get(userKey).(string)
	return id
}
