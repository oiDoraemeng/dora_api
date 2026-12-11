package middleware

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func prepareSmartGroupRouting(c *gin.Context, svc *service.APIKeyService, key *service.APIKey, cfg *config.Config) bool {
	if !domain.IsSmartRoutingMode(key.GroupRouting.Mode) || service.GroupRoutingAttemptFromContext(c.Request.Context()) != nil || strings.TrimSpace(c.GetHeader(APIKeyGroupHeader)) != "" {
		return false
	}
	if c.Request.Method != http.MethodPost {
		return false
	}
	_, ok := groupModelAllowlistModelsFromBody(c)
	if !ok {
		return true
	}
	body := c.Request.Body.(interface{ Bytes() []byte }).Bytes()
	endpoint, ok := service.SmartRoutingEndpoint(c.Request, body)
	if !ok {
		return false
	}
	if cfg.RunMode != config.RunModeSimple {
		if key.IsExpired() || key.Status == service.StatusAPIKeyExpired {
			AbortWithError(c, 403, "API_KEY_EXPIRED", "API key has expired")
			return true
		}
		if key.IsQuotaExhausted() || key.Status == service.StatusAPIKeyQuotaExhausted {
			abortWithAPIKeyQuotaError(c)
			return true
		}
	}
	model := gjson.GetBytes(body, "model").String()
	if endpoint == "gemini" {
		model = groupModelAllowlistModelFromParams(c)
	}
	stream := gjson.GetBytes(body, "stream").Bool() || strings.HasSuffix(c.Request.URL.Path, ":streamGenerateContent")
	session := service.ExtractClientSessionID(c)
	if session == "" {
		session = gjson.GetBytes(body, "prompt_cache_key").String()
	}
	if session == "" {
		if u := service.ParseMetadataUserID(gjson.GetBytes(body, "metadata.user_id").String()); u != nil {
			session = u.SessionID
		}
	}
	if session == "" {
		session = service.GroupRoutingContentSessionSeed(body, endpoint, key.ID)
	}
	if session != "" {
		hash := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", key.ID, session)))
		session = fmt.Sprintf("%x", hash[:])
	}
	forcedPlatform, _ := GetForcePlatformFromContext(c)
	r := &service.GroupRoutingRequest{ForcePlatform: forcedPlatform, Key: key, Body: append([]byte(nil), body...), Model: model, Endpoint: endpoint, Stream: stream, Session: session, PricingAt: time.Now(), Options: service.ResolveGroupRoutingOptions(key.GroupRouting, model, stream)}
	ctx := context.WithValue(c.Request.Context(), ctxkey.UserID, key.User.ID)
	c.Request = c.Request.WithContext(service.WithGroupRoutingRequest(ctx, r))
	requestmodel.ResetRequestBody(c.Request, r.Body)
	c.Set(string(ContextKeyAPIKey), key)
	c.Set(string(ContextKeyUser), AuthSubject{UserID: key.User.ID, Concurrency: key.User.Concurrency})
	c.Set(string(ContextKeyUserRole), key.User.Role)
	_ = svc.TouchLastUsed(c.Request.Context(), key.ID)
	c.Next()
	return true
}

// Smart attempts run these same policies in their isolated adapter pipeline.
func DeferSmartGroupPolicy(fn gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if service.GroupRoutingRequestFromContext(c.Request.Context()) != nil && service.GroupRoutingAttemptFromContext(c.Request.Context()) == nil {
			c.Next()
			return
		}
		fn(c)
	}
}
