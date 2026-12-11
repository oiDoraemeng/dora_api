package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func groupRoutingTraceForLog(c *gin.Context) *service.GroupRoutingTrace {
	if value, ok := c.Get("group_routing_trace"); ok {
		if t, ok := value.(*service.GroupRoutingTrace); ok {
			return t
		}
	}
	return service.RoutingTraceFromContext(c.Request.Context())
}
