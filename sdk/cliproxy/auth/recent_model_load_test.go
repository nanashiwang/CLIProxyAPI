package auth

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestRecentModelLoadScopesWindowAndPreservesPin(t *testing.T) {
	selector := &WeightedRoundRobinSelector{}
	m := NewManager(nil, selector, nil)
	cfg := &config.Config{}
	cfg.Routing.RecentModelLoad = true
	m.SetConfig(cfg)
	window := selector.modelLoad.Load()
	now := time.Unix(1000, 0)
	ids := []string{"a", "b"}
	auths := []*Auth{{ID: "a"}, {ID: "b"}}
	for i := 0; i < 20; i++ {
		window.record("a", "model", now)
	}
	_, end := m.executionActivity("a")
	if got := window.divisors("mixed:model", ids, now); !reflect.DeepEqual(got, []int64{18, 1}) {
		t.Fatal(got)
	}
	if got := window.divisors("codex:other", ids, now); !reflect.DeepEqual(got, []int64{2, 1}) {
		t.Fatal(got)
	}
	pick := func(pin string) string {
		a, r := selector.reservePoolScopedAt("mixed:model", 0, "", auths, []int64{1, 1}, ids, pin, now)
		if r != nil {
			r.finish(true)
		}
		return a.ID
	}
	if id := pick(""); id != "b" {
		t.Fatalf("free pick = %s", id)
	}
	if id := pick("a"); id != "a" {
		t.Fatalf("bound pick = %s", id)
	}
	end()
	if got := window.divisors("mixed:model", ids, now.Add(time.Minute)); !reflect.DeepEqual(got, []int64{1, 1}) {
		t.Fatal(got)
	}
	cfg.Home.Enabled = true
	m.SetConfig(cfg)
	if selector.modelLoad.Load() != nil || m.modelLoad.Load() != nil {
		t.Fatal("Home must own scheduling")
	}
}

func TestRecentModelLoadEvictsLeastRecentlyUsedPair(t *testing.T) {
	m := NewManager(nil, &WeightedRoundRobinSelector{}, nil)
	m.configureRecentModelLoad(true)
	window := m.modelLoad.Load()
	now := time.Unix(1000, 0)
	for i := 0; i < 4096; i++ {
		window.record(strconv.Itoa(i), "model", now)
	}
	window.record("0", "model", now)
	window.record("new", "model", now)
	if got := window.divisors("mixed:model", []string{"0", "1", "new"}, now); !reflect.DeepEqual(got, []int64{3, 1, 2}) {
		t.Fatalf("unexpected retained histories: %v", got)
	}
	if len(window.byKey) != 4096 || window.order.Len() != 4096 {
		t.Fatal("history capacity exceeded")
	}
}
