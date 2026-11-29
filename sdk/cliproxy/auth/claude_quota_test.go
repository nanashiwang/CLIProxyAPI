package auth

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
)

func TestClaudeQuotaThrottleUsesOriginalDeadlines(t *testing.T) {
	m := NewManager(nil, nil, nil)
	ctx := context.Background()
	a, _ := m.Register(ctx, &Auth{ID: "claude-test", Provider: "claude", Metadata: map[string]any{"access_token": "fixture"}})
	first := time.Now().Add(-time.Minute)
	windows := []CodexQuotaWindow{{Name: "claude:five_hour", WindowSeconds: 18000, UsedPercent: 5}, {Name: "claude:seven_day_opus", WindowSeconds: 604800, UsedPercent: 6}}
	m.applyProviderQuotaRefresh(a, windows, first, first)
	a, _ = m.GetByID(a.ID)
	original := a.QuotaGuard.ValidUntil
	fail := func(at time.Time, status int) *Auth {
		t.Helper()
		job := codexQuotaRefreshJob{auth: a, attempt: &codexQuotaRefreshAttempt{at: at}}
		m.finishQuotaGuardFailure(ctx, job, "http_error", status)
		got, _ := m.GetByID(a.ID)
		return got
	}
	for i := 1; i <= 2; i++ {
		got := fail(first.Add(time.Duration(i)*time.Second), 429)
		if got.QuotaGuard.State != "ready" || got.QuotaGuard.HTTPStatus != 429 || !got.QuotaGuard.ValidUntil.Equal(original) || !quotaRoutingBlocked(got, original) || quotaRoutingBlocked(got, original.Add(-time.Nanosecond)) {
			t.Fatalf("429 changed admission deadline: %+v", got.QuotaGuard)
		}
	}
	got := fail(first.Add(3*time.Second), 401)
	if !got.codexQuotaBlocked || got.QuotaGuard.State != "query_failed" {
		t.Fatal("401 admitted")
	}
	got = fail(first.Add(4*time.Second), 429)
	if !got.codexQuotaBlocked {
		t.Fatal("429 cleared prior hard failure")
	}
}

func TestClaudeResponseUpdatesOnlyMatchingWindows(t *testing.T) {
	ctx := context.Background()
	m := NewManager(nil, nil, nil)
	a, _ := m.Register(ctx, &Auth{ID: "partial", Provider: "claude", Metadata: map[string]any{"access_token": "fixture"}})
	now := time.Now()
	first := now.Add(-4 * time.Minute)
	windows := []CodexQuotaWindow{{Name: "claude:five_hour", WindowSeconds: 18000, UsedPercent: 5}, {Name: "claude:seven_day_opus", WindowSeconds: 604800, UsedPercent: 6}}
	m.applyProviderQuotaRefresh(a, windows, first, first)
	attempt := logging.WithFreshResponseHeadersHolder(ctx)
	h := http.Header{}
	h.Set("Anthropic-Ratelimit-Unified-5h-Status", "allowed")
	h.Set("Anthropic-Ratelimit-Unified-5h-Reset", strconv.FormatInt(now.Add(time.Hour).Unix(), 10))
	h.Set("Anthropic-Ratelimit-Unified-5h-Utilization", "0.42")
	logging.SetResponseHeaders(attempt, h)
	result := Result{AuthID: a.ID, Provider: "claude", Model: "opus", Success: true, AccessToken: "fixture", RegistrationEpoch: a.RegistrationEpoch}
	result.SkipQuotaObservation = true
	m.MarkResult(attempt, result)
	got, _ := m.GetByID(a.ID)
	if !got.ProviderQuota.Windows[0].ObservedAt.Equal(first) {
		t.Fatal("count tokens updated quota")
	}
	result.SkipQuotaObservation = false
	m.MarkResult(attempt, result)
	got, _ = m.GetByID(a.ID)
	if got.ProviderQuota.Windows[0].UsedPercent != 42 || !got.ProviderQuota.Windows[0].ObservedAt.Equal(logging.ResponseAttemptStartedAt(attempt)) || !got.ProviderQuota.Windows[1].ObservedAt.Equal(first) || !quotaRoutingBlocked(got, first.Add(390*time.Second)) {
		t.Fatalf("wrong per-window observation: %+v", got.ProviderQuota.Windows)
	}
	// An overlapping poll can supply a scoped window without replacing the newer generation sample.
	poll := first.Add(time.Minute)
	m.applyProviderQuotaRefresh(a, windows, poll, now)
	got, _ = m.GetByID(a.ID)
	if got.ProviderQuota.Windows[0].UsedPercent != 42 || !got.ProviderQuota.Windows[1].ObservedAt.Equal(poll) {
		t.Fatal("out-of-order poll overwrote newer evidence")
	}
	for _, fraction := range []string{"", "2", "NaN", "-0.2"} {
		other := logging.WithFreshResponseHeadersHolder(ctx)
		h.Set("Anthropic-Ratelimit-Unified-5h-Utilization", fraction)
		logging.SetResponseHeaders(other, h)
		m.MarkResult(other, result)
		got, _ = m.GetByID(a.ID)
		if got.ProviderQuota.Windows[0].UsedPercent != 42 {
			t.Fatal("invalid fraction replaced window", fraction)
		}
	}
}

func TestClaudeAccountHoldStopsValidAccessToken(t *testing.T) {
	m := NewManager(nil, nil, nil)
	ctx := context.Background()
	executor := &mockOAuthErrorExecutor{id: "claude", errToReturn: &Error{Code: "account_on_hold", Message: "Claude account on hold", HTTPStatus: 400}}
	m.RegisterExecutor(executor)
	a, _ := m.Register(ctx, &Auth{ID: "hold", Provider: "claude", Metadata: map[string]any{"access_token": "fixture", "refresh_token": "refresh", "expired": time.Now().Add(time.Hour).Format(time.RFC3339)}})
	_, err := m.refreshAuthForRequest(ctx, a.ID, "")
	if err == nil {
		t.Fatal("expected hold")
	}
	got, _ := m.GetByID(a.ID)
	if !hasUnauthorizedAuthFailure(got) || !got.RequiresSignIn || got.RefreshError.Code != "account_on_hold" || got.RejectedAccessToken != "fixture" {
		t.Fatalf("account hold lost: status=%s reason=%v", got.StatusMessage, got.RefreshError)
	}
	_, _ = m.refreshAuthForRequest(ctx, a.ID, "")
	if executor.refreshCalls.Load() != 1 {
		t.Fatal("retried held credential")
	}
	var counts claudeExclusionCounts
	counts.add(got, time.Now())
	counts.add(&Auth{Provider: "claude", QuotaGuard: &QuotaGuardStatus{State: "query_failed"}, codexQuotaBlocked: true}, time.Now())
	if counts["account_on_hold"] != 1 || counts["query_failed"] != 1 {
		t.Fatal(counts)
	}
}
