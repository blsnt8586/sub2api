package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

type providerRotationRoutingScope struct {
	groupID int64
	openAI  bool
}

// Sessionless clients acquire an internal user/group affinity only when a
// health rotation needs one. Preserve that key on later requests so consuming
// the pending state cannot send the next request straight back to the old
// account. Ordinary traffic without a rotation keeps its existing scheduling.
func providerRotationRoutingSession(ctx context.Context, groupID int64, session string, openAI bool, get func(string) (int64, error)) string {
	tracking := providerHealthTracking(ctx)
	userID, _ := ctx.Value(ctxkey.UserID).(int64)
	if session != "" || tracking == nil || userID <= 0 {
		return session
	}
	scope := providerRotationRoutingScope{groupID: groupID, openAI: openAI}
	fallback := fmt.Sprintf("provider-rotation-user:%d", userID)
	if len(pendingProviderUserRotations(ctx, 0)) > 0 {
		tracking.routingKeys.Store(scope, fallback)
		return fallback
	}
	if key, ok := tracking.routingKeys.Load(scope); ok {
		return key.(string)
	}
	key := ""
	if id, err := get(fallback); err == nil && id > 0 {
		key = fallback
	}
	tracking.routingKeys.Store(scope, key)
	return key
}

func (s *OpenAIGatewayService) providerUserRoutingSession(ctx context.Context, groupID *int64, session string) string {
	if s == nil || s.rateLimitService == nil || s.rateLimitService.providerHealth == nil {
		return session
	}
	return providerRotationRoutingSession(ctx, derefGroupID(groupID), session, true, func(key string) (int64, error) {
		return s.getStickySessionAccountID(ctx, groupID, key)
	})
}

func (s *GatewayService) providerUserRoutingSession(ctx context.Context, groupID *int64, session string) string {
	if s == nil || s.cache == nil || s.rateLimitService == nil || s.rateLimitService.providerHealth == nil {
		return session
	}
	return providerRotationRoutingSession(ctx, derefGroupID(groupID), session, false, func(key string) (int64, error) {
		return s.cache.GetSessionAccountID(ctx, derefGroupID(groupID), key)
	})
}

// Take only the versions seen by this request. A concurrent failure may install
// a newer version while the replacement is serving its response.
func pendingProviderUserRotations(ctx context.Context, replacementID int64) []ProviderSessionAvoidance {
	tracking := providerHealthTracking(ctx)
	if tracking == nil {
		return nil
	}
	var items []ProviderSessionAvoidance
	tracking.rotations.Range(func(_, value any) bool {
		item := value.(ProviderSessionAvoidance)
		if item.AccountID != replacementID {
			items = append(items, item)
		}
		return true
	})
	return items
}

func providerRotationAccountIDs(items []ProviderSessionAvoidance) []int64 {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.AccountID)
	}
	return ids
}

func (s *ProviderRequestHealthService) pendingUserRotations(ctx context.Context, replacementID int64) []ProviderSessionAvoidance {
	if s == nil {
		return nil
	}
	var active []ProviderSessionAvoidance
	for _, item := range pendingProviderUserRotations(ctx, replacementID) {
		if p, enabled := s.policy(ctx, item.AccountID); enabled && p.Generation == item.Generation {
			active = append(active, item)
		}
	}
	return active
}

func bindProviderRotationSticky(ctx context.Context, cache GatewayCache, groupID int64, session string, accountID int64, previous []int64, ttl time.Duration) (bool, error) {
	compare, ok := cache.(GatewayStickySessionCompareCache)
	if !ok {
		return false, errors.New("provider rotation requires atomic sticky binding")
	}
	return compare.CompareAndBindSessionAccountID(ctx, groupID, session, accountID, previous, ttl)
}

// Keep the switch pending through queueing, profit vetoes, failed attempts and
// client cancellation. Resolve it only after successful work and a confirmed
// sticky handover. The gateway supplies an internal affinity for sessionless
// clients before calling this method.
func (s *ProviderRequestHealthService) completeUserRotation(ctx context.Context, session string, replacementID int64, bind func(context.Context, []int64) (bool, error)) {
	if s == nil || s.cache == nil || session == "" || ctx.Err() != nil {
		return
	}
	userID, _ := ctx.Value(ctxkey.UserID).(int64)
	if userID <= 0 {
		return
	}
	writeCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	items := s.pendingUserRotations(writeCtx, replacementID)
	// A successful last-resort account can keep the sticky session. Acknowledge
	// only the exact marker admitted; Redis compare-and-delete protects a newer fault.
	if tracking := providerHealthTracking(ctx); tracking != nil {
		if item := tracking.fallbackRotation.Load(); item != nil && item.AccountID == replacementID {
			if p, enabled := s.policy(writeCtx, replacementID); enabled && p.Generation == item.Generation {
				items = append(items, *item)
			}
		}
	}
	if len(items) == 0 {
		return
	}
	bound, err := bind(writeCtx, providerRotationAccountIDs(items))
	if err != nil || !bound {
		if err != nil {
			logger.LegacyPrintf("service.provider_health", "rotation sticky handover pending: account=%d err=%v", replacementID, err)
		}
		return
	}
	if err := s.cache.ResolveProviderUserRotations(writeCtx, providerUserHealthKey(userID), items); err != nil {
		logger.LegacyPrintf("service.provider_health", "rotation completion pending: account=%d err=%v", replacementID, err)
		return
	}
	if tracking := providerHealthTracking(ctx); tracking != nil {
		for _, item := range items {
			tracking.rotations.CompareAndDelete(item.AccountID, item)
		}
	}
}

func (s *OpenAIGatewayService) bindProviderUserRotation(ctx context.Context, groupID *int64, session string, accountID int64, previous []int64) (bool, error) {
	if session == "" || preserveOpenAIGuardianParentBinding(ctx, session) {
		return false, nil
	}
	bound, err := bindProviderRotationSticky(ctx, s.cache, derefGroupID(groupID), s.openAISessionCacheKey(session), accountID, previous, s.openAIWSSessionStickyTTL())
	if err != nil || !bound {
		return bound, err
	}
	if s.openAISessionHashReadOldFallbackEnabled() || s.openAISessionHashDualWriteOldEnabled() {
		if legacy := s.openAILegacySessionCacheKey(ctx, session); legacy != "" {
			return bindProviderRotationSticky(ctx, s.cache, derefGroupID(groupID), legacy, accountID, previous, s.openAIStickyLegacyTTL(s.openAIWSSessionStickyTTL()))
		}
	}
	return true, nil
}
