package quiz

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	app "wood-learn/backend/internal/app/quiz"
	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *app.Service
}

func NewHandler(service *app.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(api *echo.Group) {
	api.POST("/quiz-tasks", h.createTask, middleware.BodyLimit(32*1024))
	api.GET("/quiz-tasks/:taskId", h.task)
	api.POST("/quizzes/:quizId/submissions", h.submit, middleware.BodyLimit(32*1024))
	api.GET("/submissions/:submissionId/report", h.report)
}

func (h *Handler) createTask(c *echo.Context) error {
	var req domain.Request
	if err := c.Bind(&req); err != nil {
		return err
	}
	id, err := h.service.CreateTask(c.Request().Context(), req)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/quiz-tasks/"+id)
	return c.JSON(http.StatusAccepted, response.OK(map[string]string{"taskId": id}))
}

func (h *Handler) task(c *echo.Context) error {
	id, err := resourceID(c, "taskId")
	if err != nil {
		return err
	}
	task, err := h.service.Task(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(task))
}

func (h *Handler) submit(c *echo.Context) error {
	id, err := resourceID(c, "quizId")
	if err != nil {
		return err
	}
	var req struct {
		Answers []domain.Answer `json:"answers"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	result, err := h.service.Submit(c.Request().Context(), id, req.Answers)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/submissions/"+result.SubmissionID+"/report")
	return c.JSON(http.StatusCreated, response.OK(result))
}

func (h *Handler) report(c *echo.Context) error {
	id, err := resourceID(c, "submissionId")
	if err != nil {
		return err
	}
	result, err := h.service.Report(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(result))
}

func resourceID(c *echo.Context, parameter string) (string, error) {
	id := c.Param(parameter)
	if len(id) != 36 || uuid.Validate(id) != nil {
		return "", response.NewBizError(response.NotFound)
	}
	return id, nil
}
