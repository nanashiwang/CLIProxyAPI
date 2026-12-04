package antigravity

import (
	"strings"

	"github.com/MoeForge/moego/ojson"
)

const googleRPCErrorInfoType = "type.googleapis.com/google.rpc.ErrorInfo"

// GoogleRPCErrorInfo represents a typed upstream detail or a legacy denial.
type GoogleRPCErrorInfo struct {
	Reason   string
	Metadata ojson.Result
	Untyped  bool // Denial only; no trusted domain or metadata.
}

// VisitGoogleRPCErrorInfo visits typed details and allowlisted legacy denial
// reasons from upstream error envelopes, never messages or unrelated detail types.
func VisitGoogleRPCErrorInfo(body []byte, visit func(GoogleRPCErrorInfo)) {
	if !ojson.ValidBytes(body) {
		return
	}
	root := ojson.ParseBytes(body)
	visitObject := func(obj ojson.Result) {
		if !obj.IsObject() {
			return
		}
		for _, path := range []string{"error.details", "response.error.details", "details"} {
			details := obj.Get(path)
			if !details.IsArray() {
				continue
			}
			for _, detail := range details.Array() {
				reason := strings.ToUpper(strings.TrimSpace(detail.Get("reason").Str))
				typ := detail.Get("@type")
				if !typ.Exists() {
					if IsStrictAICodeDenialReason(reason) {
						visit(GoogleRPCErrorInfo{Reason: reason, Untyped: true})
					}
					continue
				}
				if typ.Type != ojson.String || typ.Str != googleRPCErrorInfoType {
					continue
				}
				info := GoogleRPCErrorInfo{
					Reason:   reason,
					Metadata: detail.Get("metadata"),
				}
				visit(info)
				if info.Reason != "SERVICE_SUSPENDED" && strings.TrimSpace(info.Metadata.Get("service_suspended_enforcement_id").Str) != "" {
					info.Reason = "SERVICE_SUSPENDED"
					visit(info)
				}
			}
		}
	}
	if root.IsArray() {
		for _, obj := range root.Array() {
			visitObject(obj)
		}
		return
	}
	visitObject(root)
}
