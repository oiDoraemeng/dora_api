// Package inputusage bounds reported input usage for explicitly enabled API keys.
// Estimates are local empirical ranges, never proof of upstream prompt injection.
package inputusage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

const maxProtocolResponseBytes = 64 << 20

type policyContextKey struct{}
type requestPolicy struct {
	keyID     int64
	allowance int
	features  correctionInputFeatures
}

type inputUsagePolicy struct {
	Estimate, Min, Max, Limit int64
	AllowancePercent          int
	Method, Model             string
	Features                  correctionInputFeatures
}

// WithRequest uses the original visible client input, before gateway prompts or
// protocol conversion. Callers must invoke it only after authenticating the key.
func WithRequest(ctx context.Context, keyID int64, allowance int, body []byte) context.Context {
	if allowance < 0 || allowance > 10000 {
		return ctx
	}
	var input map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if decoder.Decode(&input) != nil {
		return ctx
	}
	features, known := correctionFeatures(input)
	if !known {
		return ctx
	}
	return context.WithValue(ctx, policyContextKey{}, &requestPolicy{keyID: keyID, allowance: allowance, features: features})
}

func allowanceLimit(maximum int64, percent int) int64 {
	if maximum <= 0 || percent < 0 || percent > 10000 {
		return 0
	}
	// ceil(maximum * (100+percent) / 100), without float rounding/overflow.
	factor := int64(100 + percent)
	whole, remainder := maximum/100, maximum%100
	if whole > (math.MaxInt64-((remainder*factor+99)/100))/factor {
		return math.MaxInt64
	}
	return whole*factor + (remainder*factor+99)/100
}

func upstreamPath(u *url.URL) string {
	path := strings.TrimRight(u.Path, "/")
	switch {
	case strings.HasSuffix(path, "/messages"):
		return "/v1/messages"
	case strings.HasSuffix(path, "/chat/completions"):
		return "/v1/chat/completions"
	case strings.HasSuffix(path, "/responses"):
		return "/v1/responses"
	case strings.Contains(path, "/models/") && (strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent")):
		return "/gemini"
	default:
		return ""
	}
}

func upstreamModel(req *http.Request, path string) string {
	if path == "/gemini" {
		model := req.URL.Path[strings.LastIndex(req.URL.Path, "/models/")+len("/models/"):]
		return strings.SplitN(model, ":", 2)[0]
	}
	// Model fields are normally near the beginning. Bound this additional work;
	// if unavailable, use the wide byte range instead of guessing a tokenizer.
	if req.GetBody == nil {
		return ""
	}
	body, err := req.GetBody()
	if err != nil {
		return ""
	}
	defer body.Close()
	prefix, err := io.ReadAll(io.LimitReader(body, 64<<10))
	if err != nil {
		return ""
	}
	return gjson.GetBytes(prefix, "model").String()
}

// CorrectResponse runs before gateway parsers, so client usage, local usage
// records and local billing all use the same corrected snapshot. Each attempt
// owns its own streaming snapshot; request feature/tokenizer caches are reusable.
func CorrectResponse(req *http.Request, response *http.Response) error {
	if req == nil || req.URL == nil || req.Method != http.MethodPost || response == nil || response.Body == nil || response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil
	}
	policy, _ := req.Context().Value(policyContextKey{}).(*requestPolicy)
	if policy == nil {
		return nil
	}
	path := upstreamPath(req.URL)
	if path == "" {
		return nil
	}
	model := upstreamModel(req, path)
	estimate := policy.features.tokenRange(model)
	p := inputUsagePolicy{Estimate: estimate.Max, Min: estimate.Min, Max: estimate.Max, Limit: allowanceLimit(estimate.Max, policy.allowance), AllowancePercent: policy.allowance, Method: estimate.Method, Model: model, Features: policy.features}
	return correctResponseUsage(response, p, path, strconv.FormatInt(policy.keyID, 10))
}

func isEventStream(header http.Header) bool {
	return strings.Contains(strings.ToLower(header.Get("Content-Type")), "text/event-stream")
}
