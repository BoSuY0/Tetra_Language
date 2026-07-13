# SSC-T12 baseline delta closure

## Scope

This document records SSC-T12 broad-suite delta evidence for callable contract
consolidation.

- `base_head`: `fdd2426c3965735e4e7a0c680f97321065c495c0`
- `t12_commit`: `5237aafc08dd02146945c2adb5cd4329fedebc02`
- Previous inherited blocker docs:
  - `docs/reviews/safety-semantics/t09-baseline-delta.md`
  - `docs/reviews/safety-semantics/t10-baseline-delta.md`
- Current worktree under review:
  `/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-v1`

No broad-suite fixes were made for inherited blockers as part of this
classification. SSC-T12 changed callable capture contract consumption only.

## Focused validation

The SSC-T12 focused acceptance surface passed after the production commit:

- **Command:**:

```sh
go test -buildvcs=false ./compiler/tests/callables/... -run 'CallableContractConsolidation\|'\
'Callable\|Closure\|FnPtr\|Handle\|'\
'Capture' -count=10
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/tests/semantics -run 'CallableContractConsolidation\|'\
'Callable\|Closure\|Capture\|Async.'\
'*Callable\|Throwing.*Callable' -count=10
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/semantics/... -run 'CallableContract\|'\
'CaptureClassifier\|Callable\|'\
'Closure' -count=10
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/lower/callables/... -run 'CallableContract\|FnPtr\|'\
'Handle\|ABI\|Capture' -count=10
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/memoryfacts/... -run 'Callable\|Capture\|Contract\|'\
'MemoryFact\|EscapeKind' -count=10
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/allocplan -run 'CallableContractConsolidation\|'\
'Callable\|Capture\|Contract\|'\
'MemoryFact\|EscapeKind' -count=10
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/t4iface -run 'Callable\|Contract\|T4I\|Interface\|'\
'Digest' -count=10
```
  - **Result:** PASS

- **Command:** `go test -buildvcs=false ./compiler/internal/t4iface -count=5`
  - **Result:** PASS

- **Command:** `go test -buildvcs=false ./compiler/internal/format/tobj -count=5`
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/buildlink/... -run 'TOBJ\|Object\|Contract\|Digest\|'\
'Link\|Symbol\|Interface' -count=5
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/semantics/flow -run 'Await\|FlowState\|FixedPoint\|'\
'Join\|Digest' -count=5
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/tests/semantics -run 'AsyncAwaitBoundary\|'\
'AsyncBorrowLifetime\|'\
'AsyncRejectBorrowedEscape\|TryAwait\|'\
'Await' -count=5
```
  - **Result:** PASS

- **Command:** `go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`
  - **Result:** PASS

- **Command:** `git diff --check`
  - **Result:** PASS

## Broad validation

Broad commands were run as delta evidence, not as a hard stop:

```sh
GOCACHE=/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-\
v1/.cache/go-build-t12 \
  go test -buildvcs=false ./compiler/... -count=1 \
  > /tmp/t12-compiler-broad.log 2>&1

GOCACHE=/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-\
v1/.cache/go-build-t12 \
  go test -buildvcs=false ./cli/... ./tools/... -count=1 \
  > /tmp/t12-cli-tools-broad.log 2>&1
```

Primary failures were extracted to:

```text
/tmp/t12-validation-primary-failures.txt
```

Both broad suites were red. Every primary failure is classified as
`inherited_baseline_failure`; no failure goes through the new callable contract
consolidation path, and all T12-focused callable contract tests passed.

The T12 broad failure set differs from the T10 delta record because the
inherited `TestDeferRejectsLaterConsumeOfCapturedDescendant/field_capture`
nil-map panic was fixed minimally in SSC-T12. After that panic no longer aborts
the package, additional pre-existing flow fixed-point smoke failures are visible
in `compiler/tests/semantics`.

The newly visible `compiler/tests/semantics` failures were checked directly
against `base_head` in a disposable worktree:

```sh
GOCACHE=/home/tetra/.codex/worktrees/Tetra_Language/t12-delta-base/.cache/go-build-t12-delta-base \
  go test -buildvcs=false ./compiler/tests/semantics \
  -run \
    '^(TestBuildWhileBreakContinueSmoke|TestBuildRangeForBreakContinueSmoke|'\
'TestBuildCollectionForBreakContinueSmoke|TestBuildNestedControlFlowSmoke|'\
'TestSurfaceDrawContextCannotUseFrameAfterPresent|TestDeferRunsWhenLoopScopeExitsByContinue)$' \
  -count=1 -v \
  > /tmp/t12-base-semantics-delta-no-panic.log 2>&1
```

They reproduced on `base_head` with the same failure classes.

## Classification matrix

- **Package/test class:** `compiler` /
  `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun`
  - **Base result:** documented inherited flow fixed-point failure
  - **T12 result:** `flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited flow fixed-point class; not callable
    contract consolidation. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler` / `TestMicroserviceExamplesAndBugLedger`
  - **Base result:** documented inherited flow fixed-point failure
  - **T12 result:** `parallel_task_pool_service.tetra:17:5: flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited flow fixed-point class. Follow-up: flow
    fixed point phase.

- **Package/test class:** `compiler/internal/lower` / `TestVerifyProgramAcceptsLoweredControlFlow`
  - **Base result:** documented inherited flow fixed-point failure
  - **T12 result:** `line 10:5: flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited flow fixed-point class. Follow-up: flow
    fixed point phase.

- **Package/test class:** `compiler/tests/ownership` /
  `TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume`
  - **Base result:** documented inherited ownership diagnostic failure
  - **T12 result:** expected consumed-value diagnostic, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited ownership diagnostic class. Follow-up:
    ownership diagnostics phase.

- **Package/test class:** `compiler/tests/ownership` /
  `TestOwnershipLoopContinueExitReportsMaybeConsumedWithContinueLabel`
  - **Base result:** documented inherited ownership diagnostic mismatch
  - **T12 result:** expected `continue: consumed`, got alternate maybe-consumed diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited ownership diagnostic class. Follow-up:
    ownership diagnostics phase.

- **Package/test class:** `compiler/tests/ownership/actor_task` /
  `TestActorTaskBoundedStressExamples/task_bounded_stress`
  - **Base result:** documented inherited flow fixed-point failure
  - **T12 result:** flow fixed-point failure
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited flow fixed-point class. Follow-up: flow
    fixed point phase.

- **Package/test class:** `compiler/tests/runtime` /
  `TestIslandFinalizationRejectsStructFieldMergeAmbiguity`
  - **Base result:** documented inherited resource diagnostic failure
  - **T12 result:** expected ambiguous resource provenance, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/runtime/resource_finalization` /
  `TestIslandFinalizationRejectsStructFieldMergeAmbiguity`
  - **Base result:** documented inherited resource diagnostic failure
  - **T12 result:** expected ambiguous resource provenance, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety` /
  `TestPlan250SafetySendabilityAcrossModuleBoundaries`
  - **Base result:** documented inherited selective-import actor payload failure
  - **T12 result:** selective import `Msg` namespace error
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited actor payload/selective import class.
    Follow-up: actor payload/import phase.

- **Package/test class:** `compiler/tests/safety` /
  `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_`<!--
-->`provenance`
  - **Base result:** documented inherited resource diagnostic failure
  - **T12 result:** expected safety diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety/diagnostics/core` /
  `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_`<!--
-->`provenance`
  - **Base result:** documented inherited resource diagnostic failure
  - **T12 result:** expected safety diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestPrivacySecretTaintBeyondFunctionSignatures`
  - **Base result:** documented inherited effects/privacy diagnostic failure
  - **T12 result:** expected secret-tainted diagnostics, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited effects/privacy diagnostic class.
    Follow-up: effects diagnostics phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestCapsulePermissionVocabularyDoesNotAliasCoreEffects`
  - **Base result:** documented inherited capsule effects failure
  - **T12 result:** non-canonical `capsule.io` diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited capsule effect class. Follow-up: capsule
    effects phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestCapabilityAttenuationPermissionIntegrationEdges`
  - **Base result:** documented inherited capsule permission failure
  - **T12 result:** non-canonical `capsule.mem`/`capsule.io` diagnostics
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited capsule permission class. Follow-up:
    capsule effects phase.

- **Package/test class:** `compiler/tests/semantics` / `TestDeferRunsWhenLoopScopeExitsByContinue`
  - **Base result:** reproduced on `base_head`: `flow fixed point did not converge`
  - **T12 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same inherited flow fixed-point class. Follow-up: flow fixed
    point phase.

- **Package/test class:** `compiler/tests/semantics` / `TestBuildWhileBreakContinueSmoke`
  - **Base result:** reproduced on `base_head`: `flow fixed point did not converge`
  - **T12 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Newly visible after inherited panic no longer aborts package;
    same flow fixed-point class. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler/tests/semantics` / `TestBuildRangeForBreakContinueSmoke`
  - **Base result:** reproduced on `base_head`: `flow fixed point did not converge`
  - **T12 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Newly visible after inherited panic no longer aborts package;
    same flow fixed-point class. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler/tests/semantics` / `TestBuildCollectionForBreakContinueSmoke`
  - **Base result:** reproduced on `base_head`: `flow fixed point did not converge`
  - **T12 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Newly visible after inherited panic no longer aborts package;
    same flow fixed-point class. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler/tests/semantics` / `TestBuildNestedControlFlowSmoke`
  - **Base result:** reproduced on `base_head`: `flow fixed point did not converge`
  - **T12 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Newly visible after inherited panic no longer aborts package;
    same flow fixed-point class. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler/tests/semantics` /
  `TestSurfaceDrawContextCannotUseFrameAfterPresent`
  - **Base result:** reproduced on `base_head`: consumed descendant diagnostic names a field instead
    of whole `ctx.frame`
  - **T12 result:** same
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same ownership diagnostic mismatch class; not callable contract
    consolidation. Follow-up: ownership diagnostics phase.

- **Package/test class:** `cli/cmd/tetra` /
  `TestCheckCommandJSONDiagnosticsForResourceAmbiguousProvenanceCode`
  - **Base result:** documented inherited CLI/resource diagnostic failure
  - **T12 result:** exit code `0`, unexpected successful check
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited CLI symptom of resource diagnostic gap.
    Follow-up: resource diagnostics phase.

- **Package/test class:** `cli/cmd/tetra` / `TestSmokeCommandWritesReport`
  - **Base result:** documented inherited smoke failure
  - **T12 result:** smoke exit code `1`, `Smoke linux-x64: 69/71 passed`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited smoke failure class. Follow-up: broad
    smoke cleanup after safety diagnostics.

- **Package/test class:** `cli/cmd/tetra` / `TestSmokeCommandWritesTOONReportMirror`
  - **Base result:** documented inherited smoke failure
  - **T12 result:** smoke exit code `1`, `Smoke linux-x64: 69/71 passed`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited smoke failure class. Follow-up: broad
    smoke cleanup after safety diagnostics.

- **Package/test class:** `cli/cmd/tetra` /
  `TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem`
  - **Base result:** documented inherited smoke failure
  - **T12 result:** smoke exit code `1` for macos/windows native cases
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09/T10 inherited smoke failure class. Follow-up: broad
    smoke cleanup after safety diagnostics.

`tools/scriptstest/workspace/TestWorkspaceModules` is a wrapper around nested
`compiler` and `cli` failures above. It is classified as
`inherited_baseline_failure` and is not counted separately.

## T12 regression result

- `inherited_broad_blockers=24`
- `t12_regressions=0`
- `inconclusive=0`
- `broad_tests=inherited_baseline_failures_only`

No T12-only failing package/test class was found. The T12-focused callable
contract surface passed, including callable ABI guard tests, canonical
classifier call-site guard, memory fact digest checks, allocplan consumer check,
and `.t4i` callable contract roundtrip.
