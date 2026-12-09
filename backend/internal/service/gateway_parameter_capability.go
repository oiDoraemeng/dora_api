package service

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const upstreamParameterCapabilityReason = GatewayFailureReason("upstream_parameter_capability")

// An explicit unsupported feature is account capability, not a reason to
// discard the client's constraint. Generic invalid-request/schema errors do
// not match. The handler's existing account-attempt budget bounds failover.
func isUpstreamParameterCapabilityError(status int, body []byte) bool {
	if status != http.StatusBadRequest || !gjson.ValidBytes(body) {
		return false
	}
	message := strings.ToLower(strings.TrimSpace(extractUpstreamErrorMessage(body)))
	param := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "error.param").String()))
	code := strings.ToLower(strings.TrimSpace(extractUpstreamErrorCode(body)))
	if message == "unsupported parameter: max_tool_calls" ||
		param == "max_tool_calls" && (code == "unsupported_parameter" || code == "unknown_parameter") {
		return true
	}
	return strings.HasPrefix(message, "tools.") &&
		(strings.Contains(message, "input_schema does not support oneof, allof, or anyof at the top level") ||
			strings.Contains(message, "for 'array' type, property 'maxitems' is not supported"))
}

func newParameterCapabilityFailover(status int, headers http.Header, body []byte) *UpstreamFailoverError {
	return &UpstreamFailoverError{StatusCode: status, ResponseHeaders: headers.Clone(), ResponseBody: body,
		Scope: GatewayFailureScopeAccount, Reason: upstreamParameterCapabilityReason, NextAccountAction: NextAccountRetry,
		ClientStatusCode: http.StatusBadRequest, ClientMessage: sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(body))}
}

func (s *GatewayService) parameterCapabilityHTTPFailover(c *gin.Context, account *Account, resp *http.Response) *UpstreamFailoverError {
	if s == nil || s.accountRepo == nil || account == nil || account.Type != AccountTypeAPIKey || resp.StatusCode != http.StatusBadRequest {
		return nil
	}
	body, err := s.readUpstreamErrorBody(resp)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	captureGatewayValidationFailure(c, account, resp, body)
	if err != nil || !isUpstreamParameterCapabilityError(resp.StatusCode, body) {
		return nil
	}
	message := sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(body))
	setOpsUpstreamError(c, resp.StatusCode, message, "")
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{AccountID: account.ID, AccountName: account.Name, Platform: account.Platform,
		UpstreamStatusCode: resp.StatusCode, UpstreamRequestID: resp.Header.Get("x-request-id"), Kind: "failover", Message: message})
	return newParameterCapabilityFailover(resp.StatusCode, resp.Header, body)
}
