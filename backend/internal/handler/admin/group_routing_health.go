package admin

import (
	"net/http"
	"sort"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *GroupHandler) SetRoutingHealth(tracker *service.GroupRoutingHealthTracker) {
	h.routingHealth = tracker
}

func (h *GroupHandler) GetRoutingHealth(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid group ID")
		return
	}
	if h.routingHealth == nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	keys, err := h.routingHealth.List(c.Request.Context(), id)
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "Routing health is temporarily unavailable")
		return
	}
	rows := make([]service.GroupHealthSnapshot, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, h.routingHealth.Snapshot(c.Request.Context(), key, service.ResolveGroupRoutingOptions(service.APIKeyGroupRouting{}, key.Model, key.Stream)))
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Model != rows[j].Model {
			return rows[i].Model < rows[j].Model
		}
		if rows[i].Endpoint != rows[j].Endpoint {
			return rows[i].Endpoint < rows[j].Endpoint
		}
		return !rows[i].Stream && rows[j].Stream
	})
	response.Success(c, rows)
}

func (h *GroupHandler) ResetRoutingHealth(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid group ID")
		return
	}
	if h.routingHealth == nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Model    string `json:"model" binding:"required,max=200"`
		Endpoint string `json:"endpoint" binding:"required,oneof=messages responses chat_completions gemini"`
		Stream   bool   `json:"stream"`
	}
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid health dimension")
		return
	}
	err = h.routingHealth.Reset(c.Request.Context(), service.GroupHealthKey{GroupID: id, Model: req.Model, Endpoint: req.Endpoint, Stream: req.Stream})
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "Unable to reset routing health")
		return
	}
	middleware.SetAuditAction(c, "groups.routing_health.reset")
	response.Success(c, gin.H{"reset": true})
}
