package user

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"wood-learn/backend/internal/app/user"
	"wood-learn/backend/internal/httpapi/auth"
	domain "wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *user.Service
}

func NewHandler(service *user.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(api *echo.Group) {
	api.POST("/auth/wechat/login", h.login, middleware.BodyLimit(4096))
	require := auth.Require(h.service)
	api.GET("/me", h.profile, require)
	profileLimit := middleware.BodyLimit(8192)
	api.PATCH("/me", h.updateProfile, require, profileLimit)
	// wx.request does not expose PATCH. Keep the same validation and partial-update semantics.
	api.POST("/me", h.updateProfile, require, profileLimit)
}

func (h *Handler) login(c *echo.Context) error {
	var req struct {
		Code string `json:"code"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	result, err := h.service.Login(c.Request().Context(), req.Code)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, response.OK(result))
}

func (h *Handler) profile(c *echo.Context) error {
	profile, err := h.service.Profile(c.Request().Context(), auth.UserID(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(profile))
}

func (h *Handler) updateProfile(c *echo.Context) error {
	var patch domain.ProfilePatch
	if err := c.Bind(&patch); err != nil {
		return err
	}
	profile, err := h.service.UpdateProfile(c.Request().Context(), auth.UserID(c), patch)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(profile))
}
