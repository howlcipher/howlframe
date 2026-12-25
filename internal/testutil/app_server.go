//go:build unix

package testutil

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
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
// with the default listener policy. The listener stays open until the test ends,
// so the result never depends on who holds the application's real port.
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
	out, err := runHowlFrame(workDir, env, "run", "--allow-caps", caps, "--listen-host", "127.0.0.1", artifact)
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

// StartAppServer runs standalone bytecode using the runner's ephemeral HTTP listener.
// The server owns its listener from allocation through serving.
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
	dir := t.TempDir()
	logPath := filepath.Join(dir, "stdout.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	stderrPath := filepath.Join(dir, "stderr.log")
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	cmd := exec.Command("go", "run", "../../howlframe.go", "run", "--allow-caps", caps,
		"--listen-host", "127.0.0.1", "--ephemeral-http-listener", artifact)
	cmd.Dir = workDir
	cmd.Env = append(cmd.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = log, stderr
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
			errors, _ := os.ReadFile(stderrPath)
			return "", fmt.Errorf("server exited: %v; stdout: %s; stderr: %s", exitErr, output, errors)
		default:
		}
		output, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(output), "\n")
		for _, line := range lines[:len(lines)-1] {
			address, ok := strings.CutPrefix(line, "Listening on ")
			if !ok {
				continue
			}
			url, err := appListenerURL(address)
			if err != nil {
				return "", err
			}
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
	errors, _ := os.ReadFile(stderrPath)
	return "", fmt.Errorf("server did not become ready: stdout: %s; stderr: %s", output, errors)
}

// appListenerURL only accepts the address requested from the runner and a
// nonzero TCP port, avoiding readiness requests to any other host.
func appListenerURL(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	portNumber, portErr := strconv.Atoi(port)
	if err != nil || host != "127.0.0.1" || portErr != nil || portNumber < 1 || portNumber > 65535 || address != net.JoinHostPort(host, strconv.Itoa(portNumber)) {
		return "", fmt.Errorf("invalid loopback listener address %q", address)
	}
	return "http://" + net.JoinHostPort(host, port), nil
}
