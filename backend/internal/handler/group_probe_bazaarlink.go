package handler

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

const bazaarProbeURL = "https://bazaarlink.ai/api/probe/run"
const bazaarProbeLifetime = 15 * time.Minute
const bazaarProbeCallLimit = 512

type bazaarProbeService struct {
	mu        sync.Mutex
	runs      map[string]*bazaarProbeRun
	publicURL func(context.Context) string
	client    *http.Client
	endpoint  string
	poll      time.Duration
}

type bazaarProbeView struct {
	ID         string   `json:"id"`
	GroupID    int64    `json:"group_id"`
	Model      string   `json:"model"`
	Status     string   `json:"status"`
	Completed  int      `json:"completed"`
	Total      int      `json:"total"`
	Verdict    string   `json:"verdict,omitempty"`
	Family     string   `json:"family,omitempty"`
	TrueModel  string   `json:"true_model,omitempty"`
	Confidence string   `json:"confidence,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
	Error      string   `json:"error,omitempty"`
}

type bazaarProbeRun struct {
	mu       sync.Mutex
	view     bazaarProbeView
	userID   int64
	keyID    int64
	token    string
	original *http.Request
	ctx      context.Context
	cancel   context.CancelFunc
	expires  time.Time
	calls    int
	slots    chan struct{}
}

func (r *bazaarProbeRun) snapshot() bazaarProbeView {
	r.mu.Lock()
	defer r.mu.Unlock()
	view := r.view
	view.Warnings = append([]string(nil), view.Warnings...)
	return view
}

// SetBazaarLink uses the configured public URL, never a request's Host header.
func (h *GroupProbeHandler) SetBazaarLink(publicURL func(context.Context) string) {
	h.bazaar = &bazaarProbeService{
		runs: make(map[string]*bazaarProbeRun), publicURL: publicURL,
		client:   &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		endpoint: bazaarProbeURL, poll: 1500 * time.Millisecond,
	}
}

func bazaarPublicBase(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("Configure the public HTTPS frontend URL before using BazaarLink")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// StartBazaarLink sends only a revocable capability, never the saved API key.
func (h *GroupProbeHandler) StartBazaarLink(c *gin.Context) {
	var input struct {
		KeyID   int64  `json:"key_id"`
		GroupID int64  `json:"group_id"`
		Model   string `json:"model"`
		Consent bool   `json:"consent"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ShouldBindJSON(&input) != nil || input.KeyID <= 0 || input.GroupID <= 0 || strings.TrimSpace(input.Model) == "" || len(input.Model) > 200 || !input.Consent {
		response.BadRequest(c, "Select a model and consent to the external BazaarLink test")
		return
	}
	if _, ok := h.savedKey(c, input.KeyID, input.GroupID); !ok {
		return
	}
	if h.bazaar == nil || h.gateway == nil {
		response.Error(c, 503, "BazaarLink testing is unavailable")
		return
	}
	base, err := bazaarPublicBase(h.bazaar.publicURL(c.Request.Context()))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	subject, _ := middleware.GetAuthSubjectFromContext(c)
	idBytes, tokenBytes := make([]byte, 16), make([]byte, 32)
	if _, err = rand.Read(idBytes); err == nil {
		_, err = rand.Read(tokenBytes)
	}
	if err != nil {
		response.InternalError(c, "Could not create test credential")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), bazaarProbeLifetime)
	id := hex.EncodeToString(idBytes)
	original := c.Request.Clone(ctx)
	original.Body = nil
	original.Header = make(http.Header)
	run := &bazaarProbeRun{
		view:   bazaarProbeView{ID: id, GroupID: input.GroupID, Model: input.Model, Status: "running"},
		userID: subject.UserID, keyID: input.KeyID, token: "blp_" + hex.EncodeToString(tokenBytes),
		original: original, ctx: ctx, cancel: cancel, expires: time.Now().Add(bazaarProbeLifetime), slots: make(chan struct{}, 3),
	}
	h.mu.Lock()
	if h.inflight[subject.UserID] {
		reason := "PROBE_REQUEST_RUNNING"
		if h.tasks[subject.UserID] != nil {
			reason = "PROBE_TASK_RUNNING"
		}
		h.mu.Unlock()
		cancel()
		response.ErrorWithDetails(c, 429, "Another test is already running", reason, nil)
		return
	}
	h.bazaar.mu.Lock()
	// Retain only bounded, private summaries. Credentials expire independently.
	for oldID, old := range h.bazaar.runs {
		if time.Now().After(old.expires.Add(30 * time.Minute)) {
			delete(h.bazaar.runs, oldID)
		}
	}
	active := 0
	for _, old := range h.bazaar.runs {
		if old.ctx.Err() == nil {
			active++
		}
	}
	if active >= 16 {
		h.bazaar.mu.Unlock()
		h.mu.Unlock()
		cancel()
		response.Error(c, 429, "BazaarLink test capacity is full; try again later")
		return
	}
	if h.inflight == nil {
		h.inflight = make(map[int64]bool)
	}
	h.inflight[subject.UserID] = true
	h.bazaar.runs[id] = run
	h.bazaar.mu.Unlock()
	h.mu.Unlock()
	go h.runBazaarLink(run, base+"/api/v1/group-probes/bazaarlink/relay/"+id+"/v1")
	response.Success(c, run.snapshot())
}

func (h *GroupProbeHandler) ownedBazaarRun(c *gin.Context) *bazaarProbeRun {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return nil
	}
	var run *bazaarProbeRun
	if h.bazaar != nil {
		h.bazaar.mu.Lock()
		run = h.bazaar.runs[c.Param("id")]
		h.bazaar.mu.Unlock()
	}
	if run == nil || run.userID != subject.UserID || time.Now().After(run.expires.Add(30*time.Minute)) {
		response.NotFound(c, "Test not found")
		return nil
	}
	return run
}

func (h *GroupProbeHandler) BazaarLinkStatus(c *gin.Context) {
	if run := h.ownedBazaarRun(c); run != nil {
		response.Success(c, run.snapshot())
	}
}

func (h *GroupProbeHandler) StopBazaarLink(c *gin.Context) {
	if run := h.ownedBazaarRun(c); run != nil {
		run.mu.Lock()
		if run.view.Status == "running" {
			run.view.Status = "stopped"
			run.cancel()
		}
		run.mu.Unlock()
		response.Success(c, run.snapshot())
	}
}

// BazaarLinkRelay exposes only this run's selected model and forwards through
// normal gateway authentication/billing. It cannot be used as a general API key.
func (h *GroupProbeHandler) BazaarLinkRelay(c *gin.Context) {
	var run *bazaarProbeRun
	if h.bazaar != nil {
		h.bazaar.mu.Lock()
		run = h.bazaar.runs[c.Param("id")]
		h.bazaar.mu.Unlock()
	}
	credential := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if run == nil || run.ctx.Err() != nil || !time.Now().Before(run.expires) || subtle.ConstantTimeCompare([]byte(credential), []byte(run.token)) != 1 {
		c.AbortWithStatusJSON(401, gin.H{"error": gin.H{"message": "Invalid test credential"}})
		return
	}
	key, err := h.keys.GetByID(c.Request.Context(), run.keyID)
	if err != nil || key == nil || key.UserID != run.userID || key.Status != "active" || (key.ExpiresAt != nil && !time.Now().Before(*key.ExpiresAt)) {
		c.AbortWithStatus(401)
		return
	}
	bound, allowed := false, false
	for _, id := range key.BoundGroupIDs() {
		if id == run.view.GroupID {
			bound = true
		}
	}
	groups, groupErr := h.keys.GetAvailableGroups(c.Request.Context(), run.userID)
	for _, group := range groups {
		if group.ID == run.view.GroupID {
			allowed = true
		}
	}
	if !bound || !allowed || groupErr != nil {
		c.AbortWithStatus(403)
		return
	}
	if c.Request.Method == http.MethodGet {
		c.JSON(200, gin.H{"object": "list", "data": []gin.H{{"id": run.view.Model, "object": "model"}}})
		return
	}
	if !strings.HasSuffix(c.Request.URL.Path, "/v1/chat/completions") {
		c.AbortWithStatus(404)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*1024*1024)
	var body map[string]json.RawMessage
	if json.NewDecoder(c.Request.Body).Decode(&body) != nil {
		c.AbortWithStatus(400)
		return
	}
	var model string
	if json.Unmarshal(body["model"], &model) != nil || model != run.view.Model {
		c.AbortWithStatus(403)
		return
	}
	// Alternate models and server-side plugins must not expand this capability.
	for _, field := range []string{"models", "plugins", "web_search_options", "provider", "modalities"} {
		if _, exists := body[field]; exists {
			c.AbortWithStatus(400)
			return
		}
	}
	for _, field := range []string{"max_tokens", "max_completion_tokens"} {
		if raw, exists := body[field]; exists {
			var tokens int
			if json.Unmarshal(raw, &tokens) != nil || tokens <= 0 {
				c.AbortWithStatus(400)
				return
			}
			if tokens > 8192 {
				body[field] = json.RawMessage("8192")
			}
		}
	}
	if body["max_tokens"] == nil && body["max_completion_tokens"] == nil {
		body["max_tokens"] = json.RawMessage("8192")
	}
	if raw := body["n"]; raw != nil {
		var n int
		if json.Unmarshal(raw, &n) != nil || n != 1 {
			c.AbortWithStatus(400)
			return
		}
	}
	run.mu.Lock()
	if run.calls >= bazaarProbeCallLimit {
		run.mu.Unlock()
		c.AbortWithStatus(429)
		return
	}
	run.calls++
	run.mu.Unlock()
	ctx, cancel := context.WithCancel(run.ctx)
	defer cancel()
	stop := context.AfterFunc(c.Request.Context(), cancel)
	defer stop()
	select {
	case run.slots <- struct{}{}:
		defer func() { <-run.slots }()
	case <-ctx.Done():
		c.AbortWithStatus(410)
		return
	}
	payload, _ := json.Marshal(body)
	req := run.original.Clone(ctx)
	req.Method = http.MethodPost
	req.URL, _ = url.Parse("/v1/chat/completions")
	req.RequestURI = req.URL.Path
	req.Body = io.NopCloser(bytes.NewReader(payload))
	req.ContentLength = int64(len(payload))
	req.GetBody = nil
	req.Header = make(http.Header)
	req.Header.Set("Authorization", "Bearer "+key.Key)
	req.Header.Set(middleware.APIKeyGroupHeader, strconv.FormatInt(run.view.GroupID, 10))
	req.Header.Set("Content-Type", "application/json")
	h.gateway.ServeHTTP(&bazaarRelayWriter{target: c.Writer, header: make(http.Header), cancel: cancel}, req)
}

type bazaarRelayWriter struct {
	target http.ResponseWriter
	header http.Header
	wrote  bool
	size   int
	cancel context.CancelFunc
}

func (w *bazaarRelayWriter) Header() http.Header { return w.header }
func (w *bazaarRelayWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	if value := w.header.Get("Content-Type"); value != "" {
		w.target.Header().Set("Content-Type", value)
	}
	w.target.WriteHeader(code)
}
func (w *bazaarRelayWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(200)
	}
	if w.size+len(p) > 2*1024*1024 {
		w.cancel()
		return 0, io.ErrShortWrite
	}
	w.size += len(p)
	return w.target.Write(p)
}
func (w *bazaarRelayWriter) Flush() {
	if !w.wrote {
		w.WriteHeader(200)
	}
	if f, ok := w.target.(http.Flusher); ok {
		f.Flush()
	}
}

type bazaarRemoteRun struct {
	RunID  string `json:"runId"`
	Status string `json:"status"`
	Items  []struct {
		Status string `json:"status"`
	} `json:"items"`
	Identity struct {
		Status  string `json:"status"`
		Verdict struct {
			Status     string `json:"status"`
			Family     string `json:"trueFamily"`
			Model      string `json:"trueModel"`
			Confidence string `json:"confidence"`
		} `json:"verdict"`
	} `json:"identityAssessment"`
	Warnings []struct {
		Label string `json:"label"`
	} `json:"warnings"`
}

func (s *bazaarProbeService) request(ctx context.Context, method, endpoint string, body any) (*bazaarRemoteRun, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, errors.New("Could not reach BazaarLink")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 201 && res.StatusCode != 202 {
		return nil, errors.New("BazaarLink returned HTTP " + strconv.Itoa(res.StatusCode))
	}
	var out bazaarRemoteRun
	if json.NewDecoder(io.LimitReader(res.Body, 8*1024*1024)).Decode(&out) != nil {
		return nil, errors.New("Invalid response from BazaarLink")
	}
	return &out, nil
}

func (h *GroupProbeHandler) runBazaarLink(run *bazaarProbeRun, baseURL string) {
	defer func() {
		run.cancel() // Immediately revoke callback access on every terminal path.
		run.mu.Lock()
		if run.view.Status == "running" {
			run.view.Status = "failed"
			run.view.Error = "BazaarLink test timed out or was interrupted"
		}
		run.mu.Unlock()
		h.mu.Lock()
		delete(h.inflight, run.userID)
		h.mu.Unlock()
	}()
	remote, err := h.bazaar.request(run.ctx, http.MethodPost, h.bazaar.endpoint, gin.H{
		"baseUrl": baseURL, "apiKey": run.token, "modelId": run.view.Model, "claimedModel": run.view.Model, "sync": false,
	})
	for err == nil && run.ctx.Err() == nil {
		run.mu.Lock()
		run.view.Total = len(remote.Items)
		run.view.Completed = 0
		for _, item := range remote.Items {
			if item.Status == "done" || item.Status == "error" {
				run.view.Completed++
			}
		}
		if remote.Status == "completed" {
			// Copy an explicit whitelist; remote responses contain credentials,
			// IP addresses, captured output and other private diagnostic fields.
			run.cancel()
			run.view.Status = "completed"
			run.view.Verdict = bazaarText(remote.Identity.Verdict.Status, 100)
			if run.view.Verdict == "" {
				run.view.Verdict = bazaarText(remote.Identity.Status, 100)
			}
			run.view.Family = bazaarText(remote.Identity.Verdict.Family, 100)
			run.view.TrueModel = bazaarText(remote.Identity.Verdict.Model, 200)
			run.view.Confidence = bazaarText(remote.Identity.Verdict.Confidence, 30)
			for _, warning := range remote.Warnings {
				if len(run.view.Warnings) < 20 {
					run.view.Warnings = append(run.view.Warnings, bazaarText(warning.Label, 300))
				}
			}
			run.mu.Unlock()
			return
		}
		run.mu.Unlock()
		if remote.Status == "failed" || remote.Status == "aborted" {
			err = errors.New("BazaarLink could not complete this test")
			break
		}
		if remote.RunID == "" || len(remote.RunID) > 200 || strings.ContainsAny(remote.RunID, "/?#\\") {
			err = errors.New("BazaarLink returned an invalid run ID")
			break
		}
		timer := time.NewTimer(h.bazaar.poll)
		select {
		case <-run.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		remote, err = h.bazaar.request(run.ctx, http.MethodGet, h.bazaar.endpoint+"/"+url.PathEscape(remote.RunID), nil)
	}
	if err != nil {
		run.mu.Lock()
		if run.view.Status == "running" {
			run.view.Status = "failed"
			run.view.Error = err.Error()
		}
		run.mu.Unlock()
	}
}

func bazaarText(value string, max int) string {
	text := []rune(value)
	if len(text) > max {
		text = text[:max]
	}
	return string(text)
}
