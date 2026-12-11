package middleware

import (
	"net/http"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const APIKeyGroupHeader = "X-Sub2API-Group-ID"

// resolveAPIKeyRequestGroup runs before subscription checks so every subsequent
// policy, account selection and usage charge uses the same selected group.
func resolveAPIKeyRequestGroup(c *gin.Context, svc *service.APIKeyService, key *service.APIKey) (*service.APIKey, bool) {
	requested := strings.TrimSpace(c.GetHeader(APIKeyGroupHeader))
	var requestedID int64
	if requested != "" {
		var err error
		requestedID, err = strconv.ParseInt(requested, 10, 64)
		if err != nil || requestedID <= 0 {
			groupModelAllowlistErrorWriter(c)(c, http.StatusBadRequest, "Invalid X-Sub2API-Group-ID header")
			c.Abort()
			return nil, false
		}
	}
	if len(key.BoundGroupIDs()) < 2 && requestedID == 0 {
		checked, err := svc.PrepareRoutingAttempt(c.Request.Context(), key)
		if err != nil {
			groupModelAllowlistErrorWriter(c)(c, http.StatusForbidden, "Group exceeds the configured rate limit")
			c.Abort()
			return nil, false
		}
		return checked, true
	}
	models := []string{}
	if model := groupModelAllowlistModelFromParams(c); model != "" {
		models = append(models, model)
	} else if c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut || c.Request.Method == http.MethodPatch {
		var ok bool
		models, ok = groupModelAllowlistModelsFromBody(c)
		if !ok {
			return nil, false
		}
	}
	if len(models) == 0 && c.Query("model") != "" {
		models = append(models, c.Query("model"))
	}
	platform, _ := GetForcePlatformFromContext(c)
	path := c.Request.URL.Path
	if platform == "" && strings.Contains(path, "/v1beta") {
		platform = service.PlatformGemini
	}
	if len(models) == 0 && platform == "" && requestedID == 0 && !strings.HasSuffix(path, "/models") {
		// Introspection and polling retain the default group. A WebSocket client
		// can select a binding explicitly, before its model arrives in a frame.
		checked, err := svc.PrepareRoutingAttempt(c.Request.Context(), key)
		if err != nil {
			groupModelAllowlistErrorWriter(c)(c, http.StatusForbidden, "Group exceeds the configured rate limit")
			c.Abort()
			return nil, false
		}
		return checked, true
	}
	resolved, err := svc.ResolveAPIKeyGroup(c.Request.Context(), key, requestedID, models, platform)
	if err != nil {
		groupModelAllowlistErrorWriter(c)(c, infraerrors.Code(err), infraerrors.Message(err))
		c.Abort()
		return nil, false
	}
	SetOpsFallbackAPIKey(c, resolved)
	resolved, err = svc.PrepareRoutingAttempt(c.Request.Context(), resolved)
	if err != nil {
		groupModelAllowlistErrorWriter(c)(c, http.StatusForbidden, "Group exceeds the configured rate limit or is unavailable")
		c.Abort()
		return nil, false
	}
	if requestedID != 0 && service.IsSmartAPIKeyRouting(resolved) && resolved.Group != nil {
		copyKey, group := *resolved, *resolved.Group
		group.FallbackGroupID, group.FallbackGroupIDOnInvalidRequest = nil, nil
		copyKey.Group = &group
		resolved = &copyKey
	}
	return resolved, true
}
