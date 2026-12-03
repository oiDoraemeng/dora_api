package service

import (
	"bytes"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
)

func normalizeAnthropicToolIDs(account *Account, body []byte) []byte {
	if account == nil || account.Platform != PlatformAnthropic || account.Type != AccountTypeAPIKey {
		return body
	}
	if !bytes.Contains(body, []byte(`"tool_use"`)) {
		return body
	}
	if out, changed, err := apicompat.NormalizeAnthropicToolIDs(body); err == nil && changed {
		return out
	}
	return body
}
