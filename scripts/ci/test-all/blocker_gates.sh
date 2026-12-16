#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

read_go_results() {
  if [[ "$go_stage_passed" != true ]]; then
    echo "this check requires a passed Go stage in this run" >&2
    return 1
  fi
  if [[ -s "$go_results_index" ]]; then
    return 0
  fi
  local events="$go_stage_log"
  if [[ -n "$shadow_capture_nested" && -s "$tmp_dir/canonical-go/stdout.jsonl" ]]; then
    events="$tmp_dir/canonical-go/stdout.jsonl"
  fi
  python3 -B "$script_dir/test-all/go_results.py" collect "$events" \
    >"$go_results_index.new" || return 1
  mv -- "$go_results_index.new" "$go_results_index"
}

require_go_results() {
  read_go_results || return 1
  local action="$1"
  shift
  python3 -B "$script_dir/test-all/go_results.py" "$action" "$go_results_index" "$@"
}

require_named_go_test_names() {
  require_go_results require-names "$@"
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
  require_go_test_names ./compiler/ir/memoryfacts_test \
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
  unsafe_report_pattern='Unsafe|Promotion|Optimization|TrustedStorage'
  require_go_test_names ./compiler/cmd/validate-memory-report "$unsafe_report_pattern" \
    TestValidateMemoryReportRejectsSafeKnownFromUnsafeUnknown \
    TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaim \
    TestValidateMemoryReportRejectsUnsafeCheckedGenericPromotion \
    TestValidateMemoryReportRejectsUnsafeUnknownZeroCost \
    TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericClaim \
    TestValidateMemoryReportRejectsUnsafeUnknownTrustedStorage || return 1
  require_go_test_names ./compiler/driver 'Unsafe|Raw|MemoryFuzzOracle' \
    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
    TestClassifyMemoryFuzzOracleObservation \
    TestValidateMemoryFuzzOracleReportRejectsDrift \
    TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift || return 1
  memory_fuzz_report_pattern='MemoryFuzzOracle|Unsafe|Promotion|Blocking'
  require_go_test_names \
    ./tools/internal/repocmd/validate-memory-fuzz-oracle \
    "$memory_fuzz_report_pattern" \
    TestValidateMemoryFuzzOracleReportFileAcceptsCompilerReport \
    TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingV12ReleaseEvidence
}

check_bounds_proof_blockers() {
  require_bounds_go_test_names ./compiler/ir/validation 'Bounds|Proof|Unchecked' \
    TestCheckBoundsProofsRejectsRemovedCheckWithoutProofID \
    TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof \
    TestValidateTranslationRejectsMissingProofIDAfterTransform || return 1
  require_bounds_go_test_names ./compiler/ir/plir/plir_test 'Bounds|Proof|Unchecked' \
    TestVerifierRejectsUnknownProofUse \
    TestVerifierRejectsNonDominatingProofUse || return 1
  require_bounds_go_test_names ./compiler/ir/lower 'Bounds|Proof|Unchecked' \
    TestForSliceLoopUsesProofTaggedUncheckedIndexLoad \
    TestWhileLessThanLenUsesProofTaggedUncheckedIndexLoad \
    TestCopyLoopSourceLoadUsesProofTaggedUncheckedIndexLoad || return 1
  require_bounds_go_test_names ./compiler/ir/memoryfacts_test 'Bounds|Proof' \
    TestMemoryIdealV6ProjectsBoundsProofFacts \
    TestMemoryIdealV6ProjectsMissingProofRejection \
    TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent \
    TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID || return 1
  require_bounds_go_test_names ./compiler/cmd/validate-memory-report 'Bounds|Proof' \
    TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent \
    TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID || return 1
  require_bounds_go_test_names ./compiler/driver 'Bounds|MemoryFuzzOracle' \
    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
    TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift \
    TestBuildBoundsAndProofReportsShowWhileRangeReason
}

check_memory_fuzz_oracle_gate() {
  local fuzz_dir="$report_dir/memory-fuzz-tier1"

  require_memory_fuzz_go_test_names ./tools/internal/repocmd/memory-fuzz-short \
    'MemoryFuzzShort|Tier|ReportDir' \
    TestRunMemoryFuzzShortWritesValidatedArtifacts \
    TestRunMemoryFuzzShortRejectsUnsupportedTier \
    TestRunMemoryFuzzShortRejectsStaleReportDir || return 1
  require_memory_fuzz_go_test_names \
    ./tools/internal/repocmd/validate-memory-fuzz-oracle \
    'MemoryFuzzOracle|Artifact|Provenance' \
    TestValidateMemoryFuzzOracleReportFileAcceptsCompilerReport \
    TestValidateMemoryFuzzOracleReportFileAcceptsTier1ArtifactBundle \
    TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingArtifactSummary \
    TestValidateMemoryFuzzOracleReportFileRejectsMissingValidatorProvenance || return 1
  require_memory_fuzz_go_test_names ./compiler/driver 'MemoryFuzzOracle' \
    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
    TestClassifyMemoryFuzzOracleObservation \
    TestValidateMemoryFuzzOracleReportRejectsDrift \
    TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
    TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift || return 1

  go run ./tools/cmd/repo memory-fuzz-short --tier 1 --report-dir "$fuzz_dir" || return 1
  go run ./tools/cmd/repo validate-memory-fuzz-oracle --report "$fuzz_dir/memory-fuzz-oracle.json" \
    --artifact-dir "$fuzz_dir" || return 1
  test -s "$fuzz_dir/memory-fuzz-oracle.json" || return 1
  test -s "$fuzz_dir/summary.md" || return 1
  test -s "$fuzz_dir/summary.json"
}

check_ram_contract_fuzz_oracle_gate() {
  local fuzz_dir="$report_dir/ram-contract-fuzz"

  require_ram_contract_go_test_names \
    ./tools/internal/repocmd/ram-contract-fuzz-short \
    'RAMContract|Fuzz|ReportDir' \
    TestRunRAMContractFuzzShortWritesValidatedArtifacts \
    TestRunRAMContractFuzzShortRejectsStaleReportDir || return 1
  require_ram_contract_go_test_names \
    ./tools/internal/repocmd/validate-ram-contract-fuzz-oracle \
    'RAMContract|Fuzz|Oracle' \
    TestValidateRAMContractFuzzOracleAcceptsArtifactBundle \
    TestValidateRAMContractFuzzOracleRejectsMissingReport || return 1
  require_ram_contract_go_test_names \
    ./tools/internal/repocmd/validate-ram-contract-report \
    'RAMContract|Blocker|Missing' \
    TestValidateRAMContractReportFileAcceptsCompilerReport \
    TestValidateRAMContractReportRejectsMissingBlocker || return 1
  require_ram_contract_go_test_names ./compiler/driver/ramcontract 'RAMContract|Enforce|Report' \
    TestRAMContractFromAllocPlanTracksRowsAndBlockers \
    TestRAMContractRejectsMissingBlockerExplanation \
    TestRAMContractEnforcementFailsForHeap || return 1

  go run ./tools/cmd/repo ram-contract-fuzz-short --report-dir "$fuzz_dir" || return 1
  go run ./tools/cmd/repo validate-ram-contract-fuzz-oracle --report \
    "$fuzz_dir/ram-contract-fuzz-oracle.json" --artifact-dir "$fuzz_dir" || return 1
  go run ./tools/cmd/repo validate-ram-contract-report --report \
    "$fuzz_dir/ram-contract-report.json" \
    || return 1
  go run ./tools/cmd/repo validate-memory-grade-report \
    --report "$fuzz_dir/memory-grade-report.json" || return 1
  go run ./tools/cmd/repo validate-proof-store-summary \
    --report "$fuzz_dir/proof-store-summary.json" || return 1
  go run ./tools/cmd/repo validate-validation-pipeline-coverage \
    --report "$fuzz_dir/validation-pipeline-coverage.json" || return 1
  go run ./tools/cmd/repo validate-heap-blockers --report "$fuzz_dir/heap-blockers.json" || return 1
  go run ./tools/cmd/repo validate-copy-blockers --report "$fuzz_dir/copy-blockers.json" || return 1
  test -s "$fuzz_dir/ram-contract-fuzz-oracle.json" || return 1
  test -s "$fuzz_dir/ram-contract-report.json"
}

check_host_leak_blockers() {
  require_host_leak_go_test_names ./cli/internal/actornet 'Broker|Leak|CloseWithoutCancel' \
    TestBrokerCloseReopenWithoutGoroutineLeak \
    TestBrokerCloseWithoutCancelStopsServeWatcher \
    TestBrokerRoutesFramesBetweenLoopbackNodesAndWritesReport \
    TestBrokerReportsNodeDownForMissingDestination
}
