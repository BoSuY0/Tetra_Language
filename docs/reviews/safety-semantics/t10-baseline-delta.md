# SSC-T10 baseline delta closure

## Scope

This document records SSC-T10 broad-suite delta evidence for TOBJ contract
digest integrity.

- `base_head`: `ca85aedfe8bfbaee79b941c12d347e39eb2c1ad1`
- `t09_source_commit`: `7cb90dc9a98fc3705d30ee4cec5c33bd08a676d6`
- `t09_delta_doc`: `docs/reviews/safety-semantics/t09-baseline-delta.md`
- `t10_commit`: `16a5a7c1fcd9d0ae5c5376da0c905801bc5eb31e`
- Current worktree under review:
  `/home/tetra/.codex/worktrees/Tetra_Language/safety-semantics-closure-v1`

No broad-suite implementation fixes were made for this closure. The broad
failures below are classified only to determine whether SSC-T10 introduced a
TOBJ contract digest regression.

## Focused validation

The SSC-T10 focused acceptance surface passed after the production commit:

| Command | Result |
| --- | ---: |
| `go test -buildvcs=false ./compiler/internal/format/tobj -count=20` | PASS |
| `go test -buildvcs=false ./compiler/internal/buildlink/... -run 'TOBJ\|Object\|Contract\|Digest\|Link\|Symbol\|Interface' -count=20` | PASS |
| `go test -buildvcs=false ./compiler/... -run 'TOBJ\|Object\|ContractDigest\|Contract\|Interface\|T4I\|Imported\|BuildLink\|Symbol' -count=10` | PASS |
| `go test -buildvcs=false ./compiler/internal/t4iface -count=10` | PASS |
| `go test -buildvcs=false ./compiler/... -run 'Interface\|T4I\|Contract\|FunctionContract\|Summary\|Digest\|Imported\|CrossModule' -count=3` | PASS |
| `go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json` | PASS |
| `git diff --check` | PASS |

## Broad validation

Broad commands were run as delta evidence, not as a hard stop:

```sh
GOCACHE=/home/tetra/.cache/tetra-language/go-build-t10-broad \
  go test -buildvcs=false ./compiler/... -count=1 \
  > /tmp/t10-compiler-broad.log 2>&1

GOCACHE=/home/tetra/.cache/tetra-language/go-build-t10-broad \
  go test -buildvcs=false ./cli/... ./tools/... -count=1 \
  > /tmp/t10-cli-tools-broad.log 2>&1
```

Primary failures were extracted to:

```text
/tmp/t10-validation-primary-failures.txt
```

The broad suites were red, but every primary failure matches an
`inherited_baseline_failure` class already documented in the T09 baseline delta.
No broad failure went through the new TOBJ symbol contract digest path, and
focused TOBJ/buildlink/object digest tests passed repeatedly.

## Classification matrix

| Package/test class | T10 result | Classification | Reason and follow-up phase |
| --- | --- | --- | --- |
| `compiler` / `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun` | `flow fixed point did not converge` | inherited_baseline_failure | Same class documented in T09 delta; source compiler flow fixed point path, not TOBJ digest. Follow-up: flow fixed point phase. |
| `compiler` / `TestMicroserviceExamplesAndBugLedger` | `parallel_task_pool_service.tetra:17:5: flow fixed point did not converge` | inherited_baseline_failure | Same T09 inherited broad failure class. Follow-up: flow fixed point phase. |
| `compiler/internal/lower` / `TestVerifyProgramAcceptsLoweredControlFlow` | `line 10:5: flow fixed point did not converge` | inherited_baseline_failure | Same T09 inherited broad failure class. Follow-up: flow fixed point phase. |
| `compiler/tests/ownership` / `TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume` | expected consumed-value diagnostic, got nil | inherited_baseline_failure | Same T09 inherited ownership diagnostic class. Follow-up: ownership diagnostics phase. |
| `compiler/tests/ownership` / `TestOwnershipLoopContinueExitReportsMaybeConsumedWithContinueLabel` | expected `continue: consumed`, got alternate maybe-consumed diagnostic | inherited_baseline_failure | Same T09 inherited ownership diagnostic class. Follow-up: ownership diagnostics phase. |
| `compiler/tests/ownership/actor_task` / `TestActorTaskBoundedStressExamples/task_bounded_stress` | flow fixed point failure | inherited_baseline_failure | Same T09 inherited flow fixed point class. Follow-up: flow fixed point phase. |
| `compiler/tests/runtime` / `TestIslandFinalizationRejectsStructFieldMergeAmbiguity` | expected ambiguous resource provenance, got nil | inherited_baseline_failure | Same T09 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/runtime/resource_finalization` / `TestIslandFinalizationRejectsStructFieldMergeAmbiguity` | expected ambiguous resource provenance, got nil | inherited_baseline_failure | Same T09 inherited resource finalization class. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety` / `TestPlan250SafetySendabilityAcrossModuleBoundaries` | selective import `Msg` namespace error | inherited_baseline_failure | Same T09 inherited actor payload/selective import class. Follow-up: actor payload/import phase. |
| `compiler/tests/safety` / `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_provenance` | expected safety diagnostic | inherited_baseline_failure | Same T09 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety/diagnostics/core` / `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_provenance` | expected safety diagnostic | inherited_baseline_failure | Same T09 inherited resource diagnostic class. Follow-up: resource diagnostics phase. |
| `compiler/tests/safety/effects` / `TestPrivacySecretTaintBeyondFunctionSignatures` | expected secret-tainted diagnostics, got nil | inherited_baseline_failure | Same T09 inherited effects/privacy diagnostic class. Follow-up: effects diagnostics phase. |
| `compiler/tests/safety/effects` / `TestCapsulePermissionVocabularyDoesNotAliasCoreEffects` | non-canonical `capsule.io` diagnostic | inherited_baseline_failure | Same T09 inherited capsule effects class. Follow-up: capsule effects phase. |
| `compiler/tests/safety/effects` / `TestCapabilityAttenuationPermissionIntegrationEdges` | non-canonical `capsule.mem`/`capsule.io` diagnostics | inherited_baseline_failure | Same T09 inherited capsule permission class. Follow-up: capsule effects phase. |
| `compiler/tests/semantics` / `TestDeferRunsWhenLoopScopeExitsByContinue` | flow fixed point failure | inherited_baseline_failure | Same T09 inherited flow fixed point class. Follow-up: flow fixed point phase. |
| `compiler/tests/semantics` / `TestDeferRejectsLaterConsumeOfCapturedDescendant/field_capture` | `panic: assignment to entry in nil map` | inherited_baseline_failure | Same T09 inherited defer/ownership panic class. Follow-up: ownership/defer diagnostics phase. |
| `cli/cmd/tetra` / `TestCheckCommandJSONDiagnosticsForResourceAmbiguousProvenanceCode` | exit code `0`, unexpected successful check | inherited_baseline_failure | Same T09 inherited CLI symptom of resource diagnostic gap. Follow-up: resource diagnostics phase. |
| `cli/cmd/tetra` / `TestSmokeCommandWritesReport` | smoke exit code `1`, `Smoke linux-x64: 69/71 passed` | inherited_baseline_failure | Same T09 inherited smoke failure class. Follow-up: broad smoke cleanup after safety diagnostics. |
| `cli/cmd/tetra` / `TestSmokeCommandWritesTOONReportMirror` | smoke exit code `1`, `Smoke linux-x64: 69/71 passed` | inherited_baseline_failure | Same T09 inherited smoke failure class. Follow-up: broad smoke cleanup after safety diagnostics. |
| `cli/cmd/tetra` / `TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem` | smoke exit code `1` for macos/windows native cases | inherited_baseline_failure | Same T09 inherited smoke failure class. Follow-up: broad smoke cleanup after safety diagnostics. |

`tools/scriptstest/workspace/TestWorkspaceModules` is a wrapper around the same
nested `compiler` and `cli` failures above. It is classified as
`inherited_baseline_failure` and is not counted separately.

## T10 regression result

- `inherited_broad_blockers=20`
- `t10_regressions=0`
- `inconclusive=0`
- `broad_tests=inherited_baseline_failures_only`

No T10-only failing package/test class was found in the broad logs. The
new/changed T10 surfaces passed focused validation:

- TOBJ v6 read/write, previous-version read, and future-version rejection;
- binary symbol contract digest roundtrip and deterministic bytes;
- source object symbol digest emission;
- export alias/internal digest equality;
- `.t4i` contract digest to `.tobj` symbol digest parity;
- link-time digest match/mismatch/missing/previous-version validation.
