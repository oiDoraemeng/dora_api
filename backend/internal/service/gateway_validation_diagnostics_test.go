package service

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGatewayValidationDiagnosticsPrivacyAndBounds(t *testing.T) {
	body := []byte(`{"model":"SECRET_MODEL","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"SECRET_PROMPT"},{"type":"input_image","image_url":"https://SECRET_URL"},{"type":"input_file","file_data":"SECRET_FILE"},{"type":"SECRET_KIND","text":"SECRET_TEXT"}]},{"type":"function_call_output","output":"SECRET_TOOL_RESULT","encrypted_content":"SECRET_ENCRYPTED"}],"temperature":0.7,"tools":[{"name":"SECRET_TOOL","parameters":{"description":"SECRET_SCHEMA"}}],"SECRET_FIELD":"SECRET_VALUE"}`)
	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/responses?api_key=SECRET_KEY", bytes.NewReader(body))
	require.NoError(t, err)
	shape := gatewayValidationShape(req)
	require.Equal(t, "responses", shape.Protocol)
	require.Equal(t, "array", shape.Fields["input"])
	require.Equal(t, "number", shape.Fields["temperature"])
	require.Equal(t, 1, shape.UnknownFields)
	require.Equal(t, 1, shape.Items["function_call_output"])
	require.Equal(t, 1, shape.Content["input_file"])
	require.Equal(t, 1, shape.Content["other"])
	encoded, err := json.Marshal(shape)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "SECRET")
	require.Less(t, len(encoded), 4096)
	stillReadable, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.Equal(t, body, stillReadable)

	req.ContentLength = 10 << 20
	called := false
	req.GetBody = func() (io.ReadCloser, error) { called = true; return nil, nil }
	shape = gatewayValidationShape(req)
	require.True(t, shape.NotScanned)
	require.False(t, called, "large media must not be duplicated for diagnostics")
}

func TestGatewayValidationDiagnosticsAttemptScope(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	account := &Account{ID: 1}
	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"private"}],"response_format":{"type":"json_object"}}`))
	require.NoError(t, err)
	resp := &http.Response{StatusCode: 502, Request: req}
	body := []byte("event: response.failed\ndata: " + `{"type":"response.failed","response":{"error":{"code":"request_schema_invalid","type":"invalid_request_error","param":"input[0].content[1]","message":"Invalid"}}}` + "\n\n")
	captureGatewayValidationFailure(c, account, resp, body)
	ev := OpsUpstreamErrorEvent{AccountID: 1, UpstreamStatusCode: 502}
	attachGatewayValidationObservation(c, &ev)
	require.Equal(t, "request_schema_invalid", ev.ProviderErrorCode)
	require.Equal(t, "invalid_request_error", ev.ProviderErrorType)
	require.Equal(t, "input[0].content[1]", ev.ProviderErrorParam)
	require.Equal(t, "chat_completions", ev.ValidationRequestShape.Protocol)
	other := OpsUpstreamErrorEvent{AccountID: 2, UpstreamStatusCode: 502}
	attachGatewayValidationObservation(c, &other)
	require.Nil(t, other.ValidationRequestShape)
	require.Empty(t, other.ProviderErrorCode)
	for _, status := range []int{429, 503, 502} {
		resp.StatusCode = status
		captureGatewayValidationFailure(c, account, resp, []byte(`{"error":{"code":"server_error"}}`))
		ev = OpsUpstreamErrorEvent{AccountID: 1, UpstreamStatusCode: status}
		attachGatewayValidationObservation(c, &ev)
		require.Nil(t, ev.ValidationRequestShape)
		require.Empty(t, ev.ProviderErrorCode)
	}
	require.Empty(t, gatewayDiagnosticLabel("input.api_key=secret"))
}
