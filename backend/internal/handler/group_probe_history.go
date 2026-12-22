package handler

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *GroupProbeHandler) historyPage(c *gin.Context) {
	groupID, e1 := strconv.ParseInt(c.Query("group_id"), 10, 64)
	limit, e2 := strconv.Atoi(c.Query("page_size"))
	model := strings.TrimSpace(c.Query("model"))
	questionID := c.Query("question_id")
	cursor := c.Query("cursor")
	if e1 != nil || e2 != nil || groupID <= 0 || limit < 1 || limit > 12 || len(model) > 200 || len(cursor) > 160 {
		response.BadRequest(c, "Invalid history page")
		return
	}
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		parts := strings.Split(string(raw), "|")
		if err != nil || len(parts) != 2 {
			response.BadRequest(c, "Invalid history cursor")
			return
		}
		if _, err := time.Parse(time.RFC3339Nano, parts[0]); err != nil {
			response.BadRequest(c, "Invalid history cursor")
			return
		}
		if id, err := strconv.ParseInt(parts[1], 10, 64); err != nil || id <= 0 {
			response.BadRequest(c, "Invalid history cursor")
			return
		}
	}
	if !h.allowedGroup(c, groupID) {
		return
	}
	question, valid := service.GroupProbeQuestionByID(questionID)
	private := questionID == "reasoning-all" || (valid && question.Mode == "reasoning")
	if !valid && !private {
		response.BadRequest(c, "Invalid question")
		return
	}
	query := service.GroupProbeHistoryQuery{GroupID: groupID, Model: model, QuestionID: questionID, Cursor: cursor, Limit: limit}
	if private {
		keyID, err := strconv.ParseInt(c.Query("key_id"), 10, 64)
		if err != nil || keyID <= 0 {
			response.BadRequest(c, "Private history requires a key")
			return
		}
		subject, _ := middleware.GetAuthSubjectFromContext(c)
		key, err := h.keys.GetByID(c.Request.Context(), keyID)
		if err != nil || key == nil || key.UserID != subject.UserID {
			response.NotFound(c, "API key not found")
			return
		}
		query.UserID = subject.UserID
		query.KeyID = keyID
	}
	store, ok := h.repo.(service.GroupProbeHistoryRepository)
	if !ok {
		response.InternalError(c, "History pagination is unavailable")
		return
	}
	page, err := store.HistoryPage(c.Request.Context(), query)
	if err != nil {
		response.InternalError(c, "Could not load test history")
		return
	}
	response.Success(c, page)
}
