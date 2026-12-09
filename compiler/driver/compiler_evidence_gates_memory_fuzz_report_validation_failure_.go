package driver

import (
	"fmt"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/ir/memoryfacts"
)

func memoryFuzzReportValidationFailureWitness() error {
	report := memoryfacts.Report{
		SchemaVersion: memoryfacts.ReportSchemaV2,
		Rows: []memoryfacts.ReportRow{{
			ProgramID:       "memory-fuzz-oracle",
			FunctionID:      "main",
			SiteID:          "unsafe:oracle",
			SourceFactID:    "memory-fuzz:unsafe-unknown",
			SourceStage:     memoryfacts.StagePLIR,
			Claim:           "unsafe_unknown became safe_known",
			ClaimLevel:      memoryfacts.ClaimConservative,
			ProvenanceClass: memoryfacts.ProvenanceSafeKnown,
			UnsafeClass:     memoryfacts.UnsafeUnknown,
			ValidatorStatus: memoryfacts.ValidatorNotApplicable,
			CostClass:       memoryfacts.CostConservativeFallback,
			Reason:          "fixture must be rejected so report validation failure remains a bug oracle",
		}},
	}
	err := memoryfacts.ValidateReport(report)
	if err == nil {
		return fmt.Errorf(
			("memory fuzz oracle witness expected MemoryFactGraph " +
				"validation failure for unsafe_unknown -> safe_known"),
		)
	}
	return nil
}

func memoryFuzzOracleCategories() []MemoryFuzzOracleCategory {
	return []MemoryFuzzOracleCategory{
		MemoryFuzzOracleCheckerRejectExpected,
		MemoryFuzzOracleRuntimeTrapExpected,
		MemoryFuzzOracleReferenceOutputExpected,
		MemoryFuzzOracleCompilerCrashBug,
		MemoryFuzzOracleMiscompileBug,
		MemoryFuzzOracleUnsafeUnknownOptimizedAsSafeBug,
		MemoryFuzzOracleReportValidationFailureBug,
	}
}

func memoryFuzzRequirementIDs() []MemoryFuzzRequirementID {
	return []MemoryFuzzRequirementID{
		MemoryFuzzRequirementTier1V0V11Coverage,
		MemoryFuzzRequirementCrashMiscompileArtifacts,
		MemoryFuzzRequirementBlockingMemoryFailures,
		MemoryFuzzRequirementTier2NightlySeedTriage,
		MemoryFuzzRequirementTier3ReleasePassOrClassify,
	}
}

func memoryFuzzSliceIDs() []string {
	return []string{
		"v0",
		"v1",
		"v2",
		"v3",
		"v4",
		"v5",
		"v6",
		"v7",
		"v8",
		"v9",
		"v10",
		"v11",
	}
}

func memoryFuzzInvariantIDs() []MemoryFuzzInvariantID {
	return []MemoryFuzzInvariantID{
		MemoryFuzzInvariantNoSafeMetadataMutation,
		MemoryFuzzInvariantNoBorrowedEscape,
		MemoryFuzzInvariantNoUnsafeUnknownToSafeKnown,
		MemoryFuzzInvariantNoBoundsRemovalWithoutProofID,
		MemoryFuzzInvariantNoStackRegionStorageWhenEscaped,
		MemoryFuzzInvariantReportsValidateAgainstFactGraph,
		MemoryFuzzInvariantReportsPreserveMemoryCostModel,
	}
}

func memoryFuzzBlockingCaseIDs() []MemoryFuzzBlockingCaseID {
	return []MemoryFuzzBlockingCaseID{
		MemoryFuzzBlockingUnsafeUnknownOptimizedAsSafe,
		MemoryFuzzBlockingBoundsCheckWithoutProofID,
		MemoryFuzzBlockingTrustedStorageUnderEscape,
		MemoryFuzzBlockingReportValidationFailure,
	}
}

func memoryFuzzGeneratorSurfaceTiers() []MemoryFuzzGeneratorSurfaceTier {
	return []MemoryFuzzGeneratorSurfaceTier{
		MemoryFuzzGeneratorTier1SupportedNow,
		MemoryFuzzGeneratorTier2SupportedNarrow,
		MemoryFuzzGeneratorTier3ConservativeRejected,
		MemoryFuzzGeneratorTier4Future,
	}
}

func memoryFuzzRequiredArtifactKinds() []string {
	return []string{
		"tier1_short_ci_smoke_report",
		"tier1_short_ci_smoke_summary",
		"tier1_short_ci_smoke_summary_json",
		"compiler_crash_reproducer",
		"miscompile_reproducer",
		"miscompile_reducer",
		"audit_contract",
	}
}

func knownMemoryFuzzRequirementID(id MemoryFuzzRequirementID) bool {
	for _, known := range memoryFuzzRequirementIDs() {
		if id == known {
			return true
		}
	}
	return false
}

func knownMemoryFuzzSliceID(id string) bool {
	for _, known := range memoryFuzzSliceIDs() {
		if id == known {
			return true
		}
	}
	return false
}

func knownMemoryFuzzOracleCategory(category MemoryFuzzOracleCategory) bool {
	for _, known := range memoryFuzzOracleCategories() {
		if category == known {
			return true
		}
	}
	return false
}

func knownMemoryFuzzTier(tier MemoryFuzzTier) bool {
	switch tier {
	case MemoryFuzzTier1ShortCI, MemoryFuzzTier2Nightly, MemoryFuzzTier3ReleaseFocused:
		return true
	default:
		return false
	}
}

func knownMemoryFuzzInvariantID(id MemoryFuzzInvariantID) bool {
	for _, known := range memoryFuzzInvariantIDs() {
		if id == known {
			return true
		}
	}
	return false
}

func knownMemoryFuzzBlockingCaseID(id MemoryFuzzBlockingCaseID) bool {
	for _, known := range memoryFuzzBlockingCaseIDs() {
		if id == known {
			return true
		}
	}
	return false
}

func knownMemoryFuzzGeneratorSurfaceTier(tier MemoryFuzzGeneratorSurfaceTier) bool {
	for _, known := range memoryFuzzGeneratorSurfaceTiers() {
		if tier == known {
			return true
		}
	}
	return false
}

func knownMemoryFuzzStatus(status string) bool {
	return memoryfacts.KnownMemoryFuzzStatus(status)
}

func expectedMemoryFuzzOracleResult(
	category MemoryFuzzOracleCategory,
) MemoryFuzzOracleResult {
	switch category {
	case MemoryFuzzOracleCheckerRejectExpected,
		MemoryFuzzOracleRuntimeTrapExpected,
		MemoryFuzzOracleReferenceOutputExpected:
		return MemoryFuzzOraclePass
	case MemoryFuzzOracleCompilerCrashBug,
		MemoryFuzzOracleMiscompileBug,
		MemoryFuzzOracleUnsafeUnknownOptimizedAsSafeBug,
		MemoryFuzzOracleReportValidationFailureBug:
		return MemoryFuzzOracleBug
	default:
		return ""
	}
}

func (r *MemoryFuzzOracleReport) RowsByCategory(
	category MemoryFuzzOracleCategory,
) *MemoryFuzzOracleRow {
	entryledger.Unrecordable(
		"MemoryFuzzOracleReport.RowsByCategory", "entry replay is not implemented",
	)
	for i := range r.Rows {
		if r.Rows[i].Category == category {
			return &r.Rows[i]
		}
	}
	return &MemoryFuzzOracleRow{}
}

func (r *MemoryFuzzOracleReport) BlockingCase(
	id MemoryFuzzBlockingCaseID,
) *MemoryFuzzBlockingCaseRow {
	entryledger.Unrecordable("MemoryFuzzOracleReport.BlockingCase", "entry replay is not implemented")
	for i := range r.BlockingCases {
		if r.BlockingCases[i].ID == id {
			return &r.BlockingCases[i]
		}
	}
	return &MemoryFuzzBlockingCaseRow{}
}

func (r *MemoryFuzzOracleReport) TierPolicy(
	tier MemoryFuzzTier,
) *MemoryFuzzTierPolicyRow {
	entryledger.Unrecordable("MemoryFuzzOracleReport.TierPolicy", "entry replay is not implemented")
	for i := range r.TierPolicies {
		if r.TierPolicies[i].Tier == tier {
			return &r.TierPolicies[i]
		}
	}
	return &MemoryFuzzTierPolicyRow{}
}

func cloneMemoryFuzzOracleReport(in MemoryFuzzOracleReport) MemoryFuzzOracleReport {
	out := in
	out.Requirements = append([]MemoryFuzzRequirementRow(nil), in.Requirements...)
	out.SliceCoverage = append([]MemoryFuzzSliceCoverageRow(nil), in.SliceCoverage...)
	out.Rows = append([]MemoryFuzzOracleRow(nil), in.Rows...)
	out.Invariants = append([]MemoryFuzzInvariantRow(nil), in.Invariants...)
	out.GeneratorSurfaces = append(
		[]MemoryFuzzGeneratorSurfaceRow(nil),
		in.GeneratorSurfaces...)
	out.BlockingCases = append([]MemoryFuzzBlockingCaseRow(nil), in.BlockingCases...)
	out.TierPolicies = append([]MemoryFuzzTierPolicyRow(nil), in.TierPolicies...)
	out.Artifacts = append([]MemoryFuzzArtifact(nil), in.Artifacts...)
	out.NonClaims = append([]string(nil), in.NonClaims...)
	return out
}

func memoryFuzzHasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
