package helps

import (
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func promptInstructionPath(doc *ojson.Doc, root, protocol string) string {
	path := func(key string) string { return buildPayloadPath(root, key) }
	switch strings.ToLower(protocol) {
	case "gemini", "antigravity":
		if doc.Get(path("systemInstruction")).Exists() {
			return path("systemInstruction.parts.0.text")
		}
		return path("system_instruction.parts.0.text")
	case "claude":
		if doc.Get(path("system")).Type == ojson.String {
			return path("system")
		}
		if doc.Get(path("system.0.type")).String() == "text" {
			return path("system.0.text")
		}
		return ""
	}
	if doc.Get(path("instructions")).Type == ojson.String {
		return path("instructions")
	}
	messages := "messages.0"
	if !doc.Get(path("messages")).Exists() {
		messages = "input.0"
	}
	role := doc.Get(path(messages + ".role")).String()
	if role != "system" && role != "developer" {
		return ""
	}
	content := path(messages + ".content")
	if doc.Get(content).Type == ojson.String {
		return content
	}
	switch doc.Get(content + ".0.type").String() {
	case "text", "input_text":
		return content + ".0.text"
	}
	return ""
}

func applyPromptRewrites(doc *ojson.Doc, rules []config.PromptRewriteRule, root, protocol, provider string) string {
	if len(rules) == 0 {
		return ""
	}
	path := promptInstructionPath(doc, root, protocol)
	if path == "" {
		return ""
	}
	value := doc.Get(path)
	if value.Type != ojson.String {
		return ""
	}
	for i := range rules {
		if !rules[i].AppliesTo(provider) {
			continue
		}
		output, matched := rules[i].Rewrite(value.String())
		if matched {
			if output != value.String() {
				doc.Set(path, output)
				return path
			}
			break
		}
	}
	return ""
}
