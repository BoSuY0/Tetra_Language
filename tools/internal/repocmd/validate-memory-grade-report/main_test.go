package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateMemoryGradeReportRejectsContradictorySummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-grade.json")
	raw := ("{\n  \"schema_version\":\"tetra.memory-grade-report.v1\",\n  " +
		"\"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd84952893\",\n  " +
		"\"target\":\"linux-x64\",\n  \"generated_by\":\"test\",\n  \"a" +
		"rtifact_grade\":\"M5\",\n  \"functions\":[],\n  \"summary\":{" +
		"\"row_count\":1,\"artifact_grade\":\"M0\",\"heap_rows\":1,\"co" +
		"py_rows\":0,\"unbounded_rows\":1,\"budget_bytes\":8192},\n  \"" +
		"non_claims\":[\"no Memory 100% claim\"]\n}")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryGradeReport(path)
	if err == nil || !strings.Contains(err.Error(), "artifact_grade") {
		t.Fatalf(
			"validateMemoryGradeReport error = %v, want artifact_grade rejection",
			err,
		)
	}
}
