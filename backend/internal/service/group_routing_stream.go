package service

import (
	"bytes"
	"strings"

	"github.com/tidwall/gjson"
)

// GroupRoutingContentEvent recognizes semantic content, never lifecycle/ping/usage frames.
func GroupRoutingContentEvent(frame []byte) bool {
	var payload []byte
	for _, line := range bytes.Split(frame, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("data:")) {
			payload = append(payload, bytes.TrimSpace(line[5:])...)
			payload = append(payload, '\n')
		}
	}
	if !gjson.ValidBytes(payload) {
		return false
	}
	t := gjson.GetBytes(payload, "type").String()
	switch t {
	case "content_block_delta":
		d := gjson.GetBytes(payload, "delta")
		switch d.Get("type").String() {
		case "text_delta":
			return d.Get("text").String() != ""
		case "thinking_delta":
			return d.Get("thinking").String() != ""
		case "input_json_delta":
			return d.Get("partial_json").String() != ""
		}
	case "content_block_start":
		return gjson.GetBytes(payload, "content_block.type").String() == "tool_use"
	case "response.output_text.delta", "response.reasoning_text.delta", "response.reasoning_summary_text.delta", "response.function_call_arguments.delta", "response.refusal.delta":
		return gjson.GetBytes(payload, "delta").String() != ""
	case "response.output_item.added":
		return strings.Contains(gjson.GetBytes(payload, "item.type").String(), "function_call")
	case "response.completed", "response.done":
		return openAIResponsesOutputHasVisibleProduct(gjson.GetBytes(payload, "response.output"))
	}
	for _, choice := range gjson.GetBytes(payload, "choices").Array() {
		d := choice.Get("delta")
		if d.Get("content").String() != "" || d.Get("reasoning_content").String() != "" || d.Get("reasoning").String() != "" || len(d.Get("tool_calls").Array()) > 0 || d.Get("function_call.arguments").String() != "" {
			return true
		}
	}
	for _, candidate := range gjson.GetBytes(payload, "candidates").Array() {
		for _, part := range candidate.Get("content.parts").Array() {
			if part.Get("text").String() != "" || part.Get("functionCall").Exists() || part.Get("inlineData").Exists() {
				return true
			}
		}
	}
	return false
}

func GroupRoutingSafetyRefusal(body []byte) bool {
	if value := gjson.GetBytes(body, "promptFeedback.blockReason").String(); value != "" && value != "BLOCK_REASON_UNSPECIFIED" {
		return true
	}
	for _, candidate := range gjson.GetBytes(body, "candidates").Array() {
		switch candidate.Get("finishReason").String() {
		case "SAFETY", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
			return true
		}
	}
	for _, choice := range gjson.GetBytes(body, "choices").Array() {
		if choice.Get("finish_reason").String() == "content_filter" {
			return true
		}
	}
	return false
}
