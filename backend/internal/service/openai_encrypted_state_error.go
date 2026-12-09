package service

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// An invalid continuation cannot be repaired by rotating credentials. Some
// intermediaries wrap this deterministic error in HTTP 502 and/or SSE framing.
func openAIEncryptedStateErrorBody(status int, body []byte) ([]byte, bool) {
	switch status {
	case http.StatusBadRequest, http.StatusBadGateway, http.StatusOK:
		// HTTP 200 is used when the caller already extracted a terminal SSE event.
	default:
		return nil, false
	}
	payload := body
	if !gjson.ValidBytes(payload) {
		kind, terminal, ok := extractOpenAISSETerminalEvent(string(body))
		if !ok || (kind != "error" && kind != "response.failed") {
			return nil, false
		}
		payload = terminal
	}
	payload = openAIStreamFailedEventPassthroughBody(payload, "")
	if !strings.EqualFold(extractUpstreamErrorCode(payload), "invalid_encrypted_content") {
		return nil, false
	}
	return payload, true
}

func writeOpenAIEncryptedStateError(c *gin.Context, account *Account, status int, headers http.Header, body []byte, writeError compatErrorWriter, passthrough ...bool) (error, bool) {
	payload, ok := openAIEncryptedStateErrorBody(status, body)
	if !ok {
		return nil, false
	}
	message := sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(payload))
	isPassthrough := len(passthrough) > 0 && passthrough[0]
	if isPassthrough {
		message = sanitizeOpenAIPassthroughClientErrorText(account, message)
	}
	if message == "" {
		message = "Encrypted continuation could not be verified. Restart the conversation with the original tool results."
	}
	detail := truncateString(string(payload), 2048)
	setOpsUpstreamError(c, status, message, detail)
	ev := OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		UpstreamStatusCode: status, UpstreamRequestID: headers.Get("x-request-id"),
		Kind: "http_error", Reason: "invalid_encrypted_content", Message: message, Detail: detail,
	}
	if isPassthrough {
		ev.Passthrough = true
		writeOpenAIPassthroughErrorHeaders(c.Writer.Header(), headers)
	}
	if account != nil {
		ev.Platform, ev.AccountID, ev.AccountName = account.Platform, account.ID, account.Name
	}
	appendOpsUpstreamError(c, ev)
	streamCommitted := StopOpenAICompactSSEKeepaliveCommitted(c) || c.Writer.Written()
	MarkResponseCommitted(c)
	if streamCommitted {
		writeOpenAICompactSSEFailureMessage(c, http.StatusBadRequest, "invalid_encrypted_content", message)
	} else if isPassthrough {
		writeOpenAIPassthroughStructuredErrorEnvelope(
			c, http.StatusBadRequest, headers, payload, account,
			openAIUpstreamClientErrorFallbackType, message, "Encrypted continuation could not be verified. Restart the conversation with the original tool results.",
		)
	} else if writeError != nil {
		writeError(c, http.StatusBadRequest, "invalid_request_error", message)
	} else {
		writeOpenAIUpstreamClientError(c, http.StatusBadRequest, payload, message)
	}
	return fmt.Errorf("invalid encrypted continuation: %s", message), true
}
