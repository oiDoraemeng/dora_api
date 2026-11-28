package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewayMediaCompatibilityWire(t *testing.T) {
	for _, responses := range []bool{false, true} {
		t.Run(map[bool]string{true: "responses", false: "chat"}[responses], func(t *testing.T) {
			parts := `[{"type":"image_url","image_url":{"url":"data:image/png;base64,data:image/png;base64,aGVsbG8="}},{"type":"file","file":{"filename":"a.pdf","file_data":"JVBERi0xLjQK"}},{"type":"text","text":"data:image/png;base64,data:image/png;base64,KEEP"}]`
			path := "messages"
			if responses {
				path = "input"
				parts = strings.ReplaceAll(parts, `"type":"image_url","image_url":{"url":`, `"type":"input_image","image_url":`)
				parts = strings.ReplaceAll(parts, `aGVsbG8="}}`, `aGVsbG8="}`)
				parts = strings.ReplaceAll(parts, `"type":"file","file":{`, `"type":"input_file",`)
				parts = strings.ReplaceAll(parts, `JVBERi0xLjQK"}}`, `JVBERi0xLjQK"}`)
			}
			body := []byte(`{"model":"gpt-5","stream":false,"nonce":9007199254740993,"` + path + `":[{"role":"user","content":` + parts + `}]}`)
			require.True(t, gjson.ValidBytes(body))
			original := string(body)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			account := &Account{ID: 1, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"base_url": "https://example.com", "api_key": "test"}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			var sent []byte
			if responses {
				req, err := svc.buildUpstreamRequest(context.Background(), c, account, body, "test", false, "", false)
				require.NoError(t, err)
				sent, err = io.ReadAll(req.Body)
				require.NoError(t, err)
			} else {
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}}
				svc.httpUpstream = upstream
				resp, err := svc.sendCCUpstreamRequest(context.Background(), c, account, "https://example.com/v1/chat/completions", body, false, "test", "", "")
				require.NoError(t, err)
				defer resp.Body.Close()
				sent = upstream.lastBody
			}
			imagePath, filePath := ".image_url.url", ".file.file_data"
			if responses {
				imagePath, filePath = ".image_url", ".file_data"
			}
			require.Equal(t, "data:image/png;base64,aGVsbG8=", gjson.GetBytes(sent, path+".0.content.0"+imagePath).String())
			require.Equal(t, "data:application/pdf;base64,JVBERi0xLjQK", gjson.GetBytes(sent, path+".0.content.1"+filePath).String())
			require.Equal(t, "data:image/png;base64,data:image/png;base64,KEEP", gjson.GetBytes(sent, path+".0.content.2.text").String())
			require.Equal(t, "9007199254740993", gjson.GetBytes(sent, "nonce").Raw)
			require.Equal(t, original, string(body))
			again, err := normalizeGatewayMediaCompatibility(sent, responses)
			require.NoError(t, err)
			require.Equal(t, string(sent), string(again))
		})
	}
}

func TestGatewayMediaCompatibilityPreservesToolResults(t *testing.T) {
	body := []byte(`{"input":[{"type":"function_call_output","output":[{"type":"input_file","file_data":"JVBERi0xLjQK"}],"encrypted_content":"opaque"},{"type":"message","content":[{"type":"input_image","image_url":"https://example.com/a.png"},{"type":"input_file","file_id":"file-123"}]}]}`)
	out, err := normalizeGatewayMediaCompatibility(body, true)
	require.NoError(t, err)
	require.Equal(t, string(body), string(out))
}
