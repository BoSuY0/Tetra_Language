package testallharness

func fakeGoScript() string {
	return `#!/usr/bin/env bash
set -euo pipefail
if [[ -n "${TETRA_FAKE_GO_LOG:-}" ]]; then
  printf '%s\n' "$*" >>"$TETRA_FAKE_GO_LOG"
fi
emit_tetra_api_metadata() {
  printf '%s' '<!-- tetra-api-metadata: {"schema":"tetra.api.v1alpha1",'
  printf '%s' '"api_hash":"sha256:ede46e5e34948c25f6ec38b0b963a2d8d42f5aa'
  printf '%s' '09071128581ee08271e966459",'
  printf '%s\n\n' '"module_count":1,"entry_count":1} -->'
}
if [[ "${1:-}" == "run" ]] &&
  [[ "${2:-}" == "./tools/cmd/validate-test-all-summary" ]] &&
  [[ "${TETRA_FAIL_SUMMARY_VALIDATOR:-}" == "1" ]]; then
  echo "summary validator unavailable" >&2
  exit 23
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/json-to-toon" ]]; then
  out=""
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --out)
        out="$2"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  if [[ -n "$out" ]]; then
    mkdir -p "$(dirname "$out")"
    printf 'status: pass\n' >"$out"
  fi
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/gen-manifest" ]]; then
  out=""
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -o)
        out="$2"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  if [[ -n "$out" ]]; then
    printf '{}\n' >"$out"
  fi
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/gen-docs" ]]; then
  printf '%s\n' '# Generated Tetra API Docs' ''
  emit_tetra_api_metadata
  printf '%s\n' '## examples' '' '### Functions' ''
  printf '%b\n' '- \x60func main() -> Int\x60'
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/validate-safety-readiness" ]]; then
  if [[ "${TETRA_FAIL_SAFETY_READINESS:-}" == "1" ]]; then
    echo "safety readiness failed" >&2
    exit 19
  fi
  out=""
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --out)
        out="$2"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  if [[ -n "$out" ]]; then
    mkdir -p "$(dirname "$out")"
    cat >"$out" <<'JSON'
{"schema":"tetra.safety-readiness.v1","status":"pass","version":"v0.4.0","required_features":[]}
JSON
  fi
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/memory-fuzz-short" ]]; then
  report_dir=""
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --report-dir)
        report_dir="$2"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  if [[ -n "$report_dir" ]]; then
    mkdir -p -- "$report_dir"
    cat >"$report_dir/memory-fuzz-oracle.json" <<'JSON'
{"schema_version":"tetra.memory-fuzz.oracle.v1","scope":"memory_production_core_v1_mpc15"}
JSON
    cat >"$report_dir/summary.md" <<'MD'
# Memory Fuzz Short Summary

- tier: Tier 1 short CI smoke
- report: memory-fuzz-oracle.json
MD
    memory_fuzz_cmd="go run ./tools/cmd/memory-fuzz-short"
    memory_fuzz_cmd="$memory_fuzz_cmd --tier 1 --report-dir <artifact-dir>"
    validate_fuzz_cmd="go run ./tools/cmd/validate-memory-fuzz-oracle"
    validate_fuzz_cmd="$validate_fuzz_cmd --report <artifact-dir>/memory-fuzz-oracle.json"
    validate_fuzz_cmd="$validate_fuzz_cmd --artifact-dir <artifact-dir>"
    cat >"$report_dir/summary.json" <<JSON
{
  "schema_version": "tetra.memory-fuzz-short.summary.v1",
  "kind": "tier1_short_ci_smoke",
  "tier": "tier1_short_ci_smoke",
  "status": "pass",
  "artifacts": {
    "oracle_report": "memory-fuzz-oracle.json",
    "summary_md": "summary.md",
    "summary_json": "summary.json"
  },
  "commands": [
    {
      "name": "memory-fuzz-short",
      "command": "$memory_fuzz_cmd",
      "status": "pass"
    },
    {
      "name": "validate-memory-fuzz-oracle",
      "command": "$validate_fuzz_cmd",
      "status": "pass"
    }
  ]
}
JSON
  fi
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/ram-contract-fuzz-short" ]]; then
  report_dir=""
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --report-dir)
        report_dir="$2"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  if [[ -n "$report_dir" ]]; then
    mkdir -p -- "$report_dir"
    cat >"$report_dir/ram-contract-fuzz-oracle.json" <<JSON
{"schema":"tetra.ram-contract-fuzz-oracle.v1","status":"pass","artifact_dir":"$report_dir"}
JSON
    cat >"$report_dir/ram-contract-report.json" <<'JSON'
{
  "schema_version": "tetra.ram-contract-report.v1",
  "entrypoint": "main",
  "target": "linux-x64",
  "git_head": "e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "rows": [],
  "blockers": [],
  "summary": {
    "total_heap_bytes": 0,
    "total_copy_bytes": 0,
    "unbounded_rows": 0,
    "heap_blockers": 0,
    "copy_blockers": 0
  }
}
JSON
    cat >"$report_dir/memory-grade-report.json" <<'JSON'
{
  "schema_version": "tetra.memory-grade-report.v1",
  "grade": "M0",
  "reasons": ["no heap or copy blockers"],
  "ram_contract_report": "ram-contract-report.json"
}
JSON
    cat >"$report_dir/proof-store-summary.json" <<'JSON'
{"schema_version":"tetra.proof-store-summary.v1","proofs":[],"invalid_references":[]}
JSON
    cat >"$report_dir/validation-pipeline-coverage.json" <<'JSON'
{
  "schema_version": "tetra.validation-pipeline-coverage.v1",
  "stages": [{"name":"ram-contract","status":"pass"}]
}
JSON
    cat >"$report_dir/heap-blockers.json" <<'JSON'
{"schema_version":"tetra.ram-blockers.v1","kind":"heap","blockers":[]}
JSON
    cat >"$report_dir/copy-blockers.json" <<'JSON'
{"schema_version":"tetra.ram-blockers.v1","kind":"copy","blockers":[]}
JSON
  fi
  exit 0
fi
if [[ "${1:-}" == "test" ]]; then
  pkg="${2:-}"
  shift 2 || true
  list_mode=false
  list_pattern=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -list)
        list_mode=true
        list_pattern="${2:-}"
        shift 2 || true
        ;;
      -list=*)
        list_mode=true
        list_pattern="${1#-list=}"
        shift
        ;;
      *)
        shift
        ;;
    esac
  done
  if [[ "$list_mode" == true ]]; then
    if [[ "${TETRA_FAKE_SKIP_UNSAFE_PROMOTION_LIST:-}" == "1" ]] &&
      [[ "$list_pattern" == *Unsafe* ]]; then
      exit 0
    fi
    if [[ "${TETRA_FAKE_SKIP_BOUNDS_PROOF_LIST:-}" == "1" ]]; then
      case "$list_pattern" in
        *Bounds*|*Proof*|*Unchecked*) exit 0 ;;
      esac
    fi
    if [[ "${TETRA_FAKE_SKIP_MEMORY_FUZZ_ORACLE_LIST:-}" == "1" ]] &&
      [[ "$pkg" == "./tools/cmd/memory-fuzz-short" ]]; then
      exit 0
    fi
		if [[ "${TETRA_FAKE_SKIP_HOST_LEAK_LIST:-}" == "1" && "$pkg" == "./cli/internal/actornet" ]]; then
			exit 0
		fi
    if [[ "${TETRA_FAKE_SKIP_RAM_CONTRACT_LIST:-}" == "1" ]] &&
      [[ "$pkg" == "./tools/cmd/ram-contract-fuzz-short" ]]; then
      exit 0
    fi
    case "$pkg" in
      ./compiler/internal/memoryfacts)
        printf '%s\n' \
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
          TestValidateMemoryReportRejectsValidatedUnsafeUnknownTrustedStorage \
          TestMemoryIdealV6ProjectsBoundsProofFacts \
          TestMemoryIdealV6ProjectsMissingProofRejection \
          TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent \
          TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID
        ;;
      ./tools/cmd/validate-memory-report)
        printf '%s\n' \
          TestValidateMemoryReportRejectsSafeKnownFromUnsafeUnknown \
          TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaim \
          TestValidateMemoryReportRejectsUnsafeCheckedGenericPromotion \
          TestValidateMemoryReportRejectsUnsafeUnknownZeroCost \
          TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericClaim \
          TestValidateMemoryReportRejectsUnsafeUnknownTrustedStorage \
          TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent \
          TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID
        ;;
      ./compiler)
        printf '%s\n' \
          TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvariants \
          TestClassifyMemoryFuzzOracleObservation \
          TestValidateMemoryFuzzOracleReportRejectsDrift \
          TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \
          TestValidateMemoryFuzzOracleReportRejectsV12ReleaseEvidenceDrift \
          TestBuildBoundsAndProofReportsShowWhileRangeReason
        ;;
      ./compiler/internal/validation)
        printf '%s\n' \
          TestCheckBoundsProofsRejectsRemovedCheckWithoutProofID \
          TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof \
          TestValidateTranslationRejectsMissingProofIDAfterTransform
        ;;
      ./compiler/internal/plir)
        printf '%s\n' \
          TestVerifierRejectsUnknownProofUse \
          TestVerifierRejectsNonDominatingProofUse
        ;;
      ./compiler/internal/lower)
        printf '%s\n' \
          TestForSliceLoopUsesProofTaggedUncheckedIndexLoad \
          TestWhileLessThanLenUsesProofTaggedUncheckedIndexLoad \
          TestCopyLoopSourceLoadUsesProofTaggedUncheckedIndexLoad
        ;;
      ./tools/cmd/validate-memory-fuzz-oracle)
        printf '%s\n' \
          TestValidateMemoryFuzzOracleReportFileAcceptsCompilerReport \
          TestValidateMemoryFuzzOracleReportFileAcceptsTier1ArtifactBundle \
          TestValidateMemoryFuzzOracleReportFileRejectsInvalidReport \
          TestValidateMemoryFuzzOracleReportFileRejectsMissingV12ReleaseEvidence \
          TestValidateMemoryFuzzOracleReportFileRejectsMissingArtifactSummary \
          TestValidateMemoryFuzzOracleReportFileRejectsMissingValidatorProvenance
        ;;
      ./tools/cmd/memory-fuzz-short)
        printf '%s\n' \
          TestRunMemoryFuzzShortWritesValidatedArtifacts \
          TestRunMemoryFuzzShortRejectsUnsupportedTier \
          TestRunMemoryFuzzShortRejectsStaleReportDir
        ;;
      ./tools/cmd/ram-contract-fuzz-short)
        printf '%s\n' \
          TestRunRAMContractFuzzShortWritesValidatedArtifacts \
          TestRunRAMContractFuzzShortRejectsStaleReportDir
        ;;
      ./tools/cmd/validate-ram-contract-fuzz-oracle)
        printf '%s\n' \
          TestValidateRAMContractFuzzOracleAcceptsArtifactBundle \
          TestValidateRAMContractFuzzOracleRejectsMissingReport
        ;;
      ./tools/cmd/validate-ram-contract-report)
        printf '%s\n' \
          TestValidateRAMContractReportFileAcceptsCompilerReport \
          TestValidateRAMContractReportRejectsMissingBlocker
        ;;
      ./compiler/internal/ramcontract)
        printf '%s\n' \
          TestRAMContractFromAllocPlanTracksRowsAndBlockers \
          TestRAMContractRejectsMissingBlockerExplanation \
          TestRAMContractEnforcementFailsForHeap
        ;;
      ./cli/internal/actornet)
        printf '%s\n' \
          TestBrokerCloseReopenWithoutGoroutineLeak \
          TestBrokerCloseWithoutCancelStopsServeWatcher \
          TestBrokerRoutesFramesBetweenLoopbackNodesAndWritesReport \
          TestBrokerReportsNodeDownForMissingDestination
        ;;
    esac
    exit 0
  fi
fi
exit 0`
}
