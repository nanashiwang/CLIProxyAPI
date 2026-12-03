package executor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	core "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	translator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

// Each socket belongs to one authenticated caller, credential, model and explicit
// client session. Anonymous requests and busy sessions keep the ordinary HTTP path.
func (e *CodexWebsocketsExecutor) ssePoolKey(ctx context.Context, auth *coreauth.Auth, req core.Request, opts core.Options) string {
	if e == nil || e.cfg == nil || !e.cfg.Codex.SSEWebsocketContinuation || !codexWebsocketsEnabled(auth) || opts.SourceFormat != translator.FormatOpenAIResponse || opts.Alt != "" || core.DownstreamWebsocket(ctx) || core.RequiredUpstreamWebsocket(ctx) || executionSessionIDFromOptions(opts) != "" {
		return ""
	}
	if helps.CodexHasIncrementalInput(req.Payload, opts.OriginalRequest) {
		return ""
	}
	caller := helps.APIKeyFromContext(ctx)
	id := strings.TrimSpace(opts.Headers.Get("Session-Id"))
	if id == "" {
		id = strings.TrimSpace(opts.Headers.Get("Session_id"))
	}
	if id == "" || caller == "" || auth.ID == "" {
		return ""
	}
	// Explicit payload rules retain final authority, including removal of previous_response_id.
	p := e.cfg.Payload
	if len(p.Default)+len(p.DefaultRaw)+len(p.Override)+len(p.OverrideRaw)+len(p.Filter)+len(p.Replace)+len(p.PromptRewrite) > 0 {
		return ""
	}
	ns, _ := opts.Metadata[core.AccountPoolNamespaceMetadataKey].(string)
	// Identity and handshake-affecting caller headers participate in the same owner key.
	headersForOwner := opts.Headers.Clone()
	for _, key := range []string{"Content-Length", "Date", "X-Request-Id", "Traceparent", "Tracestate"} {
		headersForOwner.Del(key)
	}
	headers, err := json.Marshal(headersForOwner)
	if err != nil {
		return ""
	}
	owner, _ := json.Marshal([]string{caller, ns, auth.ID, req.Model, id, string(headers)})
	digest := sha256.Sum256(owner)
	return "sse:" + hex.EncodeToString(digest[:])
}

func (e *CodexWebsocketsExecutor) acquireSSESession(key string) *codexWebsocketSession {
	store := e.sessionStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	s := store.sessions[key]
	if s == nil {
		if len(store.sessions) >= 256 {
			return nil
		}
		if store.sessions == nil {
			store.sessions = make(map[string]*codexWebsocketSession)
		}
		s = &codexWebsocketSession{sessionID: key, upstreamDisconnectCh: make(chan error, 1)}
		store.sessions[key] = s
	}
	if !s.reqMu.TryLock() {
		return nil
	}
	if s.sseIdle != nil {
		s.sseIdle.Stop()
		s.sseIdle = nil
	}
	return s
}

func (e *CodexWebsocketsExecutor) releaseSSESession(s *codexWebsocketSession) {
	s.connMu.Lock()
	s.turnContext = nil
	s.connMu.Unlock()
	store := e.sessionStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.sessions[s.sessionID] == s {
		var timer *time.Timer
		timer = time.AfterFunc(time.Minute, func() {
			store.mu.Lock()
			if store.sessions[s.sessionID] != s || s.sseIdle != timer {
				store.mu.Unlock()
				return
			}
			delete(store.sessions, s.sessionID)
			store.mu.Unlock()
			closeCodexWebsocketSession(s, "sse_idle")
		})
		s.sseIdle = timer
	}
	s.reqMu.Unlock()
}

type sseHistoryPrefix struct {
	digest [32]byte
	count  int
}

func (p *sseHistoryPrefix) add(raw []byte) {
	h := sha256.New()
	h.Write(p.digest[:])
	h.Write(raw)
	p.digest = [32]byte(h.Sum(nil))
	p.count++
}

type codexSSEHistory struct {
	conn   *websocket.Conn
	prefix sseHistoryPrefix
	id     string
}
type codexSSETurn struct {
	input, observed sseHistoryPrefix
	added, done     int
	invalid         bool
}

// prepareSSETurn consumes the last completed turn. Only the exact previous prefix
// can be replaced. A fresh connection always receives the full final payload.
func (s *codexWebsocketSession) prepareSSETurn(conn *websocket.Conn, body []byte) ([]byte, *codexSSETurn) {
	last := s.sseHistory
	s.sseHistory = codexSSEHistory{}
	var props map[string]json.RawMessage
	if json.Unmarshal(body, &props) != nil || props["previous_response_id"] != nil {
		return body, nil
	}
	var items []json.RawMessage
	if json.Unmarshal(props["input"], &items) != nil || len(items) == 0 {
		return body, nil
	}
	delete(props, "input")
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var prefix sseHistoryPrefix
	for _, k := range keys {
		prefix.add([]byte(k))
		prefix.add(props[k])
	}
	prefix.count = 0
	cut := 0
	for i, item := range items {
		prefix.add(item)
		if last.conn == conn && last.id != "" && prefix == last.prefix && i+1 < len(items) {
			cut = i + 1
		}
	}
	turn := &codexSSETurn{input: prefix, observed: prefix}
	if cut == 0 {
		return body, turn
	}
	suffix, err := json.Marshal(items[cut:])
	if err != nil {
		return body, turn
	}
	doc := ojson.NewDoc(body)
	if doc.SetRaw("input", string(suffix)) != nil || doc.Set("previous_response_id", last.id) != nil {
		return body, turn
	}
	return doc.Bytes(), turn
}

func (t *codexSSETurn) observe(s *codexWebsocketSession, conn *websocket.Conn, event string, payload []byte) {
	if t == nil {
		return
	}
	root := util.ParseGJSONBytesNoCopy(payload)
	switch event {
	case "response.output_item.added":
		t.added++
	case "response.output_item.done":
		item := root.Get("item")
		idx := root.Get("output_index")
		if !item.IsObject() || idx.Type != ojson.Number || idx.Raw != strconv.Itoa(t.done) {
			t.invalid = true
			return
		}
		t.observed.add([]byte(item.Raw))
		t.done++
	case "response.completed", "response.done":
		id := root.Get("response.id").String()
		status := root.Get("response.status").String()
		if id == "" || (status != "" && status != "completed") {
			return
		}
		output := root.Get("response.output")
		prefix := t.input
		if items := output.Array(); output.IsArray() && len(items) > 0 {
			if len(items) < max(t.added, t.done) {
				return
			}
			for _, item := range items {
				if !item.IsObject() {
					return
				}
				prefix.add([]byte(item.Raw))
			}
		} else {
			if t.invalid || t.done == 0 || t.done < t.added {
				return
			}
			prefix = t.observed
		}
		s.sseHistory = codexSSEHistory{conn: conn, prefix: prefix, id: strings.Clone(id)}
	}
}
