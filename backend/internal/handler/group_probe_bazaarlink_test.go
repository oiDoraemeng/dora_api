package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type bazaarTestTransport func(*http.Request) (*http.Response, error)

func (f bazaarTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func bazaarTestResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func newBazaarTestServer(t *testing.T) (*GroupProbeHandler, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	group := int64(12)
	h := &GroupProbeHandler{
		keys:     &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-saved-secret", Status: "active", GroupID: &group}, allowed: map[int64]bool{1: true}},
		inflight: make(map[int64]bool),
	}
	h.SetBazaarLink(func(context.Context) string { return "https://public.example" })
	h.bazaar.poll = time.Millisecond
	router := gin.New()
	panel := router.Group("/panel", func(c *gin.Context) {
		if id, _ := strconv.ParseInt(c.GetHeader("X-Test-User"), 10, 64); id > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		}
		c.Next()
	})
	panel.POST("/start", h.StartBazaarLink)
	panel.GET("/:id", h.BazaarLinkStatus)
	panel.POST("/:id/stop", h.StopBazaarLink)
	router.GET("/api/v1/group-probes/bazaarlink/relay/:id/v1/models", h.BazaarLinkRelay)
	router.POST("/api/v1/group-probes/bazaarlink/relay/:id/v1/chat/completions", h.BazaarLinkRelay)
	t.Cleanup(func() {
		h.bazaar.mu.Lock()
		defer h.bazaar.mu.Unlock()
		for _, run := range h.bazaar.runs {
			run.cancel()
		}
	})
	return h, router
}

const bazaarTestBody = `{"key_id":91,"group_id":12,"model":"test-model","consent":true}`

func TestBazaarLinkScopedCallbackAndPrivateSummary(t *testing.T) {
	h, router := newBazaarTestServer(t)
	var calls atomic.Int32
	h.SetGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		require.Equal(t, "Bearer sk-saved-secret", r.Header.Get("Authorization"))
		require.Equal(t, "12", r.Header.Get(middleware.APIKeyGroupHeader))
		require.Empty(t, r.Header.Get("Cookie"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, float64(8192), body["max_tokens"])
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Set-Cookie", "private-cookie")
		_, _ = io.WriteString(w, "data: {\"choices\":[]}\n\n")
		w.(http.Flusher).Flush()
	}))
	credential := make(chan string, 1)
	callbackPath := make(chan string, 1)
	h.bazaar.client.Transport = bazaarTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			require.Equal(t, bazaarProbeURL, r.URL.String())
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			raw, _ := json.Marshal(body)
			require.NotContains(t, string(raw), "sk-saved-secret")
			token := body["apiKey"].(string)
			require.True(t, strings.HasPrefix(token, "blp_"))
			path := strings.TrimPrefix(body["baseUrl"].(string), "https://public.example")
			callback := func(method, suffix, secret, payload string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path+suffix, strings.NewReader(payload))
				req.Header.Set("Authorization", "Bearer "+secret)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				return w
			}
			require.Equal(t, 401, callback("GET", "/models", "wrong", "").Code)
			require.Equal(t, 200, callback("GET", "/models", token, "").Code)
			require.Equal(t, 403, callback("POST", "/chat/completions", token, `{"model":"other"}`).Code)
			require.Equal(t, 400, callback("POST", "/chat/completions", token, `{"model":"test-model","models":["other"]}`).Code)
			w := callback("POST", "/chat/completions", token, `{"model":"test-model","messages":[],"max_tokens":99999,"stream":true}`)
			require.Equal(t, 200, w.Code)
			require.True(t, w.Flushed)
			require.Empty(t, w.Header().Get("Set-Cookie"))
			credential <- token
			callbackPath <- path
			return bazaarTestResponse(`{"runId":"remote-1","status":"running","items":[{"status":"running"}]}`), nil
		}
		return bazaarTestResponse(`{"runId":"remote-1","status":"completed","items":[{"status":"done"}],"userKey":"remote-secret","startedByIp":"private-ip","identityAssessment":{"status":"match","verdict":{"status":"clean_match_family_only","trueFamily":"openai","trueModel":null,"confidence":"high"}},"warnings":[{"label":"A behavior warning","evidence":"private-output"}]}`), nil
	})
	w := probeTestRequest(router, 1, "POST", "/panel/start", bazaarTestBody)
	require.Equal(t, 200, w.Code)
	var reply struct {
		Data bazaarProbeView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
	var final *httptest.ResponseRecorder
	require.Eventually(t, func() bool {
		final = probeTestRequest(router, 1, "GET", "/panel/"+reply.Data.ID, "")
		return strings.Contains(final.Body.String(), `"status":"completed"`)
	}, 3*time.Second, time.Millisecond)
	require.Contains(t, final.Body.String(), "clean_match_family_only")
	require.Contains(t, final.Body.String(), "A behavior warning")
	for _, secret := range []string{"remote-secret", "private-ip", "private-output", "sk-saved-secret", "blp_"} {
		require.NotContains(t, final.Body.String(), secret)
	}
	require.Equal(t, int32(1), calls.Load())
	require.Equal(t, 404, probeTestRequest(router, 2, "GET", "/panel/"+reply.Data.ID, "").Code)
	req := httptest.NewRequest("GET", <-callbackPath+"/models", nil)
	req.Header.Set("Authorization", "Bearer "+<-credential)
	revoked := httptest.NewRecorder()
	router.ServeHTTP(revoked, req)
	require.Equal(t, 401, revoked.Code)
}

func TestBazaarLinkConsentStopAndConflict(t *testing.T) {
	h, router := newBazaarTestServer(t)
	h.SetGateway(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.bazaar.client.Transport = bazaarTestTransport(func(r *http.Request) (*http.Response, error) { <-r.Context().Done(); return nil, r.Context().Err() })
	require.Equal(t, 400, probeTestRequest(router, 1, "POST", "/panel/start", strings.Replace(bazaarTestBody, "true", "false", 1)).Code)
	require.Equal(t, 404, probeTestRequest(router, 2, "POST", "/panel/start", bazaarTestBody).Code)
	w := probeTestRequest(router, 1, "POST", "/panel/start", bazaarTestBody)
	var reply struct {
		Data bazaarProbeView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
	require.Equal(t, 429, probeTestRequest(router, 1, "POST", "/panel/start", bazaarTestBody).Code)
	stopped := probeTestRequest(router, 1, "POST", "/panel/"+reply.Data.ID+"/stop", "")
	require.Equal(t, 200, stopped.Code)
	require.Contains(t, stopped.Body.String(), `"status":"stopped"`)
	require.Eventually(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return !h.inflight[1] }, time.Second, time.Millisecond)
}

func TestBazaarLinkRequiresConfiguredHTTPSURL(t *testing.T) {
	for _, value := range []string{"", "http://site.example", "https://user:secret@site.example", "https://site.example?q=secret", "https://site.example/#fragment"} {
		_, err := bazaarPublicBase(value)
		require.Error(t, err)
	}
	base, err := bazaarPublicBase("https://site.example/")
	require.NoError(t, err)
	require.Equal(t, "https://site.example", base)
}
