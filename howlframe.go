package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/howlcipher/howlframe/internal/agent"
	"github.com/howlcipher/howlframe/internal/ast"
	"github.com/howlcipher/howlframe/internal/backend/gogen"
	"github.com/howlcipher/howlframe/internal/backend/javascript"
	"github.com/howlcipher/howlframe/internal/backend/wasm"
	"github.com/howlcipher/howlframe/internal/backend/wasmgc"
	"github.com/howlcipher/howlframe/internal/bytecode"
	"github.com/howlcipher/howlframe/internal/capability"
	"github.com/howlcipher/howlframe/internal/checker"
	"github.com/howlcipher/howlframe/internal/construct"
	"github.com/howlcipher/howlframe/internal/hfir"
	"github.com/howlcipher/howlframe/internal/ir"
	"github.com/howlcipher/howlframe/internal/lexer"
	"github.com/howlcipher/howlframe/internal/masking"
	"github.com/howlcipher/howlframe/internal/moduleapi"
	"github.com/howlcipher/howlframe/internal/optimization"
	"github.com/howlcipher/howlframe/internal/parser"
	"github.com/howlcipher/howlframe/internal/verification"
	"github.com/howlcipher/howlframe/internal/vm"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const Version = "0.4.0"

// HFBCFormatVersion advertises the envelope this compiler writes, not the
// BCProgram instruction-set version or every legacy envelope it can read.
var HFBCFormatVersion = strconv.FormatUint(uint64(bytecode.ArtifactVersion), 10)

func init() {
	gob.Register(float64(0))
	gob.Register("")
}

func main() {
	if len(os.Args) > 1 {
		cmd := os.Args[1]
		if !strings.HasPrefix(cmd, "-") && (cmd == "inspect" || cmd == "check" || cmd == "build" || cmd == "run" || cmd == "version" || cmd == "help" || cmd == "interop" || cmd == "agent") {
			runSubcommand()
			return
		}
		if cmd == "--version" {
			fmt.Printf("HowlFrame %s\nHFBC format: %s\n", Version, HFBCFormatVersion)
			return
		}
	}

	outDir := flag.String("o", "", "output directory, or exact artifact file after input with -compile-bc or -compile-wasm")
	runMode := flag.Bool("run", false, "interpret and execute a cli_app script directly (Phase 1 of improvement #49: no Go/JS text generated, no go build/go run invoked)")
	compileBc := flag.Bool("compile-bc", false, "compile AST to a bytecode artifact")
	compileHfirBc := flag.Bool("compile-hfir-bc", false, "EXPERIMENTAL: compile directly from semantic HFIR to a bytecode artifact")
	hfirAdapterRoundTrip := flag.Bool("hfir-adapter-roundtrip", false, "EXPERIMENTAL (with -compile-hfir-bc): route the HFIR graph through the model-adapter JSON transport (encode, strict decode, CompileCandidate) before lowering")
	compileWasm := flag.Bool("compile-wasm", false, "compile typed SSA/CFG to WebAssembly Text")
	requiredCaps := flag.Bool("required-caps", false, "report required capabilities as compact JSON without execution")
	receiptPath := flag.String("receipt", "", "write runner-owned bytecode execution receipt JSON to this path")
	runBc := flag.Bool("run-bc", false, "run a bytecode artifact")
	allowCaps := flag.String("allow-caps", "", "comma-separated capabilities to allow when running bytecode with -run-bc (network,filesystem,filesystem:read=<root>,filesystem:write=<root>,process,environment,database); instructions requiring an unlisted capability are denied")
	maxInstructions := flag.Int("max-instructions", vm.DefaultLimits.MaxInstructions, "positive finite instruction ceiling for -run-bc (default 100000; zero and negative values are invalid)")
	maxStartupInst := flag.Int("max-startup-instructions", 0, "finite instruction limit for HTTP server startup code (default 10000000 for servers unless -max-instructions is given)")
	maxCallDepth := flag.Int("max-call-depth", vm.DefaultLimits.MaxCallDepth, "positive ceiling for CALL recursion and SPAWN_AGENT nesting for -run-bc (default 1000)")
	maxMemory := flag.Int("max-memory-bytes", vm.DefaultLimits.MaxMemoryBytes, "cumulative allocation ceiling in bytes")
	maxFetch := flag.Int("max-fetch-bytes", vm.DefaultLimits.MaxFetchBodyBytes, "fetch response body ceiling in bytes")
	maxExec := flag.Int("max-exec-output-bytes", vm.DefaultLimits.MaxExecOutputBytes, "combined exec output ceiling in bytes")
	maxProcesses := flag.Int("max-processes", vm.DefaultMaxProcesses, "positive ceiling for exec children alive at once across the run")
	maxExecMillis := flag.Int("max-exec-millis", 0, "wall-clock bound in milliseconds for each exec call (default none; --deadline still applies)")
	maxEventInst := flag.Int("max-event-instructions", vm.DefaultMaxEventInstructions, "terminal_app: positive instruction limit for each handler call (fresh per event)")
	maxEventMemory := flag.Int("max-event-memory-bytes", vm.DefaultMaxEventMemoryBytes, "terminal_app: positive allocation limit for each handler call (fresh per event)")
	maxStateBytes := flag.Int("max-state-bytes", vm.DefaultMaxStateBytes, "terminal_app: positive limit on the encoded state carried between events")
	maxRequest := flag.Int("max-request-bytes", vm.DefaultLimits.MaxRequestBodyBytes, "HTTP route request body ceiling in bytes for parse_json")
	accessLog := flag.Bool("access-log", false, "write one access line per HTTP request to stderr")
	listenHost := flag.String("listen-host", "", "HTTP listen IP literal (default all interfaces)")
	timingLog := flag.Bool("timing-log", false, "diagnostic: write per-request timing and slow store-write timing lines to stderr")
	deadline := flag.String("deadline", "", "optional positive wall-clock duration (e.g. 5s)")
	var adapterPolicy vm.ExecutionPolicy
	flag.Var(vm.AdapterDeadlineFlag{Policy: &adapterPolicy}, "adapter-deadline", "runner-owned model-adapter budget (positive duration, maximum 30s)")
	validateMode := flag.Bool("validate", false, "run lexer, parser, and semantic checker without transpiling")
	maskPlan := flag.Bool("mask-plan", false, "print the deterministic constrained-decoding mask plan and exit")
	optimizationPlan := flag.Bool("optimization-plan", false, "print the deterministic compile-time optimization plan and exit")
	flag.Parse()
	if *receiptPath != "" && !*runBc {
		fmt.Fprintln(os.Stderr, "--receipt requires -run-bc; interpreter receipts are unsupported")
		os.Exit(1)
	}
	var executionPolicy vm.ExecutionPolicy
	var policyErr error
	if *runBc || *runMode {
		executionPolicy, policyErr = configureBytecodeExecutionPolicy(
			flag.CommandLine,
			*maxInstructions, *maxStartupInst, *maxCallDepth,
			*maxMemory, *maxFetch, *maxExec, *maxRequest, *deadline, adapterPolicy.AdapterDeadline,
			*maxProcesses, *maxExecMillis,
			*maxEventInst, *maxEventMemory, *maxStateBytes,
			*listenHost, *accessLog, *timingLog,
		)
		if *runBc && policyErr != nil {
			if errors.Is(policyErr, errInvalidListenHost) {
				ast.ReportError(policyErr.Error(), 0, 0)
			}
			ast.ReportUsageError(policyErr.Error(), 0, 0)
		}
	}
	if *outDir != "" && strings.HasPrefix(*outDir, "-") {
		ast.ReportError("flag needs an argument: -o", 0, 0)
	}
	if *allowCaps != "" && strings.HasPrefix(*allowCaps, "-") {
		ast.ReportError("flag needs an argument: -allow-caps", 0, 0)
	}

	if flag.NArg() < 1 {
		ast.ReportError("Missing file argument", 0, 0)
	}
	inputFile := flag.Arg(0)
	trailing := flag.Args()[1:]

	// Everything after the input file belongs to the target program under the
	// argv-owning modes and to this CLI under every other mode (see
	// argvOwningModes). *runBc/*runMode is the same condition the dispatch
	// below uses, so the tokens handed to vm.RunBytecodeWithPolicy and
	// vm.Interpret are exactly flag.Args()[1:], unchanged.
	var programArgs []string
	var setAfterInput map[string]bool
	if *runBc || *runMode {
		programArgs = trailing
	} else {
		afterInput, leftover, err := resumeFlagsAfterInput(flag.CommandLine, trailing)
		if errors.Is(err, flag.ErrHelp) {
			// -h and -help are answered by the first parse with usage and a
			// zero exit; the resumed parse must answer them the same way
			// rather than reporting a diagnostic, or -h would be the one flag
			// still position-dependent.
			flag.Usage()
			os.Exit(0)
		}
		if err != nil {
			ast.ReportError(fmt.Sprintf("Cannot parse arguments after input file %q: %v", inputFile, err), 0, 0)
		}
		setAfterInput = afterInput
		if *outDir != "" && strings.HasPrefix(*outDir, "-") {
			ast.ReportError(fmt.Sprintf("Cannot parse arguments after input file %q: flag needs an argument: -o", inputFile), 0, 0)
		}
		if *allowCaps != "" && strings.HasPrefix(*allowCaps, "-") {
			ast.ReportError(fmt.Sprintf("Cannot parse arguments after input file %q: flag needs an argument: -allow-caps", inputFile), 0, 0)
		}
		for _, mode := range argvOwningModes {
			if setAfterInput[mode] {
				ast.ReportError(fmt.Sprintf("-%s must be given before the input file, because every token after the input file is passed to the program being run as its arguments", mode), 0, 0)
			}
		}
		if len(leftover) > 0 {
			ast.ReportError(fmt.Sprintf("Unexpected argument %q after input file %q", leftover[0], inputFile), 0, 0)
		}
	}
	outputDir := *outDir

	// A flag that only shapes a run must not be given where nothing runs:
	// with it, the bare path used to write the .hfbc and exit 0 silently,
	// leaving the flag without effect (bugs.md #62).
	given := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { given[f.Name] = true })
	for name := range setAfterInput {
		given[name] = true
	}
	for _, name := range runOnlyFlags {
		if given[name] && !*runBc && !(name == "allow-caps" && *runMode) {
			modes := "-run-bc"
			if name == "allow-caps" {
				modes = "-run-bc or -run"
			}
			message := fmt.Sprintf("-%s applies only when a program runs (with %s); to run %s with it, use: howlframe run --%s <value> %s", name, modes, inputFile, name, inputFile)
			// Preserve the first unsupported flag diagnostic even when a later
			// resource limit determines the usage error status.
			if *runMode && policyErr != nil && !errors.Is(policyErr, errInvalidListenHost) {
				ast.ReportUsageError(message, 0, 0)
			}
			ast.ReportError(message, 0, 0)
		}
	}

	content, err := os.ReadFile(inputFile)
	if err != nil {
		ast.ReportError(fmt.Sprintf("Cannot read file: %v", err), 0, 0)
	}

	if *requiredCaps {
		printRequiredCapabilities(content)
		return
	}

	if *runBc {
		prog, err := bytecode.ReadArtifact(bytes.NewReader(content))
		if err != nil {
			ast.ReportError(fmt.Sprintf("Cannot parse bytecode: %v", err), 0, 0)
		}
		os.Exit(runBytecodeArtifact(prog, content, programArgs, executionPolicy, parseAllowedCaps(*allowCaps), *receiptPath))
	}

	root, analysis := parseAndPrepareProgram(inputFile, content)
	hfirModule := filepath.Base(inputFile)

	if *maskPlan {
		plan, err := json.Marshal(masking.CompileAnalysis(analysis))
		if err != nil {
			ast.ReportError(fmt.Sprintf("Failed to encode mask plan: %v", err), 0, 0)
		}
		fmt.Println(string(plan))
		return
	}

	if *optimizationPlan {
		plan, err := json.Marshal(optimization.CompileAnalysis(analysis))
		if err != nil {
			ast.ReportError(fmt.Sprintf("Failed to encode optimization plan: %v", err), 0, 0)
		}
		fmt.Println(string(plan))
		return
	}
	if *validateMode {
		runHFIRGate(root, hfirModule, hfirTargetNone)
		return
	}

	// Bytecode Compilation Pathways (HOWL-CANON-010):
	// Path 1 (Production Compiler): AST -> runHFIRGate (AOT semantic verification & contract gate) -> bytecode.CompileToBytecode.
	// Per HOWL-CANON-010, HFIR's architectural role is formally frozen as an ahead-of-time
	// semantic verifier and contract gate. bytecode.CompileToBytecode remains the production compiler.
	if *compileBc {
		runHFIRGate(root, hfirModule, hfirTargetBytecode)
		encodeAndWriteBytecodeArtifact(bytecode.CompileToBytecode(root), inputFile, *outDir, setAfterInput["o"])
	}

	// Path 2 (Experimental Research Lowering): AST -> runHFIRGate -> hfir.LowerToBytecode.
	// Bounded Phase-1 research pathway for direct semantic graph lowering.
	// Not a replacement compiler backend.
	if *compileHfirBc {
		// The VM stores bindings by name per call, so shadowing bindings
		// are renamed first, as CompileToBytecode does.
		bytecode.ScopeBindings(root)
		graph := runHFIRGate(root, hfirModule, hfirTargetBytecode)
		var prog *bytecode.BCProgram
		var diags []hfir.Diagnostic
		if *hfirAdapterRoundTrip {
			prog, diags = compileViaModelAdapter(graph)
		} else {
			prog, diags = hfir.LowerToBytecode(graph)
		}
		if len(diags) > 0 {
			ast.ReportError(fmt.Sprintf("HFIR direct lowering failed: %s", diags[0].Message), diags[0].Location.Line, diags[0].Location.Column)
		}
		encodeAndWriteBytecodeArtifact(prog, inputFile, *outDir, setAfterInput["o"])
	}

	if *compileWasm {
		runHFIRGate(root, hfirModule, hfirTargetWasm)
		wasmCode, err := compileToWasm(root, analysis)
		if err != nil {
			line, column := 0, 0
			if root != nil {
				line, column = root.Line, root.Column
			}
			ast.ReportError(err.Error(), line, column)
		}
		outFile := artifactOutputPath(inputFile, *outDir, setAfterInput["o"], ".ssa.wat")
		if err = writeArtifact(outFile, []byte(wasmCode)); err != nil {
			ast.ReportError(fmt.Sprintf("Failed to write %s: %v", outFile, err), 0, 0)
		}
		os.Exit(0)
	}

	if *runMode {
		runHFIRGate(root, hfirModule, hfirTargetInterpreter)
		os.Exit(vm.Interpret(root, programArgs, parseAllowedCaps(*allowCaps), os.Stdin, os.Stdout, os.Stderr))
	}

	if root != nil && root.Type == "List" && len(root.Children) > 0 && root.Children[0].Type == "SYMBOL" && (root.Children[0].Value == "cli_app" ||
		root.Children[0].Value == "http_server" || root.Children[0].Value == "wasm_app" || root.Children[0].Value == "web_app") {
		runHFIRGate(root, hfirModule, hfirTargetBytecode)
		prog := bytecode.CompileToBytecode(root)
		var buf bytes.Buffer
		if err := bytecode.WriteValidatedArtifact(&buf, prog); err != nil {
			ast.ReportError(fmt.Sprintf("Failed to encode bytecode: %v", err), 0, 0)
		}
		outFile := filepath.Join(outputDir, strings.TrimSuffix(filepath.Base(inputFile), filepath.Ext(inputFile))+".hfbc")
		if err = writeArtifact(outFile, buf.Bytes()); err != nil {
			ast.ReportError(fmt.Sprintf("Failed to write %s: %v", outFile, err), 0, 0)
		}
		if root.Children[0].Value == "http_server" || root.Children[0].Value == "wasm_app" || root.Children[0].Value == "web_app" {
			return
		}
		if flag.NFlag() == 0 && len(setAfterInput) == 0 {
			prog, err := bytecode.ReadArtifact(bytes.NewReader(buf.Bytes()))
			if err != nil {
				fmt.Fprintf(os.Stderr, "Cannot parse bytecode: %v\n", err)
				os.Exit(1)
			}
			os.Exit(vm.RunBytecodeWithPolicy(prog, nil, vm.DefaultExecutionPolicy(), nil, os.Stdin, os.Stdout, os.Stderr))
		}
	} else {
		// Named roots (cli_app, http_server, web_app, wasm_app) write .hfbc above.
		// Anything else used to fall through to gogen/server.go on this bare path;
		// fail closed instead. Explicit Go emission remains: howlframe build --target=go.
		line, column := 0, 0
		got := "invalid root"
		if root != nil {
			line, column = root.Line, root.Column
			if root.Type == "List" && len(root.Children) > 0 && root.Children[0].Type == "SYMBOL" {
				got = root.Children[0].Value
				line, column = root.Children[0].Line, root.Children[0].Column
			} else if root.Type != "List" {
				got = root.Type
			}
		}
		ast.ReportError(fmt.Sprintf("bare path requires cli_app, http_server, web_app, or wasm_app root (got %s); use howlframe build --target=go for explicit Go emission", got), line, column)
	}
}

func encodeAndWriteBytecodeArtifact(prog *bytecode.BCProgram, inputFile, outDir string, outSet bool) {
	var buf bytes.Buffer
	if err := bytecode.WriteValidatedArtifact(&buf, prog); err != nil {
		ast.ReportError(fmt.Sprintf("Failed to encode bytecode: %v", err), 0, 0)
	}
	outFile := artifactOutputPath(inputFile, outDir, outSet, ".bc.bin")
	if err := writeArtifact(outFile, buf.Bytes()); err != nil {
		ast.ReportError(fmt.Sprintf("Failed to write %s: %v", outFile, err), 0, 0)
	}
	os.Exit(0)
}

// wasmFunctionSource is one defun collected from a cli_app root, ready to be
// lowered into its own ir.Graph via ir.LowerSSAFunction.
type wasmFunctionSource struct {
	name   string
	params []ir.Param
	ret    ast.TypeInfo
	body   *ast.Node
}

// ssaWasmProgram splits a cli_app root into its top-level defun declarations
// (if any) and its final entry expression for -compile-wasm. Each defun's
// parameter/return types come from the checker's already-computed signature
// (analysis.Functions), not re-derived here.
func ssaWasmProgram(root *ast.Node, analysis *checker.Analysis) ([]wasmFunctionSource, *ast.Node, error) {
	if root == nil || root.Type != "List" || len(root.Children) == 0 ||
		root.Children[0].Type != "SYMBOL" || root.Children[0].Value != "cli_app" {
		return nil, nil, fmt.Errorf("-compile-wasm requires a cli_app root")
	}
	if len(root.Children) < 2 {
		return nil, nil, fmt.Errorf("-compile-wasm requires cli_app to contain at least one expression")
	}

	var functions []wasmFunctionSource
	for _, child := range root.Children[1 : len(root.Children)-1] {
		head := ""
		if child.Type == "List" && len(child.Children) > 0 && child.Children[0].Type == "SYMBOL" {
			head = child.Children[0].Value
		}
		if head != "defun" {
			if head == "" {
				head = child.Type
			}
			return nil, nil, fmt.Errorf("-compile-wasm only supports defun declarations before the final entry expression, found %q", head)
		}
		if len(child.Children) < 4 {
			return nil, nil, fmt.Errorf("-compile-wasm: defun is malformed, expected (defun name (args) body)")
		}
		name := child.Children[1].Value
		info, ok := analysis.Functions[name]
		if !ok {
			return nil, nil, fmt.Errorf("-compile-wasm: no checker signature found for function %q", name)
		}
		argsNode := child.Children[2]
		params := make([]ir.Param, len(argsNode.Children))
		for index, arg := range argsNode.Children {
			paramName := arg.Value
			if arg.Type == "List" && len(arg.Children) > 0 {
				paramName = arg.Children[0].Value
			}
			params[index] = ir.Param{Name: paramName, Type: info.Params[index]}
		}
		body := child.Children[len(child.Children)-1]
		functions = append(functions, wasmFunctionSource{name: name, params: params, ret: info.Return, body: body})
	}

	entry := root.Children[len(root.Children)-1]
	if entry.Type == "List" && len(entry.Children) > 0 && entry.Children[0].Type == "SYMBOL" && entry.Children[0].Value == "defun" {
		return nil, nil, fmt.Errorf("-compile-wasm requires cli_app's final child to be an entry expression, not a defun")
	}
	return functions, entry, nil
}

func compileToWasm(root *ast.Node, analysis *checker.Analysis) (string, error) {
	if root != nil && root.Type == "List" && len(root.Children) > 0 && root.Children[0].Type == "SYMBOL" && root.Children[0].Value == "wasm_app" {
		return wasm.GenerateWasmCode(root), nil
	}
	functionSources, expression, err := ssaWasmProgram(root, analysis)
	if err != nil {
		return "", err
	}
	var wasmFunctions []wasm.Function
	for _, source := range functionSources {
		functionGraph, err := ir.LowerSSAFunction(source.params, source.body)
		if err != nil {
			return "", fmt.Errorf("Failed to lower SSA graph for function %q: %w", source.name, err)
		}
		wasmFunctions = append(wasmFunctions, wasm.Function{
			Name:   source.name,
			Params: source.params,
			Return: source.ret,
			Graph:  functionGraph,
		})
	}
	graph, err := ir.LowerSSA(expression)
	if err != nil {
		return "", fmt.Errorf("Failed to lower SSA graph: %w", err)
	}
	wasmCode, err := wasm.SerializeSSAProgram(wasmFunctions, graph)
	if err != nil {
		return "", fmt.Errorf("Failed to serialize SSA graph: %w", err)
	}
	return wasmCode, nil
}

// argvOwningModes names the mode flags whose contract hands every token after
// the positional input file to the target program instead of to this CLI: main
// passes them verbatim to vm.RunBytecodeWithPolicy (-run-bc) and vm.Interpret
// (-run) as the program's argv, so `-run-bc app.bc -allow-caps environment`
// must deliver ["-allow-caps", "environment"] to the program rather than
// setting this CLI's -allow-caps. Those modes therefore opt out of
// resumeFlagsAfterInput entirely and must be written before the input file;
// main rejects them after it rather than silently reinterpreting the program's
// arguments (bugs.md #52).
var argvOwningModes = []string{"run", "run-bc"}

// resumeFlagsAfterInput continues parsing fs's flags over the tokens that
// follow the positional input file. Go's flag package stops at the first
// non-flag argument, so without this every flag written after the filename is
// dropped and - because no mode flag was ever set - the CLI silently falls
// through to its default Go backend (bugs.md #52).
//
// The resumed parse is a second FlagSet that re-registers every flag fs
// already declares, sharing the identical flag.Value. It therefore writes into
// the same variables the first parse did and accepts the same syntax for them
// (including bare booleans and -name=value), while knowing nothing about any
// individual flag. That is what replaces bug #39's outputFlagAfterInput, which
// re-scanned raw argv for the "-o" and "-o=" spellings alone and so left every
// other flag broken after the input.
//
// It returns the names of the flags this resumed parse set - callers whose
// flag has a position-dependent meaning, such as -o, need that distinction -
// along with any tokens the resumed parse could not consume, which the caller
// must reject rather than ignore. A trailing -h or -help returns flag.ErrHelp,
// which callers answer with usage and a zero exit exactly as their first parse
// does, so help is not the one flag left position-dependent.
func resumeFlagsAfterInput(fs *flag.FlagSet, trailing []string) (map[string]bool, []string, error) {
	resumed := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
	resumed.SetOutput(io.Discard)
	fs.VisitAll(func(f *flag.Flag) { resumed.Var(f.Value, f.Name, f.Usage) })
	if err := resumed.Parse(trailing); err != nil {
		return nil, nil, err
	}
	setAfterInput := make(map[string]bool)
	resumed.Visit(func(f *flag.Flag) { setAfterInput[f.Name] = true })
	return setAfterInput, resumed.Args(), nil
}

// artifactOutputPath resolves where -compile-bc, -compile-hfir-bc and
// -compile-wasm write their emitted artifact. Their -o names an exact file
// when it is written after the input file and an output directory when it is
// written before it, the contract bug #39 established; outputAfterInput says
// which position the user used.
func artifactOutputPath(inputFile, output string, outputAfterInput bool, suffix string) string {
	switch {
	case output == "":
		return inputFile + suffix
	case outputAfterInput:
		return output
	default:
		return filepath.Join(output, filepath.Base(inputFile)+suffix)
	}
}

// hfirTarget identifies which internal/hfir verifier target identity a given
// source-based compiler path is checked against. Only "wasm" has real
// feasibility rules in internal/hfir/verifier.go's isFeasible today; every
// other identity below is accepted permissively by that function until
// per-target rules exist for it (see improvements.md #87 Phase 2 notes).
// Declaring these once here, instead of scattering literal strings at each
// dispatch call site, keeps the CLI-mode -> target-identity mapping in one
// place and gives runHFIRGate's callers a single source of truth for the
// spelling.
type hfirTarget string

const (
	hfirTargetNone        hfirTarget = ""            // -validate: target-independent
	hfirTargetBytecode    hfirTarget = "bytecode"    // -compile-bc
	hfirTargetWasm        hfirTarget = "wasm"        // -compile-wasm and build --target=wasm
	hfirTargetWasmGC      hfirTarget = "wasmgc"      // build --target=wasmgc
	hfirTargetInterpreter hfirTarget = "interpreter" // -run
	hfirTargetJavaScript  hfirTarget = "javascript"  // web_app
	hfirTargetGo          hfirTarget = "go"          // default cli_app/http_server backend
)

// hfirBlockingCodes are the HFIR diagnostic codes that fail a production
// build closed. Notice bugs.md #42 already removed the false-positive
// HFIR_UNBOUND_REF check from internal/hfir/verifier.go; keeping an explicit
// allow-list ensures experimental non-blocking verifier checks cannot
// unexpectedly fail builds closed unless opted in here.
var hfirBlockingCodes = map[string]bool{
	"PROFILE_FORBIDDEN_CONSTRUCT": true,
	"HFIR_INVALID_REF":            true,
	"HFIR_TARGET_INFEASIBLE":      true,
}

// runHFIRGate executes the canonical ahead-of-time semantic verification and contract gate.
// Per HOWL-CANON-010, HFIR's architectural role is formally frozen as an ahead-of-time
// semantic verifier and contract gate rather than a replacement bytecode generator.
// It lowers root to an intermediate semantic graph (HFIR) and verifies it against target
// (hfirTargetNone for target-independent validation, used only by
// -validate). Any lowering error, or any diagnostic whose code is in
// hfirBlockingCodes, is reported as one deterministic JSON array via
// reportHFIRDiagnostics before any writeArtifact/backend call runs, so the
// process exits before producing partial output - the same fail-closed
// contract checker.Check already enforces via ast.ReportError. This
// intentionally covers only the subset of verification internal/hfir
// currently implements safely for production (dangling data/control-edge
// reference and wasm-target feasibility; capability-effect inference always
// runs as a Verify() side effect but never itself produces a blocking
// diagnostic) - real control-flow/cycle verification and non-wasm target
// feasibility are not implemented in internal/hfir yet. LowerAST fills
// ControlEdges for a while header (condition, then body), for an if
// (condition, then, optional else), and for a for header (iterable, then
// body). That is not a CFG, and isFeasible only has rules for "wasm".
func runHFIRGate(root *ast.Node, module string, target hfirTarget) *hfir.Graph {
	graph, err := hfir.LowerAST(root, module)
	if err != nil {
		line, column := 0, 0
		if root != nil {
			line, column = root.Line, root.Column
		}
		ast.ReportError(fmt.Sprintf("HFIR lowering failed: %v", err), line, column)
	}

	diags := hfir.NewVerifier(graph, string(target)).Verify()

	// Construct-support verification runs over the AST rather than the
	// lowered graph, because LowerAST names a node's Kind after the head of
	// every list - including let bindings and sub-forms their parent
	// destructures itself - so a rule matching on Kind would reject correct
	// programs (bugs.md #45). Its diagnostics use HFIR_TARGET_INFEASIBLE,
	// already in hfirBlockingCodes, so the gate below fails closed before
	// bytecode.CompileToBytecode and writeArtifact with no change to this
	// gate's failure policy.
	diags = append(diags, hfir.VerifyConstructs(root, string(target))...)

	var blocking []hfir.Diagnostic
	for _, d := range diags {
		if d.Severity == hfir.SeverityError && hfirBlockingCodes[d.Code] {
			blocking = append(blocking, d)
		}
	}
	if len(blocking) > 0 {
		reportHFIRDiagnostics(blocking)
	}
	return graph
}

// reportHFIRDiagnostics prints every ERROR diagnostic as one deterministic
// JSON array line (preserving Verify()'s node-order-derived ordering) and
// exits nonzero, mirroring ast.ReportError's one-line JSON contract without
// truncating to a single diagnostic - internal/hfir/verifier.go's Diagnostics
// is a slice for a reason, and there is no existing consumer of HFIR
// diagnostics to stay wire-compatible with yet.
func reportHFIRDiagnostics(diags []hfir.Diagnostic) {
	b, _ := json.Marshal(diags)
	fmt.Println(string(b))
	os.Exit(1)
}

// parseAllowedCaps turns -allow-caps into a capability allow-list. An empty
// or unset flag denies every capability-gated instruction (fail-closed
// default); RunBytecode always permits CapNone regardless of this list.
func parseAllowedCaps(raw string) []capability.Capability {
	if raw == "" {
		return nil
	}
	var caps []capability.Capability
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		cap, err := capability.ParseGrant(part)
		if err != nil {
			ast.ReportError(fmt.Sprintf("unknown capability in -allow-caps: %q", part), 0, 0)
		}
		caps = append(caps, cap)
	}
	return caps
}

// writeArtifact creates the destination directory before writing an emitted
// artifact, so every backend follows the same output contract.
func writeArtifact(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

func runSubcommand() {
	if len(os.Args) < 2 {
		printHelp()
		os.Exit(1)
	}
	cmd := os.Args[1]

	switch cmd {
	case "agent":
		executable, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(agent.Run(os.Args[2:], executable, os.Stdout))
	case "help":
		if len(os.Args) > 2 {
			sub := os.Args[2]
			switch sub {
			case "check", "build", "run", "version", "help":
				// Could implement specific help for subcommands, but generic help is requested
				printHelp()
			default:
				printHelp()
			}
		} else {
			printHelp()
		}
	case "version":
		fmt.Printf("HowlFrame %s\nHFBC format: %s\n", Version, HFBCFormatVersion)
	case "interop":
		printInterop(os.Args[2:])
	case "inspect":
		inspectArtifact()
	case "check":
		checkSource()
	case "build":
		buildSource()
	case "run":
		runArtifact()
	default:
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Println(`HowlFrame ` + Version + ` CLI

Usage:
  howlframe <command> [arguments]

Commands:
  agent     Read-only versioned JSON discovery (capabilities, describe, check, explain).
  inspect   Report artifact capabilities (--caps) or verification report (--report) without executing.
  check     Parse, type-check, and verify a .howl file (--target, --json) without emitting an artifact.
  build     Compile a .howl file (--target=bytecode|go|js|wasm, default: bytecode).
  run       Execute a bytecode artifact or source script (--target=bytecode|interpreter).
  version   Print version information.
  interop   Print the howl.interop/v1 descriptor other Howl components check (--json).
  help      Print this help message.

Capabilities are denied by default and must be granted by the runner with --allow-caps.
Example: howlframe run --allow-caps filesystem,network app.hfbc arg1 arg2`)
}

func parseSourceAST(inputFile string, content []byte) *ast.Node {
	lx := lexer.NewLexer(string(content))
	p := parser.NewParser(lx, filepath.Base(inputFile))
	root := p.ParseExpression()
	if p.Cur.Type != lexer.TokenEOF {
		p.ReportTrailing()
	}
	return root
}

func prepareProgramAST(root *ast.Node, baseDir string, beforeDesugar, afterDesugar func(*ast.Node)) (*ast.Node, *checker.Analysis) {
	parser.ExpandIncludes(root, baseDir, 0)
	ast.ResolveModules(root)
	ast.ApplyPatches(root)
	root = ast.ApplyWithContext(root, nil)
	construct.EnforceArity(root)
	if beforeDesugar != nil {
		beforeDesugar(root)
	}
	ast.Desugar(root)
	if afterDesugar != nil {
		afterDesugar(root)
	}
	analysis := checker.Check(root)
	return root, analysis
}

func parseAndPrepareProgram(inputFile string, content []byte) (*ast.Node, *checker.Analysis) {
	root := parseSourceAST(inputFile, content)
	return prepareProgramAST(root, filepath.Dir(inputFile), nil, nil)
}

func resumeSubcommandTrailingFlags(fs *flag.FlagSet, inputFile, inputKind string, trailing []string) map[string]bool {
	setAfterInput, leftover, err := resumeFlagsAfterInput(fs, trailing)
	if errors.Is(err, flag.ErrHelp) {
		fs.Usage()
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot parse arguments after %s %q: %v\n", inputKind, inputFile, err)
		fs.Usage()
		os.Exit(1)
	}
	if len(leftover) > 0 {
		fmt.Fprintf(os.Stderr, "Unexpected argument %q after %s %q\n", leftover[0], inputKind, inputFile)
		fs.Usage()
		os.Exit(1)
	}
	return setAfterInput
}

func checkSource() {
	checkFlags := flag.NewFlagSet("check", flag.ExitOnError)
	checkFlags.Usage = func() {
		fmt.Println("Usage: howlframe check [--profile=default|governed] [--target=bytecode|go|js|wasm|wasmgc|interpreter] [--json] <source.howl>")
	}
	profileName := checkFlags.String("profile", "default", "construct profile: default or governed")
	targetName := checkFlags.String("target", "", "optional verification target (use bytecode to include in-memory HFBC validation)")
	jsonOut := checkFlags.Bool("json", false, "emit canonical howlframe.verification_report/v0 JSON")
	checkFlags.Parse(os.Args[2:])

	if checkFlags.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "Missing source file")
		checkFlags.Usage()
		os.Exit(1)
	}

	inputFile := checkFlags.Arg(0)
	resumeSubcommandTrailingFlags(checkFlags, inputFile, "source file", checkFlags.Args()[1:])
	if *profileName != "" && strings.HasPrefix(*profileName, "-") {
		fmt.Fprintln(os.Stderr, "flag needs an argument: --profile")
		checkFlags.Usage()
		os.Exit(1)
	}
	if *targetName != "" && strings.HasPrefix(*targetName, "-") {
		fmt.Fprintln(os.Stderr, "flag needs an argument: --target")
		checkFlags.Usage()
		os.Exit(1)
	}

	if *jsonOut {
		report := buildCheckReport(inputFile, *profileName, *targetName)
		os.Exit(emitVerificationReport(report))
	}

	canonTarget, gateTarget, targetErr := resolveCheckTarget(*targetName)
	if targetErr != nil {
		fmt.Fprintln(os.Stderr, targetErr)
		os.Exit(1)
	}

	content, err := os.ReadFile(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot read file: %v\n", err)
		os.Exit(1)
	}

	root := parseSourceAST(inputFile, content)

	profile, profileErr := construct.LookupProfile(*profileName)
	if profileErr != nil {
		ast.ReportError(profileErr.Error(), 0, 0)
	}
	if diags := hfir.VerifyProfile(root, profile, inputFile, canonTarget); len(diags) > 0 {
		reportHFIRDiagnostics(diags)
	}
	root, _ = prepareProgramAST(root, filepath.Dir(inputFile), func(n *ast.Node) {
		rejectUnsupportedTargetControlflow(n, canonTarget)
	}, func(prepared *ast.Node) {
		if diags := hfir.VerifyProfile(prepared, profile, inputFile, ""); len(diags) > 0 {
			reportHFIRDiagnostics(diags)
		}
		rejectUnsupportedTargetSugar(prepared, canonTarget)
		rejectUnsupportedTargetValueForms(prepared, canonTarget)
	})

	hfirModule := filepath.Base(inputFile)
	runHFIRGate(root, hfirModule, gateTarget)
	if gateTarget == hfirTargetBytecode {
		_ = compileValidatedBytecodeOrExit(root)
	}

	fmt.Printf("OK: %s\n", inputFile)
}

func compileValidatedBytecodeOrExit(root *ast.Node) *bytecode.BCProgram {
	prog := bytecode.CompileToBytecode(root)
	if err := bytecode.ValidateProgram(prog); err != nil {
		fmt.Fprintf(os.Stderr, "Cannot compile bytecode: %v: %v\n", bytecode.ErrInvalidProgram, err)
		os.Exit(1)
	}
	return prog
}

func buildSource() {
	buildFlags := flag.NewFlagSet("build", flag.ExitOnError)
	outPath := buildFlags.String("o", "", "output artifact file path")
	profileName := buildFlags.String("profile", "default", "construct profile: default or governed")
	target := buildFlags.String("target", "bytecode", "compilation target: bytecode (or bc), go, js (or javascript), wasm, wasmgc (in development)")
	wasmHost := buildFlags.String("host", "", "with --target wasmgc: node (app.wasm and an app.mjs loader), wasi (a WASI command module, app.wasm only) or browser (a web_app: app.wasm and an app.js loader); default node for a cli_app and browser for a web_app")
	wasmInline := buildFlags.Bool("inline-module", false, "with --target wasmgc for the browser: write one app.js that holds the module (base64) instead of app.wasm and a loader that fetches it; a page's policy needs 'wasm-unsafe-eval' in script-src")
	wasmTests := buildFlags.Bool("tests", false, "with --target wasmgc: compile the program's test blocks, whatever its root, into app.test.wasm (and an app.test.mjs runner for --host node) instead of the program")
	jsModule := buildFlags.Bool("module", false, "with --target js or wasmgc: write a Node ESM module for the program's top-level exported functions and app.d.mts declarations")

	buildFlags.Usage = func() {
		fmt.Println("Usage: howlframe build <source.howl> [-o <output>] [--target={bytecode|go|js|wasm|wasmgc}] [--module]")
		buildFlags.PrintDefaults()
	}
	buildFlags.Parse(os.Args[2:])

	if buildFlags.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "Missing source file")
		buildFlags.Usage()
		os.Exit(1)
	}
	if *outPath != "" && strings.HasPrefix(*outPath, "-") {
		fmt.Fprintln(os.Stderr, "flag needs an argument: -o")
		buildFlags.Usage()
		os.Exit(1)
	}
	if *target != "" && strings.HasPrefix(*target, "-") {
		fmt.Fprintln(os.Stderr, "flag needs an argument: --target")
		buildFlags.Usage()
		os.Exit(1)
	}

	inputFile := buildFlags.Arg(0)
	// build has no argv-owning mode, so every token after the source file is
	// this subcommand's to parse or to reject (bugs.md #52).
	setAfterInput := resumeSubcommandTrailingFlags(buildFlags, inputFile, "source file", buildFlags.Args()[1:])
	if *outPath != "" && strings.HasPrefix(*outPath, "-") {
		fmt.Fprintf(os.Stderr, "Cannot parse arguments after source file %q: flag needs an argument: -o\n", inputFile)
		buildFlags.Usage()
		os.Exit(1)
	}
	if *target != "" && strings.HasPrefix(*target, "-") {
		fmt.Fprintf(os.Stderr, "Cannot parse arguments after source file %q: flag needs an argument: --target\n", inputFile)
		buildFlags.Usage()
		os.Exit(1)
	}

	content, err := os.ReadFile(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot read file: %v\n", err)
		os.Exit(1)
	}

	root := parseSourceAST(inputFile, content)
	targetVal := strings.ToLower(strings.TrimSpace(*target))

	profile, profileErr := construct.LookupProfile(*profileName)
	if profileErr != nil {
		ast.ReportError(profileErr.Error(), 0, 0)
	}
	if diags := hfir.VerifyProfile(root, profile, inputFile, targetVal); len(diags) > 0 {
		reportHFIRDiagnostics(diags)
	}
	var jsValueForms []*ast.Node
	root, analysis := prepareProgramAST(
		root,
		filepath.Dir(inputFile),
		func(n *ast.Node) {
			rejectUnsupportedTargetControlflow(n, targetVal)
		},
		func(n *ast.Node) {
			if diags := hfir.VerifyProfile(n, profile, inputFile, ""); len(diags) > 0 {
				reportHFIRDiagnostics(diags)
			}
			rejectUnsupportedTargetSugar(n, targetVal)
			jsValueForms = rejectUnsupportedTargetValueForms(n, targetVal)
		},
	)
	hfirModule := filepath.Base(inputFile)
	if *wasmInline && targetVal != "wasmgc" {
		fmt.Fprintln(os.Stderr, "--inline-module requires --target wasmgc")
		os.Exit(1)
	}
	if *wasmTests && targetVal != "wasmgc" {
		fmt.Fprintln(os.Stderr, "--tests requires --target wasmgc")
		os.Exit(1)
	}
	if *jsModule && targetVal != "js" && targetVal != "javascript" && targetVal != "wasmgc" {
		fmt.Fprintln(os.Stderr, "--module requires --target js or --target wasmgc")
		os.Exit(1)
	}
	switch targetVal {
	case "bytecode", "bc":
		runHFIRGate(root, hfirModule, hfirTargetBytecode)
		outFile := *outPath
		if outFile == "" {
			outFile = strings.TrimSuffix(filepath.Base(inputFile), filepath.Ext(inputFile)) + ".hfbc"
		}
		prog := bytecode.CompileToBytecode(root)
		var buf bytes.Buffer
		if err := bytecode.WriteValidatedArtifact(&buf, prog); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to encode bytecode: %v\n", err)
			os.Exit(1)
		}
		if err := writeArtifact(outFile, buf.Bytes()); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", outFile, err)
			os.Exit(1)
		}
		fmt.Printf("Built %s\n", outFile)

	case "wasm":
		runHFIRGate(root, hfirModule, hfirTargetWasm)
		wasmCode, err := compileToWasm(root, analysis)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to compile to WASM: %v\n", err)
			os.Exit(1)
		}
		outFile := *outPath
		if outFile == "" {
			outFile = artifactOutputPath(inputFile, *outPath, setAfterInput["o"], ".ssa.wat")
		} else if !strings.HasSuffix(outFile, ".wat") && !strings.HasSuffix(outFile, ".wasm") && !strings.HasSuffix(outFile, ".ssa.wat") {
			outFile = filepath.Join(outFile, "app.wat")
		}
		if err := writeArtifact(outFile, []byte(wasmCode)); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", outFile, err)
			os.Exit(1)
		}
		fmt.Printf("Built %s\n", outFile)

	case "go":
		runHFIRGate(root, hfirModule, hfirTargetGo)
		goCode, testCode := gogen.GenerateCode(root)
		outFile := *outPath
		if outFile != "" && strings.HasSuffix(outFile, ".go") {
			if err := writeArtifact(outFile, []byte(goCode)); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", outFile, err)
				os.Exit(1)
			}
			fmt.Printf("Built %s\n", outFile)
		} else {
			outputDir := outFile
			serverFile := filepath.Join(outputDir, "server.go")
			serverTestFile := filepath.Join(outputDir, "server_test.go")
			if err := writeArtifact(serverFile, []byte(goCode)); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", serverFile, err)
				os.Exit(1)
			}
			if testCode != "" {
				if err := writeArtifact(serverTestFile, []byte(testCode)); err != nil {
					fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", serverTestFile, err)
					os.Exit(1)
				}
			} else {
				os.Remove(serverTestFile)
			}
			fmt.Printf("Built %s\n", serverFile)
		}

	case "js", "javascript":
		runHFIRGate(root, hfirModule, hfirTargetJavaScript)
		javascript.WrapValueForms(jsValueForms)
		if *jsModule {
			writeJSModule(root, analysis, *outPath)
			return
		}
		jsCode, testCode := javascript.GenerateJSCode(root)
		outFile := *outPath
		if outFile != "" && strings.HasSuffix(outFile, ".js") {
			if err := writeArtifact(outFile, []byte(jsCode)); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", outFile, err)
				os.Exit(1)
			}
			fmt.Printf("Built %s\n", outFile)
		} else {
			outputDir := outFile
			appFile := filepath.Join(outputDir, "app.js")
			appTestFile := filepath.Join(outputDir, "app.test.js")
			if err := writeArtifact(appFile, []byte(jsCode)); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", appFile, err)
				os.Exit(1)
			}
			if testCode != "" {
				if err := writeArtifact(appTestFile, []byte(testCode)); err != nil {
					fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", appTestFile, err)
					os.Exit(1)
				}
			} else {
				os.Remove(appTestFile)
			}
			fmt.Printf("Built %s\n", appFile)
		}

	case "wasmgc":
		// The WebAssembly GC backend (docs/design/wasm_gc_backend.md), in
		// development; it becomes the wasm target once it covers it.
		runHFIRGate(root, hfirModule, hfirTargetWasmGC)
		if *jsModule {
			if *wasmInline || *wasmTests || *wasmHost != "" {
				fmt.Fprintln(os.Stderr, "--module cannot be combined with --host, --inline-module or --tests")
				os.Exit(1)
			}
			wasmBytes, exports, err := wasmgc.CompileModule(root)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			outputDir := *outPath
			if outputDir == "" {
				outputDir = "."
			}
			files := []struct {
				name string
				body []byte
			}{
				{"app.wasm", wasmBytes},
				{"app.mjs", []byte(wasmgc.ModuleLoader(exports, moduleVoidExports(root, analysis)))},
				{"app.d.mts", []byte(moduleapi.DeclarationsTS(moduleapi.Exports(root), analysis.Signature))},
			}
			for _, f := range files {
				if err := writeArtifact(filepath.Join(outputDir, f.name), f.body); err != nil {
					fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", filepath.Join(outputDir, f.name), err)
					os.Exit(1)
				}
			}
			fmt.Printf("Built %s\n", filepath.Join(outputDir, "app.mjs"))
			return
		}
		host := wasmgc.Host(*wasmHost)
		webApp := len(root.Children) > 0 && root.Children[0].Value == "web_app" && !*wasmTests
		if host == "" {
			host = wasmgc.HostNode
			if webApp {
				host = wasmgc.HostBrowser
			}
		}
		if host != wasmgc.HostNode && host != wasmgc.HostWASI && host != wasmgc.HostBrowser {
			fmt.Fprintf(os.Stderr, "Unknown --host %q: valid hosts are node, wasi and browser\n", *wasmHost)
			os.Exit(1)
		}
		if (host == wasmgc.HostBrowser) != webApp {
			fmt.Fprintln(os.Stderr, "--host browser builds a web_app, and a web_app builds only for the browser (its tests build with --tests for node or wasi)")
			os.Exit(1)
		}
		if *wasmInline {
			if host != wasmgc.HostBrowser {
				fmt.Fprintln(os.Stderr, "--inline-module builds a web_app for the browser")
				os.Exit(1)
			}
			script, err := wasmgc.CompileBrowserInline(root)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			outputDir := *outPath
			if outputDir == "" {
				outputDir = "."
			}
			path := filepath.Join(outputDir, "app.js")
			if err := writeArtifact(path, []byte(script)); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", path, err)
				os.Exit(1)
			}
			fmt.Printf("Built %s\n", path)
			break
		}
		compileWasm, wasmName, loaderName, loader := wasmgc.CompileFor, "app.wasm", "app.mjs", wasmgc.Loader
		if *wasmTests {
			compileWasm, wasmName, loaderName, loader = wasmgc.CompileTests, "app.test.wasm", "app.test.mjs", wasmgc.TestLoader
		}
		var browserLoader string
		if host == wasmgc.HostBrowser {
			loaderName = "app.js"
			compileWasm = func(root *ast.Node, _ wasmgc.Host) ([]byte, error) {
				wasm, l, err := wasmgc.CompileBrowser(root)
				browserLoader = l
				return wasm, err
			}
			loader = func() string { return browserLoader }
		}
		wasmBytes, err := compileWasm(root, host)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		outputDir := *outPath
		if outputDir == "" {
			outputDir = "."
		}
		files := []struct {
			name string
			body []byte
		}{{wasmName, wasmBytes}}
		if host != wasmgc.HostWASI {
			files = append(files, struct {
				name string
				body []byte
			}{loaderName, []byte(loader())})
		}
		for _, f := range files {
			path := filepath.Join(outputDir, f.name)
			if err := writeArtifact(path, f.body); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", path, err)
				os.Exit(1)
			}
		}
		fmt.Printf("Built %s\n", filepath.Join(outputDir, wasmName))

	default:
		fmt.Fprintf(os.Stderr, "Unknown target %q: valid targets are bytecode, go, js, wasm, wasmgc\n", *target)
		os.Exit(1)
	}
}

func moduleVoidExports(root *ast.Node, analysis *checker.Analysis) map[string]bool {
	voids := map[string]bool{}
	for _, d := range moduleapi.Exports(root) {
		_, ret := analysis.Signature(d)
		if ret.Kind == ast.Void {
			voids[d.Children[1].Value] = true
		}
	}
	return voids
}

// writeJSModule writes app.mjs, app.d.mts and, when the program has tests,
// app.test.js into outputDir.
func writeJSModule(root *ast.Node, analysis *checker.Analysis, outputDir string) {
	exports := javascript.ModuleExports(root)
	code, testCode, err := javascript.GenerateJSModule(root, exports)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	files := []struct{ name, body string }{
		{"app.mjs", code},
		{"app.d.mts", javascript.DeclarationsTS(exports, analysis.Signature)},
	}
	if testCode != "" {
		files = append(files, struct{ name, body string }{"app.test.js", testCode})
	} else {
		os.Remove(filepath.Join(outputDir, "app.test.js"))
	}
	for _, f := range files {
		path := filepath.Join(outputDir, f.name)
		if err := writeArtifact(path, []byte(f.body)); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", path, err)
			os.Exit(1)
		}
	}
	fmt.Printf("Built %s\n", filepath.Join(outputDir, "app.mjs"))
}

// runOnlyFlags shape how a program runs (limits, grants, logging), so they
// are refused on a command line that runs nothing. -allow-caps also governs
// -run.
var runOnlyFlags = []string{
	"max-instructions", "max-startup-instructions", "max-call-depth", "max-memory-bytes", "max-fetch-bytes",
	"max-exec-output-bytes", "max-processes", "max-exec-millis", "max-event-instructions",
	"max-event-memory-bytes", "max-state-bytes", "max-request-bytes", "access-log", "listen-host",
	"timing-log", "deadline", "adapter-deadline", "allow-caps",
}

// startupInstructionLimit resolves the startup ceiling for HTTP server programs:
// an explicit --max-startup-instructions wins; otherwise the default applies
// only when --max-instructions was not given, so an explicit limit keeps
// governing everything as before. The VM applies it to server programs only.
func startupInstructionLimit(fs *flag.FlagSet, explicit int) int {
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case given["max-startup-instructions"]:
		return explicit
	case given["max-instructions"]:
		return 0
	default:
		return vm.DefaultStartupInstructions
	}
}

func runArtifact() {
	runFlags := flag.NewFlagSet("run", flag.ExitOnError)
	receiptPath := runFlags.String("receipt", "", "write runner-owned bytecode execution receipt JSON to this path")
	target := runFlags.String("target", "bytecode", "execution target: bytecode (or bc), interpreter (or run)")
	allowCaps := runFlags.String("allow-caps", "", "comma-separated capabilities to allow (network,filesystem,filesystem:read=<root>,filesystem:write=<root>,process,environment,database)")
	maxInst := runFlags.Int("max-instructions", vm.DefaultLimits.MaxInstructions, "finite instruction limit")
	maxStartupInst := runFlags.Int("max-startup-instructions", 0, "finite instruction limit for the startup code of an HTTP server program, such as validating persisted state (default 10000000 for servers unless --max-instructions is given; request handlers always use --max-instructions)")

	maxCallDepth := runFlags.Int("max-call-depth", vm.DefaultLimits.MaxCallDepth, "positive ceiling for CALL recursion and SPAWN_AGENT nesting (default 1000)")
	maxMemory := runFlags.Int("max-memory-bytes", vm.DefaultLimits.MaxMemoryBytes, "cumulative allocation ceiling in bytes")
	maxFetch := runFlags.Int("max-fetch-bytes", vm.DefaultLimits.MaxFetchBodyBytes, "fetch response body ceiling in bytes")
	maxExec := runFlags.Int("max-exec-output-bytes", vm.DefaultLimits.MaxExecOutputBytes, "combined exec output ceiling in bytes")
	maxProcesses := runFlags.Int("max-processes", vm.DefaultMaxProcesses, "positive ceiling for exec children alive at once across the run")
	maxExecMillis := runFlags.Int("max-exec-millis", 0, "wall-clock bound in milliseconds for each exec call (default none; --deadline still applies)")
	maxEventInst := runFlags.Int("max-event-instructions", vm.DefaultMaxEventInstructions, "terminal_app: positive instruction limit for each handler call (fresh per event)")
	maxEventMemory := runFlags.Int("max-event-memory-bytes", vm.DefaultMaxEventMemoryBytes, "terminal_app: positive allocation limit for each handler call (fresh per event)")
	maxStateBytes := runFlags.Int("max-state-bytes", vm.DefaultMaxStateBytes, "terminal_app: positive limit on the encoded state carried between events")
	color := runFlags.String("color", "auto", "terminal_app: auto (colour only on a terminal with NO_COLOR unset and TERM not dumb), always or never")
	replay := runFlags.String("replay", "", "terminal_app: drive the program from this JSON Lines event file; each handled event is written to stdout as a howlframe.terminal_replay/v1 record and no effect is executed")
	maxRequest := runFlags.Int("max-request-bytes", vm.DefaultLimits.MaxRequestBodyBytes, "HTTP route request body ceiling in bytes for parse_json")
	accessLog := runFlags.Bool("access-log", false, "write one access line per HTTP request to stderr")
	listenHost := runFlags.String("listen-host", "", "HTTP listen IP literal (default all interfaces)")
	ephemeralHTTPListener := runFlags.Bool("ephemeral-http-listener", false, "bind HTTP server to an OS-assigned port on an explicit loopback IP")
	timingLog := runFlags.Bool("timing-log", false, "diagnostic: write per-request timing and slow store-write timing lines to stderr")
	deadline := runFlags.String("deadline", "", "optional positive wall-clock duration (e.g. 5s)")
	var adapterPolicy vm.ExecutionPolicy
	runFlags.Var(vm.AdapterDeadlineFlag{Policy: &adapterPolicy}, "adapter-deadline", "runner-owned model-adapter budget (positive duration, maximum 30s)")

	runFlags.Usage = func() {
		fmt.Println("Usage: howlframe run [options] <artifact-or-source> [-- arguments...]")
		runFlags.PrintDefaults()
	}
	runFlags.Parse(os.Args[2:])

	if runFlags.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "Missing artifact file")
		runFlags.Usage()
		os.Exit(1)
	}
	if *target != "" && strings.HasPrefix(*target, "-") {
		fmt.Fprintln(os.Stderr, "flag needs an argument: --target")
		runFlags.Usage()
		os.Exit(1)
	}

	targetVal := strings.ToLower(strings.TrimSpace(*target))
	if *ephemeralHTTPListener {
		switch {
		case targetVal != "bytecode" && targetVal != "bc":
			fmt.Fprintln(os.Stderr, "--ephemeral-http-listener requires bytecode target")
			os.Exit(2)
		case !net.ParseIP(*listenHost).IsLoopback():
			fmt.Fprintln(os.Stderr, "--ephemeral-http-listener requires an explicit loopback --listen-host IP literal")
			os.Exit(2)
		case *replay != "":
			fmt.Fprintln(os.Stderr, "--ephemeral-http-listener is incompatible with --replay")
			os.Exit(2)
		case *receiptPath != "":
			fmt.Fprintln(os.Stderr, "--ephemeral-http-listener is incompatible with --receipt")
			os.Exit(2)
		}
	}

	inputFile := runFlags.Arg(0)
	var programArgs []string
	if runFlags.NArg() > 1 {
		programArgs = runFlags.Args()[1:]
	}

	content, err := os.ReadFile(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot read file: %v\n", err)
		os.Exit(1)
	}

	if *maxInst <= 0 {
		fmt.Fprintln(os.Stderr, "-max-instructions must be greater than zero")
		os.Exit(2)
	}

	if *maxCallDepth <= 0 {
		fmt.Fprintln(os.Stderr, "-max-call-depth must be greater than zero")
		os.Exit(2)
	}
	if *maxStartupInst < 0 {
		fmt.Fprintln(os.Stderr, "-max-startup-instructions must not be negative")
		os.Exit(2)
	}

	var executionPolicy vm.ExecutionPolicy
	switch targetVal {
	case "interpreter", "run", "bytecode", "bc":
		// The interpreter accepts the run flags but only bytecode uses the
		// execution policy. Validate resource values before either target runs.
		host := *listenHost
		if targetVal == "interpreter" || targetVal == "run" {
			host = ""
		}
		var policyErr error
		executionPolicy, policyErr = configureBytecodeExecutionPolicy(
			runFlags,
			*maxInst, *maxStartupInst, *maxCallDepth,
			*maxMemory, *maxFetch, *maxExec, *maxRequest, *deadline, adapterPolicy.AdapterDeadline,
			*maxProcesses, *maxExecMillis,
			*maxEventInst, *maxEventMemory, *maxStateBytes,
			host, *accessLog, *timingLog,
		)
		if policyErr != nil {
			fmt.Fprintln(os.Stderr, policyErr)
			os.Exit(2)
		}
	}

	switch targetVal {
	case "interpreter", "run":
		if adapterPolicy.AdapterDeadline != 0 {
			fmt.Fprintln(os.Stderr, "--adapter-deadline requires bytecode target")
			os.Exit(2)
		}
		if *receiptPath != "" {
			fmt.Fprintln(os.Stderr, "--receipt requires bytecode target; interpreter receipts are unsupported")
			os.Exit(1)
		}
		root, _ := parseAndPrepareProgram(inputFile, content)
		hfirModule := filepath.Base(inputFile)
		runHFIRGate(root, hfirModule, hfirTargetInterpreter)
		os.Exit(vm.Interpret(root, programArgs, parseAllowedCaps(*allowCaps), os.Stdin, os.Stdout, os.Stderr))

	case "bytecode", "bc":
		executionPolicy.Limits.EphemeralHTTPListener = *ephemeralHTTPListener
		executionPolicy.Limits.TerminalReplay = *replay
		switch *color {
		case "auto", "always", "never":
			executionPolicy.Limits.TerminalColor = *color
		default:
			fmt.Fprintf(os.Stderr, "-color must be auto, always or never, got %q\n", *color)
			os.Exit(2)
		}

		var prog *bytecode.BCProgram
		if strings.HasSuffix(inputFile, ".howl") {
			root, _ := parseAndPrepareProgram(inputFile, content)
			hfirModule := filepath.Base(inputFile)
			runHFIRGate(root, hfirModule, hfirTargetBytecode)
			prog = compileValidatedBytecodeOrExit(root)
			if *receiptPath != "" {
				var canonical bytes.Buffer
				if err := bytecode.WriteArtifact(&canonical, prog); err != nil {
					fmt.Fprintf(os.Stderr, "Cannot serialize receipt artifact: %v\n", err)
					os.Exit(1)
				}
				content = canonical.Bytes()
			}
		} else {
			var err error
			prog, err = bytecode.ReadArtifact(bytes.NewReader(content))
			if err != nil {
				fmt.Fprintf(os.Stderr, "Cannot parse bytecode: %v\n", err)
				os.Exit(1)
			}
		}
		os.Exit(runBytecodeArtifact(prog, content, programArgs, executionPolicy, parseAllowedCaps(*allowCaps), *receiptPath))

	default:
		fmt.Fprintf(os.Stderr, "Unknown target %q: valid run targets are bytecode, interpreter\n", *target)
		os.Exit(1)
	}
}

func printRequiredCapabilities(content []byte) {
	prog, err := bytecode.ReadArtifact(bytes.NewReader(content))
	if err != nil {
		ast.ReportError(fmt.Sprintf("Cannot parse bytecode: %v", err), 0, 0)
	}
	// Successful validation guarantees the HFBC magic and format fields are present.
	report := struct {
		bytecode.Report
		HFBCFormat string `json:"hfbc_format"`
	}{
		Report:     bytecode.RequiredCapabilities(prog),
		HFBCFormat: strconv.FormatUint(uint64(binary.LittleEndian.Uint32(content[4:8])), 10),
	}
	data, err := json.Marshal(report)
	if err != nil {
		ast.ReportError(err.Error(), 0, 0)
	}
	fmt.Println(string(data))
}
func inspectArtifact() {
	flags := flag.NewFlagSet("inspect", flag.ExitOnError)
	caps := flags.Bool("caps", false, "report required capabilities as compact JSON without execution")
	report := flags.Bool("report", false, "emit canonical howlframe.verification_report/v0 JSON without executing")
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: howlframe inspect (--caps | --report) <artifact.hfbc>")
	}
	flags.Parse(os.Args[2:])
	if flags.NArg() < 1 {
		flags.Usage()
		os.Exit(1)
	}
	artifact := flags.Arg(0)
	resumeSubcommandTrailingFlags(flags, artifact, "artifact file", flags.Args()[1:])
	if *caps == *report {
		flags.Usage()
		os.Exit(1)
	}
	if *report {
		os.Exit(emitVerificationReport(buildInspectReport(artifact)))
	}
	data, err := os.ReadFile(artifact)
	if err != nil {
		ast.ReportError(fmt.Sprintf("Cannot read file: %v", err), 0, 0)
	}
	printRequiredCapabilities(data)
}

var errInvalidListenHost = errors.New("--listen-host must be an IP literal")

func configureBytecodeExecutionPolicy(
	fs *flag.FlagSet,
	maxInst, maxStartupInst, maxCallDepth, maxMemory, maxFetch, maxExec, maxRequest int,
	deadline string,
	adapterDeadline time.Duration,
	maxProcesses, maxExecMillis, maxEventInst, maxEventMemory, maxStateBytes int,
	listenHost string,
	accessLog, timingLog bool,
) (vm.ExecutionPolicy, error) {
	policy, err := resourcePolicy(maxMemory, maxFetch, maxExec, maxRequest, deadline)
	if err != nil {
		return policy, err
	}
	if maxInst <= 0 {
		return policy, fmt.Errorf("-max-instructions must be greater than zero; unlimited execution is not supported")
	}
	if maxCallDepth <= 0 {
		return policy, fmt.Errorf("-max-call-depth must be greater than zero; unlimited recursion is not supported")
	}
	if maxStartupInst < 0 {
		return policy, fmt.Errorf("-max-startup-instructions must not be negative")
	}
	policy.AdapterDeadline = adapterDeadline
	policy.Limits.MaxInstructions = maxInst
	policy.Limits.MaxStartupInstructions = startupInstructionLimit(fs, maxStartupInst)
	if err := applyEventLimits(&policy, maxEventInst, maxEventMemory, maxStateBytes); err != nil {
		return policy, err
	}
	if err := applyProcessLimits(&policy, maxProcesses, maxExecMillis); err != nil {
		return policy, err
	}
	if listenHost != "" && net.ParseIP(listenHost) == nil {
		return policy, errInvalidListenHost
	}
	policy.Limits.HTTPListenHost = listenHost
	policy.Limits.LogRequests = accessLog
	policy.Limits.LogTiming = timingLog
	policy.Limits.MaxCallDepth = maxCallDepth
	return policy, nil
}

func resourcePolicy(memory, fetch, output, request int, deadline string) (vm.ExecutionPolicy, error) {
	policy := vm.DefaultExecutionPolicy()
	for _, limit := range []struct {
		name  string
		value int
	}{{"max-memory-bytes", memory}, {"max-fetch-bytes", fetch}, {"max-exec-output-bytes", output}, {"max-request-bytes", request}} {
		if limit.value <= 0 {
			return policy, fmt.Errorf("-%s must be greater than zero; unlimited resource usage is not supported", limit.name)
		}
	}
	policy.Limits.MaxMemoryBytes = memory
	policy.Limits.MaxFetchBodyBytes = fetch
	policy.Limits.MaxExecOutputBytes = output
	policy.Limits.MaxRequestBodyBytes = request
	if deadline != "" {
		d, err := time.ParseDuration(deadline)
		if err != nil {
			return policy, fmt.Errorf("-deadline invalid duration: %w", err)
		}
		if d <= 0 {
			return policy, fmt.Errorf("-deadline must be greater than zero")
		}
		policy.Deadline = d
	}
	return policy, nil
}

// applyProcessLimits validates the run command's exec process flags. A zero
// or negative process ceiling would mean unlimited and is refused; a zero
// per-call bound means none.
func applyProcessLimits(policy *vm.ExecutionPolicy, maxProcesses, maxExecMillis int) error {
	if maxProcesses <= 0 {
		return fmt.Errorf("-max-processes must be greater than zero; unlimited processes are not supported")
	}
	if maxExecMillis < 0 {
		return fmt.Errorf("-max-exec-millis must not be negative")
	}
	policy.Limits.MaxProcesses = maxProcesses
	policy.Limits.MaxExecMillis = maxExecMillis
	return nil
}

// applyEventLimits validates the terminal_app per-event flags; each must be
// finite and positive like every other limit.
func applyEventLimits(policy *vm.ExecutionPolicy, instructions, memory, state int) error {
	for _, l := range []struct {
		name  string
		value int
	}{{"max-event-instructions", instructions}, {"max-event-memory-bytes", memory}, {"max-state-bytes", state}} {
		if l.value <= 0 {
			return fmt.Errorf("-%s must be greater than zero; unlimited resource usage is not supported", l.name)
		}
	}
	policy.Limits.MaxEventInstructions = instructions
	policy.Limits.MaxEventMemoryBytes = memory
	policy.Limits.MaxStateBytes = state
	return nil
}

// runBytecodeArtifact keeps the legacy path unchanged when reporting is absent.
func runBytecodeArtifact(prog *bytecode.BCProgram, artifact []byte, args []string, policy vm.ExecutionPolicy, caps []capability.Capability, receiptPath string) int {
	if receiptPath == "" {
		return vm.RunBytecodeWithPolicy(prog, args, policy, caps, os.Stdin, os.Stdout, os.Stderr)
	}
	digest := sha256.Sum256(artifact)
	code, receipt := vm.RunBytecodeWithReceipt(prog, args, policy, caps, os.Stdin, os.Stdout, os.Stderr, fmt.Sprintf("%x", digest), Version)
	if err := writeExecutionReceipt(receiptPath, receipt); err != nil {
		fmt.Fprintf(os.Stderr, "Cannot write execution receipt: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

func writeExecutionReceipt(path string, receipt vm.ExecutionReceipt) error {
	data, err := receipt.JSON()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".howlframe-receipt-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	// CreateTemp uses 0600; receipts may contain sensitive resource names.
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// rejectUnsupportedTargetSugar fails closed when a Go or JS build would emit
// broken code. The core-library built-ins (#138: list_slice, str_slice,
// str_len, index_of, map_list, filter, reduce, sum, min, max, reverse,
// count_by, sort) and nz desugar into let-expressions in value position, which
// the Go and JS backends emit as statements, so the output does not compile.
// Their expansions are recognized by the desugar temporaries (__cl*, __nz),
// so a user variable or defun with the same name is not rejected. It runs
// before any file is written: nonzero exit, no "Built", no output.
func rejectUnsupportedTargetSugar(root *ast.Node, target string) {
	// JavaScript emits the let-expressions these lower to (see
	// rejectUnsupportedTargetValueForms), so only Go still refuses them.
	if target != "go" {
		return
	}
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		if n == nil {
			return
		}
		if n.Type == "SYMBOL" && (strings.HasPrefix(n.Value, "__cl") || n.Value == "__nz") {
			what := "a core-library built-in (list_slice, str_slice, str_len, index_of, map_list, filter, reduce, sum, min, max, reverse, count_by, sort)"
			if n.Value == "__nz" {
				what = "nz"
			}
			ast.ReportError(fmt.Sprintf("UNSUPPORTED_ON_TARGET: %s is not supported on --target=%s (it lowers to a let-expression this backend cannot emit); build for the bytecode target instead", what, target), n.Line, n.Column)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

// targetStatementForms are heads whose sub-forms the Go/JS backends emit as
// statements. Their bodies are statement positions; see targetValueArgs for
// which operands are values.
var targetStatementForms = map[string]bool{
	"cli_app": true, "web_app": true, "wasm_app": true, "do": true, "let": true, "if": true,
	"for": true, "while": true, "defun": true, "lambda": true, "switch": true,
	"cond": true, "try": true, "try_let": true, "catch": true, "route": true,
	"http_server": true, "test": true, "spawn": true, "task": true,
}

// rejectUnsupportedTargetValueForms fails closed when a let, do, if, try_let,
// for or while is used as a value (an operand, a let binding or a call argument) on
// --target=go|js. Those backends emit these forms as statements, so the
// output would not compile; desugared sugar (all/any, ver_gt/ver_ge,
// starts_with, list_contains, map_has, not, list_get/parse_json operand
// binding, ...) reaches the backend in exactly this shape (#141).
//
// On --target=js a let, do, if or try_let in value position is accepted instead and
// returned, so the build can wrap it as a value block once checking is done
// (javascript.WrapValueForms). A return inside such a form is refused: it
// would return from the generated arrow, not from the enclosing function.
// for and while still have no value form on either target.
func rejectUnsupportedTargetValueForms(root *ast.Node, target string) []*ast.Node {
	js := target == "js" || target == "javascript"
	if target != "go" && !js {
		return nil
	}
	var valueForms []*ast.Node
	isForm := func(n *ast.Node) string {
		if n == nil || n.Type != "List" || len(n.Children) == 0 || n.Children[0].Type != "SYMBOL" {
			return ""
		}
		switch h := n.Children[0].Value; h {
		case "let", "do", "if", "try_let", "for", "while":
			return h
		}
		return ""
	}
	var walk func(n *ast.Node, value bool)
	walk = func(n *ast.Node, value bool) {
		if n == nil {
			return
		}
		if value {
			if h := isForm(n); h != "" && js && (h == "let" || h == "do" || h == "if" || h == "try_let") {
				rejectReturnInsideValueForm(n, h)
				valueForms = append(valueForms, n)
			} else if h != "" {
				ast.ReportError(fmt.Sprintf("UNSUPPORTED_ON_TARGET: %s used as a value is not supported on --target=%s (this backend emits it as a statement, so the output would not compile; sugar such as all/any, ver_gt/ver_ge, not, starts_with/ends_with, list_contains, map_has, nz, the core-library built-ins and list_get/parse_json on a computed operand lowers to this shape); build for the bytecode target instead", h, target), n.Line, n.Column)
				return
			}
		}
		if n.Type != "List" || len(n.Children) == 0 {
			for _, c := range n.Children {
				walk(c, false)
			}
			return
		}
		head := ""
		if n.Children[0].Type == "SYMBOL" {
			head = n.Children[0].Value
		}
		args := n.Children[1:]
		switch {
		case head == "dict":
			// (dict (k v) ...): each v is a value; the pair itself is not a form.
			for _, pair := range args {
				if pair.Type == "List" && len(pair.Children) == 2 {
					walk(pair.Children[1], true)
				} else {
					walk(pair, false)
				}
			}
		case head == "let" && len(args) >= 1:
			b := args[0]
			for k := 1; k < len(b.Children); k += 2 {
				walk(b.Children[k], true)
			}
			for _, c := range args[1:] {
				walk(c, false)
			}
		case head == "if" && len(args) >= 1:
			walk(args[0], true)
			for _, c := range args[1:] {
				walk(c, value)
			}
		case (head == "for") && len(args) >= 2:
			walk(args[1], true)
			for _, c := range args[2:] {
				walk(c, false)
			}
		case head == "while" && len(args) >= 1:
			walk(args[0], true)
			for _, c := range args[1:] {
				walk(c, false)
			}
		case targetStatementForms[head] || head == "":
			for _, c := range n.Children {
				walk(c, false)
			}
		default:
			for _, c := range args {
				walk(c, true)
			}
		}
	}
	walk(root, false)
	return valueForms
}

// rejectReturnInsideValueForm refuses an explicit return inside a value-position
// form. Function and lambda bodies inside it are their own scope.
func rejectReturnInsideValueForm(form *ast.Node, head string) {
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		if n == nil || n.Type != "List" || len(n.Children) == 0 {
			return
		}
		switch n.Children[0].Value {
		case "lambda", "defun":
			return
		case "return":
			ast.ReportError(fmt.Sprintf("UNSUPPORTED_ON_TARGET: return inside %s used as a value is not supported on --target=js (it would leave only the value block, not the function); bind the value with let and return it after", head), n.Line, n.Column)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(form)
}

// rejectUnsupportedTargetControlflow fails closed on --target=go|js for the
// records and JSON sugar (ast.RecordHeads: rec, get, put, read_json,
// write_json, pluck, select, group_by, merge) and the heldout-v2 control-flow
// and core built-ins (%, //, break, range, max_by,
// min_by, sort_by, pad_left, pad_right, str_repeat, rtrim, ltrim, to_base),
// n-ary if (elif chains) and let destructuring. They are bytecode-target sugar:
// the expansions use let-expressions in value position or loop flags the Go
// and JS backends do not emit. It runs on the source tree before desugaring,
// before any file is written: nonzero exit, no "Built", no output.
func rejectUnsupportedTargetControlflow(root *ast.Node, target string) {
	if target != "go" && target != "js" && target != "javascript" {
		return
	}
	heads := map[string]bool{}
	for _, h := range ast.ControlflowHeads {
		heads[h] = true
	}
	for _, h := range ast.RecordHeads {
		heads[h] = true
	}
	fail := func(what string, n *ast.Node) {
		ast.ReportError(fmt.Sprintf("UNSUPPORTED_ON_TARGET: %s is not supported on --target=%s (control-flow/core built-ins are bytecode-target sugar); build for the bytecode target instead", what, target), n.Line, n.Column)
	}
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		if n == nil || n.Type != "List" {
			return
		}
		if len(n.Children) > 0 && n.Children[0].Type == "SYMBOL" {
			switch h := n.Children[0].Value; {
			case heads[h]:
				fail(h, n)
			case h == "if" && len(n.Children) > 4:
				fail("n-ary if (elif chain)", n)
			case h == "let" && len(n.Children) > 1 && n.Children[1] != nil:
				for i, b := range n.Children[1].Children {
					if i%2 == 0 && b != nil && b.Type == "List" && len(n.Children[1].Children)%2 == 0 {
						fail("let destructuring", b)
					}
				}
			}
		}
		// Binding and parameter lists are syntax containers, not calls.
		// Visit initializer expressions without interpreting binding names as heads.
		if len(n.Children) > 0 && n.Children[0].Type == "SYMBOL" {
			switch n.Children[0].Value {
			case "let", "try_let":
				if len(n.Children) > 1 && n.Children[1] != nil {
					for i, value := range n.Children[1].Children {
						if i%2 == 1 {
							walk(value)
						}
					}
				}
				for i := 2; i < len(n.Children); i++ {
					walk(n.Children[i])
				}
				return
			case "defun":
				for i := 3; i < len(n.Children); i++ {
					walk(n.Children[i])
				}
				return
			case "lambda":
				for i := 2; i < len(n.Children); i++ {
					walk(n.Children[i])
				}
				return
			case "dict":
				for _, pair := range n.Children[1:] {
					if pair != nil && pair.Type == "List" && len(pair.Children) == 2 {
						walk(pair.Children[0])
						walk(pair.Children[1])
					} else {
						walk(pair)
					}
				}
				return
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

// compileViaModelAdapter sends a source-lowered graph through the public model
// adapter boundary exactly as a model candidate would arrive: encoded as
// hfir-model-adapter/v1 JSON, strictly decoded, verified and lowered by
// CompileCandidate. It exists so tests can prove the adapter covers every
// program -compile-hfir-bc accepts.
func compileViaModelAdapter(graph *hfir.Graph) (*bytecode.BCProgram, []hfir.Diagnostic) {
	data, err := hfir.EncodeCandidateTransport(graph)
	if err != nil {
		return nil, []hfir.Diagnostic{{Code: "HFIR_TRANSPORT_INVALID", Severity: hfir.SeverityError, Message: err.Error()}}
	}
	candidate, diags := hfir.DecodeCandidate(data)
	if len(diags) > 0 {
		for i := range diags {
			diags[i].Message = fmt.Sprintf("model adapter: %s: %s (node %s)", diags[i].Code, diags[i].Message, diags[i].RelatedNode)
		}
		return nil, diags
	}
	return hfir.CompileCandidate(candidate)
}

// interopCommand is one entry of the howl.interop/v1 descriptor. See
// https://github.com/howlcipher/howl/blob/main/docs/INTEROP.md.
type interopCommand struct {
	Path  []string `json:"path"`
	Flags []string `json:"flags"`
	JSON  bool     `json:"json"`
	Emits []string `json:"emits,omitempty"`
}

type interopDescriptor struct {
	Schema      string            `json:"schema"`
	Component   string            `json:"component"`
	Version     string            `json:"version"`
	HFBCFormat  string            `json:"hfbc_format"`
	Commands    []interopCommand  `json:"commands"`
	ExitCodes   map[string]string `json:"exit_codes"`
	Env         []string          `json:"env"`
	Consumes    []any             `json:"consumes"`
	Description string            `json:"description"`
}

// The flag lists mirror the flag sets in howlframe.go;
// TestInteropDescriptorMatchesFlagSets keeps them in step.
var interopCommands = []interopCommand{
	{Path: []string{"agent"}, Flags: []string{}, JSON: true, Emits: []string{agent.Schema}},
	{Path: []string{"agent", "capabilities"}, Flags: []string{"--target"}, JSON: true, Emits: []string{agent.Schema}},
	{Path: []string{"agent", "describe"}, Flags: []string{"--target"}, JSON: true, Emits: []string{agent.Schema}},
	{Path: []string{"agent", "check"}, Flags: []string{"--json", "--target"}, JSON: true, Emits: []string{agent.Schema}},
	{Path: []string{"agent", "explain"}, Flags: []string{}, JSON: true, Emits: []string{agent.Schema}},
	{Path: []string{"agent", "snapshot"}, Flags: []string{"--task", "--root", "--bundle", "--state-dir", "--source", "--claim", "--next"}, JSON: true, Emits: []string{agent.SessionSchema}},
	{Path: []string{"agent", "context"}, Flags: []string{"--task", "--root", "--bundle", "--state-dir"}, JSON: true, Emits: []string{agent.SessionSchema}},
	{Path: []string{"agent", "status"}, Flags: []string{"--verified", "--task", "--root", "--bundle", "--state-dir"}, JSON: true, Emits: []string{agent.SessionSchema}},
	{Path: []string{}, Flags: []string{
		"--version", "-o", "-run", "-compile-bc", "-compile-hfir-bc", "-hfir-adapter-roundtrip", "-compile-wasm",
		"-required-caps", "-receipt", "-run-bc", "-allow-caps", "-max-instructions", "-max-startup-instructions", "-max-call-depth",
		"-max-memory-bytes", "-max-fetch-bytes", "-max-exec-output-bytes", "-max-processes", "-max-exec-millis",
		"-max-event-instructions", "-max-event-memory-bytes", "-max-state-bytes", "-max-request-bytes", "-access-log",
		"-timing-log", "-listen-host", "-deadline", "-adapter-deadline", "-validate", "-mask-plan", "-optimization-plan",
	}, Emits: []string{"howlframe.receipt/v0"}},
	{Path: []string{"inspect"}, Flags: []string{"--caps", "--report"}, JSON: true, Emits: []string{verification.ReportSchema}},
	{Path: []string{"check"}, Flags: []string{"--profile", "--target", "--json"}, JSON: true, Emits: []string{verification.ReportSchema}},
	{Path: []string{"build"}, Flags: []string{"-o", "--profile", "--target", "--host", "--tests", "--inline-module", "--module"}},
	{Path: []string{"run"}, Flags: []string{
		"--receipt", "--target", "--allow-caps", "--max-instructions", "--max-startup-instructions", "--max-call-depth", "--max-memory-bytes",
		"--max-fetch-bytes", "--max-exec-output-bytes", "--max-processes", "--max-exec-millis", "--max-event-instructions", "--max-event-memory-bytes", "--max-state-bytes", "--replay", "--color", "--max-request-bytes", "--access-log", "--timing-log", "--listen-host", "--ephemeral-http-listener",
		"--deadline", "--adapter-deadline",
	}, Emits: []string{"howlframe.receipt/v0"}},
	{Path: []string{"version"}, Flags: []string{}},
	{Path: []string{"help"}, Flags: []string{}},
	{Path: []string{"interop"}, Flags: []string{"--json"}, JSON: true, Emits: []string{"howl.interop/v1"}},
}

func interopDescription() interopDescriptor {
	return interopDescriptor{
		Schema:     "howl.interop/v1",
		Component:  "howlframe",
		Version:    Version,
		HFBCFormat: HFBCFormatVersion,
		Commands:   interopCommands,
		ExitCodes: map[string]string{
			"0": "ok; under run, the program's own exit status passes through",
			"1": "error: a diagnostic (JSON on stdout for compile errors) or a runtime trap",
			"2": "invalid resource flag (zero, negative, or non-numeric limit)",
		},
		Env:         []string{},
		Consumes:    []any{},
		Description: "HowlFrame language toolchain and capability-bounded VM; runs no other Howl component.",
	}
}

// printInterop answers `howlframe interop --json`. The descriptor is the
// same with or without --json; the flag exists so every component answers
// the same command line.
func printInterop(args []string) {
	for _, a := range args {
		if a != "--json" && a != "-json" {
			fmt.Fprintf(os.Stderr, "Usage: howlframe interop --json\nunknown argument %q\n", a)
			os.Exit(1)
		}
	}
	out, _ := json.MarshalIndent(interopDescription(), "", "  ")
	fmt.Println(string(out))
}

func resolveCheckTarget(raw string) (string, hfirTarget, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", hfirTargetNone, nil
	case "bytecode", "bc":
		return "bytecode", hfirTargetBytecode, nil
	case "go":
		return "go", hfirTargetGo, nil
	case "js", "javascript":
		return "javascript", hfirTargetJavaScript, nil
	case "wasm":
		return "wasm", hfirTargetWasm, nil
	case "wasmgc":
		return "wasmgc", hfirTargetWasmGC, nil
	case "interpreter":
		return "interpreter", hfirTargetInterpreter, nil
	default:
		return raw, hfirTargetNone, fmt.Errorf("unknown target %q: valid check targets are bytecode, go, js, wasm, wasmgc, interpreter", raw)
	}
}

func newVerificationReport(target, profile string, extraLimitations ...string) verification.Report {
	blocking := make([]string, 0, len(hfirBlockingCodes))
	for code := range hfirBlockingCodes {
		blocking = append(blocking, code)
	}
	return verification.Report{
		Target:  target,
		Profile: profile,
		Versions: verification.Versions{
			Compiler:          Version,
			HFBCFormat:        HFBCFormatVersion,
			ConstructRegistry: len(construct.Table()),
			HFIRVerifier:      hfir.DiagnosticContractVersion,
		},
		HFIRBlockingCodes: blocking,
		Limitations:       extraLimitations,
	}
}

func emitVerificationReport(r verification.Report) int {
	r.Finalize()
	out, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(out))
	if r.Passed {
		return 0
	}
	return 1
}

func captureCheckStdout(fn func()) string {
	r, w, err := os.Pipe()
	if err != nil {
		fn()
		return ""
	}
	orig := os.Stdout
	os.Stdout = w
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		_ = r.Close()
		close(done)
	}()
	func() {
		defer func() {
			os.Stdout = orig
			_ = w.Close()
		}()
		fn()
	}()
	<-done
	return strings.TrimSpace(buf.String())
}

func formatCatchDiagnostic(caught *ast.ErrorOutput) (codes, diagnostics []string) {
	if caught == nil {
		return nil, nil
	}
	if code := verification.ExtractErrorCode(caught.Reason); code != "" {
		codes = []string{code}
	}
	msg := caught.Reason
	if caught.Line > 0 || caught.Column > 0 {
		msg = fmt.Sprintf("%s (line %d, col %d)", caught.Reason, caught.Line, caught.Column)
	}
	return codes, []string{msg}
}

func hfirDiagSummary(diags []hfir.Diagnostic) (allCodes, msgs []string, hasBlocking bool) {
	for _, d := range diags {
		if d.Code != "" {
			allCodes = append(allCodes, d.Code)
		}
		msgs = append(msgs, fmt.Sprintf("%s: %s (line %d, col %d)", d.Code, d.Message, d.Location.Line, d.Location.Column))
		if d.Severity == hfir.SeverityError && hfirBlockingCodes[d.Code] {
			hasBlocking = true
		}
	}
	return allCodes, msgs, hasBlocking
}

func appendCheck(r *verification.Report, name, status, version, summary string, codes, diagnostics []string) {
	r.Checks = append(r.Checks, verification.Check{
		Name:        name,
		Status:      status,
		Version:     version,
		Codes:       codes,
		Summary:     summary,
		Diagnostics: diagnostics,
	})
}

func failCheckStage(r *verification.Report, name, version, summary string, codes, diagnostics []string) verification.Report {
	appendCheck(r, name, verification.StatusFail, version, summary, codes, diagnostics)
	r.Checks = verification.AppendRemainingSkipped(r.Checks, verification.StandardPipelineChecks, "skipped after prior verification failure")
	r.Finalize()
	return *r
}

func validateInMemoryBytecode(root *ast.Node) (sha string, funcs int, errCode, errSummary string, err error) {
	prog := bytecode.CompileToBytecode(root)
	if err := bytecode.ValidateProgram(prog); err != nil {
		return "", 0, "BYTECODE_INVALID", "bytecode structural validation failed", err
	}
	var buf bytes.Buffer
	if err := bytecode.WriteValidatedArtifact(&buf, prog); err != nil {
		return "", 0, "HFBC_ENCODE_ERROR", "HFBC artifact encoding failed", err
	}
	sum := sha256.Sum256(buf.Bytes())
	return fmt.Sprintf("%x", sum), len(prog.Functions) + 1, "", "", nil
}

func buildCheckReport(inputFile, profileName, rawTarget string) verification.Report {
	canonTarget, gateTarget, targetErr := resolveCheckTarget(rawTarget)
	r := newVerificationReport(canonTarget, profileName)
	if targetErr != nil {
		return failCheckStage(&r, "hfir_gate", hfir.DiagnosticContractVersion, "invalid target option", []string{"UNKNOWN_TARGET"}, []string{targetErr.Error()})
	}

	content, err := os.ReadFile(inputFile)
	if err != nil {
		return failCheckStage(&r, "parser", Version, "unable to read source file", []string{"SOURCE_IO_ERROR"}, []string{err.Error()})
	}

	var root *ast.Node
	var parseCaught *ast.ErrorOutput
	warnings := captureCheckStdout(func() {
		parseCaught = ast.RunCatchingErrors(func() {
			root = parseSourceAST(inputFile, content)
			parser.ExpandIncludes(root, filepath.Dir(inputFile), 0)
			ast.ResolveModules(root)
			ast.ApplyPatches(root)
			root = ast.ApplyWithContext(root, nil)
		})
	})
	var parseDiags []string
	if warnings != "" {
		parseDiags = strings.Split(warnings, "\n")
	}
	if parseCaught != nil {
		codes, msgs := formatCatchDiagnostic(parseCaught)
		return failCheckStage(&r, "parser", Version, "source parsing or module expansion failed", codes, append(msgs, parseDiags...))
	}
	appendCheck(&r, "parser", verification.StatusPass, Version, "parsed source AST and expanded modules cleanly", nil, parseDiags)

	if violations := construct.CheckArity(root); len(violations) > 0 {
		msgs := make([]string, 0, len(violations))
		for _, v := range violations {
			msgs = append(msgs, fmt.Sprintf("%s (line %d, col %d)", v.Message(), v.Line, v.Column))
		}
		return failCheckStage(&r, "construct_registry", HFBCFormatVersion, "construct arity check failed", []string{"ARITY_ERROR"}, msgs)
	}
	appendCheck(&r, "construct_registry", verification.StatusPass, HFBCFormatVersion, fmt.Sprintf("verified arity across %d registered constructs", len(construct.Table())), nil, nil)

	profile, profileErr := construct.LookupProfile(profileName)
	if profileErr != nil {
		return failCheckStage(&r, "profile_policy", HFBCFormatVersion, "unknown construct profile", []string{"PROFILE_UNKNOWN"}, []string{profileErr.Error()})
	}
	if preDiags := hfir.VerifyProfile(root, profile, inputFile, canonTarget); len(preDiags) > 0 {
		codes, msgs, _ := hfirDiagSummary(preDiags)
		return failCheckStage(&r, "profile_policy", hfir.DiagnosticContractVersion, "construct profile policy violation", codes, msgs)
	}

	preCheckerCaught := ast.RunCatchingErrors(func() {
		rejectUnsupportedTargetControlflow(root, canonTarget)
	})
	if preCheckerCaught == nil {
		if desugarCaught := ast.RunCatchingErrors(func() { ast.Desugar(root) }); desugarCaught != nil {
			codes, msgs := formatCatchDiagnostic(desugarCaught)
			return failCheckStage(&r, "profile_policy", Version, "AST desugaring failed", codes, msgs)
		}
		if postDiags := hfir.VerifyProfile(root, profile, inputFile, ""); len(postDiags) > 0 {
			codes, msgs, _ := hfirDiagSummary(postDiags)
			return failCheckStage(&r, "profile_policy", hfir.DiagnosticContractVersion, "desugared construct profile policy violation", codes, msgs)
		}
	}
	appendCheck(&r, "profile_policy", verification.StatusPass, hfir.DiagnosticContractVersion, fmt.Sprintf("construct profile %q permitted all forms", profileName), nil, nil)

	if preCheckerCaught != nil {
		codes, msgs := formatCatchDiagnostic(preCheckerCaught)
		return failCheckStage(&r, "checker", Version, "target control-flow compatibility check failed", codes, msgs)
	}
	if checkerCaught := ast.RunCatchingErrors(func() {
		rejectUnsupportedTargetSugar(root, canonTarget)
		rejectUnsupportedTargetValueForms(root, canonTarget)
		checker.Check(root)
	}); checkerCaught != nil {
		codes, msgs := formatCatchDiagnostic(checkerCaught)
		return failCheckStage(&r, "checker", Version, "semantic/type checking or target compatibility check failed", codes, msgs)
	}
	appendCheck(&r, "checker", verification.StatusPass, Version, "semantic, type, and target form checks passed", nil, nil)

	graph, lowerErr := hfir.LowerAST(root, filepath.Base(inputFile))
	if lowerErr != nil {
		return failCheckStage(&r, "hfir_gate", hfir.DiagnosticContractVersion, "HFIR lowering failed", []string{"HFIR_LOWERING_FAILED"}, []string{lowerErr.Error()})
	}
	diags := hfir.NewVerifier(graph, string(gateTarget)).Verify()
	diags = append(diags, hfir.VerifyConstructs(root, string(gateTarget))...)
	hfirCodes, hfirMsgs, hasBlocking := hfirDiagSummary(diags)
	if hasBlocking {
		return failCheckStage(&r, "hfir_gate", hfir.DiagnosticContractVersion, "blocking HFIR verification gate diagnostic reported", hfirCodes, hfirMsgs)
	}
	appendCheck(&r, "hfir_gate", verification.StatusPass, hfir.DiagnosticContractVersion, "passed HFIR structural verification and blocking policy gate", hfirCodes, hfirMsgs)

	if gateTarget == hfirTargetBytecode {
		sha, funcs, code, summary, err := validateInMemoryBytecode(root)
		if err != nil {
			return failCheckStage(&r, "artifact_validation", HFBCFormatVersion, summary, []string{code}, []string{err.Error()})
		}
		r.ArtifactSHA256 = sha
		appendCheck(&r, "artifact_validation", verification.StatusPass, HFBCFormatVersion, fmt.Sprintf("validated in-memory HFBC v%s artifact (%d functions)", HFBCFormatVersion, funcs), nil, nil)
	} else {
		appendCheck(&r, "artifact_validation", verification.StatusSkipped, HFBCFormatVersion, "skipped (pass --target=bytecode to validate compiled HFBC bytecode invariants)", nil, nil)
	}
	r.Finalize()
	return r
}

func buildInspectReport(artifact string) verification.Report {
	r := newVerificationReport("bytecode", "", "Binary inspection validates HFBC framing, opcodes, and structural bytecode invariants only; original source AST, profile policy, and HFIR checks are not available from .hfbc alone.")
	for _, stage := range verification.StandardPipelineChecks {
		if stage != "artifact_validation" {
			appendCheck(&r, stage, verification.StatusSkipped, "", "skipped (compiled .hfbc artifact inspection only)", nil, nil)
		}
	}
	failInspect := func(code, summary string, err error) verification.Report {
		appendCheck(&r, "artifact_validation", verification.StatusFail, HFBCFormatVersion, summary, []string{code}, []string{err.Error()})
		r.Finalize()
		return r
	}
	data, err := os.ReadFile(artifact)
	if err != nil {
		return failInspect("ARTIFACT_IO_ERROR", "unable to read artifact file", err)
	}
	sum := sha256.Sum256(data)
	r.ArtifactSHA256 = fmt.Sprintf("%x", sum)
	prog, err := bytecode.ReadArtifact(bytes.NewReader(data))
	if err != nil {
		return failInspect("HFBC_INVALID_ARTIFACT", "HFBC artifact failed decoding or structural validation", err)
	}
	req := bytecode.RequiredCapabilities(prog)
	appendCheck(&r, "artifact_validation", verification.StatusPass, HFBCFormatVersion, fmt.Sprintf("validated HFBC artifact (%d functions, %d required capabilities)", len(prog.Functions)+1, len(req.Capabilities)), nil, nil)
	r.Finalize()
	return r
}
