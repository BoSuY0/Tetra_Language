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

- **Command:** `go test -buildvcs=false ./compiler/internal/format/tobj -count=20`
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/internal/buildlink/... -run 'TOBJ\|Object\|Contract\|Digest\|'\
'Link\|Symbol\|Interface' -count=20
```
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/... -run 'TOBJ\|Object\|ContractDigest\|Contract\|Interface\|'\
'T4I\|Imported\|BuildLink\|Symbol' -count=10
```
  - **Result:** PASS

- **Command:** `go test -buildvcs=false ./compiler/internal/t4iface -count=10`
  - **Result:** PASS

- **Command:**:

```sh
go test -buildvcs=false ./compiler/... -run 'Interface\|T4I\|Contract\|FunctionContract\|'\
'Summary\|Digest\|Imported\|CrossModule' -count=3
```
  - **Result:** PASS

- **Command:** `go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`
  - **Result:** PASS

- **Command:** `git diff --check`
  - **Result:** PASS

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

- **Package/test class:** `compiler` /
  `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun`
  - **T10 result:** `flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same class documented in T09 delta; source compiler flow fixed
    point path, not TOBJ digest. Follow-up: flow fixed point phase.

- **Package/test class:** `compiler` / `TestMicroserviceExamplesAndBugLedger`
  - **T10 result:** `parallel_task_pool_service.tetra:17:5: flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited broad failure class. Follow-up: flow fixed
    point phase.

- **Package/test class:** `compiler/internal/lower` / `TestVerifyProgramAcceptsLoweredControlFlow`
  - **T10 result:** `line 10:5: flow fixed point did not converge`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited broad failure class. Follow-up: flow fixed
    point phase.

- **Package/test class:** `compiler/tests/ownership` /
  `TestOwnershipRejectsStructFieldAssignmentAfterWholeStructConsume`
  - **T10 result:** expected consumed-value diagnostic, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited ownership diagnostic class. Follow-up:
    ownership diagnostics phase.

- **Package/test class:** `compiler/tests/ownership` /
  `TestOwnershipLoopContinueExitReportsMaybeConsumedWithContinueLabel`
  - **T10 result:** expected `continue: consumed`, got alternate maybe-consumed diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited ownership diagnostic class. Follow-up:
    ownership diagnostics phase.

- **Package/test class:** `compiler/tests/ownership/actor_task` /
  `TestActorTaskBoundedStressExamples/task_bounded_stress`
  - **T10 result:** flow fixed point failure
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited flow fixed point class. Follow-up: flow fixed
    point phase.

- **Package/test class:** `compiler/tests/runtime` /
  `TestIslandFinalizationRejectsStructFieldMergeAmbiguity`
  - **T10 result:** expected ambiguous resource provenance, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/runtime/resource_finalization` /
  `TestIslandFinalizationRejectsStructFieldMergeAmbiguity`
  - **T10 result:** expected ambiguous resource provenance, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited resource finalization class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety` /
  `TestPlan250SafetySendabilityAcrossModuleBoundaries`
  - **T10 result:** selective import `Msg` namespace error
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited actor payload/selective import class.
    Follow-up: actor payload/import phase.

- **Package/test class:** `compiler/tests/safety` /
  `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_`<!--
-->`provenance`
  - **T10 result:** expected safety diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety/diagnostics/core` /
  `TestSafetyDiagnosticCodesForBorrowedAggregateAndResourceKeyFamilies/resource_ambiguous_`<!--
-->`provenance`
  - **T10 result:** expected safety diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited resource diagnostic class. Follow-up:
    resource diagnostics phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestPrivacySecretTaintBeyondFunctionSignatures`
  - **T10 result:** expected secret-tainted diagnostics, got nil
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited effects/privacy diagnostic class. Follow-up:
    effects diagnostics phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestCapsulePermissionVocabularyDoesNotAliasCoreEffects`
  - **T10 result:** non-canonical `capsule.io` diagnostic
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited capsule effects class. Follow-up: capsule
    effects phase.

- **Package/test class:** `compiler/tests/safety/effects` /
  `TestCapabilityAttenuationPermissionIntegrationEdges`
  - **T10 result:** non-canonical `capsule.mem`/`capsule.io` diagnostics
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited capsule permission class. Follow-up: capsule
    effects phase.

- **Package/test class:** `compiler/tests/semantics` / `TestDeferRunsWhenLoopScopeExitsByContinue`
  - **T10 result:** flow fixed point failure
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited flow fixed point class. Follow-up: flow fixed
    point phase.

- **Package/test class:** `compiler/tests/semantics` /
  `TestDeferRejectsLaterConsumeOfCapturedDescendant/field_capture`
  - **T10 result:** `panic: assignment to entry in nil map`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited defer/ownership panic class. Follow-up:
    ownership/defer diagnostics phase.

- **Package/test class:** `cli/cmd/tetra` /
  `TestCheckCommandJSONDiagnosticsForResourceAmbiguousProvenanceCode`
  - **T10 result:** exit code `0`, unexpected successful check
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited CLI symptom of resource diagnostic gap.
    Follow-up: resource diagnostics phase.

- **Package/test class:** `cli/cmd/tetra` / `TestSmokeCommandWritesReport`
  - **T10 result:** smoke exit code `1`, `Smoke linux-x64: 69/71 passed`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited smoke failure class. Follow-up: broad smoke
    cleanup after safety diagnostics.

- **Package/test class:** `cli/cmd/tetra` / `TestSmokeCommandWritesTOONReportMirror`
  - **T10 result:** smoke exit code `1`, `Smoke linux-x64: 69/71 passed`
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited smoke failure class. Follow-up: broad smoke
    cleanup after safety diagnostics.

- **Package/test class:** `cli/cmd/tetra` /
  `TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem`
  - **T10 result:** smoke exit code `1` for macos/windows native cases
  - **Classification:** inherited_baseline_failure
  - **Reason and follow-up phase:** Same T09 inherited smoke failure class. Follow-up: broad smoke
    cleanup after safety diagnostics.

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
