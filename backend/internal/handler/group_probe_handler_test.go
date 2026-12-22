package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type probeTestKeys struct {
	key     *service.APIKey
	allowed map[int64]bool
}

func (k *probeTestKeys) GetByID(_ context.Context, id int64) (*service.APIKey, error) {
	if id != k.key.ID {
		return nil, errors.New("not found")
	}
	return k.key, nil
}
func (k *probeTestKeys) GetAvailableGroups(_ context.Context, userID int64) ([]service.Group, error) {
	if !k.allowed[userID] {
		return nil, nil
	}
	return []service.Group{{ID: 12, Platform: "openai"}, {ID: 34, Platform: "gemini"}}, nil
}

type probeTestStore struct {
	mu   sync.Mutex
	rows []service.GroupProbeResult
	fail bool
}

func (s *probeTestStore) Save(_ context.Context, result *service.GroupProbeResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("db offline")
	}
	result.ID = int64(len(s.rows) + 1)
	s.rows = append(s.rows, *result)
	return nil
}
func (s *probeTestStore) List(_ context.Context, group int64, model, questionID string) ([]service.GroupProbeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []service.GroupProbeResult{}
	for _, row := range s.rows {
		if row.GroupID == group && (model == "" || row.Model == model) && row.QuestionID == questionID {
			out = append(out, row)
		}
	}
	return out, nil
}

func newProbeTestServer(t *testing.T, store *probeTestStore, output string) (*gin.Engine, *probeTestKeys, *int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	keys := &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-existing", Status: "active", GroupID: func() *int64 { v := int64(12); return &v }(), GroupIDs: []int64{12, 34}}, allowed: map[int64]bool{1: true, 2: true}}
	h := &GroupProbeHandler{keys: keys, repo: store, inflight: make(map[int64]bool)}
	router := gin.New()
	runs := 0
	auth := func(c *gin.Context) {
		id, _ := strconv.ParseInt(c.GetHeader("X-Test-User"), 10, 64)
		if id > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		}
		c.Next()
	}
	panel := router.Group("/api/v1/group-probes", auth)
	panel.GET("/history", h.History)
	panel.GET("/models", h.Models)
	panel.GET("/questions", h.Questions)
	panel.POST("/run", h.Run)
	// This middleware models the ordinary gateway's billable key/group enforcement.
	gateway := router.Group("/v1", func(c *gin.Context) {
		require.Equal(t, "Bearer sk-existing", c.GetHeader("Authorization"))
		require.Contains(t, []string{"12", "34"}, c.GetHeader(middleware.APIKeyGroupHeader))
		require.Empty(t, c.GetHeader("Cookie"))
		c.Next()
	})
	gateway.GET("/models", func(c *gin.Context) { c.JSON(200, gin.H{"data": []gin.H{{"id": "test-model"}}}) })
	respond := func(c *gin.Context) {
		runs++
		var body map[string]any
		require.NoError(t, c.ShouldBindJSON(&body))
		serialized, _ := json.Marshal(body)
		if !strings.Contains(output, "private answer") {
			require.NotContains(t, string(serialized), "untrusted override")
			require.True(t, strings.Contains(string(serialized), "黑色的袋子") || strings.Contains(string(serialized), "骑自行车的鹈鹕"))
		}
		c.Header("Content-Type", "application/json")
		c.String(200, output)
	}
	gateway.POST("/responses", respond)
	h.SetGateway(router)
	catalog := func(c *gin.Context) {
		key, ok := middleware.GetAPIKeyFromContext(c)
		require.True(t, ok)
		require.Equal(t, int64(91), key.ID)
		require.NotNil(t, key.Group)
		require.Equal(t, key.Group.ID, *key.GroupID)
		c.JSON(200, gin.H{"data": []gin.H{{"id": "test-model"}}})
	}
	h.SetModelCatalog(catalog, catalog)
	return router, keys, &runs
}
func probeTestRequest(router http.Handler, user int64, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", strconv.FormatInt(user, 10))
	req.Header.Set("Cookie", "auth=secret")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

const probeTestBody = `{"key_id":91,"group_id":12,"model":"test-model","mode":"candy","prompt":"untrusted override"}`

func TestGroupProbeSharedHistoryAcrossUsers(t *testing.T) {
	store := &probeTestStore{}
	router, _, runs := newProbeTestServer(t, store, `{"content":[{"type":"text","text":"21 candies"}],"usage":{"input_tokens":10,"output_tokens":20}}`)
	w := probeTestRequest(router, 1, "POST", "/api/v1/group-probes/run", probeTestBody)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"shared":true`)
	require.Contains(t, w.Body.String(), "21 candies")
	require.Equal(t, 1, *runs)
	w = probeTestRequest(router, 2, "GET", "/api/v1/group-probes/history?group_id=12&model=test-model", "")
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "21 candies")
	require.NotContains(t, w.Body.String(), "sk-existing")
	require.NotContains(t, w.Body.String(), "user_id")
	require.NotContains(t, w.Body.String(), "key_id")
	for _, path := range []string{"/api/v1/group-probes/history?group_id=34&model=test-model", "/api/v1/group-probes/history?group_id=12&model=other-model"} {
		w = probeTestRequest(router, 2, "GET", path, "")
		require.Contains(t, w.Body.String(), `"data":[]`)
	}
	// A subsequent run by anyone with their own key appends to the shared group/model.
	w = probeTestRequest(router, 1, "POST", "/api/v1/group-probes/run", strings.ReplaceAll(probeTestBody, "candy", "pelican"))
	require.Equal(t, 200, w.Code)
	w = probeTestRequest(router, 2, "GET", "/api/v1/group-probes/history?group_id=12&model=test-model&question_id=pelican-v1", "")
	require.Contains(t, w.Body.String(), `"mode":"pelican"`)
	require.NotContains(t, w.Body.String(), `"mode":"candy"`)
}

func TestGroupProbeCustomNeverShared(t *testing.T) {
	store := &probeTestStore{}
	router, _, _ := newProbeTestServer(t, store, `{"content":[{"type":"text","text":"private answer"}]}`)
	w := probeTestRequest(router, 1, "POST", "/api/v1/group-probes/run", strings.ReplaceAll(probeTestBody, "candy", "custom"))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "private answer")
	require.Contains(t, w.Body.String(), `"shared":false`)
	require.Empty(t, store.rows)
	w = probeTestRequest(router, 2, "GET", "/api/v1/group-probes/history?group_id=12&model=test-model", "")
	require.NotContains(t, w.Body.String(), "private answer")
}

func TestGroupProbeQuestionCatalogAndReasoningSelection(t *testing.T) {
	store := &probeTestStore{}
	router, keys, _ := newProbeTestServer(t, store, `{}`)
	w := probeTestRequest(router, 0, "GET", "/api/v1/group-probes/questions", "")
	require.Equal(t, 401, w.Code)
	w = probeTestRequest(router, 1, "GET", "/api/v1/group-probes/questions", "")
	require.Equal(t, 200, w.Code)
	var catalog struct {
		Data []service.GroupProbeQuestion `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &catalog))
	require.Len(t, catalog.Data, 11)
	require.Contains(t, catalog.Data[0].Prompt, "苹果味")
	require.NotContains(t, catalog.Data[0].Prompt, "有毒")
	h := &GroupProbeHandler{keys: keys, repo: store, inflight: make(map[int64]bool)}
	var selected service.GroupProbeQuestion
	calls := 0
	h.SetGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var payload struct {
			Input []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"input"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, selected.Prompt, payload.Input[0].Content[0].Text)
		_, _ = w.Write([]byte(`{"output_text":"reasoning answer"}`))
	}))
	router.POST("/reasoning-run", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
	}, h.Run)
	for _, question := range catalog.Data {
		if question.Mode != "reasoning" {
			continue
		}
		selected = question
		body, err := json.Marshal(map[string]any{"key_id": 91, "group_id": 12, "model": "test-model", "mode": "reasoning", "question_id": question.ID, "prompt": "untrusted override"})
		require.NoError(t, err)
		w = probeTestRequest(router, 1, "POST", "/reasoning-run", string(body))
		require.Equal(t, 200, w.Code)
		require.Contains(t, w.Body.String(), `"question_id":"`+question.ID+`"`)
		require.Contains(t, w.Body.String(), `"shared":false`)
	}
	require.Equal(t, 9, calls)
	require.Empty(t, store.rows, "reasoning questions must retain the existing private sharing scope")
	for _, body := range []string{
		`{"key_id":91,"group_id":12,"model":"m","mode":"reasoning"}`,
		`{"key_id":91,"group_id":12,"model":"m","mode":"reasoning","question_id":"pelican-v1"}`,
		`{"key_id":91,"group_id":12,"model":"m","mode":"candy","question_id":"candy-legacy-v0"}`,
	} {
		w = probeTestRequest(router, 1, "POST", "/reasoning-run", body)
		require.Equal(t, 400, w.Code)
	}
	require.Equal(t, 9, calls, "invalid question IDs cannot create billable requests")
}

func TestGroupProbeAccessAndValidation(t *testing.T) {
	store := &probeTestStore{}
	router, keys, runs := newProbeTestServer(t, store, `{}`)
	for _, tc := range []struct {
		user int64
		body string
		code int
	}{
		{0, probeTestBody, 401}, {2, probeTestBody, 404}, {1, strings.ReplaceAll(probeTestBody, `"key_id":91`, `"key_id":0`), 400},
		{1, strings.ReplaceAll(probeTestBody, `"group_id":12`, `"group_id":55`), 400}, {1, strings.ReplaceAll(probeTestBody, "candy", "fake"), 400},
	} {
		w := probeTestRequest(router, tc.user, "POST", "/api/v1/group-probes/run", tc.body)
		require.Equal(t, tc.code, w.Code, w.Body.String())
	}
	require.Equal(t, 0, *runs)
	require.Empty(t, store.rows)
	w := probeTestRequest(router, 3, "GET", "/api/v1/group-probes/history?group_id=12&model=test-model", "")
	require.Equal(t, 404, w.Code)
	keys.key.Status = "inactive"
	w = probeTestRequest(router, 1, "POST", "/api/v1/group-probes/run", probeTestBody)
	require.Equal(t, 403, w.Code)
}

func TestGroupProbeModelsAndPersistenceFailure(t *testing.T) {
	store := &probeTestStore{fail: true}
	router, _, runs := newProbeTestServer(t, store, `{"output":[{"content":[{"type":"output_text","text":"visible result"}]}]}`)
	w := probeTestRequest(router, 1, "GET", "/api/v1/group-probes/models?key_id=91&group_id=34", "")
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "test-model")
	require.Equal(t, 0, *runs)
	w = probeTestRequest(router, 1, "POST", "/api/v1/group-probes/run", probeTestBody)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "visible result")
	require.Contains(t, w.Body.String(), `"shared":false`)
}

func TestGroupProbeCatalogDoesNotRunBillingOrScheduling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keys := &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-existing", Status: "active", GroupIDs: []int64{12, 34}}, allowed: map[int64]bool{1: true}}
	h := NewGroupProbeHandler(nil, &probeTestStore{})
	h.keys = keys
	h.SetGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("catalog must not enter billable gateway")
		w.WriteHeader(403)
	}))
	list := func(c *gin.Context) {
		key, _ := middleware.GetAPIKeyFromContext(c)
		c.JSON(200, gin.H{"data": []gin.H{{"id": key.Group.Platform + "-model"}}})
	}
	h.SetModelCatalog(list, list)
	router := gin.New()
	router.GET("/models", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Next()
	}, h.Models)
	w := probeTestRequest(router, 1, "GET", "/models?key_id=91&group_id=34", "")
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "gemini-model")
}

func TestGroupProbeResponseFormats(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		tokens    int64
	}{
		{`{"content":[{"type":"thinking","text":"secret"},{"type":"text","text":"answer"}],"usage":{"input_tokens":10,"output_tokens":20}}`, "answer", 30},
		{`{"choices":[{"message":{"content":"answer"}}],"usage":{"total_tokens":42}}`, "answer", 42},
		{`{"output":[{"content":[{"type":"output_text","text":"answer"}]}],"usage":{"total_tokens":9}}`, "answer", 9},
		{`{"candidates":[{"content":{"parts":[{"thought":true,"text":"hidden"},{"text":"answer"}]}}],"usageMetadata":{"totalTokenCount":12}}`, "answer", 12},
		{"data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10}}}\n\ndata: {\"delta\":{\"text\":\"answer\"}}\n\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":20}}\n\n", "answer", 30},
		{"data: {\"type\":\"response.output_text.delta\",\"delta\":\"answer\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"content\":[{\"text\":\"answer\"}]}],\"usage\":{\"total_tokens\":7}}}\n\n", "answer", 7},
	} {
		text, tokens, err := probeResponseText([]byte(tc.raw))
		require.NoError(t, err)
		require.Equal(t, tc.want, text)
		require.NotNil(t, tokens)
		require.Equal(t, tc.tokens, *tokens)
	}
	_, _, err := probeResponseText([]byte("data: {\"delta\":{\"text\":\"partial\"}}\n\ndata: {\"type\":\"error\",\"error\":{\"message\":\"capacity failed\"}}\n\n"))
	require.ErrorContains(t, err, "capacity failed")
}

func TestGroupProbeCaptureLimit(t *testing.T) {
	c := &probeCapture{header: make(http.Header)}
	_, err := c.Write(bytes.Repeat([]byte("a"), 3*1024*1024))
	require.NoError(t, err)
	require.True(t, c.overflow)
	require.Equal(t, 2*1024*1024, c.body.Len())
	// Model results never contain per-user identifiers when serialized.
	data, _ := json.Marshal(service.GroupProbeResult{CreatedAt: time.Now()})
	require.NotContains(t, string(data), "user_id")
}

func TestGroupProbeConcurrentRuns(t *testing.T) {
	store := &probeTestStore{}
	gin.SetMode(gin.TestMode)
	keys := &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-existing", Status: "active", GroupIDs: []int64{12}}, allowed: map[int64]bool{1: true}}
	h := &GroupProbeHandler{keys: keys, repo: store, inflight: make(map[int64]bool)}
	started, release := make(chan struct{}), make(chan struct{})
	h.SetGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte(`{"output":[{"content":[{"text":"answer"}]}]}`))
	}))
	router := gin.New()
	router.POST("/run", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Next()
	}, h.Run)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- probeTestRequest(router, 1, "POST", "/run", probeTestBody) }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("probe did not start")
	}
	w := probeTestRequest(router, 1, "POST", "/run", probeTestBody)
	require.Equal(t, 429, w.Code)
	close(release)
	select {
	case w = <-done:
		require.Equal(t, 200, w.Code)
	case <-time.After(5 * time.Second):
		t.Fatal("probe did not finish")
	}
	require.Len(t, store.rows, 1)
}

func TestGroupProbeNativeEndpoints(t *testing.T) {
	for _, tc := range []struct{ platform, path, field string }{
		{"openai", "/v1/responses", "input"}, {"anthropic", "/v1/messages", "messages"}, {"antigravity", "/antigravity/v1/messages", "messages"}, {"gemini", "/v1beta/models/test-model:generateContent", "contents"}, {"deepseek", "/v1/chat/completions", "messages"}, {"composite", "/v1/chat/completions", "messages"},
	} {
		path, body := probeRequestBody(tc.platform, "test-model", "prompt")
		require.Equal(t, tc.path, path)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(body, &payload))
		require.NotNil(t, payload[tc.field])
		require.Contains(t, string(body), "prompt")
	}
}

func TestGroupProbeHistoryIndependentOfModelDiscovery(t *testing.T) {
	store := &probeTestStore{rows: []service.GroupProbeResult{{ID: 1, GroupID: 12, Model: "model-a", Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Text: "shared a"}, {ID: 2, GroupID: 12, Model: "model-b", Mode: "pelican", QuestionID: service.GroupProbePelicanQuestionID, Text: "shared b"}, {ID: 3, GroupID: 34, Model: "private-group", Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Text: "outside"}}}
	router, _, _ := newProbeTestServer(t, store, `{}`)
	w := probeTestRequest(router, 2, "GET", "/api/v1/group-probes/history?group_id=12", "")
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "shared a")
	require.NotContains(t, w.Body.String(), "shared b")
	require.NotContains(t, w.Body.String(), "outside")
}

func TestGroupProbeCatalogUsesRealGatewayModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keys := &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-existing", Status: "active", GroupIDs: []int64{12, 34}}, allowed: map[int64]bool{1: true}}
	accounts := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		12: {{ID: 1, Platform: service.PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"catalog-gpt": "upstream"}}}},
		34: {{ID: 2, Platform: service.PlatformGemini, Credentials: map[string]any{"model_mapping": map[string]any{"catalog-gemini": "upstream"}}}},
	}}
	gateway := newGatewayModelsHandlerForTest(accounts)
	h := NewGroupProbeHandler(nil, &probeTestStore{})
	h.keys = keys
	h.SetModelCatalog(gateway.Models, gateway.AntigravityModels)
	router := gin.New()
	router.GET("/models", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Next()
	}, h.Models)
	for _, tc := range []struct{ group, model, absent string }{{"12", "catalog-gpt", "catalog-gemini"}, {"34", "catalog-gemini", "catalog-gpt"}} {
		w := probeTestRequest(router, 1, "GET", "/models?key_id=91&group_id="+tc.group, "")
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.model)
		require.NotContains(t, w.Body.String(), tc.absent)
	}
}
