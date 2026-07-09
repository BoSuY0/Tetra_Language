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

- **Command:** `go test -buildvcs=false ./compiler/internal/t4iface -count=20`
  - **Base result:** PASS
  - **T09 result:** PASS
  - **Classification:** T09 acceptance evidence

- **Command:**:

```sh
go test -buildvcs=false ./compiler/... -run 'Interface|T4I|Contract|FunctionContract|Summary|'\
'Digest|Imported|CrossModule' -count=5
```
  - **Base result:** FAIL
  - **T09 result:** PASS
  - **Classification:** T09 improvement; not a T09 regression

- **Command:**:

```sh
go test -buildvcs=false ./compiler -run '^TestTaskLifetimeSpawnsExceedTenThousandUnderConcurren'\
'tCapBuildAndRun$' -count=20 -v
```
  - **Base result:** FAIL
  - **T09 result:** FAIL
  - **Classification:** inherited_baseline_failure

- **Command:**:

```sh
go test -buildvcs=false ./compiler/tests/ownership -run '^TestOwnershipRejectsStructFieldAssign'\
'mentAfterWholeStructConsume$' -count=20 -v
```
  - **Base result:** FAIL
  - **T09 result:** FAIL
  - **Classification:** inherited_baseline_failure

- **Command:**:

```sh
go test -buildvcs=false ./compiler/tests/safety/effects -run '^TestCapsulePermissionVocabularyD'\
'oesNotAliasCoreEffects$' -count=20 -v
```
  - **Base result:** FAIL
  - **T09 result:** FAIL
  - **Classification:** inherited_baseline_failure

- **Command:**:

```sh
go test -buildvcs=false ./compiler/tests/safety -run '^TestPlan250SafetySendabilityAcrossModule'\
'Boundaries$' -count=20 -v
```
  - **Base result:** FAIL
  - **T09 result:** FAIL
  - **Classification:** inherited_baseline_failure

- **Command:** `go test -buildvcs=false ./compiler/... -count=1`
  - **Base result:** FAIL
  - **T09 result:** FAIL
  - **Classification:** inherited_baseline_failure

- **Command:** `go test -buildvcs=false ./cli/... ./tools/... -count=1`
  - **Base result:** FAIL
  - **T09 result:** FAIL
  - **Classification:** inherited_baseline_failure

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

- **Package/test class:** `compiler` /
  `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun`
  - **Base result:** `flow fixed point did not converge`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Reproduced 20/20 on both commits; source compiler flow fixed
    point path, not new t4iface contract path. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler` / `TestMicroserviceExamplesAndBugLedger`
  - **Base result:** FAIL on base broad compiler
  - **T09 result:** `parallel_task_pool_service.tetra:17:5: flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same broad compiler suite red on base and T09; not a
    contract-block path. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler/internal/lower` / `TestVerifyProgramAcceptsLoweredControlFlow`
  - **Base result:** `line 10:5: flow fixed point did not converge`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same package/test/error class on both commits. Follow-up: flow
    fixed point phase.

- **Package/test class:** `compiler/tests/ownership` /
  `TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume`
  - **Base result:** `expected error containing "cannot use consumed value 'pair'", got nil`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Reproduced 20/20 on both commits; ownership diagnostic path.
    Follow-up: ownership diagnostics phase.

- **Package/test class:** `compiler/tests/ownership` /
  `TestOwnershipLoopContinueExitReportsMaybeConsumedWithContinueLabel`
  - **Base result:** expected `continue: consumed`, got alternate maybe-consumed diagnostic
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same package/test/error class on both commits. Follow-up:
    ownership diagnostics phase.

- **Package/test class:** `compiler/tests/ownership/actor_task` /
  `TestActorTaskBoundedStressExamples/task_bounded_stress`
  - **Base result:** flow fixed point failure
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same source flow fixed point class on both commits. Follow-up:
    flow fixed point phase.

- **Package/test class:** `compiler/tests/runtime` /
  `TestIslandFinalizationRejectsStructFieldMergeAmbiguity`
  - **Base result:** expected ambiguous resource provenance, got nil
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same runtime resource diagnostic failure class on both commits.
    Follow-up: resource diagnostics phase.

- **Package/test class:** `compiler/tests/runtime/resource_finalization` /
  `TestIslandFinalizationRejectsStructFieldMergeAmbiguity`
  - **Base result:** expected ambiguous resource provenance, got nil
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same resource finalization diagnostic failure class on both
    commits. Follow-up: resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety` /
  `TestPlan250SafetySendabilityAcrossModuleBoundaries`
  - **Base result:** `selective import 'Msg' cannot be used as a namespace`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Reproduced 20/20 on both commits; actor payload/selective import
    path. Follow-up: actor payload/import phase.

- **Package/test class:** `compiler/tests/safety` /
  `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_`<!--
-->`provenance`
  - **Base result:** expected safety diagnostic
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same diagnostic failure class on both commits. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety/diagnostics/core` /
  `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_`<!--
-->`provenance`
  - **Base result:** expected safety diagnostic
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same diagnostic failure class on both commits. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestPrivacySecretTaintBeyondFunctionSignatures`
  - **Base result:** expected secret-tainted diagnostics, got nil
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same effects/privacy diagnostic class on both commits.
    Follow-up: effects diagnostics phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestCapsulePermissionVocabularyDoesNotAliasCoreEffects`
  - **Base result:** non-canonical `capsule.io` diagnostic instead of expected `uses effect 'io'`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Reproduced 20/20 on both commits; capsule effect vocabulary
    path. Follow-up: capsule effects phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestCapabilityAttenuationPermissionIntegrationEdges`
  - **Base result:** non-canonical `capsule.mem`/`capsule.io` diagnostics
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same capsule permission failure class on both commits.
    Follow-up: capsule effects phase.

- **Package/test class:** `compiler/tests/semantics` / `TestDeferRunsWhenLoopScopeExitsByContinue`
  - **Base result:** flow fixed point failure
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same source flow fixed point class on both commits. Follow-up:
    flow fixed point phase.

- **Package/test class:** `compiler/tests/semantics` /
  `TestDeferRejectsLaterConsumeOfCapturedDescendant/field_capture`
  - **Base result:** `panic: assignment to entry in nil map`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same panic class on both commits. Follow-up: ownership/defer
    diagnostics phase.

- **Package/test class:** `cli/cmd/tetra` /
  `TestCheckCommandJSONDiagnosticsForResourceAmbiguousProvenanceCode`
  - **Base result:** exit code `0`, `Checked: ...bad_resource_provenance.tetra`
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same CLI symptom of inherited resource diagnostic gap.
    Follow-up: resource diagnostics phase.

- **Package/test class:** `cli/cmd/tetra` / `TestSmokeCommandWritesReport`
  - **Base result:** smoke exit code `1`
  - **T09 result:** smoke exit code `1`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Base reports `67/71`; T09 reports `69/71`, meaning T09 improved
    the count but the same smoke command remains red from inherited blockers. Follow-up: broad smoke
    cleanup after T09.

- **Package/test class:** `cli/cmd/tetra` / `TestSmokeCommandWritesTOONReportMirror`
  - **Base result:** smoke exit code `1`
  - **T09 result:** smoke exit code `1`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same smoke failure class; pass count differs because T09 removed
    base-only failures. Follow-up: broad smoke cleanup after T09.

- **Package/test class:** `cli/cmd/tetra` /
  `TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem`
  - **Base result:** smoke exit code `1` for native unsupported target cases
  - **T09 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same smoke failure class; pass count improves from `67/71` to
    `69/71`. Follow-up: broad smoke cleanup after T09.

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
-Command:

  ```sh
  go test -buildvcs=false ./compiler/... -run 'Interface|T4I|Contract|FunctionContract|Summary|'\
  'Digest|Imported|CrossModule' -count=5
  ```

  : PASS

The broad suites remain red, but the T09 broad failures are inherited baseline
blockers under the classification rules above. They are not fixed in SSC-T09.
