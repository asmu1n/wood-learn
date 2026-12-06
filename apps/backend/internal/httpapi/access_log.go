package httpapi

import (
	"log/slog"
	"net/http"
	"regexp"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"wood-learn/backend/internal/pkg/logger"
	"wood-learn/backend/internal/pkg/response"
)

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

// UseRequestLogging sets up correlation and logs the status written by the error handler.
func UseRequestLogging(e *echo.Echo) {
	requestID := middleware.RequestID()
	e.Use(
		func(next echo.HandlerFunc) echo.HandlerFunc {
			withID := requestID(next)
			return func(c *echo.Context) error {
				headers := c.Request().Header
				if !validRequestID.MatchString(headers.Get(echo.HeaderXRequestID)) {
					headers.Del(echo.HeaderXRequestID)
				}
				return withID(c)
			}
		},
		middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
			HandleError: true,
			LogLatency:  true,
			LogStatus:   true,
			LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
				level := slog.LevelInfo
				if v.Status >= http.StatusInternalServerError && isSystemError(v.Error) {
					level = slog.LevelError
				}
				requestLogger(c).Log(c.Request().Context(), level, "HTTP request",
					"event", "http.access", "status", v.Status, "latency_ms", v.Latency.Milliseconds())
				return nil
			},
		}),
		middleware.RecoverWithConfig(middleware.RecoverConfig{DisableStackAll: true}),
	)
}

func requestLogger(c *echo.Context) *slog.Logger {
	path := c.Path()
	if path == "" {
		path = "(unmatched)"
	}
	return logger.Module(c.Logger(), "http", "http").With(
		"method", c.Request().Method, "path", path,
		"request_id", c.Response().Header().Get(echo.HeaderXRequestID),
	)
}

func isSystemError(err error) bool {
	return isPanic(err) || !response.IsBizError(err)
}
