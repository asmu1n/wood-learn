package user

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/app/user"
	"wood-learn/backend/internal/httpapi/middleware"
	domain "wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *user.Service
}

func NewHandler(service *user.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) login(c *echo.Context) error {
	var params loginParams
	if err := echo.BindBody(c, &params); err != nil {
		return err
	}
	result, err := h.service.Login(c.Request().Context(), params.Code)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, response.OK(result))
}

func (h *Handler) profile(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	profile, err := h.service.Profile(c.Request().Context(), actorID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(profile))
}

func (h *Handler) updateProfile(c *echo.Context) error {
	actorID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var params updateProfileParams
	if err := echo.BindBody(c, &params); err != nil {
		return err
	}
	profile, err := h.service.UpdateProfile(c.Request().Context(), actorID, domain.ProfilePatch(params))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(profile))
}
