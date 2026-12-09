package handler

import (
	"net/http"
	"sort"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// aggregateKeyModels exposes the union of authorized group catalogues. Filtering
// happens per group, before deduplication, so one group's whitelist cannot grant
// access to a model that is available only in a different, restricted group.
func (h *GatewayHandler) aggregateKeyModels(c *gin.Context, key *service.APIKey) {
	groups, err := h.apiKeyService.AvailableAPIKeyGroups(c.Request.Context(), key)
	if err != nil {
		writeOpenAIModelsError(c, http.StatusInternalServerError, "api_error", "Failed to load aggregate model catalogue")
		return
	}
	seen := map[string]struct{}{}
	for _, group := range groups {
		id := group.ID
		var models []string
		if group.Platform == service.PlatformComposite {
			models = h.compositeAvailableModels(c.Request.Context(), &id, "", true)
		} else {
			models = h.gatewayService.GetAvailableModels(c.Request.Context(), &id, group.Platform)
		}
		if len(models) == 0 && !(group.Platform == service.PlatformOpenAI && models != nil) {
			models = defaultModelIDsForPlatform(group.Platform)
		}
		if group.Platform == service.PlatformAnthropic {
			models = h.gatewayService.ExpandAnthropicLongContextModels(c.Request.Context(), group, models)
		}
		models = group.ModelAllowlist.FilterForListing(models)
		for _, model := range models {
			seen[model] = struct{}{}
		}
	}
	models := make([]string, 0, len(seen))
	for model := range seen {
		models = append(models, model)
	}
	sort.Strings(models)
	writeModelsList(c, service.PlatformComposite, models)
}
