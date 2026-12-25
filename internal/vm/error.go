package vm

import (
	"encoding/json"
	"fmt"
	"github.com/howlcipher/howlframe/internal/bytecode"
	"time"
)

type VMError struct {
	Phase       string `json:"phase"`
	Code        string `json:"code"`
	Function    string `json:"function"`
	Instruction int    `json:"instruction"`
	Opcode      string `json:"opcode,omitempty"`
	NodeID      string `json:"node_id,omitempty"`
	Message     string `json:"message"`

	// ExecExitCode and ExecOutput describe a child that ran and exited
	// non-zero. They are never part of Error() (receipts, evidence and server
	// logs stay unchanged); only a try_let/catch binding sees them, through
	// CatchString, so a program can recover the exit status and the output.
	ExecExitCode int    `json:"-"`
	ExecOutput   []byte `json:"-"`
}

// execArgv turns the evaluated trailing arguments of exec into the argument
// vector. Each value is printed as text. As a special case, exactly one
// trailing argument that is a list is the whole argument vector, so a program
// can run a command whose argument count is only known at run time. The
// process:exec allow-list is checked against the final vector.
func execArgv(raw []any) []string {
	if len(raw) == 1 {
		switch list := raw[0].(type) {
		case *vmList:
			raw = list.Slice()
		case []any:
			raw = list
		case []byte:
			raw = bytesToAnySlice(list)
		}
	}
	args := make([]string, len(raw))
	for i, v := range raw {
		args[i] = fmt.Sprint(v)
	}
	return args
}

// RuntimeErrorSchema versions the runtime error object a consumer parses
// from stderr or a try_let binding (improvements.md #112). Fields are only
// ever added under this version; a removal or meaning change bumps it.
const RuntimeErrorSchema = "howlframe.runtime_error/v1"

type versionedVMError struct {
	Schema string `json:"schema"`
	VMError
}

type vmErrorWithExec struct {
	Schema string `json:"schema"`
	VMError
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
}

// CatchString is the error value a try_let catch binding receives. It equals
// Error() unless the error is a non-zero child exit, which adds "exit_code"
// and "output" (the child's combined stdout and stderr).
func (e *VMError) CatchString() string {
	if e.ExecExitCode == 0 {
		return e.Error()
	}
	b, _ := json.Marshal(vmErrorWithExec{Schema: RuntimeErrorSchema, VMError: *e, ExitCode: e.ExecExitCode, Output: string(e.ExecOutput)})
	return string(b)
}

func (e *VMError) Error() string {
	b, _ := json.Marshal(versionedVMError{Schema: RuntimeErrorSchema, VMError: *e})
	return string(b)
}

func NewRuntimeError(code string, fn string, ip int, op bytecode.Opcode, msg string, args ...any) *VMError {
	opName := ""
	if spec, ok := bytecode.Registry[op]; ok {
		opName = spec.Name
	}
	return &VMError{
		Phase:       "runtime",
		Code:        code,
		Function:    fn,
		Instruction: ip,
		Opcode:      opName,
		Message:     fmt.Sprintf(msg, args...),
	}
}

type VMLimits struct {
	MaxInstructions   int
	MaxMemoryBytes    int
	MaxCallDepth      int
	MaxFetchBodyBytes int
	// MaxRequestBodyBytes bounds a route's req.body read (parse_json); <=0 means the default.
	MaxRequestBodyBytes int
	// LogRequests (runner flag --access-log) writes one access line per HTTP request to stderr.
	// HTTPListenHost is a runner-owned IP literal; empty preserves all-interface binding.
	HTTPListenHost string
	// EphemeralHTTPListener selects an OS-assigned port on the configured loopback IP.
	EphemeralHTTPListener bool
	LogRequests           bool
	// LogTiming writes diagnostic-only request/store timing; it never changes authority.
	LogTiming          bool
	MaxExecOutputBytes int
	// MaxStartupInstructions is the instruction ceiling for the startup code of a
	// program that defines an HTTP server: everything that runs before the server
	// begins serving, such as validating persisted state, whose cost grows with the
	// stored data. Request handlers always use MaxInstructions, each with a fresh
	// budget. Zero means startup uses MaxInstructions like any other program; when
	// both are set the larger applies to startup.
	MaxStartupInstructions int
	// MaxProcesses bounds the exec children alive at once across the whole
	// run, including spawn bodies and route handlers (improvements.md #115).
	// <=0 means DefaultMaxProcesses; the run command refuses <=0 outright.
	MaxProcesses int
	// MaxExecMillis bounds each exec call's wall clock (improvements.md
	// #114). Zero means no per-call bound (only --deadline applies). A
	// program can neither read nor widen it.
	MaxExecMillis int
	// MaxEventInstructions, MaxEventMemoryBytes and MaxStateBytes bound each
	// terminal_app handler call: every event gets a fresh budget, so a long
	// interactive session never exhausts a cumulative one. <=0 means the
	// Default* value below.
	MaxEventInstructions int
	MaxEventMemoryBytes  int
	MaxStateBytes        int
	// TerminalReplay, when set, drives a terminal_app from this JSON Lines
	// event file instead of the terminal: effects are recorded to stdout as
	// howlframe.terminal_replay/v1 lines and never executed. Runner owned,
	// like --receipt; a program cannot read or set it.
	TerminalReplay string
	// TerminalColor is the runner's --color for terminal_app: "auto" (the
	// default; colour only on a terminal with NO_COLOR unset and TERM not
	// "dumb"), "always" or "never".
	TerminalColor string
	// processes is the run's shared live-child counter. VMLimits is copied
	// into every child VM by value, so the pointer is shared by all of them.
	processes *processBudget
}

// DefaultMaxProcesses is the live exec child ceiling when none is set.
const DefaultMaxProcesses = 32

// terminal_app per-event defaults.
const (
	DefaultMaxEventInstructions = 100000
	DefaultMaxEventMemoryBytes  = 16 * 1024 * 1024
	DefaultMaxStateBytes        = 1024 * 1024
)

// DefaultStartupInstructions is the startup ceiling the "run" command applies to
// HTTP server programs when --max-instructions was not given explicitly.
const DefaultStartupInstructions = 10_000_000

// ExecutionPolicy is authority supplied by the trusted bytecode runner. It
// may constrain an application, but application code cannot inspect or widen
// it. The zero value is fail-closed and permits no instruction execution.
type ExecutionPolicy struct {
	Limits VMLimits
	// Deadline is an optional wall-clock duration; zero means no deadline.
	Deadline time.Duration
	// AdapterDeadline is the runner-owned wall-clock budget for programs
	// produced by hfir.CompileCandidate (#175). Zero means
	// DefaultAdapterDeadline; values above MaxAdapterDeadline are clamped to
	// it. Model-authored candidates cannot set or widen it. A shorter
	// Deadline still applies.
	AdapterDeadline time.Duration
}

// DefaultAdapterDeadline is the model-adapter budget when the runner sets none.
const DefaultAdapterDeadline = time.Second

// MaxAdapterDeadline is the hard cap on a runner-owned adapter budget (#175).
const MaxAdapterDeadline = 30 * time.Second

// ParseAdapterDeadline validates a runner flag value such as "5s". It refuses
// zero, negative and over-cap durations instead of clamping them, so a runner
// typo cannot silently change the budget.
func ParseAdapterDeadline(raw string) (time.Duration, error) {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("-adapter-deadline invalid duration: %w", err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("-adapter-deadline must be greater than zero")
	}
	if d > MaxAdapterDeadline {
		return 0, fmt.Errorf("-adapter-deadline %s exceeds the %s hard cap", d, MaxAdapterDeadline)
	}
	return d, nil
}

// AdapterDeadlineFlag is a flag.Value for a runner's -adapter-deadline flag.
// It writes the validated budget into the runner's ExecutionPolicy.
type AdapterDeadlineFlag struct{ Policy *ExecutionPolicy }

func (f AdapterDeadlineFlag) String() string {
	if f.Policy == nil || f.Policy.AdapterDeadline == 0 {
		return DefaultAdapterDeadline.String()
	}
	return f.Policy.AdapterDeadline.String()
}

func (f AdapterDeadlineFlag) Set(raw string) error {
	d, err := ParseAdapterDeadline(raw)
	if err != nil {
		return err
	}
	f.Policy.AdapterDeadline = d
	return nil
}

var DefaultLimits = VMLimits{
	MaxInstructions:     100000,
	MaxMemoryBytes:      67108864,
	MaxCallDepth:        1000,
	MaxFetchBodyBytes:   10 * 1024 * 1024,
	MaxRequestBodyBytes: 1024 * 1024,
	MaxExecOutputBytes:  10 * 1024 * 1024,
}

// DefaultExecutionPolicy returns a copy of the standalone VM's safe defaults.
func DefaultExecutionPolicy() ExecutionPolicy {
	return ExecutionPolicy{Limits: DefaultLimits}
}
