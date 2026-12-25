//go:build unix

package testutil

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAppListenerURL(t *testing.T) {
	for _, address := range []string{"127.0.0.1:1", "127.0.0.1:65535"} {
		if got, err := appListenerURL(address); err != nil || got != "http://"+address {
			t.Errorf("address %q: got %q, err=%v", address, got, err)
		}
	}
	for _, address := range []string{"8080", "localhost:8080", "192.0.2.1:8080", "127.0.0.2:8080", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:bad", "127.0.0.1:+1", "[127.0.0.1]:1", "127.0.0.1:8080/path"} {
		if got, err := appListenerURL(address); err == nil || got != "" {
			t.Errorf("address %q: got %q, err=%v; expected rejection", address, got, err)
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
