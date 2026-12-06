package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"wood-learn/backend/internal/config"
	"wood-learn/backend/internal/pkg/logger"
	"wood-learn/backend/internal/pkg/response"
)

func TestRequestLogging(t *testing.T) {
	for _, tt := range []struct {
		name, path, route, inputID, level string
		status                            int
		handler                           echo.HandlerFunc
	}{
		{"success", "/things/private-id", "/things/:id", "trace-123", "INFO", http.StatusNoContent,
			func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }},
		{"unmatched", "/private-id", "", "invalid ID", "INFO", http.StatusNotFound, nil},
		{"business error", "/things/private-id", "/things/:id", "", "INFO", http.StatusServiceUnavailable,
			func(c *echo.Context) error { return response.NewBizError(response.Unavailable) }},
		{"system error", "/things/private-id", "/things/:id", "", "ERROR", http.StatusInternalServerError,
			func(c *echo.Context) error { return errors.New("private-error") }},
		{"panic", "/things/private-id", "/things/:id", "", "ERROR", http.StatusInternalServerError,
			func(c *echo.Context) error { panic(response.NewBizErrorWithDetail(response.NotFound, "private-error")) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			e := echo.New()
			e.Logger = logger.New(config.AppConfig{Name: "fixture", LogFormat: "json"}, &logs)
			e.HTTPErrorHandler = HTTPErrorHandler
			UseRequestLogging(e)
			if tt.handler != nil {
				e.POST(tt.route, tt.handler)
			}

			req := httptest.NewRequest(http.MethodPost, tt.path+"?key=private-query", strings.NewReader("private-body"))
			req.Header.Set(echo.HeaderAuthorization, "Bearer private-token")
			req.Header.Set(echo.HeaderXRequestID, tt.inputID)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			id := rec.Header().Get(echo.HeaderXRequestID)
			if rec.Code != tt.status || !validRequestID.MatchString(id) ||
				(validRequestID.MatchString(tt.inputID) && id != tt.inputID) {
				t.Fatalf("response status=%d request_id=%q", rec.Code, id)
			}
			if strings.Contains(logs.String(), "private-") {
				t.Fatalf("log contains request or error details: %s", &logs)
			}

			records := make(map[string]int)
			dec := json.NewDecoder(&logs)
			for dec.More() {
				var record struct {
					Level     string `json:"level"`
					Service   string `json:"service"`
					Path      string `json:"path"`
					Method    string `json:"method"`
					Status    int    `json:"status"`
					RequestID string `json:"request_id"`
					Event     string `json:"event"`
					Latency   *int64 `json:"latency_ms"`
				}
				if err := dec.Decode(&record); err != nil {
					t.Fatal(err)
				}
				wantPath := tt.route
				if wantPath == "" {
					wantPath = "(unmatched)"
				}
				if record.Level != tt.level || record.Status != tt.status || record.RequestID != id ||
					record.Service != "fixture" || record.Method != http.MethodPost || record.Path != wantPath {
					t.Fatalf("unexpected log record: %+v", record)
				}
				if record.Event == "http.access" && record.Latency == nil {
					t.Fatal("access log is missing latency")
				}
				records[record.Event]++
			}
			if tt.level == "ERROR" {
				if records["http.system_error"] != 1 {
					t.Fatalf("expected one system error record: %v", records)
				}
				delete(records, "http.system_error")
			}
			if len(records) != 1 || records["http.access"] != 1 {
				t.Fatalf("expected one access record: %v", records)
			}
		})
	}
}
