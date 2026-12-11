package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"math/rand/v2"
	"net/http"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func normalizeAPIKeyGroupRouting(config *APIKeyGroupRouting, ids []int64) (APIKeyGroupRouting, error) {
	if config == nil || config.Mode == "" || config.Mode == "legacy" {
		return APIKeyGroupRouting{}, nil
	}
	if domain.IsSmartRoutingMode(config.Mode) {
		if len(ids) > 32 {
			return APIKeyGroupRouting{}, fmt.Errorf("at most 32 groups are supported")
		}
		params := domain.GroupRoutingParams{FirstTokenTimeout: config.Params.FirstTokenTimeout, SpeedWeight: config.Params.SpeedWeight}
		if err := validateGroupRoutingParams(params); err != nil {
			return APIKeyGroupRouting{}, err
		}
		out := *config
		out.Members = nil
		// User-facing keys only choose first-content wait and speed preference.
		// Algorithm tuning and request budgets stay at their system defaults.
		out.Params = params
		return out, nil
	}
	if config.Mode != "priority" || len(config.Members) != len(ids) || len(ids) > 32 {
		return APIKeyGroupRouting{}, fmt.Errorf("invalid routing mode or member count")
	}
	allowed := make(map[int64]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	members := make([]APIKeyRoutingMember, 0, len(ids))
	for _, member := range config.Members {
		if !allowed[member.GroupID] || member.Priority < 1 || member.Priority > 1000 || member.Weight < 1 || member.Weight > 1000 {
			return APIKeyGroupRouting{}, fmt.Errorf("invalid routing member")
		}
		delete(allowed, member.GroupID)
		members = append(members, member)
	}
	return APIKeyGroupRouting{Mode: "priority", Members: members}, nil
}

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
	bestPriority := 1001
	totalWeight := 0
	settings := make(map[int64]APIKeyRoutingMember, len(key.GroupRouting.Members))
	_, validRouting := normalizeAPIKeyGroupRouting(&key.GroupRouting, key.BoundGroupIDs())
	if requestedID == 0 && key.GroupRouting.Mode == "priority" && validRouting == nil {
		for _, member := range key.GroupRouting.Members {
			settings[member.GroupID] = member
		}
	}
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
		if len(settings) > 0 {
			member, ok := settings[group.ID]
			if !ok {
				continue
			}
			if score > bestScore || (score == bestScore && member.Priority < bestPriority) {
				selected, bestScore, bestPriority, totalWeight = group, score, member.Priority, member.Weight
			} else if score == bestScore && member.Priority == bestPriority {
				totalWeight += member.Weight
				if rand.IntN(totalWeight) < member.Weight {
					selected = group
				}
			}
		} else if score > bestScore {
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
