package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const probeTaskWorkers = 3
const probeTaskCallCapacity = 150 // 50 users can each run three questions.

type probeTaskWork struct {
	mu        sync.Mutex
	persistMu sync.Mutex
	state     service.GroupProbeTask
	cancel    context.CancelFunc
	ready     chan struct{}
	startErr  error
}

func (w *probeTaskWork) snapshot() service.GroupProbeTask {
	w.mu.Lock()
	defer w.mu.Unlock()
	state := w.state
	state.Items = append([]service.GroupProbeTaskItem(nil), w.state.Items...)
	return state
}
func (h *GroupProbeHandler) taskStore(c *gin.Context) (service.GroupProbeTaskRepository, bool) {
	store, ok := h.repo.(service.GroupProbeTaskRepository)
	if !ok {
		response.InternalError(c, "Task storage is unavailable")
	}
	return store, ok
}

// StartTask commits the queue before launching it. Disconnecting the page only
// detaches observation; only StopTask cancels the billable work.
func (h *GroupProbeHandler) StartTask(c *gin.Context) {
	var input struct {
		KeyID      int64  `json:"key_id"`
		GroupID    int64  `json:"group_id"`
		Model      string `json:"model"`
		QuestionID string `json:"question_id"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ShouldBindJSON(&input) != nil || input.KeyID <= 0 || input.GroupID <= 0 || strings.TrimSpace(input.Model) == "" || len(input.Model) > 200 {
		response.BadRequest(c, "Invalid reasoning task")
		return
	}
	items := []service.GroupProbeTaskItem{}
	for _, question := range service.GroupProbeQuestions() {
		if question.Mode == "reasoning" && (input.QuestionID == "all" || question.ID == input.QuestionID) {
			items = append(items, service.GroupProbeTaskItem{QuestionID: question.ID, Status: "pending"})
		}
	}
	if len(items) == 0 {
		response.BadRequest(c, "Invalid reasoning question")
		return
	}
	if _, ok := h.savedKey(c, input.KeyID, input.GroupID); !ok {
		return
	}
	store, ok := h.taskStore(c)
	if !ok {
		return
	}
	subject, _ := middleware.GetAuthSubjectFromContext(c)
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		response.InternalError(c, "Could not create task")
		return
	}
	state := service.GroupProbeTask{ID: hex.EncodeToString(idBytes), KeyID: input.KeyID, GroupID: input.GroupID, Model: input.Model, Status: "running", All: input.QuestionID == "all", Concurrency: probeTaskWorkers, Items: items, UpdatedAt: time.Now().UTC()}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 30*time.Minute)
	work := &probeTaskWork{state: state, cancel: cancel, ready: make(chan struct{})}
	work.state.Items = append([]service.GroupProbeTaskItem(nil), state.Items...)
	h.mu.Lock()
	if existing := h.tasks[subject.UserID]; existing != nil {
		h.mu.Unlock()
		cancel()
		h.respondTask(c, existing)
		return
	}
	if h.inflight[subject.UserID] {
		h.mu.Unlock()
		cancel()
		response.ErrorWithDetails(c, 429, "Another test request is still finishing", "PROBE_REQUEST_RUNNING", nil)
		return
	}
	if h.inflight == nil {
		h.inflight = make(map[int64]bool)
	}
	if h.tasks == nil {
		h.tasks = make(map[int64]*probeTaskWork)
	}
	h.inflight[subject.UserID] = true
	h.tasks[subject.UserID] = work
	h.mu.Unlock()
	// Publish a pending reservation before saving, so simultaneous tabs wait for
	// the same task instead of launching or billing duplicate model calls.
	saveCtx, saveCancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	err := store.SaveTask(saveCtx, subject.UserID, &state)
	saveCancel()
	if err != nil {
		work.mu.Lock()
		work.startErr = err
		work.mu.Unlock()
		h.mu.Lock()
		delete(h.inflight, subject.UserID)
		delete(h.tasks, subject.UserID)
		h.mu.Unlock()
		close(work.ready)
		cancel()
		response.InternalError(c, "Could not save task")
		return
	}
	original := c.Request.Clone(ctx)
	original.Body = nil
	go h.runTask(ctx, subject.UserID, work, store, original, c.GetString("group_probe_platform"))
	close(work.ready)
	response.Success(c, state)
}

// Reconnecting is read-only: it never resubmits questions to the gateway.
func (h *GroupProbeHandler) respondTask(c *gin.Context, work *probeTaskWork) {
	if work.ready != nil {
		select {
		case <-work.ready:
		case <-c.Request.Context().Done():
			return
		}
	}
	work.mu.Lock()
	failed := work.startErr != nil
	work.mu.Unlock()
	if failed {
		response.InternalError(c, "Could not save task")
		return
	}
	response.Success(c, work.snapshot())
}

func (h *GroupProbeHandler) runTask(ctx context.Context, userID int64, work *probeTaskWork, store service.GroupProbeTaskRepository, original *http.Request, platform string) {
	persist := func() error {
		work.persistMu.Lock()
		defer work.persistMu.Unlock()
		state := work.snapshot()
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return store.SaveTask(saveCtx, userID, &state)
	}
	interrupt := func() { work.mu.Lock(); work.state.Status = "interrupted"; work.mu.Unlock(); work.cancel() }
	defer func() {
		if recover() != nil {
			interrupt()
		}
		work.mu.Lock()
		if work.state.Status == "running" {
			if ctx.Err() != nil {
				work.state.Status = "stopped"
			} else {
				work.state.Status = "completed"
			}
		}
		for i := range work.state.Items {
			if work.state.Items[i].Status == "running" {
				work.state.Items[i].Status = "cancelled"
				work.state.Items[i].Text = ""
			}
		}
		work.state.UpdatedAt = time.Now().UTC()
		work.mu.Unlock()
		_ = persist()
		work.cancel()
		h.mu.Lock()
		delete(h.inflight, userID)
		delete(h.tasks, userID)
		h.mu.Unlock()
	}()
	h.mu.Lock()
	if h.callSlots == nil {
		h.callSlots = make(chan struct{}, probeTaskCallCapacity)
	}
	slots := h.callSlots
	h.mu.Unlock()
	state := work.snapshot()
	jobs := make(chan int, len(state.Items))
	for i := range state.Items {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for worker := 0; worker < min(probeTaskWorkers, len(state.Items)); worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() {
				if recover() != nil {
					interrupt()
				}
			}()
			for index := range jobs {
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					return
				}
				func() {
					defer func() { <-slots }()
					if ctx.Err() != nil {
						return
					}
					key, err := h.keys.GetByID(ctx, state.KeyID)
					allowed := false
					selectedPlatform := platform
					if err == nil && key != nil && key.UserID == userID && key.Status == "active" && (key.ExpiresAt == nil || key.ExpiresAt.After(time.Now())) {
						groups, groupErr := h.keys.GetAvailableGroups(ctx, userID)
						for _, group := range groups {
							if group.ID == state.GroupID && groupErr == nil {
								selectedPlatform = group.Platform
								for _, bound := range key.BoundGroupIDs() {
									if bound == state.GroupID {
										allowed = true
									}
								}
							}
						}
					}
					if !allowed {
						interrupt()
						return
					}
					question, _ := service.GroupProbeQuestionByID(state.Items[index].QuestionID)
					work.mu.Lock()
					work.state.Items[index].Status = "running"
					work.state.UpdatedAt = time.Now().UTC()
					work.mu.Unlock()
					if persist() != nil {
						interrupt()
						return
					}
					if ctx.Err() != nil {
						return
					}
					callCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
					result, _ := h.executeProbe(callCtx, original, key, state.GroupID, state.Model, "reasoning", question.ID, question.Prompt, selectedPlatform, true, func(text string) {
						work.mu.Lock()
						work.state.Items[index].Text += text
						work.state.UpdatedAt = time.Now().UTC()
						work.mu.Unlock()
					})
					cancel()
					if result.Status == "success" && ctx.Err() == nil {
						if archive, ok := h.repo.(service.GroupProbeHistoryRepository); ok {
							saveCtx, saveCancel := context.WithTimeout(ctx, 5*time.Second)
							err = archive.SavePrivateResult(saveCtx, userID, state.KeyID, state.ID, &result)
							saveCancel()
							if err != nil {
								interrupt()
								return
							}
						}
					}
					work.mu.Lock()
					item := &work.state.Items[index]
					item.Text = ""
					if ctx.Err() != nil {
						item.Status = "cancelled"
					} else {
						item.Status = result.Status
						if result.Status == "success" {
							item.Result = &result
						}
					}
					work.state.UpdatedAt = time.Now().UTC()
					work.mu.Unlock()
					if persist() != nil {
						interrupt()
					}
				}()
				if ctx.Err() != nil {
					return
				}
			}
		}()
	}
	workers.Wait()
}
func (h *GroupProbeHandler) Task(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	keyID, err := strconv.ParseInt(c.Query("key_id"), 10, 64)
	if err != nil || keyID <= 0 {
		response.BadRequest(c, "Invalid key")
		return
	}
	h.mu.Lock()
	work := h.tasks[subject.UserID]
	h.mu.Unlock()
	if work != nil {
		state := work.snapshot()
		if state.KeyID == keyID || c.Query("active") == "1" {
			h.respondTask(c, work)
			return
		}
	}
	store, ok := h.taskStore(c)
	if !ok {
		return
	}
	task, err := store.GetTask(c.Request.Context(), subject.UserID, keyID)
	if err != nil {
		response.InternalError(c, "Could not load task")
		return
	}
	// A server restart never replays billable requests. Preserve completed items.
	if task != nil && task.Status == "running" {
		h.mu.Lock()
		active := h.tasks[subject.UserID]
		h.mu.Unlock()
		if active != nil {
			state := active.snapshot()
			if state.KeyID == keyID {
				response.Success(c, state)
				return
			}
		}
		task.Status = "interrupted"
		for i := range task.Items {
			if task.Items[i].Status == "running" {
				task.Items[i].Status = "cancelled"
				task.Items[i].Text = ""
			}
		}
	}
	response.Success(c, task)
}
func (h *GroupProbeHandler) StopTask(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	h.mu.Lock()
	work := h.tasks[subject.UserID]
	h.mu.Unlock()
	if work == nil || work.snapshot().ID != c.Param("id") {
		response.NotFound(c, "Running task not found")
		return
	}
	work.cancel()
	response.Success(c, gin.H{"stopping": true})
}
