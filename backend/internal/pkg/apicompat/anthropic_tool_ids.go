package apicompat

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/tidwall/gjson"
)

// NormalizeAnthropicToolIDs makes reused call IDs unique by occurrence.
// Results follow their pending call in chronological order. Raw JSON fields
// preserve signed blocks, attachments and integer arguments exactly.
func NormalizeAnthropicToolIDs(body []byte) ([]byte, bool, error) {
	// Inspect only call IDs before decoding messages. Normal tool histories,
	// including large result/attachment payloads, need no decoded JSON copies.
	ids := gjson.GetBytes(body, `messages.#(role=="assistant")#.content.#(type=="tool_use")#.id`)
	seen := map[string]bool{}
	reused := false
	ids.ForEach(func(_, group gjson.Result) bool {
		group.ForEach(func(_, id gjson.Result) bool {
			if id.Type == gjson.String && id.Str != "" {
				if seen[id.Str] {
					reused = true
					return false
				}
				seen[id.Str] = true
			}
			return true
		})
		return !reused
	})
	if !reused {
		return body, false, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return body, false, err
	}
	var messages []AnthropicMessage
	if err := json.Unmarshal(root["messages"], &messages); err != nil {
		return body, false, err
	}
	messages, changed := normalizeAnthropicToolMessageIDs(messages)
	if !changed {
		return body, false, nil
	}
	// Rewrite only content, retaining additional message and root fields.
	var rawMessages []map[string]json.RawMessage
	if err := json.Unmarshal(root["messages"], &rawMessages); err != nil {
		return body, false, err
	}
	for i, message := range messages {
		rawMessages[i]["content"] = message.Content
	}
	root["messages"], _ = json.Marshal(rawMessages)
	out, err := json.Marshal(root)
	return out, err == nil, err
}

func normalizeAnthropicToolMessageIDs(messages []AnthropicMessage) ([]AnthropicMessage, bool) {
	used := map[string]bool{}
	reused := false
	for _, message := range messages {
		if message.Role != "assistant" {
			continue
		}
		for _, block := range parseContentBlocks(message.Content) {
			if block.Type == "tool_use" && block.ID != "" {
				reused = reused || used[block.ID]
				used[block.ID] = true
			}
		}
	}
	if !reused {
		return messages, false
	}
	out := append([]AnthropicMessage(nil), messages...)
	seen := map[string]int{}
	pending := map[string][]string{}
	changed := false
	for i, message := range messages {
		var blocks []map[string]json.RawMessage
		if json.Unmarshal(message.Content, &blocks) != nil {
			continue
		}
		messageChanged := false
		for _, block := range blocks {
			kind := rawString(block["type"])
			if message.Role == "assistant" && kind == "tool_use" {
				id := rawString(block["id"])
				if id != "" {
					seen[id]++
					next := id
					if seen[id] > 1 {
						for salt := seen[id]; ; salt++ {
							hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", id, i, salt)))
							next = fmt.Sprintf("toolu_dora_%x", hash[:12])
							if !used[next] {
								break
							}
						}
						used[next] = true
						block["id"], _ = json.Marshal(next)
						messageChanged = true
					}
					pending[id] = append(pending[id], next)
				}
			} else if message.Role == "user" && kind == "tool_result" {
				id := rawString(block["tool_use_id"])
				if queue := pending[id]; len(queue) > 0 {
					if queue[0] != id {
						block["tool_use_id"], _ = json.Marshal(queue[0])
						messageChanged = true
					}
					pending[id] = queue[1:]
				}
			}
		}
		if messageChanged {
			out[i].Content, _ = json.Marshal(blocks)
			changed = true
		}
	}
	return out, changed
}
