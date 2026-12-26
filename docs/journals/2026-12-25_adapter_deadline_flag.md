# Adapter deadline CLI (issue #175)

Both bytecode runners register the existing VM adapter duration validator. The
interop descriptor exposes the flag and its registration check recognizes custom
flag values. The runner retains ownership of options before the input path.

Consumer evidence from the CLI tests covers accepted durations including 30s,
invalid and empty values, interpreter and compiler refusal, unchanged trailing
arguments, and ordinary artifact receipts with and without general deadlines.
A locally compiled candidate passed through the shared runner produces receipts
of 1000 ms by default, 30000 ms for 30s, and 250 ms when the general deadline is
shorter. Candidate provenance is kept in memory across this test; serialized
artifacts continue to use ordinary artifact semantics.

Verification passed for `go test . -run 'Test.*AdapterDeadline' -count=1`,
`go test ./internal/hfir -run '^TestAdapterDeadline' -count=1`, and the directly
affected `TestInteropDescriptorMatchesFlagSets` test using a temporary writable
Go build cache. Existing HFIR tests cover budget enforcement, clamping and
sleep refusal. CLI tests fill the registration, receipt and argument ownership
gaps. No existing contracts were removed. Full regression is delegated to the
orchestration stage as requested. No provider calls were made.

The HowlFrame source baseline is a26290586c2ee85fdf0f26dae7321c892cb3cfbc.
The project planning revision identifies the separate HowlProject workspace.
The native review text reported no blocking findings, but its session stopped
when a sibling worktree was created concurrently. The recorded fingerprints
were reproduced with that topology change as the only difference. A separate
read-only Codex review approved the unchanged implementation and tests.
