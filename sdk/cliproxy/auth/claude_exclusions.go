package auth

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type claudeExclusionCounts map[string]int

func (c *claudeExclusionCounts) add(a *Auth, now time.Time) {
	if a == nil || !strings.EqualFold(a.Provider, "claude") {
		return
	}
	reason := "other"
	expires, hasExpiry := a.AccessTokenExpirationTime()
	switch {
	case a.Disabled || a.Status == StatusDisabled:
		reason = "disabled"
	case a.RequiresSignIn && a.RefreshError != nil && a.RefreshError.Code == "account_on_hold":
		reason = "account_on_hold"
	case hasUnrecoveredUnauthorizedAuthFailure(a):
		reason = "unauthorized"
	case quotaRoutingBlocked(a, now) && a.QuotaGuard != nil:
		switch a.QuotaGuard.State {
		case "threshold", "query_failed", "stale", "checking":
			reason = a.QuotaGuard.State
		default:
			if !a.quotaGuardValidUntil.IsZero() && !now.Before(a.quotaGuardValidUntil) {
				reason = "stale"
			}
		}
	case hasExpiry && !expires.After(now):
		reason = "expired"
	case a.NextRetryAfter.After(now):
		reason = "cooldown"
	}
	if *c == nil {
		*c = make(claudeExclusionCounts)
	}
	(*c)[reason]++
}

func (c claudeExclusionCounts) log(ctx context.Context, model string) {
	if len(c) > 0 {
		logEntryWithRequestID(ctx).WithField("provider", "claude").WithField("model", model).WithField("reason", fmt.Sprint(map[string]int(c))).Warn("no available Claude candidates")
	}
}

func logScheduledClaudeExclusions(ctx context.Context, model string, shards []*modelScheduler, scope func(*scheduledAuth) bool) {
	var counts claudeExclusionCounts
	now := time.Now()
	for _, shard := range shards {
		if shard == nil {
			continue
		}
		for _, entry := range shard.entries {
			if scope(entry) {
				counts.add(entry.auth, now)
			}
		}
	}
	counts.log(ctx, model)
}

func (m *modelScheduler) unavailableForRequest(ctx context.Context, provider, model string, predicate, scope func(*scheduledAuth) bool) error {
	logScheduledClaudeExclusions(ctx, model, []*modelScheduler{m}, scope)
	return m.unavailableErrorLocked(provider, model, predicate)
}
