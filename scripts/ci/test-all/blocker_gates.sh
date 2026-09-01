#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

require_named_go_test_names() {
  local label="$1"
  shift
  local package="$1"
  local pattern="$2"
  shift 2
  local list_out
  if ! list_out="$(go test "$package" -list "$pattern")"; then
    return 1
  fi
  local name
  for name in "$@"; do
    if ! printf '%s\n' "$list_out" | grep -qx "$name"; then
      echo "missing required $label test: $package $name" >&2
      return 1
    fi
  done
}

require_go_test_names() {
  require_named_go_test_names "unsafe promotion blocker" "$@"
}

require_bounds_go_test_names() {
  require_named_go_test_names "bounds proof blocker" "$@"
}

require_memory_fuzz_go_test_names() {
  require_named_go_test_names "memory fuzz oracle gate" "$@"
}

require_ram_contract_go_test_names() {
  require_named_go_test_names "RAM contract fuzz oracle gate" "$@"
}

require_host_leak_go_test_names() {
  require_named_go_test_names "host leak blocker" "$@"
}

check_unsafe_promotion_blockers() {
  require_go_test_names ./compiler/internal/memoryfacts_test \
    'UnsafeUnknown|UnsafeVerified|Promotion' \
    TestMemoryFactsRejectsUnsafeUnknownToSafeKnown \
    TestMemoryFactsRejectsDirectSafeBorrowedFromUnsafeUnknown \
    TestMemoryFactsRejectsDirectSafeOwnedFromUnsafeUnknown \
    TestMemoryFactsRejectsUnsafeUnknownNoAliasAndBoundsProofClaims \
    TestMemoryFactsRejectsUnsafeCheckedGenericPromotions \
    TestMemoryFactsRejectsUnsafeVerifiedRootGenericClaims \
    TestMemoryFactsRejectsValidatedUnsafeUnknownTrustedStorage \
    TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaims \
    TestValidateMemoryReportRejectsUnsafeCheckedGenericPromotions \
    TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericClaims \
    TestValidateMemoryReportRejectsValidatedUnsafeUnknownTrustedStorage || return 1
  go test ./compiler/internal/memoryfacts_test \
    -run 'UnsafeUnknown|UnsafeVerified|Promotion' \
    -count=1 || return 1

  unsafe_report_pattern='Unsafe|Promotion|Optimization|TrustedStorage'
  require_go_test_names ./compiler/cmd/validate-memory-report "$unsafe_report_pattern" \
    TestValidateMemoryReportRejectsSafeKnownFromUnsafeUnknown \
    TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaim \
    TestValidateMemoryReportRejectsUnsafeCheckedGenericPromotion \
    TestValidateMemoryReportRejectsUnsafeUnknownZeroCost \
    TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericClaim \
    TestValidateMemoryReportRejectsUnsafeUnknownTrustedStorage || return 1
  go test ./compiler/cmd/validate-memory-report \
    -run "$unsafe_report_pattern" \
    -count=1 || return 1

  require_go_test_names ./compiler 'Unsafe|Raw|MemoryFuzzOracle' \
    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
    TestClassifyMemoryFuzzOracleObservation \
    TestValidateMemoryFuzzOracleReportRejectsDrift \
    TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift || return 1
  go test ./compiler -run 'Unsafe|Raw|MemoryFuzzOracle' -count=1 || return 1

  memory_fuzz_report_pattern='MemoryFuzzOracle|Unsafe|Promotion|Blocking'
  require_go_test_names \
    ./tools/cmd/validate-memory-fuzz-oracle \
    "$memory_fuzz_report_pattern" \
    TestValidateMemoryFuzzOracleReportFileAcceptsCompilerReport \
    TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingV12ReleaseEvidence || return 1
  go test ./tools/cmd/validate-memory-fuzz-oracle \
    -run "$memory_fuzz_report_pattern" \
    -count=1
}

check_bounds_proof_blockers() {
  require_bounds_go_test_names ./compiler/internal/validation 'Bounds|Proof|Unchecked' \
    TestCheckBoundsProofsRejectsRemovedCheckWithoutProofID \
    TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof \
    TestValidateTranslationRejectsMissingProofIDAfterTransform || return 1
  require_bounds_go_test_names ./compiler/internal/plir/plir_test 'Bounds|Proof|Unchecked' \
    TestVerifierRejectsUnknownProofUse \
    TestVerifierRejectsNonDominatingProofUse || return 1
  require_bounds_go_test_names ./compiler/internal/lower 'Bounds|Proof|Unchecked' \
    TestForSliceLoopUsesProofTaggedUncheckedIndexLoad \
    TestWhileLessThanLenUsesProofTaggedUncheckedIndexLoad \
    TestCopyLoopSourceLoadUsesProofTaggedUncheckedIndexLoad || return 1
  go test \
    ./compiler/internal/plir/plir_test \
    ./compiler/internal/lower \
    ./compiler/internal/validation \
    -run 'Bounds|Proof|Unchecked' \
    -count=1 || return 1

  require_bounds_go_test_names ./compiler/internal/memoryfacts_test 'Bounds|Proof' \
    TestMemoryIdealV6ProjectsBoundsProofFacts \
    TestMemoryIdealV6ProjectsMissingProofRejection \
    TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent \
    TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID || return 1
  require_bounds_go_test_names ./compiler/cmd/validate-memory-report 'Bounds|Proof' \
    TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent \
    TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID || return 1
  go test \
    ./compiler/internal/memoryfacts_test \
    ./compiler/cmd/validate-memory-report \
    -run 'Bounds|Proof' \
    -count=1 || return 1

  require_bounds_go_test_names ./compiler 'Bounds|MemoryFuzzOracle' \
    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
    TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift \
    TestBuildBoundsAndProofReportsShowWhileRangeReason || return 1
  go test ./compiler -run 'Bounds|MemoryFuzzOracle' -count=1
}

check_memory_fuzz_oracle_gate() {
  local fuzz_dir="$report_dir/memory-fuzz-tier1"

  require_memory_fuzz_go_test_names ./tools/cmd/memory-fuzz-short 'MemoryFuzzShort|Tier|ReportDir' \
    TestRunMemoryFuzzShortWritesValidatedArtifacts \
    TestRunMemoryFuzzShortRejectsUnsupportedTier \
    TestRunMemoryFuzzShortRejectsStaleReportDir || return 1
  require_memory_fuzz_go_test_names \
    ./tools/cmd/validate-memory-fuzz-oracle \
    'MemoryFuzzOracle|Artifact|Provenance' \
    TestValidateMemoryFuzzOracleReportFileAcceptsCompilerReport \
    TestValidateMemoryFuzzOracleReportFileAcceptsTier1ArtifactBundle \
    TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingArtifactSummary \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingValidatorProvenance || return 1
  require_memory_fuzz_go_test_names ./compiler 'MemoryFuzzOracle' \
    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
    TestClassifyMemoryFuzzOracleObservation \
    TestValidateMemoryFuzzOracleReportRejectsDrift \
    TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift || return 1

  go test ./compiler -run MemoryFuzzOracle -count=1 || return 1
  go test \
    ./tools/cmd/memory-fuzz-short \
    ./tools/cmd/validate-memory-fuzz-oracle \
    -count=1 || return 1
  go run ./tools/cmd/memory-fuzz-short --tier 1 --report-dir "$fuzz_dir" || return 1
  go run ./tools/cmd/validate-memory-fuzz-oracle \
    --report "$fuzz_dir/memory-fuzz-oracle.json" \
    --artifact-dir "$fuzz_dir" || return 1
  test -s "$fuzz_dir/memory-fuzz-oracle.json" || return 1
  test -s "$fuzz_dir/summary.md" || return 1
  test -s "$fuzz_dir/summary.json"
}

check_ram_contract_fuzz_oracle_gate() {
  local fuzz_dir="$report_dir/ram-contract-fuzz"

  require_ram_contract_go_test_names \
    ./tools/cmd/ram-contract-fuzz-short \
    'RAMContract|Fuzz|ReportDir' \
    TestRunRAMContractFuzzShortWritesValidatedArtifacts \
    TestRunRAMContractFuzzShortRejectsStaleReportDir || return 1
  require_ram_contract_go_test_names \
    ./tools/cmd/validate-ram-contract-fuzz-oracle \
    'RAMContract|Fuzz|Oracle' \
    TestValidateRAMContractFuzzOracleAcceptsArtifactBundle \
    TestValidateRAMContractFuzzOracleRejectsMissingReport || return 1
  require_ram_contract_go_test_names \
    ./tools/cmd/validate-ram-contract-report \
    'RAMContract|Blocker|Missing' \
    TestValidateRAMContractReportFileAcceptsCompilerReport \
    TestValidateRAMContractReportRejectsMissingBlocker || return 1
  require_ram_contract_go_test_names ./compiler/internal/ramcontract 'RAMContract|Enforce|Report' \
    TestRAMContractFromAllocPlanTracksRowsAndBlockers \
    TestRAMContractRejectsMissingBlockerExplanation \
    TestRAMContractEnforcementFailsForHeap || return 1

  go test \
    ./compiler/internal/ramcontract \
    ./tools/cmd/validate-ram-contract-report \
    ./tools/cmd/ram-contract-fuzz-short \
    ./tools/cmd/validate-ram-contract-fuzz-oracle \
    -run 'RAMContract|Fuzz|Blocker|Enforce' \
    -count=1 || return 1
  go run ./tools/cmd/ram-contract-fuzz-short --report-dir "$fuzz_dir" || return 1
  go run ./tools/cmd/validate-ram-contract-fuzz-oracle \
    --report "$fuzz_dir/ram-contract-fuzz-oracle.json" \
    --artifact-dir "$fuzz_dir" || return 1
  go run ./tools/cmd/validate-ram-contract-report \
    --report "$fuzz_dir/ram-contract-report.json" || return 1
  go run ./tools/cmd/validate-memory-grade-report \
    --report "$fuzz_dir/memory-grade-report.json" || return 1
  go run ./tools/cmd/validate-proof-store-summary \
    --report "$fuzz_dir/proof-store-summary.json" || return 1
  go run ./tools/cmd/validate-validation-pipeline-coverage \
    --report "$fuzz_dir/validation-pipeline-coverage.json" || return 1
  go run ./tools/cmd/validate-heap-blockers --report "$fuzz_dir/heap-blockers.json" || return 1
  go run ./tools/cmd/validate-copy-blockers --report "$fuzz_dir/copy-blockers.json" || return 1
  test -s "$fuzz_dir/ram-contract-fuzz-oracle.json" || return 1
  test -s "$fuzz_dir/ram-contract-report.json"
}

check_host_leak_blockers() {
  require_host_leak_go_test_names ./cli/internal/actornet 'Broker|Leak|CloseWithoutCancel' \
    TestBrokerCloseReopenWithoutGoroutineLeak \
    TestBrokerCloseWithoutCancelStopsServeWatcher \
    TestBrokerRoutesFramesBetweenLoopbackNodesAndWritesReport \
    TestBrokerReportsNodeDownForMissingDestination || return 1
  go test ./cli/internal/actornet -run 'Broker|Leak|CloseWithoutCancel' -count=1
}
