package executor

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	auth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	core "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
	translator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestCodexSSEContinuationWireAndOwner(t *testing.T) {
	frames := make(chan []byte, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			_, b, err := c.ReadMessage()
			if err != nil {
				return
			}
			frames <- b
			if err := c.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.completed","response":{"id":"resp_one","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":0,"total_tokens":1}}}`)); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	cfg := &config.Config{}
	cfg.Codex.SSEWebsocketContinuation = true
	e := NewCodexAutoExecutor(cfg)
	e.wsExec.store = &codexWebsocketSessionStore{}
	defer e.wsExec.closeAllExecutionSessions("test")
	a := &auth.Auth{ID: "credential", Provider: "codex", Attributes: map[string]string{"api_key": "fixture", "base_url": server.URL, "websockets": "true"}}
	opts := core.Options{Headers: http.Header{"Session-Id": {"thread"}}, SourceFormat: translator.FormatOpenAIResponse}
	send := func(key, model, items string) []byte {
		t.Helper()
		ctx := usage.WithAPIKey(t.Context(), key)
		b := []byte(fmt.Sprintf(`{"model":%q,"stream":true,"input":[%s]}`, model, items))
		r, err := e.ExecuteStream(ctx, a, core.Request{Model: model, Payload: b}, opts)
		if err != nil {
			t.Fatal(err)
		}
		for chunk := range r.Chunks {
			if chunk.Err != nil {
				t.Fatal(chunk.Err)
			}
		}
		select {
		case wire := <-frames:
			return wire
		default:
			t.Fatal("no upstream frame")
			return nil
		}
	}
	item := `{"role":"user","content":"` + strings.Repeat("first", 2048) + `"}`
	tail := `{"role":"user","content":"next"}`
	send("alice", "gpt-5", item)
	priorOutput := `{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}`
	second := send("alice", "gpt-5", item+","+priorOutput+","+tail)
	if got := ojson.GetBytesNoCopy(second, "previous_response_id").String(); got != "resp_one" || len(ojson.GetBytesNoCopy(second, "input").Array()) != 1 {
		t.Fatalf("second turn did not use a delta: %s", second)
	}
	fullTurn := send("bob", "gpt-5", item+","+priorOutput+","+tail)
	if len(fullTurn)-len(second) < 10000 {
		t.Fatalf("expected full history savings, full=%d delta=%d", len(fullTurn), len(second))
	}
	if ojson.GetBytesNoCopy(fullTurn, "previous_response_id").Exists() {
		t.Fatal("caller inherited another caller's history")
	}
	t.Logf("upstream frame: full %d bytes, incremental %d bytes", len(fullTurn), len(second))
	for _, full := range [][]byte{send("alice", "gpt-5", tail+","+item), send("alice", "gpt-6", item+","+tail)} {
		if strings.Contains(string(full), "previous_response_id") || len(ojson.GetBytesNoCopy(full, "input").Array()) != 2 {
			t.Fatalf("unexpected continuation: %s", full)
		}
	}
}

func TestCodexSSEHistoryRequiresCompleteSameConnection(t *testing.T) {
	first := []byte(`{"input":[{"role":"user","content":"a"}],"model":"m"}`)
	next := []byte(`{"input":[{"role":"user","content":"a"},{"type":"message"},{"role":"user","content":"b"}],"model":"m"}`)
	for _, tc := range []struct {
		name, event string
		changeConn  bool
		delta       bool
	}{
		{"nonempty_output", `{"response":{"id":"r","output":[{"type":"message"}]}}`, false, true},
		{"empty_output", `{"response":{"id":"r","output":[]}}`, false, false},
		{"missing_output", `{"response":{"id":"r"}}`, false, false},
		{"incomplete", `{"response":{"id":"r","status":"incomplete","output":[{"type":"message"}]}}`, false, false},
		{"new_connection", `{"response":{"id":"r","output":[{"type":"message"}]}}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &codexWebsocketSession{}
			conn := &websocket.Conn{}
			_, turn := s.prepareSSETurn(conn, first)
			turn.observe(s, conn, "response.completed", []byte(tc.event))
			if tc.changeConn {
				conn = &websocket.Conn{}
			}
			wire, _ := s.prepareSSETurn(conn, next)
			if got := ojson.GetBytesNoCopy(wire, "previous_response_id").Exists(); got != tc.delta {
				t.Fatalf("delta=%v wire=%s", got, wire)
			}
		})
	}
}
