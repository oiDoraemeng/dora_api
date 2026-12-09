package repository

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/inputusage"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestHTTPUpstreamInputUsageBeforeParsers(t *testing.T) {
	const requestBody = `{"model":"claude-sonnet-5-5","messages":[{"role":"user","content":"hello"}]}`
	for _, stream := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("stream=%v/enabled=%v", stream, enabled), func(t *testing.T) {
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					require.Equal(t, requestBody, string(body))
					if stream {
						w.Header().Set("Content-Type", "text/event-stream")
						fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":47,\"cache_read_input_tokens\":1246381,\"cache_creation_input_tokens\":401715,\"output_tokens\":0}}}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":4972}}\n\n")
					} else {
						w.Header().Set("Content-Type", "application/json")
						w.Header().Set("Content-Encoding", "gzip")
						writer := gzip.NewWriter(w)
						_, err := io.WriteString(writer, `{"content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":47,"cache_read_input_tokens":1246381,"cache_creation_input_tokens":401715,"output_tokens":4972}}`)
						require.NoError(t, err)
						require.NoError(t, writer.Close())
					}
				}))
				defer upstream.Close()
				ctx := t.Context()
				if enabled {
					ctx = inputusage.WithRequest(ctx, 9, 100, []byte(requestBody))
				}
				// Production forwarding detaches cancellation but must retain policy.
				ctx = pkghttputil.DetachUpstreamContext(ctx)
				request, err := http.NewRequestWithContext(ctx, http.MethodPost, upstream.URL+"/v1/messages", strings.NewReader(requestBody))
				require.NoError(t, err)
				response, err := NewHTTPUpstream(nil).Do(request, "", 42, 1)
				require.NoError(t, err)
				raw, err := io.ReadAll(response.Body)
				require.NoError(t, err)
				require.NoError(t, response.Body.Close())
				require.Empty(t, response.Header.Get("X-Dora-Usage-Policy"))
				total := int64(0)
				if stream {
					for _, line := range strings.Split(string(raw), "\n") {
						if strings.HasPrefix(line, "data: ") {
							event := gjson.Parse(strings.TrimPrefix(line, "data: "))
							path := "usage"
							if event.Get("type").Str == "message_start" {
								path = "message.usage"
							}
							if event.Get(path + ".input_tokens").Exists() {
								total = event.Get(path+".input_tokens").Int() + event.Get(path+".cache_read_input_tokens").Int() + event.Get(path+".cache_creation_input_tokens").Int()
							}
						}
					}
					require.Contains(t, string(raw), `"output_tokens":4972`)
				} else {
					total = gjson.GetBytes(raw, "usage.input_tokens").Int() + gjson.GetBytes(raw, "usage.cache_read_input_tokens").Int() + gjson.GetBytes(raw, "usage.cache_creation_input_tokens").Int()
					require.EqualValues(t, 4972, gjson.GetBytes(raw, "usage.output_tokens").Int())
					require.Equal(t, "ok", gjson.GetBytes(raw, "content.0.text").String())
				}
				if enabled {
					require.Less(t, total, int64(1000))
				} else {
					require.EqualValues(t, 1648143, total)
				}
			})
		}
	}
}
