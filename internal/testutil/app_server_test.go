package testutil

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEphemeralServingRequiresOneServingCall(t *testing.T) {
	const call = "err := server.ListenAndServe()\n"
	got, err := ephemeralServing(call)
	if err != nil || strings.Contains(got, "ListenAndServe") || !strings.Contains(got, `net.Listen("tcp", "127.0.0.1:0")`) {
		t.Fatalf("overlay not applied: %v %s", err, got)
	}
	for _, source := range []string{"", call + call} {
		if _, err := ephemeralServing(source); err == nil || !strings.Contains(err.Error(), "update test overlay") {
			t.Errorf("source %q: got error %v", source, err)
		}
	}
}

func TestWithServerPortRequiresOneLiteralPort(t *testing.T) {
	got, err := withServerPort("(http_server 8091\n  (route \"/8091\"))", "45678")
	if err != nil || got != "(http_server 45678\n  (route \"/8091\"))" {
		t.Fatalf("port not replaced: %v %s", err, got)
	}
	for _, source := range []string{"", "(http_server port)", "(http_server 1)(http_server 2)"} {
		if _, err := withServerPort(source, "45678"); err == nil {
			t.Errorf("source %q: expected an error", source)
		}
	}
}

// A server that exits early must be reported with its log, and cleanup must
// still finish although the exit was already observed.
func TestStartAppServerReportsEarlyExit(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.hfbc")
	finished := t.Run("start", func(t *testing.T) {
		url, err := startAppServer(t, ".", missing, "network", "GET", "/", nil)
		if err == nil || url != "" || !strings.Contains(err.Error(), "server exited") || !strings.Contains(err.Error(), "missing.hfbc") {
			t.Errorf("got url=%q err=%v", url, err)
		}
	})
	if !finished {
		t.Error("early exit was not reported cleanly")
	}
}
