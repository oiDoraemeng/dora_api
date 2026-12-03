package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAnthropicReusedToolIDsRetainEachResult(t *testing.T) {
	input := json.RawMessage(`[
	 {"role":"user","content":"run twice"},
	 {"type":"function_call","call_id":"call_reused","name":"lookup","arguments":"{\"n\":1}"},
	 {"type":"function_call_output","call_id":"call_reused","output":"FIRST_RESULT"},
	 {"role":"assistant","content":"next turn"},
	 {"type":"function_call","call_id":"call_reused","name":"lookup","arguments":"{\"n\":2}"},
	 {"type":"function_call_output","call_id":"call_reused","output":"SECOND_RESULT"},
	 {"role":"user","content":"continue"}]`)
	_, messages, err := convertResponsesInputToAnthropic("", input, false)
	require.NoError(t, err)
	assertAnthropicPairing(t, messages)
	results := map[string]string{}
	var ids []string
	for _, message := range messages {
		for _, block := range parseContentBlocks(message.Content) {
			if block.Type == "tool_use" {
				ids = append(ids, block.ID)
			}
			if block.Type == "tool_result" {
				results[block.ToolUseID] = rawString(block.Content)
			}
		}
	}
	require.Len(t, ids, 2)
	require.NotEqual(t, ids[0], ids[1])
	require.Equal(t, "FIRST_RESULT", results[ids[0]])
	require.Equal(t, "SECOND_RESULT", results[ids[1]])
}

func TestAnthropicToolPayloadRewritePreservesSignedAndMediaValues(t *testing.T) {
	body := []byte(`{"unknown":{"n":9007199254740993},"messages":[
	 {"role":"assistant","extra":"preserve","content":[{"type":"thinking","thinking":"signed thought","signature":"signature"},{"type":"tool_use","id":"same","name":"echo","input":{"n":9007199254740993}}]},
	 {"role":"user","content":[{"type":"tool_result","tool_use_id":"same","content":"FIRST"}]},
	 {"role":"assistant","content":[{"type":"tool_use","id":"same","name":"echo","input":"{\"n\":9007199254740993}"}]},
	 {"role":"user","content":[{"type":"tool_result","tool_use_id":"same","is_error":true,"content":[{"type":"text","text":"SECOND"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"EXACT_MEDIA"}}]}]}]}`)
	out, changed, err := NormalizeAnthropicToolIDs(body)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "signature", gjson.GetBytes(out, "messages.0.content.0.signature").String())
	require.Equal(t, "preserve", gjson.GetBytes(out, "messages.0.extra").String())
	require.Equal(t, `{"n":9007199254740993}`, gjson.GetBytes(out, "messages.2.content.0.input").String())
	require.Equal(t, "9007199254740993", gjson.GetBytes(out, "unknown.n").String())
	require.Equal(t, "EXACT_MEDIA", gjson.GetBytes(out, "messages.3.content.0.content.1.source.data").String())
	require.True(t, gjson.GetBytes(out, "messages.3.content.0.is_error").Bool())
	id := gjson.GetBytes(out, "messages.2.content.0.id").String()
	require.NotEqual(t, "same", id)
	require.Equal(t, id, gjson.GetBytes(out, "messages.3.content.0.tool_use_id").String())
	again, changed, err := NormalizeAnthropicToolIDs(out)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, out, again)
}

func TestAnthropicToolPayloadValidHistoryUnchanged(t *testing.T) {
	for _, body := range []string{
		`{"messages":[{"role":"user","content":"hello"}]}`,
		`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"echo","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":"first"}]}]}`,
		`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"echo","input":null}]}]}`,
		`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"echo","input":"{\"n\":1}"}]}]}`,
	} {
		out, changed, err := NormalizeAnthropicToolIDs([]byte(body))
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, body, string(out))
	}
}
