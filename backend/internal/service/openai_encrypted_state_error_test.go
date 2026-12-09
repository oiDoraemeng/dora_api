package service

import (
	"context"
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

const encryptedToolFailure = `{"type":"response.failed","response":{"error":{"code":"invalid_encrypted_content","message":"Encrypted function output content could not be decrypted or decoded."}}}`

func TestEncryptedStateErrorForward(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		status                int
		contentType, response string
	}{
		{"http_400", 400, "application/json", `{"error":{"code":"invalid_encrypted_content","message":"Encrypted function output content could not be decrypted or decoded."}}`},
		{"http_502_json", 502, "application/json", encryptedToolFailure},
		{"http_502_sse", 502, "text/event-stream", "event: response.failed\ndata: " + encryptedToolFailure + "\n\n"},
		{"http_200_sse_buffered", 200, "text/event-stream", "event: response.failed\ndata: " + encryptedToolFailure + "\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {tc.contentType}, "X-Request-Id": {"req-state"}}, Body: io.NopCloser(strings.NewReader(tc.response))}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := &Account{ID: 10, Name: "mapped", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "test", "base_url": "https://example.com"}, Extra: map[string]any{"use_responses_api": true}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/openai/v1/responses", nil)
			SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
			body := []byte(`{"model":"gpt-5","stream":false,"previous_response_id":"resp_original","input":[{"type":"reasoning","encrypted_content":"reasoning-preserved","summary":[]},{"type":"function_call_output","call_id":"call-original","output":"actual tool result","encrypted_content":"opaque-tool-result"}]}`)
			_, err := svc.Forward(context.Background(), c, account, body)
			require.Error(t, err)
			var failover *UpstreamFailoverError
			require.NotErrorAs(t, err, &failover)
			require.Len(t, upstream.bodies, 1, "cannot repair encrypted tool output by dropping unrelated reasoning or rotating accounts")
			require.Equal(t, "reasoning-preserved", gjson.GetBytes(upstream.bodies[0], "input.0.encrypted_content").String())
			require.Equal(t, "opaque-tool-result", gjson.GetBytes(upstream.bodies[0], "input.1.encrypted_content").String())
			require.Equal(t, "resp_original", gjson.GetBytes(upstream.bodies[0], "previous_response_id").String())
			require.Equal(t, 400, rec.Code)
			require.Equal(t, "invalid_encrypted_content", gjson.Get(rec.Body.String(), "error.code").String())
			status, _ := c.Get(OpsUpstreamStatusCodeKey)
			require.Equal(t, tc.status, status, "ops retains actual HTTP status")
		})
	}
}

func TestEncryptedStateErrorClassification(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	require.False(t, svc.shouldFailoverOpenAIUpstreamResponse(account, 502, "", []byte(encryptedToolFailure)))
	require.False(t, shouldFailoverOpenAIPassthroughResponse(account, 502, []byte(encryptedToolFailure)))
	require.False(t, openAIStreamFailedEventShouldFailover([]byte(encryptedToolFailure), ""))
	require.False(t, openAIStreamErrorEventShouldFailover([]byte(`{"error":{"code":"invalid_encrypted_content","message":"Please retry"}}`), "Please retry"))
	for _, status := range []int{429, 503} {
		_, matched := openAIEncryptedStateErrorBody(status, []byte(encryptedToolFailure))
		require.False(t, matched)
		require.True(t, svc.shouldFailoverOpenAIUpstreamResponse(account, status, "", []byte(encryptedToolFailure)))
	}
	_, matched := openAIEncryptedStateErrorBody(502, []byte(`{"error":{"code":"server_error","message":"failed"},"echo":{"error":{"code":"invalid_encrypted_content"}}}`))
	require.False(t, matched, "echoed request data must not drive error classification")
}

func TestEncryptedStateErrorPassthrough(t *testing.T) {
	for _, bufferedSSE := range []bool{false, true} {
		t.Run(map[bool]string{true: "buffered_sse", false: "http"}[bufferedSSE], func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			account := &Account{ID: 10, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
			resp := &http.Response{StatusCode: 502, Header: http.Header{}}
			var err error
			if bufferedSSE {
				resp.StatusCode = 200
				_, err = svc.handlePassthroughSSEToJSON(resp, c, account, []byte("event: response.failed\ndata: "+encryptedToolFailure+"\n\n"), "gpt-5", "gpt-5")
			} else {
				err = svc.handleErrorResponsePassthrough(context.Background(), resp, c, account, []byte(`{"model":"gpt-5"}`), []byte(encryptedToolFailure))
			}
			require.Error(t, err)
			require.Equal(t, 400, rec.Code)
			require.Equal(t, "invalid_encrypted_content", gjson.Get(rec.Body.String(), "error.code").String())
			value, ok := c.Get(OpsUpstreamErrorsKey)
			require.True(t, ok)
			require.True(t, value.([]*OpsUpstreamErrorEvent)[0].Passthrough)
		})
	}
}

func TestEncryptedStateErrorKeepsCommittedStream(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Header("Content-Type", "text/event-stream")
	_, err := c.Writer.Write([]byte(": keepalive\n\n"))
	require.NoError(t, err)
	err, handled := writeOpenAIEncryptedStateError(c, &Account{ID: 1}, 502, http.Header{}, []byte(encryptedToolFailure), nil)
	require.True(t, handled)
	require.Error(t, err)
	require.Equal(t, 200, rec.Code)
	kind, payload, ok := extractOpenAISSETerminalEvent(rec.Body.String())
	require.True(t, ok)
	require.Equal(t, "response.failed", kind)
	require.Equal(t, "invalid_encrypted_content", gjson.GetBytes(payload, "response.error.code").String())
	require.NotContains(t, rec.Body.String(), "\n\n{\"error\"")
}

func TestEncryptedStateErrorWrappedReasoningRecovery(t *testing.T) {
	failure := `{"type":"response.failed","response":{"error":{"code":"invalid_encrypted_content","message":"The encrypted content could not be verified."}}}`
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		{StatusCode: 502, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("event: response.failed\ndata: " + failure + "\n\n"))},
		{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"resp_recovered","usage":{"input_tokens":1,"output_tokens":2}}`))},
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &Account{ID: 10, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1, Credentials: map[string]any{"api_key": "test", "base_url": "https://example.com"}, Extra: map[string]any{"use_responses_api": true}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/openai/v1/responses", nil)
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	body := []byte(`{"model":"gpt-5","stream":false,"previous_response_id":"resp_original","input":[{"type":"reasoning","encrypted_content":"invalid","summary":[{"type":"summary_text","text":"keep summary"}]},{"type":"function_call_output","call_id":"call_original","output":"real plaintext result"}]}`)
	result, err := svc.Forward(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.bodies, 2)
	require.Equal(t, "resp_original", gjson.GetBytes(upstream.bodies[1], "previous_response_id").String())
	require.False(t, gjson.GetBytes(upstream.bodies[1], "input.0.encrypted_content").Exists())
	require.Equal(t, "keep summary", gjson.GetBytes(upstream.bodies[1], "input.0.summary.0.text").String())
	require.Equal(t, "real plaintext result", gjson.GetBytes(upstream.bodies[1], "input.1.output").String())
}
