package binding

import (
	"strconv"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/pkg/response"
)

func QueryInt(c *echo.Context, key string, fallback int) (int, error) {
	text := c.QueryParam(key)
	if text == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, response.NewBizErrorWithDetail(response.ParamsError, key+" 必须是整数")
	}
	return value, nil
}
