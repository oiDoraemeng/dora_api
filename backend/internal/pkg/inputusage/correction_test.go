package inputusage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAllowanceBoundaries(t *testing.T) {
	for _, tt := range []struct {
		max     int64
		percent int
		want    int64
	}{{170000, 100, 340000}, {170000, 40, 238000}, {101, 1, 103}, {170000, 0, 170000}, {math.MaxInt64, 100, math.MaxInt64}} {
		require.Equal(t, tt.want, allowanceLimit(tt.max, tt.percent))
	}
	raw := inputUsageSnapshot{Input: 1000, Output: 37}
	_, changed := capUsage(raw, 1000, false)
	require.False(t, changed)
	raw.Input++
	got, changed := capUsage(raw, 1000, false)
	require.True(t, changed)
	require.EqualValues(t, 1000, got.Input)
	require.EqualValues(t, 37, got.Output)
}

func TestHistoricalClaudeCacheInflation(t *testing.T) {
	raw := inputUsageSnapshot{Input: 47692, Read: 1246381, Write: 401715, Output: 4972, FiveMinute: 401715}
	got, changed := capUsage(raw, 340000, true)
	require.True(t, changed)
	require.EqualValues(t, 340000, got.Input+got.Read+got.Write)
	require.Equal(t, raw.Input, got.Input)
	require.Equal(t, raw.Output, got.Output)
	require.Equal(t, got.Write, got.FiveMinute+got.OneHour)
	require.Less(t, got.Read, raw.Read)
	require.Less(t, got.Write, raw.Write)
}

func TestInclusiveCacheCannotBypassCap(t *testing.T) {
	got, changed := capUsage(inputUsageSnapshot{Input: 12, Read: 1000000, Output: 5}, 1000, false)
	require.True(t, changed)
	require.EqualValues(t, 1000, got.Input)
	require.EqualValues(t, 1000, got.Read)
}

func TestProtocolUsageAndOutputIntegrity(t *testing.T) {
	tests := []struct {
		name, body, input, read, total string
		messages, gemini               bool
	}{
		{name: "messages", body: `{"content":[{"type":"tool_use","input":{"usage":{"input_tokens":9007199254740993}}}],"usage":{"input_tokens":50,"cache_read_input_tokens":600,"cache_creation_input_tokens":400,"output_tokens":7,"cache_creation":{"ephemeral_5m_input_tokens":100,"ephemeral_1h_input_tokens":300}}}`, input: "usage.input_tokens", read: "usage.cache_read_input_tokens", messages: true},
		{name: "chat", body: `{"choices":[{"message":{"content":"unchanged"}}],"usage":{"prompt_tokens":1050,"prompt_tokens_details":{"cached_tokens":1000},"completion_tokens":7,"total_tokens":1057}}`, input: "usage.prompt_tokens", read: "usage.prompt_tokens_details.cached_tokens", total: "usage.total_tokens"},
		{name: "responses", body: `{"type":"response.completed","response":{"output":[{"text":"unchanged"}],"usage":{"input_tokens":1050,"input_tokens_details":{"cached_tokens":1000},"output_tokens":7,"total_tokens":1057}}}`, input: "response.usage.input_tokens", read: "response.usage.input_tokens_details.cached_tokens", total: "response.usage.total_tokens"},
		{name: "gemini", body: `{"candidates":[{"content":{"parts":[{"text":"unchanged"}]}}],"usageMetadata":{"promptTokenCount":1050,"cachedContentTokenCount":1000,"candidatesTokenCount":7,"thoughtsTokenCount":3,"totalTokenCount":1060}}`, input: "usageMetadata.promptTokenCount", read: "usageMetadata.cachedContentTokenCount", total: "usageMetadata.totalTokenCount", gemini: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &inputUsageCorrector{policy: inputUsagePolicy{Limit: 500}, messages: tt.messages, gemini: tt.gemini}
			got := c.rewrite([]byte(tt.body))
			require.True(t, c.adjusted)
			if tt.messages {
				require.EqualValues(t, 50, gjson.GetBytes(got, tt.input).Int())
				require.EqualValues(t, 500, c.corrected.Input+c.corrected.Read+c.corrected.Write)
				require.Contains(t, string(got), "9007199254740993")
				require.Equal(t, c.corrected.Write, c.corrected.FiveMinute+c.corrected.OneHour)
			} else {
				require.EqualValues(t, 500, gjson.GetBytes(got, tt.input).Int())
				require.EqualValues(t, 450, gjson.GetBytes(got, tt.read).Int())
			}
			require.EqualValues(t, 7, c.corrected.Output)
			if tt.total != "" {
				want := int64(507)
				if tt.gemini {
					want = 510
				}
				require.Equal(t, want, gjson.GetBytes(got, tt.total).Int())
			}
		})
	}
}

func TestSplitStreamingUsagePreservesSnapshots(t *testing.T) {
	c := &inputUsageCorrector{policy: inputUsagePolicy{Limit: 500}, messages: true}
	first := c.rewrite([]byte(`{"type":"message_start","message":{"usage":{"input_tokens":50,"cache_read_input_tokens":1000,"output_tokens":0}}}`))
	require.EqualValues(t, 450, gjson.GetBytes(first, "message.usage.cache_read_input_tokens").Int())
	for i := 0; i < 2; i++ {
		got := c.rewrite([]byte(`{"type":"message_delta","usage":{"output_tokens":7}}`))
		require.EqualValues(t, 50, gjson.GetBytes(got, "usage.input_tokens").Int())
		require.EqualValues(t, 450, gjson.GetBytes(got, "usage.cache_read_input_tokens").Int())
		require.EqualValues(t, 7, gjson.GetBytes(got, "usage.output_tokens").Int())
	}
	got := c.rewrite([]byte(`{"type":"message_delta","usage":{"input_tokens":0,"cache_read_input_tokens":0,"output_tokens":8}}`))
	require.Zero(t, gjson.GetBytes(got, "usage.input_tokens").Int())
	require.Zero(t, gjson.GetBytes(got, "usage.cache_read_input_tokens").Int())
}

func TestCorrectResponseEnabledScopeAndMappedModel(t *testing.T) {
	original := []byte(`{"model":"claude-alias","messages":[{"role":"user","content":"hello"}]}`)
	ctx := WithRequest(context.Background(), 42, 100, original)
	for _, enabled := range []bool{false, true} {
		requestCtx := context.Background()
		if enabled {
			requestCtx = ctx
		}
		req, err := http.NewRequestWithContext(requestCtx, "POST", "https://example.com/v1/chat/completions", strings.NewReader(`{"model":"gpt-4o","messages":[]}`))
		require.NoError(t, err)
		response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"usage":{"prompt_tokens":1695788,"completion_tokens":4972,"total_tokens":1700760}}`))}
		require.NoError(t, CorrectResponse(req, response))
		raw, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		if enabled {
			require.Less(t, gjson.GetBytes(raw, "usage.prompt_tokens").Int(), int64(1000))
			require.Empty(t, response.Header.Get("X-Dora-Input-Estimate-Method"))
		} else {
			require.EqualValues(t, 1695788, gjson.GetBytes(raw, "usage.prompt_tokens").Int())
		}
		require.EqualValues(t, 4972, gjson.GetBytes(raw, "usage.completion_tokens").Int())
	}
}

func TestUncountableContextSkipsCorrection(t *testing.T) {
	for _, body := range []string{`{"input":"hello","previous_response_id":"resp_1"}`, `{"contents":[{"parts":[{"text":"hello"}]}],"cachedContent":"cache/1"}`, `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.com/i.png"}}]}]}`, `{"input":"hello","tools":[{"type":"web_search"}]}`} {
		ctx := WithRequest(context.Background(), 1, 100, []byte(body))
		require.Nil(t, ctx.Value(policyContextKey{}), body)
	}
}

func TestSSEFramesDoNotChangeToolsOrDone(t *testing.T) {
	c := &inputUsageCorrector{policy: inputUsagePolicy{Limit: 500}}
	frame := []byte("id: 1\r\nevent: completion\r\ndata: {\"usage\":{\"prompt_tokens\":1000,\"completion_tokens\":7,\"total_tokens\":1007}}\r\n\r\n")
	got := rewriteUsageEvent(frame, c.rewrite)
	require.True(t, bytes.HasPrefix(got, []byte("id: 1\r\nevent: completion\r\ndata: ")))
	require.True(t, bytes.HasSuffix(got, []byte("\r\n\r\n")))
	require.Contains(t, string(got), `"prompt_tokens":500`)
	for _, s := range []string{"data: [DONE]\n\n", `data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"{\\\"usage\\\":1}"}}]}}]}` + "\n\n"} {
		require.Equal(t, []byte(s), rewriteUsageEvent([]byte(s), c.rewrite))
	}
}

func TestBoundedSamplingAndConservativeUnknownModels(t *testing.T) {
	body := fmt.Sprintf(`{"model":"claude-sonnet-5-5","messages":[{"role":"user","content":%q}]}`, strings.Repeat("中文 and code 1234; ", 100000))
	ctx := WithRequest(context.Background(), 1, 100, []byte(body))
	p := ctx.Value(policyContextKey{}).(*requestPolicy)
	require.LessOrEqual(t, p.features.Sampled, int64(correctionMaxSampleWork))
	estimate := p.features.tokenRange("claude-sonnet-5-5")
	require.Contains(t, estimate.Method, "fallback-unvalidated")
	require.GreaterOrEqual(t, estimate.Max, p.features.Bytes)
}

func TestInputUsageRecognizedTokenizers(t *testing.T) {
	ctx := WithRequest(context.Background(), 1, 100, []byte(`{"messages":[{"role":"user","content":"中文测试 hello world"}]}`))
	p := ctx.Value(policyContextKey{}).(*requestPolicy)
	for _, model := range []string{"gpt-4o", "gpt-4", "gemini-2.5-pro"} {
		estimate := p.features.tokenRange(model)
		require.Contains(t, estimate.Method, "full-text-tokenizer-range-v1/")
		require.LessOrEqual(t, estimate.Min, estimate.Max)
		require.Positive(t, estimate.Min)
	}
}

func TestCacheAliasesAndTTLOnlyAreCapped(t *testing.T) {
	for _, body := range []string{
		`{"usage":{"input_tokens":10,"cache_read_input_tokens":0,"cached_tokens":1000000,"output_tokens":7}}`,
		`{"usage":{"input_tokens":10,"cache_creation":{"ephemeral_1h_input_tokens":1000000},"output_tokens":7}}`,
	} {
		c := &inputUsageCorrector{policy: inputUsagePolicy{Limit: 500}, messages: true}
		got := c.rewrite([]byte(body))
		require.True(t, c.adjusted)
		require.EqualValues(t, 500, c.corrected.Input+c.corrected.Read+c.corrected.Write)
		require.EqualValues(t, 7, gjson.GetBytes(got, "usage.output_tokens").Int())
	}
}
