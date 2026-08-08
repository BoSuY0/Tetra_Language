package structure

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readScriptstestFile(t *testing.T, rel string) ([]byte, error) {
	t.Helper()
	root := repoRoot(t)
	base := filepath.Join(root, "tools", "scriptstest")
	for _, dir := range []string{
		"",
		"structure",
		"surface",
		"surface/gates",
		"surface/probes",
		"postv04",
		"postv04/memory",
		"postv04/production",
		"release_v040",
		"release_legacy",
		"release_v030",
		"release_v030/static",
		"release_v10",
		"release_v10/artifacts",
		"test_all",
		"workflows",
		"fuzz",
		"shell",
		"workspace",
	} {
		raw, err := os.ReadFile(filepath.Join(base, dir, rel))
		if err == nil || !os.IsNotExist(err) {
			return raw, err
		}
	}
	return nil, os.ErrNotExist
}

var releaseV1SplitSymbolExpectations = map[string][]string{
	"release_v030/static/release_v030_fixture_aliases_test.go": {
		"releaseV030FakeRepo",
		"releaseV030RunnableFakeRepo",
		"runReleaseV030Gate",
		"envHasPrefix",
		"filteredReleaseV030GateEnv",
		"runReleaseV030RunnableGate",
		"runReleaseV030RunnableGateWithEnv",
		"installReleaseV030SummaryEchoingGo",
		"installReleaseV030CanonicalArtifactGo",
		"installReleaseV030CIMissingSignoffFailingFinalArtifactHashGo",
		"installReleaseV030FailingFinalArtifactHashGo",
		"installReleaseV030FailingSecurityReviewSha256",
		"installReleaseV030PortablePythonCanonicalizers",
	},
	"release_v030/static/internal/staticfixture/fake_repo.go": {
		"FakeRepo",
		"RunnableFakeRepo",
	},
	"release_v030/static/internal/staticfixture/go_stubs.go": {
		"InstallSummaryEchoingGo",
		"InstallCanonicalArtifactGo",
		"InstallCIMissingSignoffFailingFinalArtifactHashGo",
		"InstallFailingFinalArtifactHashGo",
		"InstallFailingSecurityReviewSha256",
		"InstallPortablePythonCanonicalizers",
	},
	"release_v030/static/internal/staticfixture/runner.go": {
		"RunGate",
		"RunRunnableGate",
		"RunRunnableGateWithEnv",
		"EnvHasPrefix",
		"FilteredGateEnv",
		"writeRuntimeSmokeReports",
	},
	"release_v10/release_v10_fixture_aliases_test.go": {
		"releaseV10GateFakeRepo",
		"releaseV10WASISmokeFakeRepo",
		"releaseV10WebSmokeFakeRepo",
		"writeToolWrapper",
		"writeReleaseV10FakeBrowser",
		"runReleaseV10WebSmoke",
		"readWebSmokeReport",
	},
	"release_v10/internal/releasefixture/gate.go": {
		"GateFakeRepo",
	},
	"release_v10/internal/releasefixture/wasi.go": {
		"WASISmokeFakeRepo",
	},
	"release_v10/internal/releasefixture/web.go": {
		"WebSmokeFakeRepo",
		"WriteToolWrapper",
		"WriteFakeBrowser",
		"RunWebSmoke",
		"ReadWebSmokeReport",
	},
	"workflows/helpers_test.go": {
		"repoRoot",
		"loadSurfaceReleaseContract",
		"loadMemory100Contract",
		"loadActorRuntimeFoundationContract",
		"loadRAMContract",
		"ciArtifactPaths",
		"assertOrderedFragments",
	},
	"test_all/internal/testallharness/helpers.go": {
		"HasStep",
		"StepLog",
		"ReadTestAllScript",
		"ReadReleaseV06GateScript",
		"Run",
		"RunSplit",
		"RunFromWorkingDir",
		"DecodeSummary",
	},
	"test_all/internal/testallharness/fixtures.go": {
		"FakeRepo",
	},
	"test_all/internal/testallharness/fixture_release_scripts.go": {
		"writeReleaseFixtureScripts",
	},
	"test_all/internal/testallharness/fixture_fake_go.go": {
		"fakeGoScript",
	},
	"test_all/internal/testallharness/fixture_fake_tetra.go": {
		"fakeTetraScript",
	},
	"release_current_surface_test.go": {
		"TestCurrentSupportedSurfaceDocumentIsReleaseAligned",
	},
	"release_bootstrap_test.go": {
		"TestBootstrapBuildsTetraAndTAlias",
	},
	"release_v10_web_smoke_test.go": {
		"TestReleaseV10WebSmokeScriptValidatesReportBeforeExit",
		"TestReleaseV10WebSmokeScriptCapturesUISchemaEvidence",
		"TestReleaseV10WebSmokeScriptCapturesRuntimeSignals",
		"TestReleaseV10WebSmokeScript_bindHTTPServerToLoopback",
		"Test_release_v1_0_web_smokeDiscoversGoogleChromeFallback",
		"Test_release_v1_0_web_smokeBrowserArgOverridesDiscovery",
		"Test_release_v1_0_web_smokeMissingExplicitBrowserWritesBlockedReport",
		"Test_release_v1_0_web_smokeValidateWASMImportsFailureWritesStructuredFailReport",
		"TestReleaseV10WebSmokeScriptsStayUnderHardCeiling",
	},
	"release_v10_wasi_smoke_test.go": {
		"TestReleaseV10WASISmokeScriptRejectsUISidecarsForDogfood",
		"TestReleaseV10WASISmokeUsesUnifiedCLIRuntimePath",
		"TestReleaseV10WASISmokeRunsUnifiedCLIAndValidatesReport",
	},
	"release_v10_gate_test.go": {
		"TestReleaseV10GateUsesRealV1Boundary",
		"TestReleaseV10GateScriptsStayUnderHardCeiling",
		"TestReleaseV10GateRunsDedicatedV1Workflow",
	},
	"release_v10_policy_test.go": {
		"TestReleaseV10SmokeScriptsHaveDefaultReportPaths",
		"TestRoadmapV10RecordsExplicitCompatibilityAndSafetyPolicy",
	},
	"release_v011_gate_test.go": {
		"TestReleaseV011GateDocumentsMandatoryTargets",
		"TestReleaseV011GateKeepsCurrentValidators",
		"TestReleaseV011GateRecordsBinarySizeEvidenceBeforeRepro",
		"TestReleaseV011GateValidatesJSONDiagnostics",
		"TestReleaseV011GateRequiresSecurityReviewSignoff",
		"TestReleaseV011GateArchivesReleaseStateKnownIssuesAndHashes",
		"TestReleaseV011GateChecksGeneratedArtifactChurn",
		"TestReleaseV011GateRunsVersionPreflightBeforePackageTests",
	},
	"release_v012_gate_test.go": {
		"TestReleaseV012GateArchivesReleaseStateWithExpectedVersion",
	},
	"release_v013_gate_test.go": {
		"TestReleaseV013GateIsCanonicalPatchGate",
		"TestReleaseV013GateValidatesPerformanceEvidenceArtifact",
	},
	"release_v020_gate_test.go": {
		"TestReleaseV020GateDelegatesWithV020Boundary",
	},
	"release_v030_gate_static_test.go": {
		"TestReleaseV030GateUsesDedicatedV030Boundary",
		"TestReleaseV030GateScriptsStayUnderHardCeiling",
		"TestReleaseV030ChecklistIsNonClaimingAndVersionScoped",
		"TestReleaseV030ChecklistAndGateRequireSecuritySignoff",
		"TestReleaseV030GateGoTestStepUnsetsReleaseInputEnv",
		"TestReleaseV030SecurityReviewWrapperUsesV030Name",
	},
	"release_v030_gate_evidence_test.go": {
		"TestReleaseV030GateRequireCleanRejectsDirtyWorktree",
		"TestReleaseV030GateValidatesFuzzArtifactsAfterShortFuzz",
		"TestReleaseV030GateRefreshesReleaseStateAfterFinalSummaryWrite",
		"TestReleaseV030GateWritesBlockedReleaseStateBeforeCIMissingSignoffExit",
		"TestReleaseV030GateValidatesGateSummaryArtifacts",
		"TestReleaseV030GateHashesEntireReportDirectory",
		"finalReleaseStateRefreshFollowsSummary",
	},
	"release_v030_gate_report_dir_test.go": {
		"TestReleaseV030GateRejectsExistingReportArtifacts",
		"TestReleaseV030GateRejectsSymlinkToExistingReportArtifacts",
		"TestReleaseV030GateRejectsDashPrefixedExistingReportArtifacts",
	},
	"release_v030_gate_residual_risks_test.go": {
		"TestReleaseV030GateRejectsUntriagedUnstableSeeds",
		"TestReleaseV030GateAcceptsTriagedUnstableSeeds",
		"TestReleaseV030GateWritesResidualRisksJSONArtifact",
		"TestReleaseV030GateAcceptsResidualRisksSourcePathStartingWithDash",
		"TestReleaseV030GateRejectsUnownedHighMediumResidualRisk",
		"TestReleaseV030GateRejectsResidualRisksJSONForWrongReleaseVersion",
		"TestReleaseV030GateRejectsMalformedResidualRisksJSON",
		"TestReleaseV030GateRejectsNullResidualRisksArray",
		"TestReleaseV030GateRejectsResidualRiskMissingRequiredFields",
		"TestReleaseV030RunnableGateFiltersAmbientResidualRisksEnv",
	},
	"release_v030_gate_security_signoff_test.go": {
		"TestReleaseV030GateCIModeAllowsMissingSecuritySignoffWithArtifact",
		"TestReleaseV030GateCIMissingSignoffWritesDetachedHashOutsideCanonicalManifest",
		"TestReleaseV030GateRequiresSecuritySignoffOutsideCIMode",
		"TestReleaseV030GateRequireCleanRequiresSecuritySignoffEvenInCIMode",
	},
	"release_v030_gate_security_signoff_acceptance_test.go": {
		"TestReleaseV030GateAcceptsSameRunSecuritySignoffWithFreshReportArtifacts",
		"TestReleaseV030GateAcceptsSecuritySignoffPathStartingWithDash",
		"TestReleaseV030GateWritesDetachedSecurityReviewHashOutsideCanonicalManifest",
	},
	"release_v030_gate_final_summary_test.go": {
		"TestReleaseV030GateBlocksFinalSummaryWhenPostSummaryArtifactHashCheckFails",
		"TestReleaseV030GateBlocksFinalSummaryWhenDetachedSecurityHashFails",
		"TestReleaseV030GateRecordsCIMissingSignoffFinalArtifactHashRefreshFailure",
		"TestReleaseV030GateCanonicalizesArtifactManifestWithPython3WhenPythonIsUnavailable",
		"TestReleaseV030GateRefreshesReleaseStateAfterFinalSummary",
		"countReleaseGateFailedSteps",
	},
	"release_v030_gate_runtime_smoke_test.go": {
		"TestReleaseV030GateRejectsBuildOnlyRuntimeSmokeEvidence",
		"TestReleaseV030GateRejectsWrongVersionRuntimeSmokeEvidence",
		"TestReleaseV030GateDoesNotArchivePartialRuntimeEvidenceWhenWindowsReportInvalid",
		"TestReleaseV030GateDoesNotArchivePartialRuntimeEvidenceWhenRuntimeCopyFails",
		"TestReleaseV030GateAcceptsRuntimeSmokeSourcePathStartingWithDash",
	},
	"release_v030_gate_runtime_smoke_schema_test.go": {
		"TestReleaseV030GateRejectsWrongGitHeadRuntimeSmokeEvidence",
		"TestReleaseV030GateRejectsRunnerRuntimeSmokeEvidence",
		"TestReleaseV030GateRejectsInvalidTimestampRuntimeSmokeEvidence",
		"TestReleaseV030GateRejectsLooseTimestampRuntimeSmokeEvidence",
		"TestReleaseV030GateRejectsMissingRequiredRuntimeSmokeCase",
		"TestReleaseV030GateRejectsRuntimeSmokeCaseErrorText",
	},
	"release_v030/static/runtime_smoke_schema/field_shape_test.go": {
		"TestReleaseV030GateRejectsEmptyRuntimeSmokeCaseName",
		"TestReleaseV030GateRejectsNonStringRuntimeSmokeCaseName",
		"TestReleaseV030GateRejectsNonBooleanRuntimeSmokeCaseStatus",
		"TestReleaseV030GateRejectsNonIntegerRuntimeSmokeCaseExitFields",
		"TestReleaseV030GateRejectsNonIntegerRuntimeSmokeCounts",
		"TestReleaseV030GateRejectsNonBooleanRuntimeSmokeIslandsDebug",
		"TestReleaseV030GateRejectsNonBooleanRuntimeSmokeBuildOnly",
		"TestReleaseV030GateRejectsNonStringRuntimeSmokeRunner",
	},
	"release_v040_gate_test.go": {
		"TestReleaseV040GateUsesDedicatedReadinessPreflight",
		"TestReleaseV040GateWritesBlockedSummaryOnReadinessFailure",
		"TestReleaseV040GateRejectsNonEmptyReportDirBeforeSideEffects",
	},
}

var releaseV1LegacyForbiddenSymbols = []string{
	"releaseV030FakeRepo",
	"releaseV030RunnableFakeRepo",
	"runReleaseV030Gate",
	"envHasPrefix",
	"filteredReleaseV030GateEnv",
	"runReleaseV030RunnableGate",
	"runReleaseV030RunnableGateWithEnv",
	"writeReleaseV030RuntimeSmokeReports",
	"installReleaseV030SummaryEchoingGo",
	"installReleaseV030CanonicalArtifactGo",
	"installReleaseV030CIMissingSignoffFailingFinalArtifactHashGo",
	"installReleaseV030FailingFinalArtifactHashGo",
	"installReleaseV030FailingSecurityReviewSha256",
	"installReleaseV030PortablePythonCanonicalizers",
	"releaseV10GateFakeRepo",
	"releaseV10WASISmokeFakeRepo",
	"releaseV10WebSmokeFakeRepo",
	"writeToolWrapper",
	"writeReleaseV10FakeBrowser",
	"runReleaseV10WebSmoke",
	"readWebSmokeReport",
	"shellSingleQuote",
	"copyFile",
	"repoRoot",
	"hasTestAllStep",
	"testAllStepLog",
	"readTestAllScript",
	"readReleaseV06GateScript",
	"runTestAll",
	"runTestAllSplit",
	"runTestAllFromWorkingDir",
	"decodeTestAllSummary",
	"TestReleaseV10WebSmokeScriptValidatesReportBeforeExit",
	"TestReleaseV10WebSmokeScriptCapturesUISchemaEvidence",
	"TestReleaseV10WebSmokeScriptCapturesRuntimeSignals",
	"TestReleaseV10WebSmokeScript_bindHTTPServerToLoopback",
	"Test_release_v1_0_web_smokeDiscoversGoogleChromeFallback",
	"Test_release_v1_0_web_smokeBrowserArgOverridesDiscovery",
	"Test_release_v1_0_web_smokeMissingExplicitBrowserWritesBlockedReport",
	"Test_release_v1_0_web_smokeValidateWASMImportsFailureWritesStructuredFailReport",
	"TestReleaseV10WebSmokeScriptsStayUnderHardCeiling",
	"TestReleaseV10WASISmokeScriptRejectsUISidecarsForDogfood",
	"TestReleaseV10WASISmokeUsesUnifiedCLIRuntimePath",
	"TestReleaseV10WASISmokeRunsUnifiedCLIAndValidatesReport",
	"TestReleaseV10GateUsesRealV1Boundary",
	"TestReleaseV10GateScriptsStayUnderHardCeiling",
	"TestReleaseV10GateRunsDedicatedV1Workflow",
	"TestReleaseV10SmokeScriptsHaveDefaultReportPaths",
	"TestRoadmapV10RecordsExplicitCompatibilityAndSafetyPolicy",
	"TestReleaseV011GateDocumentsMandatoryTargets",
	"TestReleaseV011GateKeepsCurrentValidators",
	"TestReleaseV011GateRecordsBinarySizeEvidenceBeforeRepro",
	"TestReleaseV011GateValidatesJSONDiagnostics",
	"TestReleaseV011GateRequiresSecurityReviewSignoff",
	"TestReleaseV011GateArchivesReleaseStateKnownIssuesAndHashes",
	"TestReleaseV011GateChecksGeneratedArtifactChurn",
	"TestReleaseV011GateRunsVersionPreflightBeforePackageTests",
	"TestReleaseV012GateArchivesReleaseStateWithExpectedVersion",
	"TestReleaseV013GateIsCanonicalPatchGate",
	"TestReleaseV013GateValidatesPerformanceEvidenceArtifact",
	"TestReleaseV020GateDelegatesWithV020Boundary",
	"TestReleaseV030GateUsesDedicatedV030Boundary",
	"TestReleaseV030GateScriptsStayUnderHardCeiling",
	"TestReleaseV030ChecklistIsNonClaimingAndVersionScoped",
	"TestReleaseV030ChecklistAndGateRequireSecuritySignoff",
	"TestReleaseV030GateGoTestStepUnsetsReleaseInputEnv",
	"TestReleaseV030SecurityReviewWrapperUsesV030Name",
	"TestReleaseV030GateRequireCleanRejectsDirtyWorktree",
	"TestReleaseV030GateValidatesFuzzArtifactsAfterShortFuzz",
	"TestReleaseV030GateRefreshesReleaseStateAfterFinalSummaryWrite",
	"TestReleaseV030GateWritesBlockedReleaseStateBeforeCIMissingSignoffExit",
	"TestReleaseV030GateValidatesGateSummaryArtifacts",
	"TestReleaseV030GateHashesEntireReportDirectory",
	"finalReleaseStateRefreshFollowsSummary",
	"TestReleaseV030GateRejectsExistingReportArtifacts",
	"TestReleaseV030GateRejectsSymlinkToExistingReportArtifacts",
	"TestReleaseV030GateRejectsDashPrefixedExistingReportArtifacts",
	"TestReleaseV030GateRejectsUntriagedUnstableSeeds",
	"TestReleaseV030GateAcceptsTriagedUnstableSeeds",
	"TestReleaseV030GateWritesResidualRisksJSONArtifact",
	"TestReleaseV030GateAcceptsResidualRisksSourcePathStartingWithDash",
	"TestReleaseV030GateRejectsUnownedHighMediumResidualRisk",
	"TestReleaseV030GateRejectsResidualRisksJSONForWrongReleaseVersion",
	"TestReleaseV030GateRejectsMalformedResidualRisksJSON",
	"TestReleaseV030GateRejectsNullResidualRisksArray",
	"TestReleaseV030GateRejectsResidualRiskMissingRequiredFields",
	"TestReleaseV030RunnableGateFiltersAmbientResidualRisksEnv",
	"TestReleaseV030GateCIModeAllowsMissingSecuritySignoffWithArtifact",
	"TestReleaseV030GateCIMissingSignoffWritesDetachedHashOutsideCanonicalManifest",
	"TestReleaseV030GateRequiresSecuritySignoffOutsideCIMode",
	"TestReleaseV030GateRequireCleanRequiresSecuritySignoffEvenInCIMode",
	"TestReleaseV030GateAcceptsSameRunSecuritySignoffWithFreshReportArtifacts",
	"TestReleaseV030GateAcceptsSecuritySignoffPathStartingWithDash",
	"TestReleaseV030GateWritesDetachedSecurityReviewHashOutsideCanonicalManifest",
	"TestReleaseV030GateBlocksFinalSummaryWhenPostSummaryArtifactHashCheckFails",
	"TestReleaseV030GateBlocksFinalSummaryWhenDetachedSecurityHashFails",
	"TestReleaseV030GateRecordsCIMissingSignoffFinalArtifactHashRefreshFailure",
	"TestReleaseV030GateCanonicalizesArtifactManifestWithPython3WhenPythonIsUnavailable",
	"TestReleaseV030GateRefreshesReleaseStateAfterFinalSummary",
	"countReleaseGateFailedSteps",
	"TestReleaseV030GateRejectsBuildOnlyRuntimeSmokeEvidence",
	"TestReleaseV030GateRejectsWrongVersionRuntimeSmokeEvidence",
	"TestReleaseV030GateDoesNotArchivePartialRuntimeEvidenceWhenWindowsReportInvalid",
	"TestReleaseV030GateDoesNotArchivePartialRuntimeEvidenceWhenRuntimeCopyFails",
	"TestReleaseV030GateAcceptsRuntimeSmokeSourcePathStartingWithDash",
	"TestReleaseV030GateRejectsWrongGitHeadRuntimeSmokeEvidence",
	"TestReleaseV030GateRejectsRunnerRuntimeSmokeEvidence",
	"TestReleaseV030GateRejectsInvalidTimestampRuntimeSmokeEvidence",
	"TestReleaseV030GateRejectsLooseTimestampRuntimeSmokeEvidence",
	"TestReleaseV030GateRejectsMissingRequiredRuntimeSmokeCase",
	"TestReleaseV030GateRejectsRuntimeSmokeCaseErrorText",
	"TestReleaseV030GateRejectsEmptyRuntimeSmokeCaseName",
	"TestReleaseV030GateRejectsNonStringRuntimeSmokeCaseName",
	"TestReleaseV030GateRejectsNonBooleanRuntimeSmokeCaseStatus",
	"TestReleaseV030GateRejectsNonIntegerRuntimeSmokeCaseExitFields",
	"TestReleaseV030GateRejectsNonIntegerRuntimeSmokeCounts",
	"TestReleaseV030GateRejectsNonBooleanRuntimeSmokeIslandsDebug",
	"TestReleaseV030GateRejectsNonBooleanRuntimeSmokeBuildOnly",
	"TestReleaseV030GateRejectsNonStringRuntimeSmokeRunner",
	"TestReleaseV040GateUsesDedicatedReadinessPreflight",
	"TestReleaseV040GateWritesBlockedSummaryOnReadinessFailure",
	"TestReleaseV040GateRejectsNonEmptyReportDirBeforeSideEffects",
	"TestCurrentSupportedSurfaceDocumentIsReleaseAligned",
	"TestBootstrapBuildsTetraAndTAlias",
}

func TestReleaseV1TestsAreSplitByFixtureDomain(t *testing.T) {
	assertReleaseV1SplitSymbols(t)
	assertReleaseV1WebFixtureType(t)
	assertTestAllHarnessShape(t)
	assertReleaseV1LegacyFileDoesNotContainSplitSymbols(t)
}

func assertReleaseV1SplitSymbols(t *testing.T) {
	t.Helper()
	for path, symbols := range releaseV1SplitSymbolExpectations {
		raw, err := readScriptstestFile(t, path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(raw)
		for _, symbol := range symbols {
			if !strings.Contains(text, "func "+symbol+"(") {
				t.Fatalf("%s must contain %s", path, symbol)
			}
		}
	}
}

func assertReleaseV1WebFixtureType(t *testing.T) {
	t.Helper()
	webFixtureRaw, err := readScriptstestFile(t, "release_v10/internal/releasefixture/web.go")
	if err != nil {
		t.Fatalf("read release_v10/internal/releasefixture/web.go: %v", err)
	}
	if !strings.Contains(string(webFixtureRaw), "type WebSmokeScriptReport struct") {
		t.Fatalf("release_v10/internal/releasefixture/web.go must contain WebSmokeScriptReport")
	}
}

func assertTestAllHarnessShape(t *testing.T) {
	t.Helper()
	helperRaw, err := readScriptstestFile(t, "test_all/internal/testallharness/helpers.go")
	if err != nil {
		t.Fatalf("read test_all/internal/testallharness/helpers.go: %v", err)
	}
	helperText := string(helperRaw)
	for _, want := range []string{
		"type Summary struct",
		"const FormatterStepName",
	} {
		if !strings.Contains(helperText, want) {
			t.Fatalf("test_all/internal/testallharness/helpers.go must contain %s", want)
		}
	}

	fixtureRaw, err := readScriptstestFile(t, "test_all/internal/testallharness/fixtures.go")
	if err != nil {
		t.Fatalf("read test_all/internal/testallharness/fixtures.go: %v", err)
	}
	if !strings.Contains(string(fixtureRaw), "func FakeRepo(") {
		t.Fatalf("test_all/internal/testallharness/fixtures.go must contain FakeRepo")
	}
}

func assertReleaseV1LegacyFileDoesNotContainSplitSymbols(t *testing.T) {
	t.Helper()
	raw, err := readScriptstestFile(t, "release_v1_test.go")
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read release_v1_test.go: %v", err)
	}
	text := string(raw)
	for _, symbol := range releaseV1LegacyForbiddenSymbols {
		if strings.Contains(text, "\nfunc "+symbol+"(") {
			t.Fatalf("release_v1_test.go still contains %s", symbol)
		}
	}
}

func TestTestAllBehaviorFixtureIsCanonicalInScriptstest(t *testing.T) {
	const testAllScriptSmokePath = "cli/cmd/tetra/test_all_script_test.go"

	path := filepath.Join(repoRoot(t), "cli", "cmd", "tetra", "test_all_script_test.go")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatalf("read cli test-all smoke test: %v", err)
	}
	text := string(raw)
	for _, forbidden := range []string{
		"func TestTestAllScriptKeepGoingJSONOnly(",
		"./tools/cmd/ram-contract-fuzz-short",
		"scripts/ci/test-all.sh\", scriptRaw",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf(
				"%s must not duplicate test-all behavior fixture %q; keep it in tools/scriptstest",
				testAllScriptSmokePath,
				forbidden,
			)
		}
	}
}
