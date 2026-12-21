package knowledge

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	domain "wood-learn/backend/internal/module/knowledge"
)

func Routes(service *knowledgeapp.Service, require echo.MiddlewareFunc) func(*echo.Group) {
	h := NewHandler(service)
	return func(api *echo.Group) {
		documents := api.Group("/knowledge/documents", require)
		documents.POST("", h.upload, middleware.BodyLimit(domain.MaxBytes+64*1024))
		documents.GET("", h.list)
		documents.GET("/:documentId", h.status)
		documents.POST("/:documentId/retry", h.retry)
		documents.DELETE("/:documentId", h.delete)
	}
}
