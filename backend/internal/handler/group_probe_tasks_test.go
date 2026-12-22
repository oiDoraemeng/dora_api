package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type probeTaskTestStore struct {
	probeTestStore
	tasksMu  sync.Mutex
	tasks    map[int64]*service.GroupProbeTask
	saveFail bool
}

func (s *probeTaskTestStore) SaveTask(_ context.Context, user int64, task *service.GroupProbeTask) error {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	if s.saveFail {
		return errors.New("storage offline")
	}
	raw, _ := json.Marshal(task)
	var copy service.GroupProbeTask
	_ = json.Unmarshal(raw, &copy)
	if s.tasks == nil {
		s.tasks = make(map[int64]*service.GroupProbeTask)
	}
	s.tasks[user] = &copy
	return nil
}
func (s *probeTaskTestStore) GetTask(_ context.Context, user, key int64) (*service.GroupProbeTask, error) {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	task := s.tasks[user]
	if task == nil || task.KeyID != key {
		return nil, nil
	}
	raw, _ := json.Marshal(task)
	var copy service.GroupProbeTask
	_ = json.Unmarshal(raw, &copy)
	return &copy, nil
}
func taskTestServer(store *probeTaskTestStore, gateway http.Handler) (*gin.Engine, *GroupProbeHandler) {
	gin.SetMode(gin.TestMode)
	group := int64(12)
	h := &GroupProbeHandler{keys: &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-existing", Status: "active", GroupID: &group, GroupIDs: []int64{12}}, allowed: map[int64]bool{1: true, 2: true}}, repo: store, inflight: make(map[int64]bool), gateway: gateway}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if c.GetHeader("X-Test-User") == "1" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		} else if c.GetHeader("X-Test-User") == "2" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
		}
	})
	router.POST("/tasks", h.StartTask)
	router.GET("/tasks", h.Task)
	router.POST("/tasks/:id/stop", h.StopTask)
	return router, h
}
func taskFromResponse(t *testing.T, r *httptest.ResponseRecorder) *service.GroupProbeTask {
	t.Helper()
	require.Equal(t, 200, r.Code, r.Body.String())
	var envelope struct {
		Data *service.GroupProbeTask `json:"data"`
	}
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &envelope))
	return envelope.Data
}
func TestProbeTaskSurvivesDisconnectAndStopsOnlyExplicitly(t *testing.T) {
	store := &probeTaskTestStore{}
	var calls atomic.Int32
	second := make(chan struct{})
	var signalSecond sync.Once
	gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-existing" {
			t.Error("ordinary key authentication missing")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		encoded, _ := json.Marshal(body)
		if strings.Contains(string(encoded), "standard_answer") {
			t.Error("reference answer was sent upstream")
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(encoded), "%35%20suspects") {
			_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"Final answer: 1\"}\n\ndata: [DONE]\n\n"))
			return
		}
		_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"Currently streaming a second answer with enough text\"}\n\n"))
		signalSecond.Do(func() { close(second) })
		<-r.Context().Done()
	})
	router, h := taskTestServer(store, gateway)
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("POST", "/tasks", strings.NewReader(`{"key_id":91,"group_id":12,"model":"m","question_id":"all"}`)).WithContext(ctx)
	req.Header.Set("X-Test-User", "1")
	reply := httptest.NewRecorder()
	router.ServeHTTP(reply, req)
	task := taskFromResponse(t, reply)
	require.Len(t, task.Items, 9)
	cancel()
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		t.Fatal("queue did not continue after browser disconnect")
	}
	require.Eventually(t, func() bool {
		h.mu.Lock()
		w := h.tasks[1]
		h.mu.Unlock()
		if w == nil {
			return false
		}
		state := w.snapshot()
		running := 0
		for _, item := range state.Items {
			if item.Status == "running" {
				running++
			}
		}
		return state.Items[0].Status == "success" && running == 3 && calls.Load() == 4
	}, 5*time.Second, 10*time.Millisecond)
	current := taskFromResponse(t, probeTestRequest(router, 1, "GET", "/tasks?key_id=91", ""))
	require.Equal(t, "running", current.Status)
	require.Equal(t, "success", current.Items[0].Status)
	require.Equal(t, "running", current.Items[1].Status)
	require.Equal(t, "pending", current.Items[8].Status)
	require.Contains(t, current.Items[1].Text, "Currently streaming")
	require.NotContains(t, string(mustTaskJSON(current)), "sk-existing")
	require.Nil(t, taskFromResponse(t, probeTestRequest(router, 2, "GET", "/tasks?key_id=91", "")))
	require.Equal(t, 404, probeTestRequest(router, 2, "POST", "/tasks/"+task.ID+"/stop", "").Code)
	reconnected := taskFromResponse(t, probeTestRequest(router, 1, "POST", "/tasks", `{"key_id":91,"group_id":12,"model":"new-model","question_id":"all"}`))
	require.Equal(t, task.ID, reconnected.ID)
	require.Equal(t, "m", reconnected.Model)
	require.Equal(t, int32(4), calls.Load(), "reconnecting must not submit more model requests")
	discovered := taskFromResponse(t, probeTestRequest(router, 1, "GET", "/tasks?key_id=92&active=1", ""))
	require.Equal(t, task.ID, discovered.ID)
	require.Equal(t, int64(91), discovered.KeyID)
	require.Nil(t, taskFromResponse(t, probeTestRequest(router, 2, "GET", "/tasks?key_id=92&active=1", "")))
	require.Equal(t, 200, probeTestRequest(router, 1, "POST", "/tasks/"+task.ID+"/stop", "").Code)
	require.Eventually(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return !h.inflight[1] }, 5*time.Second, 10*time.Millisecond)
	stopped := taskFromResponse(t, probeTestRequest(router, 1, "GET", "/tasks?key_id=91", ""))
	require.Equal(t, "stopped", stopped.Status)
	require.Equal(t, "cancelled", stopped.Items[1].Status)
	require.Equal(t, "pending", stopped.Items[8].Status)
	require.Equal(t, int32(4), calls.Load())
	require.NotNil(t, stopped.Items[0].Result)
}
func mustTaskJSON(task *service.GroupProbeTask) []byte { raw, _ := json.Marshal(task); return raw }
func TestProbeTaskFinishesCanonicalQueueAndKeepsFailedItemsSmall(t *testing.T) {
	store := &probeTaskTestStore{}
	var calls atomic.Int32
	router, h := taskTestServer(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body any
		_ = json.NewDecoder(r.Body).Decode(&body)
		encoded, _ := json.Marshal(body)
		if strings.Contains(string(encoded), "32 20 69 64 65 6E 74 69 63") {
			w.WriteHeader(503)
			_, _ = w.Write([]byte(`{"error":{"message":"upstream unavailable"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output_text":"Final answer: 1"}`))
	}))
	taskFromResponse(t, probeTestRequest(router, 1, "POST", "/tasks", `{"key_id":91,"group_id":12,"model":"m","question_id":"all"}`))
	require.Eventually(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return !h.inflight[1] }, 5*time.Second, 10*time.Millisecond)
	state := taskFromResponse(t, probeTestRequest(router, 1, "GET", "/tasks?key_id=91", ""))
	require.Equal(t, "completed", state.Status)
	require.Equal(t, int32(9), calls.Load())
	for i, item := range state.Items {
		if i == 1 {
			require.Equal(t, "error", item.Status)
			require.Nil(t, item.Result)
			require.Empty(t, item.Text)
		} else {
			require.Equal(t, "success", item.Status)
			require.NotNil(t, item.Result)
		}
	}
	require.Empty(t, store.rows, "private reasoning must not enter shared history")
	// A new process can reload the completed task without another model call.
	recovered, _ := taskTestServer(store, nil)
	loaded := taskFromResponse(t, probeTestRequest(recovered, 1, "GET", "/tasks?key_id=91", ""))
	require.Equal(t, state.ID, loaded.ID)
	require.Equal(t, "completed", loaded.Status)
}
func TestProbeTaskStorageFailureAndRestartNeverReplay(t *testing.T) {
	store := &probeTaskTestStore{saveFail: true}
	router, _ := taskTestServer(store, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("must not call upstream before persistence") }))
	require.Equal(t, 500, probeTestRequest(router, 1, "POST", "/tasks", `{"key_id":91,"group_id":12,"model":"m","question_id":"all"}`).Code)
	require.Equal(t, 400, probeTestRequest(router, 1, "POST", "/tasks", `{"key_id":91,"group_id":12,"model":"m","question_id":"not-a-question"}`).Code)
	store.saveFail = false
	saved := &service.GroupProbeTask{ID: "old-task", KeyID: 91, GroupID: 12, Status: "running", All: true, Items: []service.GroupProbeTaskItem{{QuestionID: "reasoning-q1-v1", Status: "success", Result: &service.GroupProbeResult{Text: "Final answer: 1"}}, {QuestionID: "reasoning-q2-v1", Status: "running"}, {QuestionID: "reasoning-q3-v1", Status: "pending"}}}
	require.NoError(t, store.SaveTask(context.Background(), 1, saved))
	state := taskFromResponse(t, probeTestRequest(router, 1, "GET", "/tasks?key_id=91", ""))
	require.Equal(t, "interrupted", state.Status)
	require.NotNil(t, state.Items[0].Result)
	require.Equal(t, "cancelled", state.Items[1].Status)
	require.Equal(t, "pending", state.Items[2].Status)
}

// Fifty independent users all reach three concurrent model calls before any
// simulated upstream request completes. No paid upstream is used by this test.
type probeConcurrentKeys struct{}

func (*probeConcurrentKeys) GetByID(_ context.Context, id int64) (*service.APIKey, error) {
	if id < 1001 || id > 1050 {
		return nil, errors.New("unknown key")
	}
	group := int64(12)
	return &service.APIKey{ID: id, UserID: id - 1000, Key: fmt.Sprintf("test-user-%d", id-1000), Status: "active", GroupID: &group, GroupIDs: []int64{12}}, nil
}
func (*probeConcurrentKeys) GetAvailableGroups(_ context.Context, id int64) ([]service.Group, error) {
	return []service.Group{{ID: 12, Platform: "openai"}}, nil
}
func TestProbeTasksFiftyConcurrentUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var active, peak, total atomic.Int32
	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := active.Add(1)
		defer active.Add(-1)
		total.Add(1)
		for old := peak.Load(); now > old; old = peak.Load() {
			if peak.CompareAndSwap(old, now) {
				break
			}
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output_text":"26"}`))
	})
	h := &GroupProbeHandler{keys: &probeConcurrentKeys{}, repo: &probeTaskTestStore{}, gateway: gateway, inflight: make(map[int64]bool)}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		id, _ := strconv.ParseInt(c.GetHeader("X-Test-User"), 10, 64)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
	})
	router.POST("/tasks", h.StartTask)
	router.GET("/tasks", h.Task)
	started := time.Now()
	var clients sync.WaitGroup
	for user := int64(1); user <= 50; user++ {
		clients.Add(1)
		go func(user int64) {
			defer clients.Done()
			r := probeTestRequest(router, user, "POST", "/tasks", fmt.Sprintf(`{"key_id":%d,"group_id":12,"model":"user-%d","question_id":"all"}`, user+1000, user))
			if r.Code != 200 {
				t.Errorf("user %d: start status %d", user, r.Code)
			}
		}(user)
	}
	clients.Wait()
	require.Eventually(t, func() bool { return active.Load() == 150 }, 10*time.Second, 10*time.Millisecond, "all 50 users must reach three simultaneous calls")
	for user := int64(1); user <= 50; user++ {
		state := taskFromResponse(t, probeTestRequest(router, user, "GET", fmt.Sprintf("/tasks?key_id=%d", user+1000), ""))
		require.Equal(t, user+1000, state.KeyID)
		require.Equal(t, fmt.Sprintf("user-%d", user), state.Model)
		running := 0
		for _, item := range state.Items {
			if item.Status == "running" {
				running++
			}
		}
		require.Equal(t, 3, running)
	}
	releaseOnce.Do(func() { close(release) })
	require.Eventually(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.inflight) == 0 }, 10*time.Second, 10*time.Millisecond)
	require.Equal(t, int32(450), total.Load())
	require.Equal(t, int32(150), peak.Load())
	for user := int64(1); user <= 50; user++ {
		state := taskFromResponse(t, probeTestRequest(router, user, "GET", fmt.Sprintf("/tasks?key_id=%d", user+1000), ""))
		require.Equal(t, "completed", state.Status)
		for _, item := range state.Items {
			require.Equal(t, "success", item.Status)
		}
	}
	t.Logf("50 users, 450 completed questions, peak %d upstream calls, duration %s", peak.Load(), time.Since(started))
}

// Concurrent starts must also reconnect while the first task is still saving.
type probePendingTaskStore struct {
	*probeTaskTestStore
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *probePendingTaskStore) SaveTask(ctx context.Context, user int64, task *service.GroupProbeTask) error {
	var waitErr error
	s.once.Do(func() {
		close(s.entered)
		select {
		case <-s.release:
		case <-ctx.Done():
			waitErr = ctx.Err()
		}
	})
	if waitErr != nil {
		return waitErr
	}
	return s.probeTaskTestStore.SaveTask(ctx, user, task)
}
func TestProbeTaskConcurrentStartReconnectsDuringPersistence(t *testing.T) {
	store := &probePendingTaskStore{probeTaskTestStore: &probeTaskTestStore{}, entered: make(chan struct{}), release: make(chan struct{})}
	gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	router, h := taskTestServer(store.probeTaskTestStore, gateway)
	h.repo = store
	t.Cleanup(func() {
		h.mu.Lock()
		work := h.tasks[1]
		h.mu.Unlock()
		if work != nil {
			work.cancel()
		}
	})
	body := `{"key_id":91,"group_id":12,"model":"m","question_id":"all"}`
	first := make(chan *httptest.ResponseRecorder, 1)
	duplicate := make(chan *httptest.ResponseRecorder, 1)
	read := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- probeTestRequest(router, 1, "POST", "/tasks", body) }()
	select {
	case <-store.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("initial save did not start")
	}
	go func() { duplicate <- probeTestRequest(router, 1, "POST", "/tasks", body) }()
	go func() { read <- probeTestRequest(router, 1, "GET", "/tasks?key_id=91&active=1", "") }()
	select {
	case <-duplicate:
		t.Fatal("duplicate start must wait for persistence")
	case <-time.After(25 * time.Millisecond):
	}
	select {
	case <-read:
		t.Fatal("task observation must wait for persistence")
	default:
	}
	close(store.release)
	take := func(ch <-chan *httptest.ResponseRecorder) *service.GroupProbeTask {
		t.Helper()
		select {
		case r := <-ch:
			return taskFromResponse(t, r)
		case <-time.After(5 * time.Second):
			t.Fatal("task response timed out")
			return nil
		}
	}
	state := take(first)
	require.Equal(t, state.ID, take(duplicate).ID)
	require.Equal(t, state.ID, take(read).ID)
	require.Equal(t, 200, probeTestRequest(router, 1, "POST", "/tasks/"+state.ID+"/stop", "").Code)
	require.Eventually(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return !h.inflight[1] }, 5*time.Second, 10*time.Millisecond)
}
func TestProbeTaskForegroundConflictHasActionableReason(t *testing.T) {
	router, h := taskTestServer(&probeTaskTestStore{}, nil)
	h.inflight[1] = true
	r := probeTestRequest(router, 1, "POST", "/tasks", `{"key_id":91,"group_id":12,"model":"m","question_id":"all"}`)
	require.Equal(t, 429, r.Code)
	require.Contains(t, r.Body.String(), "PROBE_REQUEST_RUNNING")
	require.NotContains(t, r.Body.String(), "A probe is already running")
}

func TestProbeForegroundRequestFindsActiveTaskConflict(t *testing.T) {
	router, h := taskTestServer(&probeTaskTestStore{}, nil)
	router.POST("/run", h.Run)
	h.inflight[1] = true
	h.tasks = map[int64]*probeTaskWork{1: {state: service.GroupProbeTask{ID: "active-task", KeyID: 91, GroupID: 12, Status: "running"}}}
	r := probeTestRequest(router, 1, "POST", "/run", `{"key_id":91,"group_id":12,"model":"m","mode":"candy"}`)
	require.Equal(t, 429, r.Code)
	require.Contains(t, r.Body.String(), "PROBE_TASK_RUNNING")
}
