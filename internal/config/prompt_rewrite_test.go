package config

import "testing"

func TestPromptRewritesSurviveConfigLoadAndSnapshot(t *testing.T) {
	raw := []byte("requests:\n  payload:\n    prompt-rewrite:\n      - name: trim\n        providers: [Claude]\n        mode: regex\n        pattern: '^dev: '\n        replacement: ''\n")
	cfg, err := ParseConfigBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	clone := cfg.CloneForRuntime()
	if len(clone.Payload.PromptRewrite) != 1 {
		t.Fatal("missing rule")
	}
	rule := &clone.Payload.PromptRewrite[0]
	if result, ok := rule.Rewrite("dev: test"); result != "test" || !ok || !rule.AppliesTo("claude") {
		t.Fatal(result, ok, rule.Providers)
	}
	rule.Providers[0] = "other"
	if !cfg.Payload.PromptRewrite[0].AppliesTo("claude") {
		t.Fatal("aliased provider slice")
	}
	if _, err := ParseConfigBytes([]byte("requests:\n  payload:\n    prompt-rewrite: [{name: bad, mode: regex, pattern: '[', replacement: ''}]")); err == nil {
		t.Fatal("invalid regex accepted")
	}
}
