package service

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const gatewayValidationObservationKey = "gateway_validation_observation"

// Fixed field names and type/count metadata only. Large media requests are not
// read again, and no prompt, tool argument, URL or file byte enters this struct.
type GatewayValidationRequestShape struct {
	Protocol      string            `json:"protocol"`
	Bytes         int64             `json:"bytes"`
	NotScanned    bool              `json:"not_scanned,omitempty"`
	Limited       bool              `json:"limited,omitempty"`
	Fields        map[string]string `json:"fields,omitempty"`
	UnknownFields int               `json:"unknown_fields,omitempty"`
	Items         map[string]int    `json:"items,omitempty"`
	Content       map[string]int    `json:"content,omitempty"`
}

type gatewayValidationObservation struct {
	AccountID         int64
	Status            int
	Code, Type, Param string
	Shape             *GatewayValidationRequestShape
}

func captureGatewayValidationFailure(c *gin.Context, account *Account, resp *http.Response, body []byte) {
	if c == nil || account == nil || resp == nil {
		return
	}
	// Clear a recovered attempt before recording another account or status.
	c.Set(gatewayValidationObservationKey, (*gatewayValidationObservation)(nil))
	if resp.StatusCode == 429 || resp.StatusCode == 503 {
		return
	}
	payload := body
	if !gjson.ValidBytes(payload) {
		_, terminal, ok := extractOpenAISSETerminalEvent(string(body))
		if ok {
			payload = terminal
		}
	}
	payload = openAIStreamFailedEventPassthroughBody(payload, "")
	code := gatewayDiagnosticLabel(extractUpstreamErrorCode(payload))
	if resp.StatusCode != 400 && resp.StatusCode != 422 {
		switch code {
		case "invalid_request", "invalid_json_schema", "request_schema_invalid", "invalid_value", "invalid_encrypted_content":
		default:
			return
		}
	}
	observation := &gatewayValidationObservation{
		AccountID: account.ID, Status: resp.StatusCode, Code: code,
		Type:  gatewayDiagnosticLabel(gjson.GetBytes(payload, "error.type").String()),
		Param: gatewayDiagnosticLabel(gjson.GetBytes(payload, "error.param").String()),
		Shape: gatewayValidationShape(resp.Request),
	}
	c.Set(gatewayValidationObservationKey, observation)
}

// Provider labels are identifiers/field paths, not free-form messages.
func gatewayDiagnosticLabel(value string) string {
	if len(value) > 192 {
		return ""
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_.[]-", r)) {
			return ""
		}
	}
	return value
}

func gatewayValidationShape(req *http.Request) *GatewayValidationRequestShape {
	if req == nil {
		return nil
	}
	shape := &GatewayValidationRequestShape{Bytes: req.ContentLength, Protocol: "other"}
	if req.URL != nil {
		switch {
		case strings.HasSuffix(req.URL.Path, "/chat/completions"):
			shape.Protocol = "chat_completions"
		case strings.HasSuffix(req.URL.Path, "/responses") || strings.HasSuffix(req.URL.Path, "/responses/compact"):
			shape.Protocol = "responses"
		case strings.HasSuffix(req.URL.Path, "/messages"):
			shape.Protocol = "anthropic_messages"
		}
	}
	const maxScan = 256 << 10
	if req.GetBody == nil || req.ContentLength > maxScan {
		shape.NotScanned = true
		return shape
	}
	r, err := req.GetBody()
	if err != nil {
		shape.NotScanned = true
		return shape
	}
	defer r.Close()
	body, err := io.ReadAll(io.LimitReader(r, maxScan+1))
	if err != nil || len(body) > maxScan || !gjson.ValidBytes(body) {
		shape.NotScanned = true
		return shape
	}
	shape.Bytes = int64(len(body))
	shape.Fields, shape.Items, shape.Content = map[string]string{}, map[string]int{}, map[string]int{}
	known := map[string]bool{}
	for _, name := range []string{"model", "input", "messages", "instructions", "system", "tools", "functions", "tool_choice", "parallel_tool_calls", "max_tool_calls", "temperature", "top_p", "top_k", "max_tokens", "max_output_tokens", "max_completion_tokens", "response_format", "text", "thinking", "reasoning", "stream", "stream_options", "store", "previous_response_id", "include", "metadata", "service_tier", "stop", "stop_sequences", "user", "seed", "frequency_penalty", "presence_penalty", "logprobs", "top_logprobs", "n", "prompt_cache_key", "context_management"} {
		known[name] = true
	}
	root := gjson.ParseBytes(body)
	root.ForEach(func(key, value gjson.Result) bool {
		if known[key.String()] {
			shape.Fields[key.String()] = geminiJSONValueType(value)
		} else {
			shape.UnknownFields++
		}
		return true
	})
	input := root.Get("input")
	if !input.Exists() {
		input = root.Get("messages")
	}
	if !input.IsArray() {
		return shape
	}
	items, parts := 0, 0
	input.ForEach(func(_, item gjson.Result) bool {
		if items >= 256 {
			shape.Limited = true
			return false
		}
		items++
		kind := item.Get("type").String()
		switch kind {
		case "reasoning", "compaction", "compaction_summary", "function_call", "function_call_output", "message":
		case "":
			kind = "message"
		default:
			kind = "other"
		}
		shape.Items[kind]++
		content := item.Get("content")
		if content.Type == gjson.String {
			shape.Content["text"]++
		} else if content.IsArray() && kind == "message" {
			content.ForEach(func(_, part gjson.Result) bool {
				if parts >= 256 {
					shape.Limited = true
					return false
				}
				parts++
				label := part.Get("type").String()
				switch label {
				case "text", "input_text", "output_text", "image", "image_url", "input_image", "file", "input_file", "document", "input_audio", "tool_use", "tool_result", "thinking", "redacted_thinking":
				default:
					label = "other"
				}
				shape.Content[label]++
				return true
			})
		}
		return true
	})
	return shape
}

func attachGatewayValidationObservation(c *gin.Context, ev *OpsUpstreamErrorEvent) {
	value, _ := c.Get(gatewayValidationObservationKey)
	observation, _ := value.(*gatewayValidationObservation)
	if observation == nil || observation.AccountID != ev.AccountID || observation.Status != ev.UpstreamStatusCode {
		return
	}
	ev.ProviderErrorCode, ev.ProviderErrorType, ev.ProviderErrorParam = observation.Code, observation.Type, observation.Param
	ev.ValidationRequestShape = observation.Shape
}
