package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/httpapi"
	knowledgeapi "wood-learn/backend/internal/httpapi/api/knowledge"
	quizapi "wood-learn/backend/internal/httpapi/api/quiz"
	userapi "wood-learn/backend/internal/httpapi/api/user"
	"wood-learn/backend/internal/httpapi/middleware"
	"wood-learn/backend/internal/pkg/response"
)

type testAuthenticator struct {
	calls int
}

func (a *testAuthenticator) Authenticate(_ context.Context, token string) (string, error) {
	a.calls++
	if token != "valid" {
		return "", response.NewBizError(response.NotLogin)
	}
	return "user-1", nil
}

func TestRegisterRouterAuthentication(t *testing.T) {
	e := echo.NewWithConfig(echo.Config{NoGroupAutoRegister404Routes: true})
	e.HTTPErrorHandler = httpapi.HTTPErrorHandler
	authenticator := &testAuthenticator{}
	require := middleware.AuthRequired(authenticator)
	testRoutes := func(api *echo.Group) {
		public := api.Group("/public-test")
		public.GET("", func(c *echo.Context) error {
			return c.NoContent(http.StatusOK)
		})

		api.GET("/identity-test", func(c *echo.Context) error {
			id, err := middleware.GetLoginUserID(c)
			if err != nil {
				return err
			}
			return c.String(http.StatusOK, id)
		}, require)
	}
	httpapi.RegisterRouter(e, userapi.Routes(nil, require), quizapi.Routes(nil, require),
		knowledgeapi.Routes(nil, require), testRoutes)

	for _, tc := range []struct {
		name       string
		method     string
		path       string
		token      string
		wantStatus int
		wantCalls  int
	}{
		{"public health", http.MethodGet, "/health", "", http.StatusOK, 0},
		{"public group skips session lookup", http.MethodGet, "/api/public-test", "invalid", http.StatusOK, 0},
		{"public login reaches binding", http.MethodPost, "/api/auth/wechat/login", "", http.StatusBadRequest, 0},
		{"unmatched API route", http.MethodGet, "/api/no-such-route", "", http.StatusNotFound, 0},
		{"profile requires authentication", http.MethodGet, "/api/me", "", http.StatusUnauthorized, 0},
		{"quiz requires authentication", http.MethodPost, "/api/quizzes/tasks", "", http.StatusUnauthorized, 0},
		{"upload requires authentication", http.MethodPost, "/api/knowledge/documents", "", http.StatusUnauthorized, 0},
		{"invalid session", http.MethodGet, "/api/identity-test", "invalid", http.StatusUnauthorized, 1},
		{"identity is available to handler", http.MethodGet, "/api/identity-test", "valid", http.StatusOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{"))
			request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			if tc.token != "" {
				request.Header.Set(echo.HeaderAuthorization, "Bearer "+tc.token)
			}
			before := authenticator.calls
			recorder := httptest.NewRecorder()
			e.ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus || authenticator.calls-before != tc.wantCalls {
				t.Fatalf("status = %d, auth calls = %d, response = %s", recorder.Code, authenticator.calls-before, recorder.Body)
			}
			if tc.token == "valid" && (recorder.Body.String() != "user-1" || recorder.Header().Get("Cache-Control") != "no-store") {
				t.Fatalf("response = %q, cache control = %q", recorder.Body, recorder.Header().Get("Cache-Control"))
			}
		})
	}
}
