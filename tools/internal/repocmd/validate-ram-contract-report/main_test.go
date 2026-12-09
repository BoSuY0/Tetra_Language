package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRAMContractReportRejectsMissingBlocker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := strings.Replace(
		validRAMContractReportForTest(),
		`"blockers":["unknown_size"]`,
		`"blockers":[]`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "blocker") {
		t.Fatalf("validateRAMContractReport error = %v, want blocker rejection", err)
	}
}

func TestValidateRAMContractReportFileAcceptsCompilerReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	if err := os.WriteFile(path, []byte(validRAMContractReportForTest()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateRAMContractReport(path); err != nil {
		t.Fatalf("validateRAMContractReport: %v", err)
	}
}

func TestValidateRAMContractReportRejectsTrustedPlacementWithoutNoEscapeValidation(
	t *testing.T,
) {
	tests := []struct {
		name        string
		replacement string
	}{
		{name: "escaped_stack", replacement: `"escape_status":"escapes_return"`},
		{name: "conservative_stack", replacement: `"validation_status":"conservative"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ram-contract.json")
			raw := strings.Replace(
				validTrustedRAMContractReportForTest(),
				test.replacement[:strings.Index(test.replacement, ":")+1]+`"no_escape"`,
				test.replacement,
				1,
			)
			if strings.Contains(test.replacement, "validation_status") {
				raw = strings.Replace(
					validTrustedRAMContractReportForTest(),
					`"validation_status":"validated"`,
					test.replacement,
					1,
				)
			}
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateRAMContractReport(path)
			if err == nil || !strings.Contains(err.Error(), "trusted placement") {
				t.Fatalf(
					"validateRAMContractReport error = %v, want trusted placement no-escape proof rejection",
					err,
				)
			}
		})
	}
}

func TestValidateRAMContractReportRejectsRegionPlacementWithoutScopedProof(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	if err := os.WriteFile(
		path,
		[]byte(validRegionRAMContractReportWithProofKindForTest("allocation_placement")),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "scoped proof") {
		t.Fatalf(
			"validateRAMContractReport error = %v, want scoped proof rejection",
			err,
		)
	}
}

func TestValidateRAMContractReportRejectsForbiddenNonclaimText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := strings.Replace(
		validRAMContractReportForTest(),
		`"non_claims":["not Memory 100%","not full formal proof","not a performance benchmark"]`,
		`"non_claims":["Memory 100%"]`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "forbidden broad claim") {
		t.Fatalf(
			"validateRAMContractReport error = %v, want forbidden broad claim rejection",
			err,
		)
	}
}

func TestValidateRAMContractReportAllowsNegatedNonclaimText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := strings.Replace(
		validRAMContractReportForTest(),
		`"non_claims":["not Memory 100%","not full formal proof","not a performance benchmark"]`,
		("\"non_claims\":[\"no Memory 100% claim\",\"not a full formal p" +
			"roof\",\"does not claim zero heap for all programs\"]"),
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateRAMContractReport(path); err != nil {
		t.Fatalf("validateRAMContractReport rejected negated nonclaims: %v", err)
	}
}

func validRAMContractReportForTest() string {
	return ("{\n  \"schema_version\":\"tetra.ram-contract-report.v1\",\n  " +
		"\"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd84952893\",\n  " +
		"\"target\":\"linux-x64\",\n  \"generated_by\":\"test\",\n  \"r" +
		"ows\":[{\n    \"site_id\":\"site:main:alloc0\",\n    \"value_i" +
		"d\":\"alloc0\",\n    \"function\":\"main\",\n    \"intent\":\"" +
		"heap_fallback\",\n    \"requested_bytes\":8192,\n    \"bounded" +
		"\":false,\n    \"owner\":\"function:main\",\n    \"lifetime\":" +
		"\"function:main\",\n    \"escape_status\":\"unknown\",\n    \"" +
		"placement\":\"heap_unbounded\",\n    \"proof_ids\":[],\n    \"" +
		"blockers\":[\"unknown_size\"],\n    \"contract_grade\":\"M5\"," +
		"\n    \"validation_status\":\"conservative\"\n  }],\n  \"proof" +
		"s\":[],\n  \"summary\":{\"row_count\":1,\"artifact_grade\":\"M" +
		"5\",\"heap_rows\":1,\"copy_rows\":0,\"unbounded_rows\":1,\"bud" +
		"get_bytes\":8192},\n  \"non_claims\":[\"not Memory 100%\",\"no" +
		"t full formal proof\",\"not a performance benchmark\"]\n}")
}

func validTrustedRAMContractReportForTest() string {
	return ("{\n  \"schema_version\":\"tetra.ram-contract-report.v1\",\n  " +
		"\"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd84952893\",\n  " +
		"\"target\":\"linux-x64\",\n  \"generated_by\":\"test\",\n  \"r" +
		"ows\":[{\n    \"site_id\":\"site:main:alloc0\",\n    \"value_i" +
		"d\":\"alloc0\",\n    \"function\":\"main\",\n    \"intent\":\"" +
		"allocation\",\n    \"requested_bytes\":16,\n    \"bounded\":tr" +
		"ue,\n    \"owner\":\"function:main\",\n    \"lifetime\":\"func" +
		"tion:main\",\n    \"escape_status\":\"no_escape\",\n    \"plac" +
		"ement\":\"stack\",\n    \"proof_ids\":[\"proof:ram:main:alloc0" +
		"\"],\n    \"blockers\":[],\n    \"contract_grade\":\"M1\",\n  " +
		"  \"validation_status\":\"validated\"\n  }],\n  \"proofs\":[{" +
		"\"proof_id\":\"proof:ram:main:alloc0\",\"kind\":\"allocation_p" +
		"lacement\",\"subject\":\"main/alloc0\",\"stable_hash\":\"sha25" +
		"6:test\",\"status\":\"proven\"}],\n  \"summary\":{\"row_count" +
		"\":1,\"artifact_grade\":\"M1\",\"heap_rows\":0,\"copy_rows\":0" +
		",\"unbounded_rows\":0,\"budget_bytes\":16},\n  \"non_claims\":" +
		"[\"not Memory 100%\",\"not full formal proof\",\"not a perform" +
		"ance benchmark\"]\n}")
}

func validRegionRAMContractReportWithProofKindForTest(kind string) string {
	return ("{\n  \"schema_version\":\"tetra.ram-contract-report.v1\",\n  " +
		"\"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd84952893\",\n  " +
		"\"target\":\"linux-x64\",\n  \"generated_by\":\"test\",\n  \"r" +
		"ows\":[{\n    \"site_id\":\"site:main:region\",\n    \"value_i" +
		"d\":\"region\",\n    \"function\":\"main\",\n    \"intent\":\"" +
		"region_alloc\",\n    \"requested_bytes\":16,\n    \"bounded\":" +
		"true,\n    \"owner\":\"function:main\",\n    \"lifetime\":\"re" +
		"gion:main:temp\",\n    \"escape_status\":\"no_escape\",\n    " +
		"\"placement\":\"region\",\n    \"proof_ids\":[\"proof:ram:main" +
		":region\"],\n    \"blockers\":[],\n    \"contract_grade\":\"M3" +
		"\",\n    \"validation_status\":\"validated\"\n  }],\n  \"proof" +
		("s\":[{\"proof_id\":\"proof:ram:main:re" +
			"gion\",\"kind\":\"")) + kind + (("\",\"subject\":\"main/region\",\"stabl" +
		"e_hash\":\"sha256:test\"") +
		",\"status\":\"proven\"}],\n  \"summary\":{\"row_count\":1,\"ar" +
		"tifact_grade\":\"M3\",\"heap_rows\":0,\"copy_rows\":0,\"unboun" +
		"ded_rows\":0,\"budget_bytes\":16},\n  \"non_claims\":[\"not Me" +
		"mory 100%\",\"not full formal proof\",\"not a performance benc" +
		"hmark\"]\n}")
}
