package helps

import (
	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"testing"
)

func TestPromptRewritePreviewMatchesFinalPayload(t *testing.T) {
	rules := []config.PromptRewriteRule{
		{Name: "different platform", Providers: []string{"other"}, Mode: "prefix", Pattern: "Hello", Replacement: "wrong"},
		{Name: "intro", Providers: []string{"CODEX"}, Mode: "regex", Pattern: "(?i)hello ([A-Z]+)", Replacement: "Welcome ${1} $$"},
		{Name: "second", Mode: "prefix", Pattern: "Welcome", Replacement: "wrong"},
	}
	for i := range rules {
		if err := rules[i].Compile(); err != nil {
			t.Fatal(err)
		}
	}
	source := "Hello CPA!"
	expected := "Welcome CPA $!"
	if out, matched := rules[1].Rewrite(source); out != expected || !matched {
		t.Fatalf("preview %q %v", out, matched)
	}
	for _, tc := range []struct{ protocol, root, body, path string }{
		{"responses", "", `{"instructions":"Hello CPA!","input":"ignore"}`, "instructions"},
		{"openai", "", `{"messages":[{"role":"developer","content":"Hello CPA!"}]}`, "messages.0.content"},
		{"claude", "", `{"system":[{"type":"text","text":"Hello CPA!"}]}`, "system.0.text"},
		{"antigravity", "request", `{"request":{"systemInstruction":{"parts":[{"text":"Hello CPA!"}]}}}`, "request.systemInstruction.parts.0.text"},
	} {
		doc := ojson.NewDocString(tc.body)
		if path := applyPromptRewrites(doc, rules, tc.root, tc.protocol, "codex"); path != tc.path || doc.Get(path).String() != expected {
			t.Fatalf("%s: %s", tc.protocol, doc.Bytes())
		}
	}
	for _, source := range []string{"x Hello CPA!", "hello"} {
		if _, matched := rules[1].Rewrite(source); matched {
			t.Fatal(source)
		}
	}
	for _, body := range []string{`{"messages":[{"role":"user","content":"Hello CPA!"}]}`, `{"messages":[{"role":"developer","content":[{"type":"image"},{"type":"text","text":"Hello CPA!"}]}]}`} {
		if path := applyPromptRewrites(ojson.NewDocString(body), rules, "", "openai", "codex"); path != "" {
			t.Fatal(path)
		}
	}
}
