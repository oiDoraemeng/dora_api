//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAnthropicReusedToolIDsAllIngressPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, endpoint := range []string{"messages", "messages-standard", "chat/completions", "responses"} {
		for _, stream := range []bool{false, true} {
			t.Run(endpoint+"/"+map[bool]string{false: "buffered", true: "stream"}[stream], func(t *testing.T) {
				body := map[string]any{"model": "public-model", "max_tokens": 128, "stream": stream}
				switch endpoint {
				case "messages", "messages-standard":
					body["messages"] = []any{
						map[string]any{"role": "user", "content": "run twice"},
						map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": "same", "name": "echo", "input": map[string]any{"n": 1}}}},
						map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "same", "content": "FIRST_RESULT"}}},
						map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": "same", "name": "echo", "input": map[string]any{"n": 2}}}},
						map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "same", "content": "SECOND_RESULT"}}},
					}
				case "chat/completions":
					body["messages"] = []any{
						map[string]any{"role": "user", "content": "run twice"},
						map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "same", "type": "function", "function": map[string]any{"name": "echo", "arguments": `{"n":1}`}}}},
						map[string]any{"role": "tool", "tool_call_id": "same", "content": "FIRST_RESULT"},
						map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "same", "type": "function", "function": map[string]any{"name": "echo", "arguments": `{"n":2}`}}}},
						map[string]any{"role": "tool", "tool_call_id": "same", "content": "SECOND_RESULT"},
					}
				case "responses":
					body["input"] = []any{
						map[string]any{"role": "user", "content": "run twice"},
						map[string]any{"type": "function_call", "call_id": "same", "name": "echo", "arguments": `{"n":1}`},
						map[string]any{"type": "function_call_output", "call_id": "same", "output": "FIRST_RESULT"},
						map[string]any{"type": "function_call", "call_id": "same", "name": "echo", "arguments": `{"n":2}`},
						map[string]any{"type": "function_call_output", "call_id": "same", "output": "SECOND_RESULT"},
					}
				}
				wire, err := json.Marshal(body)
				require.NoError(t, err)
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+strings.ReplaceAll(endpoint, "messages-standard", "messages"), strings.NewReader(string(wire)))
				success := namespaceToolAnthropicStream() + "\n"
				if strings.HasPrefix(endpoint, "messages") && !stream {
					success = `{"type":"message","id":"msg1","model":"claude-haiku-4.5","content":[{"type":"text","text":"OK"}],"stop_reason":"end_turn","usage":{"input_tokens":5,"output_tokens":2}}`
				}
				upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(success))}}}
				svc := &GatewayService{cfg: &config.Config{}, httpUpstream: upstream}
				account := newAnthropicAPIKeyAccountForTest()
				account.Extra["anthropic_passthrough"] = endpoint == "messages"
				account.Credentials["model_mapping"] = map[string]any{"public-model": "claude-haiku-4.5"}
				parsed, err := ParseGatewayRequest(NewRequestBodyRef(wire), PlatformAnthropic)
				require.NoError(t, err)
				switch endpoint {
				case "messages", "messages-standard":
					_, err = svc.Forward(context.Background(), c, account, parsed)
				case "chat/completions":
					_, err = svc.ForwardAsChatCompletions(context.Background(), c, account, wire, nil)
				case "responses":
					_, err = svc.ForwardAsResponses(context.Background(), c, account, wire, nil)
				}
				require.NoError(t, err)
				require.Equal(t, 200, recorder.Code)
				require.Len(t, upstream.requestBodies, 1, "ID repair must not add retries")
				var ids, results, resultIDs []string
				gjson.GetBytes(upstream.requestBodies[0], "messages").ForEach(func(_, message gjson.Result) bool {
					message.Get("content").ForEach(func(_, block gjson.Result) bool {
						switch block.Get("type").String() {
						case "tool_use":
							ids = append(ids, block.Get("id").String())
						case "tool_result":
							resultIDs = append(resultIDs, block.Get("tool_use_id").String())
							results = append(results, block.Get("content").String())
						}
						return true
					})
					return true
				})
				require.Len(t, ids, 2)
				require.NotEqual(t, ids[0], ids[1])
				require.Equal(t, ids, resultIDs)
				require.Equal(t, []string{"FIRST_RESULT", "SECOND_RESULT"}, results)
			})
		}
	}
}
