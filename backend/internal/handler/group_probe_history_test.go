package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type probePageTestStore struct {
	probeTestStore
	query service.GroupProbeHistoryQuery
	calls int
}

func (s *probePageTestStore) SavePrivateResult(context.Context, int64, int64, string, *service.GroupProbeResult) error {
	return nil
}
func (s *probePageTestStore) HistoryPage(_ context.Context, q service.GroupProbeHistoryQuery) (service.GroupProbeHistoryPage, error) {
	s.calls++
	s.query = q
	return service.GroupProbeHistoryPage{Items: []service.GroupProbeResult{}}, nil
}
func TestProbeHistoryPageOwnerAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &probePageTestStore{}
	group := int64(12)
	h := &GroupProbeHandler{repo: store, keys: &probeTestKeys{key: &service.APIKey{ID: 91, UserID: 1, Status: "active", GroupID: &group}, allowed: map[int64]bool{1: true, 2: true}}}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		user := int64(1)
		if c.GetHeader("X-Test-User") == "2" {
			user = 2
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: user})
	})
	router.GET("/history", h.History)
	path := "/history?group_id=12&page_size=12&question_id=reasoning-all&key_id=91"
	require.Equal(t, http.StatusOK, probeTestRequest(router, 1, "GET", path, "").Code)
	require.Equal(t, int64(1), store.query.UserID)
	require.Equal(t, int64(91), store.query.KeyID)
	require.Equal(t, 12, store.query.Limit)
	calls := store.calls
	require.Equal(t, http.StatusNotFound, probeTestRequest(router, 2, "GET", path, "").Code)
	require.Equal(t, calls, store.calls)
	for _, path := range []string{"/history?group_id=12&page_size=13&question_id=candy-shapes-v1", "/history?group_id=12&page_size=12&question_id=reasoning-all", "/history?group_id=12&page_size=12&question_id=candy-shapes-v1&cursor=bad"} {
		require.Equal(t, http.StatusBadRequest, probeTestRequest(router, 1, "GET", path, "").Code)
	}
	require.Equal(t, http.StatusOK, probeTestRequest(router, 2, "GET", "/history?group_id=12&page_size=12&question_id=candy-shapes-v1", "").Code)
	require.Zero(t, store.query.UserID)
}
func TestProbeFinalLineOutputContract(t *testing.T) {
	for _, question := range service.GroupProbeQuestions() {
		if question.Mode == "pelican" {
			continue
		}
		require.Contains(t, question.Prompt, "请先给出解题说明。")
		require.Contains(t, question.Prompt, "最后单独一行只输出最终答案")
		require.Contains(t, question.Prompt, "不要输出单位、LaTeX、Markdown、标签或其他文字。")
		require.NotContains(t, question.Prompt, "不要输出单位、计算过程、解释")
		require.Contains(t, question.Prompt, "整数/整数")
		require.NotContains(t, question.Prompt, "最终答案: ")
	}
}
