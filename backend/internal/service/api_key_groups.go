package service

import (
	"context"
	"errors"
	"net/http"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// BoundGroupIDs returns all bindings in routing priority order, including legacy keys.
func (k *APIKey) BoundGroupIDs() []int64 {
	if k == nil {
		return nil
	}
	if len(k.GroupIDs) > 0 {
		return k.GroupIDs
	}
	if k.GroupID != nil {
		return []int64{*k.GroupID}
	}
	return nil
}

// AvailableAPIKeyGroups rechecks membership and permissions before an aggregate
// key can use a group. Deleted, inactive and revoked groups are never candidates.
func (s *APIKeyService) AvailableAPIKeyGroups(ctx context.Context, key *APIKey) ([]*Group, error) {
	if key == nil || key.User == nil {
		return nil, ErrGroupNotAllowed
	}
	groups := make([]*Group, 0, len(key.BoundGroupIDs()))
	for _, id := range key.BoundGroupIDs() {
		group := key.Group
		if group == nil || group.ID != id {
			var err error
			group, err = s.groupRepo.GetByID(ctx, id)
			if errors.Is(err, ErrGroupNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		if group != nil && group.IsActive() && s.canUserBindGroup(ctx, key.User, group) {
			groups = append(groups, group)
		}
	}
	return groups, nil
}

// ResolveAPIKeyGroup selects a request's group before authorization and billing.
// An explicit group must belong to the key; automatic routing prefers an explicit
// model allowlist, then the model's provider. Ties follow the binding order.
// The cached key and user are never mutated.
func (s *APIKeyService) ResolveAPIKeyGroup(ctx context.Context, key *APIKey, requestedID int64, models []string, platform string) (*APIKey, error) {
	if requestedID > 0 {
		bound := false
		for _, id := range key.BoundGroupIDs() {
			bound = bound || id == requestedID
		}
		if !bound {
			return nil, ErrGroupNotAllowed
		}
	}
	groups, err := s.AvailableAPIKeyGroups(ctx, key)
	if err != nil {
		return nil, err
	}
	var selected *Group
	bestScore := -1
	for _, group := range groups {
		if requestedID > 0 && group.ID != requestedID {
			continue
		}
		score := 0
		matches := true
		for _, model := range models {
			if !group.ModelAllowlist.Allows(model) {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		if requestedID == 0 {
			if platform != "" {
				if !apiKeyGroupSupportsPlatform(group.Platform, platform) {
					continue
				}
				score++
			}
			if len(models) > 0 {
				if detected, ok := DetectModelPlatform(models[0]); ok && apiKeyGroupSupportsPlatform(group.Platform, detected) {
					score += 2
				}
				if group.ModelAllowlistEnabled() {
					score += 4
				}
			}
		}
		if score > bestScore {
			selected, bestScore = group, score
		}
	}
	if selected == nil {
		return nil, infraerrors.New(http.StatusForbidden, "API_KEY_GROUP_UNAVAILABLE", "No bound group is available for this request")
	}
	resolved := *key
	id := selected.ID
	resolved.GroupID, resolved.Group = &id, selected
	user := *key.User
	if user.UserGroupRPMOverrideGroupID != id {
		user.UserGroupRPMOverride = nil
		user.UserGroupRPMOverrideGroupID = 0
	}
	resolved.User = &user
	return &resolved, nil
}

func apiKeyGroupSupportsPlatform(groupPlatform, platform string) bool {
	return groupPlatform == platform || groupPlatform == PlatformComposite ||
		(groupPlatform == PlatformAntigravity && (platform == PlatformGemini || platform == PlatformAnthropic))
}
