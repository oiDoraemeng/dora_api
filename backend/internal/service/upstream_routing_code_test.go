package service

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUpstreamRoutingErrorCodeIsBoundedAndRequestScoped(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body, want string
	}{
		{"moderation", 403, `{"error":{"code":"content_policy_violation","message":"private"}}`, "content_policy_rejection"},
		{"moderation message", 403, `{"error":{"message":"内容审计命中风险规则，请调整输入后重试"}}`, "content_policy_rejection"},
		{"stream failure", 502, `{"error":{"code":"smart_route_stream_commit_failure"}}`, "upstream_stream_incomplete"},
		{"nested stream failure", 502, `{"response":{"error":{"code":"smart_route_stream_commit_failure"}}}`, "upstream_stream_incomplete"},
		{"credential", 403, `{"error":{"code":"invalid_api_key","message":"content policy violation"}}`, ""},
		{"unknown", 403, `{"error":{"message":"private"}}`, ""},
		{"success", 200, `{"error":{"code":"content_policy_violation"}}`, ""},
		{"503 unchanged", 503, `{"error":{"code":"smart_route_stream_commit_failure"}}`, ""},
		{"429 unchanged", 429, `{"error":{"code":"smart_route_stream_commit_failure"}}`, ""},
		{"prompt echo", 502, `{"error":{"message":"bad gateway"},"request":{"code":"smart_route_stream_commit_failure"}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set(upstreamRoutingCodeKey, "stale")
			SetUpstreamRoutingErrorCode(c, tc.status, []byte(tc.body))
			if got := UpstreamRoutingErrorCode(c); got != tc.want {
				t.Fatalf("got=%q want=%q", got, tc.want)
			}
		})
	}
}
