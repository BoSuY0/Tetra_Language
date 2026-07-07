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

| Command | Result |
| --- | ---: |
| `go test -buildvcs=false ./compiler/tests/callables/... -run 'CallableContractConsolidation\|Callable\|Closure\|FnPtr\|Handle\|Capture' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/tests/semantics -run 'CallableContractConsolidation\|Callable\|Closure\|Capture\|Async.*Callable\|Throwing.*Callable' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/semantics/... -run 'CallableContract\|CaptureClassifier\|Callable\|Closure' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/lower/callables/... -run 'CallableContract\|FnPtr\|Handle\|ABI\|Capture' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/memoryfacts/... -run 'Callable\|Capture\|Contract\|MemoryFact\|EscapeKind' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/allocplan -run 'CallableContractConsolidation\|Callable\|Capture\|Contract\|MemoryFact\|EscapeKind' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/t4iface -run 'Callable\|Contract\|T4I\|Interface\|Digest' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/t4iface -count=5` | PASS |
| `go test -buildvcs=false ./compiler/internal/format/tobj -count=5` | PASS |
| `go test -buildvcs=false ./compiler/internal/buildlink/... -run 'TOBJ\|Object\|Contract\|Digest\|Link\|Symbol\|Interface' -count=5` | PASS |
| `go test -buildvcs=false ./compiler/internal/semantics/flow -run 'Await\|FlowState\|FixedPoint\|Join\|Digest' -count=5` | PASS |
| `go test -buildvcs=false ./compiler/tests/semantics -run 'AsyncAwaitBoundary\|AsyncBorrowLifetime\|AsyncRejectBorrowedEscape\|TryAwait\|Await' -count=5` | PASS |
| `go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json` | PASS |
| `git diff --check` | PASS |

## Broad validation

Broad commands were run as delta evidence, not as a hard stop:

```sh
GOCACHE=/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-v1/.cache/go-build-t12 \
  go test -buildvcs=false ./compiler/... -count=1 \
  > /tmp/t12-compiler-broad.log 2>&1

GOCACHE=/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-v1/.cache/go-build-t12 \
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
  -run '^(TestBuildWhileBreakContinueSmoke|TestBuildRangeForBreakContinueSmoke|TestBuildCollectionForBreakContinueSmoke|TestBuildNestedControlFlowSmoke|TestSurfaceDrawContextCannotUseFrameAfterPresent|TestDeferRunsWhenLoopScopeExitsByContinue)$' \
  -count=1 -v \
  > /tmp/t12-base-semantics-delta-no-panic.log 2>&1
```

They reproduced on `base_head` with the same failure classes.

## Classification matrix

| Package/test class | Base result | T12 result | Classification | Reason and follow-up phase |
| --- | --- | --- | --- | --- |
| `compiler` / `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun` | documented inherited flow fixed-point failure | `flow fixed point did not converge` | inherited_baseline_failure | Same T09/T10 inherited flow fixed-point class; not callable contract consolidation. Follow-up: flow fixed point phase. |
| `compiler` / `TestMicroserviceExamplesAndBugLedger` | documented inherited flow fixed-point failure | `parallel_task_pool_service.tetra:17:5: flow fixed point did not converge` | inherited_baseline_failure | Same T09/T10 inherited flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/internal/lower` / `TestVerifyProgramAcceptsLoweredControlFlow` | documented inherited flow fixed-point failure | `line 10:5: flow fixed point did not converge` | inherited_baseline_failure | Same T09/T10 inherited flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/ownership` / `TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume` | documented inherited ownership diagnostic failure | expected consumed-value diagnostic, got nil | inherited_baseline_failure | Same T09/T10 inherited ownership diagnostic class. Follow-up: ownership diagnostics phase. |
| `compiler/tests/ownership` / `TestOwnershipLoopContinueExitReportsMaybeConsumedWithContinueLabel` | documented inherited ownership diagnostic mismatch | expected `continue: consumed`, got alternate maybe-consumed diagnostic | inherited_baseline_failure | Same T09/T10 inherited ownership diagnostic class. Follow-up: ownership diagnostics phase. |
| `compiler/tests/ownership/actor_task` / `TestActorTaskBoundedStressExamples/task_bounded_stress` | documented inherited flow fixed-point failure | flow fixed-point failure | inherited_baseline_failure | Same T09/T10 inherited flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/runtime` / `TestIslandFinalizationRejectsStructFieldMergeAmbiguity` | documented inherited resource diagnostic failure | expected ambiguous resource provenance, got nil | inherited_baseline_failure | Same T09/T10 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/runtime/resource_finalization` / `TestIslandFinalizationRejectsStructFieldMergeAmbiguity` | documented inherited resource diagnostic failure | expected ambiguous resource provenance, got nil | inherited_baseline_failure | Same T09/T10 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety` / `TestPlan250SafetySendabilityAcrossModuleBoundaries` | documented inherited selective-import actor payload failure | selective import `Msg` namespace error | inherited_baseline_failure | Same T09/T10 inherited actor payload/selective import class. Follow-up: actor payload/import phase. |
| `compiler/tests/safety` / `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_provenance` | documented inherited resource diagnostic failure | expected safety diagnostic | inherited_baseline_failure | Same T09/T10 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety/diagnostics/core` / `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_provenance` | documented inherited resource diagnostic failure | expected safety diagnostic | inherited_baseline_failure | Same T09/T10 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety/effects` / `TestPrivacySecretTaintBeyondFunctionSignatures` | documented inherited effects/privacy diagnostic failure | expected secret-tainted diagnostics, got nil | inherited_baseline_failure | Same T09/T10 inherited effects/privacy diagnostic class. Follow-up: effects diagnostics phase. |
| `compiler/tests/safety/effects` / `TestCapsulePermissionVocabularyDoesNotAliasCoreEffects` | documented inherited capsule effects failure | non-canonical `capsule.io` diagnostic | inherited_baseline_failure | Same T09/T10 inherited capsule effect class. Follow-up: capsule effects phase. |
| `compiler/tests/safety/effects` / `TestCapabilityAttenuationPermissionIntegrationEdges` | documented inherited capsule permission failure | non-canonical `capsule.mem`/`capsule.io` diagnostics | inherited_baseline_failure | Same T09/T10 inherited capsule permission class. Follow-up: capsule effects phase. |
| `compiler/tests/semantics` / `TestDeferRunsWhenLoopScopeExitsByContinue` | reproduced on `base_head`: `flow fixed point did not converge` | same | inherited_baseline_failure | Same inherited flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestBuildWhileBreakContinueSmoke` | reproduced on `base_head`: `flow fixed point did not converge` | same | inherited_baseline_failure | Newly visible after inherited panic no longer aborts package; same flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestBuildRangeForBreakContinueSmoke` | reproduced on `base_head`: `flow fixed point did not converge` | same | inherited_baseline_failure | Newly visible after inherited panic no longer aborts package; same flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestBuildCollectionForBreakContinueSmoke` | reproduced on `base_head`: `flow fixed point did not converge` | same | inherited_baseline_failure | Newly visible after inherited panic no longer aborts package; same flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestBuildNestedControlFlowSmoke` | reproduced on `base_head`: `flow fixed point did not converge` | same | inherited_baseline_failure | Newly visible after inherited panic no longer aborts package; same flow fixed-point class. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestSurfaceDrawContextCannotUseFrameAfterPresent` | reproduced on `base_head`: consumed descendant diagnostic names a field instead of whole `ctx.frame` | same | inherited_baseline_failure | Same ownership diagnostic mismatch class; not callable contract consolidation. Follow-up: ownership diagnostics phase. |
| `cli/cmd/tetra` / `TestCheckCommandJSONDiagnosticsForResourceAmbiguousProvenanceCode` | documented inherited CLI/resource diagnostic failure | exit code `0`, unexpected successful check | inherited_baseline_failure | Same T09/T10 inherited CLI symptom of resource diagnostic gap. Follow-up: resource diagnostics phase. |
| `cli/cmd/tetra` / `TestSmokeCommandWritesReport` | documented inherited smoke failure | smoke exit code `1`, `Smoke linux-x64: 69/71 passed` | inherited_baseline_failure | Same T09/T10 inherited smoke failure class. Follow-up: broad smoke cleanup after safety diagnostics. |
| `cli/cmd/tetra` / `TestSmokeCommandWritesTOONReportMirror` | documented inherited smoke failure | smoke exit code `1`, `Smoke linux-x64: 69/71 passed` | inherited_baseline_failure | Same T09/T10 inherited smoke failure class. Follow-up: broad smoke cleanup after safety diagnostics. |
| `cli/cmd/tetra` / `TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem` | documented inherited smoke failure | smoke exit code `1` for macos/windows native cases | inherited_baseline_failure | Same T09/T10 inherited smoke failure class. Follow-up: broad smoke cleanup after safety diagnostics. |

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
