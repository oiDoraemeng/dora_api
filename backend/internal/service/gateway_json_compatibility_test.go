package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayJSONCompatibilityModesAndPreservation(t *testing.T) {
	for _, tc := range []struct {
		name, body         string
		responses, changed bool
	}{
		{"responses array", `{"input":[{"role":"user","content":"give answer"}],"text":{"format":{"type":"json_object"}}}`, true, true},
		{"responses string", `{"input":"give answer","text":{"format":{"type":"json_object"}}}`, true, true},
		{"chat", `{"messages":[{"role":"user","content":"give answer"}],"response_format":{"type":"json_object"}}`, false, true},
		{"existing hint", `{"input":[{"role":"user","content":[{"type":"input_text","text":"Return JSON"}]}],"text":{"format":{"type":"json_object"}}}`, true, false},
		{"image URL is not a hint", `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://example.com/json.png"}]}],"text":{"format":{"type":"json_object"}}}`, true, true},
		{"instructions alone do not satisfy input requirement", `{"instructions":"Return JSON","input":"answer","text":{"format":{"type":"json_object"}}}`, true, true},
		{"malformed input", `{"input":42,"text":{"format":{"type":"json_object"}}}`, true, false},
		{"ordinary request", `{"input":"answer","metadata":{"private":"keep"}}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(tc.body)
			original := string(body)
			next, err := normalizeGatewayJSONCompatibility(body, tc.responses)
			require.NoError(t, err)
			require.Equal(t, original, string(body))
			require.Equal(t, tc.changed, string(next) != original)
			again, err := normalizeGatewayJSONCompatibility(next, tc.responses)
			require.NoError(t, err)
			require.Equal(t, string(next), string(again))
			if tc.changed {
				require.Contains(t, string(next), "JSON object")
			}
		})
	}
}

func TestGatewayJSONCompatibilitySchemasDoNotRewriteInstanceData(t *testing.T) {
	body := []byte(`{"input":"answer","text":{"format":{"type":"json_schema","name":"response","strict":true,"schema":{"type":"OBJECT","properties":{"count":{"type":"INTEGER","enum":[9007199254740993]},"nested":{"type":"object","properties":{}}},"required":["count","nested"],"examples":[{"type":"STRING"}]}}},"tools":[{"type":"function","name":"convertBackupAttachment","parameters":{"type":"OBJECT","properties":{"label":{"type":"STRING","default":{"type":"STRING"}}}}}]}`)
	next, err := normalizeGatewayJSONCompatibility(body, true)
	require.NoError(t, err)
	require.Equal(t, "string", gjson.GetBytes(next, "tools.0.parameters.properties.label.type").String())
	require.Equal(t, "STRING", gjson.GetBytes(next, "tools.0.parameters.properties.label.default.type").String())
	require.Equal(t, "STRING", gjson.GetBytes(next, "text.format.schema.examples.0.type").String())
	require.Equal(t, "9007199254740993", gjson.GetBytes(next, "text.format.schema.properties.count.enum.0").Raw)
	require.Equal(t, "false", gjson.GetBytes(next, "text.format.schema.additionalProperties").Raw)
	require.Equal(t, "false", gjson.GetBytes(next, "text.format.schema.properties.nested.additionalProperties").Raw)
	require.False(t, gjson.GetBytes(next, "tools.0.parameters.additionalProperties").Exists())
	for _, strict := range []bool{false, true} {
		raw, _ := json.Marshal(map[string]any{"text": map[string]any{"format": map[string]any{"type": "json_schema", "strict": strict, "schema": map[string]any{"type": "object", "additionalProperties": true}}}})
		out, err := normalizeGatewayJSONCompatibility(raw, true)
		require.NoError(t, err)
		require.True(t, gjson.GetBytes(out, "text.format.schema.additionalProperties").Bool())
	}
}

func TestGatewayJSONCompatibilityReachesBothWireProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, responses := range []bool{true, false} {
		t.Run(map[bool]string{true: "Responses", false: "Chat"}[responses], func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
			account := structuredInputRetryTestAccount()
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}}
			svc := &OpenAIGatewayService{cfg: structuredInputRetryTestConfig(), httpUpstream: upstream}
			var wire []byte
			if responses {
				req, err := svc.buildUpstreamRequest(context.Background(), c, account, []byte(`{"model":"gpt-6-luna","input":"answer","text":{"format":{"type":"json_object"}}}`), "test", true, "", false)
				require.NoError(t, err)
				wire, err = io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body.Close()
			} else {
				resp, err := svc.sendCCUpstreamRequest(context.Background(), c, account, "https://api.example.com/v1/chat/completions", []byte(`{"model":"gpt-6-luna","messages":[{"role":"user","content":"answer"}],"response_format":{"type":"json_object"}}`), false, "test", "", "")
				require.NoError(t, err)
				resp.Body.Close()
				require.Len(t, upstream.bodies, 1)
				wire = upstream.bodies[0]
			}
			require.Contains(t, string(wire), jsonModeCompatibilityInstruction)
		})
	}
}

func TestClaudeSamplingCompatibilityKeepsHistoryAndAttemptIndependent(t *testing.T) {
	body := []byte(`{"model":"claude-opus-4-6","temperature":0.2,"top_p":0.8,"thinking":{"type":"enabled","budget_tokens":1024},"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"prior","signature":"unchanged"}]}]}`)
	original := string(body)
	for _, model := range []string{"claude-opus-4-6", "claude-opus-5-5"} {
		next := normalizeClaudeSamplingCompatibility(body, model)
		require.False(t, gjson.GetBytes(next, "temperature").Exists())
		require.False(t, gjson.GetBytes(next, "top_p").Exists())
		require.Equal(t, gjson.GetBytes(body, "messages").Raw, gjson.GetBytes(next, "messages").Raw)
	}
	require.Equal(t, original, string(body))
	require.Equal(t, original, string(normalizeClaudeSamplingCompatibility(body, "deepseek-v4.1-flash")))
}

func TestClaude55RemovedSamplingFieldsAreCleanedBeforeValidation(t *testing.T) {
	for _, model := range []string{"claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5", "anthropic/claude-opus-5.5", "claude-sonnet-5-5-thinking"} {
		for _, value := range []string{"0.99", "1", "null", `"0.99"`} {
			body := []byte(`{"model":"public-alias","temperature":` + value + `,"top_p":` + value + `,"top_k":` + value + `,"messages":[{"role":"user","content":"hi"}]}`)
			original := string(body)
			adapted, changed := adaptClaude55Request(body, model)
			require.True(t, changed, model)
			require.False(t, gjson.GetBytes(adapted, "top_p").Exists(), model)
			require.NoError(t, validateClaude55Request(adapted, model))
			wire := normalizeClaudeSamplingCompatibility(body, model)
			require.False(t, gjson.GetBytes(wire, "top_p").Exists(), model)
			require.False(t, gjson.GetBytes(wire, "temperature").Exists(), model)
			require.False(t, gjson.GetBytes(wire, "top_k").Exists(), model)
			require.Equal(t, "public-alias", gjson.GetBytes(wire, "model").String())
			require.Equal(t, original, string(body))
			older, changed := adaptClaude55Request(body, "claude-sonnet-4-6")
			require.False(t, changed)
			require.Equal(t, original, string(older))
		}
	}
}

func TestClaude55DeprecatedTopPRemovedFromNativeProtocolBridges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, target := range []string{"claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5"} {
		for _, responses := range []bool{false, true} {
			t.Run(target+map[bool]string{false: "/chat", true: "/responses"}[responses], func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
				account := structuredInputRetryTestAccount()
				account.Platform = PlatformKimi
				account.Credentials["api_protocol"] = APIProtocolAnthropic
				account.Credentials["model_mapping"] = map[string]any{"public-alias": target}
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"wire test complete"}}`))}}
				svc := &OpenAIGatewayService{cfg: structuredInputRetryTestConfig(), httpUpstream: upstream}
				body := []byte(`{"model":"public-alias","temperature":"ignored","top_p":0.5,"top_k":20,"input":"hello","messages":[{"role":"user","content":"hello"}]}`)
				var err error
				if responses {
					_, err = svc.forwardResponsesViaNativeAnthropic(context.Background(), c, account, body, "")
				} else {
					_, err = svc.forwardChatCompletionsViaNativeAnthropic(context.Background(), c, account, body, "")
				}
				require.Len(t, upstream.bodies, 1, "forward result: %v", err)
				require.Equal(t, target, gjson.GetBytes(upstream.bodies[0], "model").String())
				require.False(t, gjson.GetBytes(upstream.bodies[0], "top_p").Exists())
				require.False(t, gjson.GetBytes(upstream.bodies[0], "temperature").Exists())
				require.False(t, gjson.GetBytes(upstream.bodies[0], "top_k").Exists())
				require.True(t, gjson.GetBytes(body, "top_p").Exists())
			})
		}
	}
}

func TestClaudeDocumentedDefaultSamplingModels(t *testing.T) {
	for _, model := range []string{
		"claude-opus-4-7", "claude-opus-4-8", "claude-opus-5", "claude-opus-5-5",
		"claude-sonnet-5", "claude-sonnet-5-5", "claude-haiku-5-5",
		"claude-mythos-preview", "claude-mythos-5", "claude-mythos-5-1", "claude-mythos-5-2",
		"claude-fable-5", "claude-fable-5-1", "claude-fable-5-2",
		"anthropic/claude-sonnet-5.5", "claude-opus-4-7-thinking",
	} {
		body := []byte(`{"temperature":1,"top_p":0.99,"top_k":0,"max_tokens":16000,"messages":[{"role":"user","content":"hello"}]}`)
		out := normalizeClaudeSamplingCompatibility(body, model)
		for _, field := range []string{"temperature", "top_p", "top_k"} {
			require.False(t, gjson.GetBytes(out, field).Exists(), model+"/"+field)
		}
		require.Equal(t, int64(16000), gjson.GetBytes(out, "max_tokens").Int())
		require.Equal(t, gjson.GetBytes(body, "messages").Raw, gjson.GetBytes(out, "messages").Raw)
		require.Equal(t, out, normalizeClaudeSamplingCompatibility(out, model))
	}
	for _, model := range []string{"claude-haiku-4-5", "gpt-6-luna", "deepseek-v4.1", "claude-fable-50", "unknown-alias"} {
		body := []byte(`{"temperature":0.4,"top_k":20}`)
		require.Equal(t, body, normalizeClaudeSamplingCompatibility(body, model), model)
	}
}

func TestClaudeSamplingAPIVersionAndHeaderOverridesOnWire(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, builder := range []string{"gateway", "passthrough", "native"} {
		for _, tc := range []struct {
			name, clientVersion, overrideVersion string
			removed                              bool
		}{
			{"default legacy", "", "", false},
			{"legacy", "2023-06-01", "", false},
			{"new API", "2026-10-21", "", true},
			{"account upgrades", "2023-06-01", "2026-10-21", true},
			{"account keeps legacy", "2026-10-21", "2023-06-01", false},
		} {
			t.Run(builder+"/"+tc.name, func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
				c.Request.Header.Set("anthropic-version", tc.clientVersion)
				account := structuredInputRetryTestAccount()
				account.Platform = PlatformAnthropic
				account.Credentials["api_protocol"] = APIProtocolAnthropic
				if tc.overrideVersion != "" {
					account.Credentials["header_override_enabled"] = true
					account.Credentials["header_overrides"] = map[string]any{"anthropic-version": tc.overrideVersion}
				}
				body := []byte(`{"model":"claude-sonnet-4-6","temperature":0.4,"top_p":0.8,"top_k":20,"max_tokens":4096,"stop_sequences":["END"],"messages":[{"role":"user","content":"hello"}]}`)
				original := string(body)
				gateway := &GatewayService{cfg: structuredInputRetryTestConfig()}
				var req *http.Request
				var out []byte
				var err error
				switch builder {
				case "gateway":
					req, out, err = gateway.buildUpstreamRequest(context.Background(), c, account, body, "sk-test", "apikey", "claude-sonnet-4-6", false, false)
				case "passthrough":
					req, out, err = gateway.buildUpstreamRequestAnthropicAPIKeyPassthrough(context.Background(), c, account, body, "sk-test")
				case "native":
					svc := &OpenAIGatewayService{cfg: structuredInputRetryTestConfig()}
					req, out, err = svc.buildNativeAnthropicUpstreamRequest(context.Background(), c, account, body, "sk-test", "http://upstream.example/v1/messages")
				}
				require.NoError(t, err)
				require.Equal(t, !tc.removed, gjson.GetBytes(out, "temperature").Exists())
				require.Equal(t, !tc.removed, gjson.GetBytes(out, "top_k").Exists())
				if tc.removed {
					require.False(t, gjson.GetBytes(out, "top_p").Exists())
				}
				require.Equal(t, gatewayAnthropicAPIVersion(c, account, true), getHeaderRaw(req.Header, "anthropic-version"))
				wire, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				require.Equal(t, out, wire)
				require.Equal(t, int64(len(out)), req.ContentLength)
				require.Equal(t, int64(4096), gjson.GetBytes(out, "max_tokens").Int())
				require.Equal(t, `["END"]`, gjson.GetBytes(out, "stop_sequences").Raw)
				require.Equal(t, gjson.GetBytes(body, "messages").Raw, gjson.GetBytes(out, "messages").Raw)
				require.Equal(t, original, string(body))
			})
		}
	}
}

func TestParameterCapabilityFailoverPreservesConstraintAndStaysNarrow(t *testing.T) {
	managed := &OpenAIGatewayService{accountRepo: &modelNotFoundManagedAccountRepo{}}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"error":{"message":"Unsupported parameter: max_tool_calls","type":"invalid_request_error"}}`, true},
		{`{"error":{"param":"max_tool_calls","code":"unsupported_parameter","message":"not supported"}}`, true},
		{`{"error":{"message":"tools.17.custom.input_schema: input_schema does not support oneOf, allOf, or anyOf at the top level"}}`, true},
		{`{"error":{"message":"tools.8.custom: For 'array' type, property 'maxItems' is not supported"}}`, true},
		{`{"error":{"message":"Please check the request parameters"}}`, false},
		{`{"error":{"message":"Invalid schema for function 'f': 'STRING' is invalid"}}`, false},
		{`{"error":{"param":"max_tool_calls","message":"must be positive"}}`, false},
	} {
		body := []byte(tc.body)
		require.Equal(t, tc.want, managed.shouldFailoverOpenAIUpstreamResponse(account, 400, "", body))
		require.False(t, (&OpenAIGatewayService{}).shouldFailoverOpenAIUpstreamResponse(account, 400, "", body))
		if tc.want {
			failure := newOpenAIUpstreamFailoverError(400, nil, body, "", true)
			require.Equal(t, 400, failure.ClientStatusCode)
			require.False(t, failure.RetryableOnSameAccount)
			require.Equal(t, upstreamParameterCapabilityReason, failure.Reason)
			require.Equal(t, tc.body, string(failure.ResponseBody))
		}
	}
}

func TestParameterCapabilityFailureOnWireDoesNotDropSearchLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	responseBody := `{"error":{"message":"Unsupported parameter: max_tool_calls","type":"invalid_request_error"}}`
	body := []byte(`{"model":"gpt-6-luna","input":[{"role":"user","content":"Find a source"}],"tools":[{"type":"web_search"}],"max_tool_calls":2}`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(responseBody))}}
	svc := &OpenAIGatewayService{cfg: structuredInputRetryTestConfig(), accountRepo: &modelNotFoundManagedAccountRepo{}, httpUpstream: upstream}
	_, err := svc.ForwardAsChatCompletions(context.Background(), c, structuredInputRetryTestAccount(), body, "", "")
	var failure *UpstreamFailoverError
	require.ErrorAs(t, err, &failure)
	require.True(t, failure.ShouldRetryNextAccount())
	require.False(t, failure.RetryableOnSameAccount)
	require.False(t, IsResponseCommitted(c))
	require.Len(t, upstream.bodies, 1)
	require.Equal(t, int64(2), gjson.GetBytes(upstream.bodies[0], "max_tool_calls").Int())
	require.Equal(t, upstreamParameterCapabilityReason, failure.Reason)
}

func TestGatewayJSONCompatibilityWebSocketAndInputOrder(t *testing.T) {
	for _, kind := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
		body := []byte(`{"model":"gpt-6-luna","input":[{"role":"user","content":"answer"}],"text":{"format":{"type":"json_object"}}}`)
		account := &Account{Platform: PlatformOpenAI, Type: kind}
		next, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(body, account, false)
		require.NoError(t, err)
		require.True(t, gatewayJSONModeHasTextHint(gjson.GetBytes(next, "input")))
		require.Equal(t, "answer", gjson.GetBytes(next, "input.1.content").String())
	}
}

func TestParameterCapabilityAnthropicHTTPAndStreamFailover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
	svc := &GatewayService{accountRepo: &modelNotFoundManagedAccountRepo{}}
	account := &Account{ID: 42, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
	known := `{"error":{"message":"tools.17.custom.input_schema: input_schema does not support oneOf, allOf, or anyOf at the top level"}}`
	for _, raw := range []string{known, `{"error":{"message":"Please check the request parameters"}}`} {
		resp := &http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}
		failure := svc.parameterCapabilityHTTPFailover(c, account, resp)
		if raw == known {
			require.NotNil(t, failure)
			require.True(t, failure.ShouldRetryNextAccount())
			require.False(t, failure.RetryableOnSameAccount)
		} else {
			require.Nil(t, failure)
		}
		preserved, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		require.NoError(t, err)
		require.Equal(t, raw, string(preserved))
	}
	stream := svc.sseStreamErrorEventFailover(context.Background(), c, account, &http.Response{StatusCode: 200, Header: http.Header{}}, known, "claude-opus-5-5", false)
	require.Equal(t, 400, stream.ClientStatusCode)
	require.Equal(t, upstreamParameterCapabilityReason, stream.Reason)
}
