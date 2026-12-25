//go:build unix

package status_api_test

import (
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/howlcipher/howlframe/internal/testutil"
)

func TestStatusAPI(t *testing.T) {
	// Compile
	artifact := filepath.Join(t.TempDir(), "status_api.hfbc")
	cmd := exec.Command("go", "run", "../../howlframe.go", "-compile-bc", "status_api.howl", "-o", artifact)
	cmd.Dir = "."
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to compile: %v", err)
	}

	env := []string{"REQUIRED_ENV=yes", "PUBLIC_CONFIG=foo"}
	t.Run("configured_port_occupied", func(t *testing.T) {
		occupied := testutil.CompileWithOccupiedPort(t, ".", "status_api.howl", "network,environment", env)
		testutil.StartAppServer(t, ".", occupied, "network,environment", "GET", "/health", env)
	})

	baseURL := testutil.StartAppServer(t, ".", artifact, "network,environment", "GET", "/health", env)

	// Test endpoints
	resp, err := http.Get(baseURL + "/health")
	if err != nil {
		t.Fatalf("health request failed: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(b), `"status":"ok"`) {
		t.Errorf("health unexpected: %s", b)
	}

	resp, err = http.Get(baseURL + "/ready")
	if err != nil {
		t.Fatalf("ready request failed: %v", err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(b), `"status":"ready"`) {
		t.Errorf("ready unexpected: %s", b)
	}

	resp, err = http.Get(baseURL + "/config")
	if err != nil {
		t.Fatalf("config request failed: %v", err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(b), `"public_config":"foo"`) {
		t.Errorf("config unexpected: %s", b)
	}

	// Test missing network
	cmdFail := exec.Command("go", "run", "../../howlframe.go", "-run-bc", "-allow-caps", "environment", artifact)
	cmdFail.Dir = "."
	out, _ := cmdFail.CombinedOutput()
	if !strings.Contains(string(out), "capability denied: network") {
		t.Errorf("expected network denied, got: %s", out)
	}
}
