# AGENTS.md

This file is the primary guidance for AI coding agents working in this repository. `CLAUDE.md` re-exports it via `@AGENTS.md`.

## Required artifacts

Each entry says *when* reading it stops being optional. That trigger is the part that only exists here — the files describe their own contents.

- [`engineering/README.md`](/engineering/README.md) — the index of the engineering documents. **Read it first on arrival.**
- [`engineering/architecture.md`](/engineering/architecture.md) — how the system is built: components, test seams, the precision contract, the device rules, the measured thresholds, the assumptions everything rests on. **Read it before changing architecture, choosing a test seam, deciding what precision something runs at, or writing a migration.** Do not re-derive any of it from scratch; if something there is wrong, change it there.
- [`engineering/decisions/`](/engineering/decisions/) — one record per hard-to-reverse choice, with the options rejected. **Read the relevant record before proposing to change such a choice**, and say in the proposal which of its conditions no longer holds. A record is not edited after it is accepted: a later decision gets a new record, and the old one's status becomes `superseded by NNNN`.
- [`openspec/specs/`](/openspec/specs/) — what each capability does and how to tell it is done. **Read the spec of a capability before changing it.**
- [`openspec/changes/`](/openspec/changes/) — the tickets, one verifiable result per change. **Pick up any change whose `proposal.md` names no blocker that is still open**; OpenSpec has no dependency between changes, so each proposal says what it waits for. Completed changes live in `archive/`.
- [`engineering/handoff.md`](/engineering/handoff.md) — unfinished work that no change covers. It exists only while there is some. **Read it on arrival, and write it when such work stops unfinished.** Delete a section when its work is done.

## Change Workflow — OpenSpec (required)

**Every non-trivial change goes through the OpenSpec workflow.** This repo is
OpenSpec-initialized (see `openspec/`). Do NOT implement a feature, breaking
change, new package, or substantial fix straight into the code — drive it
through a change first:

1. **Propose** — create the change (proposal + spec deltas + tasks) under
   `openspec/changes/<change-id>/` (`openspec-propose` / `openspec-new-change`).
2. **Apply** — implement the tasks (`openspec-apply-change`).
3. **Verify** — confirm the implementation matches the artifacts
   (`openspec-verify-change`).
4. **Archive** — once the change is implemented and merged, archive it into
   `openspec/changes/archive/` (`openspec-archive-change`). **Completed changes
   must be archived, not left sitting in `openspec/changes/`.** Archiving a
   change that creates a capability leaves `TBD - created by archiving change …`
   as its Purpose; replace it in the same commit with one or two sentences on
   what the capability is for.

Every main spec must pass `openspec validate --specs --strict`, and the
GolangCI-Lint workflow runs it on every push and pull request: a Purpose of at
least 50 characters, every requirement's text before its first scenario at most
500 characters, a SHALL or MUST in each, and a scenario under each. To shorten a
requirement, split it into requirements that each state one behaviour, keep
the original header on the first so a later `MODIFIED` delta still finds it,
and keep every rule and scenario.

Trivial edits (typos, formatting, comment/doc-only touch-ups) may skip OpenSpec.
When in doubt, propose a change. The docs/changelog/skills-in-sync rule below
still applies to whatever the change touches.

`CLAUDE.md` (and `cli/CLAUDE.md`, `stats/CLAUDE.md`) are `@AGENTS.md` includes,
so this policy applies to every agent tool that reads either file.

## Acceleration (`accel`) Operating Contract

Applies to every accel-related task. It extends the OpenSpec workflow above; it does not replace it.

### Required Entry Sequence
- Before doing any accel-related work, read the open changes under `openspec/changes/` and `engineering/handoff.md` when it exists. Together they say what is in progress, what each piece waits for, and what to measure next.
- Read the decision records under `engineering/decisions/` that cover the area before proposing to change it.
- Read the named OpenSpec change before proposing implementation or writing code.

### Required Artifacts
- An open OpenSpec change holds the state, blockers and next verifiable output of its own work, in its `proposal.md` and `tasks.md`.
- `engineering/handoff.md` holds them for unfinished work that no change covers.
- `engineering/decisions/` holds every decision that outlives the change that made it.

### Planning Discipline
- The accel phase may not use umbrella proposals. One change must produce one verifiable result.
- Do not start implementation for uncovered accel scope. Missing proposal coverage means the work is out of bounds.
- Full GPU string kernels are not a deferred track any more; the change that deferred them was withdrawn on 2026-08-01. A string kernel produces new values, which the result-shape rule below places behind an explicit opt-in rather than in a later phase. Do not reintroduce the deferral.
- Preserve the fixed architecture defaults unless a new decision record under `engineering/decisions/` changes them:
  - optional `insyra/accel` package family
  - `CUDA + Metal + WebGPU native`
  - heterogeneous multi-GPU only for shardable columnar operations in v1
  - observable CPU fallback by default, strict GPU-only as opt-in

### Update Discipline
- After every milestone, blocker, or handoff, update the open change it belongs to, or `engineering/handoff.md` when no change covers it.
- When the order between changes moves, update what each affected `proposal.md` says it waits for.
- Write a decision that holds beyond one change as a new record under `engineering/decisions/`.
- Update this contract only when operating rules change.

### Accel OpenSpec Rules
- Every active accel stage item must map to one OpenSpec change.
- Every OpenSpec change must map to one milestone, named in its `proposal.md`, and one verifiable output.
- Validate changed proposals with `openspec validate <change-id> --strict` before handoff.
- Do not merge unrelated capability slices into one change.

### Handoff Requirements
Every accel handoff must include:
- current phase
- blocker status
- next verifiable output
- next OpenSpec change
- decision delta since previous handoff
- source links for critical context
- which engineering documents changed: the change itself, `engineering/handoff.md`, a decision record, `engineering/architecture.md`
- whether `AGENTS.md` changed

### How the CPU and the GPU Divide the Work

Acceleration is meant to be on by default and to change no numbers. Those two goals only hold together under one arrangement: **the GPU proposes, the CPU decides.** The device does the bulk arithmetic in `f32` and narrows the answer down; the CPU settles what is left in `float64`. Never send a `float64` result to the device and hand back what comes off it.

Whether an operation may be accelerated by default is decided by the **shape of its result**, not by how hot it is:

| Result shape | Default | Why |
| --- | --- | --- |
| A selection — which row, which index, what order | on | The device's `f32` ranking is a proposal. The CPU recomputes the shortlist in `float64` and picks, so the answer is exact. |
| Values in a type the device holds exactly — native `float32`, integers inside `int32` range, `bool` | on | Bit-identical outright; no verification needed. |
| New `float64` values — elementwise math, CCL value expressions | opt-in only | Nothing verifies them more cheaply than recomputing them, and WebGPU has no `f64`. Requires an explicit `PrecisionFloat32`. |

Implementing a selection-shaped operation:

1. The device returns the best *k* candidates per row, not the winner, plus enough information to tell when the boundary between candidate *k* and candidate *k+1* falls inside the `f32` error bound.
2. The CPU recomputes those *k* candidates in `float64` and decides.
3. Rows whose boundary is untrustworthy are recomputed against every candidate. Measured on cluster assignment this was 12 rows in 200,000, so the exact path costs almost nothing.
4. The result is asserted equal to the pure-`float64` reference, not merely close to it.

Two rules follow and are not negotiable:

- **A missing or broken device is a performance event, never a correctness one.** The verification half is a complete implementation, so no device means every row takes the full CPU path — the code that already runs for the untrustworthy rows. Every operation returns its answer whether or not a device ran; `Accelerated` and `FallbackReason` report where the work happened, not whether it worked. The exceptions are a request the caller's own terms made ineligible, and strict GPU mode, which exists to fail.
- **Do not write a kernel for an operation measurement says the device loses.** Memory-bound work — column sums, means, simple scans — stays on the CPU permanently. Measure before proposing a kernel, and record the number in the change that proposes it, or in a decision record when the measurement decides a choice.

### Implementation Constraints
- Do not silently reinterpret existing `DataList.Map(func...)` or `DataTable.Map(func...)` as GPU kernels.
- Keep accel runtime opt-in and package-scoped until the relevant OpenSpec changes are implemented and approved.
- Treat Apple shared-memory residency separately from discrete VRAM in specs and docs.
- Keep CLI/DSL exposure aligned with the named accel change; do not implement commands outside validated proposal scope.

## Commands

```bash
# Run all tests
go test ./...

# Run tests for a specific package
go test ./stats/...
go test ./isr/...

# Run a single test by name
go test -run TestFunctionName ./path/to/package/...

# Build the CLI binary
go build -o insyra ./cmd/insyra/

# Run the CLI REPL
go run ./cmd/insyra/

# Lint (CI uses golangci-lint; it also fails on a file gofmt would change)
golangci-lint run

# Vulnerability check (CI uses govulncheck)
govulncheck ./...
```

## Dependency Refresh Before a Release

Dependencies move on their own schedule; ours is the release. **Before `dev` is merged into `main`, refresh every dependency to the newest version that leaves the `go` directive in `go.mod` unchanged.**

- Do it as its own change, ahead of the release commit, so a bump that misbehaves is visible on its own and can be reverted without touching the release.
- Verify with `go build ./...`, `go test ./...` and `govulncheck ./...`, and check every module in `go.mod` against GitHub's advisory database (`gh api graphql` with `securityVulnerabilities(ecosystem: GO, package: …)`).
- **Never move a module into a vulnerable range.** Stop at the newest version outside every range.
- **Never let a bump raise the `go` directive.** The minimum-Go promise to downstream users is a separate, explicit decision. Stop at the newest version that keeps the current directive.
- **A bump that changes what insyra returns is not part of the refresh.** If updating a module changes a result or an output insyra produces, stop at the newest version that changes nothing and record the difference. The update then lands as its own change, with its changelog entry, so the behaviour change is reviewed and announced rather than carried in with a version bump.
- Move `GO_IMAGE` in [.github/workflows/container.yml](.github/workflows/container.yml) to the digest of the newest `golang:<version>-trixie` whose Go is at least the `go` directive; the release's container build fails otherwise.
- Anything held back — its newest version needs a newer Go, is inside an advisory, breaks the build or a tool CI depends on, or changes what insyra returns — goes into the Follow-ups below with the reason, the way `chromedp` is.

Why this is a rule and not a habit: dependencies only moved when Dependabot filed an alert, which means the graph only moved once something was already broken, and the fix was taken under time pressure. Dependabot also reads the default branch, so an alert raised against a released version stays open until the next merge to `main` no matter how quickly it is fixed on `dev`.

## Key Conventions

- Column indexing is Excel-style alphabetic (`"A"`, `"B"`, `"AA"`), not numeric, for `GetCol`/`UpdateCol` etc.
- `GetRowIndexByName` returns `(-1, false)` when not found — always check the boolean, because `-1` is also a valid "last element" index in many `Get` methods.
- Thread safety is on by default via the actor model. `Config.Dangerously_TurnOffThreadSafety()` exists but is explicitly discouraged; `Config.TurnOnThreadSafety()` turns it back on without resetting other settings.
- **Names that depart from Go convention on purpose.** Ruled by the owner on 2026-10-12 (#212). Do not raise them again in a review.
  - **Getters keep the `Get` prefix** and pair with a `Set…` setter (`GetName`/`SetName`, `GetLogLevel`/`SetLogLevel`). Effective Go drops `Get` from field getters, but the module has more than a hundred exported `Get…` names. Dropping the prefix would break almost every caller for no change in behaviour. A new getter follows the library: `Get` plus the setter's noun (`GetUseColoredOutput` for `SetUseColoredOutput`).
  - **`Dangerously_TurnOffThreadSafety` keeps its underscore.** A name that looks wrong is the warning. Naming linters report only the declaration, never a caller.
  - **`isr` keeps both `Of` and `From`** on `DL` and `DT`, an exception to the one-name rule, after Java's `List.of` (list the elements) and Rust's `From::from` (convert what you have).
  - **`isr`'s `Push` is not a second name.** `dl.Push` is `Append` returning the isr list so the chain continues, which `Append` cannot do without the isr list leaving `IDataList`. `dt.Push` adds rows or columns depending on the type it is given.
  - Column conversions use the library's two nouns: an index is the Excel-style letters (`"AA"`), and a number is the 0-based position (`ColIndexToNumber`, `ColNumberToIndex`, `GetColIndexByNumber`).
- **Log at Info only what the return value does not say.** Ruled by the owner on 2026-10-13 (#215). An Info line is for a guess the library made about the data (an encoding it detected), a change made outside the call's own result (a column `ToSQL` added to an existing table), the progress of a long operation (`nn.Sequential.Fit`'s epochs, preparing the Python environment), or a switch changing state (acceleration, thread safety). Never log a line that only confirms success: a nil error already says the file was saved. The default level stays `LogLevelInfo`, because the lines that remain are the ones a user needs to see; a program that wants only warnings calls `SetLogLevel(LogLevelWarning)`, and one with its own logging calls `Config.SetLogger`.
- **Every enum whose underlying type is an integer has `String()`.** A known value prints its constant's name, an unknown one prints `TypeName(n)`, and an error that reports an enum value formats it with `%v`, never `%d`.
- `AtomicDo` serializes access to ONE instance (same-instance nesting is safe, e.g. `Stdev`→`Var`). To read/operate on MULTIPLE instances atomically, use `insyra.AtomicDoAll(func(){...}, a, b, ...)` — it locks all given DataList/DataTable instances together in a deadlock-free order. Do NOT nest `AtomicDo` on a *different* instance inside a callback: that inner call runs WITHOUT locking the other instance and can race a concurrent mutation. (`engine/atomic.AtomicDoN([]*Actor, f)` is the same primitive for arbitrary user structs holding an `*atomic.Actor`.)
- Error handling uses an instance-level `Err()` pattern rather than returning errors from every method (check `.Err()` after chained calls; `PopErr()` reads and clears it). Wrapper packages such as `isr` record their failures through the exported `SetErr(packageName, funcName, msg, args...)`.
- Use the `isr` package for convenient syntax and the root `insyra` package where performance matters: some `isr` constructors convert or copy their input (building a table from lists measured about 9x slower than `insyra.NewDataTable`), while methods called through the wrapper cost almost nothing extra.
- **One JSON library: `github.com/goccy/go-json`.** Every non-test file reads and writes JSON through it, imported as `json "github.com/goccy/go-json"`; `golangci-lint` (depguard) fails on `encoding/json` or another JSON library outside tests. Tests may import `encoding/json`, and should where it is the independent reference insyra's output is checked against. The library is chosen for speed and must behave like `encoding/json`, which the `json-codec-conformance` spec pins.
  - **When a faster library turns up, switch everything to it.** Measure it against the current one with `go test -run '^$' -bench BenchmarkJSONPaths -count 5 .` (best run of each). If it is faster and passes every `json-codec-conformance` test without settings that depart from `encoding/json` (unsorted map keys, no HTML escaping and the like), move every non-test file to it in one change, name it here and in `.golangci.yml`, and record both libraries' results in that change.
- **A fix is not verified until the test covering it has been shown to fail without it**, and a claim about code is not established until the code has been read. A handoff summary is not a source: a false premise taken from one once reached three commit messages and a review brief.
- **Do not ship a control that provably cannot change the answer.** Measure an option's effect before adding it; a positive-class option for `ROCAUCMetric` was withdrawn because naming the other class swaps the label and the score column, and the two cancel exactly.

## Docs, Changelog & Skills Must Stay in Sync

Docs and the changelog are part of a change, not a follow-up. A feature is not done until they are updated in the **same** change. The agent skills follow a different rule: they change only when what they teach does, as described below.

**When adding a new package:**
- Create its doc page `Docs/<pkg>.md` (follow an existing page such as [Docs/finance.md](Docs/finance.md) / [Docs/stats.md](Docs/stats.md) for structure).
- Add a row to the package table in **both** README entry points — `## Packages` in [README.md](README.md) **and** `## 套件` in [README_TW.md](README_TW.md) — linking to `/Docs/<pkg>.md`.
- Update the docs index [Docs/README.md](Docs/README.md) (the docsify home). `Docs/_sidebar.md` is generated — don't edit it by hand.
- Register the package in [allpkgs/allpkgs.go](allpkgs/allpkgs.go).

**When adding or changing any feature (new or existing package):**
- Update the relevant `Docs/*.md` page(s) to match the new/changed API.
- API and command details belong in `Docs/` (and, for the CLI, in each command's `Usage`, `Forms` and `Examples`), never in the agent skills. The skills teach principles, the mental model and where to find documentation; update one only when a principle, a workflow or a documentation location changes. See [Agent Skills](#agent-skills).
- When the change touches the CLI/REPL or the DSL, update the CLI (`cli/`) and its doc [Docs/cli-dsl.md](Docs/cli-dsl.md).

**When the change is visible to someone using the library or the CLI:**
- Add an entry under `## Unreleased` in **both** [CHANGELOG.md](CHANGELOG.md) and [CHANGELOG_TW.md](CHANGELOG_TW.md), in the same change. Under the OpenSpec workflow this belongs in the change's own `tasks.md` — never as a follow-up, and never written from memory at release time.
- Group entries under the same package headings the release notes use (`### Core`, `### CLI`, `` ### `stats` ``, …), one level deeper than a release note so that promoting `###` to `##` at release time produces the release note as-is. Append to the end of a package section rather than the top.
- Mark breaking changes the way past release notes do.
- Skip the entry when nothing user-visible changed: internal refactors, tests, formatting, assets, dependency bumps with no behavioral effect, and OpenSpec bookkeeping.
- At release time, rename `## Unreleased` to the version number in both files and open a fresh empty `## Unreleased` above it.
- Before that rename, run `git diff v<previous> -- CHANGELOG.md CHANGELOG_TW.md` and check that only `## Unreleased` changed. A merge between the release lines can put new entries under an already released version, where nobody reads them as new.
- Also at release time, bump `Version` in [version.go](version.go) in the same change — the startup banner and the CLI `version` command read it, and it does not follow the changelog on its own (v0.3.1 nearly shipped with the banner still saying v0.3.0; it was caught at the PR, not by any check).
- Archive every OpenSpec change whose work is in the release on `dev` before the release branch is cut. `openspec/changes/` on the release branch holds only work that is not in it.
- Release only when every CI check is green, on the release PR and on the `main` merge commit it produces. A red check blocks the release until it is fixed or excluded by its own change, including one that fails on every branch.
- Publishing the release builds its container image (`Docs/container.md`). Confirm the `Container image` workflow passed and `ghcr.io/hazelnutparadise/insyra` is public; a package's first push is private until changed in the organisation's package settings.
- A release is always named with both the series name and the version number — "Huashan v0.3.1", never a bare "v0.3.1" — in the GitHub Release title and anywhere else the release is announced. The series name comes from `VersionName` in [version.go](version.go) and changes only when a new series starts.

Keep the English ([README.md](README.md), [CHANGELOG.md](CHANGELOG.md), `Docs/`) and Traditional-Chinese ([README_TW.md](README_TW.md), [CHANGELOG_TW.md](CHANGELOG_TW.md)) docs in lockstep — never update one side without the other.

## Agent Skills

[skills/insyra/](skills/insyra/) — for AI agents writing Go code with Insyra.  
[skills/use-insyra-cli/](skills/use-insyra-cli/) — for AI agents working through the CLI, the REPL, `.isr` scripts or the Go DSL.

A skill is installed into an agent's environment and outlives the version it came from, so it teaches what does not change between releases: when to reach for Insyra, how to think about it, the conventions that hold across it, how to verify a result, and how to find the exact API for the version in use (the module's own `Docs/`, `go doc`, `insyra help`). It does not list functions or commands, and it has no reference files that repeat `Docs/`. A detail a skill used to carry lives in `Docs/`; before removing anything from a skill, make sure `Docs/` holds it (`agent-skills` spec).

## Working across `dev` and `0.4`

How changes move between the two release lines, through CI, review and OpenSpec.

- **The Codex PR reviewer does not always start by itself.** Comment `@codex review` once per head commit, and gate a merge on its summary comment showing the review completed with no unresolved findings for the current head SHA, not on older inline comments, which stay listed after a fix.
- **On `dev`, an exported function that must report more keeps its contract and gains a sibling.** Making an existing function return an error where it used to succeed is a breaking change: `cli/env.Manager.SaveVariables` returns the variables it left out, while `SaveState` still fails only when the file was not written.
- **A single `dev` fix needed on `0.4` goes over with `git cherry-pick -x`, not a full `dev` merge.** Run `git merge-tree --write-tree --name-only origin/0.4 origin/dev` before and after, and put any 0.4-only follow-up on `dev` as well, so the next `dev`→`0.4` merge does not conflict.
- **Merge `dev` into `0.4` with `-s ours`, then replay the dev-only commits one by one with `git cherry-pick -x`**, adapting each to 0.4's rules (`Name(...)` selectors, sticky `Err()`, never panic, refuse unknown encodings) and keeping archived OpenSpec directories as 0.4 has them. A plain merge brings 0.3.x compatibility code back through clean auto-merges.
- **`Closes #n` in a commit on `dev` or `0.4` does not close the issue**, because the default branch is `main`; close it with `gh issue close` after pushing.
- **`main` is guarded by the repository ruleset "Protect main"**: no deletion or force push, a PR with 0 approvals, and nine required checks (Tests on ubuntu, macOS and windows, GolangCI-Lint, OpenSpec strict validation, Vulnerability Scan, Cross-language and round-trip verification, Slow KNN parity gate, Slow clustering parity gate). A CI job added or renamed that must gate a release goes into the ruleset's required checks in the same change; when writing the ruleset through the API, set `require_extra_approval_for_unattributed_changes` to false explicitly, because it defaults to true and can block a sole maintainer.
- **A 0.4 fix ported to `dev`, even unchanged, gets an adversarial review with probes run against `dev`**: such reviews have found defects inside the 0.4 fixes themselves.
- After `openspec archive`, stage `openspec/changes/<id>`, `openspec/changes/archive` and `openspec/specs/<cap>` by name: `git add -A openspec/changes` also stages every other change in progress.
- Before deleting a branch, confirm it is merged: it is an ancestor of `origin/main`, `origin/dev` or `origin/0.4`, or a merged PR's `headRefOid` equals its tip (squash merges); list the verified names first and pass them literally.
- A change that lands on both lines is archived on each line, and the Purpose archiving leaves as `TBD` is rewritten on each.
- **A fixed Codex review finding stays unresolved until its thread is resolved**: reply on the thread, resolve it with the GraphQL `resolveReviewThread` mutation (`gh api graphql`), then check that every `reviewThreads` entry is `isResolved` and that the Codex review state's commit SHA equals the head. Give each finding a regression test that fails without the fix.
- After resolving a conflict between two Follow-ups added at the top of the list, check that every `###` entry still ends with its `- **Status**:` line: the shared trailing Status line sits outside the conflict hunk, so keeping both sides leaves the first entry without one.
- To wait for CI on a push, poll `gh run list --limit 30 --json headSha,name,status,conclusion` and filter on the head SHA: `--branch` and `--commit` have returned only older runs, so a poll on them never ends.
- Before listing a capability under New Capabilities in a proposal, check whether `openspec/specs/<name>/` exists; if it does, write `MODIFIED` requirements, because `openspec archive` silently appends `ADDED` ones to the existing spec and can leave it contradicting itself.
- For work that reads another line's files over hours (a port between `dev` and `0.4`), pin the source to a commit SHA rather than `origin/<branch>:path`; other sessions push to both lines meanwhile, and a moving ref silently returns newer content.
- After rebasing onto a branch others moved, find your own commit with `git log --format="%H %s"` filtered by your change id or subject, never by `HEAD~N`, before citing its SHA in an issue or commit message.
- When a PR conflicts in `CHANGELOG.md`/`CHANGELOG_TW.md` after a sibling PR merged, put both sides' entries under the package heading that already exists in `## Unreleased`, never a second heading of the same name (`TestChangelogUnreleasedLayout` fails on one), and expect CI to rerun. A `dev` to `0.4` cherry-pick touching `NewTape` conflicts in `nn/autodiff.go` because `0.4`'s records an error for more than one seed; keep that.
- The README H1 tagline is the series slogan (`# Insyra - <slogan>` in `README.md` and `README_TW.md`), and the READMEs never name the series; a new series changes `VersionName` in `version.go` and both taglines.
- When a cherry-pick of a README section move between `dev` and `0.4` conflicts, take the target line's `README.md`/`README_TW.md` and redo the move with a line-based script that asserts the multiset of lines is unchanged, rather than hand-merging hunks: the two lines word some sections differently.
- A `0.4` change that only implements what the v0.3 documentation already described is ported to `dev` directly, even when it changes a v0.3.2 result: the documented behaviour is the contract, and the old result was the defect.
- Design a new public API or name with concrete call examples, show them to the owner and get approval before implementing it; abstract lists and signature dumps are not a design. A technical choice cites literature or an industry convention, and a choice with neither is not made.
- To find CI runs for a commit, list `gh api "repos/HazelnutParadise/insyra/actions/runs?per_page=40"` and match the `head_sha` prefix; never take an empty `head_sha`-filtered result as 'no runs', since the filter can return nothing for many minutes after the runs finished.
- Run the OpenSpec CLI as `npx --yes @fission-ai/openspec@1.14.1`, the version the OpenSpec strict validation job pins; the npm package named `openspec` is an unrelated one.
- A `MODIFIED` requirement in a spec delta keeps every scenario name the main spec has, with new content where needed; `openspec validate --strict` refuses one that drops a scenario. To drop one, use `REMOVED` plus `ADDED`, or `RENAMED` FROM/TO followed by `MODIFIED` under the new name.
- GitHub auto-merge is off for this repository: merge a PR by hand with `gh pr merge --merge` once its checks pass, and never squash or rebase a `dev` to `0.4` merge PR, whose history must survive.
- Before handing back a port between `dev` and `0.4`, probe the behaviour the ported code changes against the base branch (nil versus receiver, copy versus alias, where a sheet lands, locking), not only the test suite; green build, test, race and lint runs still let breaking changes through.
- Before reviewing or merging a fix or performance PR, run `gh pr list --state open` and compare file lists for another PR on the same files; keep one and close the other.
- When the `macOS-latest` leg of the Test workflow fails after about 15 minutes with no log, read `gh api repos/HazelnutParadise/insyra/check-runs/<job id>/annotations`; "The job was not acquired by Runner of type hosted" means GitHub never got a runner, not a code failure, so rerun with `gh run rerun <run> --failed`.

## Known pitfalls

Code traps that have already cost a fix once. Each line is the condition, then what to do.

- **`ReadSQL` puts raw `[]byte` cells in a table.** `convertSQLValue` keeps every binary column (`isBinaryColumn`: BLOB, BYTEA, BINARY, VARBINARY and the MySQL BLOB sizes) as `[]byte`, so a change to how cells are compared, hashed or displayed must handle uncomparable cells that arrive through an ordinary read, not only through `Append`.
- A package page's H1 is `# [ pkg ] Package`: `tools/gendocs` (`titleFromFile`) copies the first `#` heading verbatim into the generated sidebar.
- A module that is required but never imported is neither compiled nor does its `go` directive constrain the build; when weighing such a dependency, count its graph visibility (`go list -m all`, Dependabot, dependency review) and CI upkeep, not binary size or minimum Go.
- To list every caller of a method before deprecating it when another type shares its name, rename it temporarily and compile each package with `go test -c -gcflags=-e -o /dev/null ./pkg/`, then restore it with `git checkout`: `go vet` stops at 10 errors per package.
- A test of a deprecated name goes in the package's internal test package, as `datafetch/deprecated_names_test.go` (`package datafetch`) does: staticcheck SA1019 reports a deprecated insyra name only when it is used from another package.
- **A coverage change for a package with no tests is planned with a fix change beside it**: so far every package at 0% coverage held a real defect that its first test found.
- A test that pins exported return types names them as struct fields filled from the constructors, not `var _ func(...) *T = Ctor` (staticcheck QF1011) or `[]*T{&T{}}` (gofmt's simplify); check with `gofmt -s -l`.
- **A builder that adds columns from a map iterates its keys in sorted order**: Go's map order changes between runs, and so would the column order.
- **CCL's `date - date` produces `time.Duration` cells**, so anything that serialises or type-switches cells handles `time.Duration` as well as `time.Time`.
- A test that re-runs the test binary as a child passes it `-test.gocoverdir` and `GOCOVERDIR` when `testing.CoverMode() != ""`, and neither otherwise: under `go test -coverprofile`, which the macOS CI leg runs, a child whose TMPDIR is missing dies with `error setting GOCOVERDIR`, and a binary built without coverage refuses the flag.
- After methods in a file are rewritten in place, diff the file's exported functions before and after (`grep '^func' <file> | sort` against the same from `git show HEAD:<file>`): a per-method review does not notice a deleted method that sat between rewritten ones.
- `tools/gendocs` rewrites `<dir>/index.html`, `_navbar.md`, `docs.css` and `logo.webp` in place besides the sidebar; to see its effect, run it on a copy of `Docs/` in a scratch directory, not on `./Docs`.
- When a Go doc comment shows text with two single quotes in a row (CCL's `'it''s'` escape), put it in an indented preformatted block, as `internal/ccl/ccl_tokenizer.go` does; `gofmt` rewrites `''` in ordinary comment text into a typographic right double quote.
- Before converting a `float64` to `int`, `int64` or `time.Duration`, check it is in range with the upper bound written as `< 2^63` (not `<= float64(math.MaxInt64)`, which rounds up to 2^63): Go leaves an out-of-range conversion undefined, amd64 gives `MinInt64` and arm64 saturates, so the result differs by platform. Test such code on amd64 as well as arm64.
- `local/` is gitignored but inside the module, so `go build ./...` and `go vet ./...` compile any `.go` file left there; delete probe programs in `local/` before changing an exported signature, or every later build fails on them.
- To read or copy an `IDataList` you were handed, use the `*DataList` its `AtomicDo` hands over, or `AppendDataList`; never rebuild it with `NewDataList(dl.Data()...)`, because the constructor flattens every slice cell into several values.
- In a test, put `return` after `t.Fatal`/`t.Fatalf` in an `if err == nil` branch when the next line calls a method on `err` (such as `Err()` or `PopErr()`'s `*ErrorInfo`): `ErrorInfo.Error` has a value receiver, so the call dereferences the pointer and CI's staticcheck SA5011 reports it.
- `ToSQL` with `Replace` keeps DROP and CREATE in one transaction on SQLite and PostgreSQL and uses a staging table with `RENAME TABLE` only on MySQL; do not move SQLite to a rename swap, because SQLite rewrites dependent views to follow `ALTER TABLE ... RENAME TO`.
- A SQLite test that uses more than one pooled connection opens a file database with `?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)` (`newFileSQLite` on `0.4`), never `:memory:`, which is a separate database per connection; without the busy timeout a statement after a cancelled transaction fails with `SQLITE_BUSY`.
- Never derive a random seed from floating-point results (a hash of loadings, a sum): they differ in the last bits between amd64 and arm64, so each platform draws unrelated values; use a fixed or caller-given seed.
- A test that reads a text file from the repository (a changelog, a doc, a spec) normalises `\r\n` to `\n` before comparing lines: the Windows leg of the Test workflow checks files out with CRLF endings, and an exact line match such as `line == "## Unreleased"` then never matches.

## Follow-ups

Out-of-scope issues discovered during development, waiting for a decision. Delete an entry once it is resolved.

### [2027-01-02] — `go-yfinance` held at v1.8.0
- **Where**: `go.mod`, `github.com/wnjoon/go-yfinance`, reached through `datafetch`'s Yahoo Finance client
- **What**: v1.9.0 changes what insyra returns, so it was left out of the 0.3.7 dependency refresh. The financial statements request many more rows (income statement 103 keys, balance sheet 149, cash flow 123) and fill rows Yahoo now leaves empty, the calendar, holder and option expiration dates are UTC instead of local time, and the calendar and insider-holder structs gain a field. The UTC dates fix option expirations a day early west of UTC. Neither version has a GitHub advisory.
- **Suggestion**: take it as its own change with a changelog entry, checking the columns and dates of `Calendar`, the holder tables, `Options`, `OptionChain` and the three statements against v1.8.0. It also adds the earnings call that `YFTicker.Earnings` reports as unsupported.
- **Status**: pending

### [2027-01-02] — `go-runewidth` held at v0.0.31
- **Where**: `go.mod`, `github.com/mattn/go-runewidth`, which lays out the columns `Show` and `String` print
- **What**: v0.0.32 and later move from the Unicode 17 width tables to Unicode 18. Measured on 2027-01-02, `RuneWidth` differs between v0.0.31 and v0.0.34 for 1,030 code points, 990 of which are now two columns wide, so a table holding one is padded differently.
- **Suggestion**: take it as its own change with a changelog line.
- **Status**: pending

### [2026-11-29] — the rebalancing constraints reach neither MaximumSharpe nor the CLI
- **Where**: `quant/portfolio_rebalance.go` `resolveRebalance`; `cli/commands/quant.go`, the `quant portfolio` command
- **What**: #708 added costs, turnover, net, gross, long and short exposure and linear equalities to `OptimizePortfolio`. `MaximumSharpe` refuses them with an error, and the CLI command sets none of them. Linear inequalities other than those caps (a sector cap) are not expressible either.
- **Suggestion**: `MaximumSharpe` under linear constraints is the homogenised problem of Cornuéjols and Tütüncü (*Optimization Methods in Finance*), which the interior-point solver can take; it is undefined at `NetExposure` 0, so refuse that case. The CLI needs flags for each field. An `Inequalities` field (A w ≤ b) would be additive.
- **Status**: pending

### [2026-11-29] — the container's GPU passthrough is not checked on a GPU host
- **Where**: `Dockerfile`, `Docs/container.md`
- **What**: `release-container-image` was archived for 0.3.6 with this check still open. The image installs the Vulkan loader and Mesa drivers and `Docs/container.md` describes `--gpus all` for NVIDIA and `--device /dev/dri` for AMD and Intel, but no Linux host with a GPU has run the image, so whether `accel` sees the card inside it is not measured. Without a GPU the CLI runs on the CPU, as documented.
- **Suggestion**: on a Linux host with an NVIDIA card, run `docker run --rm --gpus all ghcr.io/hazelnutparadise/insyra:0.3.6` with a command that prints `accel.devices`, and the same with `--device /dev/dri` on an AMD or Intel card; correct `Docs/container.md` with what is seen.
- **Status**: pending

### [2026-11-29] — the gogpu modules held at the versions the GPU suites were run on
- **Where**: `go.mod`, `github.com/gogpu/wgpu` v0.34.5, `github.com/gogpu/naga` v0.20.4, `github.com/gogpu/gputypes` v0.8.0, `github.com/gogpu/gpucontext` v0.31.3, `github.com/go-webgpu/goffi` v0.6.7 and `github.com/go-webgpu/webgpu` v0.5.5, reached through `accel`
- **What**: the dependency refresh for 0.3.6 left them where they were. `gogpu/wgpu` v0.35 no longer has the package `hal/allbackends` that `accel/internal/wgpu` imports, so `go get -u ./...` fails, and v0.34.15, the newest v0.34, requires `naga` v0.21.12. Every device result is asserted bit for bit against the host on the M3 and the GT 1030, and the Vulkan fixes of 0.3.6 depend on `naga` v0.20.4, so a newer compiler or backend has to pass those suites on both machines before it ships. None of the six modules has a GitHub advisory. Held again for 0.3.7 on 2027-01-02, for the same reason.
- **Suggestion**: take `wgpu` v0.34.15 with `naga` v0.21.12 first, run `INSYRA_ACCEL_GPU_TESTS=1 go test ./accel/... ./nn/...` on the M3 and on the GT 1030, then port `accel/internal/wgpu` to v0.35 as its own change.
- **Status**: pending

### [2026-11-28] — `gorilla/websocket` pinned to an untagged commit for an advisory
- **Where**: `go.mod`, `github.com/gorilla/websocket`, reached through `datafetch`
- **What**: v1.5.3, the newest tag, is inside GO-2026-6278; the fix is only in commit `d67f41855da4` (2024-07-01), so `go.mod` names `v1.5.4-0.20240701034025-d67f41855da4`. The same refresh took `gobwas/ws` to v1.5.0 (GO-2026-6940). The Vulnerability Scan job went red on every branch on 2026-11-27; with these, govulncheck reports no affected module, and `go.mod`'s `go` directive is unchanged.
- **Suggestion**: move to the next tagged release of `gorilla/websocket` as soon as one exists and drop this entry.
- **Status**: pending (a pseudo-version is a decision for the owner: it trades a tagged release for a fix)

### [2026-11-07] — the cross-entropy kernels still run each array in one launch
- **Where**: `accel/internal/wgpu/softmax_ce.go`, `accel/internal/wgpu/soft_ce.go`
- **What**: Windows resets a GPU whose dispatch runs about two seconds. `accel-split-elementwise-launches` split the elementwise resident kernels in `resident_kernels.go` into bounded launches after a GT 1030 lost the device on a 16.8-million-element `tanh`, but the cross-entropy kernels were left whole: their per-element kernels (`rounded-ce-exp`, `rounded-soft-u`, the distillation ones) run the fixed-point exp or log over `rows × classes` in one launch, and their per-row kernels loop over every class in one invocation. On the M3 the fixed-point `exp` takes 1.40 s for 2^24 elements, so a batch of 1,024 rows over a 16,000-class vocabulary is already near the limit on a card a few times slower. Not measured on a large vocabulary.
- **Suggestion**: give the per-element ones a `base` word and launch them through `runElementwise` with `fixedLaunchSpan`; split the per-row ones by rows with a span chosen from rows × classes. Measure on the GT 1030 with a large vocabulary first.
- **Status**: pending

### [2026-10-31] — resident writes are settled by hand until gogpu/wgpu#371 is fixed
- **Where**: `accel/internal/wgpu/resident.go` `settleWriteLocked`, and its callers in `custom.go`, `matmul.go` and `resident.go`
- **What**: gogpu stages `Queue.WriteBuffer` into a copy ahead of the next submission and emits a barrier after it only for vertex, index, uniform or indirect buffers, so on Vulkan a write to a storage buffer and the kernel or readback after it are unordered (measured on a GT 1030: `Zero()` followed by a readback returned the old words in 3 of 20 runs). `settleWriteLocked` completes the write before anything else uses the buffer. Upstream this is gogpu/wgpu#371, still open on 2026-10-31.
- **Suggestion**: when #371 is fixed in a gogpu/wgpu release, take it, drop `settleWriteLocked`, and rerun the GPU suites on the GT 1030 and the M3.
- **Status**: pending (waits on upstream)

### [2026-10-21] — device tensors live on one card per process
- **Where**: `accel/internal/wgpu/wgpu.go` `open`, `accel/resident.go` `ResidentDevice`, `nn/device_tensor.go` `To`
- **What**: the WebGPU backend opens the adapter WebGPU names as its default and has no way to be told which one. `accel.DefaultDevice` returns the first device of the session's list, which on a host with several cards may not be that adapter, and `Tensor.To(device)` uses the `Device` only as a label. Operands on different devices are refused, so nothing runs wrongly, but a program cannot choose a card. `Config.Devices`, `PreferredDevices` and `INSYRA_ACCEL_DEVICES` narrow what is discovered, not where tensors are placed. Only a single-card host has been available to test.
- **Suggestion**: one WebGPU handle per adapter, buffers and queues per handle, `To(cards[i])` choosing the card, and a gated multi-card test on a host that has two. Data-parallel training across cards (gradient synchronisation) is a separate, larger change.
- **Status**: pending

### [2026-10-17] — remove `py.RunCodeWithTimeout` in 0.4
- **Where**: `py/py.go`
- **What**: `RunCodeWithTimeout` is marked Deprecated on this line (`RunCodeContext` with `context.WithTimeout` is the same call). `0.4` has no such function.
- **Suggestion**: delete it when this line is merged into `0.4`, together with its test `TestRunCodeWithTimeoutKeepsItsMeaning`.
- **Status**: pending

### [2026-10-10] — `chromedp` held at v0.16.0
- **Where**: `go.mod`, `github.com/chromedp/chromedp` and the `cdproto` it requires, reached through `github.com/go-echarts/snapshot-chromedp` v0.0.5, which `plot.SavePNG` uses
- **What**: v0.16.0 is the newest `chromedp` insyra can take. v0.17.0 through v0.19.1 declare `go 1.27`. v0.20.0 and v0.20.1 declare `go 1.25` but change `chromedp.Run`, `FullScreenshot` and the query options to a generic API, so `snapshot-chromedp` v0.0.5, its newest release, no longer compiles (`too many arguments in call to chromedp.Run`, `undefined: chromedp.ByQuery`). Measured on 2026-10-10: a bar chart saved through `plot.SavePNG` with `chromedp` v0.12.1 and with v0.16.0 produced byte-identical PNGs. Checked again on 2026-11-29 for the 0.3.6 refresh: `chromedp` v0.24.0 still does not compile with `snapshot-chromedp` v0.0.5, still its newest release. Checked again on 2027-01-02 for 0.3.7: the same with `chromedp` v0.25.0.
- **Suggestion**: take `chromedp` v0.20 or later once `snapshot-chromedp` releases a version that compiles against it, and compare `plot.SavePNG` output before and after, as above.
- **Status**: pending

### [2026-10-13] — a guess below some confidence is still returned as the encoding
- **Where**: `utils.go` `detectEncodingOfSample`
- **What**: the answer for one input is now stable (`encoding-detection-is-deterministic`), but a 24-byte Big5 CSV (`名稱,數量` / `蘋果,3` / `香蕉,5`) can still be read as another encoding when the recognizers tie, and the read returns a nil error with a garbled header. The only sign is the Info line naming the guess.
- **Suggestion**: decide whether a guess below some confidence should be a warning or an error that asks for the encoding. That changes what a read does with such a file.
- **Status**: pending

### [2026-09-25] — device MatMul's bit-parity rests on behaviour WGSL does not promise
- **Where**: `accel/internal/wgpu/matmul.go` (`matmulWGSL`), `accel/nn_matmul.go`, and the default-on hook in `nn/device_matmul_wiring.go`
- **What**: decision record 0014 defines a device float32 result as the correctly rounded value of the exact operation, computed in integers, because WGSL lets an implementation contract, reassociate and flush subnormals. Device MatMul predates that rule: it accumulates `acc + a*b` in `f32` and matches the CPU only because Metal and Go on arm64 both fuse (asserted with `==` on the M3). The same measurement for `EdgeSum` on 2026-09-25 showed Metal fusing exactly like arm64, so today's parity is real, but a conforming implementation that reassociated the loop or flushed a subnormal would break it, and amd64's CPU, which does not fuse, already disagrees with the device.
- **Suggestion**: move MatMul to the exact rule — each output the correctly rounded exact dot product — on both CPU and device. That changes `nn.MatMul`'s results, which are released, so it waits for the owner; it also costs CPU time that has to be measured against M19's all-core baseline first.
- **Status**: pending

### [2026-09-20] — `TestSequentialFitMNISTConvergence` still pins numbers recorded on one machine
- **Where**: [nn/fit_mnist_test.go](nn/fit_mnist_test.go), the mean-loss and accuracy assertions
- **What**: Fit's sugar-changes-nothing proof compares against the transcribed `0.347310`, `0.165883` and `0.9547` instead of against the hand-written loop it claims to reproduce. Its sibling `TestSequentialMNISTConvergence` failed exactly that way on `ubuntu-latest` on 2026-09-20 — `0.163855` recorded on arm64 against `0.163840` measured on amd64, while the two code paths still agreed with each other — and now runs the hand loop in the same process (`mnist-proof-compares-runs`). Fit's numbers happen to hold on both platforms measured so far, so nothing is red today.
- **Suggestion**: the same treatment. Run the documented hand loop inside the test and compare the two curves, keeping only bounds any platform meets. It costs one more MNIST run, about 30 seconds in CI. Worth doing the next time `nn`'s training path is touched, or sooner if a third platform disagrees.
- **Status**: pending

### [2026-09-19] — `gplot.SaveChart` still ends the program on a path it cannot write
- **Where**: `gplot/save_chart.go:17`
- **What**: it calls `insyra.LogFatal`, which under the default configuration is `log.Fatalf`, so a bad path ends the host program. Measured on 2026-09-19: a program calling `gplot.SaveChart(plt, "/no/such/dir/chart.png")` printed `<{[insyra - FATAL!]}> gplot.SaveChart: Failed to save chart: open /no/such/dir/chart.png: no such file or directory` and exited with status 1; the statement after the call never ran. `insyra.Config.SetDontPanic(true)` downgrades it to a log line, which is what `Docs/gplot.md` and `Docs/Configuration.md` tell readers. The `error-philosophy` spec on this line covers `gplot` and `plot` chart *construction* and `plot.SavePNG`'s path check; it does not cover `gplot`'s saving, correctly, and no doc, skill or spec claims otherwise.
- **Suggestion**: the fix is the error-returning `SaveChart`, which changes the signature and therefore stays on `0.4`. Nothing to do on the 0.3.x line but keep the documentation honest. When the two lines merge, this entry goes away with it.
- **Status**: pending (0.4 carries the fix; recorded here so the gap is not mistaken for closed)

### [2026-09-19] — `BartlettTest` gave up most of its speed when it stopped reading groups in parallel
- **Where**: `stats` `LeveneTest` and `BartlettTest`, their per-group `testSeries` reads
- **What**: the input-refusal backport made both read their groups one after another, so a nil group cannot end the process from inside a goroutine. Measured on the 8-core M3, 8 groups of 200,000 values, best of 5 runs of 5 iterations: Levene 37.2 ms before (parallel, no per-value check) against 121.5 ms after; Bartlett 2.25 ms against 10.37 ms. Putting the reads back on goroutines, on a patched copy, gave Levene 117.3 ms and Bartlett 4.37 ms. For Levene almost all of the cost is the validation the refusal exists for; for Bartlett 6.0 ms of the 8.1 ms is parallelism and could be recovered.
- **Suggestion**: if Bartlett's speed matters, read its groups on goroutines again, after deciding how a nil group is refused before any goroutine starts. Leave Levene alone.
- **Status**: pending

### [2026-09-17] — psych 2.6.5's `faRotations` tie-break picks a start that did not tie, and nobody upstream has been told
- **Where**: upstream `psych::faRotations`; recorded on our side in [stats/testdata/crosslang_baseline.R](stats/testdata/crosslang_baseline.R) and in the comment at `factorParityTol` in [stats/factor_analysis_test.go](stats/factor_analysis_test.go)
- **What**: when several rotation starts tie on the highest hyperplane count, psych breaks the tie by applying `which()` to the tied rows alone and then uses that result as a start number. `which()` returns a position within the subset, so with starts 1 and 3 tied and start 3 the simpler one, psych selects start 2, which never tied. The fit comparison that follows is computed and never assigned, so it has no effect. Our port selects by criterion value and does not share the defect; the only thing that depends on it is which solution psych's own baselines record.
- **Suggestion**: report it to the maintainer. There is no GitHub route: psych declares no `BugReports` URL, `revelle` has no psych repository, and `cran/psych` is a read-only mirror with issues disabled, so the only channel is the maintainer address in `DESCRIPTION` (`revelle@northwestern.edu`). A report needs the reproduction (hyperplane `c(.5,.4,.5,.3)` with complexity `c(1.3,1.0,1.1,1.0)` selects 2, not 3) and the fix — index back into the tied set at both steps, and assign the fit step. Sending it goes out under the owner's name, so it waits for the owner.
- **Status**: pending

### [2026-09-12] — grouping, pivoting, merging and `Describe` still merge nested values that print alike
- **Where**: `datatable_groupby.go` `encodeGroupKey` and `uniqueKey`, `datatable_encode.go` `labelKey`, their default arms
- **What**: `encodeGroupKey` and `uniqueKey` fall back to `%T:%v`, which does not descend, so `[]any{1}` and `[]any{"1"}` produce the same key: `GroupBy`, `Pivot` and `Merge` put the integer and the string in one group, and `Describe`'s unique count counts them once. `labelKey` uses `%T:%#v`, which separates an int from a string but not `[]any{1}` from `[]any{1.0}`. Measured on 2026-09-13. `identify-uncomparable-cells` gave cell lookups a recursive encoder, `encodeCell`; on 0.4 `encodeGroupKey` and `uniqueKey` moved to it too, but that changes the keys existing data groups by, so it stayed off the 0.3.x line.
- **Suggestion**: moving `encodeGroupKey` and `uniqueKey` to `encodeCell` is a change of result, so it belongs to 0.4. `labelKey` needs a decision first: its integer rule is by value where cell identity is by type, so decide whether an encoder label is identity or value before pointing it at any encoder.
- **Status**: pending

### [2026-09-12] — a bare `[]byte` still flattens in the constructors
- **Where**: `datalist.go` `flattenWithNilSupport`
- **What**: a `[]byte` cell is one value everywhere it is looked up — counted and matched by content — but `NewDataList([]byte{0, 255})` still produces two cells holding `0` and `255`, because the constructor flattens every slice (pinned by `TestAnUnmarkedSliceStillFlattens`). The owner ruled on 2026-09-12 that the flattening stays: it is what makes `NewDataList` read like constructing a pandas Series. `one-value-one-cell` gave that decision an escape hatch, `NewDataList(Cell(blob), …)`, so the remaining gap is only that a reader who writes the bare form and then searches for the blob gets 0 with nothing to explain it.
- **Suggestion**: documentation, not code. `Docs/DataList.md` describes the flattening and `Cell` together; keep the `Count`/`Counter` examples building their list with `Append` or `Cell` so they are runnable as written, and consider whether `Count` should say something when it is handed a slice that the receiving list could not be holding.
- **Status**: pending

### [2026-09-12] — a decimal column is exact but is not a number to the rest of the library
- **Where**: `internal/utils` `IsNumeric` / `ToFloat64Safe`, and every numeric path behind them
- **Note (2026-09-14)**: measured on this line, a decimal column reaches `stats.SingleSampleTTest`, which returns a `NaN` result with a nil error, and `stats.Skewness`, which fails with "zero variance" because `SliceToF64` reads every decimal as 0; `stats.Correlation` refuses it. `ToJSON` writes a decimal cell as `{}`. `0.4` fixes these through changes that stayed there.
- **What**: `parquet-foreign-column-types` made `Decimal128` and `Decimal256` read as a go-decimal `decimal.Decimal`, exact and sorting by value. It is a struct, so `IsNumeric` says no and `ToFloat64Safe` cannot read it, which means the numeric path treats a decimal cell the way it treats a `time.Time` cell: as not a number. That follows the `time.Time` precedent exactly, and it is the reason the change did not go further on its own. But a money column is far likelier to want arithmetic than a date column is.
- **Suggestion**: the decision is whether a decimal is a number in insyra. If it is, `ToFloat64Safe` needs an arm for it, which today means going through `String()` and `strconv.ParseFloat` because go-decimal exposes no `Float64()`; adding one upstream would be cleaner and it is the same author's library. Weigh that against making `internal/utils`, which every value in the library passes through, depend on a decimal package.
- **Status**: pending

### [2026-09-12] — reading a Parquet file and writing it back still changes column types
- **Where**: `parquet/internal.go` `inferArrowType`
- **What**: the reader handles more Arrow types than the writer's seven, so a read-then-write round trip downgrades: a `Date32` column comes back as a timestamp, a decimal as a string column, an `Int16` as an `Int64`. A column of `[]byte` cells now survives, written as `Binary` (`parquet-write-bytes-as-binary`, 2026-10-18); before that it was written as the text `[65 45 48 49]`. Nothing is silently wrong, but the file is not the file that went in. Found on 2026-09-12 while fixing #371, which only concerned the read half.
- **Suggestion**: `inferArrowType` infers from Go values, so it cannot tell an `int16` that came from a `Date32` column from any other. Carrying the source schema through a read would fix it properly; inferring `time.Time` to `Date64` would not, and would guess wrong on ordinary data. Worth doing only if round-tripping is a use case someone has.
- **Status**: pending

### [2026-09-12] — `lp.SolveFromFile` returns a nil result table and the documented example dereferences it
- **Where**: `lp/lp.go` `SolveFromFile` and `SolveModel`; the example in `Docs/lp.md`
- **What**: on a timeout or a solver error both functions return `nil` as the first DataTable, and `SolveFromFile` returns `nil, nil` for more than one `timeoutSeconds` argument. `Docs/lp.md` says only "returns the result as two DataTable" and its example calls `result.Show()` straight away. A nil `*DataTable` panics on `Show()`; measured on 2026-09-12. Found while writing the parser tests in `test-unpinned-behaviour`, which cover the failure path of `parseGLPKOutputFromFile` (also nil on an unreadable file).
- **Suggestion**: returning an empty table instead of nil changes a returned value, so on the 0.3.x line the nil stays (the never-nil version lives on 0.4 as `lp-never-returns-a-nil-table`). `Docs/lp.md` was corrected on 2026-09-18: both Returns sections say the solution is nil when the solve produces none, and both examples check it. What is left is the code decision for a future release.
- **Status**: won't fix (2026-10-18). Both functions are Deprecated and removed in 0.4, where `Solve` and `SolveFile` return an error. Changing a returned value on a function that is about to go would break `result == nil` checks for little gain, and the documentation already tells callers to check. Delete this entry with the functions.

### [2026-08-01] — decision-tree sample weights would need float weights in integer accumulators
- **Where**: `ml` decision trees, their histogram accumulators
- **What**: decision record 0020 fixed reduction accumulators as integers so that any split of the work gives the same tree. Tree sample weights would push float weights into those accumulators, which is an architecture decision against that record, not a feature. Cross-validation weights did not need it: `Estimator` gained an optional `FitWeighted`, and `CrossValidateWeighted` subsets weights with each fold's own indices, the way scikit-learn routes `sample_weight` to fit and scores unweighted.
- **Suggestion**: leave tree weights out until a caller needs them. If one does, decide first how weights are quantised into the fixed-point accumulator, and write that as a new decision record.
- **Status**: pending (open on purpose)

### [2026-08-01] — multi-GPU planning and execution coverage
- **Where**: `accel/planner.go` (`PlanShardable`, weighted per-device `ShardAssignment`s), `accel/exact.go` (per-assignment dispatch)
- **What**: the planner retains capability-weighted heterogeneous assignments and its existing `MergePolicy`. `ExecuteNearestExact` now dispatches one worker per assignment, uses the bounded chunk seam, merges by input range, and falls back per assignment without changing the exact CPU decision.
- **Suggestion**: run `INSYRA_ACCEL_GPU_TESTS=1 go test ./accel -run TestMultiDeviceParityConcurrentAndSequentialOnHardware` on a multi-GPU host, then record concurrent-versus-sequential wall clock for the 32k/8k saturation classes. The single-device host verifies correctness only; it cannot supply a multi-GPU speedup number.
- **Status**: single-device correctness verified; multi-GPU wall clock and non-Apple parity remain pending

### [2026-08-01] — the GPU backend is verified on Apple and Metal only
- **Where**: `accel/`, the whole device path
- **What**: every numeric result the backend produces has been checked bit-for-bit against its CPU reference, but only on an Apple M3 through Metal. `add-accel-gpu-execution` required the same check on a Windows or Linux host with an NVIDIA or AMD GPU before archiving; no such machine was available and the task was closed without it. Bit-parity depends on both toolchains contracting multiply-add identically, which is a property of the platform rather than of the kernel — so it is measured where it runs and cannot be inferred for a platform nobody has run it on. Since then the resident `EdgeSum` (M36), `tanh` on all 2^32 inputs (M37), the topology checkpoint (M39) and caller kernels (M40) have passed bit for bit on an NVIDIA GeForce GT 1030 over Vulkan; DirectX 12 has not been checked, and nothing has run on AMD.
- **Suggestion**: run `INSYRA_ACCEL_GPU_TESTS=1 go test ./accel/...` on a non-Apple host with a discrete GPU. If parity fails there, the fix is not a kernel change but a per-platform gate: the exact-nearest operation already recomputes untrustworthy rows in `float64`, so a platform that cannot match bit-for-bit can widen that path rather than lose the operation. Also worth measuring there is whether the profitability threshold moves — PCIe transfer should push it up, not down, and the value in `accel/exact.go` is calibrated on unified memory.
- **Status**: pending

### [2026-08-01] — accel still transports strings that nothing can consume
- **Where**: `accel/dataset.go` (string buffers with offsets and data), `accel/cache.go` (their byte accounting)
- **What**: projection builds encoded-string buffers and the cache charges for them, but no operation accepts a string column — the sole remaining device operation requires numeric columns. This is left over from `add-accel-string-kernels-phase-2`, withdrawn on the same day: string kernels produce new values, which the acceleration rules place behind an explicit opt-in rather than a future phase.
- **Suggestion**: leave it or remove it, but decide rather than drift. Keeping it costs a little projection work on tables with string columns and would be needed again by any future string operation; removing it trims code that is currently unreachable. Neither is urgent.
- **Status**: pending

### [2026-07-26] — ReadExcelSheet does no type inference (inconsistent with CSV)
- **Where**: [read.go](read.go) `ReadExcelSheet` → `ReadSlice2D`
- **What**: excelize `GetRows` returns strings and `ReadSlice2D` appends them as-is, so Excel loads produce all-string DataTables while CSV loads run column-level inference (`inferCSVColumnTypes`). Opposite defaults for the two spreadsheet formats. Noticed while adding `CSVReadOptions.RawStrings` (issue #188).
- **Suggestion**: Decide whether Excel reads should run the same column inference by default (with the same opt-out), or stay raw; either way document the behavior in `Docs/DataTable.md`.
- **Status**: pending
