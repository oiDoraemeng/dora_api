package handler

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupProbeStreamNativeFormats(t *testing.T) {
	for _, tc := range []struct{ name, events, want string }{
		{"responses", `data: {"type":"response.reasoning_summary_text.delta","delta":"hidden"}

data: {"type":"response.output_text.delta","delta":"最终答案: "}

data: {"type":"response.output_text.delta","delta":"21"}

data: {"type":"response.output_text.done","text":"最终答案: 21"}

data: {"type":"response.completed","response":{"output":[{"content":[{"text":"最终答案: 21"}]}]}}

`, "最终答案: 21"},
		{"anthropic", `data: {"type":"content_block_start","content_block":{"type":"thinking","text":"hidden"}}

data: {"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"hidden"}}

data: {"type":"content_block_start","content_block":{"type":"text","text":"answer "}}

data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"21"}}

`, "answer 21"},
		{"chat", "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"hidden\",\"content\":\"answer 21\"}}]}\r\n\r\ndata: [DONE]\r\n\r\n", "answer 21"},
		{"gemini", `data: {"candidates":[{"content":{"parts":[{"thought":true,"text":"hidden"},{"text":"answer "}]}}]}

data: {"candidates":[{"content":{"parts":[{"text":"21"}]}}]}

`, "answer 21"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var chunks []string
			parser := &probeTextStream{secret: "sk-secret-test", emit: func(text string) { chunks = append(chunks, text) }}
			// One-byte chunks also split Chinese characters and CRLF boundaries.
			for i := range []byte(tc.events) {
				parser.Write([]byte(tc.events[i : i+1]))
			}
			parser.Finish()
			require.Equal(t, tc.want, strings.Join(chunks, ""))
			for _, chunk := range chunks {
				require.NotContains(t, chunk, "�")
			}
		})
	}
	var chunks []string
	parser := &probeTextStream{secret: "sk-secret-test", emit: func(text string) { chunks = append(chunks, text) }}
	for _, text := range []string{"before sk-sec", "ret-test after 中文"} {
		event, _ := json.Marshal(map[string]any{"type": "response.output_text.delta", "delta": text})
		parser.Write([]byte("data: " + string(event) + "\n\n"))
	}
	parser.Finish()
	require.Equal(t, "before [redacted] after 中文", strings.Join(chunks, ""))
}

func TestGroupProbeStreamsBeforeUpstreamCompletes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &probeTestStore{}
	keys := &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Key: "sk-existing", Status: "active", GroupIDs: []int64{12}}, allowed: map[int64]bool{1: true}}
	h := &GroupProbeHandler{keys: keys, repo: store, inflight: make(map[int64]bool)}
	release := make(chan struct{})
	defer close(release)
	h.SetGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if payload["stream"] != true {
			t.Error("gateway generation must stream")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Visible output before completion. \"}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"最终答案: 21\"}\n\n")
	}))
	router := gin.New()
	router.POST("/run", func(c *gin.Context) { c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1}) }, h.Run)
	server := httptest.NewServer(router)
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(server.URL+"/run", "application/json", strings.NewReader(strings.TrimSuffix(probeTestBody, "}")+`,"stream":true}`))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	reader := bufio.NewReader(resp.Body)
	var prefix strings.Builder
	for !strings.Contains(prefix.String(), "event: delta") {
		line, err := reader.ReadString('\n')
		require.NoError(t, err)
		prefix.WriteString(line)
	}
	// Read the live delta while upstream is still blocked.
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	require.Contains(t, line, "Visible output")
	store.mu.Lock()
	require.Empty(t, store.rows, "an unfinished stream cannot be saved as a successful record")
	store.mu.Unlock()
	// Release the simulated provider without closing the channel twice.
	release <- struct{}{}
	remaining, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(remaining), "event: result")
	require.Contains(t, string(remaining), `"shared":true`)
	require.Contains(t, string(remaining), "最终答案: 21")
	store.mu.Lock()
	require.Len(t, store.rows, 1)
	store.mu.Unlock()
}

func TestGroupProbeStreamNativeRequests(t *testing.T) {
	for _, platform := range []string{"openai", "anthropic", "antigravity", "gemini", "deepseek"} {
		path, body := probeRequestBody(platform, "model", "prompt", true)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(body, &payload))
		if platform == "gemini" {
			require.Equal(t, "/v1beta/models/model:streamGenerateContent?alt=sse", path)
		} else {
			require.Equal(t, true, payload["stream"])
		}
	}
}
