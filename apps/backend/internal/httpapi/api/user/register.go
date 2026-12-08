package user

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	userapp "wood-learn/backend/internal/app/user"
)

func Routes(service *userapp.Service, require echo.MiddlewareFunc) func(*echo.Group) {
	h := NewHandler(service)
	return func(api *echo.Group) {
		api.POST("/auth/wechat/login", h.login, middleware.BodyLimit(4096))

		me := api.Group("/me", require)
		me.GET("", h.profile)
		profileLimit := middleware.BodyLimit(8192)
		me.PATCH("", h.updateProfile, profileLimit)
		// 小程序请求接口使用 POST 更新资料，与 PATCH 共用局部更新逻辑。
		me.POST("", h.updateProfile, profileLimit)
	}
}
