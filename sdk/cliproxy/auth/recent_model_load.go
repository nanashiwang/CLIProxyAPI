package auth

import (
	"container/list"
	"strings"
	"time"
)

// Each key retains only the most recent starts used by the capped pressure score.
// The active counter is shared with local capacity telemetry and spans models.
type loadKey struct{ account, model string }
type recentStarts struct {
	key   loadKey
	times [16]int64
	next  int
}
type modelLoadWindow struct {
	manager *Manager
	byKey   map[loadKey]*list.Element
	order   list.List
}

// The manager's executionMu guards both the history and current occupancy.
func (w *modelLoadWindow) record(account, model string, now time.Time) {
	if model == "" {
		return
	}
	w.manager.executionMu.Lock()
	defer w.manager.executionMu.Unlock()
	key := loadKey{account, model}
	e := w.byKey[key]
	if e == nil {
		if len(w.byKey) >= 4096 {
			oldest := w.order.Back()
			delete(w.byKey, oldest.Value.(*recentStarts).key)
			w.order.Remove(oldest)
		}
		e = w.order.PushFront(&recentStarts{key: key})
		w.byKey[key] = e
	} else {
		w.order.MoveToFront(e)
	}
	entry := e.Value.(*recentStarts)
	entry.times[entry.next] = now.UnixNano()
	entry.next = (entry.next + 1) % len(entry.times)
}

func (w *modelLoadWindow) divisors(route string, ids []string, now time.Time) []int64 {
	_, model, _ := strings.Cut(route, ":")
	cutoff := now.Add(-time.Minute).UnixNano()
	values := make([]int64, len(ids))
	w.manager.executionMu.Lock()
	defer w.manager.executionMu.Unlock()
	for i, id := range ids {
		var recent int64
		if e := w.byKey[loadKey{id, model}]; e != nil {
			for _, at := range e.Value.(*recentStarts).times {
				if at != 0 && at > cutoff {
					recent++
				}
			}
		}
		values[i] = 1 + min(int64(16), w.manager.executionActive[id]) + recent
	}
	return values
}

// The same window is visible to both scheduler paths, including affinity fallbacks.
func (m *Manager) configureRecentModelLoad(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.modelLoad.Load()
	if enabled && w == nil {
		w = &modelLoadWindow{manager: m, byKey: make(map[loadKey]*list.Element)}
	} else if !enabled {
		w = nil
	}
	m.modelLoad.Store(w)
	if s := UnwrapWeightedRoundRobinSelector(m.selector); s != nil {
		s.modelLoad.Store(w)
	}
}
