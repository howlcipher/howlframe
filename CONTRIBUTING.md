# Contributing to HowlFrame

HowlFrame is in an experimental, evidence-driven development phase (post-v0.1).

## Post-v0.1 Development Principle

> After v0.1, HowlFrame prioritizes correctness, user-reported friction, real use cases, and evidence from dogfooding before expanding the language or runtime surface.

Before submitting new features, please open an issue describing:
- What actual problem this solves.
- Who needs it.
- What evidence says it is the bottleneck.

## Process
1. Check the [canonical project plan](#canonical-project-plan), [issues](https://github.com/howlcipher/howlframe/issues), and [bug log](bugs.md).
2. Discuss architectural changes in an issue before writing code.
3. Submit a Pull Request targeting the `main` branch.
4. Ensure all tests (`go test ./...`) and validations (`howlframe check`) pass.

Keep PRs focused and coherent. We prefer small, incremental improvements over large sweeping rewrites.

## Canonical project plan

HowlFrame's current project plan is in HowlProject. Contributors with access to
the private workspace can read its current published snapshot locally. Install
the HowlProject CLI from an authorized checkout with `pipx install .`, or replace
`howlproject` below with `python3 /path/to/checkout/howlproject.py`:

```sh
workspace=/path/to/authorized/howl-workspace
howlproject roadmap --workspace "$workspace" --published --project howlframe --format text
```

The `roadmap` command needs HowlProject 1.3.0 or later. It shows the next
action, open design decisions, bugs, features, technical debt and blockers, and
HowlProject's `docs/roadmap.md` describes how to record the result. If the
workspace is unavailable, use the issue or pull request associated with your
assignment and ask the maintainer for missing planning context before selecting
new work.

[improvements.md](improvements.md) preserves numbered historical entries and
the repository's Working Protocol during the cutover. Use those entries for
context. A historical Pending label or a proposed plan entry does not authorize
execution. Pending source entries may still be triaged into canonical proposals.
Discuss new work in the issue tracker or submit a proposal through
the canonical workspace. Use [bugs.md](bugs.md) for repository-local defect
details while its consumers are still in use.
