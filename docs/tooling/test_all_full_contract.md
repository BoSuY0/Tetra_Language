# Linux full test-all contract planning

The opt-in `verify plan-full` command builds an expected contract for
`separate.test-all-full` on Linux x64. It reads named Git objects, not the
working tree, and starts no tests. A successful plan is not a test verdict.
It does not change any existing gate, CI workflow, runner, or release rule.

Choose an approved commit independently of the candidate and run the verifier
and summary checker from trusted builds. Retain the approved contract,
expected plan, and observation outside the candidate's writable workspace:

```sh
verify plan-full --approved "$approved_sha" --print-contract >expected-contract.json
contract_sha=$(sha256sum expected-contract.json | cut -d ' ' -f1)
verify plan-full --approved "$approved_sha" --head "$candidate_sha" \
  --attempt "$attempt_id" >expected-plan.json
```

Abort on a nonzero exit; do not use the output file from a rejected invocation.
An unchanged test ID does not authorize a different fixture, oracle,
discovery rule, or adapter. Review meaningful revisions separately and select
the new approved commit explicitly. Do not copy the approved SHA from candidate
output. Full IDs are required, so mutable branch names are not accepted.

The versioned contract uses `scripts/ci/test-tiers.json` for the profile and
approved dispositions, validates its script pins against Git objects, and
checks the existing full step IDs against the approved wrapper. It pins the
selected Go test sources, example and test fixture inputs, runner and validator
sources, and workspace module files by Git path, file mode, and object ID.
The native pending entries must match the canonical Go gate. The 249 verify
skip rules in the initial input are retained as verify policy, not treated as
passes in test-all. The two compatibility-optional report checks still owe
their existing terminal steps.

Full and stabilization use the same required ownership audit step. In the
approved wrapper, a configured, independently pinned audit binary selects
the captured invocation; otherwise the wrapper runs the validator through
`go run` with the existing audit file and expected status. The planner checks
this exact mutually exclusive dispatch and counts it as one obligation. It
does not choose a path or prove which one ran. Only the captured path can
provide a replay binding for its exact binary, input, argv, environment
and original failure. The fallback can retain a local audit step failure
but does not qualify for that replay. A bad capture pin stops the wrapper
at capture setup; it does not fall back to `go run`.

The v2 plan binds the candidate commit and tree, profile, Linux host platform,
exact wrapper step IDs, contract digest, and attempt ID. Supply it to the
existing SWO-41 checker along with its independently retained observation:

```sh
validate-test-all-summary --summary "$report_dir/summary.json" \
  --shadow-plan expected-plan.json --shadow-contract-sha256 "$contract_sha" \
  --shadow-observation retained-observation.json
```

The observation must bind the exact bytes emitted in `expected-plan.json`. A
legacy plan cannot satisfy an explicitly pinned contract. Existing v1 callers
can continue using the legacy check without the contract flag. The same
required failure precedence and artifact checks apply. In particular the host
smoke needs runtime evidence, while the five cross-target smoke steps owe
build evidence for their named targets.

## Scope

This slice checks the 38 wrapper obligations and the six existing smoke
report modes. The Go source inventory is a conservative Git-source check, not
an independent `go list` or subtest inventory. Nested Go, rejection, and
smoke-case terminal rosters are not checked individually by this planner.
Their existing runners and validators still own those checks. Selected
fixture and implementation pins are not an exhaustive dependency closure.

Quick, stabilization, the merge and cold verify profiles, the canonical
standalone CI job, the platform UI/runtime matrix, nightly, and release are
outside v2. They retain their existing entrypoints and checks. A profile needs
its own independently approved inputs and evidence boundaries before it can
use this contract. A digest binds bytes, not the identity or authority of
whoever selected the commits, built the verifier, or observed execution.

## Approved nested inventory

`verify plan-full --nested` emits `tetra.test-all.shadow-plan.v3`, adding an
approved inventory to the same full wrapper binding. This is opt-in: v2
output and the existing comparator are unchanged. Do not strip the nested
field or downgrade to v2 if the requested comparison needs child evidence.

```sh
verify plan-full --approved "$approved_sha" --head "$candidate_sha" \
  --attempt "$attempt_id" --nested >expected-nested-plan.json
verify nested-inventory --approved "$approved_sha" --profile historical-exact-memory
```

The nested model carries `families[]` with a parent step, protocol, pinned Git
inputs, and `revision_sha256` (the SHA-256 of its compact JSON with that field
empty). A required child is named by its exact ID, target and result mode;
native report children also name their artifact. The inventory is expected
metadata, never terminal evidence. A wrapper PASS or a child-supplied name or
version does not satisfy any child. Compare against the independently retained
v3 plan; the nested revision does not authenticate evidence. Any
`unresolved` entries leave that profile's proof incomplete.

- `separate.test-all-full` requires nine native suite reports and four named
  cgo-on refusal tests underneath the canonical repository gate. The four
  native pending cases are explicit dispositions, not successes. A build is
  not a suite report. The validator's required case sets are not closed case
  rosters, so native case totals, cgo subtests and broad Go discovery remain
  unresolved here.
- `cold.sharded-historical-soaks` and `historical-exact-memory` describe
  the same 36 approved leaf IDs with different protocols. The former uses
  `TETRA_MEMORY_SOAK_TIER=light`; the latter uses the historical empty value
  and requires the exact-memory protocol, not a light terminal. The catalog
  does not admit either workload or claim coverage for the other cold legs.
- `unicode17-release-conformance` is the independent opt-in whole-file scope,
  not every release or verify profile. It selects the two whole-corpus runs
  and their ten named negative-control terminals, with the exhaustive switch
  set to `1` and Bidi range overrides empty. The approved verify skip policy
  outside that opt-in is unchanged. Dynamic batch inventory remains unresolved.

`nested-inventory` reads pinned Git inputs only. Unknown profiles and hosts
return an incomplete error, and neither command discovers all active Go
packages or dynamic subtests from source scans. No current evidence writer or
protected consumer is activated by generating these files.

### Independently approved Go roster

An opt-in v3 Linux full plan can consume an approved, versioned snapshot of
the canonical Go stage:

```sh
verify plan-full --approved "$approved_sha" --head "$candidate_sha" \
  --attempt "$attempt_id" --nested --go-roster "$approved_roster" \
  --go-roster-sha256 "$retained_roster_sha"
```

The two roster arguments must come from a trusted caller. Select its SHA-256
independently; hashing the candidate's own discovery output does not approve
it. No reviewed broad snapshot is bundled. Without one, the v3 plan still
names the original broad Go inventory gap.

`tetra.verify.approved-go-roster.v1` represents the reviewed output of
independent active package discovery and compiled test-binary listing, not
source grep, a timing file, or a run's PASS report. It binds the approved
source tree, exact candidate tree, profile, Linux x64 platform, four canonical
package patterns and the stock unsharded Go environment in
`canonicalGoRosterEnv`. A different tree or light/exact-sharder/exhaustive
configuration needs its own independently reviewed inventory. This importer
does not run Go discovery and does not establish the snapshot's provenance.

Each `packages` row declares its repository directory, import path, active
Go files, and top-level case names with their assertion path. Additional
`assertions` pin other reviewed fixture or oracle inputs. Pins use path,
Git object ID and mode. Production Go file pins must match the exact
candidate tree; assertion and active test file pins must also match the
approved tree. Package import paths are checked against the approved
workspace. A declaration lookup checks each supplied name against its
assertion file but does not discover completeness. Optional `skip_reason`
accepts only a known approved rule under bound conditions. It is not an
observed skip or a pass.

The resulting `canonical.go` family includes the snapshot digest, coverage,
and package and test obligations. `go-package/IMPORT_PATH` owes either
`build` (no selected test files) or `go-test-package`; a test ID
`./DIRECTORY/TestName` owes `run`. Key results by both family ID and child
ID: the same Go name can also run in the separately configured cgo family.
`known-subset` keeps the broad gap;
`active-top-level` replaces it with the dynamic-subtest and runtime
applicability gap. Neither claims complete acceptance. The independent
exact/light/Unicode inventories and existing runner and comparator are
unchanged.

### Read-only local nested comparison

Pass the independently retained raw v3 plan and approved contract, their
expected SHA-256 digests, and the exact attempt report root:

```sh
validate-test-all-summary compare-nested --report-dir "$report_dir" \
  --plan "$expected_plan" --plan-sha256 "$retained_plan_sha" \
  --contract "$expected_contract" --contract-sha256 "$retained_contract_sha"
```

The command compares local captures only. A bound required failure returns
1; an incomplete comparison returns 2. The protected result remains
`incomplete`: these local files do not establish the executed revision or
independent provider custody. The existing v1/v2 comparison is unchanged
and refuses v3 plans.

Cgo requires the separate same-attempt invocation and the exact named
test's run and terminal events. The group exit is separate and is never
a per-test exit. Native success needs the target metadata and all nine
reports checked by the suites-only validator. The current producer confirms
the nine report digests but does not retain or bind the validated
`targets.json`, so no native pass is credited. A bound nonzero native
command exit is still a local failure. Pending and unresolved cases, and
the unobserved `canonical.go` family, cannot pass from wrapper success.

### Drafting a scoped Go roster

Select a trusted commit independently of the candidate and name one literal,
non-root package directory:

```sh
verify draft-go-roster --approved "$selected_sha" --package internal/strictjson >draft.json
```

The draft stages the selected package subtree and workspace module files from
Git objects in a private scratch directory, not the current worktree. It uses
the pinned Linux full Go settings, disables module downloads, and uses
temporary Go caches. A real `go list -json` supplies the active files and `go test -c`
builds without coverage or custom tags. The resulting binary's
`-test.list=.` output supplies names; source parsing only maps them to pinned
assertion files. Benchmarks are not ordinary `go test` obligations. No test
body or runtime skip is recorded. Listing can execute package initializers;
use only a trusted commit. This is not a sandbox.

The scoped command refuses missing inputs, unsupported vendor layouts, and
custom `TestMain`. It does not stage source outside the selected subtree:
if compilation needs an unstaged dependency, the draft fails.
It writes only a `known-subset` with the same selected Git tree in both tree
fields. The proposed SHA-256 on stderr identifies those bytes for review; it
is not an approval or a digest to forward automatically to a protected plan.

For an `active-top-level` snapshot, an independent collector must reconcile
the complete package set against a separately verified expansion of all four
canonical patterns on the exact tree and profile, including packages without
test files. For each package it must bind the complete active file selection
and list the matching test binary under the same toolchain and build
settings. Review the selected trees, package/test sets and assertion
revisions before retaining the digest separately. Unavailable or unmatched
packages and configurations keep the broad gap unresolved. Even a complete
top-level listing cannot settle dynamic subtests or runtime applicability.

### Reconciling the Go package set

The reconciliation check consumes a separately retained enumeration and an
assembled SWO-59 `known-subset` draft. It uses Git objects only; it does not
run discovery, build a test binary, or change `plan-full`:

```sh
verify reconcile-go-roster --approved "$approved_sha" --head "$candidate_sha" \
  --enumeration "$package_expansions" --enumeration-sha256 "$retained_expansions_sha" \
  --draft "$assembled_draft"
```

Both commits must resolve to the same independently approved tree. Changing
the enumeration digest does not allow a different tree, runner policy, or Go
variant. This slice does not define cross-tree approval. It reads the four
unsharded patterns and the pinned build settings from the approved
`scripts/ci/test.sh` run policy, not its help text or the candidate worktree.
It supports the four canonical workspace modules, without nested workspace
layouts, vendoring, or replacements outside those modules.

The `tetra.verify.go-package-enumeration.v1` artifact binds `approved_tree`,
`tree`, `profile`, `platform`, and the canonical `environment`. It requires
`unresolved: []` and one nonempty expansion per pattern. Each expansion has
its literal `pattern`, `errors: []`, and `packages` with repository directory,
import path, and the active Go file pins from discovery (`path`, `git_oid`,
and `git_mode`). Duplicate rows within an expansion are invalid; overlapping
expansions must agree on the full identity and active file set. Packages
without test files belong in both inputs, with an empty `cases` array in the
draft. The checker requires exact package and active file set equality and
checks revisions against Git before reporting a match.

There is no independent full enumeration producer connected here. A digest
computed from candidate discovery or from the draft does not satisfy the
independence requirement. A match reports package and source agreement only:
names from individual drafts still require independent listing review. It
does not attest initialization safety, test execution, dynamic subtests, or
runtime applicability. The command emits no approval, roster or protected
receipt, and does not upgrade `known-subset` or remove any unresolved gap.

### Producing a package enumeration proposal

An authorized observer can collect metadata from a separately selected
commit without running repository code:

```sh
verify enumerate-go-roster --approved "$selected_sha" \
  --toolchain-cache "$prepared_go_cache" >enumeration.draft.json
```

The cache must already contain the Linux amd64 Go 1.26.5 installation and
the canonical toolchain module archive. The observer verifies the archive
against the existing full-toolchain pin and checks the installed files before
invoking that absolute Go binary with `GOTOOLCHAIN=local`. It checks the actual
reported Go version, workspace and build settings. VCS resolution and
inherited Go settings are disabled. The module cache starts empty and is
separate from the toolchain cache. With no dependency manifest, module
downloads are also disabled.

The observer streams a Git export into private task scratch, checks every
file's exact blob and mode against the selected tree, and makes the source
read-only before listing. Dirty files are not staged. Unsupported workspace
layouts, missing files (including export-filter omissions), foreign module
resolution, or any incomplete listing fail without a complete JSON proposal.
The current implementation cannot use externally cached dependencies; a
workspace that needs them for discovery remains unresolved.

It runs one metadata-only `go list -json` per approved unsharded pattern. It
records selected Go files and build-only packages without building or running
test binaries. The proposed digest on stderr does not authorize its own
artifact. The observer must run independently, and reviewers must separately
verify the complete per-package binary lists and assertion revisions before
retaining an approved top-level snapshot digest. The proposal does not
attest test names, initialization safety, execution or runtime applicability.

#### Offline dependency inputs

The empty module cache is deliberate. `go list` loads ordinary imports even
without `-deps`; omitting `-deps` only limits which package rows are printed.
If an active package needs an external module that cannot be resolved using
the selected workspace, standard library and cache, the listing can fail or
report an incomplete package or dependency error. Neither is a proposal.
Listing selected test files does not resolve their test-only imports.

In this workspace, the compiler's x64 decoder imports
`golang.org/x/arch/x86/x86asm` and `compiler/go.mod` requires `v0.31.0`. The
roster verifier imports `golang.org/x/mod/modfile`, with `v0.37.0` required
by `tools/go.mod`. Both modules have content and module-file checksums in
the respective `go.sum` files. The CLI's in-tree replacements do not provide
those external bytes. These are confirmed direct requirements, not a computed
dependency closure or an observation of a full repository listing.

The full verifier seals a copy of the caller's module cache; this preserves
its identity during a run but is not an independent approval of its contents.
The standalone static V2 bootstrap's reviewed inventory covers its narrower
closure and pins only the x/arch source ZIP, not the ZIPs for this workspace's
whole discovery closure. Neither is interchangeable with an approved
whole-workspace dependency provision.

An observer can supply an independently reviewed, exact dependency input
for canonical metadata listing by adding both flags:

```sh
  --dependency-manifest "$absolute_manifest" \
  --dependency-manifest-sha256 "$independently_retained_input_sha"
```

The raw manifest uses schema `tetra.verify.go-roster-dependencies.v1` and
mode `canonical-go-list-metadata`. It binds `approved_commit`,
`approved_tree`, the full `profile` and `platform`, `go_version`, and
`toolchain_archive_sha256`. Its `input_git_blobs` maps the tier inventory,
repository gate, full wrapper, workspace file, each workspace `go.mod`,
and all present workspace and module sum files to their exact Git blob
IDs. An omitted or extra revision refuses the manifest.

Each entry in `modules` names a literal Go module `path` and canonical
`version` and pins `mod_sha256`. An archive entry also pins both
`info_sha256` and `zip_sha256`. Those files belong next to the manifest
under `proxy/<Go-escaped-path>/@v/<Go-escaped-version>.mod` (and
`.info`/`.zip` for archives). No caller-supplied search path, existing
cache, proxy URL, or fallback is used. Only named, digest-matching files
are copied into a private read-only file proxy. Go's module-file H1 is
checked against the committed sums. Before listing, pinned Go downloads
the explicit archives from that proxy to the fresh cache and both H1
values must match the committed sums. A metadata-only entry cannot
supply package source. An incomplete listing still produces no proposal.

This does not provide a reviewed dependency closure for the repository,
identify its runtime imports, or approve the resulting enumeration.
Keep the independently selected digest with the proposal. Independently
review the real metadata and compiled test listings before pinning any
roster; dynamic subtests and runtime applicability stay unresolved.
