package auth

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Successful generation may update only full, previously verified windows of this credential.
func (m *Manager) observeClaudeGenerationQuotaLocked(a *Auth, headers http.Header, started, now time.Time) bool {
	s := a.ProviderQuota
	policy := m.runtimeConfigSnapshot().EffectiveQuotaGuard()
	if s == nil || a.QuotaGuard == nil || a.QuotaGuard.LastSuccessAt.IsZero() || started.IsZero() ||
		m.HomeEnabled() || !policy.IsEnabled() ||
		!strings.EqualFold(a.Provider, "claude") || !providerQuotaEligible(a) || s.Identity != providerQuotaIdentity(a) ||
		a.Disabled || a.Status == StatusDisabled || hasUnrecoveredUnauthorizedAuthFailure(a) {
		return false
	}
	if strings.EqualFold(headers.Get("Anthropic-Ratelimit-Unified-Status"), "rejected") {
		return false
	}
	updated := false
	for i, previous := range s.Windows {
		var prefix string
		switch previous.Name {
		case "claude:five_hour":
			prefix = "Anthropic-Ratelimit-Unified-5h-"
		case "claude:seven_day":
			prefix = "Anthropic-Ratelimit-Unified-7d-"
		default:
			continue
		}
		if !started.After(quotaWindowObserved(s, previous)) {
			continue
		}
		status := headers.Get(prefix + "Status")
		if status != "allowed" && status != "allowed_warning" {
			continue
		}
		fraction, errUsed := strconv.ParseFloat(headers.Get(prefix+"Utilization"), 64)
		unix, errReset := strconv.ParseInt(headers.Get(prefix+"Reset"), 10, 64)
		if errUsed != nil || !validCodexUsed(fraction) || fraction > 1 || errReset != nil || unix <= now.Unix() || unix > now.Unix()+previous.WindowSeconds+120 {
			continue
		}
		next := previous
		next.UsedPercent, next.ResetAt = fraction*100, time.Unix(unix, 0)
		// A stopped window requires an authoritative read to resume. A passive
		// reading cannot roll back utilization within the same reset period.
		if next.UsedPercent < previous.UsedPercent && (previous.UsedPercent >= providerQuotaStopThreshold(a, previous, policy) || previous.ResetAt.IsZero() || next.ResetAt.Sub(previous.ResetAt).Abs() <= 2*time.Minute) {
			continue
		}
		if next.ResetAt.Before(previous.ResetAt.Add(-2 * time.Minute)) {
			continue
		}
		next.sampleValid, next.ObservedAt, next.requestCount = true, started, a.Success+a.Failed
		s.Windows[i] = quotaWindowHistory(previous, next)
		updated = true
	}
	if updated {
		s.ObservedAt = now
		m.codexQuotaDirty.Store(true)
		a.codexQuotaBlocked = m.codexQuotaRoutingBlockedAt(a, now)
	}
	return updated
}
