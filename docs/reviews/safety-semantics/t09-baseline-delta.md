# SSC-T09 baseline delta closure

## Scope

This document records the SSC-T09 delta closure requested after the partial
T09 implementation.

- `base_head`: `73913f15e42d5f1c56b4e5b506027c73ad143d33`
- `t09_commit`: `7cb90dc9a98fc3705d30ee4cec5c33bd08a676d6`
- Current worktree under review:
  `/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-v1`
- Base disposable worktree:
  `/home/tetra/.codex/worktrees/Tetra_Language/t09-delta-base`
- T09 disposable worktree:
  `/home/tetra/.codex/worktrees/Tetra_Language/t09-delta-t09`
- Clean matrix logs:
  `/tmp/t09-delta-matrix-clean/{base,t09}/*.log`

No broad-suite implementation fixes were made for this closure. The broad
failures below are classified only to determine whether they are T09
regressions.

## Precheck

The reviewed worktree was checked at `7cb90dc9a98fc3705d30ee4cec5c33bd08a676d6`.

Commands:

```sh
test "$(git rev-parse HEAD)" = "7cb90dc9a98fc3705d30ee4cec5c33bd08a676d6"
git status --porcelain=v1 --untracked-files=all
git diff --check
```

Result:

- `HEAD` matched `t09_commit`.
- `git status --porcelain=v1 --untracked-files=all` was empty.
- `git diff --check` was clean.

## Validation inconsistency

The apparent inconsistency was:

- `go test -buildvcs=false ./... -count=1`: PASS
- `go test ./compiler/... -count=1`: FAIL
- `go test ./cli/... ./tools/... -count=1`: FAIL

The reason is module layout, not `buildvcs`. From the root module,
`go list ./...` listed only:

```text
tetra_language
tetra_language/benchmarks/techempower/tetra/cmd/scram-local-bench
tetra_language/internal/outputformat
tetra_language/internal/toon
```

The broad failing surfaces are nested Go modules:

```text
./compiler/go.mod
./cli/go.mod
./tools/go.mod
```

Therefore root `./...` did not traverse the nested `compiler`, `cli`, or
`tools` module test suites. Explicit nested-module commands did traverse them.
`buildvcs=false` and default `buildvcs` both reproduced the same broad failure
classes.

Requested local logs were created:

- `/tmp/t09-full-buildvcs-false.log`
- `/tmp/t09-compiler-buildvcs-false.log`
- `/tmp/t09-compiler-buildvcs-on.log`
- `/tmp/t09-cli-tools-buildvcs-false.log`
- `/tmp/t09-cli-tools-buildvcs-on.log`
- `/tmp/t09-validation-primary-failures.txt`

Primary failure extraction used the requested pattern with a ripgrep option
separator because the pattern begins with `---`:

```sh
rg -n --context 20 -- \
  '--- FAIL:|FAIL[[:space:]]|panic:|fatal error:|expected|actual|exit status' \
  /tmp/t09-*.log \
  > /tmp/t09-validation-primary-failures.txt
```

The primary-failure extract contains 939 lines.

## Matrix environment

The final matrix used isolated environment paths outside the disposable
worktrees, so repository walks could not pick up temporary directories:

```text
HOME=/home/tetra/.cache/tetra-language/t09-delta-closure/<side>/home
XDG_CACHE_HOME=/home/tetra/.cache/tetra-language/t09-delta-closure/<side>/xdg-cache
GOCACHE=/home/tetra/.cache/tetra-language/t09-delta-closure/<side>/go-build
GOTMPDIR=/home/tetra/.cache/tetra-language/t09-delta-closure/<side>/go-tmp
TMPDIR=/home/tetra/.cache/tetra-language/t09-delta-closure/<side>/tmp
TMP=$TMPDIR
TEMP=$TMPDIR
```

An earlier diagnostic run put temp directories inside the worktrees. That run
was discarded for classification because repo-walk tests could see those temp
trees. The clean matrix above is the authoritative evidence.

## Command matrix

| Command | Base result | T09 result | Classification |
| --- | ---: | ---: | --- |
| `go test -buildvcs=false ./compiler/internal/t4iface -count=20` | PASS | PASS | T09 acceptance evidence |
| `go test -buildvcs=false ./compiler/... -run 'Interface|T4I|Contract|FunctionContract|Summary|Digest|Imported|CrossModule' -count=5` | FAIL | PASS | T09 improvement; not a T09 regression |
| `go test -buildvcs=false ./compiler -run '^TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun$' -count=20 -v` | FAIL | FAIL | inherited_baseline_failure |
| `go test -buildvcs=false ./compiler/tests/ownership -run '^TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume$' -count=20 -v` | FAIL | FAIL | inherited_baseline_failure |
| `go test -buildvcs=false ./compiler/tests/safety/effects -run '^TestCapsulePermissionVocabularyDoesNotAliasCoreEffects$' -count=20 -v` | FAIL | FAIL | inherited_baseline_failure |
| `go test -buildvcs=false ./compiler/tests/safety -run '^TestPlan250SafetySendabilityAcrossModuleBoundaries$' -count=20 -v` | FAIL | FAIL | inherited_baseline_failure |
| `go test -buildvcs=false ./compiler/... -count=1` | FAIL | FAIL | inherited_baseline_failure |
| `go test -buildvcs=false ./cli/... ./tools/... -count=1` | FAIL | FAIL | inherited_baseline_failure |

Clean matrix summaries:

```text
base/t4iface               rc=0
base/focused               rc=1
base/blocker-loop          rc=1
base/blocker-ownership     rc=1
base/blocker-capsule       rc=1
base/blocker-actor-payload rc=1
base/broad-compiler        rc=1
base/broad-cli-tools       rc=1

t09/t4iface                rc=0
t09/focused                rc=0
t09/blocker-loop           rc=1
t09/blocker-ownership      rc=1
t09/blocker-capsule        rc=1
t09/blocker-actor-payload  rc=1
t09/broad-compiler         rc=1
t09/broad-cli-tools        rc=1
```

Machine comparison of failing test names found no T09-only broad failures:

```text
base broad compiler failing names:      344
t09 broad compiler failing names:        29
t09-only broad compiler failing names:    0

base cli/tools failing names:           383
t09 cli/tools failing names:             38
t09-only cli/tools failing names:         0
```

The base-only failures are pre-T09 failures that T09 either improved or no
longer triggers. They are not blockers for T09 delta closure because the T09
failure set is a subset of the base failure-name set.

## Failure classification

Counting method for `inherited_broad_blockers`: unique direct T09 broad failing
package/test classes, excluding repeated subtests and excluding
`tools/scriptstest/workspace` wrapper duplicates. With that method,
`inherited_broad_blockers=20`.

| Package/test class | Base result | T09 result | Classification | Reason and follow-up phase |
| --- | --- | --- | --- | --- |
| `compiler` / `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun` | `flow fixed point did not converge` | same | inherited_baseline_failure | Reproduced 20/20 on both commits; source compiler flow fixed point path, not new t4iface contract path. Follow-up: flow fixed point phase. |
| `compiler` / `TestMicroserviceExamplesAndBugLedger` | FAIL on base broad compiler | `parallel_task_pool_service.tetra:17:5: flow fixed point did not converge` | inherited_baseline_failure | Same broad compiler suite red on base and T09; not a contract-block path. Follow-up: flow fixed point phase. |
| `compiler/internal/lower` / `TestVerifyProgramAcceptsLoweredControlFlow` | `line 10:5: flow fixed point did not converge` | same | inherited_baseline_failure | Same package/test/error class on both commits. Follow-up: flow fixed point phase. |
| `compiler/tests/ownership` / `TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume` | `expected error containing "cannot use consumed value 'pair'", got nil` | same | inherited_baseline_failure | Reproduced 20/20 on both commits; ownership diagnostic path. Follow-up: ownership diagnostics phase. |
| `compiler/tests/ownership` / `TestOwnershipLoopContinueExitReportsMaybeConsumedWithContinueLabel` | expected `continue: consumed`, got alternate maybe-consumed diagnostic | same | inherited_baseline_failure | Same package/test/error class on both commits. Follow-up: ownership diagnostics phase. |
| `compiler/tests/ownership/actor_task` / `TestActorTaskBoundedStressExamples/task_bounded_stress` | flow fixed point failure | same | inherited_baseline_failure | Same source flow fixed point class on both commits. Follow-up: flow fixed point phase. |
| `compiler/tests/runtime` / `TestIslandFinalizationRejectsStructFieldMergeAmbiguity` | expected ambiguous resource provenance, got nil | same | inherited_baseline_failure | Same runtime resource diagnostic failure class on both commits. Follow-up: resource diagnostics phase. |
| `compiler/tests/runtime/resource_finalization` / `TestIslandFinalizationRejectsStructFieldMergeAmbiguity` | expected ambiguous resource provenance, got nil | same | inherited_baseline_failure | Same resource finalization diagnostic failure class on both commits. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety` / `TestPlan250SafetySendabilityAcrossModuleBoundaries` | `selective import 'Msg' cannot be used as a namespace` | same | inherited_baseline_failure | Reproduced 20/20 on both commits; actor payload/selective import path. Follow-up: actor payload/import phase. |
| `compiler/tests/safety` / `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_provenance` | expected safety diagnostic | same | inherited_baseline_failure | Same diagnostic failure class on both commits. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety/diagnostics/core` / `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_provenance` | expected safety diagnostic | same | inherited_baseline_failure | Same diagnostic failure class on both commits. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety/effects` / `TestPrivacySecretTaintBeyondFunctionSignatures` | expected secret-tainted diagnostics, got nil | same | inherited_baseline_failure | Same effects/privacy diagnostic class on both commits. Follow-up: effects diagnostics phase. |
| `compiler/tests/safety/effects` / `TestCapsulePermissionVocabularyDoesNotAliasCoreEffects` | non-canonical `capsule.io` diagnostic instead of expected `uses effect 'io'` | same | inherited_baseline_failure | Reproduced 20/20 on both commits; capsule effect vocabulary path. Follow-up: capsule effects phase. |
| `compiler/tests/safety/effects` / `TestCapabilityAttenuationPermissionIntegrationEdges` | non-canonical `capsule.mem`/`capsule.io` diagnostics | same | inherited_baseline_failure | Same capsule permission failure class on both commits. Follow-up: capsule effects phase. |
| `compiler/tests/semantics` / `TestDeferRunsWhenLoopScopeExitsByContinue` | flow fixed point failure | same | inherited_baseline_failure | Same source flow fixed point class on both commits. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestDeferRejectsLaterConsumeOfCapturedDescendant/field_capture` | `panic: assignment to entry in nil map` | same | inherited_baseline_failure | Same panic class on both commits. Follow-up: ownership/defer diagnostics phase. |
| `cli/cmd/tetra` / `TestCheckCommandJSONDiagnosticsForResourceAmbiguousProvenanceCode` | exit code `0`, `Checked: ...bad_resource_provenance.tetra` | same | inherited_baseline_failure | Same CLI symptom of inherited resource diagnostic gap. Follow-up: resource diagnostics phase. |
| `cli/cmd/tetra` / `TestSmokeCommandWritesReport` | smoke exit code `1` | smoke exit code `1` | inherited_baseline_failure | Base reports `67/71`; T09 reports `69/71`, meaning T09 improved the count but the same smoke command remains red from inherited blockers. Follow-up: broad smoke cleanup after T09. |
| `cli/cmd/tetra` / `TestSmokeCommandWritesTOONReportMirror` | smoke exit code `1` | smoke exit code `1` | inherited_baseline_failure | Same smoke failure class; pass count differs because T09 removed base-only failures. Follow-up: broad smoke cleanup after T09. |
| `cli/cmd/tetra` / `TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem` | smoke exit code `1` for native unsupported target cases | same | inherited_baseline_failure | Same smoke failure class; pass count improves from `67/71` to `69/71`. Follow-up: broad smoke cleanup after T09. |

`tools/scriptstest/workspace/TestWorkspaceModules` is classified as
`inherited_baseline_failure` as a wrapper around the same nested `compiler` and
`cli` failures above; it is not counted separately in
`inherited_broad_blockers`.

## T09 regression result

- `t09_regressions=0`
- `inconclusive=0`
- No T09-only failing test names were found in either broad compiler or broad
  cli/tools comparisons.
- No broad failure was traced through the new `.t4i` contract block codec or
  T09 contract metadata loading path.

## T09 acceptance status

The T09-focused contract surface passed on `t09_commit`:

- `go test -buildvcs=false ./compiler/internal/t4iface -count=20`: PASS
- `go test -buildvcs=false ./compiler/... -run 'Interface|T4I|Contract|FunctionContract|Summary|Digest|Imported|CrossModule' -count=5`: PASS

The broad suites remain red, but the T09 broad failures are inherited baseline
blockers under the classification rules above. They are not fixed in SSC-T09.
