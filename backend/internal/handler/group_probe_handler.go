package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type probeKeyAccess interface {
	GetByID(context.Context, int64) (*service.APIKey, error)
	GetAvailableGroups(context.Context, int64) ([]service.Group, error)
}

type GroupProbeHandler struct {
	keys      probeKeyAccess
	repo      service.GroupProbeRepository
	gateway   http.Handler
	catalog   http.Handler
	mu        sync.Mutex
	inflight  map[int64]bool
	tasks     map[int64]*probeTaskWork
	callSlots chan struct{}
	bazaar    *bazaarProbeService
}

func NewGroupProbeHandler(keys *service.APIKeyService, repo service.GroupProbeRepository) *GroupProbeHandler {
	return &GroupProbeHandler{keys: keys, repo: repo, inflight: make(map[int64]bool)}
}

// SetGateway uses the registered router, so the ordinary key auth, quotas,
// model policies, subscriptions, routing, usage logging and billing all execute.
func (h *GroupProbeHandler) SetGateway(gateway http.Handler) { h.gateway = gateway }

type probeCatalogKey struct{}

// Catalog reads are authenticated by the panel and scoped to a saved, owned
// key/group. They must not run request billing or smart scheduling policies.
func (h *GroupProbeHandler) SetModelCatalog(models, antigravity gin.HandlerFunc) {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		key, _ := c.Request.Context().Value(probeCatalogKey{}).(*service.APIKey)
		if key == nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set(string(middleware.ContextKeyAPIKey), key)
	})
	router.GET("/v1/models", models)
	router.GET("/antigravity/v1/models", antigravity)
	h.catalog = router
}

func (h *GroupProbeHandler) allowedGroup(c *gin.Context, id int64) bool {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return false
	}
	groups, err := h.keys.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return false
	}
	for _, group := range groups {
		if group.ID == id {
			c.Set("group_probe_platform", group.Platform)
			copyGroup := group
			c.Set("group_probe_group", &copyGroup)
			return true
		}
	}
	response.NotFound(c, "Group not available")
	return false
}

func (h *GroupProbeHandler) savedKey(c *gin.Context, keyID, groupID int64) (*service.APIKey, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return nil, false
	}
	key, err := h.keys.GetByID(c.Request.Context(), keyID)
	if err != nil || key == nil || key.UserID != subject.UserID {
		response.NotFound(c, "API key not found")
		return nil, false
	}
	bound := false
	for _, id := range key.BoundGroupIDs() {
		if id == groupID {
			bound = true
		}
	}
	if !bound {
		response.BadRequest(c, "Save this group on the key before testing")
		return nil, false
	}
	if key.Status != "active" || (key.ExpiresAt != nil && !key.ExpiresAt.After(time.Now())) {
		response.Forbidden(c, "API key is inactive or expired")
		return nil, false
	}
	if !h.allowedGroup(c, groupID) {
		return nil, false
	}
	return key, true
}

func (h *GroupProbeHandler) History(c *gin.Context) {
	if c.Query("page_size") != "" {
		h.historyPage(c)
		return
	}
	groupID, err := strconv.ParseInt(c.Query("group_id"), 10, 64)
	model := strings.TrimSpace(c.Query("model"))
	questionID := c.DefaultQuery("question_id", service.GroupProbeCandyQuestionID)
	question, valid := service.GroupProbeQuestionByID(questionID)
	if err != nil || groupID <= 0 || len(model) > 200 {
		response.BadRequest(c, "Invalid group or model")
		return
	}
	if !h.allowedGroup(c, groupID) {
		return
	}
	if !valid || (question.Mode != "candy" && question.Mode != "pelican") {
		response.BadRequest(c, "Invalid shared question")
		return
	}
	results, err := h.repo.List(c.Request.Context(), groupID, model, questionID)
	if err != nil {
		response.InternalError(c, "Could not load shared probe history")
		return
	}
	response.Success(c, results)
}

// Questions supplies exactly the same canonical prompts that Run sends upstream.
func (h *GroupProbeHandler) Questions(c *gin.Context) {
	if _, ok := middleware.GetAuthSubjectFromContext(c); !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	response.Success(c, service.GroupProbeQuestions())
}

// Models requires a saved owned key but does not generate model tokens.
func (h *GroupProbeHandler) Models(c *gin.Context) {
	keyID, e1 := strconv.ParseInt(c.Query("key_id"), 10, 64)
	groupID, e2 := strconv.ParseInt(c.Query("group_id"), 10, 64)
	if e1 != nil || e2 != nil || keyID <= 0 || groupID <= 0 {
		response.BadRequest(c, "Invalid key or group")
		return
	}
	key, ok := h.savedKey(c, keyID, groupID)
	if !ok {
		return
	}
	path := "/v1/models"
	if c.GetString("group_probe_platform") == "antigravity" {
		path = "/antigravity/v1/models"
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	selectedGroup, _ := c.Get("group_probe_group")
	group, _ := selectedGroup.(*service.Group)
	copyKey := *key
	copyKey.GroupID, copyKey.Group = &groupID, group
	ctx = context.WithValue(ctx, probeCatalogKey{}, &copyKey)
	recorder := h.dispatchTo(h.catalog, ctx, c.Request, &copyKey, groupID, http.MethodGet, path, nil)
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if recorder.code != http.StatusOK || json.Unmarshal(recorder.body.Bytes(), &payload) != nil || payload.Data == nil {
		response.BadRequest(c, probeGatewayError(recorder.code, recorder.body.Bytes()))
		return
	}
	ids := make([]string, 0, len(payload.Data))
	seen := make(map[string]bool)
	for _, model := range payload.Data {
		if model.ID != "" && !seen[model.ID] {
			ids = append(ids, model.ID)
			seen[model.ID] = true
		}
	}
	response.Success(c, ids)
}

func (h *GroupProbeHandler) Run(c *gin.Context) {
	var input struct {
		KeyID      int64  `json:"key_id"`
		GroupID    int64  `json:"group_id"`
		Model      string `json:"model"`
		Mode       string `json:"mode"`
		QuestionID string `json:"question_id"`
		Prompt     string `json:"prompt"`
		Stream     bool   `json:"stream"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 100_000)
	if c.ShouldBindJSON(&input) != nil || input.KeyID <= 0 || input.GroupID <= 0 || strings.TrimSpace(input.Model) == "" || len(input.Model) > 200 {
		response.BadRequest(c, "Invalid probe request")
		return
	}
	prompt := input.Prompt
	switch input.Mode {
	case "candy":
		if input.QuestionID == "" {
			input.QuestionID = service.GroupProbeCandyQuestionID
		}
	case "pelican":
		if input.QuestionID == "" {
			input.QuestionID = service.GroupProbePelicanQuestionID
		}
	case "reasoning":
		// A specific catalog question is required; the client cannot override it.
	case "custom":
		input.QuestionID = "custom"
		if strings.TrimSpace(prompt) == "" || len(prompt) > 80_000 {
			response.BadRequest(c, "Custom prompt is required (maximum 20000 characters)")
			return
		}
	default:
		response.BadRequest(c, "Invalid probe mode")
		return
	}
	if input.Mode != "custom" {
		question, valid := service.GroupProbeQuestionByID(input.QuestionID)
		if !valid || question.Mode != input.Mode {
			response.BadRequest(c, "Invalid question for test mode")
			return
		}
		prompt = question.Prompt
	}
	key, ok := h.savedKey(c, input.KeyID, input.GroupID)
	if !ok {
		return
	}
	subject, _ := middleware.GetAuthSubjectFromContext(c)
	h.mu.Lock()
	if h.inflight[subject.UserID] {
		taskRunning := h.tasks[subject.UserID] != nil
		h.mu.Unlock()
		reason := "PROBE_REQUEST_RUNNING"
		if taskRunning {
			reason = "PROBE_TASK_RUNNING"
		}
		response.ErrorWithDetails(c, 429, "Reconnect to the active test", reason, nil)
		return
	}
	h.inflight[subject.UserID] = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.inflight, subject.UserID); h.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 180*time.Second)
	defer cancel()
	var onText func(string)
	var send func(string, any)
	if input.Stream {
		var finish func()
		send, finish = newProbeEventStream(c, ctx, cancel)
		defer finish()
		onText = func(text string) { send("delta", gin.H{"text": text}) }
		send("start", gin.H{"model": input.Model, "question_id": input.QuestionID})
	}
	result, saved := h.executeProbe(ctx, c.Request, key, input.GroupID, input.Model, input.Mode, input.QuestionID, prompt, c.GetString("group_probe_platform"), input.Stream, onText)
	if input.Stream {
		send("result", gin.H{"result": result, "shared": saved})
	} else {
		response.Success(c, gin.H{"result": result, "shared": saved})
	}
}

// Both foreground requests and background tasks use the same normal gateway.
func (h *GroupProbeHandler) executeProbe(ctx context.Context, original *http.Request, key *service.APIKey, groupID int64, model, mode, questionID, prompt, platform string, stream bool, onText func(string)) (service.GroupProbeResult, bool) {
	path, body := probeRequestBody(platform, model, prompt, stream)
	var progress *probeTextStream
	if onText != nil {
		progress = &probeTextStream{secret: key.Key, emit: onText}
	}
	start := time.Now()
	recorder := &probeCapture{header: make(http.Header)}
	if progress != nil {
		recorder.onChunk = progress.Write
	}
	h.dispatchCapture(h.gateway, recorder, ctx, original, key, groupID, http.MethodPost, path, body)
	if progress != nil {
		progress.Finish()
	}
	result := service.GroupProbeResult{GroupID: groupID, Model: model, Mode: mode, QuestionID: questionID, Status: "success", ElapsedMS: time.Since(start).Milliseconds(), CreatedAt: time.Now().UTC()}
	var decodeErr error
	result.Text, result.Tokens, decodeErr = probeResponseText(recorder.body.Bytes())
	if recorder.code >= 400 || decodeErr != nil || strings.TrimSpace(result.Text) == "" || recorder.overflow || ctx.Err() != nil {
		result.Status = "error"
		result.Text = probeGatewayError(recorder.code, recorder.body.Bytes())
		if decodeErr != nil {
			result.Text = decodeErr.Error()
		}
		if recorder.overflow {
			result.Text = "Model response exceeded the 2 MB preview limit"
		}
		if ctx.Err() != nil {
			result.Text = "Probe stopped or timed out"
		}
	}
	result.Text = strings.ReplaceAll(result.Text, key.Key, "[redacted]")
	saved := false
	if (mode == "candy" || mode == "pelican") && ctx.Err() == nil {
		saveCtx, saveCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		saved = h.repo.Save(saveCtx, &result) == nil
		saveCancel()
	}
	return result, saved
}

func probeRequestBody(platform, model, prompt string, streaming ...bool) (string, []byte) {
	stream := len(streaming) > 0 && streaming[0]
	path := "/v1/chat/completions"
	payload := map[string]any{"model": model, "messages": []any{map[string]any{"role": "user", "content": prompt}}, "max_tokens": 8192, "stream": false}
	switch platform {
	case "openai":
		// Codex accounts require Responses; Messages may be disabled for this group.
		path = "/v1/responses"
		payload = map[string]any{"model": model, "input": []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "input_text", "text": prompt}}}}, "max_output_tokens": 8192, "stream": false}
	case "anthropic":
		path = "/v1/messages"
	case "antigravity":
		path = "/antigravity/v1/messages"
	case "gemini":
		path = "/v1beta/models/" + url.PathEscape(model) + ":generateContent"
		payload = map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": prompt}}}}, "generationConfig": map[string]any{"maxOutputTokens": 8192}}
	}
	if platform == "gemini" {
		if stream {
			path = strings.TrimSuffix(path, ":generateContent") + ":streamGenerateContent?alt=sse"
		}
	} else {
		payload["stream"] = stream
		if stream && path == "/v1/chat/completions" {
			payload["stream_options"] = map[string]any{"include_usage": true}
		}
	}
	body, _ := json.Marshal(payload)
	return path, body
}

type probeCapture struct {
	header   http.Header
	code     int
	body     bytes.Buffer
	overflow bool
	onChunk  func([]byte)
}

func (r *probeCapture) Header() http.Header { return r.header }
func (r *probeCapture) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
}
func (r *probeCapture) Flush() {
	if r.code == 0 {
		r.WriteHeader(200)
	}
}
func (r *probeCapture) Write(data []byte) (int, error) {
	if r.code == 0 {
		r.WriteHeader(200)
	}
	n := len(data)
	remaining := 2*1024*1024 - r.body.Len()
	if len(data) > remaining {
		r.overflow = true
		data = data[:remaining]
	}
	_, _ = r.body.Write(data)
	if r.onChunk != nil && r.code < 400 && strings.Contains(r.header.Get("Content-Type"), "text/event-stream") {
		r.onChunk(data)
	}
	return n, nil
}
func (h *GroupProbeHandler) dispatch(ctx context.Context, original *http.Request, key *service.APIKey, groupID int64, method, path string, body []byte) *probeCapture {
	return h.dispatchTo(h.gateway, ctx, original, key, groupID, method, path, body)
}

func (h *GroupProbeHandler) dispatchTo(target http.Handler, ctx context.Context, original *http.Request, key *service.APIKey, groupID int64, method, path string, body []byte) *probeCapture {
	recorder := &probeCapture{header: make(http.Header)}
	h.dispatchCapture(target, recorder, ctx, original, key, groupID, method, path, body)
	return recorder
}

func (h *GroupProbeHandler) dispatchCapture(target http.Handler, recorder *probeCapture, ctx context.Context, original *http.Request, key *service.APIKey, groupID int64, method, path string, body []byte) {
	if target == nil {
		recorder.code = 503
		return
	}
	req := original.Clone(ctx)
	req.Method = method
	req.URL, _ = url.Parse(path)
	req.RequestURI = path
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	req.GetBody = nil
	req.Header = make(http.Header)
	for _, name := range []string{"User-Agent", "X-Forwarded-For", "X-Real-IP"} {
		if value := original.Header.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	req.Header.Set("Authorization", "Bearer "+key.Key)
	req.Header.Set(middleware.APIKeyGroupHeader, strconv.FormatInt(groupID, 10))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	target.ServeHTTP(recorder, req)
	if recorder.code == 0 {
		recorder.code = 200
	}
}

func probeGatewayError(code int, raw []byte) string {
	var payload map[string]any
	if json.Unmarshal(raw, &payload) == nil {
		if value, ok := payload["error"].(map[string]any); ok {
			if message, ok := value["message"].(string); ok {
				return message
			}
		}
		if message, ok := payload["message"].(string); ok {
			return message
		}
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "data:") {
			var event map[string]any
			if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &event) == nil {
				if err, ok := event["error"].(map[string]any); ok {
					if message, ok := err["message"].(string); ok {
						return message
					}
				}
			}
		}
	}
	if code < 400 {
		return "Model returned no displayable text"
	}
	return fmt.Sprintf("Gateway HTTP %d", code)
}

func probeResponseText(raw []byte) (string, *int64, error) {
	var data map[string]any
	if json.Unmarshal(raw, &data) == nil {
		if message := probePayloadError(data); message != "" {
			return "", nil, fmt.Errorf("%s", message)
		}
		text, tokens := probePayloadText(data)
		return text, tokens, nil
	}
	var text strings.Builder
	var tokens *int64
	var inputTokens, outputTokens int64
	var hasUsage bool
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var event map[string]any
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &event) != nil {
			continue
		}
		if message := probePayloadError(event); message != "" {
			return text.String(), tokens, fmt.Errorf("%s", message)
		}
		if message, ok := event["message"].(map[string]any); ok {
			if usage, ok := message["usage"].(map[string]any); ok {
				if count, ok := usage["input_tokens"].(float64); ok {
					inputTokens = int64(count)
					hasUsage = true
				}
			}
		}
		if usage, ok := event["usage"].(map[string]any); ok {
			if count, ok := usage["output_tokens"].(float64); ok {
				outputTokens = int64(count)
				hasUsage = true
			}
		}
		part, count := probePayloadText(event)
		if event["type"] == "response.completed" && part != "" {
			text.Reset()
		}
		if part != "" {
			text.WriteString(part)
		}
		if count != nil {
			tokens = count
		}
	}
	if hasUsage {
		count := inputTokens + outputTokens
		tokens = &count
	}
	return text.String(), tokens, nil
}

func probePayloadError(data map[string]any) string {
	if data["type"] == "response.incomplete" || data["status"] == "incomplete" {
		return "Model output was truncated before completion"
	}
	if err, ok := data["error"].(map[string]any); ok {
		if message, ok := err["message"].(string); ok {
			return message
		}
		return "Model returned an error"
	}
	if nested, ok := data["response"].(map[string]any); ok {
		return probePayloadError(nested)
	}
	if data["type"] == "error" || data["status"] == "failed" {
		return "Model returned an error"
	}
	return ""
}

func probePayloadText(data map[string]any) (string, *int64) {
	if kind, _ := data["type"].(string); strings.Contains(kind, "reasoning") || strings.Contains(kind, "thinking") {
		return "", nil
	}
	var text strings.Builder
	var content func(any)
	content = func(value any) {
		switch v := value.(type) {
		case string:
			text.WriteString(v)
		case []any:
			for _, part := range v {
				content(part)
			}
		case map[string]any:
			if v["thought"] == true || v["type"] == "thinking" || v["type"] == "thinking_delta" {
				return
			}
			if value, ok := v["text"].(string); ok {
				text.WriteString(value)
			} else if value, ok := v["content"]; ok {
				content(value)
			}
		}
	}
	if response, ok := data["response"].(map[string]any); ok {
		return probePayloadText(response)
	}
	if choices, ok := data["choices"].([]any); ok && len(choices) > 0 {
		choice, _ := choices[0].(map[string]any)
		if message, ok := choice["message"].(map[string]any); ok {
			content(message["content"])
		} else if delta, ok := choice["delta"].(map[string]any); ok {
			content(delta["content"])
		}
	} else if output, ok := data["output"]; ok {
		content(output)
	} else if value, ok := data["content"]; ok {
		content(value)
	} else if value, ok := data["output_text"]; ok {
		content(value)
	} else if value, ok := data["content_block"]; ok {
		content(value)
	} else if candidates, ok := data["candidates"].([]any); ok && len(candidates) > 0 {
		candidate, _ := candidates[0].(map[string]any)
		c, _ := candidate["content"].(map[string]any)
		content(c["parts"])
	} else if delta, ok := data["delta"]; ok {
		content(delta)
	}
	var tokens *int64
	if usage, ok := data["usage"].(map[string]any); ok {
		if total, ok := usage["total_tokens"].(float64); ok {
			n := int64(total)
			tokens = &n
		} else if input, ok := usage["input_tokens"].(float64); ok {
			output, _ := usage["output_tokens"].(float64)
			n := int64(input + output)
			tokens = &n
		}
	} else if usage, ok := data["usageMetadata"].(map[string]any); ok {
		if total, ok := usage["totalTokenCount"].(float64); ok {
			n := int64(total)
			tokens = &n
		}
	}
	return text.String(), tokens
}
