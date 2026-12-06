package knowledge

import (
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"wood-learn/backend/internal/app/knowledge"
	"wood-learn/backend/internal/httpapi/auth"
	"wood-learn/backend/internal/httpapi/binding"
	domain "wood-learn/backend/internal/module/knowledge"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *knowledge.Service
	require echo.MiddlewareFunc
}

func NewHandler(service *knowledge.Service, require echo.MiddlewareFunc) *Handler {
	return &Handler{service: service, require: require}
}

func (h *Handler) RegisterRoutes(api *echo.Group) {
	api.POST("/knowledge/documents", h.upload, h.require, middleware.BodyLimit(domain.MaxBytes+64*1024))
	api.GET("/knowledge/documents", h.list, h.require)
	api.GET("/knowledge/documents/:documentId", h.status, h.require)
	api.DELETE("/knowledge/documents/:documentId", h.delete, h.require)
}

func (h *Handler) upload(c *echo.Context) error {
	reader, err := c.Request().MultipartReader()
	if err != nil {
		return invalidUpload()
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		return invalidUpload()
	}
	data, err := io.ReadAll(io.LimitReader(part, domain.MaxBytes+1))
	if err != nil {
		return err
	}
	if len(data) > domain.MaxBytes {
		return echo.ErrStatusRequestEntityTooLarge
	}
	if _, err := reader.NextPart(); err != io.EOF {
		return invalidUpload()
	}
	doc, err := h.service.Upload(c.Request().Context(), auth.UserID(c), part.FileName(), data)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/knowledge/documents/"+doc.ID)
	return c.JSON(http.StatusAccepted, response.OK(doc))
}

func (h *Handler) list(c *echo.Context) error {
	page, err := binding.QueryInt(c, "page", 1)
	if err != nil {
		return err
	}
	pageSize, err := binding.QueryInt(c, "pageSize", 10)
	if err != nil {
		return err
	}
	docs, err := h.service.List(c.Request().Context(), auth.UserID(c), page, pageSize)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(map[string]any{"items": docs, "page": page, "pageSize": pageSize}))
}

func (h *Handler) status(c *echo.Context) error {
	id, err := documentID(c)
	if err != nil {
		return err
	}
	doc, err := h.service.Document(c.Request().Context(), auth.UserID(c), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(doc))
}

func (h *Handler) delete(c *echo.Context) error {
	id, err := documentID(c)
	if err != nil {
		return err
	}
	if err := h.service.Delete(c.Request().Context(), auth.UserID(c), id); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(nil))
}

func documentID(c *echo.Context) (string, error) {
	id, err := uuid.Parse(c.Param("documentId"))
	if len(c.Param("documentId")) != 36 || err != nil {
		return "", response.NewBizError(response.NotFound)
	}
	return id.String(), nil
}

func invalidUpload() error {
	return response.NewBizErrorWithDetail(response.ParamsError, "请用 multipart/form-data 的 file 字段上传一个文档")
}
