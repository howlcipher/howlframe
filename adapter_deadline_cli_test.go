package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/howlcipher/howlframe/internal/bytecode"
	"github.com/howlcipher/howlframe/internal/vm"
)

func TestAdapterDeadlineCLI(t *testing.T) {
	bin := buildHowlFrameBinaryForTest(t)
	dir := t.TempDir()
	artifact := buildHFBCArtifact(t, bin, dir, "adapter", `(cli_app (print (cli_args)))`)
	for _, runner := range [][]string{{"run"}, {"run", "--target", "bc"}, {"-run-bc"}} {
		t.Run(strings.Join(runner, "/"), func(t *testing.T) {
			for _, value := range []string{"", "soon", "0s", "-1s", "30.001s"} {
				args := append(append([]string{}, runner...), "--adapter-deadline="+value, artifact)
				code, _, stderr := runCommandExitOutput(t, dir, bin, args...)
				if code != 2 || !strings.Contains(stderr, "adapter-deadline") {
					t.Fatalf("%q: exit=%d stderr=%q", value, code, stderr)
				}
			}
			for _, tc := range []struct {
				flags []string
				ms    int64
			}{
				{nil, 0},
				{[]string{"--adapter-deadline", "1ns"}, 0},
				{[]string{"--adapter-deadline", "30s", "--deadline", "5s"}, 5000},
				{[]string{"--adapter-deadline", "250ms", "--deadline", "5s"}, 5000},
			} {
				path := filepath.Join(t.TempDir(), "receipt.json")
				args := append(append([]string{}, runner...), tc.flags...)
				args = append(args, "--receipt", path, artifact, "--adapter-deadline", "31s")
				code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...)
				if code != 0 || stdout != "[--adapter-deadline 31s]\n" || stderr != "" {
					t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
				checkAdapterDeadlineReceipt(t, path, tc.ms)
			}
		})
	}
	for _, runner := range [][]string{{"run", "--target", "interpreter"}, {"run", "--target", "run"}, {"-run"}, {"-compile-bc"}} {
		args := append(append([]string{}, runner...), "--adapter-deadline", "5s", filepath.Join(dir, "adapter.howl"))
		code, stdout, stderr := runCommandExitOutput(t, dir, bin, args...)
		if code == 0 || !strings.Contains(stdout+stderr, "adapter-deadline") {
			t.Fatalf("%v: exit=%d stdout=%q stderr=%q", runner, code, stdout, stderr)
		}
	}
}

func checkAdapterDeadlineReceipt(t *testing.T, path string, want int64) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var receipt vm.ExecutionReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Limits.DeadlineMS != want {
		t.Fatalf("deadline=%d want %d", receipt.Limits.DeadlineMS, want)
	}
}

func TestAdapterDeadlineCandidateRunner(t *testing.T) {
	root, _ := parseAndPrepareProgram("candidate.howl", []byte(`(cli_app (print 1))`))
	graph := runHFIRGate(root, "candidate.howl", hfirTargetNone)
	prog, diags := compileViaModelAdapter(graph)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	var artifact bytes.Buffer
	if err := bytecode.WriteArtifact(&artifact, prog); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		budget, deadline string
		ms               int64
	}{
		{"", "", 1000},
		{"30s", "", 30000},
		{"5s", "250ms", 250},
	} {
		fs := flag.NewFlagSet("candidate", flag.ContinueOnError)
		var adapterPolicy vm.ExecutionPolicy
		fs.Var(vm.AdapterDeadlineFlag{Policy: &adapterPolicy}, "adapter-deadline", "")
		if tc.budget != "" {
			if err := fs.Parse([]string{"--adapter-deadline", tc.budget}); err != nil {
				t.Fatal(err)
			}
		}
		limits := vm.DefaultLimits
		policy, err := configureBytecodeExecutionPolicy(fs, limits.MaxInstructions, 0, limits.MaxCallDepth, limits.MaxMemoryBytes, limits.MaxFetchBodyBytes, limits.MaxExecOutputBytes, limits.MaxRequestBodyBytes, tc.deadline, adapterPolicy.AdapterDeadline, vm.DefaultMaxProcesses, 0, vm.DefaultMaxEventInstructions, vm.DefaultMaxEventMemoryBytes, vm.DefaultMaxStateBytes, "", false, false)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "receipt.json")
		if code := runBytecodeArtifact(prog, artifact.Bytes(), []string{"--adapter-deadline", "31s"}, policy, nil, path); code != 0 {
			t.Fatalf("exit=%d", code)
		}
		checkAdapterDeadlineReceipt(t, path, tc.ms)
	}
}
