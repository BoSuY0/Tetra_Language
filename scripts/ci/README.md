# scripts/ci

CI-facing entrypoints live here.

For Linux x64 without Go, Node or Python, run the
[native gate](../../testdata/selfhost/NATIVE_CI.md) with a bundled self-hosted compiler.
It reports its own result. It does not change the legacy gate below.

Pushes and pull requests run the Linux bootstrap, native smoke suite, all source
tests in examples, lib and packages, a copied CLI outside the checkout, and
frontend and CLI tests. The two slow Surface
fixtures run in the full CLI suite at night. The nightly workflow also runs the
full compiler, memory, semantics, and v1.0 release test packages.
The other jobs remain manual.

Run `bash scripts/ci/standalone-cli.sh ./tetra` after bootstrap to compile and
run the standalone programs. Run `bash scripts/ci/check-new-file-names.sh`
after staging to apply the same file name rule that CI applies to new files.

`test.sh` is the canonical Go test-suite entrypoint. There is no root-level
compatibility wrapper. Its formatting gate uses gofmt from the pinned Go
distribution, so a different formatter on `PATH` cannot change the result.
When the canonical runner supplies `GOCACHE` and `GOTMPDIR` together, the
line-length validator uses the same Go cache as the rest of that run.
The Linux CI job sets `TETRA_CI_NATIVE_CLI` to its verified self-hosted
compiler. Standalone runs build their own copy from the native seed.
The x86, x64 and x32 suites require all four ILP32 island and actor cases.
Each standalone run writes the native reports to a new
`.cache/ci-linux-native/run-*` directory.

The sharded Linux gate rejects unapproved skips. For the browser and shader
checks, provide Chromium, Firefox with a display (Xvfb works), a Wayland
session for the native window, Vulkan headers and a Vulkan 1.1 driver.
Bootstrap `./tetra` for signed Studio materialization. Build the reference
CLI from `./cli/cmd/tetra` with the pinned Go environment for the separate
Surface window round trip. Set these variables before running the gate:

```bash
export TETRA_SURFACE_TEST_CLI="$PWD/.cache/reference-tetra"
export TETRA_STUDIO_TODEX="$PWD/examples/apps/tetra_studio/tetra_studio.tdx"
export TETRA_STUDIO_FIREFOX_HEADED=1
export TETRA_SHADER_VULKAN_TEST=1
```

Use the absolute path of your reference CLI. If you use Xvfb alongside
Wayland, select X11 for Firefox with `MOZ_ENABLE_WAYLAND=0 GDK_BACKEND=x11`.

The Linux CI TOON gate also uses that bootstrap executable and hands its
validated canonical JSON manifest to the job's docs verification step.
TOON and docs still validate the same reports and tracked manifest bytes.

The canonical Go stage uses `.cache/ci-bin/go-shard` with the package settings
in `test-shards.json` and timing estimates in `test-durations.json`. It writes
`results.json`, `tests.json`, and per-shard streams to a private directory
under `.cache/ci-test-*`. The script removes that directory on exit. It keeps
`.cache/ci-go-build` for the shared Go cache, unless the caller supplies `GOCACHE`.

Local runs use Go's result cache. Use `--fresh` or `TETRA_TEST_FRESH=1` to run
without that cache. CI and release runs request fresh tests. Set
`TETRA_GO_SHARDS=0` for the unsharded Go command. Both modes cover the four
workspace modules. An observed run keeps its existing fresh command and
defaults to unsharded execution.

The seccomp compiler test checks all projected rows and 4,096 deterministic
differential records per program by default. Set
`TETRA_EXHAUSTIVE_SECCOMP_ORACLE=1` to run the independent 1,048,576-record
campaign and check the full verification receipt. Nightly CI and the v1.0
release gate set this flag. The verification command still requires the full
campaign to produce a receipt.

The canonical script allows 16 jobs, of which at most four hold compiler
slots. Each regular shard can run up to six parallel tests.
A quiet or soak shard limits parallel tests to its assigned CPUs.
The standalone runner defaults to four jobs and keeps a 3 GiB memory
reserve. Use `--max-heavy` to lower the limit.
With `--max-slots=N` only N jobs hold a compiler slot at once and
`--max-heavy` may go up to 16. With `--light-rss-mib`, a test shard holds no slot
when its package's `rss_mib` (`default_rss_mib` for a package that is not listed)
is below that value, and the Go builds of the test binaries hold none either.
Evidence runs retain their limit of three compiler slots.
Tests marked `parallel_quiet_tests` keep their existing deadlines on idle CPUs.

Pinned tests stay together before the runner balances shard durations. A group
with an unknown duration stays in the catch-all shard. The runner vets selected
packages together, then repeats vet per package only if the shared check fails.
The CLI loads conditional skip rules from `test-tiers.json`. It approves a skip
only when the test, message, and observed condition match. Other skips fail the run.

`test-shards.json` also places the tests of `compiler/tests/memory` whose traced
native runs have a fixed 30 s limit and so need CPUs that are not crowded:

- Soak shards (`soak_shards`, `soak_cpus_per_shard`, `soak_wide_cpus`) get CPUs
  that no other job uses. The canonical runner turns off swap for each soak job
  and checks its counters when user systemd is available. On other hosts it
  rejects measurements if the machine swap counters change. These settings and the times in
  `test-durations.json` describe the 2,000,000-round form. `light_soaks` replaces
  them when the job environment has `TETRA_MEMORY_SOAK_TIER=light`.
- `own_cpus` is a block of CPUs for the package's other light shards. They take
  turns there, one CPU each, and no other job uses the block.
- `quiet_tests` are shards of their own that run after every other job, on the
  three fastest cores.

For the historical Tetra memory suite on Linux amd64, pass
`--exact-memory-slots N` to `tools/cmd/go-shard` and include
`./compiler/tests/memory` in the packages. Set `TETRA_MEMORY_SOAK_TIER=full`.
Use the pinned Go environment from `test.sh` and fresh repository-local
`GOCACHE` and `GOTMPDIR` directories for a cold measurement.

The runner starts the selected parents of the two-million-round tests first.
It runs each parent with all its children. Each native slot gets one thread
on a distinct physical core. The runner reads per-CPU idle time before
and after test preparation. It ranks cores by reported maximum frequency
times the mean idle fraction of their allowed threads, then selects the
least busy thread. This adds no sampling delay. Without a complete time
sample it uses the frequency order. Other
tests use the remaining cores, never a sibling of a reserved CPU. Quiet
tests still wait. All memory soak groups share the same
`N` native slots. The maximum is the host default, or a smaller explicit
`TETRA_MEMORY_SOAK_SLOTS` limit. The runner rejects proof skips and light
worker slots in this mode. For each selected historical case, `results.json`
records the actual kernel sample count. A parent pass without the child's
historical marker, exact reading and individual pass is a failure.

The exact-memory CLI requires the existing user systemd job runner. Swap is
disabled for each soak and its descendants only. Missing job counters or
any pages swapped by the job invalidate the result. The report includes
the job's CPU mask and swap counters. With only the memory package selected,
one Go command builds its test binary and runs the same vet checks.

To prepare other packages while the historical tests run, add
`--pipeline-exact --exact-memory-cpus CPU_LIST` to the same command. Supply
one allowed logical CPU ID per physical core and match the number in
`--exact-memory-slots`. Use comma-separated IDs or ranges. Leave at least
three other physical cores available. The runner rejects two threads from
the same core. Other jobs in this run use the remaining cores while the
historical tests run. This mode cannot reserve cores against unrelated
processes. Leave out the new flags to keep the existing schedule.

Add `--batch-build-only` to compile packages without tests in one batch after
shared vet. If the batch fails, the runner builds each package separately.

The optional `--exact-ready-first` policy requires the historical exact
pipeline and a match to the archived memory sources. It waits for Go parent
barriers, then gives native CPUs to the longest ready tests first. It still
requires fresh individual passes and exact sample counts. If the source
digest differs, the runner refuses this policy rather than reusing timings.

`test-all.sh` is the canonical summarized release/stabilization test runner.
There is no root-level compatibility wrapper.
Quick mode runs the Go stage once and writes its output under the report
directory. Full and stabilization modes run the canonical `test.sh` once.
Their safety-readiness stage requires that same run to pass, then validates
the current CLI feature report. It does not repeat the safety Go tests.

A step stops at its first failed command, and that command's status is the result.

All three modes run the `tetra test sources` stage once. It uses the test core, which
fails for a test file or a test that its table does not name:

```sh
scripts/dev/verify list --check
scripts/dev/verify run group:source --fresh --budget=600s
```

Full and stabilization modes then save the CLI report of the same tests as
`tetra-test-report.json` and check its structure. The independent ABI, atomic and fuzz
suites still run through `test.sh`.

The `docs verification` stage of these modes runs the
[documentation check](../../tools/native_docs/README.md) in the test core. It replaced the Go
command `verify-docs`, whose closed lists refuse new modules of the library. The Surface, actor and
memory release gates still call that command, because the tests of the Go tree pin their text.

The older verifier compares a run with the declarations that the frozen Go parser finds:

```sh
go run ./tools/cmd/repo validate-test-report --run-native=./tetra \
  --source-roots=examples,lib --source-target=linux-x64
```

It reads test declarations before starting the CLI. It checks each
relative filename, declaration index and name in order, and requires every case
to pass. It compares source file hashes before and after the run. Use an isolated
checkout if concurrent edits are possible: a temporary edit restored during the
run can escape that comparison. Add `--source-jobs=4` to enable parallel files and
timing output. The Go parser refuses the newer syntax of `packages/tetra-types`, so the
root `packages` fails. No CI stage uses this verifier for the sources.

The roots may be a subset of `examples`, `lib` and `packages`. Discovery includes fragments
as separate files, skips hidden directories and capsule manifests, and ignores
the Surface engine import alias. Other symlinks and duplicate roots fail.
Benchmarks occupy declaration indices but are not source tests.
For a subset, add `--source-run='^(first|last)$'`. The verifier accepts literal
text, anchors, parentheses and alternatives, a subset of the native regular expressions.
An empty selection fails. To check an existing JSON or TOON report, replace
`--run-native=./tetra` with `--report=PATH` and use the same roots, target and filter.
This checks the result against current declarations but cannot prove when it ran.
Without a source selection, `--report` checks only the nonempty report structure
and contiguous indices. It also accepts well-formed failure reports.

## Verify native runs

Use a current native compiler. Pass `--compiler=PATH` after the action to select
a local bootstrap instead of `./tetra`. The Linux x64 runner uses the same three
roots as CI.

```sh
scripts/ci/verify native run --jobs=4 --cache --repeat=3
scripts/ci/verify native run --jobs=4 --affected
scripts/ci/verify native history
scripts/ci/verify native repro RUN_ID
scripts/ci/verify native bisect GOOD_ID BAD_ID
```

Verify snapshots nonhidden source trees (`.t4` and `.tetra` only), stores reports
under `.cache/verify/native`, and checks source and compiler hashes before and
after execution. Each CLI invocation has a two-minute limit. A replay uses the
same compiler digest, source image, jobs, cache option and selection. It cannot
reproduce external files, host state or timing. History has no automatic expiry.
Bisect replays recorded snapshots to locate the transition for the first common
passing then failing case. It rejects inconsistent results. It does not search Git.

`--affected` compares native input digests with the last passing run if the latest
run passed with the same compiler and job count. A changed inventory or failed
run forces a full run. If nothing changed, the command reports a skip, returns 1
and records no pass. Use full runs for tests that read external data.
`--repeat` runs the full selection 1–20 times. Mixed outcomes for the same case,
input digest, compiler, job count and cache option are marked flaky. Any failed attempt fails
the run. A failed replay returns 1 even when it reproduces the original failure.

```sh
scripts/ci/verify native mutate --file examples/cli/projects/dogfood_cli/src/main.tetra --limit 5
scripts/ci/verify native property --file invariant.t4 --seed 9 --cases 32 --bound 100
```

Experiments run on private source copies. Mutation requires a passing baseline.
It changes one boolean, equality or arithmetic operator at a time outside test
and benchmark bodies. The budget is 1–100 mutations. Invalid mutants are counted
separately. Survivors or no killed mutants return 1.

For a property, supply a standalone source without tests, for example:

```text
func invariant(value: Int) -> Bool:
    return value < 7
```

The runner generates up to 256 integer inputs, starting with boundary cases.
It checks the first failure again, shrinks it toward zero and prints the saved
source path. Run `./tetra test PATH` to replay it. The example shrinks to 7.
For nonmonotone properties the result need not be the smallest failing input.

## Reconcile test-all results

To reconcile one attempt locally without changing how it runs:

```sh
go run ./tools/cmd/repo validate-test-all-summary --summary REPORT/summary.json \
  --shadow-plan EXPECTED.json --shadow-observation OBSERVED.json
```

The caller supplies both JSON files independently of the report directory:

- Before execution, retain a `tetra.test-all.shadow-plan.v1` object with
  `schema`, `candidate_sha` and `candidate_tree` (full Git IDs),
  a unique `attempt_id`, `mode` (`quick`, `full`, or `stabilization`),
  `profile` (`separate.test-all-<mode>`), and the finalized
  `required_steps` array of step names. Use the existing profile inventory,
  not discovered outcomes or the advisory `verify plan-quick` output.
- Retain a `tetra.test-all.shadow-observation.v1` object with the same
  observed identity fields, the exact plan file's `plan_sha256`, and
  `artifacts`, a map from relative filenames to lowercase SHA-256 digests
  captured for that attempt. A pass needs the selected `summary.json` or
  `summary.toon`, its step logs, and the smoke JSON the validator checks:
  native host smoke for every profile and the five build smokes for full
  or stabilization. Do not rebuild the observation from a later report.
  If a required step fails, retain its first failure as
  `required_failure: {"step":"…","exit_code":1}` (with the observed exit code)
  separately from the report files.

A matching retained failure wins even if the report is lost or replaced.
The validator binary exits 0 for `SHADOW PASS`, 1 for `SHADOW FAIL`, or 2
for `SHADOW INCOMPLETE` (including a missing or mismatched artifact).
Digests bind bytes, not who ran the steps or where. This check does not
establish provenance, approve a plan, publish a required check, or confer
release authority. The normal runner and structural validation are unchanged.

Add `--shadow-failure-json` to emit a read-only
`tetra.test-all.shadow-failure.v1` diagnostic on stdout only for a bound
failure. The exit stays 1 even if report artifacts or diagnostic output
are lost. It names the first required failure, its target when known, and
local evidence with matching digests. Evidence with missing bytes or a
conflicting failure record is marked unavailable. A matching smoke file
is raw evidence, not a cause classification. Cause remains `unknown`.

Exact reproduction is unavailable from these reports: the displayed
command loses argv boundaries, and test-all does not retain the exact
input bytes and execution environment required by `verify repro`. The
diagnostic never prints the command as a replay recipe, runs report text,
copies raw logs, or retries the step.

For a caller that captured the existing **ownership production audit**
as a pinned validator binary, the verifier can retain a local bundle and
perform one explicit diagnostic replay:

```sh
scripts/ci/verify repro --test-all record BINDING.json FAILURE.json STEP.log VALIDATOR
scripts/ci/verify repro --test-all replay BINDING.json FAILURE.json STEP.log VALIDATOR
```

`FAILURE.json` is the same-attempt shadow failure diagnostic for the first
required failure, with a bound step log and exit 1. The independent
`tetra.verify.test-all-repro-binding.v1` JSON has `schema`, the same
`candidate_sha`, `candidate_tree`, `attempt_id`, `plan_sha256`, `mode`,
and `profile`, plus `target` (`linux/amd64`), `toolchain`
(`go1.26.5-X:nodwarf5`), and SHA-256 digests `executable_sha256`,
`input_sha256`, `diagnostic_sha256`, and `original_log_sha256`. It requires
the original observed `env` array `["LANG=C","TZ=UTC"]` and the exact
`argv` array:

```json
["./validate-ownership-audit", "--audit",
 "docs/release/production/ownership_production_audit.md", "--expected-status", "achieved"]
```

Retain this binding independently of the report. Do not derive invocation
data from the display command: the stock test-all `go run` invocation does
not capture this context and cannot be imported as this supported mode.
The bundle pins the audit blob in the expected Git tree. Keep that object,
the independently pinned executable, and the original log; the verifier
does not copy raw logs or environment values outside the fixed allowlist.
The replay uses fresh local staging, an explicit fixed invocation and a
separate ledger and ID. The first replay claim consumes the local
allowance even if interrupted. Recording success means the bundle was
stored; replay returns 1 for the original FAIL even if the diagnostic
passes. Refused or unavailable evidence returns 2 without running a step.
This is local diagnostic evidence, not provenance, promotion, or permission
to run another profile. Other steps still report reproduction unavailable.

To collect evidence while running the existing Linux amd64 full profile,
set `TETRA_TEST_ALL_CAPTURE_PLAN` to the independently prepared SWO-45
v2 full plan and set `TETRA_TEST_ALL_CAPTURE_PLAN_SHA256` and
`TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256` to the independently expected
digests. Use a fresh report directory and the planned tracked checkout.
The same attempt ID cannot start again in that checkout.

The opt-in runner writes `shadow-observation.json` beside its canonical
JSON summary. `shadow-capture/*-terminal.json` records each observed exit,
planned disposition and result mode, and the log digest. Runtime/build
smoke rows also retain the expected target and available matching JSON
digest. The Go-suite entry binds only its terminal outcome and log,
not a complete nested Go inventory or replayable Go inputs. Missing
evidence never becomes a pass; the first required nonzero result is
retained separately before report collection. No output grants admission.

For a replayable audit, build the static, single-purpose Go validator from
`./tools/internal/verify/auditfacts/cmd` with the pinned settings above.
Supply the path of the resulting `validate-ownership-audit` in
`TETRA_TEST_ALL_CAPTURE_AUDIT` and its independently expected digest in
`TETRA_TEST_ALL_CAPTURE_AUDIT_SHA256`. The opted-in audit runs its fixed
argv/env once against the Git-pinned audit bytes and hashes its actual
log output. When it is the primary failure, the runner writes
`shadow-capture/audit-repro-binding.json` and `shadow-capture/failure.json`;
use those files and the original log and validator with the command above
after checking the binding against your independent plan and tool pins. Without the
audit pin, the runner keeps the stock audit and does not offer exact replay.
These files are local, candidate-side observations; independent custody
and the contract-bound consumer remain separate. With capture unset, the
runner keeps its original commands and output.

An independently pinned SWO-57 v3 Linux full plan also enables nested
capture inside the existing `repo test script` step. It must match the
approved and checked-out input revisions. The additive
`shadow-capture/nested-observation.json` binds unique known family/child
terminals to the same attempt, tree, and raw plan digest. Its artifact
paths are relative to the original report directory.

- Native x86/x64/x32 ABI, atomic and fuzz reports each have their own
  actual process exit and captured report digest. In v3, the existing
  `--suites-only` command runs once on ten kernel-sealed snapshots of
  the original `targets.json` and nine suite reports. Its mode, exact
  argv, exit, input context and mapping from those temporary descriptor
  paths to retained report-relative hashes are recorded in
  `shadow-capture/nested-native-validation.json`
  (`tetra.test-all.native-validation.v1`). Descriptor paths describe
  that invocation; they are not reopened by the comparator. A local
  native pass requires all ten retained artifacts beneath the same
  report root and the corresponding bound successful validation.
  Loss of a companion can't turn a known suite or validator failure
  into a pass. The validator's group exit is not a suite exit.
- Only v3 capture changes the cgo command's output format to `-json`.
  Selection, count, timeout and cgo setting stay the same. The actual
  group argv, environment and exit go to `nested-cgo-invocation.json`
  under `shadow-capture/`. Child rows use exact package/test events;
  missing, skipped or conflicting successes stay incomplete. There are
  no per-test exit codes. Retained artifacts are projections of the
  named Go events, not arbitrary test output.

Unsupported or not-started families do not emit success rows. The v3
plan retains unresolved rosters, including unmodeled Go tests. There
are no pending native cases. This is not the historical exact or
exhaustive Unicode profile, a comparator verdict, or protected custody.

A Linux full v3 plan with a pinned `canonical.go` roster can also emit
`shadow-capture/canonical-go-observation.json`
(`tetra.test-all.canonical-go-observation.v1`). Only the existing
unsharded command in `repo test script` receives `-json`. Its four
package patterns, flags, environment, exit, and position before cgo
and native checks stay the same. Sharded execution keeps its command
and writes an unresolved sidecar; its per-shard records don't attest
the ordinary invocation. Quick, stabilization, and other profiles
without this opt-in don't change.

The sidecar binds the attempt, candidate tree, raw plan digest and
family revision. It carries actual argv and process exit when observed,
the digest of Go stdout, and an allowlist of matching effective
environment values. Mismatches name the keys without retaining their
arbitrary values. Projection rows are keyed by `(family_id,id)`.
`package` and optional `test` are exact Go event identities, including
the exact subtest name when pinned. `terminal_action` describes a parsed
event; it is not the row's `status` (`pass`, `fail`, or `incomplete`).
A pass requires fresh matching events and a complete, successful
invocation. Unseen or skipped cases never inherit the package pass.
A no-test package is not certified as buildable or inapplicable from
these events. Cached, duplicate, stale, malformed, or partial evidence
cannot qualify a pass; bound failures survive malformed or duplicate
evidence. Unpinned dynamic cases are not covered by this sidecar.

Temporary Go stdout and the projected staging receipt are removed with
the attempt scratch. Go stderr and the exit diagnostic still go to the
ordinary step log; JSON stdout isn't copied to it. The sidecar retains
no event output text, environment paths, or independently approved
roster or authority.

Before the broad Go command, `test.sh` provisions the publication lock declared
in `verify-slot-manifest.json` for clean checkouts. It leaves a matching existing
lock in place and refuses symlinks or mismatched contents. The authority
validator still requires the lock and never provisions it itself.

Other CI workflows may still delegate to stable legacy scripts until their
implementation slices migrate.

`json-toon-assurance.sh` is the shared strict JSON and TOON v3.3 assurance
entrypoint. Its `pr`, `nightly`, and `release` profiles use fixed fuzz budgets
and emit exact-SHA evidence validated by `validate-toon-v33-conformance`.

## verify

`scripts/ci/verify` runs Go tests. Every other test has a row in the table of the
[test core](../../tools/native_verify/README.md), which `scripts/dev/verify` starts. That core can
also start a Go test by name and then calls this tool.

### Exact cold acceptance candidate (Linux amd64)

`scripts/ci/verify full --cold-exact` is a separate opt-in prototype.
It does not change `verify full --cold`. The launcher refuses before it
creates a scope or starts a build if `test-exact-cold.json` lists unresolved
requirements or if the host has no reviewed `test-exact-admission.json`
policy. The checked-in profile still has unresolved requirements. No fixture
or archived run qualifies as a fresh exact receipt.

The candidate extends the checked-in `test-tiers.json` plan. It keeps the
four-module binary inventory, formatting and graph gates, cgo refusals,
cache-free reference build, independent native bootstrap, nine native
reports and two named live-only tests.
The shard report must identify only those two tests as required live work, and
the live leg must record each fresh pass once. Maps remain an optional,
separate recording pass; test-all and release checks keep their own receipts.
`test-exact-cold.json` adds the 36 named two-million-round cases with original
per-leaf counts (240,001,304 total), both native cap controls, and both
whole-file Unicode 17 plans (91,707 bidi and 19,338 line-break rows, including
both failure-status checks). The historic sample counts are acceptance
expectations, never a replacement for fresh measurements.

The launcher shares one 300-second monotonic clock with
`scripts/ci/verify-exact-keeper.py`. The keeper accounts for the verifier
bootstrap before the first build and passes the original deadline to the
verifier. The verifier builds in fresh task-owned Go scratch, routes the
live-only tests separately, and collects kernel CPU and swap counters.
The receipt also requires independent evidence of compiler concurrency and
no surviving descendants. A successful exact run never publishes a light
anchor.

The admitted runner shares one typed lane map and resource meter with the
outer legs. The first layout uses three disjoint one-core quiet lanes. The
global work-to-quiet transition waits for every ordinary task to finish.
After the quiet tests, the verifier reruns `go env GOROOT` and `command -v go`
and rechecks the original fingerprints, without reopening a work lane.
Those two read-only jobs and their scope receipts are required. The meter
rejects CPU-time overruns using terminal counters; it isn't a hard cumulative
CPU quota. Kernel scope evidence doesn't replace the compiler-transaction
ledger or its provenance. The final receipt binds the saved scope ledger,
compiler ledger, and executable/hook inventory by content digest.

Checkout-bound Graphify/CodeGraph data and runtimes, a private Btrfs slot,
pinned Go inputs, a short enough sealed socket path, and measured kernel
admission are prerequisites. Missing or stale graph data is an incomplete
gate, not an approved skip. The separate Windows/macOS runtime jobs and their
remote artifacts aren't executable locally; that doesn't qualify Linux
Wayland/accessibility, x32, or the paired broker profiles as skipped. The
failed historical product sweep includes held profiles and private inputs; it
does not establish their applicable inventory. Resolve those against the
checked-in workflows and observed host prerequisites before an acceptance
run. Verify twice on the same clean source/profile and comparable physical
core masks with fresh caches and the full clock each time.

`verify run <selector>...` runs the named Go tests. A selector can name a test,
a recognized subtest, a test file, a package, or a test ID as a receipt prints
it (`./pkg/TestName`). `--budget=120s` is the default;
`--fail-fast`, `--jsonl`, `--no-wait`, and `--fresh` change the request;
`--fresh` consults no proofs and joins no shared work. `--record`
reruns eligible named tests to collect entry evidence. `--mutate` tries up to
three changes after the named tests pass. Mutation is informational; its report
is stored with the run. Use
`verify show <run> [--failures]` for the receipt and failure output. Use
`verify run --run=<run>` to wait for a detached run. Exit codes are 0 for a
pass, 1 for a test failure, 2 for infrastructure or incomplete work, 3 for a
running detached request, and 4 for a refused request.

Ordinary sealed named runs verify the image after execution and write a
receipt. They retain failing images for `verify repro`. Use `--retain-pass`
to archive a passing image for later comparison. Recording, mutation, owned
inputs, and shared execution still keep passing images. Existing requests
using `--fresh --no-retain-pass` remain supported.

Named graph tests capture the generated indexes and the local CodeGraph tool.
To include these files for another named test, pass `--graph-inputs`.

Ordinary quick Btrfs slots can start from a read-only snapshot of the raw
checkout. The verifier copies changed files and recreates writable scratch
before it prepares trust. Full captures and recording use the normal copy path.
Quick trust can reuse generator outputs if a confined run recorded all inputs
and the inputs still match. If the namespace or observation is unavailable,
the verifier derives trust as before.

That pass cannot serve as a new image for `verify bisect`, a later `--own` run,
or a changed-since-green failure report. The normal cleanup policy still applies
to older images. The option does not promise to free disk space.

If the verifier source changes and the launcher cannot rebuild it, the
launcher prints the build error and exits with status 2. Only `verify show`
may open an existing receipt with the last successfully built verifier.

To explain an advisory quick selection for an explicit base and candidate:

```sh
scripts/ci/verify plan-quick --base BASE --head HEAD
```

The base must be an ancestor of the clean checked-out candidate. The JSON
plan identifies both commits and trees, the base quick contract's digest,
its mandatory core, and affected Go package IDs with reasons. For source
edits it includes known transitive production and test importers; a change
confined to an ordinary Go test file selects its owning package. It uses
the pinned Linux amd64, cgo-disabled Go package metadata, not a graph cache.

`broader_required` means the diff or package metadata cannot support a
narrow plan. Additions, deletions, renames, sensitive paths, generated or
non-Go inputs, and dirty or incomplete checkouts are examples. Recorded
top-level test seconds are partial historical work, not elapsed time or a
five-minute promise. Units without estimates are marked unknown.

This command only plans. It does not run tests, change the broad Go check
in `test-all.sh --quick`, or replace any full, historical exact, Unicode,
required, or release check. An exit status of zero means JSON was written,
not that a test passed.

To run the supported named subset as a separate advisory check:

```sh
scripts/ci/verify run-quick --base BASE --head HEAD
```

This supports body-only edits in one existing, ordinary Go test file under
`internal/` or in the reviewed Go-only packages `compiler/actorwire` and
`tools/internal/reportdecode`. The additional packages must belong to the
base test inventory and resolve to their pinned workspace module, active
test files, and reviewed Go import closure in the sealed slot. Native,
embedded, or unreviewed package inputs require broader coverage. Other
compiler, CLI, and tools packages remain plan-only; in particular CLI
setup can depend on compiler runtime and trust inputs.

The test names must already exist, be unambiguous, and not be
referenced elsewhere in the package. The rest of the file and tree must be
unchanged. A custom `TestMain`, helper or fixture edits, inactive or
live-only tests, and unsupported inputs require broader coverage. The
verifier checks the commit, tree, Go package inputs and exact test IDs in a
sealed Btrfs slot before launching. It excludes ignored inputs and generated
seeds and runs the selected cases fresh through the existing named runner.

The JSON reports only the advisory result. Exit 0 means every named case
passed; 1 means every case produced an outcome and at least one failed;
2 means incomplete, including skips or missing terminal events; and 4 means
`broader_required` or invalid usage.
The command never falls back to a package-wide or full run. The quick
profile core and broad Go check remain outstanding, along with full,
historical exact, Unicode, CI and release requirements. The fixed scope
does not imply a five-minute guarantee.

Add `--observe-named` to retain a local launch and terminal observation for
one ordinary top-level Go case. It writes `quick-named-observation.json`
beside the existing attempt files if the single case has a matching fresh
Go start and terminal. The record references exact lines in `results.jsonl`
by offset, size and digest; it does not copy the stream. It includes the
executor request's argv, directory and allowlisted Go settings as supplied
to the runner, and labels any timestamps as Go JSON named run/terminal
events. It does not verify the exact executable or module closure, attest
an independent observer, or establish a comparable full-run time basis.
If observation is unavailable, the advisory result and exit are unchanged.

Before relying on advisory selection beyond local feedback, compare it with
the unchanged required profiles on the same pinned trees in shadow. Track
missed required signals, executed checks, applicable skips and exceptions,
and time to the first useful result; a count of named tests isn't parity.
Do not change required checks or publish release status from this command.

To see which tests exercised a compiler Go function, name the file and function:

```sh
scripts/ci/verify explain compiler/ir/format/tobj/object_clone.go:CloneObject
```

`mapped: true` means a recorded run executed a coverage block for that
subject on matching compiler sources. `coverage_runs` lists those runs.
After a source edit, `historical_coverage_runs` lists earlier hits for the same
file or named function. An ordinal function ID cannot match across edits.
`coverage.state` describes the available records: `known`, `partial`, or
`unknown`. An empty list does not mean that no test covers the subject.

To collect an observation, run one exact top-level compiler test explicitly:

```sh
scripts/ci/verify coverage ./compiler/ir/format/tobj/TestCloneObjectKeepsNilAndEmptyApart
```

This command needs a sealed Btrfs slot and process accounting. Its time budget
is 120 s. It records positive coverage from the Go test process, including
setup code. It does not measure code in separate compiler processes, certify
a test pass for reuse, or change which tests can be skipped.

When `TETRA_MEMORY_SOAK_TIER` is not set, `verify run` uses the light memory
soak: 200,000 rounds, with counters and peak memory read at exit. An explicitly
empty value selects the 2,000,000-round step-by-step form. `verify full` runs
the light form too: `test-tiers.json` sets the variable to `light` for every job
of a complete check.

For a named run, the estimate uses timings from the selected soak form.
A pass timed at zero counts as 10 ms. An unknown test gets the largest known
top-level test time in its package, with a minimum of 30 s. The estimate also
adds process overhead once per job: the median of the last five available
single-test measurements for the package, or 1 s without measurements.
Time spent waiting for admission is not part of a process measurement.
If the estimate exceeds the budget, request fewer tests or raise `--budget`.

Both the estimate and execution place the longest estimated jobs first on
four workers. Ordinary requests group top-level tests by package. Pin groups
stay together and a subtest-only selector keeps its scope. When a job includes
a parent test and one of its subtests, the estimate counts the subtest once.
Timing estimates never
authorize a skip, raise the hard deadline, or reserve extra compiler slots.

Named selection still checks current Git paths, build constraints, and Go
declarations in the live and captured trees. A path request parses matching
files; a bare test name only needs files that contain its identifier. A typo
falls back to the full index for suggestions. Full checks still use the full
index. The launcher still hashes every source file before using its binary;
it batches hash inputs without changing the fingerprint.

The runner writes complete test events already available together and syncs
the result file before reporting any failure in that batch. It does not wait
for another event to fill a batch.

The deep tier holds checks that run only on request, before a release. Set
`TETRA_MEMORY_SOAK_TIER=full` to run the 2,000,000-round soaks in the Go gate.
For a named run, use
`TETRA_MEMORY_SOAK_TIER=full scripts/ci/verify run --fresh <soak tests>` with a
`--budget` that fits them. One case takes 100 to 220 s. If the tier is empty or
unset, the 200,000-round light soaks run.
`TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1` runs the two whole-file Unicode 17
conformance tests in `compiler/tests/semantics`
(`TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime` and
`TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime`). Without that
variable both are approved skips, and the range and single-case tests in the
same file run as the sample; for line breaks they cover cases 128-6399 of
19,338. The line-break run took 722 s in a complete check, so name it with
`--budget=20m`.

File removal does not delay an answer. A request moves its old slot and any
retired image into `.cache/v-retired`. A detached cleaner removes them after the
response, at idle priority, and logs to `.cache/verify/retired-cleaner.log`. Do
not delete a held tree or its record by hand. A request waits for removal only
when measured Btrfs metadata is short. Retention keeps the latest passing and
failing images of up to four most recently active owners, leased images, and
cold anchors; other images follow the count and size bounds. When the owners'
images alone exceed the bounds, the least recently active owners lose that
protection first; the most recent owner always keeps it.
`TETRA_VERIFY_SUBSCRIBER` names the owner.

On Btrfs, the runner captures a fixed-path slot and a private Git view. A quick
run does not record a Git tree. The tracked `.cache/.ignore` is a named writable
exception: its captured bytes are included in the image identity and checked
before and after tests. A
transient change restored between those checks is not detected. A capture can
combine concurrent live edits, so its receipt is not a full-check receipt.
Other inputs and writers are listed in `verify-slot-manifest.json`.

`verify full` refuses without a usable cold anchor. `verify full --cold` is
explicit; it does not start automatically. It prints its estimate first and
refuses to start when the estimate is above 55 min; `--allow-long` starts it
anyway and needs the owner's consent. The whole run is cut off after 75 min, and
each leg after 1.5 times its expected time. A leg that reaches its ceiling is a
defect to fix, not a limit to raise.

A cold run runs the Go suite once, as one sharded pass
(`cold.sharded-historical-soaks` in `test-tiers.json`). Shards are sized by the
measured test times in `test-durations.json`, so no single test binary sets the
length of the run. The pass runs up to 16 jobs, and at most 3 of them hold a
compiler slot; shards of packages below 700 MiB run without one. The other legs
and the live-only tests run at the same time as the pass, in a second lane, so
the longer lane sets the wall time. The native evidence legs use the CLI built
by the cache-free compiler leg in the same run. That build starts with a new
empty Go build cache even if other legs have already compiled Go packages.
Measured on 2026-11-10 on the 32-CPU
development laptop: 30.0 min for the whole run and 27.7 min for the pass, against
53.7 to 55.7 min for `test.sh`. The three compiler slots set the length: the jobs
that hold one add up to about 4,050 s. The pass replaces three earlier legs:

- The two whole-package suites. The pass lists the tests of every built test
  binary and requires a pass for each listed test.
- The 45-minute whole-package deadline. A sharded pass does not check it; each
  shard process has a 30-minute limit, and `test.sh` checks the unsharded form.
- The separate run of the 36 historical soak cases. The pass runs the soaks in
  the light form, and each of the 36 cases must end as a pass. The
  2,000,000-round form is in the deep tier.

A passing cold run records the tests it ran. Input maps are collected only with
`--maps`, which adds about 44 min. Without it, every freshly run test has an
incomplete map with the reason `input maps are collected only on request`, the
run writes no pass records, and the proof rules of `verify full` have nothing to
compare. The background recorder of `verify run` still records tests of 45 s or
more. With `--maps`, the receipt gives the complete-map
count and the reason for each incomplete map. The collector records freshly
passing top-level tests through cold admission only when process attributes,
`TMPDIR`, and `GOTMPDIR` remain unchanged. Full jobs run as ordinary processes.
An entry-ledger refusal is reported separately from input-map completeness.
After the jobs, the runner verifies that the module cache is the same read-only
subvolume. A replacement restored before that check is not detected. Later full
checks run tests without a complete proof and report why.

A later run can reuse a pass only when the test has a pass record. Records are
made in the background: after a passing sealed run answers, one detached
`verify run --record` reruns the named tests that ran for 45 s or more and had
no usable record. A shorter test is cheaper to run again than to record and
replay. The receipt names the recorded tests in a `note:` line. The recorder
runs one at a time at the lowest CPU and disk priority, takes about 2.8 times
the tests' own time, takes at most 600 s of test time per round, and logs to
`.cache/verify/follow-up/`. It does not start after `--record`, `--fresh`,
`--mutate`, a joined request, or a run that did not pass.
`TETRA_VERIFY_FOLLOW_UP=off` turns it off. A test that cannot be recorded gets
the warning `no pass record for <test>: <reason>`; the other tests keep their
records, and the recorder leaves that test alone for a day. A record is bound
to the verifier's sources: an edit under `tools/` makes the existing records
unusable, and later passing runs record the tests again.

`verify reuse` reports whether those recordings have paid off in later
named runs. Its JSON output includes the elapsed time of recording runs and,
separately, the time spent in their recording phase. These durations overlap;
do not add them. When a recording request names just one test, that test gets
the measured recording cost. Group costs are not divided among tests. The
report counts observed skips separately from skips it can link to a recording.
It estimates the test time avoided from the fresh result
of the exact recording run when the environment and soak form match.
`estimated_test_time_less_skip_consult` subtracts the time spent checking
that skip. Parallel tests and shared setup make this different from the time
a user saved waiting for a run. A timing with no samples is `null`.
Older decisions without a recording ID cannot establish savings. The report
does not change test selection or recording priority.

Recorded compiler builds can be validated and replayed. The runner records
artifact digests and replay time in its ledger. It consults a replay only when
that shortens the answer: fresh tests run four at a time, while replays run one
after another behind one worker build of about 27 s. So a replay must cost less
than its test, and the replays chosen together must save at least 5 s of the
estimated whole run. Otherwise the test runs fresh and the receipt says
`replay would not shorten this run`. A test that an enforced rule proves without
a replay is not replayed. If no replay cost is available, the runner permits
one calibration. A traced recording does not supply the expected saving. A
shadow result with no compared candidates reports `not compared`.

`scripts/ci/verify-rules.json` (schema `tetra.verify.rules.v1`) decides which
proof rules may skip a test: `run` accepts N1, N2, and N3, and `full` accepts N3.
The file enables N1 (exact repeat) and N3 (equal compiler output) for
`verify run`. N2 stays in shadow because it has never produced a candidate.
`verify full` enforces no rule. A rule that is not listed stays in shadow, so
the test runs and the result is compared. Without the file, or with an invalid
one, every rule stays in shadow; an invalid file also adds a receipt warning.
The file is read from the sealed image. A skipped test is listed as
`skipped` with its rule. RSS and soak tests accept only N3. A wrong proof found
by the audit of a full run disables its rule and invalidates the receipts that
used it. `--fresh` always runs the tests.

`verify full --cold --mutants` tries seeded changes after a passing cold run,
within `--max-mutants=N` (default 20) and `--mutation-time=D` (default 1h). It
is a separate request; a plain cold run tries none.
`verify full --cold --detection-matrix` reports which tests catch each change.
`verify accept-commit <run>`
compares a validated full receipt with the current Git index. A split index is
refused; use `--tree REF` to check a named Git tree instead. `--release` also
requires a cold run with no proof omissions. This check does not replace the
release gate. On a mismatch, run `verify full` in a clean worktree of the exact
target tree, with `TETRA_VERIFY_ROOT` set to that worktree.

A full check that does not pass keeps its tree in slot 1 until the next request
takes that slot. A run that ends without releasing its slot, such as a killed
run, leaves the slot marked busy, and later requests skip it. A full check then
refuses with `all slots are unsafe`. `verify recover-slot <n>` returns such a
slot when no verify run holds it and no process of this user names its tree.

A test proof does not attest clock readings, randomness, or process identity.
A test that depends on them is treated as a flake. A map is complete only when
file reads, directory listings, absence checks, environment values, and child
process inputs are complete. An unobserved input in those categories keeps the
map incomplete.

Full checks reserve slot 1. Their environment digest includes the actual
sanitized launcher environment after the inventory and leased Go paths are
applied. It includes `PWD`, `GOCACHE`, `GOTMPDIR`, and `GOMODCACHE`; these paths
are not normalized. A different slot or checkout path prevents reuse. Per-leg
commands and settings are bound by the inventory and image, not this digest.

Test jobs receive the recorder's non-secret environment allowlist. Their home is
`.cache/verify/job-home-v1`; Go telemetry is off there. The Go cache is shared,
but the working directory and Go temporary directory retain their slot paths.
Older receipts can refuse reproduction when their environment no longer matches.
Sharing identifies unreadable executable tools by file metadata. `verify explain`
lists those tools; their executable contents have not been read.

This stage refuses computed subtest names it cannot resolve without running the
parent. On other filesystems, it uses an unsealed live-tree fallback with an
advisory lock. Writers can ignore that lock, and the result cannot serve as a
full check, proof anchor, or commit acceptance.

`verify watch <selector>...` watches for saves in the foreground and compiles
the named packages at cold priority. It checks inputs before watching, but a
test's execution time cannot disqualify a compile-only request. Each build
has a separate two-minute limit for its packages, including admission wait.
If Go exits with status 1 and watch has seen a newer save, it reports the
failed build and tries the new version.
It does not run tests or reuse the compiled binaries. Press Ctrl-C to stop it.

### Measuring named runs

On the development machine on 2026-11-18, looking up one bare test name
took 726 ms with the full index and 65 ms with the requested-file search.
Writing a burst of 512 available JSON events to the local Btrfs disk took
608 ms with a sync per event and 5.2 ms with batched sync. These are isolated
benchmarks (five iterations each), not speedups for the full Go suite.
Events that arrive one at a time still need one sync each.

To repeat the benchmarks from the repository root:

```sh
work="$(mktemp -d "$PWD/.cache/verify-bench.XXXXXXXX")"
mkdir -m 700 "$work/gocache" "$work/gotmp"
GOCACHE="$work/gocache" GOTMPDIR="$work/gotmp" TMPDIR="$work/gotmp" \
  GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1 GOPROXY=off \
  go test -p=1 -run '^$' -bench '^(BenchmarkNamedSelection|BenchmarkDurableResultStream)$' \
  -benchtime=5x ./tools/cmd/verify ./tools/internal/verify/selector
```

For end-to-end timing, warm the launcher first, use the same selectors and
budget with `run --fresh`, and check the receipt for the tests that ran. Compare
elapsed time separately from selection, capture, and trust generation. For
`TestCloneObjectKeepsNilAndEmptyApart`, the initial fresh run took 19.37 s
and the final run took 13.15 s. Two intermediate runs took 13.43 s and
19.96 s. Snapshot and trust preparation varied enough to mask the saving
in selection; one before-and-after pair is not a suite-wide estimate.
