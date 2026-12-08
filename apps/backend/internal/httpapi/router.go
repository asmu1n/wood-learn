package httpapi

import "github.com/labstack/echo/v5"

// RouteRegistrar 在 /api 下注册模块路由，由模块决定是否挂载鉴权。
type RouteRegistrar func(*echo.Group)

// RegisterRouter 挂载健康检查与全部 /api 路由。
func RegisterRouter(e *echo.Echo, registrars ...RouteRegistrar) {
	registerHealth(e)

	api := e.Group("/api")
	for _, register := range registrars {
		if register != nil {
			register(api)
		}
	}
}
