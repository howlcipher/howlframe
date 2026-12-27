# Change Log

## Unreleased

* Allow optional HTTP or HTTPS scheme-scoped fetch grants for exact origin authority across the capability client and generated Go and JavaScript. Valid legacy host and port grants retain their behavior. Malformed authority spellings, including empty IPv6 ports, are rejected. Initial requests and redirects are checked before dispatch.

* Isolate Unix task and status API integration tests with per-scenario loopback ephemeral listeners from the normal bytecode runner and fresh task state. Neither suite binds its application's fixed port any more, and each reproduces the port conflict on a port the test owns.

* Make the shared ABI fetch test fixture lock build on Windows using native file locking while preserving Unix `flock` coordination. Native Unix contention and Windows amd64 cross-compilation are covered by verification.
* Add the bytecode runner option `--ephemeral-http-listener` for OS-assigned HTTP ports on an explicit loopback IP. Source and artifact execution report the actual bound address on stdout after binding, while retaining network capability enforcement and HTTP timeouts. The default mode retains its `Listening on <port>` announcement before binding.

* Return exit status `2` for invalid resource limit flags across modern run targets and legacy runners (issue #236), preserving existing diagnostic formats and runtime failure status.

* Read planning state with `howlproject roadmap` (HowlProject 1.3.0) in the contributor guide and the next-item prompt.
* Add string `hfbc_format` to the existing `inspect --caps` and `-required-caps` JSON reports, identifying the validated artifact envelope independently of the compiler writer version.
* Direct contributor and agent planning intake to HowlProject and retain numbered historical references.
* Define the stable `improvements.md #N` reference contract (`docs/reference/tracker_references.md`), guard it with a repository test, and mark HowlProject canonical placement with `.howlproject`. Diagnostic wording and the historical ledger are unchanged.
* Fix agent session trust fixtures to set and verify public permissions independently of the inherited umask.

## v0.4.0 (prepared 2026-11-27; not yet tagged)

Release notes: `docs/releases/v0.4.0.md`. Includes everything in v0.3.0.

### Fixed
* `howlframe run --replay` recorded an empty `view` and no `effects` whenever the handler built them with list literals. #320 made VM lists persistent (`*vmList`), and `terminal_app`'s live path reads them through `sliceFromList`, but the replay recorder still asserted `[]any`, so only lists from `parse_json` came through. Found by HowlPlane's replay tests against `8ec5315`; the live terminal path was unaffected. `TestTerminalReplayRecordsListLiteralViewsAndEffects` covers it.

### Verification Report v0 (`P1.3`) & Repository Hygiene Gate (`bugs.md #72`)
* Add canonical structured verification report package `internal/verification` (`howlframe.verification_report/v0`) reporting named checks (`parser`, `construct_registry`, `profile_policy`, `checker`, `hfir_gate`, `artifact_validation`), component versions (`compiler`, `hfbc_format`, `construct_registry_entries`, `hfir_verifier`), HFIR blocking codes, and explicit non-claim limitations deterministically without timestamps, PIDs, or temp paths.
* Expose `howlframe check --json [--profile=...] [--target=...] <source.howl>` (including in-memory HFBC structural validation when `--target=bytecode`) and `howlframe inspect --report <artifact.hfbc>`, extend `internal/hfir.VerificationEvidence` with canonically ordered `checks`, `schema`, and `verifier_version` while preserving `verified`, and attach `verification_report` on `howlframe agent check --json` responses (`howlframe.agent/v1`).
* Restore `slopslint check --classify --enforce` without raising baseline ceilings (`bugs.md #72`): separate non-compiler experiment/benchmark/app/example Go corpora into explicit `.slop/config.yml` scopes, refactor production (`go_production` `78` <= `88`) and core test (`go_tests` `132` <= `135`) clones cleanly with 0 tombstones, and ratchet `.slop/ceilings.yml`.

### Deterministic terminal_app replay
* `howlframe run --replay events.jsonl` drives a `terminal_app` from a recorded event file and writes one `howlframe.terminal_replay/v1` record per handled event (state, view, prompt, effects, runtime-generated events). Effects are recorded, never executed, so a program's decisions can be tested deterministically with no terminal and no grants (improvements.md #118).

### terminal_app line editing, paste safety, colour and scrolling
* Raw mode edits the line with a cursor: Left, Right, Home, End and Delete, plus Ctrl-A, E, B, F, D, K, U and W, and Ctrl-L redraws. Up and Down (Ctrl-P, Ctrl-N) recall up to 200 lines of this session's history, which is kept in memory only. A line longer than the screen scrolls sideways to keep the cursor in view (improvements.md #119).
* Bracketed paste: a paste is inserted as text, with line breaks as spaces, and never sends the line by itself. **Every `line` event now carries `pasted`**, which is true when any of the line was pasted and always false in line mode, so a program can refuse a pasted confirmation.
* A view entry may be `{"text", "style"}` with a style from a fixed palette: plain, bold, dim, heading, info, ok, warning and error. Only the runtime writes the terminal codes, and the text is still sanitized. The new runner flag `--color auto|always|never` decides when styles are drawn; the `auto` default honours `NO_COLOR` and `TERM=dumb`. The interop descriptor lists `--color` for `run`.
* PageUp and PageDown scroll a view taller than the screen, with indicators for the hidden lines. A scrolled view keeps its place when a new frame arrives, and Enter returns to the bottom.

### Re-entrancy & Persistent Vector List (`improvements.md #111`)
* Eliminate mutable package-level globals in `internal/backend/gogen` and `internal/backend/javascript` using per-compilation generator structs.
* Implement an immutable 16-way branching persistent vector (`internal/vm/persistent_list.go`) across the VM and AST interpreter `OpAppend` / list operations, fixing O(n^2) sequential append memory and time overhead.

### Repository hygiene, CLI consistency & documentation sync
* Remove committed `codegen` ELF binary from git and ignore `/codegen`.
* Make `test_unbound_test.go` and all 37 `apps/*/*_test.go` packages compile `.hfbc` artifacts inside `t.TempDir()` instead of mutating tracked source directories; cache the test binary across root `go test` runs.
* Fix `benchmarks/v2/harness/prove_howlframe_refs.py` to execute a locally built temporary `howlframe` binary rather than resolving an older `howlframe` on `PATH`; add `--check`/`--write` flags to `recount_and_verify.py`, `prove_howlframe_refs.py`, and `prove_real_apps.py` so default verification runs leave tracked result files clean.
* Restore trailing-flag parsing (`resumeFlagsAfterInput`) on `howlframe check` and `howlframe inspect`, unify VM limit flags across `howlframe run` and legacy `-run-bc`, attach `runHFIRGate` on `--target wasmgc`, deduplicate `ApplyWithContext`/`Desugar` passes in `howlframe.go`, and replace deprecated `strings.Title` in `cmd/codegen`.
* Repair `tools/orchestrator/orchestrator.py` and `tools/orchestrator/ai_prompt.md` to generate `.howl` source validated by `howlframe agent check --json`, compiled with `howlframe build`, and executed via `howlframe run` in temporary directories (`tests/test_orchestrator.py`).
* Reconcile version/status/flag documentation across `docs/index.html`, `docs/installation.md`, `docs/design/wasm_gc_backend.md` (M6 completion), `bugs.md` (#42), `README.md`, and `change_log.md`.

## v0.3.0 (2026-11-25)

Tag `v0.3.0` on `73187623`; release notes: `docs/releases/v0.3.0.md`. Includes everything in v0.2.1.

### Interactive terminal programs
* New `(terminal_app "handler" initial_state)`: the runtime owns the terminal (raw mode with line editing when stdin is a terminal, line mode otherwise), timers and child processes, and calls a zero-grant handler once per event with a fresh instruction and memory budget (`--max-event-instructions`, `--max-event-memory-bytes`) and bounded JSON state (`--max-state-bytes`). Effects come from a closed table (`quit`, `timer`, `exec_start`, `exec_signal`, `tail`, `append_log`) executed under the run's grants; view text is sanitized so it cannot inject terminal sequences (improvements.md #117). `process_exit` carries a child's stdout and stderr separately (#113).

### Runner environment for one trusted program
* New runner-only grant `process:exec_inherit_env=<absolute program>` passes the environment `howlframe run` was started with, unchanged, to exactly that program when `exec` runs it. Child VMs cannot request it, it authorizes nothing without a matching `process:exec=` grant, and receipts mark such calls with `environment_inherited`. `process:env=` keeps refusing `PATH`, `HOME` and the other code-loading names.

### Exec process bounds
* `--max-exec-millis` bounds each `exec` call's wall clock; a child still running at the bound is ended with its descendants and the call fails with a catchable `LIMIT_EXCEEDED` (improvements.md #114).
* `--max-processes` (default 32) bounds exec children alive at once across the run, including `spawn` bodies and route handlers; zero or negative values are refused (improvements.md #115).
* The runtime captures a child's stdout and stderr separately under one shared output limit and delivers the split streams via `terminal_app`'s `process_exit` event; `exec` keeps the combined stream unchanged (#113).

### Versioned runtime error object
* Runtime error JSON on standard error and in `try_let` bindings now starts with `"schema":"howlframe.runtime_error/v1"`; every existing field is unchanged (improvements.md #112). Consumers that compared the whole string must allow the new leading field.

### Spawn and input resource bounds
* `spawn` bodies now share their spawner's instruction limit through one atomic counter, inherit spawn and call depth, and refuse nesting beyond `--max-call-depth` (bugs.md #73).
* A `spawn` body receives its own copy of captured dicts, charged to the memory budget, so concurrent writes can no longer crash the runtime with a Go fatal error (bugs.md #74).
* `read_line` charges the memory budget as it reads and `parse_json` charges the decoded value, so both fail with `LIMIT_EXCEEDED` at their own opcode (bugs.md #75, #76).

### Compact graph repair
* Add an internal process-local compact repair session retaining trusted authority outside model transport and reusing existing bounded atomic repair and verification.
* Keep source rewriting, durable session authentication and production compilation changes outside this initial AI-DX3 slice. Preregister context and delta measurements; no model efficiency gain is claimed.

### Agent session evidence
* Add local versioned `agent snapshot`, task-scoped `agent context` and `agent status --verified` for compiler-check evidence. Keep task claims and remaining actions separate from observed results.
* Authenticate evidence with separate local trust material and invalidate conservatively on source, compiler or environment changes. Missing, altered and incomplete evidence fails closed. This initial slice does not execute inspected programs or record arbitrary test runs.
* Reject malformed UTF-8 identity fields before publication and hash opaque environment values as raw bytes, preserving exact recovery identity.
* Preregister session-efficiency measurements before implementation; no token, resumption or elapsed-time improvement is claimed.

### M6 application trial
* Close the merged consumer trial generating editor shell/styles from `.howl`, with strict source policy and provenance checks; all 11 shipped payloads remain byte-identical excluding provenance. Final local focused 9/9, core 19/19, SDK 22/22, infrastructure 33/33 and Chromium 81/81 pass.
* Record the owner-accepted Chromium-first routine policy, M6 Firefox deferral and separately approved local Chromium reserve. Private hosted CI was skipped under the no-payment publishing route; no hosted success, deployment, compiler pin/source change or efficiency gain is claimed.

### Agent understanding
* Add the bytecode-first `agent capabilities`, `agent describe`, `agent check --json` and `agent explain` commands with deterministic `howlframe.agent/v1` output. Reuse construct/arity registries and production compiler checks; distinguish requirements from empty actual grants and preserve unknown target/signature coverage.
* Record inherited hygiene-gate failure on unchanged main as bug #72 and the owner-approved integration exception; preserve the failure without raising ceilings.
* Record the AI-DX1 measurement protocol before implementation. Only the bytecode slice is implemented; typed signatures, other target catalogs and efficiency improvements remain unverified or future work.

### M5 closeout
* Preserve rich-text selection across toolbar focus changes; clear stale transition state on explicit editing intent and saved state on content replacement. Focused rich-text regressions and the prescribed two-toolchain WasmGC gate pass; consumer repinning and final local browser integration are merged (Chromium and Firefox 81/81 each). Private hosted CI remains an explicitly owner-approved exception.
* Record M5 as complete with owner-accepted integration exceptions and add the proposed AI-DX1 → M6 → AI-DX2 → AI-DX3 roadmap and measurement protocol. No AI-DX feature or efficiency gain is claimed.

### Correctness
* The VM's JSON text (`encode_json`, `res_json`, `parse_json` values and errors) no longer depends on the Go toolchain
  that built it: the VM writes and reads it itself, as Go 1.25's `encoding/json` does. Built with Go 1.27 it wrote invalid
  UTF-8 as a raw U+FFFD and worded syntax errors differently (bugs.md #63).
* `encode_json` on `--target js` writes what the VM writes: keys sorted (it kept insertion order), `<`, `>`, `&` and
  U+2028/U+2029 escaped, `-0` kept. A project file written in the browser is now byte-identical to the VM's (bugs.md #64).
* `howlframe -max-instructions N prog.howl` (or another flag that only shapes a run) is refused with a message naming
  `howlframe run --max-instructions N prog.howl`; it wrote `prog.hfbc` and exited 0 without running anything
  (bugs.md #62).
* `=` and `!=` on `--target js` follow the VM: a list or dict is never equal, not even to itself (it compared identity),
  and nil equals nil (bugs.md #59).
* A `try_let` used as a value (`(print (try_let (v ...) (catch e ...) v))`) runs on `--target js`; the generated file did
  not parse (bugs.md #65). `--target go` refuses it instead of emitting code that does not compile.
* `(sum lst)` of a list of floats type-checks and gives a float. Its desugared accumulator started at the integer 0, so
  the checker rejected every float list with `cannot assign float64 to ... of type int` (bugs.md #60).
* The bytecode VM scopes `let`, `for` and `try_let` bindings like the interpreter and the other backends: an inner
  binding with the name of an outer variable no longer overwrites it (`(let (x 1) (do (let (x 2) (print x)) (print x)))`
  printed `2 2` on the VM and `2 1` elsewhere). Shadowing bindings are renamed at compile time; no opcode or artifact
  change. Found by the WebAssembly backend's differential tests (bugs.md #58).
* A `defun` with several body forms runs all of them on every target. The bytecode VM did; the JavaScript and Go
  backends emitted only the last form, so `(defun f (m) (if (= m "a") (return "A")) (return "Z"))` returned `"A"` on
  the VM and `"Z"` in generated code. `TestDefunWithSeveralBodyFormsMatchesBytecode` compares all three.
* Source text is decoded as UTF-8. The lexer read one byte per code point, so every non-ASCII string literal was
  re-encoded byte by byte: `(print "é")` printed `Ã©` on the bytecode VM, the direct interpreter and generated
  JavaScript alike, and columns after a multibyte character were off by its extra bytes. Literals now reach every
  target unchanged, columns count code points, and a file that is not valid UTF-8 is rejected with
  `source is not valid UTF-8` instead of being silently reinterpreted.

* Sugar nested in an argument of a `web_app` browser host operation expands as it does under any other value-taking
  form. The desugarer did not know those heads, so `(set_value el (not x))`, `(set_attr el "k" (str ...))` and the
  like failed with `Unknown statement for JS: not`. `TestEveryJSHostOperationExpandsNestedSugar` keeps the
  desugarer's list in step with the checker's host operation tables.

### WebAssembly GC backend (in development)
* `build --target wasmgc` compiles a `cli_app` to `app.wasm` (WebAssembly with the GC proposal, written by the compiler
  with no external assembler) and `app.mjs`, a generated Node loader. It covers values, printing, arithmetic and
  comparison with the VM's rules, control flow, functions and recursion, conversions, lists (values, as on the VM),
  string primitives and the operations desugared from them (`str_len`, `str_slice`, `%`, `//` and others), `stderr`
  and `exit`. Unsupported constructs fail the build with `WASM_UNSUPPORTED`. Differential tests run every fixture on
  the VM and as WebAssembly and require identical output. Design and plan: `docs/design/wasm_gc_backend.md`.
* Dicts on `--target wasmgc`: `dict`, `map_get`, `map_set`, `map_delete`, `map_keys` and `map_has`, with the VM's
  semantics (keys are the text of any value, dicts are references, `map_keys` and printing in sorted key order).
  Lists and dicts print `<nil>` for a nil element, are never equal (even to themselves), and type errors name the
  value's Go type as the VM's messages do.
* `try_let` and `catch` on `--target wasmgc`, as statements and values. A caught error is the VM's JSON report without its
  VM-only `instruction` and `opcode` fields. Errors carry the VM's codes, conditions must be booleans, and float
  arithmetic whose result is not finite fails, as on the VM (WebAssembly builds printed `+Inf` and treated any non-nil
  condition as true).
* `base64_text` and `sniff_media_type` on `--target wasmgc`, written in HowlFrame (`std/base64.howl`) and compared with the
  JavaScript backend; HowlScene HF's backup module compiles and runs as WebAssembly.
* `to_float` on `--target wasmgc` reads hexadecimal floats (`0x1.8p1`) as Go's `ParseFloat` does.
* `bytes_to_string` and `utf8_valid` on `--target wasmgc`. Text that is not valid UTF-8 is split, printed and written as the
  VM does: `str_split` with an empty separator no longer swallows the bytes after an invalid one, and the Node loader
  writes output bytes as they are instead of decoding them.
* `to_lower`, `to_upper` and `str_trim` on `--target wasmgc` handle all of Unicode as the VM does (Go's case tables,
  generated into `std/unicode.howl`, and `unicode.IsSpace`); `to_int` and `to_float` trim Unicode spaces; nil text is
  `<nil>`, as on the VM.
* `build --target wasmgc --host wasi` writes a WASI command module that runs in wasmtime
  (`wasmtime run -W gc=y,function-references=y app.wasm`); the differential tests, the corpus and the HowlScene HF gate run
  in wasmtime as well as Node when it is installed.
* Floats on `--target wasmgc` are printed and parsed by HowlFrame (`std/float.howl`, a port of Go's `strconv` decimal), not
  by the Node loader, which now provides only print, stderr and exit. `to_float` reads `1_000` as the VM does; hexadecimal
  floats fail with `WASM_UNSUPPORTED`.
* `tools/difftest` has a `wasmgc` target; `TestWasmGCCorpusParity` runs the corpus's `cli_app` fixtures and examples on the
  VM and as WebAssembly. Typed parameters (`(defun add ((a int) (b int)) int ...)`) build with `--target wasmgc`.
* HowlScene HF's schema and renderer compile with `--target wasmgc` and render its fixture projects byte-identically to
  the VM (`TestHowlSceneGate`, run when `HOWLSCENE_HF` names a checkout).
* `parse_json` on `--target wasmgc`, written in HowlFrame (`std/json.howl`), with the VM's number kinds and Go's error
  messages.
* `regex_match` on `--target wasmgc`, written in HowlFrame (`std/regex.howl`): Go's `regexp.MatchString` for a documented
  RE2 subset, linear in the text, with the VM's `INVALID_REGEX` messages; other syntax fails with `WASM_UNSUPPORTED`.
* `encode_json` on `--target wasmgc`, written in HowlFrame: the first standard-library module
  (`internal/backend/wasmgc/std/json.howl`), compiled into a program that reaches it. Its byte intrinsics are reserved
  for standard-library code.
* Programs that `use` modules build with `--target wasmgc`; differential fixtures cover programs of several files.
* `not` and the core-library, records and control-flow sugar (`cond`, `switch`, `filter`, `map_list`, `reduce`, `sort`,
  `rec`, `get`, `put`, `group_by`, `merge` and the rest) are covered by differential fixtures on `--target wasmgc`.

### JavaScript backend
* `(scroll_into_view el)` brings an element to the top of the document's own viewport at once (no smooth scrolling),
  so a page can restore a reading position after it is re-rendered. Unlike `Element.scrollIntoView`, it never scrolls
  a page that embeds this one in a frame.
* A `web_app` that uses DOM operations but no `richtext_*` operation no longer ships the rich text runtime; it was
  emitted with every DOM operation, so a small page script carried the whole editor adapter.
* `web_app` DOM and event host operations for interactive pages: `(event_attr e name)` reads an attribute from the
  event target or its nearest ancestor that has it (for delegated handlers; the name must be a plain attribute name),
  `(event_key e)`, `(event_prevent e)`, `(set_value el v)` sets a control's live value, `(dom_checked el)`,
  `(set_checked el b)`, `(dom_focus el)`, `(remove_attr el name)`, and `(dialog_open el)` / `(dialog_close el)` for
  modal `<dialog>` elements. Each fails with `TYPE_ERROR` on a missing element.
* `web_app` storage, file and image host operations. `storage_get`, `storage_put`, `storage_delete` and
  `storage_keys` keep string values in IndexedDB, one database per namespace; a full disk is `STORAGE_QUOTA`, a host
  without usable IndexedDB is `STORAGE_UNAVAILABLE`, and a failed write never reports success.
  `(file_read_input el max_bytes)` returns the chosen files as base64, refusing any file over the limit before reading
  it (`FILE_TOO_LARGE`). `(sniff_media_type base64)` names PNG, JPEG, GIF or WebP data from its leading bytes.
  `(image_decode base64 mime)` reports dimensions and `(image_encode base64 mime max_side out_mime quality)` redraws
  the image, which drops metadata, scaled to fit; undecodable data is `IMAGE_INVALID`.
* `web_app` layout, preference and subscription host operations for scroll-driven pages. `(dom_attr el name)` reads
  an attribute (`""` when absent; plain names only), `(dom_query_all sel)`,
  `(set_class el name on)`, `(set_style_var el "--name" value)` (custom properties only, with a plain value
  allowlist and no `url(`), `(scroll_y)`, `(viewport_height)`, `(element_box el)` and `(media_matches query)`.
  `(pref_get key)` and `(pref_put key value)` keep small strings in `localStorage`, reading `""` and returning `false`
  where storage is unavailable. `(on_media query (lambda (matches) ...))`, `(on_visible elements (lambda (el visible)
  ...))` and `(on_scroll (lambda () ...))` return a subscription that `(off s)` disposes completely (listeners,
  observers and any pending animation frame); `on_scroll` runs at most once per frame from passive listeners, and
  `(subscription_count)` reports live subscriptions so a program can prove it left nothing running.
* `(zip_read base64 max_entries max_bytes)` reads a ZIP archive from untrusted data as a list of
  `{"path", "base64"}` dicts, taking stored and deflated entries and skipping directories. It refuses rather than
  repairs: unsafe paths (absolute, `.`/`..` or empty segments, backslashes, colons, control characters) are
  `ZIP_INVALID_PATH`, case-insensitive duplicates `ZIP_DUPLICATE_PATH`, too many entries or declared bytes
  `ZIP_LIMIT`, encryption, ZIP64, multi-part archives and other methods `ZIP_UNSUPPORTED`, structures that do not fit
  `ZIP_INVALID`, and data that does not match its declared size or CRC-32 `ZIP_CORRUPT`. Inflation stops as soon as
  an entry passes its declared size. `(base64_text base64)` decodes strict UTF-8 (`TEXT_INVALID_UTF8`).
* `web_app` rich text over a contenteditable element, with a portable model: a list of blocks (`p`, `h2`, `h3` with
  runs; `ul`, `ol` with items of runs), where a run is `{"text": s}` with optional `bold`, `italic` and `link`.
  `(richtext_set el blocks)` builds the DOM with elements and text nodes only, never parsing HTML;
  `(richtext_get el)` reads it back through an allowlist (other elements contribute only their text);
  `(richtext_attach el label)` makes the element a labelled multiline textbox that pastes plain text only; and
  `(richtext_command el command value)` applies `bold`, `italic`, `link`, `unlink`, `p`, `h2`, `h3`, `ul` or `ol`.
* `build --target js --module` writes a library: `app.mjs`, an ES module exporting the program's top-level
  `(export (defun ...))` functions, and `app.d.mts`, TypeScript declarations from their type hints (`string`,
  `number`, `boolean`, `unknown[]`, `Record<string, unknown>`, `unknown`, each wrapped in `Promise`). A program
  with no exports, or one using `env`, `exec`, `read_file`, `write_file` or `mkdir`, is refused. `check` now binds the
  parameters of a top-level exported function in a `web_app`; it used to report them as undefined references.
* A `let`, `do` or `if` used as a value (an operand, a binding or a call argument) now builds on `--target=js`: it is
  emitted as an awaited async arrow that returns the form's value. That is the shape `not`, `starts_with`/`ends_with`,
  `map_has`, `list_contains`, `all`/`any`, `ver_gt`/`ver_ge`, `nz`, `parse_json` of an expression and the core library
  (`str_slice`, `index_of`, `map_list`, `filter`, `reduce`, `sum`, `reverse`, `sort`, `count_by`, `list_slice`) lower
  to, so all of them are available to a `web_app`; `TestJSValueFormsMatchBytecode` checks each against the bytecode
  VM's output. A `return` inside such a form is refused, since it would leave only the generated arrow, and `for` and
  `while` still have no value form. `--target=go` is unchanged. The two-argument slice sentinel is now 2^53-1, which
  every target represents exactly, instead of the int64 maximum JavaScript refuses.
* `to_lower`, `to_upper` and `str_trim` build on `--target=js`. `check` rejected them as unknown statements: their
  emission sat in the shared-IR switch, which never lowers those heads.
* A `web_app` `test` block can fail. `assert` lowers to `stderr` and `exit`, which `--target=js` rejected, so a test
  could only print. Both now build: `stderr` writes one value without a newline and `exit` ends a Node process with
  its status (in a browser it throws). In `app.test.js` an exit fails the running test, with the `assertion failed`
  message, and the remaining tests still run.
* `check` and `build --target=js` reject `map_set`, `map_delete` and `append` whose target is not a variable, with the
  same `requires a symbol` diagnostic as the Go and bytecode targets. The JavaScript build used to succeed and emit
  `howlFrameMapSet(, ...)`, which does not parse.
* A dict key named `__proto__` is an ordinary key on `--target=js`. `map_set` assigned `d["__proto__"]` and a literal
  wrote `{"__proto__": v}`, both of which replace the object's prototype: the key disappeared from `map_keys` (so a
  validator that rejects unknown keys never saw it) and the value's fields became readable as inherited properties.
  `map_set` now defines an own property and literals use a computed key.
* A value inside a dict literal is a value position. Sugar there that lowers to a `let` (such as `list_get` of an
  expression, `if`, `not`) was emitted as a raw block and the JavaScript did not parse; it is now a value block on
  `--target=js` and `UNSUPPORTED_ON_TARGET` on `--target=go`.
* `spawn` builds on `--target=js`. The backend emitted it, but `check` walked into the lambda and rejected it as an
  unknown statement.
* `try_let` delivers the error when the catch variable is named `e`. The generated `catch (e) { e = e; }` assigned the
  clause's own parameter, so the outer variable stayed null, the error was dropped and the success branch ran with an
  undefined value.
* `web_app` gains three browser host operations. `(zip_build entries)` returns the base64 of a deterministic ZIP of
  stored entries, each a dict with `path` and exactly one of `text` (written as UTF-8) or `base64`; unsafe paths
  (absolute, `..`, `.`, empty segments, backslashes, drive letters, characters outside `[A-Za-z0-9._~@+-]`),
  case-insensitive duplicates, more than 10,000 entries and more than 512 MiB are refused with `ZIP_INVALID_PATH`,
  `ZIP_DUPLICATE_PATH`, `ZIP_INVALID_ENTRY` or `ZIP_LIMIT`. `(download_file name mime base64)` hands bytes to the
  browser download mechanism through a revoked Blob URL, validating the plain file name and media type first, and
  fails with `UNSUPPORTED_HOST` where there is no document. `(dom_text el)` reads an element's text without parsing
  it as HTML. `check` enforces their arity, and `cli_app` builds refuse them.

## v0.2.0 (2026-10-28)

Tag `v0.2.0` on `77cb55c8`; https://github.com/howlcipher/howlframe/releases/tag/v0.2.0. v0.1.0 (2026-08-13) was
released without its own section, so this section also holds entries from before v0.1.0. `docs/releases/v0.2.0.md`
summarizes the changes since v0.1.0.

### Release
* Version 0.2.0: `howlframe version`, `help` and `interop --json` report 0.2.0 with HFBC format 2. Format 2 artifacts do
  not load on v0.1.0, and grants and numeric errors changed, so this is a minor (0.x breaking) release, not 0.1.1.
* The release workflow refuses a tag that differs from the version `howlframe.go` reports, and builds with `-trimpath`
  so a binary rebuilt from the same commit and toolchain is byte-identical.
* Installation instructions use the published archive names (`howlframe_v0.2.0_linux_amd64.tar.gz`; the v0.1.0 guide
  omitted the `v`), verify `SHA256SUMS`, and state which platforms were executed.
* `docs/reference/artifact_compatibility.md` states what a format 1 artifact does on v0.2.0, measured with artifacts
  built by the published v0.1.0 binary: the earlier text said they "execute normally", but `store_open` artifacts fail
  closed and `map_get` of a missing key now returns `nil`.
* The project page no longer calls the VM a sandbox or "isolated" execution, or says grants are attached
  cryptographically; `SECURITY.md` lists the known limitations of this release (#216, #217, #182).

### Applications
* EvidenceDesk's ledger module (`milestone3/evidencedesk/app/ledger.howl`) exports `parse_within(raw, maximum, max_bytes)`, the same validation as `parse` under a caller-chosen byte ceiling, so HowlBoard's ledger import can reuse it at HowlBoard's own input sizes. `parse` delegates with the frozen 262144-byte ceiling; EvidenceDesk's API and projector behavior is unchanged (its full workflow suite and a 14-case black-box projector comparison are identical before and after). `TestEvidenceDeskLedgerParseWithin` pins both ceilings.

### Correctness
* NUMERIC_CONTRACT sections 2.3 and 7 are enforced for arithmetic, not only for `to_float` (#225 follow-up). Float `+`, `-` and `*` used to return `+Inf`, `-Inf` or, from `Inf - Inf`, NaN on the interpreter, AST and HFIR bytecode and generated JavaScript, and a NaN score passed `(or (< s 0.0) (> s 100.0))`. They now raise `RUNTIME_ERROR` `floating-point overflow: <a> <op> <b> is not finite`. The `%` and `//` expansions no longer overflow internally: the fmod doubling stops while `Q <= R - Q`, and the `//` range pre-check is `|A|/2^63 > |B|`, with identical results for finite operands. `confidence` refuses an answer that parses as NaN or an infinity (`CONVERSION_ERROR`). `check` and every build path reject an integer literal outside int64 or a float literal outside the finite float64 range; `build` used to saturate the integer to an int64 bound and turn the float into `+Inf`. The VM refuses an artifact whose `LOAD_CONST` is NaN or an infinity. Generated Go still follows host semantics for `+`, `-` and `*` (int overflow wraps, float overflow is `+Inf`); NUMERIC_CONTRACT section 13 now records that deviation, and the section 3 claim of exponent literals is corrected.
* Documentation statements a 2026-10-27 re-audit found wrong are corrected: the WebAssembly build command and output names, route request bodies (`req_body`; `--max-request-bytes` is the ceiling), integer division on the interpreter, the memory charges for byte output and `append`, "bytecode JSON" in `docs/cli.md` and the flag help (artifacts are binary HFBC), and `/usr/bin/printf` being a symlink on multicall-coreutils systems.
* #224: an imported module function is called as `(call alias/name ...)`. The dotted spelling `(call alias.name ...)` used to pass `check` and `build` and then fail when the VM loaded the artifact; module resolution now rejects a dotted call to a function the module defines (exported or private, dotted aliases included), naming the slash form, and leaves other dotted calls to Go interop as before. Every bytecode build path also validates the program with the VM's structural check before writing, so no build emits an artifact the VM refuses.
* HF-05: a value-less form in a value position is rejected before anything runs. The checker already refused void initializers, arguments, operands and list elements (HFREC-009) but missed three positions: a `try_let` binding, a `dict` value and a `return` value. `(try_let (r (write_file ...)) ...)` passed `check`, `build`, `-compile-bc` and `-compile-hfir-bc`, wrote the file, and then failed with `STACK_UNDERFLOW`. Those three positions now report "... is a void expression and produces no value" on every compile path. The independent review of that first fix found the same defect in more positions, now also refused: arguments of simple built-ins (`valueArgumentForms`: `read_file`/`mkdir` paths, `write_file` data, `sleep`, `stderr`, conversions, `encode_json`, string and map helpers, ...), a `for` iterable, a `match` subject, an `if` without `else` or a `match` without `default` arm used as a value (no value when the condition is false or nothing matches), `store_put`/`store_delete` used as a value, and (from the second and third independent reviews) any branching form used as a value with a path that yields nothing: a `try_let` body, an `if` branch, a `match` arm, or the last form of a `do`/`let`, followed recursively (`yieldsNoValue`), because type joins turn void-or-value into `any` and hid these paths. A path that exits or returns is allowed, since it never falls through. `store_put`/`store_delete` keep their inferred type, so a helper whose last form is a store write (HowlBoard's `log_event`) still checks; typing them void falsely rejected it. The HFIR model adapter, which never runs the source checker, accepted a value-less node in *every* value role (including `let` and `print` values); `DecodeCandidate`/`CompileCandidate` now reject a `write_file`, `mkdir`, `print`, `stderr`, `exit`, `set`, `map_set`, `map_delete`, `append`, `sleep`, `for`, `while`, `defun` or `return` node, or a `let`/`sequence` ending in one, wired into a value role, with `HFIR_TRANSPORT_TYPE`; an `if` without `else`, or an `if`/`try` with a value-less branch, in a value role is refused the same way. `TestValueLessKindsMatchOpcodeTable` ties that list to the opcode table's `Pushes`. Breaking only for programs that could not run correctly: use `(do (effect ...) value)` to bind the outcome of an effect. Across 9,845 local `.howl` programs, one changed verdict: the benchmark v2 task 08 reference, which leaked its secret to `leaked.txt` and then crashed whenever the write was granted; it now binds `(do (write_file ...) true)` (46 to 50 tokens). The adapter deadline test's `caught_sleep` fixture had the same shape and now sleeps inside a `do`; its assertion is unchanged. No new opcode, form, capability or HFIR lowering change; #90 stays Partial.

### Interop
* `howlframe interop --json` prints the `howl.interop/v1` descriptor that other Howl components and `howl doctor` check (contract: `docs/INTEROP.md` in howlcipher/howl): every subcommand with its flags, the legacy single-dash flags, the HFBC format, and the exit codes. `TestInteropDescriptorMatchesFlagSets` reads the flag sets out of `howlframe.go`, so a flag added without updating the descriptor fails the build.
* The vendored `contracts/howl/` schemas are re-synced to HowlDream `dc6019a` (`howl.exploration/v1` had gained optional fields since `bd10b18`), and CI now fails when a vendored copy differs from the commit `SOURCE.md` pins or that commit is not on HowlDream's default branch (`scripts/check_vendored_schemas.py`).

### Performance
* The bytecode VM keeps `read_file`, `exec` and `fetch` output as native bytes instead of a list with one boxed number per byte, as the interpreter already did. Every list operation gives the same result on them: `list_len`, `list_get`, `for`, `bytes_to_string`, `str_join`, `append`, `==`, `encode_json`, `res_json`, `store_put` and `exec` argument lists (JSON and the store write the number list, never base64). A byte is charged one byte of `--max-memory-bytes` instead of nine; `str_join` and `append` charge 8 bytes per element for the list they build. The VM also stops building trace-key strings for every variable access when no trace is recorded. On a 250,000-record log workload (46 MB input) the report is byte-identical, wall time falls from 30.3 s to 23.6 s, peak RSS from 2.6 GB to 229 MB and total allocation from 9.2 GB to 4.2 GB.

### Verification
* EvidenceDesk's `tests/verify_workflows.py` runs against current HowlBoard. The superseded R5 adapter (Owner decision D) is applied only when the consumer declares no root `(grants ...)`, as at `cd2f2fd`; a Board that declares its own is built unmodified and run with exactly the authority it declares, as HowlBoard's Makefile runs it. The declaration is pinned in the script, so a Board that asks for more fails instead of being granted it, and the Board process gets only `PATH` and `NO_PROXY` from the host. `scripts/test.sh` passes against HowlBoard `0b9236b` and `cd2f2fd`; EvidenceDesk's own capability checks are unchanged.
* Publication reconciliation retains remote deferred store-lock release/timing diagnostics and interop/schema synchronization; the descriptor includes listener-host flags. Historical assurance and the separate remote M3 draft remain attributable to their original scopes.
* Publish reconciliation preserves concurrent remote store-lock hardening, timing diagnostics, Owner assurance/waiver history and the separate Milestone 3 draft. Combined Ticketdesk frozen/adversarial/historical tests and repository CI-equivalent checks are rerun before publication.
* All three fresh product milestones accepted at implementation `b028e813`, 2026-10-21: committed clean reproduction, independent final reviews, exact large-ledger arithmetic, real Chromium and actual adapted HowlBoard consumption. Closure records preserve historical failures and bounded carryover.
* Fresh requirements-first CLI/backend replacements and Milestone 3 EvidenceDesk: retained original contracts, independent adversarial findings, separate reviewer runs and committed-tree reproduction scripts. Source candidates are preserved under milestone1/rebuild and milestone2/rebuild.
* Fresh all-milestone rebuild authorized 2026-10-20; froze independent Milestone 3 EvidenceDesk and real HowlBoard projector requirements before implementation. Prior acceptance records remain historical evidence.
* Milestone 2 closure: recorded independent Round 4 acceptance, refreshed the handoff, and indexed verification evidence in `milestone2/MILESTONE2_DECISION.md`. No runtime or frozen-test changes.
* Verification jobs explicitly forbid local inference through HOWL_FORBID_LOCAL_INFERENCE=1.

### Fixed
* #225: `to_float` follows NUMERIC_CONTRACT §2.3 on the interpreter and the bytecode VM. Every NaN and infinity spelling (`"nan"`, `"Inf"`, `"-Infinity"`, any case, with surrounding whitespace) now fails with `CONVERSION_ERROR`, as overflow such as `"1e400"` already did, so a range check can no longer accept NaN. `to_float` of a non-finite float value also fails on the interpreter, the VM and generated Go, as it already did in generated JavaScript. Finite text, whitespace trimming and signed zero are unchanged.
* Derive advertised HFBC envelope format from the actual artifact writer; CLI version and interop no longer report format 1 while emitting format 2. A public CLI regression compiles a real artifact and checks all three advertised surfaces.

* Fresh Ledgerlens exact aggregate arithmetic across the complete allowed amount/row-count range; uncapped decimal budgets. Fresh Taskflow segmented expansion and side-effect-free multi-output permission preflight; fresh Healthwatch distinguishes absent and invalid empty state.
* Fresh Ticketdesk atomically publishes ticket buckets and complete token state, validates persisted state before startup mutation, and provides non-overwriting offline legacy migration.
* HTTP serial-body framing failures preserve route/auth ordering and correlated errors; ignored GET/DELETE bodies do not stall handlers. Added runner IP binding, observational scoped filesystem grant queries, and JavaScript fetch headers/component encoding required by the full-stack application.
* EXT-006: gob artifact decoding resolves stable opcode names before structural verification, matching JSON decoding. Release-era CONVERT instructions no longer become CALL after enum additions; unknown names and malformed jumps/calls remain rejected.
* EXT-007: bare relative file stores create atomic-write temporary siblings in the current directory rather than system temp, preventing cross-device rename failure.
* EXT-008: positive exec fixtures bind canonical installed executable paths in both source and exact grants. Frozen ABI source assets and explicit symlink-denial tests stay intact; the conformance runner uses isolated fixture copies.
* HOWL-E2E-UX-001 EXT-001C: browser relative fetch uses the host page URL before the existing exact-host grant checks. Node keeps its absolute-URL requirement; coarse network and cross-host requests remain denied. Existing ESM transport and process-polyfill limits are explicit in the consumer journal.
* HOWL-E2E-UX-001 EXT-001A: target validation distinguishes let/try_let bindings, function parameters and dictionary entries from executable forms. Ordinary names such as `rec` no longer prevent Board JavaScript compilation. Actual unsupported sugar remains rejected in initializer, dictionary value and function body positions.

### Breaking
* Numeric contract enforcement: a program whose float arithmetic overflowed used to continue with `+Inf`, `-Inf` or NaN and now stops with `RUNTIME_ERROR` `floating-point overflow`; a source with an out-of-range numeric literal no longer passes `check` or `build`; an artifact carrying a NaN or infinite constant no longer loads.
* `process:env` steering families, follow-up from the independent review of #219: `process:env=NAME` also refuses the prefix families `RUSTUP_`, `DOTNET_`, `COMPLUS_` and `CORECLR_` (rustup toolchain selection; .NET startup hooks, profilers and runtime settings) and the names `RUSTFLAGS`, `RUSTDOCFLAGS`, `RUSTC`, `RUSTC_WRAPPER`, `RUSTC_WORKSPACE_WRAPPER`, `CC`, `CXX`, `CFLAGS`, `CXXFLAGS`, `CPPFLAGS`, `LDFLAGS`, `MAKEFLAGS`, `COMSPEC`, `PATHEXT` and `WGETRC`, on every path as in step 1. `TestSharedTables` and `TestJSSharedTables` now also compare the suffix table. Nearby application names (`CCACHE_DIR`, `RUST_LOG`, `DOTNETAPP`, `CC_EMAIL`) still pass. No known consumer grants any of these names.
* `process:env` steering families (#182 step 1, Owner decision H). `process:env=NAME` now also refuses, on every path (a parse error on the interpreter and `-run-bc`; generated Go and JavaScript skip the name): the prefix families `OPENSSL_`, `GLIBC_`, `MALLOC_`, `SSL_`, `CURL_`, `PYTHON`, `PIP_`, `NODE_`, `NPM_CONFIG_`, `YARN_`, `PERL`, `RUBY`, `GEM_`, `BUNDLE_`, `PHP`, `ERL_`, `JAVA_`, `JDK_` and `CARGO_`; any name ending in `_PROXY` (case-insensitive, so `https_proxy` and `NO_PROXY` too); and the names `PAGER`, `EDITOR`, `VISUAL`, `LESSOPEN`, `LESSCLOSE`, `BROWSER`, `SHELL`, `SSH_ASKPASS`, `SUDO_ASKPASS`, `TMPDIR`, `TMP`, `TEMP`, `RES_OPTIONS`, `LOCALDOMAIN`, `TERMINFO`, `TERMINFO_DIRS`, `MANPATH`, `GOPROXY`, `GOPRIVATE`, `GONOPROXY`, `GONOSUMDB`, `GONOSUMCHECK`, `GOSUMDB`, `GOINSECURE`, `GOAUTH`, `GOCACHE`, `GOMODCACHE`, `GOBIN`, `GOEXPERIMENT`, `GOWORK` and `GOVCS`. Each steers an exec child's code loading, configuration, helper programs, temporary files or network route. The audit's 19 gap names (`OPENSSL_CONF`, `GLIBC_TUNABLES`, `MALLOC_CHECK_`, `*_PROXY`, `NODE_USE_ENV_PROXY`, `GEM_PATH`, `PHPRC`, `ERL_LIBS`, `TMPDIR`, `LESSOPEN`, `PAGER`, `EDITOR`, ...) are all refused. Go toolchain names are exact so application names such as `GOAL_ID` still pass. The suffix rule is a new single-sourced table, `capability.CodeLoadingEnvSuffixes`, rendered into generated Go and JavaScript like the others; the shared parity lists (`internal/nettest/env.go`) gain the gap names and nearby allowed names (`LC_ALL`, `TERM`, `NO_COLOR`, `CI`, `GOAL_ID`, `MYPROXY`, `APP_PROXY_URL`, `TEMPLATE_DIR`, ...), and removing the suffix rule fails all three targets. No known consumer is affected: across the local Howl repositories the only granted names are test names, `LANG`, and TaskFlow's `HF_TEST_PASS`. Application-defined names still pass with an explicit grant; an allowlist (#182 step 2) is not part of this change.
* Network and env hardening follow-ups (#177) and runner-owned adapter deadline (#175). Breaking: (1) `process:env=` now refuses one single-sourced table (`capability.CodeLoadingEnvNames` + `CodeLoadingEnvPrefixes`, rendered into generated Go and JavaScript) that adds `PATH`, `HOME`, `XDG_CONFIG_HOME`/`XDG_CONFIG_DIRS`/`XDG_DATA_HOME`/`XDG_DATA_DIRS`, every `GIT_*`, `BASH_FUNC_*` and `LUA_*` name, `SHELLOPTS`, `BASHOPTS`, `PS4`, `PROMPT_COMMAND`, `IFS`, `CDPATH`, `GLOBIGNORE`, `ZDOTDIR`, `PYTHONHOME`, `PYTHONUSERBASE`, `PYTHONINSPECT`, `PYTHONWARNINGS`, `PYTHONBREAKPOINT`, `PYTHONEXECUTABLE`, `NODE_EXTRA_CA_CERTS`, `NODE_TLS_REJECT_UNAUTHORIZED`, `NODE_REPL_EXTERNAL_MODULE`, `PERLLIB`, `PERL5DB`, `GOFLAGS`, `GODEBUG`, `GOROOT`, `GOPATH`, `GOTOOLCHAIN`, `GOENV`, `JAVA_TOOL_OPTIONS`, `_JAVA_OPTIONS`, `JDK_JAVA_OPTIONS`, `CLASSPATH`, `GCONV_PATH`, `LOCPATH`, `NLSPATH`, `HOSTALIASES`, `RESOLV_HOST_CONF`, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `CURL_CA_BUNDLE` and `REQUESTS_CA_BUNDLE`; grants such as `process:env=HOME` or `process:env=PATH` that used to parse now fail at parse time (interpreter, `-run-bc`) and are skipped by generated Go/JS. (2) On a redirect that changes scheme, host or effective port, every request header except `capability.RedirectSafeHeaders` (`Accept`, `Accept-Encoding`, `Accept-Language`, `Content-Type`, `Content-Length`, `Content-Encoding`, `User-Agent`) is dropped, including `Proxy-Authorization`, `Referer` and custom auth headers; previously only `Authorization` and `Cookie` were. (3) Redirect targets carrying userinfo are refused on all three targets. (4) The `localhost` opt-out now requires every resolved address to be loopback (127/8, `::1`). (5) `3fff::/20` and `5f00::/16` join `capability.SpecialPrefixes`, and IPv4-translated `::ffff:0:a.b.c.d` is decoded and checked as IPv4. (6) Node vets and pins the whole resolved address set rather than the first entry, and treats `[::ffff:a.b.c.d]` as `a.b.c.d` like core and generated Go (a grant for one now matches the other; same-literal redirects keep headers). (7) #175: `vm.ExecutionPolicy.AdapterDeadline` lets the runner raise the model-adapter wall-clock budget from the 1s default up to `vm.MaxAdapterDeadline` (30s); larger values are clamped, a shorter `Deadline` still wins, and `vm.AdapterDeadlineFlag` / `vm.ParseAdapterDeadline` give runners a `-adapter-deadline` flag that rejects zero, negative and over-cap values. Candidates cannot set it, and artifact runs are unaffected. New parity tests check that the generated Go and JS tables equal the capability tables, and the blocked/public address lists now also run against generated Go. Pins, freeze, tip-lock, arity and target parity are unchanged. Journal: [Network/env follow-ups and adapter deadline](docs/journals/2026-10-13_network_env_followups_adapter_deadline.md).
* Network destination hardening (#171, #172). On the capability client, generated Go and Node JavaScript, hostname grants now refuse DNS results in loopback (127/8, ::1), RFC1918 (10/8, 172.16/12, 192.168/16), ULA (fc00::/7), NAT64 (64:ff9b::/96), link-local and unspecified ranges at connection time. Explicit IP-literal grants and the exact name `localhost` opt out; allowed bytecode receipt effects record `private_destination_opt_out: "explicit IP-literal or localhost grant"`. Multicast (224/4, ff00::/8) is always refused, including explicit literals. Review follow-up (#176, part of #177): the blocked set is one shared table (`capability.SpecialPrefixes`) rendered into generated Go and JavaScript. It adds CGNAT 100.64/10 (including 100.100.100.200 metadata), 0/8, 192.0.0/24, 198.18/15, 240/4 (including broadcast), the documentation ranges, NAT64 64:ff9b:1::/48, Teredo 2001::/32, 100::/64, fec0::/10 and any non-global-unicast address. IPv4 inside IPv4-compatible (::a.b.c.d) and 6to4 (2002::/16) addresses is decoded and checked. A redirect may land on an IP-literal or `localhost` destination only when the request started on that same host: a hostname grant can no longer bounce into a granted private IP or localhost, and localhost cannot bounce into 127.0.0.1. HTTPS-to-HTTP redirects are refused even when both destinations are granted; Authorization and Cookie are stripped after any host, port or scheme change for the rest of the redirect chain. Ten-hop redirect caps and ignored HTTP_PROXY/HTTPS_PROXY are regression-tested on core, generated Go and JS; Node uses native HTTP requests with the checked DNS address pinned and no proxy agent, including under Node 24's NODE_USE_ENV_PROXY. JavaScript previously accepted short IPv4 grants such as `network:fetch=127.1` through WHATWG canonicalization; it now refuses ambiguous numeric grants and URLs like Go. Trailing-dot names report an invalid hostname rather than an ambiguous numeric host. Browser JavaScript retains host/redirect checks but cannot inspect DNS results. Migration: use an explicit IP-literal or `localhost:<port>` grant only when private access is intended; granting a route its own localhost port also grants access to its `/admin`. `process:env=` now also refuses PYTHONPATH, PYTHONSTARTUP, NODE_OPTIONS, NODE_PATH, BASH_ENV, ENV, PERL5LIB, PERL5OPT, RUBYOPT and RUBYLIB, case-insensitively, alongside LD_*/DYLD_*; generated children omit them even if a raw grant bypasses parsing. `apps/webhook_relay` still reads UPSTREAM_URL at runtime but its route remains pinned to 127.0.0.1:8099; changing the environment does not expand its authority. No production HFIR flip; #90 stays Partial; pins, freeze tests and target exclusions unchanged. Reference: `docs/reference/network_authority.md`; evidence: `docs/journals/2026-10-13_network_destination_hardening.md`.
* HFIR model adapter resource bounds (#169, #170): shared closed scalar `const`/`binary` subexpressions now lower once into private functions instead of exponentially expanded fragments; effects, variable reads and allocating expressions retain their evaluation sites and order. Candidates exceeding 2048 dependency levels, 65536 expanded nodes or 4194304 aggregate cached-fragment nodes fail closed with `HFIR_TRANSPORT_TOO_DEEP` / `HFIR_TRANSPORT_TOO_LARGE`, including callers that construct `Candidate` directly. Breaking for adapter consumers: in-memory programs returned by `CompileCandidate` now have a maximum one-second wall-clock budget (a shorter runner deadline still applies); a sleep beyond the remaining budget is refused immediately with `HFIR_DEADLINE_EXCEEDED`, which `try_let` cannot catch. Receipt paths report both the effective budget and typed failure. The adapter constraint is runner-owned and ephemeral; HFBC serialization remains unchanged, and artifact runners still select their execution policy. Explicit-deadline standalone VM sleeps also refuse durations beyond their remaining budget with the existing `LIMIT_EXCEEDED` code. Production HFIR compilation, #90 (Partial), target fences, SHA-256 pins, freeze tests and the Assurance tip-lock remain unchanged. Journal: [HFIR adapter resource blockers](docs/journals/2026-10-13_hfir_adapter_resource_blockers.md).
* HFIR model adapter (#88) now covers the full `-compile-hfir-bc` language. `hfir-model-adapter/v1` accepts every node kind `LowerToBytecode` lowers from source (`hfir.AdapterNodeKinds`): `defun`/`param`/`call`/`return`, `while`, `for`, `try`/`catch`, `read_file`, `write_file`, `mkdir`, `exec`, `fetch`, `parse_json`, `is_nil`, `map_keys`, `html_escape`, `attr_escape`, `regex_match`, `time_now`, `sleep` (transport role `duration`), `cli_args`, `req_query`/`req_header`/`req_path`, and `(map_get <expr> key)` via a `target` edge, on top of the Phase-1 kinds. `for`/`while` control edges are derived from validated roles like `if`; the schema still has no control-edge field. Kinds the source lowerer does not lower (`spawn`, `spawn_agent`, `grants`, `llm_generate`, `http_server`/`res*`, store/db forms, `read_line`, `http_request`, `match`, ...) still fail with `HFIR_TRANSPORT_KIND`. No new opcode, capability, grant, lowering or language form; effects reached through the adapter are checked by the same run-time grants and fail closed without them. Breaking for adapter clients: candidate bounds rise to 4096 nodes, 64 inputs per node and 1 MiB per transport (from 128 / 32 / 64 KiB); the transport type check now types BOOL consts as bool, `to_int`/`to_float` as numbers and `str_split` as a list, and accepts string `+` string, so a candidate mixing a bool into arithmetic, or a `sleep` whose duration is a known non-number, is now rejected with `HFIR_TRANSPORT_TYPE`; a `return` outside a `defun` body is rejected with `HFIR_TRANSPORT_RETURN` unless it is a straight-line main-level statement (program/sequence/let body or if branch), which source already allows; cycles are rejected (`HFIR_TRANSPORT_CYCLE`) before type inference; non-const nodes never carry `literal_kind`. New experimental flag `-hfir-adapter-roundtrip` (with `-compile-hfir-bc`) sends the source graph through the adapter (encode, strict decode, `CompileCandidate`). `TestModelAdapterCoversArityTable` requires every one of the 386 corpus programs `-compile-hfir-bc` lowers to round-trip byte for byte, and every arity-table form to be covered (126 of 159) or carry an exemption with a rejected sample (33) that the test checks stays outside `-compile-hfir-bc`. The prod-flip criteria's model-adapter row is updated; the promote-blocker fence, production `-compile-bc`, #90 (Partial) and the tip-lock are unchanged. Pinned token benchmarks unchanged.
* Network scoping (#165, #166). HowlFrame is a capability-governed runtime, not a sandbox; see `docs/reference/network_authority.md`. (1) The coarse `network` grant no longer authorizes outbound `fetch` / `http_request` on any path (interpreter, `-run-bc` for AST and HFIR artifacts, generated Go and JavaScript). Each host needs `network:fetch=<host>[:<port>]`; matching is exact (no wildcard or suffix match, IP literals only match the same canonical IP, ambiguous numeric hosts such as `127.1` are refused, an omitted port means the scheme default). Every redirect hop is re-checked, a granted DNS name may not connect to a link-local/unspecified address (cloud metadata), and proxy environment variables are ignored. Migration: replace `-allow-caps network` with `-allow-caps network,network:fetch=api.example.com` (keep `network` only if the program also serves HTTP or calls the model forms). (2) Route handlers no longer keep `network` implicitly: a route holds only its `(grants ...)` list or the server default. `res`, `res_json`, `res_header`, `http_res_header` and `req_method` no longer require any capability (`RES`, `RES_JSON`, `HTTP_RES_HEADER` and `HTTP_REQ_METHOD` now have an empty capability field). A route that fetches must list `network:fetch=` hosts, which the runner must hold (`apps/webhook_relay` now grants its upstream explicitly). (3) A denied fetch raises `CAPABILITY_DENIED` and the receipt's denied `FETCH`/`HTTP_REQUEST` effect carries `grant: "network:fetch=host:port"`; allowed fetches record the matched grant, and each redirect hop is its own effect. (4) Generated Go refuses `fetch`/`http_request` inside a route or middleware with `UNSUPPORTED_ON_TARGET`, because it cannot scope a single route. (5) A failing route handler now returns a generic `500 {"error":"internal server error"}` to the client; the runtime-error JSON is written to the server log (and receipt) only. (6) `process:env=` refuses dynamic-loader variables (`LD_*`, including `LD_PRELOAD`, and `DYLD_*`, case-insensitive) on every path, and generated Go/JS never pass them to exec children. (7) `-required-caps` reports `network:fetch=host:port` for constant-URL fetches and `network:fetch=<dynamic>` for computed URLs instead of `network`. Receipt `grant` strings are copied verbatim from the normalized grant, including `process:exec=` pattern literals; do not put secrets in grant patterns.
* Authority hardening (process allow-lists and S9 attenuation). HowlFrame is a capability-governed runtime, not a sandbox. (1) A bare `process` grant no longer authorizes `exec` on any path (interpreter, `-run-bc` for AST and HFIR artifacts, generated Go/JS): each program needs `process:exec=<absolute path>[ <pattern>...]` with exact-argv matching (`literal`, `*`, trailing `**`). Bare names (no PATH lookup), relative or non-clean paths, and symlinked program paths are refused. Migrate `-allow-caps process` + `(exec "find" ...)` to `-allow-caps 'process:exec=/usr/bin/find **'` + `(exec "/usr/bin/find" ...)`. (2) `spawn_agent` children now start with **no grants** instead of inheriting the parent's; `(spawn_agent name (grants "cap" ...) task)` hands an explicit subset, which must be covered by the parent, so nested spawns cannot escalate. A nested spawner needs `(grants "process")`. Spawning still requires coarse `process`. (3) Denials are typed `CAPABILITY_DENIED` with a reason and are recorded in the `--receipt` (EXEC / SPAWN_AGENT, decision `denied`). New `grants` construct (opaque, arity 0+). No new opcode; the child grant list rides in `SPAWN_AGENT` `string_operand_2`. Pinned benchmark results unchanged; #90 stays Partial; no production flip. Reference: `docs/reference/process_authority.md`. Review follow-ups: (4) a `*` slot no longer matches an empty argument or one starting with `-` (grant flags as literals; `\*` matches a literal `*`; `**` still accepts anything). (5) exec children start with an empty environment on every path; `process:env=NAME` passes one variable through. (6) `spawn` bodies and HTTP route handlers are attenuated like `spawn_agent`: `(spawn (grants ...) (lambda ...))` (default none) and `(route path (grants ...) (lambda ...))` (default `network` only, which a handler needs to respond; one `(grants ...)` directly under `http_server` sets the default for its routes); over-requests fail closed at `SPAWN`/`HTTP_ROUTE`. Apps updated: counter_api (server-wide `(grants "database")`, plus two equivalent simplifications to stay under the Python token count: `n` is initialized at startup, so `nz` fallbacks were dropped, and `/inc` binds the string once), rest_tasks, task_api (`database`), status_api, webhook_relay (`environment`); task_api's network-only run now fails at startup instead of per request. Receipts carry the matched exec grant; spawn denials no longer echo the requested grant; generated Go/JS refuse a non-final `**`. Interpreter denials are typed but still write no receipt (documented).

### Added
* Milestone 1 runtime additions (frozen CLI applications `milestone1/`): (1) `(read_stdin)` reads the rest of standard input byte-exact, because `read_line` cannot distinguish end of input from an empty line and strips `\r` (new opcode `READ_STDIN`, appended last; not yet lowered by the experimental `-compile-hfir-bc`, so it is in the promote-blocker fence). (2) `(exec program list)`: a single trailing list argument is the argument vector, checked against the `process:exec=` allow-list after expansion. (3) A `try_let` catch around a non-zero child exit now sees `"exit_code"` and `"output"`; the uncaught error, receipts and evidence are unchanged. Fixed: `(starts_with "" " ")` returned true (it desugars through `str_split`, and splitting `""` yields `[""]`), which made `while (starts_with s " ")` trim loops spin forever on an empty string.
* Records and JSON sugar (heldout-v3 records slice): `(rec k v …)` record literals with name keys, `(get m k …)` / `(put m k … v)` nested path read/write, `(read_json p)` / `(write_json p v)` one-call file JSON under the existing filesystem grant, `(pluck lst k)`, `(select lst k …)`, `(group_by x lst key)`, `(merge a b …)`. Desugar-only: no opcode or capability; arity entries; Go/JS reject with `UNSUPPORTED_ON_TARGET`; governed scan fails closed through every form. `parse_json` now runs under `-run`. `encode_json` already writes sorted keys, so output is stable.
* Dogfood round 4: `apps/fetch_cli`, `apps/template_cli`, `apps/stamp_api`; `(map_has)`, `(when)`/`(unless)`, n-ary `and`/`or` desugar. Suite total HowlFrame 2331 vs Python 3025 / Go 3295 / Node 2927. Journal: `docs/journals/2026-10-10_dogfood_apps_round4.md`.
* Dogfood round 3: `apps/wc_cli`, `apps/json_get`, `apps/counter_api`; density sugar `(str …)` / `(nz x d)`; `list_len` accepts string/bytes; `http_server` startup `store_open`/`store_put`/`do`/`let`. Real-app harness extended; totals HowlFrame 1907 vs Python 2395 / Go 2642 / Node 2297. Journal: `docs/journals/2026-10-10_dogfood_apps_round3.md`.
* Dogfood round 2: `apps/notes_cli`, `apps/auth_api`, `apps/grep_cli` built on standalone bytecode; `store_open` accepts a runtime URI expression; AST density sugar `(switch …)` and `(inc x)`. Real-app token harness extended with Python/Go/Node ports and parity. Journal: `docs/journals/2026-10-10_dogfood_apps_round2.md`.

### Fixed
* #159, #155: experimental HFIR bytecode (`-compile-hfir-bc`) now matches the interpreter and governed AST bytecode byte for byte on every frozen benchmark solution (v0, heldout-v0/v1/v2/v3, postcf, postrec: 268 programs; 23 diverged before). Two lowering root causes: (1) `parse_json` evaluated its body symbol onto the operand stack in addition to `PARSE_JSON` reading it by name, so the stray raw string was later popped by `WRITE_FILE` as its path (a false `CAPABILITY_DENIED` inside the grant), by `MAP_GET` as its key (`TYPE_ERROR`), or by `PRINT` (#155 printed the raw text); a content edge that is not the bound symbol now fails closed. (2) `map_get` whose dict is an expression had no HFIR shape and failed to lower; it now emits the AST compiler's exact sequence (`MAP_GET` with an empty variable operand). No opcode, capability or grant change; production `-compile-bc` is unchanged and #90 stays Partial. Every benchmark verifier and `tools/difftest` now run HFIR as a third path, and `TestHFIRBenchmarkSolutionParity` fails CI on any divergence.
* #151: float and mixed int/float `%` and `//` follow Python exactly. `%` is `math.fmod` floored to the divisor's sign (computed exactly by an existing-construct doubling/subtraction loop, so `(% MaxInt64 1e33)` is `9.223372036854776e+18`, `(% 1 0.1)` is `0.09999999999999995`, `(% 4.0 -2.0)` is `-0`), and `//` is CPython's float floor division returned as an int (`(// MaxInt64 1e33)` is `0`). Integral floats that print like ints (`189944.0`) paired with a big int no longer run the int core in float arithmetic. Inf/NaN operands fail with `VALUE_ERROR: % and // need finite operands`, and a `//` result outside int64 with `VALUE_ERROR: // result outside int64`. Mixed int/float comparisons no longer treat the float 2^63 as MinInt64 or round the int through float64. A non-numeric operand now reports `% requires numeric operands (int or float)` at the form instead of `< compares incompatible types`, and template VALUE_ERRORs (destructuring included) carry `at line L, column C`. Instruction cost (-run-bc): a 20k-iteration loop with one `%` and one `//` takes 4.30M instructions (3.17M after #149, 1.55M before #149), so about 460 iterations fit the default 100k limit; `to_base` of MinInt64 in base 2 takes about 16.2k (13.4k after #149); the exact float path loops about twice the binary-exponent gap (worst case `1e308 % 5e-324`, about 53k). Still pure sugar: no opcode or capability; Go/JS still reject with `UNSUPPORTED_ON_TARGET`.
* #149: integer `%`, `//` and `to_base` use exact int64 arithmetic over the whole range with Python floor semantics (previously one float division, wrong above 2^53; `(// (2^53-1) -3)` was already off by one). `(% MaxInt64 10)` is 7, `(// 123456789012345678 1000)` is 123456789012345, `MinInt64 // -1` is the existing `integer overflow` (not `CONVERSION_ERROR`), and `to_base` handles MinInt64. Operands inside (-2^52, 2^52) and float operands keep the old expansion. `let` destructuring of a list of the wrong length fails with `VALUE_ERROR: destructuring expects N elements`. Still pure sugar: no opcode or capability; Go/JS still reject with `UNSUPPORTED_ON_TARGET`.
* HOWL-E2E-UX-001 UX-003: browser JavaScript fetch accepts explicit host grants without reading Node process.env. Missing grants still deny before requests; Node environment authority and exit behavior are preserved. Browser bootstrap errors preserve the original failure.
* S8/P2.1 filesystem portion: native VM and interpreter enforce repeatable `filesystem:read=<root>` and `filesystem:write=<root>` grants, with symlink containment checks. File stores require read coverage and write coverage for mutations. Coarse `filesystem` remains unrestricted; process/network scoping and generated backends remain open. Journal: `docs/journals/2026-10-06_path_scoped_filesystem.md`.
* Review C3/C7: executable VM effect-gate conformance coverage; demo decisions use escaped JSON; executor capability checks precede writes. Effects remain ordered, not atomic. Journal: `docs/journals/2026-10-05_effect_gate_conformance_demo_honesty.md`.
* Checker enforces `docs/reference/NUMERIC_CONTRACT.md`: mixed int/float `+`, `-`, `*` are valid and typed float, `/` always types float, and int/float comparisons are valid (HFREC-063). Void expressions in value position (`let`, `set`, call/print/list arguments, `append`/`map_set` values) and statically provable builtin argument mismatches (`str_split`, `str_join`, `regex_match`, `list_len`) are rejected before any backend runs (HFREC-009, HFREC-010). `parse_json` bodies must be variable names outside `web_app` (HFREC-004). Generated JavaScript keeps typed parameter names (HFREC-049). Go and JavaScript `to_int` truncate toward zero like the VM; `web_app` rejects integer literals and JSON integers outside +/-(2^53-1) instead of rounding. Wasm integer `/` fails closed. Artifact format version 2 (sorted function table, deterministic bytes) still reads version 1 artifacts; version 1 readers cannot read version 2 artifacts (see `docs/reference/artifact_compatibility.md`). New corpus: `tests/parity_stabilization/`.

### Changed
* Falsifiable harness: all 60 oracles now `reference` (zero placeholders); still scaffold, no live H1 run or PASS/KILL claim. #90 remains Partial; no HFBC/runtime change. Journal: [oracle fill](docs/journals/2026-10-06_fill_harness_oracles.md).
* Review C5: optional runner-written `--receipt` v0 JSON on both bytecode runners records artifact hash, grant, limits, instruction usage, redacted capability decisions, and exit outcome. Journal: [C5 execution receipt](docs/journals/2026-10-06_c5_execution_receipt.md).
* Review C4b: bytecode cumulative allocation accounting enforces MaxMemoryBytes (64 MiB, `--max-memory-bytes`); fetch body and exec output caps default to 10 MiB (`--max-fetch-bytes`, `--max-exec-output-bytes`). Optional `--deadline` cancels fetch/exec/sleep/model calls and checks the instruction loop. Limits raise structured `LIMIT_EXCEEDED`; AST interpreter unchanged, no C5. Journal: [C4b resource limits](docs/journals/2026-10-06_c4b_resource_limits.md).
* Review C4a: bytecode `CALL` now enforces `MaxCallDepth`, with default raised 128→1000 (shared with SPAWN_AGENT nesting), and `--max-call-depth` on `-run-bc` and `run`. Recursion fails with structured `LIMIT_EXCEEDED` instead of Go stack overflow. C4b (allocation accounting, deadline, fetch/exec byte caps) not included; AST interpreter `-run` unchanged. Journal: `docs/journals/2026-10-06_c4a_max_call_depth.md`.
* Review C1/C2: `bytecode.RequiredCapabilities`, `inspect --caps` and `-required-caps` report compact JSON without execution. `check|build --profile governed` rejects excluded constructs, outside-root imports and Go/JS targets before output. Default behavior and HFBC encoding are unchanged. Journal: `docs/journals/2026-10-05_c1_c2_required_caps_governed_profile.md`.
* `SPAWN_AGENT` body EXIT/VmExit is now isolated like RETURN and other child failures, so parents and siblings continue without a completion line for the failed child. The diagnostic includes the exit code; LIMIT_EXCEEDED still propagates. Journal: [SPAWN_AGENT exit isolation](docs/journals/2026-10-05_spawn_agent_exit_isolation.md).
* `SPAWN_AGENT` children inherit argv, stdin, and the same buffered line reader, preserving depth-first input ordering and avoiding child `read_line` nil-pointer failures. Journal: [SPAWN_AGENT argv and stdin](docs/journals/2026-10-05_spawn_agent_argv_stdin.md).
* `CONFIDENCE`, `NEURAL_CIRCUIT`, and `EPHEMERAL_CIRCUIT` now require the `network` grant on `-run-bc`, and `confidence` and `lazy_synthesize` calls require it on `-run`. Before this change they reached the local model host under an empty grant (bugs.md #57). No opcode or artifact-format change; an existing artifact that uses them needs `-allow-caps network`. Production `-compile-bc` is still AST bytecode, #90 stays Partial, and the tip-lock was not retaken. Journal: `docs/journals/2026-10-05_model_call_capability_gates.md`.
* `SPAWN_AGENT` body RETURN is now isolated like other child failures, so parents and siblings continue without a completion line for the failed child. VmExit and limits still propagate. Journal: [SPAWN_AGENT return isolation](docs/journals/2026-10-05_spawn_agent_return_isolation.md).
* `SPAWN_AGENT` supports depth-first nested task bodies with shared instruction accounting and a MaxCallDepth guard. Child failures print one diagnostic and let parents and siblings continue; limits and escaping returns still propagate. Journal: `docs/journals/2026-10-05_spawn_agent_nesting_isolation.md`.
* `SPAWN_AGENT` now executes optional `(task "desc" body...)` forms synchronously in a child bytecode VM with captured variables and shared capabilities, limits, stores, and output. Description-only tasks retain the two-line stub. Body errors propagate, and `process` denial still precedes body execution. The existing opcode now carries an integer body length. Dogfood checks body output through serialized HFBC on `-compile-bc` and `build`; production compilation stays AST bytecode, #90 stays Partial, and the tip-lock was not retaken. Journal: `docs/journals/2026-10-05_spawn_agent_task_body.md`.
* The bytecode VM executes `TASK` and `SPAWN_AGENT` instead of raising `UNSUPPORTED_CONSTRUCT`. `TASK` pushes its description string; `SPAWN_AGENT` stays gated by `process`, pops a string task, and completes cooperatively, synchronously, and in-process with two deterministic `[Swarm VM]` lines per agent. A non-string task is `TYPE_ERROR`. New dogfood `examples/swarm_dogfood/swarm_dogfood.howl` writes `.hfbc` via `-compile-bc` and `build` and runs on `-run-bc -allow-caps process`. No new opcodes, no opcode metadata change, no production `-compile-bc` flip, `-compile-hfir-bc` still rejects `spawn_agent`, #90 stays Partial, and the Assurance tip-lock `4d74dbcf9654caa05e0b1d9212b15bc5398359e3` was not retaken. Journal: `docs/journals/2026-10-05_vm_task_spawn_agent.md`.
* The bare/default path no longer falls through to `gogen`/`server.go` for leftover or unnamed roots. Named roots (`cli_app`, `http_server`, `web_app`, `wasm_app`) still write `.hfbc`. Explicit `howlframe build --target=go` is unchanged. No production `-compile-bc` flip and no tip-lock retake. Journal: `docs/journals/2026-10-05_bare_path_fail_closed_unnamed.md`.
* The legacy no-flag `cli_app` path now writes the same `.hfbc` artifact that `build` defaults to: HFIR gate, then `bytecode.CompileToBytecode`. Explicit `--target=go|js|wasm` are unchanged. This does not flip production `-compile-bc` onto lowered HFIR; #90 stays Partial, and the Assurance tip-lock `4d74dbcf9654caa05e0b1d9212b15bc5398359e3` was not retaken.
* Experimental `-compile-hfir-bc` lowers `(sleep …)` onto the existing `SLEEP` opcode. The duration edge keeps the empty name. The opcode already pops 1, pushes 0, has an empty operand list, and grants nothing. Parity with production `-compile-bc` is one identical `SLEEP` after the compiled duration child, including `sleep` nested with `if`, `while`, `for`, and `defun`. The comparison does not sleep. Production `-compile-bc` is still AST bytecode. The decision stays Defer the production flip. #90 stays Partial. No new Assurance tip-lock. Journal: `docs/journals/2026-10-03_lowered_hfir_abi_sleep.md`.
* Experimental `-compile-hfir-bc` lowers `(time_now)` onto the existing `TIME_NOW` opcode. The opcode already pops 0, pushes 1, and grants nothing. There is no data edge and no operand. Parity with production `-compile-bc` is one identical `TIME_NOW` per call and no timestamp constant, including `time_now` nested with `if`, `while`, `for`, and `defun`. The comparison does not match two live Unix timestamps. Production `-compile-bc` is still AST bytecode. The decision stays Defer the production flip. #90 stays Partial. No new Assurance tip-lock. Journal: `docs/journals/2026-10-03_lowered_hfir_abi_time_now.md`.
* Fence inventory of `main` at `ffb753b970c385aadef1a05ebaa253c9186e6dbc`. Docs only. The promote-blocker fence has 27 names. `time_now`, `sleep`, and `read_line` already have capability-free opcodes (`TIME_NOW`, `SLEEP`, `READ_LINE`) and `LowerToBytecode` has no case for them. The other 24 are a host effect, more than one opcode, or no opcode of their own. `hfirRejectedParity` is empty, and that empty list is not a production flip while the fence is non-empty. This inventory does not flip production `-compile-bc`, does not mark #90 Done, and does not retake the Assurance tip-lock `4d74dbcf9654caa05e0b1d9212b15bc5398359e3`. Journal: `docs/journals/2026-10-03_lowered_hfir_fence_inventory_ffb753b.md`.
* Readiness score of `main` at `2e5c8e98b5881d202aca7b4d138460aaab3c129d` against `docs/reference/lowered_hfir_prod_flip_criteria.md`. Verdict: flip deferred. #90 stays Partial. Docs only. `hfirRejectedParity` is empty and the promote-blocker fence is still non-empty, so that empty list is not a production flip. The score does not refresh the Assurance tip-lock `4d74dbcf9654caa05e0b1d9212b15bc5398359e3` and does not flip production `-compile-bc`. Journal: `docs/journals/2026-10-03_lowered_hfir_prod_flip_score_2e5c8e98.md`.
* Experimental `-compile-hfir-bc` lowers `(regex_match pattern text)` onto the existing `REGEX_MATCH` opcode, pattern then text. The opcode already pops 2, pushes 1, and grants nothing. The conformance suite compares that path with production `-compile-bc` on representative matches, including `regex_match` nested with `if`, `while`, `for`, and `defun`. A non-string the checker cannot prove is `TYPE_ERROR` on both bytecode compilers. `tests/parity/07_strings.howl` runs on `-compile-hfir-bc`. Production `-compile-bc` is still AST bytecode. The decision stays Defer the production flip. #90 stays Partial. No new Assurance tip-lock. Journal: `docs/journals/2026-10-03_lowered_hfir_abi_regex_match.md`.
* Readiness score of `main` at `33cb13252bc8e29f4a1bb9d58ce95a82ef6c7358` against `docs/reference/lowered_hfir_prod_flip_criteria.md`. Verdict: flip deferred. #90 stays Partial. Docs only. The score does not refresh the Assurance tip-lock `4d74dbcf9654caa05e0b1d9212b15bc5398359e3` and does not flip production `-compile-bc`. Journal: `docs/journals/2026-10-03_lowered_hfir_prod_flip_score_33cb1325.md`.
* Experimental `-compile-hfir-bc` lowers `(attr_escape text)` onto the existing `ATTR_ESCAPE` opcode. The conformance suite compares that path with production `-compile-bc` on representative text, including `attr_escape` nested with `if`, `while`, `for`, and `defun`, and on a non-string `TYPE_ERROR`. `tests/parity/13_html_escape.howl` runs on `-compile-hfir-bc`. `regex_match` stays outside the lowerer. Production `-compile-bc` is still AST bytecode. The decision stays Defer the production flip. #90 stays Partial. No new Assurance tip-lock. Journal: `docs/journals/2026-10-03_lowered_hfir_abi_attr_escape.md`.
* Readiness score of `main` at `5a229d6553588f6916f9fe4d6b596cd1e6fa0de6` against `docs/reference/lowered_hfir_prod_flip_criteria.md`. Verdict: flip deferred. #90 stays Partial. The score does not refresh the Assurance tip-lock `4d74dbcf9654caa05e0b1d9212b15bc5398359e3` and does not flip production `-compile-bc`. Journal: `docs/journals/2026-10-03_lowered_hfir_prod_flip_score_5a229d65.md`.
* `README.md` and the GitHub Pages page `docs/index.html` name experimental `-compile-hfir-bc`, the mediated host effects, the deferred production flip, tip-lock `4d74dbcf` (Overall PASS, Promote DEFERRED), and point at `docs/reference/fetch_body_bytecode_design.md` and `docs/reference/lowered_hfir_prod_flip_criteria.md`. Docs only. #90 stays Partial.
* Design spike for a later `(fetch url method body)` change on both bytecode compilers together. The note is `docs/reference/fetch_body_bytecode_design.md`. Docs only. No opcode, no capability, and no production `-compile-bc` flip. The Assurance tip-lock stays `4d74dbcf9654caa05e0b1d9212b15bc5398359e3`. #90 stays Partial. Promote stays DEFERRED. Journal: `docs/journals/2026-09-30_fetch_body_bytecode_design.md`.
* Assurance (Lain) tip-lock verdict for `main` SHA `4d74dbcf9654caa05e0b1d9212b15bc5398359e3`: Overall PASS, Promote DEFERRED, #90 stays Partial. Node on that run was v20.19.2. Logs: `evidence/howl-90-assurance-tip-lock-4d74dbcf/`. Journal: `docs/journals/2026-09-30_assurance_tip_lock_4d74dbcf.md`. Production `-compile-bc` is still AST bytecode.
* Assurance tip-lock of `main` SHA `4d74dbcf9654caa05e0b1d9212b15bc5398359e3` against `docs/reference/lowered_hfir_prod_flip_criteria.md` and `TestProdFlipCriteriaLock`. The decision stays Defer. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_prod_flip_tip_lock.md`.
* Experimental `-compile-hfir-bc` lowers `(html_escape text)` onto the existing `HTML_ESCAPE` opcode. The conformance suite compares that path with production `-compile-bc` on representative text, including `html_escape` nested with `if`, `while`, `for`, and `defun`, and on a non-string `TYPE_ERROR`. `regex_match` and `attr_escape` stay outside the lowerer. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_html_escape.md`.
* The kill, defer, and promote checklist for a future production `-compile-bc` flip onto lowered HFIR bytecode is `docs/reference/lowered_hfir_prod_flip_criteria.md`. The flip stays deferred. Experimental `-compile-hfir-bc` stays the dogfood path until the Owner authorizes a flip PR. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_prod_flip_criteria.md`.
* A differential dogfood case compiles one program that nests `env`, `read_file`, `write_file`, `mkdir`, `exec`, and `fetch` inside `if`, `while`, `for`, and `defun` with experimental `-compile-hfir-bc` and production `-compile-bc`. The suite compares an empty grant, a grant that omits `network`, and the full grant. Supported `tests/parity` files run on `-compile-hfir-bc` as well. `regex_match`, `html_escape`, and `attr_escape` fail closed. The optional request body stays off `OpFetch`. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_multi_effect.md`.
* Experimental `-compile-hfir-bc` lowers `(fetch …)` onto the existing `FETCH` opcode, URL then method, the same operand order as the AST bytecode compiler. The conformance suite compares that path with production `-compile-bc` on the `network` grant and on denial, including `fetch` nested inside `if`, `while`, `for`, and `defun`. The optional request body stays off `OpFetch`. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_fetch.md`.
* Experimental `-compile-hfir-bc` lowers `(exec …)` onto the existing `EXEC` opcode, command then arguments, the same operand order as the AST bytecode compiler. The conformance suite compares that path with production `-compile-bc` on the `process` grant and on denial, including `exec` nested inside `if`, `while`, `for`, and `defun`. `fetch` stays outside the lowerer. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_exec.md`.
* The lowered-HFIR conformance suite now runs experimental `-compile-hfir-bc` on the pure core, `env`, and `read_file` cases the lowerer already emits, and on a fixture that nests `env` and `read_file` inside `if`, `while`, `for`, and `defun`. `fetch` stays outside that lowerer. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_host_control.md`.
* A differential dogfood case compiles `write_file` and `mkdir` with experimental `-compile-hfir-bc` and production `-compile-bc`, granted and denied under `filesystem`. The nested fixture places both effects inside `if`, `while`, `for`, and `defun`. The experimental lowerer emits the existing `WRITE_FILE` and `MKDIR` opcodes. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_fs_write.md`.
* Generated Go and JavaScript mediate `(write_file)` and `(mkdir)`. An empty, missing, or non-`filesystem` `HOWLFRAME_ALLOW_CAPS` grant fails with `CAPABILITY_DENIED` before any file write or directory creation, and the denial does not include the path. The `filesystem` grant writes the file and creates the directory. The production `-compile-bc` path is unchanged. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase2e_fs_write.md`.
* A differential dogfood case compiles `tests/conformance/abi_v1/14_nested_for_if_while_defun.howl` with experimental `-compile-hfir-bc` and production `-compile-bc` and requires the same stdout, stderr, and exit. The program nests `for` with `if`, `while`, and `defun`, including a `for` inside a `for`. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_nested_for.md`.
* Experimental `-compile-hfir-bc` compiles and runs `for` with the existing `FOR_INIT`, `FOR_NEXT`, and `JUMP` opcodes. A for header's control edges are the iterable and then the body. Production `-compile-bc` is still AST bytecode after the gate. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase3d_for.md`.
* A differential dogfood case compiles `tests/conformance/abi_v1/12_nested_if_while_defun.howl` with experimental `-compile-hfir-bc` and production `-compile-bc` and requires the same stdout, stderr, and exit. The program nests `if` and `while` inside `defun` and calls that function. Production `-compile-bc` is still AST bytecode. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_dogfood_nested_control.md`.
* Experimental `-compile-hfir-bc` compiles and runs `if` with the existing `JUMP_IF_FALSE` and `JUMP` opcodes. An if node's control edges are the condition, the then-branch, and an optional else. Production `-compile-bc` is still AST bytecode after the gate. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase3c_if.md`.
* Experimental `-compile-hfir-bc` compiles and runs `while` with the existing `JUMP_IF_FALSE` and `JUMP` opcodes. A while header's control edges are the condition and then the body. Production `-compile-bc` is still AST bytecode after the gate. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase3b_while.md`.
* Experimental `-compile-hfir-bc` compiles and runs `defun`, `call`, and `return` with the existing `CALL` and `RETURN` opcodes. Production `-compile-bc` is still AST bytecode after the gate. #90 stays Partial. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase3a_defun_call.md`.
* Generated Go and JavaScript mediate `(fetch)`. An empty, missing, or non-`network` `HOWLFRAME_ALLOW_CAPS` grant fails with `CAPABILITY_DENIED` before any HTTP request, and the denial does not include the URL. The `network` grant performs the request. The production `-compile-bc` path is unchanged. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase2d_fetch.md`.
* Generated Go and JavaScript mediate `(read_file)`. An empty, missing, or non-`filesystem` `HOWLFRAME_ALLOW_CAPS` grant fails with `CAPABILITY_DENIED` before any filesystem read, and the denial does not include the path. The `filesystem` grant reads the file. The production `-compile-bc` path is unchanged. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase2c_read_file.md`.
* Generated Go and JavaScript mediate `(exec)`. An empty, missing, or non-`process` `HOWLFRAME_ALLOW_CAPS` grant fails with `CAPABILITY_DENIED` before a subprocess starts, and the denial does not include the command. The `process` grant runs it. The production `-compile-bc` path is unchanged. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase2b_exec.md`.
* Generated Go and JavaScript mediate `(env)`. An empty or non-`environment` `HOWLFRAME_ALLOW_CAPS` grant fails with `CAPABILITY_DENIED` before the variable is read. The `environment` grant returns the value. The production `-compile-bc` path is unchanged. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase2a_env.md`.
* `map_keys` order is UTF-8 byte order on the interpreter, the bytecode VM, the Go backend, and JavaScript. JavaScript no longer uses UTF-16 code-unit sort, so a supplementary-plane key sorts with the same list as Go `sort.Strings`. No new opcode and no capability change. Journal: `docs/journals/2026-09-30_dict_key_sort.md`.
* Locked the pure-versus-store capability split in docs and tests. `map_keys` grants nothing and runs under an empty grant. `store_keys` stays `database`. A `file://` store additionally requires `filesystem`. No opcode grant changed. Journal: `docs/journals/2026-09-30_capability_surface_honesty.md`.

### Added
* Review 09: offline falsifiable experiment harness and JSON broker scaffold only; no experiment results; no PASS/KILL claim; no HFBC/compiler change; #90 Partial. [Journal](docs/journals/2026-10-06_falsifiable_experiment_harness.md).
* Lowered-HFIR ABI v1 (`docs/reference/lowered_hfir_abi_v1.md`) and a conformance suite (`tests/conformance/lowered_hfir_abi_v1.json`) run by `tools/difftest` across the interpreter, the bytecode VM, Go, and JavaScript. The production compiler is still the AST bytecode path. Journal: `docs/journals/2026-09-30_lowered_hfir_abi_phase1.md`.
* `html_escape` and `attr_escape`, with `HTML_ESCAPE` and `ATTR_ESCAPE`. Both
  encode `&`, `<`, `>`, `"`, and `'` the same way (`&amp;`, `&lt;`, `&gt;`,
  `&#34;`, `&#39;`) and grant no capability. `attr_escape` is the attribute-context
  name for that encoding. A non-string fails closed with `TYPE_ERROR`. An empty
  string stays empty. Contract tests reject a handler body that interpolates an
  untrusted id into a `<script>` string or an inline handler; data attributes
  carry the escaped text and handler names stay constants.
* `req_query`, `req_header`, and `req_path`, with `HTTP_REQ_QUERY`,
  `HTTP_REQ_HEADER`, and `HTTP_REQ_PATH`. A handler can read one query
  parameter, one request header, and one `{name}` path segment. A missing
  name is an empty string. A bad receiver or name is `TYPE_ERROR`. The reads
  grant no capability. Literal routes stay on the existing mux.
* `map_keys` construct and `MAP_KEYS` bytecode instruction. It returns every key
  of a dictionary as a sorted list and requires no capability. HowlBoard could
  not iterate the keys of a record it received, so object-shaped responses had
  to be rewritten as lists. An empty dictionary returns an empty list, and a
  non-dictionary fails closed with `TYPE_ERROR`. The same sorted enumeration is
  available to the interpreter and to the Go and JavaScript backends.
* `time_now` in the JavaScript backend. It was supported by the bytecode VM and
  the Go backend but rejected as an unknown statement for `web_app` programs, so
  a browser interface had no way to read the clock and render relative times.
* `store_keys` construct and `STORE_KEYS` bytecode instruction, returning every
  record key in a native store as a sorted list. Go randomizes map iteration, so
  enumeration is sorted to keep listing deterministic. Every prior HowlFrame
  application (`kv_cli`, `todo_cli`, `task_api`, HowlBoard) had to maintain a
  parallel index record that could silently diverge from the records it indexed;
  `store_keys` removes that workaround. Requires the `database` capability, and
  `filesystem` additionally for `file://` stores.
* Runner-sealed, bounded negative map-state provenance for the internal direct
  HFIR experiment. It records completed map mutations and reads by backing-map
  identity, proves never-present versus effectively deleted keys, and fails
  closed on ambiguous wrong-key writers, forged evidence, or bounded-history
  overflow. Durable HFBC and public AST-backed execution remain unchanged.
* Internal HFIR failure-localization evidence: direct-lowering instruction
  provenance, a runner-bounded execution trace, fail-closed behavioral and
  runtime localization, and an automatically derived repair context for the
  bounded semantic-repair experiment. Durable HFBC artifacts and public
  AST-backed builds remain unchanged.
* An internal Phase-1 `HFIR -> BCProgram` lowering path that consumes semantic
  HFIR directly, with explicit operand-role normalization, deterministic
  differential artifact/VM evidence, capability consistency checks, preserved
  compile diagnostic provenance, and fail-closed
  `HFIR_BYTECODE_UNSUPPORTED` diagnostics. Public bytecode builds continue to
  use the AST compiler while the subset expands.
* `list_len` construct and bytecode instruction `OpListLen` to measure list lengths without manual loops.
* `is_nil` intrinsic to natively detect the absence of a value (e.g., a missing key in a dict) instead of string formatting checks.
* HowlFrame Repo Analyst, a deterministic five-module standalone application that
  discovers and classifies repository files, counts tests, configuration,
  entry points, and TODO/FIXME markers, emits or writes a versioned report, and
  proves its bytecode artifact runs after imported `.howl` sources are removed.
* A typed flat SSA/CFG lowering layer in `internal/ir`, with ordered basic
  blocks, explicit branch/jump/return terminators, phi nodes for control-flow
  joins and loop-carried values, source locations, and graph validation.
* Provider-neutral constrained-decoding mask plans in `internal/masking`,
  derived from semantic checker `TypeInfo` and full `checker.Analysis` output
  for downstream tokenizer/logit integrations.
* A local parser and instruction/type validator for the folded WebAssembly Text
  subset emitted by the Wasm backend, including function results, operands,
  control flow, memory access, constants, and data bounds.
* Semantic diagnostics for incompatible aggregate elements, keys, mutations,
  indexes, function arity, numeric operands, and branch layouts before IR
  lowering.
* Front-loaded shared-form shape diagnostics for malformed control-flow,
  conversion, string, collection, call, binding, and loop forms before backend
  emission.
* OpenAI model recommendations across the bug and improvement backlogs,
  matching the existing Claude/Gemini routing columns with GPT-5.6 Luna,
  Terra, and Sol tiers.
* Bounded, opt-in auto-patching for the observer. It validates a model-proposed
  `.howl` replacement in an isolated project copy, installs it atomically only
  after the configured tests pass, and then runs an explicit restart command.
* Isolated unit and subprocess integration coverage for path confinement,
  malformed model responses, test failure, atomic installation, and restart
  ordering.
* Bytecode-native in-memory store opcodes for structured records:
  `STORE_OPEN`, `STORE_PUT`, `STORE_GET`, and `STORE_DELETE`.
* Compiler and VM regression coverage for store lowering, named store
  attachment, idempotent deletion, missing-record behavior, record-copy
  isolation, and bytecode fixture execution.
* Compile-time optimization signatures through `optimize_signature` and
  deterministic `-optimization-plan` JSON, with checker metadata, transparent
  backend execution, documentation, and regression coverage.
* One authoritative, backend-independent construct-support registry in
  `internal/construct`, classifying every HowlFrame construct as `Supported`,
  `CompileTimeOnly`, or `Unsupported` for the standalone bytecode target, with
  parent-scoped sub-forms and a context-aware AST scan. A drift test parses
  `compileNode`'s own `switch head` so the registry and the compiler cannot
  diverge silently.

### Changed
* Dict values may now mix types. Dicts are the language's record literal, and the
  VM and native store both carry `map[string]any`, so a record combining strings,
  ints, lists, and nested dicts already executed correctly; only the analyzer
  rejected it. Heterogeneous dict literals and `map_set` writes now widen the
  element type to `any` through the existing `join` helper instead of reporting
  `dict value N has type X, want Y`. Key checks, target-kind checks, and list
  element homogeneity are unchanged.

* Documented the existing standalone HTTP JSON request composition
  (`parse_json ... req.body` with `try_let`), its bounded scope, and the
  JavaScript `web_app` compatibility-generation command. Added focused
  bytecode and JavaScript-generator conformance coverage for the external
  consumer request/response flow.
* Completed the HowlFrame identity cutover across the repository, compiler,
  canonical Go module, `.howl` source corpus, `.hfbc` bytecode examples, HFIR
  packages and diagnostics, machine-readable namespaces, documentation,
  website metadata and artwork, benchmarks, tools, and reference application.
* Output directories are now created consistently, and Go, JavaScript, and
  legacy WAT generation accept `-o` before or after the input path.
* Long valid `let` chains now use shared iterative traversal across AST
  preprocessing, semantic checking, and Go/JavaScript emission, with a
  2,000-binding regression covering transpilation and generated Go builds.
* Synchronized the HowlFrame language write-cost benchmark fixtures with the
  published 2026-07-30 token counts for Tasks B and C.
* Integer and string list/dictionary expressions now initialize Wasm linear
  memory with typed stores, dynamic dictionary keys compare interned string
  pointers, integer dictionary reads use typed loads, multiple aggregate
  literals receive independent aligned memory regions, and aggregate tables and
  memory page counts scale with their payloads.
* Refreshed the README and GitHub Pages content to reflect the current
  semantic checker, typed backend metadata, direct binary bytecode, and expanded
  WebAssembly Text backend scope.
* Removed stale transpiler branding and Go-only positioning from the README,
  GitHub Pages landing page, and current public docs.
* Re-scored the remaining self-healing backlog after auto-patching shipped,
  corrected the WebAssembly prototype's WAT scope, and restored the missing
  Ephemeral Neural Circuits detail section.
* `-compile-bc` now accepts `-o <file>` after the input path for exact bytecode
  output files while keeping the existing output-directory behavior.
* `-compile-bc` now fails closed on any construct the bytecode compiler cannot
  lower, reporting a `HFIR_TARGET_INFEASIBLE` diagnostic that names the
  construct, its source location, and the backlog item that owns the gap, and
  writing no artifact. Type annotations and forms consumed by earlier passes
  are classified separately and keep compiling unchanged.

### Fixed
* `for` over an expression no longer silently miscompiles in the JavaScript and
  Go backends. Both read the iterable's raw node value, which is empty for
  anything but a bound symbol, so `(for m (map_get d "missions") ...)` emitted
  `for (let m of )` and `for _, m := range {` - invalid output produced with no
  diagnostic, in a toolchain whose contract is to fail closed.
* `on_event` now terminates its statement. Automatic semicolon insertion does
  not apply before `(`, so any following top-level statement was parsed as a
  call of the `addEventListener` result.
* A `web_app`'s top-level statements are wrapped in an async IIFE. They routinely
  contain awaited calls, and a classic `<script>` has no top-level await, so
  every generated interface failed to parse in the browser. Function
  declarations remain at top level so inline handlers can still reach them as
  globals.
* Route handlers fail closed. A panic inside an `http_server` route handler wrote
  nothing to the `ResponseWriter`, so Go emitted `200` with an empty body and a
  denied capability was indistinguishable from a completed request. Handlers that
  fail before responding now return `500` with the structured `VMError` JSON
  (preserving codes such as `CAPABILITY_DENIED` and `LIMIT_EXCEEDED`), and the
  failure is reported on the VM's error stream rather than process stdout. A
  handler that already committed a response is left untouched.
* `SPAWN_AGENT` and `TASK` opcodes in the standalone bytecode VM now report a
  structured `UNSUPPORTED_CONSTRUCT` runtime error naming the opcode rather than
  panicking with `VM_INTERNAL` as an unknown opcode. Both opcodes are emitted
  by the compiler and registered in the opcode table, but are unimplemented in the
  runtime; reporting them with an explicit unsupported-construct error distinguishes
  known unimplemented constructs from internal VM crashes. For `SPAWN_AGENT`,
  capability checks for `capability.Process` precede the unsupported construct error. Covered by
  `TestVMUnsupportedConstructs` in `internal/vm/vm_negative_test.go` and
  `TestBytecodeRunSwarmFixtureReportsUnsupportedConstruct`, `TestBytecodeRunSwarmFixtureWithoutCapabilities`,
  `TestBytecodeRunWithMalformedOpcode`, and `TestBytecodeRunWithTimeout` in `howlframe_test.go`. (bugs.md #54)
* Bytecode compiler properly extracts typed parameter names in `defun` and
  `lazy_synthesize`, and skips return-type annotations in `defun` body compilation.
  Previously, parameters written with types like `((a int) (b int))` had their names
  collapsed to empty strings in the bytecode function definition, and return-type
  symbols were erroneously emitted as `LOAD_VAR <type>` instructions in the function
  body, causing runtime `undefined variable: <type>` panics. In addition,
  `tools/difftest/main.go` now dynamically verifies that exemptions for `"unsupported in run"`
  are still earned, failing if an exempt fixture passes all backends; the stale exemption
  for `test_improvement_46.howl` in `tools/difftest/manifest.json` was removed and now
  passes cross-backend differential testing. Covered by unit regressions in
  `internal/bytecode/bytecode_test.go` (`TestCompileDefunWithTypedParametersAndReturnType`,
  `TestCompileDefunAdversarialEdgeCases`), `internal/vm/regression_test.go`
  (`TestDefunWithTypedParametersAndReturnType`), and `difftest`. (bugs.md #51)
* Flags written after the positional input file are honoured instead of
  discarded. Go's `flag` package stops parsing at the first non-flag argument,
  so `howlframe prog.howl -mask-plan` set no mode flag at all, fell through to
  the default Go backend, exited 0 with no output and wrote an unrequested
  `server.go` into the working directory. `main` now resumes parsing over the
  trailing tokens with a second `FlagSet` that re-registers every flag sharing
  the identical `flag.Value`, so every flag works on either side of the input
  and anything unconsumable is reported rather than ignored. This replaces
  `outputFlagAfterInput`, which rescanned raw argv for the `-o` and `-o=`
  spellings alone, so `-o` is no longer the only flag with after-input
  handling, while keeping its position-dependent meaning (output directory
  before the input, exact artifact file after it). The `-run-bc` and `-run`
  argv contract is untouched: those modes skip the resumed parse entirely and
  still hand every token after the input to the target program verbatim, and
  writing either of them after the input is now rejected with a diagnostic
  instead of silently reinterpreting the program's arguments. The `build`
  subcommand resumes its own parse the same way, so it too accepts any of its
  flags after the source file and now rejects a stray positional or an
  undefined flag there rather than ignoring it. `-h` and `-help` after the
  input print the same usage and exit 0 just as they do before it, instead of
  becoming a `flag: help requested` diagnostic. Covered by
  `TestCLIFlagPositionRelativeToInput`. (bugs.md #52)
* `route` handlers are validated before they are indexed. `checkGoAppHandler`'s
  `case "route"` read `Children[2].Children[1]` and `Children[2].Children[2]`
  without checking that the handler was a well-formed `(lambda (req) body)`, so
  `(http_server 8080 (route "/" (lambda (req))))` crashed the compiler with
  `index out of range [2] with length 2` rather than reporting an error. The
  guard the `middleware` case already applied to its own lambda is now applied
  to `route` as well, and the middleware nested-route loop delegates to
  `checkGoAppHandler` instead of duplicating the validation, so nested routes
  are checked identically without adding duplication debt. A parameter that is
  not a symbol is now rejected too. Covered by `TestCheckRouteHandlerValidation`
  with 12 subtests across both forms. (bugs.md #50)

* `docs/archive/old_howlframe.go` is no longer counted as production Go. The
  file is a 4177-line archive of the pre-cutover monolithic implementation
  whose first line is `//go:build ignore`, so Go itself never compiled it, but
  `.slop`'s `go_production` scope (`scan_path: .`, `pattern: "**/*.go"`)
  matched it and counted 4177 lines of dead history as production source. It
  was one side of roughly 81% of the repository's duplicated windows, which
  held `go_production` at 291 active clones against a committed ceiling of
  290 and failed the required repository-hygiene gate for every governed task
  regardless of what that task changed. Renamed to
  `docs/archive/old_howlframe.go.txt`, which states a fact that was already
  true rather than adding an ignore rule or tombstone to the hygiene policy.
  `go_production` fell from 291 active clones across 41 sources to 84 across
  40, and the committed ceiling was ratcheted down from 290 to 84 to match.
  `go_tests` is unaffected at 128. Build, vet, test and `gofmt` output are
  unchanged, since the file was never in the build. (bugs.md #49)

* Fixed a severe issue where `str_split`, `str_join`, `regex_match`, `append`, `map_set`, `map_delete`, `map_get`, `list_get`, and `list_len` bytecode VM instructions relied on unsafe Go type assertions, which caused immediate uncatchable internal panics (`interface {} is ...`) instead of deterministic script errors. The VM now performs safe checks and produces structured `TYPE_ERROR` runtime errors when given unexpected types, enabling correct `try_let` interception.

* Bytecode `try_let` now resumes after its complete embedded instruction region
  instead of re-executing the final branch instruction and corrupting an
  enclosing `for` loop's operand stack.
* `-compile-bc` silently dropped every construct the bytecode compiler did not
  recognize. `compileNode`'s head switch had no `default` case, so unknown
  heads compiled to zero instructions and the resulting program ran to exit 0
  while skipping them entirely: `tests/test_advanced_control.howl` produced no
  output at all instead of `zero`/`one`/`other`. Unsupported constructs are now
  rejected before an artifact is written, and `compileNode` has a fail-closed
  backstop for callers that bypass the gate.
* `type_hints` and `type_param` had no `compileNode` case and were only handled
  by accident, through that same silent fall-through. They now have explicit
  no-op cases alongside `type_hint`.
