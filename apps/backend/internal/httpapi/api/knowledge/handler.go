package knowledge

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/app/knowledge"
	"wood-learn/backend/internal/httpapi/binding"
	"wood-learn/backend/internal/httpapi/middleware"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *knowledge.Service
}

func NewHandler(service *knowledge.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) upload(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	params, err := bindUploadParams(c)
	if err != nil {
		return err
	}
	doc, err := h.service.Upload(c.Request().Context(), actorID, params.name, params.data)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/knowledge/documents/"+doc.ID)
	return c.JSON(http.StatusAccepted, response.OK(doc))
}

func (h *Handler) list(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	query := binding.NewPaginationParams()
	if err := echo.BindQueryParams(c, &query); err != nil {
		return err
	}
	if err := c.Validate(&query); err != nil {
		return err
	}
	docs, err := h.service.List(c.Request().Context(), actorID, query.Page, query.PageSize)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(map[string]any{"items": docs, "page": query.Page, "pageSize": query.PageSize}))
}

func (h *Handler) status(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path documentPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	doc, err := h.service.Document(c.Request().Context(), actorID, strings.ToLower(path.DocumentID))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(doc))
}

func (h *Handler) delete(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path documentPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	if err := h.service.Delete(c.Request().Context(), actorID, strings.ToLower(path.DocumentID)); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(nil))
}

func (h *Handler) retry(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path documentPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	if err := h.service.RetryIndex(c.Request().Context(), actorID, strings.ToLower(path.DocumentID)); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(nil))
}
