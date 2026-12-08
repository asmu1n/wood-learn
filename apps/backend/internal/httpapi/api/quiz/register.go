package quiz

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	quizapp "wood-learn/backend/internal/app/quiz"
)

func Routes(service *quizapp.Service, require echo.MiddlewareFunc) func(*echo.Group) {
	h := NewHandler(service)
	return func(api *echo.Group) {
		quizzes := api.Group("/quizzes", require)
		quizzes.POST("/tasks", h.createTask, middleware.BodyLimit(32*1024))
		quizzes.GET("/tasks/:taskId", h.task)
		quizzes.GET("/:quizId/images/:questionId", h.image)
		quizzes.POST("/:quizId/submissions", h.submit, middleware.BodyLimit(32*1024))
		quizzes.GET("/submissions", h.history)
		quizzes.GET("/submissions/:submissionId", h.historyDetail)
		quizzes.GET("/submissions/:submissionId/report", h.report)
	}
}
