package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/howlcipher/howlframe/internal/bytecode"
)

func TestAdvertisedHFBCFormatMatchesWrittenArtifact(t *testing.T) {
	binaryPath := buildHowlFrameBinaryForTest(t)
	runCLI := func(args ...string) (string, error) {
		out, err := exec.Command(binaryPath, args...).CombinedOutput()
		return string(out), err
	}

	root := t.TempDir()
	source := filepath.Join(root, "format.howl")
	artifact := filepath.Join(root, "format.hfbc")
	if err := os.WriteFile(source, []byte(`(cli_app (print "synthetic"))`), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := runCLI("build", source, "-o", artifact); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	data, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 || string(data[:4]) != "HFBC" {
		t.Fatal("missing artifact header")
	}
	format := fmt.Sprint(binary.LittleEndian.Uint32(data[4:8]))
	for _, args := range [][]string{{"--version"}, {"version"}} {
		out, err := runCLI(args...)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "HFBC format: "+format+"\n") {
			t.Fatalf("advertised format does not match written artifact%d: %s", binary.LittleEndian.Uint32(data[4:8]), out)
		}
	}
	out, err := runCLI("interop", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var descriptor struct {
		Format string `json:"hfbc_format"`
	}
	if err := json.Unmarshal([]byte(out), &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor.Format != format {
		t.Fatalf("descriptor format %s differs from artifact %s", descriptor.Format, format)
	}
}

func TestInspectArtifactHFBCFormat(t *testing.T) {
	bin := buildHowlFrameBinaryForTest(t)
	prog := &bytecode.BCProgram{Version: 1, Main: []bytecode.BCInstruction{
		{Op: bytecode.OpLoadConst, OpString: "LOAD_CONST", ValueOperand: "synthetic.txt"},
		{Op: bytecode.OpLoadConst, OpString: "LOAD_CONST", ValueOperand: "synthetic"},
		{Op: bytecode.OpWriteFile, OpString: "WRITE_FILE"},
	}}
	encodeLegacy := func(program *bytecode.BCProgram) []byte {
		t.Helper()
		var payload, legacy bytes.Buffer
		if err := gob.NewEncoder(&payload).Encode(program); err != nil {
			t.Fatal(err)
		}
		legacy.WriteString(bytecode.ArtifactMagic)
		for _, value := range []uint32{1, uint32(payload.Len())} {
			if err := binary.Write(&legacy, binary.LittleEndian, value); err != nil {
				t.Fatal(err)
			}
		}
		sum := sha256.Sum256(payload.Bytes())
		legacy.Write(sum[:])
		legacy.Write(payload.Bytes())
		return legacy.Bytes()
	}
	legacy := encodeLegacy(prog)
	var current bytes.Buffer
	if err := bytecode.WriteArtifact(&current, prog); err != nil {
		t.Fatal(err)
	}
	invalid := &bytecode.BCProgram{Version: 1, Main: []bytecode.BCInstruction{
		{OpString: "DOES_NOT_EXIST"},
	}}
	var invalidCurrent bytes.Buffer
	if err := bytecode.WriteArtifact(&invalidCurrent, invalid); err != nil {
		t.Fatal(err)
	}
	invalidLegacy := encodeLegacy(invalid)
	doc, err := os.ReadFile("docs/cli.md")
	if err != nil {
		t.Fatal(err)
	}

	corrupt := bytes.Clone(current.Bytes())
	corrupt[len(corrupt)-1] ^= 1
	badMagic := bytes.Clone(current.Bytes())
	badMagic[0] = 'X'
	badVersion := bytes.Clone(current.Bytes())
	binary.LittleEndian.PutUint32(badVersion[4:8], 3)
	oversized := bytes.Clone(current.Bytes())
	binary.LittleEndian.PutUint32(oversized[8:12], bytecode.MaxArtifactPayloadSize+1)
	legacyMislabeled := bytes.Clone(legacy)
	binary.LittleEndian.PutUint32(legacyMislabeled[4:8], 2)
	currentMislabeled := bytes.Clone(current.Bytes())
	binary.LittleEndian.PutUint32(currentMislabeled[4:8], 1)
	legacyCorrupt := bytes.Clone(legacy)
	legacyCorrupt[len(legacyCorrupt)-1] ^= 1
	for _, tt := range []struct {
		name   string
		data   []byte
		format string
		reason string
	}{
		{"legacy", legacy, "1", ""},
		{"current", current.Bytes(), "2", ""},
		{"legacy-invalid-program", invalidLegacy, "", "structurally invalid bytecode program: main: instruction 0: unknown opcode"},
		{"current-invalid-program", invalidCurrent.Bytes(), "", "structurally invalid bytecode program: main: instruction 0: unknown opcode"},
		{"truncated", current.Bytes()[:4], "", "truncated artifact"},
		{"corrupt", corrupt, "", "artifact integrity checksum mismatch or corrupted payload"},
		{"legacy-corrupt", legacyCorrupt, "", "artifact integrity checksum mismatch or corrupted payload"},
		{"legacy-mislabeled-as-current", legacyMislabeled, "", "artifact integrity checksum mismatch or corrupted payload"},
		{"current-mislabeled-as-legacy", currentMislabeled, "", "artifact integrity checksum mismatch or corrupted payload"},
		{"magic", badMagic, "", "invalid artifact magic identifier"},
		{"version", badVersion, "", "unsupported artifact version: expected 1 or 2, got 3"},
		{"oversized", oversized, "", "artifact payload exceeds trusted maximum size"},
		{"trailing", append(bytes.Clone(current.Bytes()), 0), "", "artifact integrity checksum mismatch or corrupted payload"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "test.hfbc")
			if err := os.WriteFile(path, tt.data, 0600); err != nil {
				t.Fatal(err)
			}
			var previous []byte
			for _, args := range [][]string{{"inspect", "--caps", path}, {"-required-caps", path}} {
				cmd := exec.Command(bin, args...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if tt.reason != "" {
					exit, ok := err.(*exec.ExitError)
					if !ok || exit.ExitCode() != 1 {
						t.Fatalf("expected exit 1, got %v: %s", err, out)
					}
					if !strings.Contains(string(out), "Cannot parse bytecode: "+tt.reason) || strings.Contains(string(out), "hfbc_format") {
						t.Fatalf("unexpected diagnostic: %s", out)
					}
				} else {
					if err != nil {
						t.Fatalf("inspect: %v: %s", err, out)
					}
					var report struct {
						bytecode.Report
						Format string `json:"hfbc_format"`
					}
					if err := json.Unmarshal(out, &report); err != nil {
						t.Fatal(err)
					}
					if report.Format != tt.format {
						t.Fatalf("format = %q, want %q", report.Format, tt.format)
					}
					if tt.format == "2" && !bytes.Contains(doc, bytes.TrimSpace(out)) {
						t.Fatalf("CLI reference lacks current capability report example: %s", out)
					}
					if !reflect.DeepEqual(report.Capabilities, []string{"filesystem"}) {
						t.Fatalf("unexpected filesystem requirement: %s", out)
					}
					if !reflect.DeepEqual(report.Report, bytecode.RequiredCapabilities(prog)) {
						t.Fatalf("unexpected capability report: %s", out)
					}
				}
				if previous != nil && !bytes.Equal(previous, out) {
					t.Fatal("inspection entry points differ")
				}
				previous = out
			}
			if _, err := os.Stat(filepath.Join(dir, "synthetic.txt")); !os.IsNotExist(err) {
				t.Fatalf("inspection executed or stat failed: %v", err)
			}
			if tt.reason == "" {
				// Verify that the fixture can actually write the marker when run.
				cmd := exec.Command(bin, "run", "--allow-caps", "filesystem:write=.", path)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("run fixture: %v: %s", err, out)
				}
				marker, err := os.ReadFile(filepath.Join(dir, "synthetic.txt"))
				if err != nil || string(marker) != "synthetic" {
					t.Fatalf("fixture marker = %q, err = %v", marker, err)
				}
			}
		})
	}
}
