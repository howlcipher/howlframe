# Numbered tracker references

HowlFrame cites numbered backlog items as `improvements.md #N`. The number is a
stable identifier. This page defines what the citation means now that active
planning lives in HowlProject.

## Contract

* **Active planning.** Read the published HowlProject plan for `howlframe`. See
  [Canonical project plan](../../CONTRIBUTING.md#canonical-project-plan).
  `improvements.md` is not an intake point for new work.
* **Stable destination.** `improvements.md #N` resolves to row `N` of the
  ranked table in [improvements.md](../../improvements.md). The file is retained
  as the historical ledger of those rows, including their status text, scores,
  rationale and links. Rows are never renumbered or reused. Later work cites a
  new number only if it is added to the ledger by an approved HowlProject task.
* **Diagnostics.** The construct registry still emits `Tracker` values in the
  form `improvements.md #N`, and compile errors quote them verbatim. The wording
  of those diagnostics did not change.
* **Historical citations.** Journals under `docs/journals/`, change-log entries
  and experiment audits quote the original wording and are immutable evidence.

## Reference classes

| Class | Examples | Treatment |
| --- | --- | --- |
| Active agent and contributor reads | `README.md`, `CONTRIBUTING.md`, `.agents/prompts/work_next_item.md` | Point to HowlProject. Cut over in the contributor intake change. |
| Runtime diagnostic references | `internal/construct` `Tracker` values and the tests and reference pages that assert them | Unchanged text. Protected by `tracker_reference_contract_test.go`. |
| Source and reference-document citations | Go comments in `internal/vm`, `docs/reference/terminal_app.md`, `docs/reference/construct_coverage.md`, design notes | Unchanged. Each number must resolve to a ledger row. |
| Historical citations | `docs/journals/`, `change_log.md`, `experiments/` | Immutable. Not scanned. |

## Retirement gate

`improvements.md` must not be removed, renumbered or split while any of the
following hold. The contract test fails if the first two do. It also fails if a row number is
reused or a row's anchor stops matching its number.

1. A construct `Tracker` or another cited number would stop resolving.
2. A tracked source, test or reference document cites a missing row.
3. A long-lived branch edits the ledger. `feat/next-phase-hardening` changes row text,
   so removal on the default branch would conflict with it.
4. HowlPlane's native backlog selector still includes the file. See the
   HowlPlane consumer task in HowlProject.

## Recovery

The pinned archive of the ranked table is recorded in the private HowlProject
workspace (project `howlframe`, source `improvements.md` at
`9961a3c0cfef9445bebf3c424b7d1706c90f41af`, SHA-256
`3e61e76724e8673be1aef209556b467096fc357972d997e33e0f866d7b6f119d`; task
`cutover_improvements_references`). Reverting the change that
introduced this page restores the previous documentation. No runtime behavior
or diagnostic output depends on it.
