//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type aggregateKeyGroupRepo struct {
	GroupRepository
	groups map[int64]*Group
}

func (r *aggregateKeyGroupRepo) GetByID(_ context.Context, id int64) (*Group, error) {
	if group := r.groups[id]; group != nil {
		return group, nil
	}
	return nil, ErrGroupNotFound
}

func TestAPIKeyAggregateRouting(t *testing.T) {
	primary := int64(1)
	claude := &Group{ID: 1, Status: StatusActive, Platform: PlatformAnthropic}
	openai := &Group{ID: 2, Status: StatusActive, Platform: PlatformOpenAI}
	alias := &Group{ID: 3, Status: StatusActive, Platform: PlatformOpenAI,
		ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"custom-model"}}}
	revoked := &Group{ID: 4, Status: StatusActive, Platform: PlatformOpenAI, IsExclusive: true}
	disabled := &Group{ID: 5, Status: "inactive", Platform: PlatformOpenAI}
	svc := &APIKeyService{groupRepo: &aggregateKeyGroupRepo{groups: map[int64]*Group{2: openai, 3: alias, 4: revoked, 5: disabled}}}
	key := &APIKey{GroupID: &primary, GroupIDs: []int64{1, 2, 3, 4, 5, 6}, Group: claude,
		User: &User{ID: 10, UserGroupRPMOverrideGroupID: 1, UserGroupRPMOverride: new(int)}}

	t.Run("routes by model provider and preserves cached key", func(t *testing.T) {
		resolved, err := svc.ResolveAPIKeyGroup(context.Background(), key, 0, []string{"gpt-5"}, "")
		require.NoError(t, err)
		require.Equal(t, int64(2), *resolved.GroupID)
		require.Same(t, openai, resolved.Group)
		require.Nil(t, resolved.User.UserGroupRPMOverride)
		require.Equal(t, int64(0), resolved.User.UserGroupRPMOverrideGroupID)
		require.Equal(t, int64(1), *key.GroupID)
		require.NotNil(t, key.User.UserGroupRPMOverride)
	})
	t.Run("uses allowlist for model aliases", func(t *testing.T) {
		resolved, err := svc.ResolveAPIKeyGroup(context.Background(), key, 0, []string{"custom-model"}, "")
		require.NoError(t, err)
		require.Equal(t, int64(3), *resolved.GroupID)
	})
	t.Run("supports explicit bound group", func(t *testing.T) {
		resolved, err := svc.ResolveAPIKeyGroup(context.Background(), key, 2, []string{"custom-model"}, "")
		require.NoError(t, err)
		require.Equal(t, int64(2), *resolved.GroupID)
	})
	t.Run("rejects unbound revoked disabled and deleted groups", func(t *testing.T) {
		for _, id := range []int64{4, 5, 6, 99} {
			_, err := svc.ResolveAPIKeyGroup(context.Background(), key, id, nil, "")
			require.Error(t, err, "group %d", id)
		}
	})
	t.Run("respects endpoint platform", func(t *testing.T) {
		_, err := svc.ResolveAPIKeyGroup(context.Background(), key, 0, []string{"gemini-3-pro"}, PlatformGemini)
		require.Error(t, err)
	})
}

func TestAPIKeyAggregateBindingsAndCache(t *testing.T) {
	legacy := int64(9)
	ids, primary, err := normalizeAPIKeyGroupIDs([]int64{3, 2, 3, 1}, &legacy)
	require.NoError(t, err)
	require.Equal(t, []int64{3, 2, 1}, ids)
	require.Equal(t, int64(3), *primary)
	ids, primary, err = normalizeAPIKeyGroupIDs(nil, &legacy)
	require.NoError(t, err)
	require.Equal(t, []int64{9}, ids)
	require.Equal(t, legacy, *primary)
	_, _, err = normalizeAPIKeyGroupIDs([]int64{1, -2}, nil)
	require.Error(t, err)

	svc := &APIKeyService{}
	key := &APIKey{ID: 7, GroupID: &legacy, GroupIDs: []int64{9, 12}, User: &User{ID: 1}}
	snapshot := svc.snapshotFromAPIKey(context.Background(), key)
	require.NotNil(t, snapshot)
	restored := svc.snapshotToAPIKey("key", snapshot)
	require.Equal(t, key.GroupIDs, restored.GroupIDs)
	restored.GroupIDs[0] = 100
	require.Equal(t, int64(9), snapshot.GroupIDs[0])
}

func TestAPIKeyGroupRoutingValidation(t *testing.T) {
	valid := &APIKeyGroupRouting{Mode: "priority", Members: []APIKeyRoutingMember{
		{GroupID: 1, Priority: 1, Weight: 2}, {GroupID: 2, Priority: 2, Weight: 1},
	}}
	got, err := normalizeAPIKeyGroupRouting(valid, []int64{1, 2})
	require.NoError(t, err)
	require.Equal(t, *valid, got)
	for _, invalid := range []*APIKeyGroupRouting{
		{Mode: "unsupported"},
		{Mode: "priority", Members: []APIKeyRoutingMember{{GroupID: 1, Priority: 1, Weight: 1}}},
		{Mode: "priority", Members: []APIKeyRoutingMember{{GroupID: 1, Priority: 1, Weight: 1}, {GroupID: 1, Priority: 1, Weight: 1}}},
		{Mode: "priority", Members: []APIKeyRoutingMember{{GroupID: 1, Priority: 0, Weight: 1}, {GroupID: 2, Priority: 1, Weight: 1}}},
		{Mode: "priority", Members: []APIKeyRoutingMember{{GroupID: 1, Priority: 1, Weight: 0}, {GroupID: 2, Priority: 1, Weight: 1}}},
	} {
		_, err := normalizeAPIKeyGroupRouting(invalid, []int64{1, 2})
		require.Error(t, err)
	}
}

func TestAPIKeyGroupRoutingPriorityAndWeight(t *testing.T) {
	first := int64(1)
	group1 := &Group{ID: 1, Status: StatusActive, Platform: PlatformOpenAI}
	group2 := &Group{ID: 2, Status: StatusActive, Platform: PlatformOpenAI}
	svc := &APIKeyService{groupRepo: &aggregateKeyGroupRepo{groups: map[int64]*Group{2: group2}}}
	key := &APIKey{GroupID: &first, GroupIDs: []int64{1, 2}, Group: group1, User: &User{ID: 10},
		GroupRouting: APIKeyGroupRouting{Mode: "priority", Members: []APIKeyRoutingMember{
			{GroupID: 1, Priority: 2, Weight: 1}, {GroupID: 2, Priority: 1, Weight: 1},
		}}}
	for i := 0; i < 20; i++ {
		resolved, err := svc.ResolveAPIKeyGroup(context.Background(), key, 0, []string{"gpt-5"}, "")
		require.NoError(t, err)
		require.Equal(t, int64(2), *resolved.GroupID)
	}
	key.GroupRouting.Members[0].Priority = 1
	key.GroupRouting.Members[0].Weight = 3
	counts := map[int64]int{}
	for i := 0; i < 2000; i++ {
		resolved, err := svc.ResolveAPIKeyGroup(context.Background(), key, 0, []string{"gpt-5"}, "")
		require.NoError(t, err)
		counts[*resolved.GroupID]++
	}
	require.Greater(t, counts[1], 1300)
	require.Less(t, counts[1], 1700)
	resolved, err := svc.ResolveAPIKeyGroup(context.Background(), key, 1, []string{"gpt-5"}, "")
	require.NoError(t, err)
	require.Equal(t, int64(1), *resolved.GroupID)
}
