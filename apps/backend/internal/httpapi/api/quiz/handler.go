package quiz

import (
	"net/http"

	"github.com/labstack/echo/v5"

	app "wood-learn/backend/internal/app/quiz"
	"wood-learn/backend/internal/httpapi/binding"
	"wood-learn/backend/internal/httpapi/middleware"
	"wood-learn/backend/internal/pkg/response"
)

type Handler struct {
	service *app.Service
}

func NewHandler(service *app.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) createTask(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var params createTaskParams
	if err := echo.BindBody(c, &params); err != nil {
		return err
	}
	id, err := h.service.CreateTask(c.Request().Context(), userID, params.request())
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/quizzes/tasks/"+id)
	return c.JSON(http.StatusAccepted, response.OK(map[string]string{"taskId": id}))
}

func (h *Handler) task(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path taskPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	task, err := h.service.Task(c.Request().Context(), userID, path.TaskID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(task))
}

func (h *Handler) image(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path imagePathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	body, contentType, err := h.service.Image(c.Request().Context(), userID, path.QuizID, path.QuestionID)
	if err != nil {
		return err
	}
	defer body.Close()
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	return c.Stream(http.StatusOK, contentType, body)
}

func (h *Handler) submit(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path quizPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	var params submitParams
	if err := echo.BindBody(c, &params); err != nil {
		return err
	}
	key, err := bindSubmissionKey(c)
	if err != nil {
		return err
	}
	result, created, err := h.service.Submit(c.Request().Context(), userID, path.QuizID, key, params.answers())
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/api/quizzes/submissions/"+result.SubmissionID+"/report")
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return c.JSON(status, response.OK(result))
}

func (h *Handler) report(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path submissionPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	result, err := h.service.Report(c.Request().Context(), userID, path.SubmissionID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(result))
}

func (h *Handler) history(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var query historyQueryParams
	if err := echo.BindQueryParams(c, &query); err != nil {
		return err
	}
	page, pageSize, err := binding.ParsePagination(query.Page, query.PageSize)
	if err != nil {
		return err
	}
	result, err := h.service.History(c.Request().Context(), userID, page, pageSize)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(result))
}

func (h *Handler) historyDetail(c *echo.Context) error {
	userID, err := middleware.GetLoginUserID(c)
	if err != nil {
		return err
	}

	var path submissionPathParams
	if err := binding.BindResourcePath(c, &path); err != nil {
		return err
	}
	detail, err := h.service.SubmissionDetail(c.Request().Context(), userID, path.SubmissionID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.OK(detail))
}
