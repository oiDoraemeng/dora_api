//go:build unit

package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type aggregateAuthGroupRepo struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func (r *aggregateAuthGroupRepo) GetByID(_ context.Context, id int64) (*service.Group, error) {
	if group := r.groups[id]; group != nil {
		return group, nil
	}
	return nil, service.ErrGroupNotFound
}

func TestAPIKeyAggregateAuthSelectsGroupBeforeDispatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	primary := int64(1)
	key := &service.APIKey{ID: 7, Key: "sk-aggregate", Status: service.StatusActive, GroupID: &primary, GroupIDs: []int64{1, 2, 3},
		Group: &service.Group{ID: 1, Platform: service.PlatformAnthropic, Status: service.StatusActive},
		User:  &service.User{ID: 10, Status: service.StatusActive}}
	groups := &aggregateAuthGroupRepo{groups: map[int64]*service.Group{
		2: {ID: 2, Platform: service.PlatformOpenAI, Status: service.StatusActive},
		3: {ID: 3, Platform: service.PlatformGemini, Status: service.StatusActive},
	}}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	svc := service.NewAPIKeyService(&stubApiKeyRepo{getByKey: func(context.Context, string) (*service.APIKey, error) { return key, nil }}, nil, groups, nil, nil, nil, cfg)
	for _, tc := range []struct {
		name, path, route, body, header string
		google                          bool
		status                          int
		groupID                         int64
	}{
		{name: "OpenAI model", path: "/v1/chat/completions", route: "/v1/chat/completions", body: `{"model":"gpt-5","messages":[]}`, status: 200, groupID: 2},
		{name: "explicit group", path: "/v1/chat/completions", route: "/v1/chat/completions", body: `{"model":"custom-model"}`, header: "2", status: 200, groupID: 2},
		{name: "unbound group", path: "/v1/chat/completions", route: "/v1/chat/completions", body: `{}`, header: "99", status: 403},
		{name: "invalid header", path: "/v1/chat/completions", route: "/v1/chat/completions", body: `{}`, header: "0", status: 400},
		{name: "Gemini native", path: "/v1beta/models/gemini-3-pro:generateContent", route: "/v1beta/models/:modelAction", body: `{"contents":[]}`, google: true, status: 200, groupID: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			if tc.google {
				router.Use(APIKeyAuthWithSubscriptionGoogle(svc, nil, cfg))
			} else {
				router.Use(gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)))
			}
			router.POST(tc.route, func(c *gin.Context) {
				resolved, ok := GetAPIKeyFromContext(c)
				require.True(t, ok)
				require.Equal(t, tc.groupID, *resolved.GroupID)
				body, err := io.ReadAll(c.Request.Body)
				require.NoError(t, err)
				require.Equal(t, tc.body, string(body), "routing must preserve the request body")
				c.Status(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer sk-aggregate")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(APIKeyGroupHeader, tc.header)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			require.Equal(t, tc.status, response.Code, response.Body.String())
			require.Equal(t, int64(1), *key.GroupID, "the shared key must retain its default group")
		})
	}
}
