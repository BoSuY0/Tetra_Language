package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateValidationPipelineCoverageRejectsArtifactWithoutValidators(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "coverage.json")
	raw := ("{\n  \"schema_version\":\"tetra.validation-pipeline-coverage.v" +
		"1\",\n  \"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd8495289" +
		"3\",\n  \"target\":\"linux-x64\",\n  \"generated_by\":\"test\"" +
		",\n  \"entries\":[{\"entrypoint\":\"BuildFileWithStatsOpt\",\"" +
		"artifact_path\":\"app\",\"status\":\"validated_by_pipeline\"}]" +
		",\n  \"non_claims\":[\"no full formal proof claim\"]\n}")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateValidationPipelineCoverage(path)
	if err == nil || !strings.Contains(err.Error(), "validators") {
		t.Fatalf(
			"validateValidationPipelineCoverage error = %v, want validators rejection",
			err,
		)
	}
}

func TestValidateValidationPipelineCoverageRejectsMissingBuildFileEntrypoint(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "coverage.json")
	raw := strings.Replace(
		validPipelineCoverageForTest(),
		("{\"entrypoint\":\"BuildFileWithStatsOpt\",\"artifact_path\":\"" +
			"app\",\"status\":\"validated_by_pipeline\",\"validators\":[\"r" +
			"amcontract.ValidateReport\"]},"),
		"",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateValidationPipelineCoverage(path)
	if err == nil || !strings.Contains(err.Error(), "BuildFileWithStatsOpt") {
		t.Fatalf(
			"validateValidationPipelineCoverage error = %v, want missing BuildFileWithStatsOpt rejection",
			err,
		)
	}
}

func TestValidateValidationPipelineCoverageRejectsMissingObjectEntrypointWhenObjectArtifactPresent(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "coverage.json")
	raw := strings.Replace(
		validPipelineCoverageForTest(),
		("{\"entrypoint\":\"buildObjectFileWithStatsOpt\",\"status\":\"f" +
			"ormal_exemption_with_reason\",\"exemption\":\"not exercised by" +
			" this linux-x64 RAM release fixture; object builds must carry " +
			"their own RAM coverage evidence\"},"),
		"",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateValidationPipelineCoverage(path)
	if err == nil || !strings.Contains(err.Error(), "buildObjectFileWithStatsOpt") {
		t.Fatalf(
			"validateValidationPipelineCoverage error = %v, want missing object entrypoint rejection",
			err,
		)
	}
}

func TestValidateValidationPipelineCoverageRejectsInvalidExemption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "coverage.json")
	raw := strings.Replace(
		validPipelineCoverageForTest(),
		("not exercised by this linux-x64 RAM release fixture; object " +
			"builds must carry their own RAM coverage evidence"),
		"todo",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateValidationPipelineCoverage(path)
	if err == nil || !strings.Contains(err.Error(), "exemption") {
		t.Fatalf(
			"validateValidationPipelineCoverage error = %v, want invalid exemption rejection",
			err,
		)
	}
}

func validPipelineCoverageForTest() string {
	return ("{\n  \"schema_version\":\"tetra.validation-pipeline-coverage.v" +
		"1\",\n  \"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd8495289" +
		"3\",\n  \"target\":\"linux-x64\",\n  \"generated_by\":\"test\"" +
		",\n  \"entries\":[\n    {\"entrypoint\":\"BuildFileWithStatsOp" +
		"t\",\"artifact_path\":\"app\",\"status\":\"validated_by_pipeli" +
		"ne\",\"validators\":[\"ramcontract.ValidateReport\"]},\n    {" +
		"\"entrypoint\":\"buildObjectFileWithStatsOpt\",\"status\":\"fo" +
		"rmal_exemption_with_reason\",\"exemption\":\"not exercised by " +
		"this linux-x64 RAM release fixture; object builds must carry t" +
		"heir own RAM coverage evidence\"},\n    {\"entrypoint\":\"buil" +
		"dLibraryObjectWithStatsOpt\",\"status\":\"formal_exemption_wit" +
		"h_reason\",\"exemption\":\"not exercised by this linux-x64 RAM" +
		" release fixture; library builds must carry their own RAM cove" +
		"rage evidence\"},\n    {\"entrypoint\":\"InterfaceOnly\",\"sta" +
		"tus\":\"formal_exemption_with_reason\",\"exemption\":\"interfa" +
		"ce-only mode does not produce a RAM artifact in this release f" +
		"ixture\"},\n    {\"entrypoint\":\"wasm32-wasi-build\",\"status" +
		"\":\"formal_exemption_with_reason\",\"exemption\":\"wasm32-was" +
		"i RAM coverage is target-specific and not claimed by this linu" +
		"x-x64 release fixture\"},\n    {\"entrypoint\":\"wasm32-web-bu" +
		"ild\",\"status\":\"formal_exemption_with_reason\",\"exemption" +
		"\":\"wasm32-web RAM coverage is target-specific and not claime" +
		"d by this linux-x64 release fixture\"},\n    {\"entrypoint\":" +
		"\"explain-report-path\",\"status\":\"formal_exemption_with_rea" +
		"son\",\"exemption\":\"explain report path is not artifact-prod" +
		"ucing in this release fixture\"}\n  ],\n  \"non_claims\":[\"no" +
		" full formal proof claim\"]\n}")
}
