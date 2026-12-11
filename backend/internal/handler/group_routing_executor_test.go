package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type routingTestGroups struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func (r routingTestGroups) GetByID(_ context.Context, id int64) (*service.Group, error) {
	g := r.groups[id]
	if g == nil {
		return nil, service.ErrGroupNotFound
	}
	return g, nil
}

func runRoutingTest(t *testing.T, stream bool, handler gin.HandlerFunc) (*httptest.ResponseRecorder, *service.GroupRoutingHealthTracker) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	first := int64(1)
	g1 := &service.Group{ID: 1, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: 1}
	g2 := &service.Group{ID: 2, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: 1}
	cfg := &config.Config{}
	svc := service.NewAPIKeyService(nil, nil, routingTestGroups{groups: map[int64]*service.Group{1: g1, 2: g2}}, nil, nil, nil, cfg)
	key := &service.APIKey{ID: 10, UserID: 1, User: &service.User{ID: 1}, GroupID: &first, GroupIDs: []int64{1, 2}, Group: g1, GroupRouting: service.APIKeyGroupRouting{Mode: "sequential"}}
	e := NewGroupRoutingExecutor(nil, svc)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		r := &service.GroupRoutingRequest{Key: key, Body: []byte(`{"model":"gpt-test"}`), Model: "gpt-test", Endpoint: "responses", Stream: stream, Options: service.ResolveGroupRoutingOptions(key.GroupRouting, "gpt-test", stream)}
		r.Options.FirstTokenTimeout = 20 * time.Millisecond
		r.Options.TotalTimeout = time.Second
		r.Options.Deadline = time.Second
		c.Request = c.Request.WithContext(service.WithGroupRoutingRequest(c.Request.Context(), r))
	})
	router.POST("/v1/responses", e.Wrap(handler))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-test"}`)))
	return w, svc.RoutingHealth
}
func TestGroupRoutingReplaysBodyAndBillsOnlySuccessfulAttempt(t *testing.T) {
	var billed atomic.Int32
	attempts := []string{}
	w, _ := runRoutingTest(t, true, func(c *gin.Context) {
		id := c.GetHeader("X-Sub2API-Group-ID")
		attempts = append(attempts, id)
		body, _ := io.ReadAll(c.Request.Body)
		require.JSONEq(t, `{"model":"gpt-test"}`, string(body))
		a := service.GroupRoutingAttemptFromContext(c.Request.Context())
		a.Start()
		a.BufferUsage(func(context.Context) { billed.Add(1) })
		if id == "1" {
			c.String(503, "unavailable")
			return
		}
		c.Header("Content-Type", "text/event-stream")
		_, _ = c.Writer.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n"))
		c.Writer.Flush()
	})
	require.Equal(t, []string{"1", "2"}, attempts)
	require.Equal(t, int32(1), billed.Load())
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "hello")
	require.NotContains(t, w.Body.String(), "unavailable")
}
func TestGroupRoutingFirstContentTimeoutIgnoresLifecycle(t *testing.T) {
	w, h := runRoutingTest(t, true, func(c *gin.Context) {
		id := c.GetHeader("X-Sub2API-Group-ID")
		a := service.GroupRoutingAttemptFromContext(c.Request.Context())
		a.Start()
		c.Header("Content-Type", "text/event-stream")
		if id == "1" {
			_, _ = c.Writer.Write([]byte("data: {\"type\":\"message_start\"}\n\n: ping\n\n"))
			c.Writer.Flush()
			<-c.Request.Context().Done()
			return
		}
		_, _ = c.Writer.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"fallback\"}\n\n"))
	})
	require.Contains(t, w.Body.String(), "fallback")
	require.NotContains(t, w.Body.String(), "message_start")
	snapshot := h.Snapshot(context.Background(), service.GroupHealthKey{GroupID: 1, Model: "gpt-test", Endpoint: "responses", Stream: true}, service.ResolveGroupRoutingOptions(service.APIKeyGroupRouting{}, "gpt-test", true))
	require.Equal(t, 1, snapshot.Samples)
	require.Equal(t, 1., snapshot.FailureRate)
}
func TestGroupRoutingNeverRetriesAfterContent(t *testing.T) {
	attempts := 0
	w, _ := runRoutingTest(t, true, func(c *gin.Context) {
		attempts++
		a := service.GroupRoutingAttemptFromContext(c.Request.Context())
		a.Start()
		_, _ = c.Writer.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"))
		time.Sleep(30 * time.Millisecond)
	})
	require.Equal(t, 1, attempts)
	require.Contains(t, w.Body.String(), "partial")
}
func TestGroupRoutingNonStreamingDoesNotUseFirstTokenTimeout(t *testing.T) {
	attempts := 0
	w, _ := runRoutingTest(t, false, func(c *gin.Context) {
		attempts++
		service.GroupRoutingAttemptFromContext(c.Request.Context()).Start()
		time.Sleep(35 * time.Millisecond)
		c.JSON(200, gin.H{"result": "ok"})
	})
	require.Equal(t, 1, attempts)
	require.Contains(t, w.Body.String(), "ok")
}
func TestGroupRoutingErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		retry  bool
	}{{429, `{}`, true}, {503, `{}`, true}, {400, `{"error":{"type":"invalid_request_error"}}`, false}, {403, `{"error":{"code":"content_policy_violation"}}`, false}, {401, `{"error":{"code":"INVALID_API_KEY"}}`, false}, {404, `{"error":{"code":"model_not_found"}}`, true}} {
		t.Run(strconv.Itoa(tc.status), func(t *testing.T) {
			_, retry, _ := classifyGroupRoutingResult(tc.status, []byte(tc.body), nil)
			require.Equal(t, tc.retry, retry)
		})
	}
}
