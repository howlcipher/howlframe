# HowlFrame

> **Website & Interactive Documentation:** https://howlcipher.github.io/howlframe/

Fresh requirements-first implementations of all three milestones are independently
accepted and reproducible from committed archives. See [the rebuild evidence ledger](docs/journals/2026-10-21_fresh_milestones.md).
Historical acceptance is retained separately in [Milestone 2's decision](milestone2/MILESTONE2_DECISION.md).
The separate remote [Milestone 3 draft](milestone3/M3_ACCEPTANCE_SPEC.md) is preserved as another project track; EvidenceDesk does not claim to implement that receipt-verifier specification.

WasmGC M5 is **complete with owner-accepted exceptions**. The compiler repair and
consumer follow-up are merged, with final local Chromium and Firefox coverage of
81/81 each. Private hosted CI was skipped with explicit owner approval; this is
not deployment evidence. See the [integrated closeout](docs/journals/2026-11-07_m5_integrated_closeout.md)
and proposed [AI-DX1 → M6 → AI-DX2 → AI-DX3 roadmap](docs/design/ai_dx_roadmap.md).

AI-DX2 adds a local [session evidence interface](docs/reference/agent_session_interface.md)
for compiler-check snapshots, task-scoped recovery context and verified status.
Claims remain separate from observed checks; this initial slice does not record
arbitrary application test runs or establish efficiency improvements. Textual
identities must be UTF-8, and unsupported module/include dependency reads are
rejected.

AI-DX3 begins with an internal [compact graph repair session](docs/reference/compact_repair_session.md).
Trusted edit authority stays in process; model transport carries bounded proposals.
This is not a source editor or a new CLI, and no efficiency gain is claimed.

M6's application trial is **complete with owner-accepted exceptions**: the
consumer generates its shell/styles from `.howl`, enforces `.howl`-only source
and passed final Chromium 81/81. Firefox acceptance is deferred under the
Chromium-first policy; private hosted CI was skipped to preserve no-payment
execution. See the [M6 closeout](docs/journals/2026-11-08_wasmgc_m6_trial.md).

## What is HowlFrame?

HowlFrame is an experimental AI-native language and capability-bounded execution runtime.

`.howl` source can compile to standalone `.hfbc` bytecode executed by the HowlFrame VM.

The VM enforces runner-owned capability grants and finite instruction budgets.

HFBC readers resolve known serialized opcode names before structural validation,
so internal numeric enum changes do not alter older artifact semantics. Both
accepted envelope versions retain unknown-opcode, jump and function checks;
execution still requires the named instruction's capabilities.
Relative file stores perform atomic replacement using a temporary sibling in the
working directory; they do not depend on the system temporary directory or require
it to share a filesystem with the destination.
Positive exec tests select installed canonical executable paths and matching argv
grants, so symlinked system coreutils do not invalidate successful-execution
fixtures. Runtime symlink rejection and explicit denial tests remain unchanged;
missing fixture executables fail rather than silently skipping acceptance.
The CLI `version`/`--version` output and interop `hfbc_format` field identify
the artifact envelope this compiler **writes**, derived from the bytecode writer.
They do not enumerate all legacy envelopes the reader accepts or identify the
BCProgram instruction-set version. Check actual artifact compatibility as well
as these fields before choosing a consumer artifact.
`howlframe inspect --caps <artifact.hfbc>` and legacy `-required-caps` include
an additive string `hfbc_format` in the existing JSON capability report. This
field identifies the validated input artifact's envelope (for example, `"1"`
or `"2"`), which may differ from the compiler's current writer version. Both
commands inspect without executing the artifact.


## Why does it exist?

The governing principle is simple: **intent is not authority**.

Adaptive operations may reason, classify, generate, rank, plan, and propose. Deterministic machinery continues to own permissions, capability grants, persistent state, irreversible mutations, invariant enforcement, verification, and approval.

LLMs are good at producing structure, but they often lose time on syntax details, invalid APIs, and large rewrites. HowlFrame keeps the source grammar small and uniform so generation can be constrained and validated before runtime.

For Go and JavaScript targets, ordinary binding and parameter names such as
`rec` are distinguished from executable forms. Actual record and control-flow
sugar remains restricted to the bytecode target; using it in an initializer
or function body still fails before output is written.

In hosts with a page `location` and no Node `process`, browser `fetch`
resolves relative URLs against the page URL before checking
the explicit `network:fetch=host[:port]` or scheme-scoped `network:fetch=https://host[:port]` grant. Node callers require an
absolute URL; page globals do not provide Node authority or a URL base.

## Install

### Release binaries
Download the latest release binary for your platform from the GitHub Releases page. Extract the archive and place `howlframe` in your PATH. [docs/installation.md](docs/installation.md) gives the exact archive names, checksum verification and which platforms each release was executed on.

### Build from source
```bash
git clone https://github.com/howlcipher/howlframe.git
cd howlframe
go build -o howlframe howlframe.go
```

## 60-second example

Write a simple program `hello.howl`:
```lisp
(cli_app
  (print "Hello from HowlFrame")
)
```

Then check, build, and run:

```bash
howlframe check hello.howl
howlframe check --json --target=bytecode hello.howl
howlframe build hello.howl
howlframe inspect --report hello.hfbc
howlframe run hello.hfbc
```

`build` writes `<name>.hfbc` to the current directory, even when the source is in another directory; use
`-o <path>` to choose the output path.

Output:
```
Hello from HowlFrame
```

## Agent understanding

Use the versioned, deterministic bytecode discovery interface before generating or checking source:

```bash
howlframe agent capabilities
howlframe agent describe read_file
howlframe agent check --json hello.howl
howlframe agent explain HFIR_TARGET_INFEASIBLE
```

The catalog reports construct support and argument counts, with full typed signatures explicitly unknown. Inspection grants no execution authority. Checks use production bytecode compilation without running the program; compiler warnings and diagnostic coverage gaps remain explicit. Other backend catalogs are unknown in this first slice. See the [interface contract](docs/reference/agent_interface.md) and [measurement preregistration](docs/reference/ai_dx1_measurement_protocol.md). No efficiency gain is claimed. The [integration record](docs/journals/2026-11-08_ai_dx1_understanding.md) documents the owner-accepted inherited hygiene exception.

## How it works

The compiler pipeline provides semantic feedback. Invalid shared forms and type/layout mistakes fail with localized JSON errors before backend code is emitted. The language can only express behavior that has an implemented AST, IR, backend, or VM mapping. 

The standalone bytecode target enforces this against an authoritative construct-support registry, so anything it cannot lower fails before an artifact is written rather than being silently dropped. Production `-compile-bc` runs the HFIR gate and then compiles the checked AST. Experimental `-compile-hfir-bc` lowers a bounded subset of that graph onto the opcodes the AST compiler already emits, and it stays the dogfood path. Improvement #90 stays Partial. The production flip is deferred: the Assurance tip-lock of `4d74dbcf` is Overall PASS and Promote DEFERRED, and it does not authorize a flip. Generated Go and JavaScript mediate `env`, `exec`, `read_file`, `write_file`, `mkdir`, and `fetch` on the same grant names as the bytecode VM. An optional `(fetch url method body)` body stays off `OpFetch` on both bytecode compilers. See [lowered-HFIR ABI v1](docs/reference/lowered_hfir_abi_v1.md), [production flip criteria](docs/reference/lowered_hfir_prod_flip_criteria.md), [fetch-body bytecode design](docs/reference/fetch_body_bytecode_design.md), [HFIR execution status](docs/hfir_execution_status.md), [HFIR failure-localization status](docs/hfir_failure_localization_status.md), and [HFIR negative state provenance status](docs/hfir_negative_state_provenance_status.md).

## Security / authority model

Intent is not authority.

HowlFrame demonstrates an untrusted AI proposing deployment actions while standalone HowlFrame independently enforces evidence, approval, capability, and state-transition policy. 

**Demo: Release Authority / Action Executor**
AI/user proposal
↓
HowlFrame authority
↓
ALLOW / DENY / REQUIRE_APPROVAL
↓
bounded effect

## Applications Built With HowlFrame

* **[HowlBoard](https://github.com/howlcipher/howlboard)** — the canonical
  HowlFrame reference application and human-facing AI engineering operations
  interface. A full-stack mission-control console for governed autonomous work:
  `http_server` compiled to standalone bytecode, `web_app` compiled through the
  JavaScript backend, native-store persistence, and no hand-written server or
  client code. Live at <https://howlcipher.github.io/howlboard/>. Its
  [dogfooding journal](https://github.com/howlcipher/howlboard/blob/main/docs/dogfooding.md)
  is the most detailed record of where this language helps and where it gets in
  the way.
* [Status API](apps/status_api/README.md) — Proves HTTP serving, deterministic routing, and environment inspection.
* [Log Analyzer](apps/log_analyzer/README.md) — Proves file parsing, deterministic string logic, and graceful capability denial.
* [KV CLI](apps/kv_cli/README.md) — Proves in-memory store functionality and sequential deterministic state.
* [Todo CLI](apps/todo_cli/README.md) — Dogfooding Phase 2 task manager proving stateful CRUD logic atop the native store.
* [Task API](apps/task_api/README.md) — Dogfooding Phase 3 HTTP task service proving native-store state shared across independent requests.
* [Release Authority](apps/release_authority/README.md) — Demonstrates an untrusted AI proposing deployment actions while standalone HowlFrame independently enforces evidence, approval, capability, and state-transition policy.
* [Action Executor](apps/action_executor/README.md) — Bounded Action Executor — demonstrates a finite trusted action catalog where untrusted AI/user proposals can request operations but cannot select arbitrary code, paths, capabilities, or execution primitives.
* [Repo Analyst](examples/repo_analyst/README.md) — Proves larger multi-module applications and finite instruction budgets.

## Current State

HowlFrame is a working experimental language toolchain. The Go backend is the most complete target and supports HTTP servers, CLI apps, tests, structs, JSON parsing, file and process primitives, database calls, middleware, imports, includes, observability hooks, and AI-oriented primitives.

The JavaScript backend supports `web_app` logic and Node test generation. The WebAssembly backend is intentionally narrower: it emits locally parsed and type-validated WAT for typed numeric/control-flow expressions, static and dynamic aggregate reads, dynamic dictionary keys, and runtime initialization of integer and string aggregate expressions. Direct AST execution and bytecode VM execution cover bounded `cli_app` subsets and reject unsupported nodes with explicit errors: the interpreter fails closed at the point of evaluation, and `-compile-bc` fails closed at compile time with a `HFIR_TARGET_INFEASIBLE` diagnostic naming the construct, its source location, and the backlog item that owns the gap. The bytecode VM also supports an in-memory native store for structured records through `store_open`, `store_put`, `store_get`, and `store_delete`.

See:

- [Direct execution design](docs/direct_execution_design.md)
- [HowlFrame native store design](docs/howlframe_native_store_design.md)
- [Language write-cost benchmark (v1)](docs/language_write_cost_benchmark.md)
- [Benchmark v2](benchmarks/v2/README.md)
- [Architecture roadmap](docs/architecture_roadmap.md)
- [HFIR execution status](docs/hfir_execution_status.md)
- [Lowered-HFIR ABI v1](docs/reference/lowered_hfir_abi_v1.md)
- [Production `-compile-bc` flip criteria](docs/reference/lowered_hfir_prod_flip_criteria.md)
- [Fetch-body bytecode design](docs/reference/fetch_body_bytecode_design.md)
- [Bytecode reference](docs/reference/bytecode_reference.md)
- [Bytecode capability notes](docs/reference/bytecode_capability_notes.md)
- [Canonical project plan](CONTRIBUTING.md#canonical-project-plan)
- [Historical improvement references](improvements.md) and the [stable reference contract](docs/reference/tracker_references.md)
- [Bug log](bugs.md)

## Requirements

- Go 1.25 or newer (`go.mod` requires it; with the default `GOTOOLCHAIN=auto`, an older Go downloads 1.25 for you).
- Python 3.10 or newer if you use the optional orchestrator.
- Ollama or another OpenAI-compatible local model endpoint if you use LLM-backed orchestration.

Install optional Python dependencies for the orchestrator:

```bash
pip install openai
```

## Quick Start

Clone the repo and run a HowlFrame program:

```bash
git clone https://github.com/howlcipher/howlframe.git
cd howlframe
go run howlframe.go examples/cli_hello.howl
```

With no subcommand, the compiler checks the program and runs it directly in the bytecode VM. To generate Go
instead, build with `--target go`, which writes `server.go` to the current directory, then run it:

```bash
go run howlframe.go build examples/cli_hello.howl --target go
go run server.go
```

To build the canonical compiler executable:

```bash
go build -o howlframe howlframe.go
./howlframe -validate examples/cli_hello.howl
```

For a `cli_app` supported by the interpreter subset, run without generating Go:

```bash
go run howlframe.go -run examples/cli_hello.howl
```

For bytecode:

```bash
go run howlframe.go -compile-bc examples/cli_hello.howl
go run howlframe.go -run-bc examples/cli_hello.howl.bc.bin
go run howlframe.go -compile-bc tests/test_store_bytecode.howl -o /tmp/test_store_bytecode.hfbc
go run howlframe.go -run-bc /tmp/test_store_bytecode.hfbc
go run howlframe.go -run-bc --max-instructions 1000000 /tmp/test_store_bytecode.hfbc
```

For WebAssembly Text:

```bash
go run howlframe.go build examples/wasm_math.howl --target wasm -o build
```

That writes `build/app.wat`. Without `-o` it writes `<input>.ssa.wat`.

To compile a checked `cli_app` expression through the typed SSA/CFG backend:

```bash
go run howlframe.go -compile-wasm examples/native_math.howl
go run howlframe.go -compile-wasm examples/native_math.howl -o build/native_math.wat
```

The default artifact is `<input>.ssa.wat`. This native serializer supports
integer, float, and boolean constants, arithmetic and comparisons, boolean
`and`/`or`, lexical `let` value flow, `if`/phi merges, returns, structured
`while` loops with loop-carried `set` mutation, and calls between top-level
`defun`s with scalar (int/float/bool) parameters and return values,
including recursion — all runnable standalone with no Go process, verified
against `wasmtime`. Aggregates (`list`/`dict`), printing, strings, and type
conversions still fail with an explicit backend error; see improvements.md
items #73/#74 for that remaining language-surface work.

## Testing

Agent session trust tests explicitly set and verify fixture permissions before
checking refusal, so public trust directories and keys are tested consistently
under umasks `0022` and `0077`.
The ABI fetch fixture uses platform-specific exclusive file locking on Unix
and Windows. Native Unix contention is tested, and the Windows helper is
covered by cross-build verification.

## Language Roots

HowlFrame programs use one root form:

- `(cli_app ...)` for command-line programs.
- `(http_server port ...)` for Go-backed HTTP servers.
- `(web_app ...)` for JavaScript browser logic.
- `(wasm_app expression)` for the current WAT backend.

## Examples

### CLI

```lisp
(cli_app
  (print "Hello, World!")
  (let (name "HowlFrame")
    (print "Welcome to" name)
  )
)
```

### HTTP Server

```lisp
(http_server 8080
  (route "/" (lambda (req)
    (res 200 "text/plain" "Hello from HowlFrame")
  ))

  (route "/json" (lambda (req)
    (let (msg (dict ("status" "ok") ("runtime" "go")))
      (res_json 200 msg)
    )
  ))
)
```

Run it:

```bash
go run howlframe.go run --allow-caps network examples/hello.howl
```

The default runner prints `Listening on <port>` before attempting to bind the
configured port. Stop the server with Ctrl-C when finished. To run the same
source on an OS-assigned loopback port, for example in concurrent integration
tests:

```bash
go run howlframe.go run --allow-caps network --listen-host 127.0.0.1 --ephemeral-http-listener examples/hello.howl
```

After the bind succeeds, stdout contains `Listening on 127.0.0.1:<port>`,
where `<port>` is the actual allocated port. Use that address for requests.
The runner option also works with compiled `.hfbc` artifacts, requires an
explicit loopback IP and the bytecode target, and still requires network
authority and a valid application port in the range 1..65535.
See [CLI options](docs/cli.md#howlframe-run) for restrictions. The task and status
API integration tests use this runner option on Unix to start independent servers from
their ordinary compiled artifacts, including when a configured application port
is already occupied. These tests use Unix process groups for bounded subprocess cleanup.

To run the example as generated Go instead:

```bash
go run howlframe.go build examples/hello.howl --target go
go run server.go
```

For a standalone HTTP server that accepts JSON request data, compose the
existing JSON parser with the route request value:

```lisp
(try_let (body (parse_json Any req.body))
  (catch err (res_json 400 (dict ("error" "invalid_json"))))
  (res_json 200 (dict ("title" (map_get body "title"))))
)
```

In the standalone bytecode VM, `req.body` is valid only as the input to
`parse_json` in an HTTP route. Everywhere else, the input to `parse_json` must be
a variable name, not an expression or literal: bind the text with `let` first. `try_let` can turn malformed JSON into an
application response. A route can also read the raw body as a string with
`(req_body req)`. Neither path streams its input; `--max-request-bytes` sets the
body ceiling (default 1048576 bytes). Request bodies are untrusted input, so applications should
keep payloads small and validate their decoded fields.

A handler can also read one query parameter, one request header, and one
path segment. A missing name is `""`. These reads do not add a capability.

```lisp
(route "/tasks/{id}" (lambda (req)
  (let (id (req_path req "id"))
    (let (status (req_query req "status"))
      (let (auth (req_header req "Authorization"))
        (res_json 200 (dict ("id" id) ("status" status) ("auth" auth)))
      )
    )
  )
))
```

`{id}` is one whole path segment. A path with no braces is still an exact
route, and an exact route wins over a pattern. This is not a general
router: no methods, no regular expressions, and no catch-all.

### Web App Logic

```lisp
(web_app
  (defun increment (n)
    (type_hint n "int")
    (type_hint return "int")
    (return (+ n 1))
  )

  (on_event (dom_query "#btn") "click" (lambda (e)
    (set_text (dom_query "#label") (call increment 1))
  ))

  (test "increment works"
    (if (!= (call increment 1) 2)
      (print "failed")
    )
  )
)
```

```bash
go run howlframe.go build counter.howl --target js
node --test app.test.js
```

A `web_app` can package files and hand them to the browser to save:

```lisp
(download_file "site.zip" "application/zip"
  (zip_build (list
    (dict ("path" "index.html") ("text" "<h1>Hello</h1>"))
    (dict ("path" "img/logo.png") ("base64" logo_b64)))))
```

`zip_build` writes a deterministic archive of stored entries and refuses unsafe paths, so an archive cannot name a
file outside the directory it is extracted into. `download_file` validates the file name and media type, and fails
with `UNSUPPORTED_HOST` outside a browser. `(dom_text el)` reads an element's text content.

`build --target js` writes `app.js` and, when the program has `test` blocks, `app.test.js` to the current
directory (or to the directory given with `-o`; an `-o` path ending in `.js` writes only the app). Without
`--target js`, a `web_app` is rejected by the bytecode target.

### WebAssembly Text

```lisp
(wasm_app
  (+ 10 32)
)
```

```bash
go run howlframe.go -o build examples/wasm_math.howl
```

### Reference Application

[HowlBoard](https://github.com/howlcipher/howlboard) is the canonical reference
application: a full-stack mission-control interface for governed autonomous
engineering work, with both tiers written in HowlFrame. It is the largest
program built on this toolchain and the one that most exercises it — the
`store_keys` primitive, heterogeneous dict records, fail-closed HTTP handlers,
and several `web_app` codegen fixes all exist because building it required
them.

[HowlFrame Repo Analyst](examples/repo_analyst/README.md) remains the reference
for the in-repository bytecode path: a deterministic, five-module application
that compiles to HowlFrame bytecode and analyzes repositories without generated
Go or JavaScript. Its dogfooding tests prove both the unchanged default
instruction ceiling and a larger finite budget explicitly authorized by the
trusted runner.

## Common Language Features

HowlFrame supports the core control-flow and data primitives expected by the shipped backends:

- `let`, `set`, `if`, `while`, `for`, `match`, and `do`.
- `defun`, `call`, `return`, `type_hint`, and `type_param`.
- Modules: a file whose root is `(module ...)` marks its public functions with `(export (defun ...))`. The program's top-level file imports it with `(use "file.howl" as m)` and calls an export as `(call m/name args...)`; definitions without `export` stay private to the module. `check` rejects the dotted spelling `(call m.name ...)` for a function the module defines; a dotted call otherwise names Go interop, and a bytecode build refuses any call it cannot resolve. A used module cannot itself `use` another module.
- `list`, `dict`, `append`, `map_set`, `map_delete`, `map_get`, `map_keys`, and `list_get`.
- `str_split`, `str_join`, `regex_match`, `to_int`, `to_float`, `to_string`, `bytes_to_string`, `html_escape`, and `attr_escape`.
- `read_file`, `write_file`, `mkdir`, `exec`, `sleep`, and `cli_args`.
- `spawn`, `fetch`, `middleware`, `next`, `env`, `import`, and `include` where supported by the target backend.
- `test` blocks that generate Go or Node tests depending on the target.
- Bytecode-native record stores through `store_open`, `store_put`, `store_get`, and `store_delete`.

AI-oriented primitives include `llm_generate`, `fuzzy_cast`, `assert_semantic`, `semantic_match`, `neural_circuit`, `ephemeral_circuit`, `achieve`, `lazy_synthesize`, `optimize_block`, `optimize_signature`, `patch`, `with_context`, `spawn_agent`, and `task`. Backend and VM coverage differs by primitive. On the standalone bytecode target that difference is enforced: `internal/construct` classifies every construct as `Supported`, `CompileTimeOnly`, or `Unsupported`, and `-compile-bc` rejects the unsupported ones before emitting an artifact. The Go backend deliberately stays permissive, because it supports a large open set of heads.

### Authoring notes

These hold for the standalone bytecode target (`build` and `run`):

- `read_file` returns bytes. Convert with `(bytes_to_string b)` before string operations; `(list_len b)` counts bytes.
- `print` takes any number of values and writes them separated by spaces with a trailing newline. `stderr` takes exactly one value and writes it with no trailing newline.
- There is no `nil` or `null` literal. Reading a missing key with `map_get` yields null; test it with `(is_nil v)`, and `encode_json` writes it as `null`.
- There are no rounding or absolute-value built-ins: `round`, `floor`, `ceil` and `abs` fail `build` with `HFIR_TARGET_INFEASIBLE` (`check` does not test target support, so build to confirm). `to_int` truncates toward zero, so `(to_int (+ x 0.5))` rounds a non-negative `x` half up and `(to_int (- x 0.5))` rounds a negative `x` half down. Floating-point representation still applies (`2.675` is stored slightly below itself).
- Write float literals with a decimal point (`2.5`, `1000000.0`). The [numeric contract](docs/reference/NUMERIC_CONTRACT.md) defines exponent literals such as `1e3`, but the current lexer does not accept them in source (a known deviation); `(to_float "1e3")` works.
- Untyped `defun` parameters and returns are `string`; declare other types with `(type_hint x "int")` and `(type_hint return "int")`.
- Programs run under an instruction ceiling (default 100,000) and a cumulative allocation ceiling (default 64 MiB). Large inputs need both raised at `run` time; see [sizing budgets](docs/cli.md#sizing-budgets-for-large-inputs).
- Numeric conversions and comparisons follow the [numeric contract](docs/reference/NUMERIC_CONTRACT.md).

## Constrained Decoding Plans

The `internal/masking` package compiles semantic `ast.TypeInfo` values and complete `checker.Analysis` results into deterministic, JSON-serializable mask plans. Plans describe provider-neutral token classes, literals, collection delimiters, struct fields, function parameter and return constraints, and schema bridges for use by downstream constrained decoders.

Use `(schema_bridge User output)` to bind an output source to a declared `User` struct. The checker rejects unknown targets and the plan records the exact struct constraint; `go run howlframe.go -mask-plan program.howl` prints the complete `howlframe.mask_plan/v1` plan.

This API does not call a model or map constraints to provider-specific token IDs. Live logit masking remains the responsibility of an inference integration that consumes the plan.

## Compile-Time Optimization Plans

Use `optimize_signature` to record optimization intent around an otherwise normal body expression:

```lisp
(cli_app
  (let (support_prompt "prompt")
    (optimize_signature support_prompt
      (metric "accuracy")
      (test "go test ./...")
      (candidate "baseline" "Answer clearly.")
      (candidate "strict" "Answer only with verified facts.")
      (print "body"))))
```

The form requires a symbol name that refers to a variable or function already in scope, one metric, one or more test commands, one or more labeled candidate payloads, and one body. `go run howlframe.go -optimization-plan program.howl` prints deterministic `howlframe.optimization_plan/v1` JSON containing that metadata, source coordinates, and the inferred body type. The compiler records commands as strings only: it does not run tests, call a model, rewrite source, or select a candidate. Normal Go codegen, direct execution, and bytecode execution evaluate only the wrapped body.

## Orchestrator

`tools/orchestrator/orchestrator.py` is an optional local-model experiment. It uses an OpenAI-compatible Ollama endpoint to synthesize `.howl` S-expression source, verify it via `howlframe agent check --json`, compile standalone HFBC via `howlframe build`, and execute it under `howlframe run` with structured feedback on failures.

From a repository checkout, with Ollama installed, start Ollama, make sure the configured model exists, then run:

```bash
ollama serve
ollama pull llama3
python tools/orchestrator/orchestrator.py
```

The orchestrator is not required for normal HowlFrame source files. Manual `.howl` development uses `go run howlframe.go ...` directly.

Its model prompt context lives at `tools/orchestrator/ai_prompt.md`, and the machine-generated bytecode schema reference produced by `cmd/codegen` stays at `tools/orchestrator/orchestrator_schema.py`.

## Output Files

By default, HowlFrame writes generated files into the current directory:

- Go targets write `server.go` and, when tests exist, `server_test.go`.
- JavaScript targets write `app.js` and, when tests exist, `app.test.js`.
- WebAssembly (`--target wasm`) writes `<input>.ssa.wat`, or `app.wat` inside a directory given with `-o`.
- `howlframe build` (bytecode) writes `<name>.hfbc`; the legacy `-compile-bc` flag writes `<input>.bc.bin`
  (for example `hello.howl.bc.bin`).

Use `-o <dir>` to write generated artifacts elsewhere:

```bash
go run howlframe.go -o build examples/hello.howl
```

`-o <dir>` may also follow the input file; the directory is created when it does
not exist:

```bash
go run howlframe.go examples/hello.howl -o build
```

For bytecode compilation, `-o <file>` can also name the exact bytecode output file:

```bash
go run howlframe.go -compile-bc examples/cli_hello.howl -o build/cli_hello.hfbc
```

The same exact-output handling applies to SSA WebAssembly compilation when
`-o <file>` follows the input:

```bash
go run howlframe.go -compile-wasm examples/native_math.howl -o build/native_math.wat
```

## Execution Policy

Every `-run-bc` execution uses a runner-owned execution policy. The default remains 100,000 instructions. A trusted runner may select another positive, finite ceiling by placing `--max-instructions` before the bytecode artifact:

```bash
go run howlframe.go -run-bc --max-instructions 1000000 /tmp/test_store_bytecode.hfbc
```

The ceiling is the maximum number of VM instructions allowed. A program that needs exactly the configured count succeeds; the next attempted instruction fails before dispatch with structured `LIMIT_EXCEEDED`. Zero, negative, malformed, and overflowed values are rejected before bytecode execution. There is no unlimited value.

Invalid resource limit flag values exit with status `2` on `howlframe run` and legacy `-run-bc`. The modern interpreter targets also validate these values. Legacy `-run` reports invalid resource limit values with status `2` and continues to refuse valid bytecode resource limit flags. The existing diagnostic formats are retained. Runtime resource exhaustion continues to exit with status `1`. The `--max-startup-instructions` and `--max-exec-millis` flags accept zero as their documented sentinel values; the other numeric limits require positive values, and a supplied nonempty `--deadline` must be a positive duration. Bytecode runners also accept `--adapter-deadline` before the input file. It configures the in-memory model-adapter candidate budget (default 1s, hard cap 30s); invalid durations exit 2, and a shorter general deadline wins for candidates. Ordinary source and serialized artifact runs retain their general deadline behavior.

Execution policy is not HowlFrame source syntax and is not stored in HFIR or the bytecode artifact. Application code cannot raise its own budget. Instruction budget and capabilities are independent: more instructions never grant access to external resources.

## Capability Security

Every bytecode opcode declares a `Capability` in `internal/bytecode/opcode.go` (`network`, `filesystem`, `process`, `environment`, `database`, or none). `-run-bc` enforces this at the VM level: before executing an instruction, `internal/vm.BCVM` checks the instruction's capability against an allow-list, and panics with a structured `CAPABILITY_DENIED` runtime error if it isn't present. The default is fail-closed — with no allow-list, every capability-gated instruction is denied and only `CapNone` instructions (arithmetic, control flow, printing, in-process data structures, etc.) run.

Pass an allow-list with `-allow-caps`, a comma-separated list of capability names, placed *before* the input file (like all of `howlframe.go`'s other flags — Go's `flag` package stops parsing at the first positional argument):

```bash
go run howlframe.go -run-bc -allow-caps network,filesystem examples/cli_hello.howl.bc.bin
```

For native bytecode and `-run`, use repeatable path grants such as
`-allow-caps filesystem:read=/data,filesystem:write=/out`. Read grants permit
reads only; write grants permit writes and `mkdir` only. `filesystem` remains
an unrestricted alias. Roots are cleaned and made absolute relative to the
runner's cwd when parsed. Targets must stay within a matching root, including
after symlink resolution. A `file://` store also needs `database`: open/load,
get, and keys need read coverage; put/delete need both read and write coverage.
Empty roots, unknown filesystem sub-keys, and scoped forms of other
capabilities are rejected. Checks precede I/O, but concurrent symlink changes
remain a TOCTOU risk. Generated Go and JavaScript still accept coarse grants
through `HOWLFRAME_ALLOW_CAPS`; they do not enforce these path scopes.

An unrecognized capability name in `-allow-caps` is rejected outright rather than silently granting nothing. See `docs/reference/bytecode_reference.md` for the full opcode-to-capability mapping.

Generated Go and JavaScript mediate `(env "KEY")`, `(exec cmd args...)`, `(read_file path)`, `(fetch url method)`, `(write_file path data)`, and `(mkdir path)` the same way. The runner grant is the `HOWLFRAME_ALLOW_CAPS` environment variable, a comma-separated list of the same names. An empty or unset value denies the effect with `CAPABILITY_DENIED` before the variable is fetched, a process is spawned, a file is read or written, a directory is created, or an HTTP request is sent. `environment` returns the value. `process:exec=<absolute path>[ <pattern>...]` runs exactly that program with matching argv; a bare `process` grant never runs a command (see [process authority](docs/reference/process_authority.md)). `filesystem` reads a file, writes a file, or creates a directory. An outbound request needs `network:fetch=<host>[:<port>]` for that exact host, or `network:fetch=https://<host>[:<port>]` (or `http://`) for an exact scheme as well. Redirect hops are re-checked; the coarse `network` grant never fetches (see [network authority](docs/reference/network_authority.md)). Other generated host effects are not on this gate yet. An optional `(fetch)` body is still sent by the interpreter, Go, and JavaScript when that call runs. Both bytecode compilers leave it off `OpFetch`. The design for a later change on those two compilers together is [fetch-body bytecode design](docs/reference/fetch_body_bytecode_design.md). The flip checklist is [production flip criteria](docs/reference/lowered_hfir_prod_flip_criteria.md).

Dictionary operations such as `map_get` and `map_keys` grant nothing. `map_keys` is pure: `MAP_KEYS` has an empty capability field and runs under an empty grant. `store_keys` stays `database`. A `memory://` store needs that grant alone. A `file://` store additionally requires `filesystem`; `database` alone denies `file://` `store_keys` with `CAPABILITY_DENIED`. The generated opcode table records the opcode field (empty for `MAP_KEYS`, `database` for `STORE_KEYS`). The URI-dependent grant is written in [bytecode capability notes](docs/reference/bytecode_capability_notes.md).

## Observability

Generated Go programs include built-in tracing and crash capture. `tools/observer_agent/observer_agent.py` can tail telemetry, inspect crashes, and run an opt-in patch workflow against an isolated project copy when all required patch-mode options are supplied.

Manual trace points are available with `(trace var)`.

## Project Layout

The project root intentionally keeps only the primary compiler entry point, Go module files, high-level docs, and backlog files.

| Path | Purpose |
| --- | --- |
| `howlframe.go` | Main CLI entry point for parsing, checking, code generation, direct execution, bytecode, mask plans, and optimization plans. |
| `internal/` | Go packages for AST, parser, checker, IR, backends, bytecode, VM, masking, and optimization internals. |
| `cmd/` | Developer commands such as generated reference and schema output. |
| `examples/` | User-facing `.howl` programs and reference applications. |
| `tests/` | HowlFrame fixtures plus Python and Go regression tests. |
| `docs/` | GitHub Pages site, design notes, journals, archived historical source, and generated reference material. |
| `benchmarks/` | Checked-in benchmark programs and result data. |
| `tools/` | Optional Python tools, including the orchestrator and observer agent. |
| `observer/` | Go runtime tracing package imported by generated Go programs. |

## Benchmark

The write-cost benchmark compares the time and token cost of having an LLM produce working programs in HowlFrame, Go, Python, Node.js, C#, and Java. The benchmark is measured from checked-in runs, not estimated.

As of 2026-10-10 (`cl100k_base`), densified HowlFrame fixtures total **165** tokens across the three tasks versus Python **266**. Dogfooded real apps (twelve densified apps) total **2331** versus Python **3025**, Go **3295**, and Node **2927**, with app tests and cross-language parity required. Prove locally, from a repository checkout, with:

```bash
go build -o howlframe howlframe.go
python3 benchmarks/language_write_cost/recount_and_verify.py
python3 benchmarks/v2/harness/prove_howlframe_refs.py
python3 benchmarks/real_apps/prove_real_apps.py
```

See [docs/language_write_cost_benchmark.md](docs/language_write_cost_benchmark.md) and [benchmarks/real_apps/README.md](benchmarks/real_apps/README.md) for methodology and current results.

## License

HowlFrame is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.

## Browser host capability grants

Compiled JavaScript network access requires an explicit host grant. In Node,
set `HOWLFRAME_ALLOW_CAPS=network` in the environment. In a browser, the hosting
page sets `globalThis.HOWLFRAME_ALLOW_CAPS = "network"` before loading the
compiled script. Unset, empty, non-string, and unrelated grants deny a request
before calling fetch. The Node environment remains authoritative in Node.

```html
<script>globalThis.HOWLFRAME_ALLOW_CAPS = "network";</script>
<script src="app.js"></script>
```

The string uses the same capability names as `-allow-caps`; only the network
helper has a browser host API. Node-specific filesystem, process, and environment
APIs do not become browser APIs. This live value is read at call time, so any
script on the page can change it. It is host configuration, not an OS sandbox
or deployment authorization. A process.env bundler shim takes precedence and
fails closed unless that shim supplies the environment grant.
Browser bootstrap failures keep their original error rather than trying to
call Node process.exit.

Verification jobs set `HOWL_FORBID_LOCAL_INFERENCE=1`; deterministic compiler checks do not authorize local model inference.
