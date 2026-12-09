package clienterror

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestRoutingCodeSurvivesPrivateMessageRewrite(t *testing.T) {
	for _, tc := range []struct{ body, path string }{
		{`{"error":{"type":"invalid_request_error","message":"private"}}`, "error"},
		{`{"type":"response.failed","response":{"error":{"message":"private"}}}`, "response.error"},
	} {
		got := RewriteWithCode([]byte(tc.body), "upstream_stream_incomplete")
		if gjson.GetBytes(got, tc.path+".code").String() != "upstream_stream_incomplete" || bytes.Contains(got, []byte("private")) {
			t.Fatalf("got=%s", got)
		}
		event := RewriteSSEWithCode([]byte("event: error\ndata: "+tc.body+"\n\n"), "content_policy_rejection")
		if !bytes.Contains(event, []byte(`"code":"content_policy_rejection"`)) || bytes.Contains(event, []byte("private")) {
			t.Fatalf("event=%s", event)
		}
	}
	for _, code := range []string{"private-provider-error", ""} {
		got := RewriteWithCode([]byte(`{"error":{"message":"private"}}`), code)
		if gjson.GetBytes(got, "error.code").Exists() {
			t.Fatal("non-allowlisted code escaped")
		}
	}
	got := RewriteWithCode([]byte(`{"error":{"code":"context_length_exceeded","message":"private"}}`), "upstream_stream_incomplete")
	if gjson.GetBytes(got, "error.code").String() != "context_length_exceeded" {
		t.Fatal("existing code overwritten")
	}
	success := `{"content":[{"type":"text","text":"private"}]}`
	if string(RewriteWithCode([]byte(success), "content_policy_rejection")) != success {
		t.Fatal("successful response changed")
	}
	if !strings.Contains(string(got), Message) {
		t.Fatal("message rewrite missing")
	}
}
