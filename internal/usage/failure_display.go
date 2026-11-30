package usage

import (
	"github.com/MoeForge/moego/ojson"
	coreusage "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
)

// Keep only known error codes and categories in historical usage. Upstream
// error messages may contain request text or account identifiers.
func displayFailureCode(code string) string {
	switch code {
	case "upstream_capacity_unavailable", "model_capacity_exceeded", "overloaded_error",
		"rate_limit_exceeded", "upstream_connection_closed", "invalid_request":
		return code
	}
	return ""
}

func displayFailureCategory(category string) string {
	switch category {
	case "stream_incomplete", "cancelled", "timeout", "dns", "tls", "connection_refused", "connection_closed", "authentication", "rate_limited", "upstream_server", "invalid_request":
		return category
	}
	return ""
}

func recordFailureCode(failure coreusage.Failure) string {
	if code := displayFailureCode(failure.Code); code != "" {
		return code
	}
	if len(failure.Body) > 0 && len(failure.Body) <= 64<<10 {
		for _, path := range []string{"error.code", "error.type", "code"} {
			if code := displayFailureCode(ojson.Get(failure.Body, path).String()); code != "" {
				return code
			}
		}
	}
	return ""
}
