package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNonAdminCannotWriteInputUsagePolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewAPIKeyHandler(nil) // Rejection must happen before any service mutation.
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		for _, field := range []string{`"input_usage_correction_enabled":true`, `"input_usage_correction_enabled":false`, `"input_usage_allowance_percent":0`, `"input_usage_allowance_percent":100`} {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
				c.Set(string(middleware.ContextKeyUserRole), service.RoleUser)
			})
			path := "/keys"
			if method == http.MethodPut {
				path = "/keys/:id"
				router.PUT(path, h.Update)
			} else {
				router.POST(path, h.Create)
			}
			target := "/keys"
			if method == http.MethodPut {
				target += "/1"
			}
			req := httptest.NewRequest(method, target, bytes.NewBufferString(`{"name":"key",`+field+`}`))
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			require.Equal(t, http.StatusForbidden, response.Code, field)
		}
	}
}
