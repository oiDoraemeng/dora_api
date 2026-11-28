package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const upstreamRoutingCodeKey = "upstream_routing_error_code"

// Keep routing decisions possible after private provider messages are redacted.
// Only these fixed codes cross the public boundary, never arbitrary diagnostics.
func SetUpstreamRoutingErrorCode(c *gin.Context, status int, body []byte) {
	code := ""
	if isOpenAIContentPolicyRejection(status, body) {
		code = "content_policy_rejection"
	} else if status == http.StatusBadGateway {
		for _, path := range []string{"error.code", "response.error.code"} {
			if gjson.GetBytes(body, path).String() == "smart_route_stream_commit_failure" {
				code = "upstream_stream_incomplete"
			}
		}
	}
	if c != nil {
		c.Set(upstreamRoutingCodeKey, code)
	}
}

func UpstreamRoutingErrorCode(c *gin.Context) string {
	if c == nil {
		return ""
	}
	return c.GetString(upstreamRoutingCodeKey)
}
