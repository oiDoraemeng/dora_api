//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupRoutingAuthenticationOptIn(t *testing.T) {
	for _, mode := range []string{"legacy", "sequential", "cost", "speed", "balanced"} {
		t.Run(mode, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			id := int64(1)
			key := &service.APIKey{ID: 1, Key: "sk-test", Status: service.StatusActive, UserID: 2, User: &service.User{ID: 2, Status: service.StatusActive}, GroupID: &id, GroupIDs: []int64{1}, Group: &service.Group{ID: 1, Status: service.StatusActive, Platform: service.PlatformOpenAI}, GroupRouting: service.APIKeyGroupRouting{Mode: mode}}
			repo := &stubApiKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) { return key, nil }}
			cfg := &config.Config{RunMode: config.RunModeSimple}
			svc := service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg)
			router := gin.New()
			router.Use(gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)))
			seen := false
			router.POST("/v1/responses", func(c *gin.Context) {
				r := service.GroupRoutingRequestFromContext(c.Request.Context())
				seen = r != nil
				if r != nil {
					require.Equal(t, "gpt-test", r.Model)
					require.Equal(t, "session", c.GetHeader("X-Session-Id"))
					require.True(t, r.Stream)
				}
				c.Status(200)
			})
			request := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-test","stream":true}`))
			request.Header.Set("Authorization", "Bearer sk-test")
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Session-Id", "session")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, request)
			require.Equal(t, 200, w.Code)
			require.Equal(t, mode != "legacy", seen)
		})
	}
}
