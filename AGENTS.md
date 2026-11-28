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

`CLAUDE.md` (and `internal/dsl/CLAUDE.md`, `stats/CLAUDE.md`) are `@AGENTS.md` includes,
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
- Move `GO_IMAGE` in [.github/workflows/container.yml](.github/workflows/container.yml) to the digest of the newest `golang:<version>-trixie` whose Go is at least the `go` directive; the release's container build fails otherwise.
- Anything held back — its newest version needs a newer Go, is inside an advisory, or breaks a tool CI depends on — goes into the Follow-ups below with the reason, the way the chromedp chain already is.

Why this is a rule and not a habit: dependencies only moved when Dependabot filed an alert, which means the graph only moved once something was already broken, and the fix was taken under time pressure. Dependabot also reads the default branch, so an alert raised against a released version stays open until the next merge to `main` no matter how quickly it is fixed on `dev`.

## Key Conventions

- **The command language sits below the shell.** `engine/dsl` and everything under `internal/dsl/` must not depend on `cli/`, Cobra or readline; `TestEngineDSLDoesNotDependOnTheCLI` fails when they do. [internal/dsl/AGENTS.md](internal/dsl/AGENTS.md) has the rules for writing commands.
- **One column selector, everywhere.** Every parameter and config field that picks a column takes the same three forms: a `string` is an Excel-style index (`"A"`, `"B"`, `"AA"`), `Name("price")` is a column name, an `int` is a 0-based position (negative counts from the end). A bare string is never looked up as a name, so a call means the same thing whatever the columns are called; the column names shape only the failure message, which offers the `Name(...)` form when the table has that name. The core accessors keep explicit spellings beside the generic one (`GetColByIndex`/`ByName`/`ByNumber`, and the same for `UpdateCol`), and the analysis operations do not, because the selector already says which kind it was given. `isr.Name` is the same type as `insyra.Name`.
- `GetRowIndexByName` returns `(-1, false)` when not found — always check the boolean, because `-1` is also a valid "last element" index in many `Get` methods.
- Thread safety is on by default via the actor model. `Config.Dangerously_TurnOffThreadSafety()` exists but is explicitly discouraged; it removes only the per-instance lock of `DataList`/`DataTable` (`AtomicDo`, `AtomicDoAll`), and `Config.TurnOnThreadSafety()` restores it without touching other settings.
- **Names that depart from Go convention on purpose.** Ruled by the owner on 2026-10-12 (#212). Do not raise them again in a review.
  - **Getters keep the `Get` prefix** and pair with a `Set…` setter (`GetName`/`SetName`, `GetLogLevel`/`SetLogLevel`). Effective Go drops `Get` from field getters, but the module has more than a hundred exported `Get…` names. Dropping the prefix would break almost every caller for no change in behaviour, the same reasoning as the `Options`/`Config` ruling below. A new getter follows the library: `Get` plus the setter's noun (`GetUseColoredOutput` for `SetUseColoredOutput`).
  - **`Dangerously_TurnOffThreadSafety` keeps its underscore.** A name that looks wrong is the warning. Naming linters report only the declaration, never a caller.
  - **`isr` keeps both `Of` and `From`** on `DL` and `DT`, an exception to the one-name rule of #211, after Java's `List.of` (list the elements) and Rust's `From::from` (convert what you have).
  - **`Quantile`, `Percentile` and `Quartile` are three names on purpose**, an exception to the one-name rule of #211 ruled by the owner on 2026-10-15 (#221). They are one type-7 quantile on three scales, the way NumPy keeps both `quantile` and `percentile`. The scale follows the name: a `Quantile` takes 0..1, a `Percentile` takes 0..100 (`DataList.Percentile`, `quant.PercentileBands`) and `Quartile` takes the quartile's own number, 1..3. `DescribeOptions.Percentiles` takes 0..1 after pandas' `describe`. A new quantile API uses the `Quantile` name and the 0..1 scale.
  - **`isr`'s `Push` is not a second name.** `dl.Push` is `Append` returning the isr list so the chain continues, which `Append` cannot do without the isr list leaving `IDataList` (#208). `dt.Push` adds rows or columns depending on the type it is given.
  - Column conversions use the library's two nouns: an index is the Excel-style letters (`"AA"`), and a number is the 0-based position (`ColIndexToNumber`, `ColNumberToIndex`, `GetColIndexByNumber`).
- `AtomicDo` serializes access to ONE instance (same-instance nesting is safe, e.g. `Stdev`→`Var`). To read/operate on MULTIPLE instances atomically, use `insyra.AtomicDoAll(func(){...}, a, b, ...)` — it locks all given DataList/DataTable instances together in a deadlock-free order. Call it from the outermost level: inside an `AtomicDo` on one of those instances it runs inline without locking the others (the same trust-zone rule as nested `AtomicDo`), because locking there would deadlock against a goroutine doing the mirror image. Do NOT nest `AtomicDo` on a *different* instance inside a callback: that inner call runs WITHOUT locking the other instance and can race a concurrent mutation. (`engine/atomic.AtomicDoN([]*Actor, f)` is the same primitive for arbitrary user structs holding an `*atomic.Actor`.)
- **The library never terminates or panics by default.** `LogFatal` records and returns; `Config.SetPanicOnError(true)` is the opt-in that turns any recorded error into a recoverable `panic`. Never call `os.Exit` or `panic` from library code — record the error and return something usable.
- **Log at Info only what the return value does not say.** Ruled by the owner on 2026-10-13 (#215). An Info line is for a guess the library made about the data (an encoding it detected), a change made outside the call's own result (a column `sqlio.Write` added to an existing table), the progress of a long operation (`nn.Sequential.Fit`'s epochs, preparing the Python environment), or a switch changing state (acceleration, thread safety). Never log a line that only confirms success: a nil error already says the file was saved. The default level stays `LogLevelInfo`, because the lines that remain are the ones a user needs to see; a program that wants only warnings calls `SetLogLevel(LogLevelWarning)`, and one with its own logging calls `Config.SetLogger`.
- **Two error shapes, no others.** An ordinary function returns `(T, error)`. A chainable method (`DataList`, `DataTable`, `isr`) returns a usable receiver or result and records the error on it — never `nil`. `TestChainableMethodsNeverReturnNil` in the root package enforces the second half across the whole module: it parses every non-test file and fails on a method that returns its receiver's type with no `error` result and a literal `return nil`. Inside those types use `fail(...)` for a call that could not do what it was asked — a bad argument, an unreadable cell, a mutation that could not be applied, or addressing a column/row/index that is not there — and `warn(...)` for a normal outcome: searching for a value and not finding it, an empty input, a value skipped by a documented convention. `warn` must not touch `Err()`. Because `Err()` is sticky, a public method that reports its own failure must look things up through the silent internal helpers (`colSilently`, `colByNameSilently`, `rowSilently`, `findFirstIndex`), or the inner lookup records first and the error points at an internal step instead of the call the user made.
- Error handling uses an instance-level `Err()` pattern rather than returning errors from every method. `Err()` is **sticky**: it keeps the first failure until `ClearErr()` or `PopErr()`, so a chain is checked once at the end and reports the root cause. Wrapper packages record through the exported `SetErr(packageName, funcName, msg, args...)`.
- Use the `isr` package for convenient syntax and the root `insyra` package where performance matters: some `isr` constructors convert or copy their input (building a table from lists measured about 9x slower than `insyra.NewDataTable`), while methods called through the wrapper cost almost nothing extra.
- **The interfaces are sealed but embeddable.** `IDataList` and `IDataTable` carry a hidden method, so nothing outside the module implements them from scratch, and that is what lets a method be added to them without breaking anyone. A type that embeds `*DataList`/`*DataTable` inherits every method, the hidden ones included, so it satisfies them and goes wherever a list or table goes; `Merge` reaches the embedded table through the hidden `coreTable()`. The interfaces list every exported method of the concrete types, except the ones an extension in this module overrides with its own signature: `ClearErr`, `SetErr` (isr returns its own type to keep chaining) and `Pivot`, `Unpivot` (isr's short-syntax versions). `TestInterfacesListEveryMethod` enforces the rule and names each exception with its reason; a new exception needs its reason written there. Sub-packages take the interfaces as parameter types. Ruled by the owner on 2026-09-26 (#208).
- **A file's header row and row names have one spelling each.** Every options struct that reads or writes a table names them `NoHeaderRow` (the file has no header row) and `HasRowNames` (the file's first column holds row names), for reading and writing alike: the name describes the file, not the action, and the zero value is the common file, with column names and without row names. They replace `FirstRowToColNames`/`SetColNamesToFirstRow`/`FirstRow2ColNames`/`ColNames2FirstRow` and their row-name counterparts, and `ToSQLOptions.RowNames`; `RowNames` alone was rejected because `dt.RowNames()` returns the names themselves. A bool passed directly keeps its meaning and is only renamed (`headerRow`, `rowNames`): flipping a positional bool would silently invert every existing call. Ruled by the owner on 2026-09-25 (#213).
- **How a function takes settings.** Ruled by the owner on 2026-09-25 while deciding #213. First sort each setting into one of two kinds; the test is whether you would write it in the methods section of a report.
  - **Statistical settings go in an options struct, whatever their number.** They decide how the analysis is done: KNN's neighbour count and weighting, whether a sample is drawn with replacement and from which seed, the percentiles `Describe` reports, BatchNorm's momentum and epsilon. They grow as a method gains options, they are reused across training, testing and cross-validation and written into reports, and they belong together, so one value holds them. The exception is a function with a single statistical setting that nobody expects to gain another soon: that setting stays an ordinary parameter.
  - **A setting with no safe default is a required parameter**, even a statistical one, and never goes in an options struct, because an options field always has a default. Whether a sample is drawn with replacement is the case that set this: forgetting `true` in a bootstrap would silently shuffle the data instead, so `Sample(n, withReplacement bool, …)` keeps the bool required. The same holds for any choice that changes what the result means rather than how it is computed. Ruled by the owner on 2026-09-25.
  - **Programming settings follow the count.** They only shape how one call runs: sort direction, how far a fill reaches, what a shift fills in, whether a saved chart animates, a file's encoding. Four or more go in an options struct. Three or fewer are ordinary parameters, and only the last one, when it has an obvious default, may be left out through a trailing `...T` (`dl.Sort()` and `dl.Sort(false)`).
  - **An options struct is taken as an optional trailing `opts ...XxxOptions`**, so the plain call stays short (`dt.Describe()`).
  - **More than one value is always an error**, for a trailing `...T` and a trailing `...XxxOptions` alike, reported through the function's normal error path: never "first wins", "last wins" or silently ignored (`dl.Sort(true, false)` fails).
  - **A bool stays a bool**, its meaning carried by the parameter name (`Sort(ascending ...bool)`). A named constant type (`insyra.Descending`) was rejected: it would be thrown away the day the function grows into an options struct.
  - **No option functions.** Insyra does not use the `WithXxx(...)` pattern (`Describe(WithPercentiles(0.1, 0.9))`), and never has. A setting belongs in the function's own signature or options struct, where it shows in the documentation; option functions are scattered across the package, so someone who does not already know the library cannot see what can be set.
  - **`Options` or `Config`.** A settings pack that can be left out, every field usable at its zero value, is named `XxxOptions`; a struct that describes the job itself and has fields that must be filled (`PivotConfig`, a chart config, `RFMConfig`) is named `XxxConfig`. Existing names are not changed to fit: about seventy types would break every caller for no difference in behaviour. The `isr` package keeps its short `Opts` spelling (`CSV_inOpts`, `Excel_inOpts`) because it is the short-syntax layer; its fields still follow the header-row and row-name spelling below.
  - **An options struct that already exists stays one**, even with three or fewer fields: turning it back into parameters would break every caller without making any call clearer.
- **An enum's underlying type follows one rule.** Ruled by the owner on 2026-10-18 (#246). Take the first that applies:
  1. The number means something outside insyra (Excel's day-count `basis`, R's skewness `type`) → `int`, numbered exactly as the outside source numbers it.
  2. The constant's text leaves Go unchanged: a name an outside standard or tool defines (an R method, an echarts theme, a SQL dialect, a yfinance period), or text written to a config file, JSON, a log or a result report → `string`, the constant's value being that text. Words the CLI parses into a constant do not count; the CLI owns that vocabulary.
  3. Otherwise → `int` with `iota`, the zero value being the documented default.

  Every integer enum has `String()`: a known value prints a name, an unknown one prints `TypeName(n)`. An error reports an enum value with `%v`, never `%d`. Moving an existing type to the other side breaks its callers, so a type that breaks the rule is recorded under Follow-ups rather than changed on sight. "A bool stays a bool" above covers a yes/no parameter and says nothing about enums.
- **A fix is not verified until the test covering it has been shown to fail without it**, and a claim about code is not established until the code has been read. A handoff summary is not a source: a false premise taken from one once reached three commit messages and a review brief.
- **A test that claims one code path reproduces another compares the two runs, not a transcription of one of them.** f32 arithmetic differs between arm64 and amd64, so recorded digits pin the machine that recorded them; the MNIST sugar proof runs both paths in the same process.
- **Do not ship a control that provably cannot change the answer.** Measure an option's effect before adding it; a positive-class option for `ROCAUCMetric` was withdrawn because naming the other class swaps the label and the score column, and the two cancel exactly.
- **`env clear default` needs no `--force`, while `env delete default` does.** The owner ruled on 2026-10-10 that the two stay as they are, though both leave an empty `default`: `delete` does not say that `default` comes back empty, so it is guarded, and `clear` says it empties the environment, so typing it is the confirmation. Do not raise it again.
- **The two unmerged legacy branches stay as they are**: `copilot/fix-aa06638c-…` (LINGO `@SUM`/`@FOR` support, its PR #74 closed unmerged) and `lingo-to-lp` (an early LINGO lexer and processor from 2024). The owner ruled on 2026-09-26 to neither delete, archive nor revive them.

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
- When the change touches the CLI/REPL or the DSL, update the CLI (`cli/`, `internal/dsl/`) and its doc [Docs/cli-dsl.md](Docs/cli-dsl.md).

**When the change is visible to someone using the library or the CLI:**
- Add an entry under `## Unreleased` in **both** [CHANGELOG.md](CHANGELOG.md) and [CHANGELOG_TW.md](CHANGELOG_TW.md), in the same change. Under the OpenSpec workflow this belongs in the change's own `tasks.md` — never as a follow-up, and never written from memory at release time.
- Group entries under the same package headings the release notes use (`### Core`, `### CLI`, `` ### `stats` ``, …), one level deeper than a release note so that promoting `###` to `##` at release time produces the release note as-is. Append to the end of a package section rather than the top.
- Mark breaking changes the way past release notes do.
- Skip the entry when nothing user-visible changed: internal refactors, tests, formatting, assets, dependency bumps with no behavioral effect, and OpenSpec bookkeeping.
- At release time, rename `## Unreleased` to the version number in both files and open a fresh empty `## Unreleased` above it.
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

- **After `dev` is merged into `0.4`, dedupe `## Unreleased` in both changelogs against the 0.3.x release sections the merge brings in**: drop an entry that already shipped there as a backport and rewrite one that 0.4 changed further to the difference, so the 0.4 release note says only what a 0.3.x user newly sees.
- **The Codex PR reviewer does not always start by itself.** Comment `@codex review` once per head commit, and gate a merge on its summary comment showing the review completed with no unresolved findings for the current head SHA, not on older inline comments, which stay listed after a fix.
- **A single `dev` fix needed on `0.4` goes over with `git cherry-pick -x`, not a full `dev` merge.** Run `git merge-tree --write-tree --name-only origin/0.4 origin/dev` before and after, and put any 0.4-only follow-up on `dev` as well, so the next `dev`→`0.4` merge does not conflict.
- **Merge `dev` into `0.4` with `-s ours`, then replay the dev-only commits one by one with `git cherry-pick -x`**, adapting each to 0.4's rules (`Name(...)` selectors, sticky `Err()`, never panic, refuse unknown encodings) and keeping archived OpenSpec directories as 0.4 has them. A plain merge brings 0.3.x compatibility code back through clean auto-merges.
- **`Closes #n` in a commit on `dev` or `0.4` does not close the issue**, because the default branch is `main`; close it with `gh issue close` after pushing.
- **`main` is guarded by the repository ruleset "Protect main"**: no deletion or force push, a PR with 0 approvals, and nine required checks (Tests on ubuntu, macOS and windows, GolangCI-Lint, OpenSpec strict validation, Vulnerability Scan, Cross-language and round-trip verification, Slow KNN parity gate, Slow clustering parity gate). A CI job added or renamed that must gate a release goes into the ruleset's required checks in the same change; when writing the ruleset through the API, set `require_extra_approval_for_unattributed_changes` to false explicitly, because it defaults to true and can block a sole maintainer.
- At a `dev`→`0.4` merge, keep 0.4's `internal/dsl/commands/accel.go`, which refuses `accel --precision` with the other unused arguments, and drop dev's `TestRunAccelCommandIgnoresTheRetiredPrecisionFlag`.
- After `openspec archive`, stage `openspec/changes/<id>`, `openspec/changes/archive` and `openspec/specs/<cap>` by name: `git add -A openspec/changes` also stages every other change in progress.
- When porting `dev` code to `0.4`, `insyra.AtomicDoAll` takes `...insyra.Lockable`, not `...any`: declare the handles as `insyra.Lockable` (a nil interface is skipped), and rewrite column selectors and their tests the 0.4 way (`insyra.Name(...)`).
- Before deleting a branch, confirm it is merged: it is an ancestor of `origin/main`, `origin/dev` or `origin/0.4`, or a merged PR's `headRefOid` equals its tip (squash merges); list the verified names first and pass them literally.
- When a `dev` PR cherry-picked onto `0.4` conflicts in the changelogs, reset `CHANGELOG.md` and `CHANGELOG_TW.md` with `git checkout origin/0.4 -- <file>` and add only this work's entries, taken from `git show origin/dev:CHANGELOG.md`: keeping both sides drags dev-only entries into 0.4.
- A change that lands on both lines is archived on each line, and the Purpose archiving leaves as `TBD` is rewritten on each.
- **A fixed Codex review finding stays unresolved until its thread is resolved**: reply on the thread, resolve it with the GraphQL `resolveReviewThread` mutation (`gh api graphql`), then check that every `reviewThreads` entry is `isResolved` and that the Codex review state's commit SHA equals the head. Give each finding a regression test that fails without the fix.
- At a `dev`→`0.4` merge, a file `dev` adds under `cli/commands/` or `cli/env/` stays there, because `cli/commands` still exists and Git sees no directory rename, and it will not compile against the alias package: move it to `internal/dsl/commands/` or `internal/dsl/env/` by hand.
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

- **`sqlio.Read` puts raw `[]byte` cells in a table.** `convertSQLValue` (`sqlio/read.go`) keeps every binary column (`isBinaryColumn`: BLOB, BYTEA, BINARY, VARBINARY and the MySQL BLOB sizes) as `[]byte`, so a change to how cells are compared, hashed or displayed must handle uncomparable cells that arrive through an ordinary read, not only through `Append`.
- **A finding in `project/api-review.md` is fixed through an OpenSpec change**, then its row is marked `已修正` with the change name and its GitHub issue (label `api-review`) is closed. Second-round codes (`CLI-`, `CCL-`, `IN-`, `SEC-`, `TS-`, `RP-`) are in its 第二輪 section.
- A package page's H1 is `# [ pkg ] Package`: `tools/gendocs` (`titleFromFile`) copies the first `#` heading verbatim into the generated sidebar.
- A module that is required but never imported is neither compiled nor does its `go` directive constrain the build; when weighing such a dependency, count its graph visibility (`go list -m all`, Dependabot, dependency review) and CI upkeep, not binary size or minimum Go.
- **A config field whose enum has a meaningful zero value and that also needs an unset state is a pointer**, written with Go 1.26 `new(expr)`: `PivotConfig.AggFunc *AggregateOp` takes `new(insyra.OpSum)`, and nil means duplicates are refused.
- To list every caller of a method before deprecating it when another type shares its name, rename it temporarily and compile each package with `go test -c -gcflags=-e -o /dev/null ./pkg/`, then restore it with `git checkout`: `go vet` stops at 10 errors per package.
- A test of a deprecated name goes in the package's internal test package, as `datafetch/deprecated_names_test.go` (`package datafetch`) does: staticcheck SA1019 reports a deprecated insyra name only when it is used from another package.
- **A coverage change for a package with no tests is planned with a fix change beside it**: so far every package at 0% coverage held a real defect that its first test found.
- A test that pins exported return types names them as struct fields filled from the constructors, not `var _ func(...) *T = Ctor` (staticcheck QF1011) or `[]*T{&T{}}` (gofmt's simplify); check with `gofmt -s -l`.
- **A builder that adds columns from a map iterates its keys in sorted order**: Go's map order changes between runs, and so would the column order.
- **CCL's `date - date` produces `time.Duration` cells**, so anything that serialises or type-switches cells handles `time.Duration` as well as `time.Time`.
- A test that re-runs the test binary as a child passes it `-test.gocoverdir` and `GOCOVERDIR` when `testing.CoverMode() != ""`, and neither otherwise: under `go test -coverprofile`, which the macOS CI leg runs, a child whose TMPDIR is missing dies with `error setting GOCOVERDIR`, and a binary built without coverage refuses the flag.
- A `DataList` method that needs statistics of its own values computes them with `observedStats` (`datalist_numeric.go`), not `Mean()` or `Stdev()`: those count NaN in their sums and warn on every cell they skip.
- After methods in a file are rewritten in place, diff the file's exported functions before and after (`grep '^func' <file> | sort` against the same from `git show HEAD:<file>`): a per-method review does not notice a deleted method that sat between rewritten ones.
- `tools/gendocs` rewrites `<dir>/index.html`, `_navbar.md`, `docs.css` and `logo.webp` in place besides the sidebar; to see its effect, run it on a copy of `Docs/` in a scratch directory, not on `./Docs`.
- When a Go doc comment shows text with two single quotes in a row (CCL's `'it''s'` escape), put it in an indented preformatted block, as `internal/ccl/ccl_tokenizer.go` does; `gofmt` rewrites `''` in ordinary comment text into a typographic right double quote.
- Before converting a `float64` to `int`, `int64` or `time.Duration`, check it is in range with the upper bound written as `< 2^63` (not `<= float64(math.MaxInt64)`, which rounds up to 2^63): Go leaves an out-of-range conversion undefined, amd64 gives `MinInt64` and arm64 saturates, so the result differs by platform. Test such code on amd64 as well as arm64.
- `local/` is gitignored but inside the module, so `go build ./...` and `go vet ./...` compile any `.go` file left there; delete probe programs in `local/` before changing an exported signature, or every later build fails on them.
- To read or copy an `IDataList` you were handed, use the `*DataList` its `AtomicDo` hands over, or `AppendDataList`; never rebuild it with `NewDataList(dl.Data()...)`, because the constructor flattens every slice cell into several values.
- In a test, put `return` after `t.Fatal`/`t.Fatalf` in an `if err == nil` branch when the next line calls a method on `err` (such as `Err()` or `PopErr()`'s `*ErrorInfo`): `ErrorInfo.Error` has a value receiver, so the call dereferences the pointer and CI's staticcheck SA5011 reports it.
- A SQLite test that uses more than one pooled connection opens a file database with `?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)` (`newFileSQLite` on `0.4`), never `:memory:`, which is a separate database per connection; without the busy timeout a statement after a cancelled transaction fails with `SQLITE_BUSY`.
- Never derive a random seed from floating-point results (a hash of loadings, a sum): they differ in the last bits between amd64 and arm64, so each platform draws unrelated values; use a fixed or caller-given seed.
- A test that reads a text file from the repository (a changelog, a doc, a spec) normalises `\r\n` to `\n` before comparing lines: the Windows leg of the Test workflow checks files out with CRLF endings, and an exact line match such as `line == "## Unreleased"` then never matches.

## Follow-ups

Out-of-scope issues discovered during development, waiting for a decision. Delete an entry once it is resolved.

### [2026-11-29] — the rebalancing constraints reach neither MaximumSharpe nor the CLI
- **Where**: `quant/portfolio_rebalance.go` `resolveRebalance`; `internal/dsl/commands/quant.go`, the `quant portfolio` command
- **What**: #708 added costs, turnover, net, gross, long and short exposure and linear equalities to `OptimizePortfolio`. `MaximumSharpe` refuses them with an error, and the CLI command sets none of them. Linear inequalities other than those caps (a sector cap) are not expressible either.
- **Suggestion**: `MaximumSharpe` under linear constraints is the homogenised problem of Cornuéjols and Tütüncü (*Optimization Methods in Finance*), which the interior-point solver can take; it is undefined at `NetExposure` 0, so refuse that case. The CLI needs flags for each field. An `Inequalities` field (A w ≤ b) would be additive.
- **Status**: pending

### [2026-11-07] — the cross-entropy kernels still run each array in one launch
- **Where**: `accel/internal/wgpu/softmax_ce.go`, `accel/internal/wgpu/soft_ce.go`
- **What**: Windows resets a GPU whose dispatch runs about two seconds. `accel-split-elementwise-launches` split the elementwise resident kernels in `resident_kernels.go` into bounded launches after a GT 1030 lost the device on a 16.8-million-element `tanh`, but the cross-entropy kernels were left whole: their per-element kernels (`rounded-ce-exp`, `rounded-soft-u`, the distillation ones) run the fixed-point exp or log over `rows × classes` in one launch, and their per-row kernels loop over every class in one invocation. On the M3 the fixed-point `exp` takes 1.40 s for 2^24 elements, so a batch of 1,024 rows over a 16,000-class vocabulary is already near the limit on a card a few times slower. Not measured on a large vocabulary.
- **Suggestion**: give the per-element ones a `base` word and launch them through `runElementwise` with `fixedLaunchSpan`; split the per-row ones by rows with a span chosen from rows × classes. Measure on the GT 1030 with a large vocabulary first.
- **Status**: pending

### [2026-11-01] — remove the former chart names one release after #413
- **Where**: `plot/deprecated.go`, `gplot/deprecated.go`, their `deprecated_names_test.go`, and the notes in `Docs/plot.md` and `Docs/gplot.md`
- **What**: `chart-shapes-one-rule` gave each chart both packages draw one name (#413). `plot.CreateHeatMap`, `HeatMapConfig`, `HeatMapPoint`, `HeatMapAxis`, `NewHeatMapPoint`, `NewHeatMapMissingPoint`, `gplot.CreateScatterPlot` and `ScatterPlotConfig` stay one release as Deprecated aliases and wrappers.
- **Suggestion**: delete both `deprecated.go` files, their tests and the notes in the same release as the other Deprecated removals, with a BREAKING changelog entry.
- **Status**: pending

### [2026-10-31] — resident writes are settled by hand until gogpu/wgpu#371 is fixed
- **Where**: `accel/internal/wgpu/resident.go` `settleWriteLocked`, and its callers in `custom.go`, `matmul.go` and `resident.go`
- **What**: gogpu stages `Queue.WriteBuffer` into a copy ahead of the next submission and emits a barrier after it only for vertex, index, uniform or indirect buffers, so on Vulkan a write to a storage buffer and the kernel or readback after it are unordered (measured on a GT 1030: `Zero()` followed by a readback returned the old words in 3 of 20 runs). `settleWriteLocked` completes the write before anything else uses the buffer. Upstream this is gogpu/wgpu#371, still open on 2026-10-31.
- **Suggestion**: when #371 is fixed in a gogpu/wgpu release, take it, drop `settleWriteLocked`, and rerun the GPU suites on the GT 1030 and the M3.
- **Status**: pending (waits on upstream)

### [2026-11-28] — `gorilla/websocket` pinned to an untagged commit for an advisory
- **Where**: `go.mod`, `github.com/gorilla/websocket`, reached through `datafetch`
- **What**: v1.5.3, the newest tag, is inside GO-2026-6278; the fix is only in commit `d67f41855da4` (2024-07-01), so `go.mod` names `v1.5.4-0.20240701034025-d67f41855da4`. The same refresh took `gobwas/ws` to v1.5.0 (GO-2026-6940) and `go.opentelemetry.io/otel` to v1.47.0 (GO-2026-6974). The Vulnerability Scan job went red on every branch on 2026-11-27; with these, govulncheck reports no affected module, and `go.mod`'s `go` directive is unchanged.
- **Suggestion**: move to the next tagged release of `gorilla/websocket` as soon as one exists and drop this entry.
- **Status**: pending (a pseudo-version is a decision for the owner, as with `excelize`)

### [2026-10-21] — device tensors live on one card per process
- **Where**: `accel/internal/wgpu/wgpu.go` `open`, `accel/resident.go` `ResidentDevice`, `nn/device_tensor.go` `To`
- **What**: the WebGPU backend opens the adapter WebGPU names as its default and has no way to be told which one. `accel.DefaultDevice` returns the first device of the session's list, which on a host with several cards may not be that adapter, and `Tensor.To(device)` uses the `Device` only as a label. Operands on different devices are refused, so nothing runs wrongly, but a program cannot choose a card. `Config.Devices`, `PreferredDevices` and `INSYRA_ACCEL_DEVICES` narrow what is discovered, not where tensors are placed. Only a single-card host has been available to test.
- **Suggestion**: one WebGPU handle per adapter, buffers and queues per handle, `To(cards[i])` choosing the card, and a gated multi-card test on a host that has two. Data-parallel training across cards (gradient synchronisation) is a separate, larger change.
- **Status**: pending

### [2026-10-20] — `excelize` pinned to an untagged commit for two advisories
- **Where**: `go.mod`, `github.com/xuri/excelize/v2`, reached through `excel.Read`, `excel.ReadFrom`, `excel.Write`, `excel.WriteTo` and `csvxl.AppendCSVToExcel`
- **What**: v2.11.0, the newest tag, is inside GO-2026-6689 (a panic and memory exhaustion from an unbounded CFB stream allocation) and GO-2026-6688 (mutually referencing array formulas recurse until the stack overflows); govulncheck traces both to these four functions, and the Vulnerability Scan job went red on every branch. The fixes are on the module's `master` and in no tag, so `go.mod` names the commit `v2.11.1-0.20261020033641-611b222fd8f7`. `govulncheck ./...` reports 0 affected vulnerabilities with it, `go.mod`'s `go` directive is unchanged, and the root and `csvxl` tests pass.
- **Suggestion**: move to the next tagged release (v2.11.1 or later) as soon as it exists and drop this entry. Until then the dependency refresh before a release must not step back to v2.11.0.
- **Status**: pending (a pseudo-version is a decision for the owner: it trades a tagged release for a fix)

### [2026-09-28] — remove `ReverseTableByColName` one release after it was deprecated
- **Where**: `datafetch/geocoding.go`, its row in `datafetch/deprecated_names_test.go`, and its note in `Docs/datafetch.md`
- **What**: `datafetch-naming-cleanup` deprecated it in favour of `ReverseTable` with `insyra.Name(...)` selectors (DF-5, filed under #212). The other deprecated `datafetch` names were deleted by `remove-dev-deprecated-apis`; this one is a method that 0.4 deprecated alone, so it stays.
- **Suggestion**: delete it, the test row and the note in the same release as the other Deprecated removals, with a BREAKING changelog entry.
- **Status**: pending

### [2026-10-18] — `ErrPoppingMode` has no user left
- **Where**: `error_buffer.go`
- **What**: `ErrPoppingMode` was the mode the nine removed global error-buffer accessors (`PopError`, `PeekError` and the rest) took. Nothing in the module reads it now. It is a released, undeprecated type, so `remove-dev-deprecated-apis` left it alone.
- **Suggestion**: deprecate it with the next batch of Deprecated names and delete it one release later, with a BREAKING changelog entry.
- **Status**: pending

### [2026-10-18] — two enums break the underlying-type rule
- **Where**: `stats/correlation.go` `CorrelationMethod`; `ml/model_selection.go` `MetricKind`
- **What**: under the enum rule in Key Conventions, `CorrelationMethod` should be a `string` (pearson, kendall and spearman are the names R's `cor(method=)` defines) and is an `int`, while `MetricKind` should be an `int` (only insyra reads it) and is a `string`. Found by the inventory for `enums-print-their-names` on 2026-10-18. Both print readable names after that change, so nothing is unreadable today.
- **Suggestion**: change each when something else already breaks its callers. On its own the move breaks every caller passing a literal (`CorrelationMethod(1)`, `"classification"`) for no gain a reader can see.
- **Status**: pending

### [2026-10-18] — remove accel's deprecated backend-author names
- **Where**: `accel/deprecated.go`
- **What**: `accel-user-surface-only` made the backend-author API and the test hooks internal (#262). Their old exported names stay for one release as Deprecated wrappers and aliases: `RegisterBackendExecutor`, `BackendExecutor`, `ExecuteRequest`, `ExecuteResponse`, `ExecuteColumn`, `RegisterDiscoverer`, `Discoverer`, `RegisterSDKProbe`, `SDKProbe`, `Session.RegisterDevice`, `Session.RecordReport`, `Session.PlanShardableWorkload`, `NearestExactCPU` and the four `Reset…ForTest` functions.
- **Suggestion**: delete `accel/deprecated.go` except its `init`, which installs `internal/acceltest`'s reset, in the release after the one that ships the deprecation. Also delete `TestDeprecatedRegisterDeviceStillRegisters`, and turn `TestBackendAuthorNamesAreDeprecated` into a check that the names are gone.
- **Status**: pending

### [2026-10-15] — `Median` and `Mode` still skip a text cell that `Quantile` refuses
- **Where**: `datalist.go` `Median` and `Mode`
- **What**: #221 made the quantile family record an error naming the row and return `NaN` for a cell that is neither a number nor missing. `Median` was only taught to skip `NaN`, and `Mode` was only changed to return every mode. Both still pass over any other non-numeric cell: `Median` logs a warning and `Mode` skips it silently. Measured on 2026-10-15:
  - On `[1, 2, "x", 3]`, `Median()` returns 2 with a nil `Err()`, while `Quantile(0.5)` returns `NaN` and an error.
  - On `[1, "x", "x"]`, `Mode()` returns `[1]`. pandas would return `["x"]`, because it counts any value. `Mode` returns `[]float64`, so it cannot.
- **Suggestion**: decide whether `Median` fails like `Quantile` (the AGENTS.md rule for an unreadable cell), and whether `Mode` should count non-numeric values, which needs a different return type. The first changes a result only on mixed lists. The second breaks every caller.
- **Status**: pending

### [2026-10-13] — a Shift_JIS file whose only Japanese is its header is read as windows-1252
- **Where**: `utils.go` `conclusiveCharset`, through chardet's Shift_JIS and windows-1252 recognisers
- **What**: `encoding-guess-refuses-ties` refuses a chardet answer below 50 or tied, which turned every other wrong or random read measured on 2026-10-13 into an error. This one passes: a Shift_JIS CSV with the header `名前,数量` over 300 rows of numbers scores 60 as windows-1252 and 10 as Shift_JIS, so it is read as windows-1252 with a nil error. A Shift_JIS file of ten short rows of text (`東京都,新宿区,西新宿`) also scored only 10 as Shift_JIS, and 49 as windows-1252, so chardet barely recognises Shift_JIS on short input at all. `Docs/csvxl.md` and `Docs/DataTable.md` tell Japanese users to name `shift_jis`.
- **Suggestion**: refuse a single-byte Latin answer when every high byte of the sample also forms a valid Shift_JIS pair and the Latin text would contain characters such as the C1 range or unusual accent sequences; or measure a pure-Go detector with stronger Japanese statistics against the same samples before switching.
- **Status**: pending

### [2026-10-06] — remove the deprecated names of `cli/commands` one release after they were deprecated
- **Where**: `cli/commands/commands.go`, `cli/commands/deprecated_names_test.go`, the `//nolint:staticcheck` line in `engine/dsl/api_test.go`, and the sentence under "Registering your own command" in `Docs/cli-dsl.md`
- **What**: `engine-dsl-register-command` deprecated `ExecContext`, `CommandHandler`, `CommandFlag`, `ArgLimit`, `Register`, `MaxArgs`, `FormArgs`, `FormArgsAt` and `OpenArgs` under the one-name rule of #211, because `engine/dsl` now provides them under the same names.
- **Suggestion**: delete them, the test, the `nolint` line and the sentence in the same release as the other Deprecated removals, with a BREAKING changelog entry. `BuildCobraCommands` then names its parameter as `*dsl.ExecContext`; `Registry`, `Dispatch`, `LookupCommand`, `SnapshotRegistry`, `DBConn`, `SanitizeHistoryLine`, `CloseAllDBConns` and `SaveEnvState` have no counterpart and stay.
- **Status**: pending

### [2026-10-03] — remove `cli/repl.DSLSession` and `NewDSLSession` one release after they were deprecated
- **Where**: `cli/repl/session.go`, `cli/repl/session_test.go`, and the note under "Go DSL Session API" in `Docs/cli-dsl.md`
- **What**: `dsl-outside-cli` deprecated them under the one-name rule of #211 (#260, EN-2): they are the same type and function as `engine/dsl`'s `Session` and `NewSession`.
- **Suggestion**: delete both files and the note in the same release as the other Deprecated removals, with a BREAKING changelog entry.
- **Status**: pending

### [2026-10-03] — remove the deprecated `Manager` names of `cli/env` one release after they were deprecated
- **Where**: `cli/env/env.go`, and the note under "Custom environment storage location" in `Docs/cli-dsl.md`
- **What**: `engine-dsl-manager` deprecated `Manager`, `NewManager`, `EnvironmentInfo`, `GlobalConfig`, `State`, `SerializedVariable` and `UnsavedVariable`, which `engine/dsl` provides under the same names (#260 follow-up). The 26 package-level functions that called the same method on `Default()` are already deleted (`remove-dev-deprecated-apis`).
- **Suggestion**: delete the seven names and the note in the same release as the other Deprecated removals, with a BREAKING changelog entry. `Default`, `ConfigKeys` and `ExportPayload` have no counterpart and stay; `Default` then returns the internal Manager type, which callers name as `dsl.Manager`.
- **Status**: pending

### [2026-10-02] — `Write` panics on a `uint64` above the `int64` range
- **Where**: `parquet/internal.go` `appendValue`, through `conv.ParseInt`
- **What**: measured by the second review of `parquet-ccl-streamed-sequences` on 2026-10-02: writing a table holding a `uint64` greater than `math.MaxInt64` panics with `ParseInt: value out of range`, against the rule that the library never panics. It predates that change.
- **Suggestion**: write such a column as `uint64`, or refuse the value with an error naming the column; decide which, since an `int64` column cannot hold it.
- **Status**: pending

### [2026-10-02] — three more things `ApplyCCL` and `FilterWithCCL` do that a loaded table does not
- **Where**: `parquet/ccl.go` (`applyStatement`, `FilterWithCCL`, `ApplyCCL`)
- **What**: measured by the adversarial reviews of `parquet-ccl-whole-file-aggregates` and `parquet-ccl-streamed-sequences` on 2026-10-02, all present before them. (1) On the streaming path a bare identifier such as `MAX(S)`, `LAG(S, 1)` or `CUMSUM(S)` finds a column named `S` by name, because that path neither binds the expression nor checks column letters, where `AddColUsingCCL` refuses it; in the same file `S > 0` reads nil and keeps no rows. The whole-column path binds as the table does. (2) `NEW('c') = 1; NEW('c') = 2` writes two columns named `c`, both holding 2, and `NEW('B') = B * 10` on a file that has `B` replaces it, where the loaded table keeps `B` and adds `B_1`. (3) On a file with no rows, the streaming filter `STDEV(A) > 0` keeps nothing without an error, where the loaded table, which evaluates a row-invariant expression once, fails with `STDEV requires at least 2 numeric values`.
- **Suggestion**: (1) bind and check the expression against the file's column names before reading, as the whole-column path does; (2) name a taken `NEW` column the way `ExecuteCCL` does; (3) evaluate a row-invariant filter once, as the table does. Each changes what a call returns, so they want a change of their own.
- **Status**: pending

### [2026-10-02] — `@.N` past the end of a table is a row of nils, not an error
- **Where**: `ccl.go` `dataTableContext.GetRowAt`
- **What**: it refuses only a negative row, so a row at or past the end reads as a row of nils. Measured on 2026-10-02: on a three-row table, `AddColUsingCCL("x", "COUNT(@.5000)")` gives 0 in every row with a nil error, while `A.5000` fails. `FilterWithCCL` and `ApplyCCL` fail on such a row, the whole-column path included, so `@.(# + 1)` on the last row is an error there and a row of nils on the table.
- **Suggestion**: refuse a row at or past the end in `GetRowAt` with the error `GetCell` gives. It turns a silent answer into an error.
- **Status**: pending

### [2026-10-03] — three smaller things the review of `py-results-keep-nan` measured
- **Where**: `decodeResultMessage`, `markNonFinite` and `restoreNumbers` in `py/pyresult.go`; the `reflect.Interface` case of `assignResult` in `py/pyresult_decode.go`
- **What**: measured on 2026-10-03 by the adversarial review of `py-results-keep-nan`, all new behaviour rather than regressions, since such messages failed outright before. (1) A message holding one NaN takes the slower path: on a 95 MB message of 500,000 rows by 10 columns it took 1.54 to 2.09 s and allocated 866 to 1,104 MB, against 513 ms and 341 MB without a NaN. Part of it is `markNonFinite` turning every number into a string to check its range; the check itself is needed, because go-json refuses a number too large for a float64 even with `UseNumber`, with a message quoting all of it. (2) Text `json.dumps` never writes is read as numbers: `-NaN` gives `-0`, `1Infinity` gives `11`, `NaN1` gives `0`, an uppercase `1E0` gives `+Inf`, and the slower path accepts data after the message, where the fast path refuses it. `insyra.Return` cannot produce any of these. (3) An `any` that already holds a pointer is replaced by the decoded map when the value holds a NaN, where a value without one is decoded into the pointer.
- **Suggestion**: (1) check the range only of a number token long enough to overflow, such as one over 300 characters or with an exponent, so ordinary numbers are copied without allocating; (2) refuse a NaN or an infinity name followed by a digit or a letter, a minus sign before `NaN`, and data after the message; (3) decode into the value an `any` already holds when it is a pointer, as JSON does.
- **Status**: pending

### [2026-10-01] — of two keys in a Python result that differ only in case, the later in sorted order wins
- **Where**: `decodeResultMessage` in `py/pyresult.go`, which decodes each message into `map[string]any`, and `assignStruct` in `py/pyresult_decode.go`, which takes an object's keys in sorted order
- **What**: an object's key order is gone once the message is a map, so a struct field that two keys match, one of them only without regard to case, takes the value of the later key in sorted order, where encoding/json takes the later key in the text. Measured by the review of `py-nested-table-results` on 2026-10-01: `{"key": 1, "Key": 2}` into a field `Key` gives 2 through encoding/json and 1 through the runner. `py-results-keep-large-integers` fixed the large integers this entry also recorded; the key order is what is left.
- **Suggestion**: leave it unless a result really holds such keys; otherwise decode objects in their text order with go-json's token stream, which costs a decoder of this package's own.
- **Status**: pending

### [2026-09-30] — on Windows, a write racing another write to the same path can fail with `Access is denied.`
- **Where**: the `os.Rename(tmpPath, path)` in `internal/utils/atomic_file.go` that every atomic writer shares (`parquet.Write`, `lpgen.GenerateLPFile`, `ToCSV`, `ToJSON`, `excel.Write`)
- **What**: when two goroutines rename their temporary files onto the same target at once, Windows can refuse one rename. It showed on the Windows leg of CI twice on 2026-09-30 (run 36614147428 on d4d9ba98, and the run on 86822acd), as `rename …\.shared.parquet.<n>.tmp …\shared.parquet: Access is denied.`, from `TestConcurrentWritesToOnePathDoNotMix`, which then required every `Write` to succeed. The refused write returns that error and removes its temporary file, and the file at the path is the other writer's whole table, so nothing is lost or mixed. 3d0e62dc made the test ask for that instead: each writer lands at least one file, the final file is one writer's whole table and no temporary file is left.
- **Suggestion**: if two writers racing for one path should both succeed on Windows, retry the rename a few times on `ERROR_ACCESS_DENIED` and `ERROR_SHARING_VIOLATION` in `internal/utils`, which covers every atomic writer. Otherwise leave it: the caller already gets an error it can retry.
- **Status**: pending

### [2026-09-30] — concurrent Python runs on Windows may find no pipe instance to connect to
- **Where**: `py/pyresult.go` `acceptIPC`, and `insyra._connect_ipc` in `py/builtin.go`
- **What**: go-winio creates a server pipe instance only when `Accept` is called (`makeConnectedServerPipe` in `listenerRoutine`, go-winio v0.6.2 `pipe.go`), so between one connection being accepted and the next `Accept`, no instance may be waiting. The Python side opens the pipe with `open()` once and does not retry, so a run whose `insyra.Return` lands in that window could fail with `ERROR_PIPE_BUSY`. Found by the adversarial review of `py-ipc-server-errors` on 2026-09-30 by reading the code; not reproduced, because no Windows host was available. It predates that change.
- **Suggestion**: run many concurrent `RunCode("insyra.Return(1)")` calls on Windows first. If they fail, retry the open in `_connect_ipc` a few times with a short sleep.
- **Status**: pending

### [2026-09-30] — `Float32Data` on an int64 tensor says the dtype "is not implemented"
- **Where**: `nn/tensor.go` `Float32Data`, `Int64Data`, `StringData`, `BoolData`, through `unsupportedDTypeError`
- **What**: each accessor reports a tensor of another dtype with the error meant for a dtype `nn` cannot hold: measured on 2026-09-30, `Float32Data` on an int64 tensor returns `dtype int64 is not implemented`, although int64 tensors are fully supported. `nn-one-name-per-thing` made `Float32Data` the one float32 accessor, so more callers now meet this message. Found by the review of that change.
- **Suggestion**: have the four accessors say what the tensor holds and what was asked for, such as `tensor is int64, not float32`, and keep `unsupportedDTypeError` for constructors and loaders refusing a dtype. It changes an error message only.
- **Status**: pending

### [2026-09-30] — three more second names in `nn` and `ml`
- **Where**: `nn/autodiff_cnn.go` `Tape.BatchNormTraining` ("a concise alias for BatchNormalizationTraining"); `nn/autodiff_catalog.go` `Tape.EmbeddingLookup` (`Tape.Embedding` with its two arguments swapped); `ml/pipeline.go` `TransformColumns` ("the functional spelling of NewColumnTransformer", returning the `Transformer` interface where `NewColumnTransformer` returns `*ColumnTransformer`)
- **What**: found while doing NN-1 and ML-2 under the one-name rule of #211. The review did not list any of them as a second name (it marked `EmbeddingLookup` and `TransformColumns` OK and filed `BatchNormTraining` under NN-3 for its positional options), so they were not in #264 or #265 and were left alone.
- **Suggestion**: deprecate the second name of each the way `nn-one-name-per-thing` did: keep `BatchNormalizationTraining` (the ONNX operator name the tape records), `Embedding` (the torch argument order, table first) and `NewColumnTransformer` (the concrete return, as ML-1 asked of every constructor).
- **Status**: pending

### [2026-09-29] — try an honest User-Agent against Yahoo before changing the Yahoo Finance default
- **Where**: `datafetch/yfinance.go` `defaultYFUserAgent`; go-yfinance v1.7.0's `defaultJA3` in `pkg/client/client.go`
- **What**: the owner ruled on 2026-09-29 (#252) to document the client's browser identity first, which `Docs/datafetch.md` now does, and to decide on the default after measuring. The default is a fixed Chrome 117 `User-Agent`, and go-yfinance opens every connection with Chrome's TLS fingerprint whatever the header says, so an honest header alone would pair an insyra name with Chrome's fingerprint. Whether Yahoo answers an honest `User-Agent` has not been tried.
- **Suggestion**: add an opt-in live test like `datafetch/twstock_live_test.go` and run it against Yahoo for a while with an honest header. If Yahoo answers, make it the default, the way `TWStock` sends `insyra-datafetch/<version>`, and decide whether to expose go-yfinance's `WithJA3` too. If it does not, replace the stale Chrome 117 string with go-yfinance's own rotation (`RandomUserAgent`). Either changes a default, so it needs a changelog entry.
- **Status**: pending

### [2026-09-28] — a `YFinanceConfig.Timeout` under one second becomes 15 seconds
- **Where**: `datafetch/yfinance.go` `YFinance`, `secs := int(normalized.Timeout / time.Second)`
- **What**: the timeout is handed to go-yfinance in whole seconds, so `Timeout: 500 * time.Millisecond` becomes 0, and CycleTLS v1.0.30 treats 0 as unset and uses 15 seconds (`clientBuilder` in its `client.go`). Found by the review of `datafetch-context` and read from the code; not run against Yahoo. `TestYFinanceTimeoutSeconds` pins the truncation of 1.5s to 1s but has no case below one second.
- **Suggestion**: round a positive timeout up to at least one second, or refuse a timeout under one second in `normalize`, since the backend cannot express it. Either changes what a caller gets, so it needs a changelog entry.
- **Status**: pending

### [2026-09-28] — an abandoned Yahoo Finance call may make later calls on the same client wait
- **Where**: `datafetch/yfinance.go` `runYF`, and go-yfinance v1.7.0's `client.Get` (holds the client's read lock for the whole request) and `SetCookies` (takes the write lock; every call's new `AuthManager` reaches it)
- **What**: when a Context method abandons a call that is stuck, for example in a TLS handshake, the call keeps the read lock. The next call on the same client fetches cookies again and blocks in `SetCookies` behind it, and every other `Get` queues behind that writer. The review of `datafetch-context` reproduced the lock order with go-yfinance's own `Client` against a local listener that stalls the handshake (`SetCookies` and a later `Get` still blocked after 5s), but not end to end, which needs Yahoo to answer the cookie request. `Docs/datafetch.md` states that a later call may have to wait.
- **Suggestion**: verify end to end with a proxy that stalls one connection (toxiproxy or similar). If it holds, the choices are a client per call, which costs the cookie and crumb requests every time, or waiting for the call instead of abandoning it, which gives up returning promptly; decide with the owner.
- **Status**: pending

### [2026-09-28] — only `History` and `Quote` honour `YFinanceConfig.Interval` and `Retries`
- **Where**: `datafetch/yfinance.go`, the 24 `YFTicker` methods built on `tickerTable` and `tickerValue` rather than `withRetries`
- **What**: `YFinanceConfig` documents `Interval` as the spacing between requests and `Retries` as the number of retries, and `Docs/datafetch.md` says the same, but only `History` and `Quote` wait for the limiter, retry a rate limit or a timeout, and turn go-yfinance's errors into `ErrRateLimited`, `ErrTimeout` and `ErrInvalidSymbol`. `Info`, `Dividends`, `OptionChain` and the rest send their request at once and return go-yfinance's error as it is, so `errors.Is(err, ErrRateLimited)` never matches them. Found by reading the code while adding the Context forms (`datafetch-context`), which kept this behaviour; not run against Yahoo.
- **Suggestion**: send every request through `withRetries`, which already has the limiter, the classification and the backoff. It changes the timing and the error values of those 24 methods, so it goes in a change of its own with a changelog entry.
- **Status**: pending

### [2026-09-28] — the long-format `stats` entry points log a column they cannot find
- **Where**: `stats/long_format.go` `readLongFormat`, which resolves each column with `GetCol` on a `Clone()` of the caller's table
- **What**: `stats` has no way to resolve a column selector without side effects: `GetCol` records the failure on the table's sticky `Err()`, so `long-format-entry-points` resolves on a copy and returns the copy's message as the error. The caller's `Err()` stays nil, but the failed lookup still writes its message to insyra's log. Measured on 2026-09-28: `TwoWayANOVAFromTable(dt, "Z", …)` on a three-column table returns `value column: column Z does not exist, the table has 3 column(s)` and also logs `[insyra - Error] DataTable.GetCol: column Z does not exist, the table has 3 column(s)`. `Docs/stats.md` states it. The copy also costs a full clone of the table.
- **Suggestion**: export one silent resolver from the root package, for example `(*DataTable).ColNumber(selector any) (int, error)` built on `lookupColSelector`, and use it here instead of `Clone` + `GetCol`. It adds a method to `IDataTable`, so decide it with the interface rules in Key Conventions.
- **Status**: pending

### [2026-09-28] — `ReadSlice2D` drops what a row longer than the first holds
- **Where**: `read.go` `ReadSlice2D`, which takes the column count from the first row
- **What**: measured on 2026-09-28: `ReadSlice2D([][]float64{{1}, {2, 3}})` returns a 2×1 table and a nil error; the `3` is gone, with no warning and nothing on `Err()`. A shorter row is padded with `nil`, which is fine. `chart-constructors-return-errors` made `gplot.CreateHeatmapChart` take a table and points `[][]float64` callers at `ReadSlice2D`, so a ragged grid that the heat map refused before is now silently cut. `Docs/gplot.md` and the changelog state it.
- **Suggestion**: size the table from the longest row and pad every shorter one, or refuse a row longer than the first with an error naming it. Either changes what a core function returns, so it is its own change.
- **Status**: pending, tracked in [#410](https://github.com/HazelnutParadise/insyra/issues/410)

### [2026-09-28] — two ways a chart constructor still panics on caller input
- **Where**: `plot/wordcloud.go` `CreateWordCloud`, the `map[any]float32` it counts in; `isNilList` in `plot/input.go` and `gplot/input.go`
- **What**: measured on 2026-09-28 by the review of `chart-constructors-return-errors`, both present before it. (1) `CreateWordCloud` on a list holding a slice cell (`dl.Append([]int{1, 2})`, or a `Cell([]byte{…})`) panics with `hash of unhashable type []int`, because the cell itself is the map key. (2) `plot` and, since `chart-shapes-one-rule`, `gplot` recognise a nil list behind an embedding through `insyra.IsNilList`. `stats` does not (`asDataList`, in the follow-up on three smaller things the dev merge's review measured). So does `py`: `pythonLiteral` in `py/py.go` calls `Data()` or `To2DSlice()` on an `IDataList` or `IDataTable` argument without checking for nil, and measured on 2026-10-03, `replacePlaceholders("x = $v1", (*insyra.DataList)(nil))`, which `RunCodef` reaches, panics with a nil pointer dereference, as does a nil `*insyra.DataTable`.
- **Suggestion**: (1) count by the text the chart shows, which merges `1` and `"1"` into one word, or by `encodeCell`, which keeps them apart; decide which a word cloud means. (2) one exported helper in the core that recognises a nil list behind an embedding, used by `plot`, `gplot`, `stats` and `py` alike; in `py` a nil list or table could be written as `None`, the way an untyped `nil` argument already is.
- **Status**: pending, tracked in [#411](https://github.com/HazelnutParadise/insyra/issues/411) (word cloud) and [#412](https://github.com/HazelnutParadise/insyra/issues/412) (nil wrapper)

### [2026-09-28] — `TestMultiDeviceDispatchMergesRangesAndReportsPlacement` fails on Windows when a shard finishes within one clock tick
- **Where**: `accel/multi_device_test.go`, the `assignment.WallTime <= 0` check; `accel/exact.go` sets `WallTime` from `time.Since`
- **What**: the Test workflow on 5226d0e5, a commit that only moved OpenSpec files, failed on `windows-latest` alone with `assignment did not report successful placement and wall time: … WallTime:0`, and a re-run of the same job was requested. The same test passed on Windows for the four commits pushed before it and on macOS and Linux every time. The likely cause, not verified on a Windows machine, is that the test's fake backend finishes a shard within one tick of the Windows clock, so `time.Since` returns 0.
- **Suggestion**: assert `WallTime >= 0` and check placement through `FallbackReason` alone, or give the fake backend a measurable delay. Whether `WallTime` 0 is an acceptable report for a real device is the question to settle first.
- **Status**: pending

### [2026-09-28] — a two-sided t or z p-value in the far tail rounds to 0, below the one-sided one
- **Where**: `stats/distutil.go` `tTwoTailedPValue` and the `TwoSided` arm of `zPValue`, both `2 * (1 - F(|x|))`; `stats/ztest.go`'s `sigma` checks
- **What**: the subtraction loses every digit once the p-value falls near 1e-16, so the two-sided p-value comes out 0 or too small, while the one-sided p-values `stats-test-settings` added use `F(-t)` and stay exact. Measured on 2026-09-28 with 40 observations cycling through 10.0 to 10.4: against `mu` 9.8, t = 17.66, the two-sided p-value is 0 where R's `t.test` gives 3.31e-20, and `Greater` gives 1.656e-20, matching R; against 9.9 the two-sided value is 4.44e-16 where R gives 5.10e-16. A two-sided p-value below the one-sided one is impossible. Separately, `SingleSampleZTest(x, 10, math.NaN())` returns a `NaN` statistic, p-value and interval with a nil error, because `sigma <= 0` is false for `NaN`; `TwoSampleZTest`'s sigmas and both tests' `mu` are not checked either.
- **Suggestion**: compute the two-sided value as `2 * F(-|x|)`, which is R's formula and moves a p-value above about 1e-15 only in its last digits, and refuse a `NaN` or infinite `sigma` or `mu`. Both change what a call returns, so they go in their own change with a changelog entry.
- **Status**: pending

### [2026-09-28] — the regression functions still take their settings three ways
- **Where**: `stats/regression_glm.go` `GLM`, `stats/regression_logistic.go` `LogisticRegression` and `LogisticRegressionWithOptions`, `stats/regression_poisson.go` `PoissonRegression` and `PoissonRegressionWithOptions`, and the `resolveConfidenceLevel` call in each
- **What**: `stats-test-settings` gave the hypothesis tests one form: settings in an optional trailing `opts ...XxxOptions`, several samples in one slice, and an out-of-range confidence level refused. The regression functions were outside #240 and still differ in three ways. `GLM(opts, y, xs...)` takes its options first and required, because its predictors are variadic. Logistic and Poisson regression each have a second name, `...WithOptions`, for the same reason, which the one-name rule of #211 does not allow. And their `ConfidenceLevel` falls back to 0.95 for any value outside (0, 1): measured on 2026-09-28, `LogisticRegressionWithOptions` with `ConfidenceLevel` 1.5 or `NaN` returns `ConfidenceLevel` 0.95 and the 95% interval `[-0.281, 2.624]` for the slope, with a nil error, where the tests now return an error.
- **Suggestion**: take the predictors as a `[]insyra.IDataList` followed by `opts ...XxxOptions`, keep one name per regression with the `...WithOptions` names as Deprecated wrappers for one release, and read the level through `resolveTestSettings`'s rule. Every regression call changes, so it is its own change; the reason for the slice is the one `stats-test-settings` gives for the k-sample tests.
- **Status**: pending

### [2026-09-28] — a rebuilt sheet leaves its old comments, drawing and table parts in the file
- **Where**: `internal/excelsheet/replace.go` `Replace`, through excelize's `DeleteSheet`; reached by `csvxl.AppendCSVToExcel` and `excel.Write` with `SheetExistsReplace`
- **What**: `DeleteSheet` removes the worksheet and its relationships but not the parts they pointed to. Measured on 2026-09-28: after replacing a sheet that had a comment and a table, `xl/comments1.xml`, `xl/drawings/vmlDrawing1.vml` and `xl/tables/table1.xml` are still in the saved file and in `[Content_Types].xml`, referenced by nothing, so the old comment text is still inside the file; excelize also refuses a new table under the old table's name (`the same name table already exists`). Not checked in Excel or LibreOffice, neither of which was available. `dev` records the same follow-up.
- **Suggestion**: open such a file in Excel and LibreOffice first. If either complains, or if leaving the old comment text in the file matters, remove the parts the old sheet's relationships pointed to before deleting it.
- **Status**: pending

### [2026-09-26] — CLI arguments a count cannot catch
- **Where**: `internal/dsl/commands/` — `show.go`, `fetch.go`, `knn.go`, `fillna.go`, `config.go`
- **What**: `cli-declared-arg-limits` made every command refuse an argument past its declared count. Auditing the 117 commands for it turned up six places where the count is right and an argument is still accepted and dropped, measured on 2026-09-26 (the sixth, `setrownames` dropping extra names, was fixed by `datatable-names-one-rule`): `show` on a scaler variable or on `accel.devices` ignores `<start> <end>`; `fetch yahoo AAPL calendar extra` ignores `extra`, because the count is per source and only some yahoo methods take an argument; `knn_neighbors` accepts `weighting`, which its Usage does not list and nothing reads; `fillna x mean limit 1` accepts `limit`, and `extrapolate`, for strategies that do not use them; and `config log-level` fails with the usage `config [key] [value]`, which says a key alone is allowed. `exit` being a no-op in one-shot and scripts is tracked separately in #328.
- **Suggestion**: each is a few lines in its own command: refuse the extra names, the range, the token, or the option, and make `config`'s Usage say `config [<key> <value>]` unless reading one key is wanted. They are independent, so they can go in one small change.
- **Status**: pending

### [2026-09-26] — remove the `ReadCSV_…` names and `CSVWriteOptions.SanitizeFormulas` one release after their replacements
- **Where**: `read.go` (`ReadCSV_File`, `ReadCSV_FileWithOptions`, `ReadCSV_String`, `ReadCSV_StringWithOptions`), `datatable_csv.go` (`ToCSVWithOptions`)
- **What**: `read-write-names` gave each reader and writer one name taking an optional options struct, by the owner's rulings on #213. `ReadJSON_File`, `ToJSON_Bytes` and `ToJSON_String` are already deleted (`remove-dev-deprecated-apis`); the names above stay one release as Deprecated wrappers that keep their old meaning, because 0.3.4 shipped them and `dev` has no deprecation for them.
- **Suggestion**: delete them, and `CSVWriteOptions.SanitizeFormulas` (a no-op since `csv-formula-guard-by-default` made the guard the default), with the tests that pin their old meaning (`TestDeprecatedReadWriteNamesKeepTheirMeaning`, `TestReadCSV_StringLegacyNoHeaderMatchesNoHeaderRow`) and a BREAKING changelog entry.
- **Status**: pending

### [2026-09-27] — outside the hypothesis tests, `stats` still numbers some positions from zero, and two paths let `NaN` through
- **Where**: the `predictor %d` label in `stats/regression_shared.go`; the `(index %d)` checks in `stats/regression.go`, `stats/regression_glm.go`, `stats/regression_poisson.go` and `stats/glm_irls.go`; `row %d column %d` and `column %d` in `stats/factor_analysis.go`; `columns %d and %d` in `stats/correlation.go`; `stats/pca.go`, which also reads cells with `ToFloat64Safe` alone; `stats/knn.go` `numericVectorFromDataList`
- **What**: every hypothesis test now counts the list and the position from one (`hypothesis-tests-refuse-non-finite`). Elsewhere the old numbering is still there. Measured on 2026-09-27: `LinearRegression(y, x1, x2)` with a blank at row 3 of `x2` says `predictor 1 contains a non-numeric value at row 3: <nil>`, `LogarithmicRegression` with `x = -2` at row 2 says `(index 1)`, and `FactorAnalysis` with text at row 2 of its second column says `non-numeric value at row 1 column 1: x`. The correlation and PCA column numbers are zero-based in the code and were not measured. Separately, `PCA` and `KNNRegress`'s targets check only that a cell converts, so a `NaN` or `+Inf` reaches the result with a nil error: `PCA` returns `NaN` eigenvalues, and `KNNRegress` predicts `NaN` or `+Inf`. `Docs/stats.md` states the `PCA` and `KNNRegress` behaviour.
- **Suggestion**: number every position from one, and read `PCA` and `numericVectorFromDataList` through `numericValues`. Both change what callers see, the error text in one case and an error where a result came back in the other, so decide first whether they go on 0.3.x the way the hypothesis tests did. That change rested on the documentation already saying such a value is never used.
- **Status**: pending

### [2026-09-27] — two one-shot commands on one environment lose one command's variables
- **Where**: `internal/dsl/env/state.go` `SaveVariables` (the save every command ends with) and `RestoreVariables` (the load it starts with)
- **What**: each command reads the whole `state.json`, runs, and writes the whole file back through the same `state.json.tmp` path. Two `insyra` commands against one environment at the same time each save their own copy, so the later rename wins and the variables the other command created are gone; if both write the temporary file at once, one rename can also fail. Found by the review of `cli-env-typed-state` on 2026-09-27, by reading the code; not reproduced. It predates that change, which did not alter the read-modify-write.
- **Suggestion**: a per-environment lock file held from restore to save, or a unique temporary name per writer plus a check that the file has not changed since it was read. The lock serialises commands, which a user running commands in parallel may not expect, so decide which.
- **Status**: pending

### [2026-09-27] — Auto reads an ISO-2022-KR or ISO-2022-CN file as UTF-8
- **Where**: `utils.go` `DetectEncoding`, whose UTF-8 check runs before chardet is asked; `internal/csv/decoder.go` `decoders`
- **What**: both encodings use only 7-bit bytes, so `DetectEncoding` accepts such a file as UTF-8 before chardet, which knows both, sees it. Measured on 2026-09-27: a 30-line Korean CSV written in ISO-2022-KR is detected as `utf-8`, and `csvxl.ReadCSVToString` returns its `ESC $ ) C` header and shift codes inside the cells with a nil error. x/text has no decoder for either, so naming the encoding fails with the unsupported-encoding error. `Docs/csvxl.md` states this.
- **Suggestion**: look for the ISO-2022 designator escape before the UTF-8 check and refuse the file with the unsupported-encoding error, the way IBM420 and IBM424 are refused. Decoding them would need a decoder x/text does not ship; both are rare enough in CSV files that the refusal is enough.
- **Status**: pending

### [2026-09-28] — what the typed `state.json` codec still accepts badly
- **Where**: `internal/dsl/env/state.go`, `internal/dsl/env/variable_codec.go`, `internal/dsl/env/cell_codec.go`
- **What**: found by the review of the dev merge, each measured on 2026-09-28. (1) A variable, column, row or table name that is not valid UTF-8 (a Big5 `.isr` script) is written with U+FFFD in its place, so two such column names come back as `��` and `��_1`, and two such variable names collide in the file and one is lost without `SaveVariables` reporting it. Cell contents are safe, because non-UTF-8 text in a cell is base64-encoded. (2) Decoding has no depth limit while encoding refuses a cell nested more than 64 levels, so a table read from a hand-edited or imported file is dropped, with a warning, at the next save. (3) Restoring a table whose file lists thousands of columns under one name is cubic in that count (2,000 columns: 8.4 s), and every one-shot command restores the whole environment. (4) A variable that could not be decoded is kept, but its reason is dropped: `vars` prints the internal type `env.unreadableVariable` and a command using it says only that it is not a DataTable.
- **Suggestion**: (1) report a name that is not valid UTF-8 as unsaved, or encode names the way cells are; (2) apply the encoder's depth limit when decoding and keep such a variable unreadable; (3) refuse duplicate column names when decoding, since no table the library builds has them; (4) keep the decode error on the unreadable variable and print it.
- **Status**: pending

### [2026-09-28] — `db connect` history masking leaves part of some passwords
- **Where**: `internal/dsl/commands/db_conn.go` `maskKVPasswords`, `maskDSNPassword`
- **What**: measured on 2026-09-28. In a key=value DSN, an unquoted value ends at a space for libpq and pgx, but the mask stops at `;` or `"`, so `password=ab;cd port=5` is written to `history.txt` as `password=***;cd port=5`. In a URL or a MySQL native DSN the mask takes the first `@`, while the drivers take the last, so `u:p@ss@h` is written as `u:***@ss@h`. The history file is private to the user (0600), but `env export` writes it into a file anyone may be sent. The first gap came with the masking dev added (677f6c53); the second was there before.
- **Suggestion**: choose the end of a value by dialect, `;` only for the ODBC-style `sqlserver` form, and take the last `@` before the host in the URL and MySQL forms. Add each measured case to the masking tests.
- **Status**: pending

### [2026-09-28] — three smaller things the dev merge's review measured
- **Where**: `internal/ccl/map_context.go` `MapContext.GetColData`; `stats/asdatalist.go`; `stats/nonparam_mwu.go` (the Hodges-Lehmann estimate)
- **What**: measured on 2026-09-28, all present before the merge. (1) `engine/ccl`'s `MapContext` hands a registered aggregate the caller's own slice; an aggregate that sorts it in place changes the caller's map and the rest of the expression (`ZZSORTFIRST(A) + A.0` gives 2 instead of 4). `dataTableContext` copies. (2) `asDataList` turns a nil `*DataList` into an empty list but not a nil value of a type that embeds one, so `TwoSampleTTest(x, (*W)(nil))` still panics. (3) `MannWhitneyU` allocates all n1·n2 pairwise differences for its estimate; two groups of six million values panic with `makeslice: cap out of range`, and smaller ones run out of memory first.
- **Suggestion**: (1) copy in the evaluator before it calls an aggregate or sequence function, so no context has to; (2) recover in `asDataList`, or look through an embedded pointer with reflection; (3) compute the median of the differences with a selection algorithm instead of materialising them.
- **Status**: pending

### [2026-09-28] — `nn` allocates from a size argument before anything checks it is sane
- **Where**: `nn/edge_sum.go` `NewEdgeTopology`; `nn` tensor constructors given a shape
- **What**: `NewEdgeTopology(nodes, nil, nil)` accepts any `nodes` up to `MaxInt32` and allocates four `int32` arrays of that length before any edge exists, about 32 GiB at the limit; `NewTensor` with a huge shape is the same kind of call. Running out of memory ends the process and cannot be recovered, against this line's rule that the library never ends the program. Found by the dev merge's review by reading the code; not run, to keep the machine up.
- **Suggestion**: decide a policy for allocations sized by an argument: a documented cap with an error above it, or allocating in proportion to the data actually given (the edges) rather than to a count. Either applies to more of `nn` than this one constructor.
- **Status**: pending

### [2026-09-27] — `AtomicDoAll` inside `AtomicDo` runs the other instances unlocked, so `AppendCols` inside a callback races
- **Where**: `internal/core/atomic.go` (the inline trust-zone path of `AtomicDoN`), reached by any method that calls `AtomicDoAll` while its receiver is held, such as `DataTable.AppendCols`
- **What**: 0.4 resolved an AB-BA deadlock (api-review IN-1) by running `AtomicDoAll` inline, without locking the other instances, when it is called inside an `AtomicDo`; `core-multilock-reentry` requires that. The cost is a data race. Measured on 2026-09-27 with `go test -race`: `dt.AtomicDo(func(t *DataTable) { t.AppendCols(col) })` in one goroutine and `col.Append(i)` in another report `DATA RACE` in three of three runs, the write at `datalist.go:108`. dev instead locks the other instances again (ddde3d45), which reopens the deadlock. The Key Conventions above tell callers to use `AtomicDoAll` from the outermost level, but a library method such as `AppendCols` calls it internally, so a caller who follows that rule and only calls `AppendCols` inside its own `AtomicDo` still runs unlocked without knowing.
- **Suggestion**: this changes a specified concurrency contract, so it needs the owner. Three ways out: keep the inline path and document that `AtomicDoAll` inside a callback does not lock (and fix the Key Conventions line); lock the others in the global order with a try-lock and fail the call with an error when one is busy; or make methods such as `AppendCols` copy the other instance under its own lock before entering the receiver's callback, so no library method nests at all.
- **Status**: pending (owner decision)

### [2026-09-27] — two ways a value on its way out still panics
- **Where**: `datatable_json.go` `jsonCell`; `plot/save_chart.go` `SaveHTML` and `SavePNG`
- **What**: `jsonCell` asks a cell for `fmt.Stringer` before it checks for a nil pointer, the defect 91e39e7c fixed for `Show`. Measured on 2026-09-27: `ToJSONString` on a table holding a nil `*T`, where `T` has a value-receiver `String`, panics with `value method … called using nil *T pointer`. Second, `SaveHTML` and `SavePNG` do not check for a `nil` chart, and a `nil` chart still satisfies `Renderable`. Since `chart-constructors-return-errors` every `plot.Create...` function returns an error with the `nil` chart, so it reaches a save only when the caller ignored that error: measured on 2026-09-27, `plot.SaveHTML((*charts.Bar)(nil), path)` panics with a nil pointer dereference, and `SavePNG` does the same. `Docs/plot.md` tells callers to check the error before saving.
- **Suggestion**: in `jsonCell`, check for a nil pointer before `fmt.Stringer`, as `internal/utils` now does. In `SaveHTML` and `SavePNG`, return an error for a nil chart, the way `gplot.SaveChart` already does, and change the note in `Docs/plot.md`.
- **Status**: pending

### [2026-09-27] — smaller defects the dev merge's review found on this line
- **Where**: `csvxl/convert.go` `saveSheetAsCsv`; `internal/ccl/stdlib_string.go` `REPEAT`; `ccl.go` `applyCCLOnDataTable`
- **What**: measured on 2026-09-27. (1) `saveSheetAsCsv` returns without its `cleanup()` when `GetRowVisible` fails (line 345), leaving the hidden `.<name>.*.tmp` file and its descriptor; every other error path cleans up. excelize only fails there for a row or sheet `GetRows` has just read, so it is hard to reach. (2) `REPEAT('', 100000000)` is refused with "result would exceed 67108864 bytes" although its result is empty. (3) `ExecuteCCL` evaluates a row-invariant aggregate on every row: on a 10,000-row column `NEW('C') = A / SUM(A)` took 535 ms where `AddColUsingCCL` with `A / SUM(A)` took 0.5 ms. Since the dev merge each of those evaluations also copies the column (`GetColData`), about 1.8 times slower again on 20,000 rows; folding removes both. `Docs/CCL.md` and the `ccl-performance` spec state the limit.
- **Suggestion**: (1) call `cleanup()` on that path; (2) return an empty string before the size check when the input is empty; (3) fold aggregates in statement mode the way expression mode does, measured before and after. Each is small and independent.
- **Status**: pending

### [2026-09-27] — CLI corners the skill audit measured
- **Where**: `internal/dsl/commands/timeseries.go` (`rolling`); `internal/dsl/commands/db.go` `db tables`; `internal/dsl/commands/run.go` against `internal/dsl/tokenize.go`; `internal/dsl/commands/hypothesis.go`; the `error:` line printer
- **What**: measured on 2026-09-27 with the CLI built from this branch. (1) `rolling … minobs` larger than the window logs an error, stores an empty DataList, prints `saved as` and exits 0, where `Docs/cli-dsl.md` says a command that cannot do what it was asked fails. (2) `db tables <conn> schema x` on SQLite accepts and ignores `schema`, against the rule that an argument a command does not use is refused. (3) `run` treats a backslash as an escape only before a quote or a backslash, while the REPL and `Session.ExecuteFile` treat it as escaping any character, so a Windows path in a `.isr` file reads differently under the two, although `Docs/cli-dsl.md` says they differ only in error handling. (4) With `NO_COLOR=1` set, the `error:` line is still printed in colour.
- **Suggestion**: (1) return the error so the command fails; (2) refuse `schema` on SQLite or document that it is accepted and has no effect; (3) give `ExecuteFile` the `run` tokenizer, or say how they differ; (4) route the error line through the same colour check as the rest of the output. Each is small and independent.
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

### [2026-09-17] — psych 2.6.5's `faRotations` tie-break picks a start that did not tie, and nobody upstream has been told
- **Where**: upstream `psych::faRotations`; recorded on our side in [stats/testdata/crosslang_baseline.R](stats/testdata/crosslang_baseline.R) and in the comment at `factorParityTol` in [stats/factor_analysis_test.go](stats/factor_analysis_test.go)
- **What**: when several rotation starts tie on the highest hyperplane count, psych breaks the tie by applying `which()` to the tied rows alone and then uses that result as a start number. `which()` returns a position within the subset, so with starts 1 and 3 tied and start 3 the simpler one, psych selects start 2, which never tied. The fit comparison that follows is computed and never assigned, so it has no effect. Our port selects by criterion value and does not share the defect; the only thing that depends on it is which solution psych's own baselines record.
- **Suggestion**: report it to the maintainer. There is no GitHub route: psych declares no `BugReports` URL, `revelle` has no psych repository, and `cran/psych` is a read-only mirror with issues disabled, so the only channel is the maintainer address in `DESCRIPTION` (`revelle@northwestern.edu`). A report needs the reproduction (hyperplane `c(.5,.4,.5,.3)` with complexity `c(1.3,1.0,1.1,1.0)` selects 2, not 3) and the fix — index back into the tied set at both steps, and assign the fit step. Sending it goes out under the owner's name, so it waits for the owner.
- **Status**: pending

### [2026-09-14] — `stats` functions outside the input guard still crash on a nil list
- **Where**: `stats/numericinput.go` `numericSlice`, reached from goroutines in `stats/regression_shared.go` `gatherRegressionInputs`; `Correlation` and `Covariance`, which reach `numericSlice` through `requireNumericPair`; and the functions that call `AtomicDo` or `Data` on an argument without converting it: `LogisticRegression`, `ChiSquareGoodnessOfFit`, `ChiSquareIndependenceTest`, `Silhouette`'s labels, `KNNClassify`'s labels, `KNNRegress`'s targets
- **What**: `numericSlice` checks only for a nil interface, so a typed nil `*DataList` reaches `AtomicDo` and panics, and `gatherRegressionInputs` calls it from goroutines it starts itself. Measured on this line on 2026-09-27: `LinearRegression(x, typedNil)`, `PoissonRegression(typedNil, x)`, `WeightedLinearRegression` with a typed nil in any argument and `LassoRegression(typedNil, …)` end the process with a nil-pointer panic that no caller can recover, and every other function named above panics in the caller's goroutine on a typed nil. The hypothesis tests are not on this list: they convert every argument through `asDataList` before any goroutine starts, so a nil list there gets the error an empty one gets. Nor are `Skewness` and `Kurtosis` since `core-utils-cleanup`: they read through `ProcessData`, which refuses a nil list with an error, and an empty sample was already an error for them.
- **Suggestion**: convert the remaining entry points through `asDataList`, or add a typed-nil check to `numericSlice` so the goroutines in `gatherRegressionInputs` get an error back instead of panicking, then widen `stats-input-type-guard` to name them. Decide first whether a nil list is an error or an empty sample. The hypothesis tests did not need that decision, because every one of them already refused an empty list.
- **Status**: pending

### [2026-09-14] — two deeply nested values with different leaves count as one
- **Where**: `cell_identity.go` `maxCellEncodeDepth` and the interface arm of `writeCellValue`
- **What**: a `[]any` level spends two encoding levels (the slice and the interface inside it), so a value nested more than 32 `[]any` deep reaches the limit of 64. Past it an interface is written as its type with no address, so two such values that differ only in their deepest leaf encode alike. Measured on this line on 2026-09-27: a list holding a depth-40 value with leaf 1 and two with leaf 2 reports `Count` 3 for either, while the same list at depth 30 reports 1 and 2. Grouping, pivoting and merging key on the same encoding. The answer is silently wrong.
- **Suggestion**: at the limit, unwrap the interface and write the address of the value inside it, which is what the comment above `maxCellEncodeDepth` says already happens.
- **Status**: pending

### [2026-09-12] — a bare `[]byte` still flattens in the constructors
- **Where**: `datalist.go` `flattenWithNilSupport`
- **What**: a `[]byte` cell is one value everywhere it is read — counted, matched, grouped and ordered by content — but `NewDataList([]byte{0, 255})` still produces two cells holding `0` and `255`, because the constructor flattens every slice. The owner ruled on 2026-09-12 that the flattening stays: it is what makes `NewDataList` read like constructing a pandas Series. `one-value-one-cell` gave that decision an escape hatch, `NewDataList(Cell(blob), …)`, so the remaining gap is only that a reader who writes the bare form and then searches for the blob gets 0 with nothing to explain it.
- **Suggestion**: documentation, not code. `Docs/DataList.md` now describes the flattening and `Cell` together; check that the `Count`/`Counter` examples build their list with `Append` or `Cell` so they are runnable as written, and consider whether `Count` should say something when it is handed a slice that the receiving list could not be holding.
- **Status**: pending

### [2026-09-14] — `Rolling.Apply` flattens a slice returned by its function
- **Where**: `datalist_window.go` `RollingDataList.Apply`
- **What**: it builds its result through `NewDataList`, which flattens every slice. Measured on 2026-09-14: on a four-row list, `Rolling(RollingOptions{Window: 2}).Apply` with a function returning `[]float64{1, 2}` gives seven cells, `[<nil> 1 2 1 2 1 2]`. `Shift` has since been fixed (it wraps existing cells); `Apply` was not, and a reviewer re-checked it statically on 2026-10-24.
- **Suggestion**: build the result with `Append`, or wrap each returned value with `Cell`, and add a regression test with a slice-returning function. The length and cells of the result change for such functions.
- **Status**: pending

### [2026-09-12] — `labelKey` still merges nested values that print alike
- **Where**: `datatable_encode.go` `labelKey`, its default arm
- **What**: `identify-uncomparable-cells` gave `encodeGroupKey` and `uniqueKey` a recursive encoder, so `[]any{1}` and `[]any{"1"}` are no longer one group. `labelKey` has the same non-recursive shape (`%T:%#v`), so it still merges them — `%#v` separates an int from a string but not `[]any{1}` from `[]any{1.0}`. It was left out on purpose: its integer rule is by value where cell identity is by type, so folding it into the same encoder would change what a label means, not just fix a collision.
- **Suggestion**: decide whether an encoder label is identity or value. If identity, point it at `encodeCell` and accept that `1` and `1.0` stop sharing a label. If value, it needs its own recursion with the value rule applied at every level. Either way it is a handful of lines once the question is answered.
- **Status**: pending

### [2026-09-12] — a self-referential slice takes the process down in `NewDataList`
- **Where**: `datalist.go` `flattenWithNilSupport`
- **What**: it recurses into every `reflect.Slice` with no depth limit, so a slice containing itself exhausts the stack. Measured on 2026-09-12: `cyclic := []any{1}; cyclic[0] = cyclic; insyra.NewDataList(cyclic)` ends with `fatal error: stack overflow`. That is not a panic, `recover` cannot catch it, and the library promises never to terminate. `encodeCell` was given a depth limit of 64 for exactly this reason; the flattener was not touched because it is the constructor's hot path and the fix should be measured against it.
- **Suggestion**: the same depth bound, or a visited-pointer set. A bound is cheaper and a 64-deep slice literal is already pathological; a visited set is exact but costs an allocation per construction. Measure `NewDataList` on a large flat slice before and after, because that path runs for every table built from a slice.
- **Status**: pending

### [2026-09-12] — reading a Parquet file and writing it back still changes some column types
- **Where**: `parquet/internal.go` `inferArrowType`
- **What**: the reader handles twenty Arrow types; the writer emits eight. `parquet-binary-is-bytes` added `Binary`, so a binary column now survives a round trip, but a `Date32` column still comes back as a timestamp, a decimal as its text, and an `Int16` as an `Int64`.
- **Suggestion**: `inferArrowType` infers from Go values, so it cannot tell an `int16` that came from a `Date32` column from any other. Carrying the source schema through a read would fix it properly; inferring `time.Time` to `Date64` would guess wrong on ordinary data. Worth doing only if round-tripping is a use case someone has.
- **Status**: pending

### [2026-09-11] — `insyra run` exits 0 when a line fails
- **Where**: `internal/dsl/commands/run.go`, the loop that prints `line N: <error>` and moves on
- **What**: `Docs/cli-dsl.md` says `run` continues after a failing line, and it does, but it then prints `script complete` and exits 0, so a shell script or CI job running `insyra run job.isr` cannot tell that a step failed. Measured on 2026-09-11: a script whose third line was rejected exited 0. The Go `Session.ExecuteFile` stops at the first error and returns it.
- **Suggestion**: keep continuing if that is the intended behaviour, but exit non-zero when any line failed (for example "script finished, 1 of 3 lines failed"), or add a stop-on-error option. Either way the exit code belongs in the docs.
- **Status**: pending

### [2026-09-07] — remove `Config.SetDontPanic` one release after `SetPanicOnError` shipped
- **Where**: `config.go` (`SetDontPanic`, `GetDontPanicStatus`)
- **What**: The library never terminates or panics by default. `LogFatal` records the error and returns; `Config.SetPanicOnError(true)` is the opt-in that turns any recorded error into a `panic` (never `os.Exit`). `SetDontPanic(v)` remains one release as a Deprecated alias for `SetPanicOnError(!v)` so existing callers keep compiling. Shipped in `make-errors-non-terminating` (2026-09-07).
- **Suggestion**: In the first release after the one that ships `make-errors-non-terminating`, delete `SetDontPanic` and `GetDontPanicStatus`, drop the alias note from `Docs/Configuration.md`, and add a BREAKING changelog entry. Do not let the alias drift into a second release.
- **Status**: pending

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

### [2026-08-01] — `ToF64Slice` still fabricates zeros for 54 callers outside `stats`
- **Where**: `datalist.go` `ToF64Slice`, and its callers in `plot/`, `gplot/`, `internal/dsl/`
- **What**: it routes every value through `insyra.ToFloat64`, which has no failure channel and yields `0` for anything it cannot parse, then returns a full-length slice — so a caller cannot tell a real zero from a value that was never read. `stats` was moved off it on 2026-08-01 after a blank among six observations was measured moving a Pearson coefficient from 0.9992 to 0.9879. `quant` followed on 2026-09-05 (`fix-quant-legacy-numeric-input`): its last five call sites — `SharpeRatio`, `MaxDrawdown`, `AnnualizedReturn`, `DeflatedSharpeRatio`, and `PBO`'s column loop — now read through `numericSeries`, so the whole package refuses an unreadable cell instead of zeroing it. On 2026-09-05 (`fix-api-review-batch-1`) `DataList.Rank`, `ExponentialSmoothing`, `DoubleExponentialSmoothing`, the six `*Interpolation` methods, and `stats.Skewness`/`Kurtosis` (which used the sibling `SliceToF64`) were moved off it as well, through the new `numericCells` read path. The remaining callers were left deliberately: they are display and reporting paths, where a fabricated zero shows up as a point on a chart rather than inside a coefficient.
- **Suggestion**: leave them, but decide rather than drift. The method's doc comment says a cell it cannot read becomes 0, and `chart-constructors-return-errors` wrote down what each chart does with one (`Docs/plot.md`, `Docs/gplot.md`, `Docs/cli-dsl.md`): `gplot` draws it as 0, while `plot`'s bar and line charts turn the Y axis into categories. A new numeric analysis must not use it.
- **Status**: pending

### [2026-08-01] — the GPU backend is verified on Apple and Metal only
- **Where**: `accel/`, the whole device path
- **What**: every numeric result the backend produces has been checked bit-for-bit against its CPU reference, but only on an Apple M3 through Metal. `add-accel-gpu-execution` required the same check on a Windows or Linux host with an NVIDIA or AMD GPU before archiving; no such machine was available and the task was closed without it. Bit-parity depends on both toolchains contracting multiply-add identically, which is a property of the platform rather than of the kernel — so it is measured where it runs and cannot be inferred for a platform nobody has run it on. Since then, on `dev`, the resident `EdgeSum` (M36), `tanh` on all 2^32 inputs (M37), the topology checkpoint (M39) and caller kernels (M40) have passed bit for bit on an NVIDIA GeForce GT 1030 over Vulkan; on this line the M39 checkpoint run also passed there. DirectX 12 has not been checked, nothing has run on AMD, and Vulkan has no out-of-bounds protection for a caller's kernel beyond what Insyra compiles in (insyra#555, gogpu/wgpu#370).
- **Suggestion**: run `INSYRA_ACCEL_GPU_TESTS=1 go test ./accel/...` on a non-Apple host with a discrete GPU. If parity fails there, the fix is not a kernel change but a per-platform gate: the exact-nearest operation already recomputes untrustworthy rows in `float64`, so a platform that cannot match bit-for-bit can widen that path rather than lose the operation. Also worth measuring there is whether the profitability threshold moves — PCIe transfer should push it up, not down, and the value in `accel/exact.go` is calibrated on unified memory.
- **Status**: pending

### [2026-08-01] — accel still transports strings that nothing can consume
- **Where**: `accel/dataset.go` (string buffers with offsets and data), `accel/cache.go` (their byte accounting)
- **What**: projection builds encoded-string buffers and the cache charges for them, but no operation accepts a string column — the sole remaining device operation requires numeric columns. This is left over from `add-accel-string-kernels-phase-2`, withdrawn on the same day: string kernels produce new values, which the acceleration rules place behind an explicit opt-in rather than a future phase.
- **Suggestion**: leave it or remove it, but decide rather than drift. Keeping it costs a little projection work on tables with string columns and would be needed again by any future string operation; removing it trims code that is currently unreachable. Neither is urgent.
- **Status**: pending

### [2026-07-11] — chromedp chain left at pre-refresh versions (two independent blockers)
- **Where**: `go.mod` — `chromedp v0.12.1`, `cdproto v0.0.0-20250120090109-d38428e4d9c8` (pulled in via `go-echarts/snapshot-chromedp`)
- **What**: two blockers held the chain back. (1) `chromedp v0.15.0+` and newer `cdproto` require go >= 1.26; this line's directive is 1.26.8, so that one no longer applies here. (2) From `v0.13.0` chromedp requires `go-json-experiment/json`, whose generic variadics panic govulncheck's SSA pass ("got jsontext.Value, want variadic parameter of unnamed slice or string type"). Measured on dev on 2026-09-24: x/vuln v1.3.0 and v1.7.0 built with go1.25.14 both panic on it, and v1.7.0 built with go1.26.5 completes. This line's Vulnerability Scan job builds x/vuln v1.3.0 with Go 1.26.x, a combination nobody has measured. The chain moved to dev's `v0.12.1` when dev was merged in on 2026-09-27, the newest version below `go-json-experiment`.
- **Suggestion**: at this line's next dependency refresh, take the whole chain to its newest version and run the Vulnerability Scan job's own govulncheck (v1.3.0 under Go 1.26.x) on it; if it panics, move the job to x/vuln v1.7.0 in the same change.
- **Status**: pending
