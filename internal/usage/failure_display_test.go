package usage

import (
	coreusage "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
	"testing"
)

func TestFailureDisplayKeepsOnlyKnownCodes(t *testing.T) {
	failure := coreusage.Failure{Body: `{"error":{"type":"overloaded_error","message":"private"}}`}
	if got := recordFailureCode(failure); got != "overloaded_error" {
		t.Fatal(got)
	}
	failure.Body = `{"error":{"code":"private"}}`
	if got := recordFailureCode(failure); got != "" {
		t.Fatal(got)
	}
	event := normalizeStoredEvent(storedEvent{Detail: RequestDetail{Failed: true, FailureCategory: "private", FailureCode: "private"}})
	if event.Detail.FailureCategory != "" || event.Detail.FailureCode != "" {
		t.Fatal("unknown diagnostic survived import")
	}
}
