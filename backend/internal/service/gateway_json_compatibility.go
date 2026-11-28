package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const jsonModeCompatibilityInstruction = "Return only a valid JSON object."

// Work on schema subdocuments rather than decoding messages, images or files.
// Only schema syntax is traversed: instance values such as enum/default/examples
// must retain their exact spelling and numeric precision.
func normalizeGatewayJSONCompatibility(body []byte, responses bool) ([]byte, error) {
	var err error
	body, err = normalizeGatewayMediaCompatibility(body, responses)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(body, []byte(`"tools"`)) && !bytes.Contains(body, []byte(`"functions"`)) && !bytes.Contains(body, []byte(`"text"`)) && !bytes.Contains(body, []byte(`"response_format"`)) {
		return body, nil
	}
	out := body
	for _, path := range []string{"tools", "functions", "text.format", "response_format"} {
		raw := gjson.GetBytes(out, path)
		if !raw.IsObject() && !raw.IsArray() || len(raw.Raw) > 1<<20 {
			continue
		}
		var value any
		decoder := json.NewDecoder(strings.NewReader(raw.Raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("parse %s compatibility: %w", path, err)
		}
		changed := false
		if path == "tools" || path == "functions" {
			changed = normalizeGatewayToolSchemas(value, 0)
		} else if format, ok := value.(map[string]any); ok && format["type"] == "json_schema" {
			container := format
			if nested, ok := format["json_schema"].(map[string]any); ok {
				container = nested
			}
			strict, _ := container["strict"].(bool)
			if schema, ok := container["schema"].(map[string]any); ok {
				changed = normalizeGatewayJSONSchema(schema, strict, 0)
			}
		}
		if changed {
			var err error
			out, err = sjson.SetBytes(out, path, value)
			if err != nil {
				return nil, err
			}
		}
	}
	formatPath, inputPath := "response_format.type", "messages"
	if responses {
		formatPath, inputPath = "text.format.type", "input"
	}
	if gjson.GetBytes(out, formatPath).String() != "json_object" {
		return out, nil
	}
	input := gjson.GetBytes(out, inputPath)
	if gatewayJSONModeHasTextHint(input) {
		return out, nil
	}
	if responses && input.Type == gjson.String {
		return sjson.SetBytes(out, inputPath, input.String()+"\n\n"+jsonModeCompatibilityInstruction)
	}
	if !input.IsArray() {
		return out, nil
	} // Leave malformed input for validation.
	role := "system"
	if responses {
		role = "developer"
	}
	message, err := json.Marshal(map[string]any{"role": role, "content": jsonModeCompatibilityInstruction})
	if err != nil {
		return nil, err
	}
	items := strings.TrimSpace(input.Raw[1 : len(input.Raw)-1])
	inserted := "[" + string(message)
	if items != "" {
		inserted += "," + items
	}
	// Prepend the format requirement: compaction triggers must remain last and
	// tool calls/results must preserve their original order.
	return sjson.SetRawBytes(out, inputPath, []byte(inserted+"]"))
}

func gatewayJSONModeHasTextHint(input gjson.Result) bool {
	if input.Type == gjson.String {
		return strings.Contains(strings.ToLower(input.String()), "json")
	}
	if !input.IsArray() {
		return false
	}
	hasHint := false
	input.ForEach(func(_, message gjson.Result) bool {
		content := message.Get("content")
		if content.Type == gjson.String {
			hasHint = strings.Contains(strings.ToLower(content.String()), "json")
		} else if content.IsArray() {
			content.ForEach(func(_, part gjson.Result) bool {
				if kind := part.Get("type").String(); kind == "text" || kind == "input_text" || kind == "output_text" {
					hasHint = strings.Contains(strings.ToLower(part.Get("text").String()), "json")
				}
				return !hasHint
			})
		}
		return !hasHint
	})
	return hasHint
}

func normalizeGatewayToolSchemas(value any, depth int) bool {
	if depth > 64 {
		return false
	}
	changed := false
	switch current := value.(type) {
	case []any:
		for _, child := range current {
			changed = normalizeGatewayToolSchemas(child, depth+1) || changed
		}
	case map[string]any:
		for _, key := range []string{"parameters", "input_schema"} {
			if schema, ok := current[key].(map[string]any); ok {
				changed = normalizeGatewayJSONSchema(schema, false, 0) || changed
			}
		}
		for _, key := range []string{"function", "custom", "tools"} {
			if child, exists := current[key]; exists {
				changed = normalizeGatewayToolSchemas(child, depth+1) || changed
			}
		}
	}
	return changed
}

func normalizeGatewayJSONSchema(schema map[string]any, strict bool, depth int) bool {
	if depth > 128 {
		return false
	}
	changed := false
	normalizeType := func(value string) string {
		lower := strings.ToLower(value)
		switch lower {
		case "object", "array", "string", "number", "integer", "boolean", "null":
			return lower
		default:
			return value
		}
	}
	switch value := schema["type"].(type) {
	case string:
		if next := normalizeType(value); next != value {
			schema["type"], changed = next, true
		}
	case []any:
		for i, item := range value {
			if typ, ok := item.(string); ok {
				if next := normalizeType(typ); next != typ {
					value[i], changed = next, true
				}
			}
		}
	}
	object := schema["type"] == "object" || schema["type"] == nil && schema["properties"] != nil
	if types, ok := schema["type"].([]any); ok {
		for _, typ := range types {
			object = object || typ == "object"
		}
	}
	// Explicit strict mode declares a closed output contract. Fill a missing
	// closure marker, but never overwrite an explicit open/dictionary schema.
	if _, exists := schema["additionalProperties"]; strict && object && !exists {
		schema["additionalProperties"], changed = false, true
	}
	for _, key := range []string{"properties", "patternProperties", "$defs", "definitions", "dependentSchemas"} {
		if children, ok := schema[key].(map[string]any); ok {
			for _, value := range children {
				if child, ok := value.(map[string]any); ok {
					changed = normalizeGatewayJSONSchema(child, strict, depth+1) || changed
				}
			}
		}
	}
	for _, key := range []string{"items", "additionalProperties", "additionalItems", "contains", "not", "if", "then", "else", "propertyNames", "unevaluatedProperties", "unevaluatedItems", "anyOf", "oneOf", "allOf", "prefixItems"} {
		switch value := schema[key].(type) {
		case map[string]any:
			changed = normalizeGatewayJSONSchema(value, strict, depth+1) || changed
		case []any:
			for _, item := range value {
				if child, ok := item.(map[string]any); ok {
					changed = normalizeGatewayJSONSchema(child, strict, depth+1) || changed
				}
			}
		}
	}
	return changed
}

// This runs on an isolated outbound attempt, never on signed thinking history.
// API 2026-10-21 removes sampling for every model. On older API versions the
// documented default-only model list is sufficient to decide after mapping.
// https://platform.claude.com/docs/en/api/migration-2026-10-21#sampling-parameters-are-removed
func normalizeClaudeSamplingCompatibility(body []byte, model string, versions ...string) []byte {
	removed := claude.UsesDefaultSampling(model)
	if len(versions) > 0 {
		version := strings.TrimSpace(versions[0])
		if _, err := time.Parse("2006-01-02", version); err == nil && version >= "2026-10-21" {
			removed = true
		}
	}
	if removed {
		out := body
		for _, field := range []string{"temperature", "top_p", "top_k"} {
			if gjson.GetBytes(out, field).Exists() {
				if next, err := sjson.DeleteBytes(out, field); err == nil {
					out = next
				}
			}
		}
		return out
	}
	if !strings.HasPrefix(strings.ToLower(model), "claude-") {
		return body
	}
	out := body
	temperature, topP := gjson.GetBytes(body, "temperature"), gjson.GetBytes(body, "top_p")
	thinking := gjson.GetBytes(body, "thinking.type").String()
	if thinking == "enabled" || thinking == "adaptive" {
		for _, field := range []string{"temperature", "top_k"} {
			if gjson.GetBytes(out, field).Type == gjson.Number {
				if next, err := sjson.DeleteBytes(out, field); err == nil {
					out = next
				}
			}
		}
		if topP.Type == gjson.Number && (topP.Float() < 0.95 || topP.Float() > 1) {
			if next, err := sjson.DeleteBytes(out, "top_p"); err == nil {
				out = next
			}
		}
	}
	// 4.5/4.6 models reject specifying both, even outside thinking mode.
	if temperature.Type == gjson.Number && topP.Type == gjson.Number &&
		(strings.Contains(model, "-4-5") || strings.Contains(model, "-4-6") || thinking == "enabled" || thinking == "adaptive") {
		if next, err := sjson.DeleteBytes(out, "top_p"); err == nil {
			out = next
		}
	}
	return out
}

// Match the version actually forwarded: OAuth mimicry does not forward the
// client version, Vertex uses its own protocol, and account overrides win.
func gatewayAnthropicAPIVersion(c *gin.Context, account *Account, forwardClientVersion bool) string {
	version := "2023-06-01"
	if account != nil && account.Type == AccountTypeServiceAccount {
		return version
	}
	if forwardClientVersion && c != nil && c.Request != nil {
		if value := getHeaderRaw(c.Request.Header, "anthropic-version"); value != "" {
			version = value
		}
	}
	if account != nil {
		if value, ok := account.HeaderOverrideValue("anthropic-version"); ok {
			version = value
		}
	}
	return version
}
