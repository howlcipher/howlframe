package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A runner can narrow the listener to loopback. A serial server must still
// correlate and log a request rejected before entering the application's VM.
func TestLoopbackListenerAndTruncatedUpload(t *testing.T) {
	binary := buildHowlFrameBinaryForTest(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	dir := t.TempDir()
	program := fmt.Sprintf(`(http_server %d (serialize_requests)
  (route "/" (lambda (req) (let (body (req_body req)) (res_json 200 (dict ("status" "ok")))))))`, port)
	artifact := buildHFBCArtifact(t, binary, dir, "server", program)
	for _, host := range []string{"localhost", "127.0.0.1:8080", "not-an-address"} {
		out, err := exec.Command(binary, "run", "--listen-host", host, artifact).CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 2 || !strings.Contains(string(out), "IP literal") {
			t.Fatalf("invalid host %q: %v: %s", host, err, out)
		}
	}
	logPath := filepath.Join(dir, "server.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	cmd := exec.Command(binary, "run", "--allow-caps", "network", "--listen-host", "127.0.0.1", "--access-log", artifact)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address := fmt.Sprintf("127.0.0.1:%d", port)
	ready := false
	for attempt := 0; attempt < 100; attempt++ {
		conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			ready = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		t.Fatal("loopback listener not ready")
	}
	// 127.0.0.2 also belongs to loopback, but must not be included by a
	// listener restricted to exactly 127.0.0.1.
	if conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.2:%d", port), time.Second); err == nil {
		conn.Close()
		t.Fatal("listener bound beyond the requested IP")
	}
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: local\r\nContent-Length: 100\r\nConnection: close\r\n\r\n{}")
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	id := response.Header.Get("X-Request-Id")
	if response.StatusCode != 400 || body.Error.Code != "invalid_json" || body.Error.Message == "" ||
		!regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) || body.Error.RequestID != id {
		t.Fatalf("uncorrelated or unsafe rejection: status=%d id=%q body=%+v", response.StatusCode, id, body)
	}
	for attempt := 0; attempt < 100; attempt++ {
		data, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "access method=POST path=/ status=400 ") && strings.Contains(string(data), "request_id="+id) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("pre-handler rejection was omitted from access log")
}

func TestEphemeralHTTPListener(t *testing.T) {
	binary := buildHowlFrameBinaryForTest(t)
	dir := t.TempDir()
	artifact := buildHFBCArtifact(t, binary, dir, "ephemeral", `(http_server 8080
  (serialize_requests)
  (route "/" (lambda (req) (let (body (req_body req)) (res 200 "text/plain" "ready"))))
  (route "/denied" (lambda (req) (do (store_open kv "memory://denied") (res 200 "text/plain" "unexpected")))))`)
	source := filepath.Join(dir, "ephemeral.howl")
	type runningServer struct {
		address    string
		stderrPath string
	}
	start := func(t *testing.T, host, target, input string) runningServer {
		t.Helper()
		cmd := exec.Command(binary, "run", "--target", target, "--allow-caps", "network",
			"--listen-host", host, "--ephemeral-http-listener", input)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		stderr, err := os.CreateTemp(dir, "stderr-*.log")
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stderr = stderr
		t.Cleanup(func() { _ = stderr.Close() })
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		lines := make(chan string, 1)
		go func() {
			scanner := bufio.NewScanner(stdout)
			if scanner.Scan() {
				lines <- scanner.Text()
			}
			close(lines)
		}()
		select {
		case line := <-lines:
			address, ok := strings.CutPrefix(line, "Listening on ")
			boundHost, port, err := net.SplitHostPort(address)
			portNumber, portErr := strconv.Atoi(port)
			if !ok || err != nil || boundHost != host || portErr != nil || portNumber < 1 || portNumber > 65535 || address != net.JoinHostPort(host, port) {
				t.Fatalf("invalid readiness line %q", line)
			}
			return runningServer{address: address, stderrPath: stderr.Name()}
		case <-time.After(10 * time.Second):
			t.Fatal("server startup timed out")
			return runningServer{}
		}
	}
	first := start(t, "127.0.0.1", "bytecode", source)
	second := start(t, "127.0.0.1", "bc", artifact)
	if first.address == second.address {
		t.Fatalf("concurrent listeners share address %s", first.address)
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	check := func(t *testing.T, server runningServer) {
		t.Helper()
		address := server.address
		response, err := client.Get("http://" + address + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 || string(body) != "ready" {
			t.Fatalf("response from %s: %d %q %v", address, response.StatusCode, body, err)
		}
		response, err = client.Get("http://" + address + "/denied")
		if err != nil {
			t.Fatal(err)
		}
		body, err = io.ReadAll(response.Body)
		response.Body.Close()
		requestID := response.Header.Get("X-Request-Id")
		if err != nil || response.StatusCode != 500 || strings.Contains(string(body), "CAPABILITY_DENIED") || requestID == "" {
			t.Fatalf("handler failure from %s: %d %q %v", address, response.StatusCode, body, err)
		}
		// The fault is logged before the response is written. Require the same
		// request ID and the actual failed opcode, not merely any handler fault.
		log, err := os.ReadFile(server.stderrPath)
		if err != nil {
			t.Fatal(err)
		}
		prefix := "fault request_id=" + requestID + " method=GET path=/denied error="
		var denied bool
		for _, line := range strings.Split(string(log), "\n") {
			if payload, ok := strings.CutPrefix(line, prefix); ok {
				var fault struct {
					Code   string `json:"code"`
					Opcode string `json:"opcode"`
				}
				if err := json.Unmarshal([]byte(payload), &fault); err != nil {
					t.Fatal(err)
				}
				denied = fault.Code == "CAPABILITY_DENIED" && fault.Opcode == "STORE_OPEN"
				break
			}
		}
		if !denied {
			t.Fatalf("missing correlated capability denial for request %s: %s", requestID, log)
		}
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(conn, "POST / HTTP/1.1\r\nHost: local\r\nContent-Length: 100\r\nConnection: close\r\n\r\n{}"); err != nil {
			t.Fatal(err)
		}
		if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
			t.Fatal(err)
		}
		response, err = http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 400 || response.Header.Get("X-Request-Id") == "" {
			t.Fatalf("truncated request from %s: %d", address, response.StatusCode)
		}
	}
	check(t, first)
	check(t, second)
	t.Run("IPv6 loopback", func(t *testing.T) {
		probe, err := net.Listen("tcp6", "[::1]:0")
		if err != nil {
			t.Skipf("IPv6 loopback is unavailable: %v", err)
		}
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
		check(t, start(t, "::1", "bytecode", source))
	})
}

// Bound negative cases even if a regression accidentally starts a server.
func runEphemeralFailure(t *testing.T, binary string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, args...).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("runner did not exit: %s", out)
	}
	if err == nil {
		return 0, string(out)
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatal(err)
	}
	return exit.ExitCode(), string(out)
}

func TestEphemeralListenerRejections(t *testing.T) {
	binary := buildHowlFrameBinaryForTest(t)
	dir := t.TempDir()
	source := mustWriteFile(t, dir, "server.howl", `(http_server 8080 (route "/" (lambda (req) (res 200 "text/plain" "ok"))))`)
	for _, tc := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"missing host", nil, "loopback"},
		{"wildcard", []string{"--listen-host", "0.0.0.0"}, "loopback"},
		{"IPv6 wildcard", []string{"--listen-host", "::"}, "loopback"},
		{"host and port", []string{"--listen-host", "127.0.0.1:0"}, "loopback"},
		{"hostname", []string{"--listen-host", "localhost"}, "loopback"},
		{"external", []string{"--listen-host", "192.0.2.1"}, "loopback"},
		{"interpreter", []string{"--target", "interpreter", "--listen-host", "127.0.0.1"}, "bytecode"},
		{"interpreter alias", []string{"--target", "run", "--listen-host", "127.0.0.1"}, "bytecode"},
		{"unknown target", []string{"--target", "go", "--listen-host", "127.0.0.1"}, "bytecode"},
		{"replay", []string{"--listen-host", "127.0.0.1", "--replay", "events.jsonl"}, "replay"},
		{"receipt", []string{"--listen-host", "127.0.0.1", "--receipt", filepath.Join(dir, "receipt.json")}, "receipt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"run", "--ephemeral-http-listener", "--allow-caps", "network"}, tc.flags...)
			code, output := runEphemeralFailure(t, binary, append(args, source)...)
			if code != 2 || strings.Contains(output, "Listening on ") || !strings.Contains(output, tc.want) {
				t.Fatalf("exit=%d output=%q", code, output)
			}
		})
	}
	for _, mode := range []string{"-run-bc", "-run", "build", "check"} {
		t.Run(mode, func(t *testing.T) {
			code, output := runEphemeralFailure(t, binary, mode, "--ephemeral-http-listener", source)
			if code == 0 || !strings.Contains(output, "ephemeral-http-listener") || strings.Contains(output, "Listening on ") {
				t.Fatalf("exit=%d output=%q", code, output)
			}
		})
	}
	// Parsed loopback IP semantics include the IPv6 and IPv4-mapped forms.
	for _, host := range []string{"::1", "::ffff:127.0.0.1", "127.0.0.2"} {
		code, output := runEphemeralFailure(t, binary, "run", "--ephemeral-http-listener", "--listen-host", host, source)
		if code != 1 || !strings.Contains(output, "CAPABILITY_DENIED") || strings.Contains(output, "Listening on ") {
			t.Fatalf("host %s: exit=%d output=%q", host, code, output)
		}
	}
}

func TestEphemeralListenerPreservesPortAndAuthorityValidation(t *testing.T) {
	binary := buildHowlFrameBinaryForTest(t)
	dir := t.TempDir()
	for _, tc := range []struct {
		name, port, caps, want string
	}{
		{"literal zero", "0", "network", "port"},
		{"literal too large", "65536", "network", "port"},
		{"dynamic zero", "(+ 0 0)", "network", "1..65535"},
		{"dynamic too large", "(+ 65535 1)", "network", "1..65535"},
		{"denied", "8080", "", "CAPABILITY_DENIED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := mustWriteFile(t, dir, "invalid.howl", fmt.Sprintf(`(http_server %s (route "/" (lambda (req) (res 200 "text/plain" "ok"))))`, tc.port))
			code, output := runEphemeralFailure(t, binary, "run", "--ephemeral-http-listener", "--listen-host", "127.0.0.1", "--allow-caps", tc.caps, source)
			if code != 1 || strings.Contains(output, "Listening on ") || !strings.Contains(output, tc.want) {
				t.Fatalf("exit=%d output=%q", code, output)
			}
		})
	}
}

func TestHTTPListenerBindFailureReportsConfiguredPort(t *testing.T) {
	binary := buildHowlFrameBinaryForTest(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	dir := t.TempDir()
	artifact := buildHFBCArtifact(t, binary, dir, "occupied", fmt.Sprintf(`(http_server %d (route "/" (lambda (req) (res 200 "text/plain" "ok"))))`, port))
	source := filepath.Join(dir, "occupied.howl")
	for _, tc := range []struct {
		mode, input string
	}{
		{"run", source},
		{"run", artifact},
		{"-run-bc", artifact},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		stdout, err := exec.CommandContext(ctx, binary, tc.mode, "--listen-host", "127.0.0.1", "--allow-caps", "network", tc.input).Output()
		cancel()
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 1 {
			t.Fatalf("%s %s: want exit 1, got %v stdout=%q", tc.mode, tc.input, err, stdout)
		}
		if want := fmt.Sprintf("Listening on %d\n", port); string(stdout) != want {
			t.Errorf("%s %s: stdout=%q, want %q", tc.mode, tc.input, stdout, want)
		}
		var failure struct {
			Code    string `json:"code"`
			Opcode  string `json:"opcode"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(exit.Stderr, &failure); err != nil || failure.Code != "IO_ERROR" || failure.Opcode != "HTTP_SERVER_SERVE" || !strings.Contains(failure.Message, "http listen failed") || !strings.Contains(failure.Message, "address already in use") {
			t.Errorf("%s %s: unexpected stderr=%q, err=%v", tc.mode, tc.input, exit.Stderr, err)
		}
	}
}
