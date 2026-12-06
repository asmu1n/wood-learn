package quiz

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	app "wood-learn/backend/internal/app/quiz"
	"wood-learn/backend/internal/httpapi/auth"
	"wood-learn/backend/internal/httpapi/binding"
	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *app.Service
	require echo.MiddlewareFunc
}

func NewHandler(service *app.Service, require echo.MiddlewareFunc) *Handler {
	return &Handler{service: service, require: require}
}

func (h *Handler) RegisterRoutes(api *echo.Group) {
	api.POST("/quiz-tasks", h.createTask, h.require, middleware.BodyLimit(32*1024))
	api.GET("/quiz-tasks/:taskId", h.task, h.require)
	api.GET("/quiz-tasks/:taskId/images/:questionId", h.image, h.require)
	api.POST("/quizzes/:quizId/submissions", h.submit, h.require, middleware.BodyLimit(32*1024))
	api.GET("/submissions/:submissionId/report", h.report, h.require)
	api.GET("/me/submissions", h.history, h.require)
	api.GET("/me/submissions/:submissionId", h.historyDetail, h.require)
}

func (h *Handler) createTask(c *echo.Context) error {
	var req domain.Request
	if err := c.Bind(&req); err != nil {
		return err
	}
	id, err := h.service.CreateTask(c.Request().Context(), auth.UserID(c), req)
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
	task, err := h.service.Task(c.Request().Context(), auth.UserID(c), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(task))
}

func (h *Handler) image(c *echo.Context) error {
	id, err := resourceID(c, "taskId")
	if err != nil {
		return err
	}
	body, contentType, err := h.service.Image(c.Request().Context(), auth.UserID(c), id, c.Param("questionId"))
	if err != nil {
		return err
	}
	defer body.Close()
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	return c.Stream(http.StatusOK, contentType, body)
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
	rawKey := c.Request().Header.Get("Idempotency-Key")
	key, err := uuid.Parse(rawKey)
	if len(rawKey) != 36 || err != nil || key == uuid.Nil {
		return response.NewBizErrorWithDetail(response.ParamsError, "Idempotency-Key 必须是非零 UUID")
	}
	result, created, err := h.service.Submit(c.Request().Context(), auth.UserID(c), id, key.String(), req.Answers)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/submissions/"+result.SubmissionID+"/report")
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return c.JSON(status, response.OK(result))
}

func (h *Handler) report(c *echo.Context) error {
	id, err := resourceID(c, "submissionId")
	if err != nil {
		return err
	}
	result, err := h.service.Report(c.Request().Context(), auth.UserID(c), id)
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

func (h *Handler) history(c *echo.Context) error {
	page, err := binding.QueryInt(c, "page", 1)
	if err != nil {
		return err
	}
	pageSize, err := binding.QueryInt(c, "pageSize", 10)
	if err != nil {
		return err
	}
	result, err := h.service.History(c.Request().Context(), auth.UserID(c), page, pageSize)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(result))
}

func (h *Handler) historyDetail(c *echo.Context) error {
	id, err := resourceID(c, "submissionId")
	if err != nil {
		return err
	}
	detail, err := h.service.SubmissionDetail(c.Request().Context(), auth.UserID(c), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(detail))
}
