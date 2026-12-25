package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/howlcipher/howlframe/internal/ast"
)

func TestInvalidResourceLimitExitStatus(t *testing.T) {
	bin := buildHowlFrameBinaryForTest(t)
	dir := t.TempDir()
	artifact := buildHFBCArtifact(t, bin, dir, "limits", `(cli_app (print 42))`)
	source := filepath.Join(dir, "limits.howl")
	type limitCase struct {
		name, value, modern, legacy string
	}
	limits := []limitCase{
		{"max-instructions", "0", "must be greater than zero", "must be greater than zero; unlimited execution is not supported"},
		{"max-instructions", "-1", "must be greater than zero", "must be greater than zero; unlimited execution is not supported"},
		{"max-call-depth", "0", "must be greater than zero", "must be greater than zero; unlimited recursion is not supported"},
		{"max-call-depth", "-1", "must be greater than zero", "must be greater than zero; unlimited recursion is not supported"},
		{"max-startup-instructions", "-1", "must not be negative", ""},
		{"max-exec-millis", "-1", "must not be negative", ""},
		{"max-processes", "0", "must be greater than zero; unlimited processes are not supported", ""},
		{"max-processes", "-1", "must be greater than zero; unlimited processes are not supported", ""},
		{"deadline", "0s", "must be greater than zero", ""},
		{"deadline", "-1s", "must be greater than zero", ""},
		{"deadline", "invalid", `invalid duration: time: invalid duration "invalid"`, ""},
		{"deadline", "listen-host", `invalid duration: time: invalid duration "listen-host"`, ""},
	}
	for _, name := range []string{"max-memory-bytes", "max-fetch-bytes", "max-exec-output-bytes", "max-request-bytes", "max-event-instructions", "max-event-memory-bytes", "max-state-bytes"} {
		for _, value := range []string{"0", "-1"} {
			limits = append(limits, limitCase{name, value, "must be greater than zero; unlimited resource usage is not supported", ""})
		}
	}
	for _, runner := range []struct {
		name, input        string
		args               []string
		legacy, restricted bool
	}{
		{"source", source, []string{"run"}, false, false},
		{"artifact", artifact, []string{"run"}, false, false},
		{"bc-alias", artifact, []string{"run", "--target", "bc"}, false, false},
		{"interpreter", source, []string{"run", "--target", "interpreter"}, false, false},
		{"run-alias", source, []string{"run", "--target", "run"}, false, false},
		{"legacy-bytecode", artifact, []string{"-run-bc"}, true, false},
		{"legacy-interpreter", source, []string{"-run"}, true, true},
	} {
		t.Run(runner.name, func(t *testing.T) {
			for _, limit := range limits {
				t.Run(limit.name+"/"+limit.value, func(t *testing.T) {
					args := append(append([]string{}, runner.args...), "--"+limit.name, limit.value, runner.input)
					code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...)
					want := "-" + limit.name + " " + limit.modern
					if runner.legacy {
						if limit.legacy != "" {
							want = "-" + limit.name + " " + limit.legacy
						}
						if runner.restricted {
							want = fmt.Sprintf("-%s applies only when a program runs (with -run-bc); to run %s with it, use: howlframe run --%s <value> %s", limit.name, source, limit.name, source)
						}
						encoded, err := json.Marshal(ast.ErrorOutput{Reason: want})
						if err != nil {
							t.Fatal(err)
						}
						if code != 2 || stdout != string(encoded)+"\n" || stderr != "" {
							t.Errorf("exit=%d stdout=%q stderr=%q; want exit 2 stdout=%s", code, stdout, stderr, encoded)
						}
					} else if code != 2 || stdout != "" || stderr != want+"\n" {
						t.Errorf("exit=%d stdout=%q stderr=%q; want exit 2 stderr=%q", code, stdout, stderr, want)
					}
				})
			}
			for _, limit := range limits {
				if limit.name == "deadline" || limit.value != "-1" {
					continue
				}
				for _, value := range []string{"invalid", "99999999999999999999999999999"} {
					t.Run(limit.name+"/"+value, func(t *testing.T) {
						args := append(append([]string{}, runner.args...), "--"+limit.name, value, runner.input)
						code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...)
						if code != 2 || strings.Contains(stdout, "42\n") || !strings.Contains(stderr, "invalid value") || !strings.Contains(stderr, limit.name) {
							t.Errorf("parse error: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
						}
					})
				}
			}
			args := append(append([]string{}, runner.args...), runner.input)
			if code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...); code != 0 || stdout != "42\n" || stderr != "" {
				t.Errorf("default execution: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			args = append(append([]string{}, runner.args...), runner.input, "--deadline", "-1s")
			if code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...); code != 0 || stdout != "42\n" || stderr != "" {
				t.Errorf("resource flag after input belongs to program argv: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if runner.restricted {
				args = append(append([]string{}, runner.args...), "--max-instructions", "5000", runner.input)
				code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...)
				if code != 1 || !strings.Contains(stdout, "applies only when a program runs") || stderr != "" {
					t.Errorf("valid unsupported limit: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
			}
			if !runner.restricted {
				args = append(append([]string{}, runner.args...), "--max-startup-instructions", "0", "--max-exec-millis", "0", runner.input)
				if code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...); code != 0 || stdout != "42\n" || stderr != "" {
					t.Errorf("zero sentinel execution: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
			}
		})
	}
}

func TestResourceLimitDiagnosticPrecedence(t *testing.T) {
	bin := buildHowlFrameBinaryForTest(t)
	dir := t.TempDir()
	artifact := buildHFBCArtifact(t, bin, dir, "precedence", `(cli_app (print 42))`)
	source := filepath.Join(dir, "precedence.howl")
	for _, tc := range []struct {
		name      string
		args      []string
		code      int
		firstFlag string
	}{
		{"access-log", []string{"--access-log", "--deadline", "-1s"}, 2, "access-log"},
		{"timing-log", []string{"--deadline", "-1s", "--timing-log"}, 2, "timing-log"},
		{"listen-host", []string{"--listen-host", "127.0.0.1", "--deadline", "-1s"}, 2, "listen-host"},
		{"invalid-listen-host", []string{"--listen-host", "localhost", "--deadline", "-1s"}, 2, "listen-host"},
		{"valid-limit", []string{"--max-instructions", "5000", "--deadline", "-1s"}, 2, "max-instructions"},
		{"valid-limit-and-invalid-host", []string{"--max-instructions", "5000", "--listen-host", "localhost"}, 1, "max-instructions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(append([]string{"-run"}, tc.args...), source)
			code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...)
			want := fmt.Sprintf("-%s applies only when a program runs (with -run-bc); to run %s with it, use: howlframe run --%s <value> %s", tc.firstFlag, source, tc.firstFlag, source)
			encoded, err := json.Marshal(ast.ErrorOutput{Reason: want})
			if err != nil {
				t.Fatal(err)
			}
			if code != tc.code || stdout != string(encoded)+"\n" || stderr != "" {
				t.Errorf("exit=%d stdout=%q stderr=%q; want exit %d stdout=%s", code, stdout, stderr, tc.code, encoded)
			}
		})
	}
	const hostDiagnostic = "--listen-host must be an IP literal"
	encoded, err := json.Marshal(ast.ErrorOutput{Reason: hostDiagnostic})
	if err != nil {
		t.Fatal(err)
	}
	const deadlineDiagnostic = "-deadline must be greater than zero"
	deadlineEncoded, err := json.Marshal(ast.ErrorOutput{Reason: deadlineDiagnostic})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"legacy-bytecode", []string{"-run-bc", "--listen-host", "localhost", artifact}, 1, string(encoded) + "\n", ""},
		{"bytecode", []string{"run", "--listen-host", "localhost", artifact}, 2, "", hostDiagnostic + "\n"},
		{"legacy-bytecode-invalid-limit", []string{"-run-bc", "--listen-host", "localhost", "--deadline", "-1s", artifact}, 2, string(deadlineEncoded) + "\n", ""},
		{"bytecode-invalid-limit", []string{"run", "--listen-host", "localhost", "--deadline", "-1s", artifact}, 2, "", deadlineDiagnostic + "\n"},
		{"interpreter", []string{"run", "--target", "interpreter", "--listen-host", "localhost", source}, 0, "42\n", ""},
		{"interpreter-alias", []string{"run", "--target", "run", "--listen-host", "localhost", source}, 0, "42\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCommandExitOutput(t, dir, bin, tc.args...)
			if code != tc.code || stdout != tc.stdout || stderr != tc.stderr {
				t.Errorf("exit=%d stdout=%q stderr=%q; want exit %d stdout=%q stderr=%q", code, stdout, stderr, tc.code, tc.stdout, tc.stderr)
			}
		})
	}
}
