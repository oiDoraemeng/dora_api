package admin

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

func TestGroupRoutingHealthResetValidatesDimensionAndInvalidatesOldResults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tracker := service.NewGroupRoutingHealthTracker(nil, config.GroupRoutingHealthConfig{})
	key := service.GroupHealthKey{GroupID: 1, Model: "gpt-test", Endpoint: "responses", Stream: true}
	for n := 0; n < 3; n++ {
		tracker.Record(context.Background(), key, 0, 60, true, 0)
	}
	h := &GroupHandler{routingHealth: tracker}
	router := gin.New()
	router.POST("/groups/:id/routing-health/reset", h.ResetRoutingHealth)
	router.GET("/groups/:id/routing-health", h.GetRoutingHealth)
	bad := httptest.NewRecorder()
	router.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/groups/1/routing-health/reset", strings.NewReader(`{"model":"gpt-test","endpoint":"unknown"}`)))
	require.Equal(t, 400, bad.Code)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/groups/1/routing-health/reset", strings.NewReader(`{"model":"gpt-test","endpoint":"responses","stream":true}`)))
	require.Equal(t, 200, w.Code)
	tracker.Record(context.Background(), key, 0, 60, true, 0)
	snapshot := tracker.Snapshot(context.Background(), key, service.ResolveGroupRoutingOptions(service.APIKeyGroupRouting{}, key.Model, true))
	require.Equal(t, "closed", snapshot.State)
	require.Zero(t, snapshot.Samples)
	require.Equal(t, int64(1), snapshot.Generation)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/groups/1/routing-health", nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "gpt-test")
}
