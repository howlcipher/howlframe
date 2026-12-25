package testutil

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// appStartTimeout covers an uncached Go build on a loaded host. A server that
// exits is reported immediately, so only a hung start waits this long.
const appStartTimeout = 2 * time.Minute

var serverPort = regexp.MustCompile(`(\(http_server\s+)\d+`)

// withServerPort returns application source with its one literal port replaced.
func withServerPort(source, port string) (string, error) {
	if n := len(serverPort.FindAllString(source, -1)); n != 1 {
		return "", fmt.Errorf("application source has %d literal http_server ports, want 1", n)
	}
	return serverPort.ReplaceAllString(source, "${1}"+port), nil
}

// CompileWithOccupiedPort reproduces the fixed port conflict and returns the
// conflicting bytecode. It compiles a copy of source whose port belongs to a
// listener this test already owns, then requires that bytecode to fail to bind
// without the test overlay. The listener stays open until the test ends, so the
// result never depends on who holds the application's real port.
func CompileWithOccupiedPort(t *testing.T, workDir, source, caps string, env []string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(workDir, source))
	if err != nil {
		t.Fatal(err)
	}
	moved, err := withServerPort(string(original), port)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	copied := filepath.Join(dir, filepath.Base(source))
	if err := os.WriteFile(copied, []byte(moved), 0600); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(dir, "occupied.hfbc")
	if out, err := runHowlFrame(workDir, nil, "-compile-bc", copied, "-o", artifact); err != nil {
		t.Fatalf("compile with occupied port: %v, out: %s", err, out)
	}
	out, err := runHowlFrame(workDir, env, "-run-bc", "-allow-caps", caps, artifact)
	if err == nil || !strings.Contains(out, "address already in use") {
		t.Fatalf("expected conflict on port %s, got err=%v out=%s", port, err, out)
	}
	return artifact
}

// runHowlFrame runs the unmodified CLI and kills its process group on timeout.
func runHowlFrame(workDir string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), appStartTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", append([]string{"run", "../../howlframe.go"}, args...)...)
	cmd.Dir = workDir
	cmd.Env = append(cmd.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// ephemeralServing replaces the VM's single serving call with one that binds
// loopback port zero, reports the address, and serves on that same listener.
func ephemeralServing(source string) (string, error) {
	const original = "err := server.ListenAndServe()"
	const replacement = `listener, err := net.Listen("tcp", "127.0.0.1:0")
 if err == nil {
 fmt.Fprintln(vm.Out, "Test listener: "+listener.Addr().String())
 err = server.Serve(listener)
 }`
	if n := strings.Count(source, original); n != 1 {
		return "", fmt.Errorf("VM serving implementation changed (%d serving calls, want 1); update test overlay", n)
	}
	return strings.Replace(source, original, replacement, 1), nil
}

// StartAppServer runs standalone bytecode with a test-only VM overlay.
// The server owns its ephemeral listener from allocation through serving.
func StartAppServer(t *testing.T, workDir, artifact, caps, method, path string, env []string) string {
	t.Helper()
	url, err := startAppServer(t, workDir, artifact, caps, method, path, env)
	if err != nil {
		t.Fatal(err)
	}
	return url
}

// startAppServer returns an error when the server exits or never becomes ready.
func startAppServer(t *testing.T, workDir, artifact, caps, method, path string, env []string) (string, error) {
	t.Helper()
	vmPath, err := filepath.Abs(filepath.Join(workDir, "../../internal/vm/vm.go"))
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(vmPath)
	if err != nil {
		t.Fatal(err)
	}
	overlaid, err := ephemeralServing(string(source))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	patched := filepath.Join(dir, "vm.go")
	if err := os.WriteFile(patched, []byte(overlaid), 0600); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{vmPath: patched}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "server.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command("go", "run", "-overlay="+overlay, "../../howlframe.go", "-run-bc", "-allow-caps", caps, artifact)
	cmd.Dir = workDir
	cmd.Env = append(cmd.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var exitErr error
	go func() { exitErr = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		http.DefaultClient.CloseIdleConnections()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	})
	client := &http.Client{Timeout: 500 * time.Millisecond}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(appStartTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			output, _ := os.ReadFile(logPath)
			return "", fmt.Errorf("server exited: %v; log: %s", exitErr, output)
		default:
		}
		output, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(output), "\n")
		for _, line := range lines[:len(lines)-1] {
			if !strings.HasPrefix(line, "Test listener: ") {
				continue
			}
			url := "http://" + strings.TrimPrefix(line, "Test listener: ")
			req, err := http.NewRequest(method, url+path, strings.NewReader("{}"))
			if err != nil {
				continue
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return url, nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	output, _ := os.ReadFile(logPath)
	return "", fmt.Errorf("server did not become ready: %s", output)
}
