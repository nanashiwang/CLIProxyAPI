package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/MoeForge/moego/regexp"
)

// PromptRewriteRule rewrites only the beginning of the first system instruction.
type PromptRewriteRule struct {
	Name        string   `yaml:"name" json:"name"`
	Providers   []string `yaml:"providers,omitempty" json:"providers,omitempty"`
	Mode        string   `yaml:"mode" json:"mode"`
	Pattern     string   `yaml:"pattern" json:"pattern"`
	Replacement string   `yaml:"replacement" json:"replacement"`
}

func (r *PromptRewriteRule) Compile() error {
	if strings.TrimSpace(r.Name) == "" || r.Pattern == "" {
		return fmt.Errorf("name and pattern are required")
	}
	for i, provider := range r.Providers {
		provider = strings.ToLower(strings.TrimSpace(provider))
		if provider == "" {
			return fmt.Errorf("empty provider")
		}
		r.Providers[i] = provider
	}
	switch r.Mode {
	case "prefix":
	case "regex":
		_, err := regexp.Compile(r.Pattern)
		if err != nil {
			return fmt.Errorf("invalid regular expression")
		}
	default:
		return fmt.Errorf("mode must be prefix or regex")
	}
	return nil
}

func (r *PromptRewriteRule) AppliesTo(provider string) bool {
	return len(r.Providers) == 0 || slices.Contains(r.Providers, strings.ToLower(provider))
}

func (r *PromptRewriteRule) Rewrite(text string) (string, bool) {
	if r.Mode == "prefix" {
		rest, ok := strings.CutPrefix(text, r.Pattern)
		if !ok {
			return text, false
		}
		return r.Replacement + rest, true
	}
	if r.Mode != "regex" || r.Pattern == "" {
		return text, false
	}
	// Compile reuses the regex package's bounded expression cache. Keeping
	// engine state outside config also preserves snapshot comparison semantics.
	matcher, err := regexp.Compile(r.Pattern)
	if err != nil {
		return text, false
	}
	match := matcher.FindStringSubmatchIndex(text)
	if match == nil || match[0] != 0 {
		return text, false
	}
	prefix := matcher.ExpandString(nil, r.Replacement, text, match)
	return string(prefix) + text[match[1]:], true
}

func (cfg *Config) compilePromptRewrites() error {
	for i := range cfg.Payload.PromptRewrite {
		if err := cfg.Payload.PromptRewrite[i].Compile(); err != nil {
			return fmt.Errorf("payload.prompt-rewrite rule %d: %w", i+1, err)
		}
	}
	return nil
}
