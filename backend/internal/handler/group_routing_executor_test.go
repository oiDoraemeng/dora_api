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
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type routingTestGroups struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func TestGroupRoutingActualUpstreamCancellation(t *testing.T) {
	var stopped atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if r.URL.Path == "/1" {
			_, _ = io.WriteString(w, "event: ping\ndata: {\"type\":\"ping\"}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			stopped.Store(true)
			return
		}
		_, _ = io.WriteString(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"recovered\"}\n\n")
	}))
	defer upstream.Close()
	calls := 0
	w, _ := runRoutingTest(t, true, func(c *gin.Context) {
		calls++
		ctx, accepted, release := httputil.NewUpstreamAttemptContext(httputil.DetachUpstreamContext(c.Request.Context()), time.Second)
		defer release()
		req, _ := http.NewRequestWithContext(ctx, "GET", upstream.URL+"/"+c.GetHeader("X-Sub2API-Group-ID"), nil)
		resp, err := upstream.Client().Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		accepted()
		_, _ = io.Copy(c.Writer, resp.Body)
	})
	require.Equal(t, 2, calls)
	require.Contains(t, w.Body.String(), "recovered")
	require.NotContains(t, w.Body.String(), "ping")
	require.Eventually(t, stopped.Load, time.Second, time.Millisecond, "abandoned transport must be closed before it can leak another response")
}

func TestGroupRoutingLastCandidateUsesRemainingBudget(t *testing.T) {
	w, _ := runRoutingTest(t, true, func(c *gin.Context) {
		service.GroupRoutingAttemptFromContext(c.Request.Context()).Start()
		if c.GetHeader("X-Sub2API-Group-ID") == "1" {
			c.String(503, "unavailable")
			return
		}
		time.Sleep(40 * time.Millisecond)
		require.NoError(t, c.Request.Context().Err())
		_, _ = io.WriteString(c.Writer, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"late final\"}\n\n")
	})
	require.Contains(t, w.Body.String(), "late final")
}

func TestGroupRoutingExhaustionContainsSafeAttemptSummary(t *testing.T) {
	w, _ := runRoutingTest(t, false, func(c *gin.Context) { c.String(503, "private upstream body") })
	require.Equal(t, 503, w.Code)
	require.Contains(t, w.Body.String(), "upstream_5xx")
	require.Contains(t, w.Body.String(), "group_id")
	require.NotContains(t, w.Body.String(), "private upstream body")
}

func (r routingTestGroups) GetByID(_ context.Context, id int64) (*service.Group, error) {
	g := r.groups[id]
	if g == nil {
		return nil, service.ErrGroupNotFound
	}
	return g, nil
}

func runRoutingTest(t *testing.T, stream bool, handler gin.HandlerFunc, configure ...func(*service.GroupRoutingRequest, *service.GroupRoutingHealthTracker)) (*httptest.ResponseRecorder, *service.GroupRoutingHealthTracker) {
	return runRoutingTestContext(t, context.Background(), stream, handler, configure...)
}
func runRoutingTestContext(t *testing.T, clientCtx context.Context, stream bool, handler gin.HandlerFunc, configure ...func(*service.GroupRoutingRequest, *service.GroupRoutingHealthTracker)) (*httptest.ResponseRecorder, *service.GroupRoutingHealthTracker) {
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
		for _, apply := range configure {
			apply(r, svc.RoutingHealth)
		}
		c.Request = c.Request.WithContext(service.WithGroupRoutingRequest(c.Request.Context(), r))
	})
	router.POST("/v1/responses", e.Wrap(handler))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-test"}`)).WithContext(clientCtx))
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
		a.BufferUsage(func(ctx context.Context) {
			if !service.GroupRoutingAttemptFromContext(ctx).Discarded {
				billed.Add(1)
			}
		})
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

func TestGroupRoutingOpenFirstGroupSkippedAndAllOpenProbed(t *testing.T) {
	for _, allOpen := range []bool{false, true} {
		var attempted []int64
		w, _ := runRoutingTest(t, false, func(c *gin.Context) {
			a := service.GroupRoutingAttemptFromContext(c.Request.Context())
			attempted = append(attempted, a.GroupID)
			c.JSON(200, gin.H{"ok": true})
		}, func(r *service.GroupRoutingRequest, h *service.GroupRoutingHealthTracker) {
			for id := int64(1); id <= 2; id++ {
				if id == 2 && !allOpen {
					continue
				}
				for n := 0; n < 3; n++ {
					h.Record(context.Background(), service.GroupHealthKey{GroupID: id, Model: r.Model, Endpoint: r.Endpoint, Stream: false}, 0, 1, true, 0)
				}
			}
		})
		require.Equal(t, 200, w.Code)
		require.Len(t, attempted, 1)
		if !allOpen {
			require.Equal(t, int64(2), attempted[0])
		}
	}
}

func TestGroupRoutingAcceptsSelectedRatesAndSessionAffinity(t *testing.T) {
	for _, tc := range []struct {
		guard bool
		want  int64
	}{{true, 1}, {false, 2}} {
		var attempted []int64
		w, _ := runRoutingTest(t, false, func(c *gin.Context) {
			a := service.GroupRoutingAttemptFromContext(c.Request.Context())
			attempted = append(attempted, a.GroupID)
			c.JSON(200, gin.H{"ok": true})
		}, func(r *service.GroupRoutingRequest, h *service.GroupRoutingHealthTracker) {
			if tc.guard {
				zero := 0.
				r.Key.MaxRateMultiplier = &zero
			} else {
				r.Session = "keep"
				h.Bind(context.Background(), "session:10:keep:responses", 2)
			}
		})
		if tc.guard {
			require.Equal(t, 200, w.Code)
			require.Equal(t, []int64{tc.want}, attempted)
		} else {
			require.Equal(t, []int64{tc.want}, attempted)
		}
	}
}

func TestGroupRoutingClientCancellationDoesNotPoisonHealth(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	_, h := runRoutingTestContext(t, ctx, true, func(c *gin.Context) {
		attempts++
		service.GroupRoutingAttemptFromContext(c.Request.Context()).Start()
		cancel()
		<-c.Request.Context().Done()
	})
	require.Equal(t, 1, attempts)
	snapshot := h.Snapshot(context.Background(), service.GroupHealthKey{GroupID: 1, Model: "gpt-test", Endpoint: "responses", Stream: true}, service.ResolveGroupRoutingOptions(service.APIKeyGroupRouting{}, "gpt-test", true))
	require.Zero(t, snapshot.Samples)
}
