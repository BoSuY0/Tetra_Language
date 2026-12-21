package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/internal/toon"
)

func TestValidateTestReportAcceptsValidReport(t *testing.T) {
	report := ("{\n  \"total\": 2,\n  \"passed\": 1,\n  \"failed\": 1,\n  \"du" +
		"ration_ms\": 12,\n  \"files\": [\n    {\"filename\": \"a.tetra" +
		"\", \"total\": 2, \"passed\": 1, \"failed\": 1, \"duration_ms" +
		"\": 12}\n  ],\n  \"results\": [\n    {\"name\": \"ok\", \"file" +
		"name\": \"a.tetra\", \"index\": 0, \"function_name\": \"__tetr" +
		"a_test_0_ok\", \"exit_code\": 0, \"passed\": true, \"duration_" +
		"ms\": 5},\n    {\"name\": \"bad\", \"filename\": \"a.tetra\", " +
		"\"index\": 1, \"function_name\": \"__tetra_test_1_bad\", \"exi" +
		"t_code\": 1, \"passed\": false, \"duration_ms\": 7, \"error\":" +
		" \"exit code 1\"}\n  ]\n}")
	out, err := runValidator(t, report)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateTestReportAcceptsTOONReport(t *testing.T) {
	raw, err := toon.ConvertJSONToTOON([]byte((("{\n  \"total\": 1,\n  \"passed\": 1,\n" +
		"  \"failed\": 0,\n  \"ta") +
		"rget\": \"linux-x64\",\n  \"duration_ms\": 1,\n  \"files\": [" +
		"\n    {\"filename\": \"a.tetra\", \"total\": 1, \"passed\": 1," +
		" \"failed\": 0, \"duration_ms\": 1}\n  ],\n  \"results\": [\n " +
		"   {\"name\": \"ok\", \"filename\": \"a.tetra\", \"index\": 0," +
		" \"function_name\": \"__tetra_test_0_ok\", \"exit_code\": 0, " +
		("\"passed\": true, \"duration_ms\": 1}" +
			"\n  ]\n}"))), toon.DefaultEncoderOptions())
	if err != nil {
		t.Fatalf("json->toon: %v", err)
	}
	out, err := runValidator(t, string(raw))
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateTestReportAcceptsOptionalTargetIdentity(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 1,\n  \"failed\": 0,\n  \"ta" +
		"rget\": \"linux-x32\",\n  \"duration_ms\": 1,\n  \"files\": [" +
		"\n    {\"filename\": \"a.tetra\", \"total\": 1, \"passed\": 1," +
		" \"failed\": 0, \"duration_ms\": 1}\n  ],\n  \"results\": [\n " +
		"   {\"name\": \"runner\", \"filename\": \"a.tetra\", \"index\"" +
		": 0, \"function_name\": \"__tetra_test_0_runner\", \"exit_code" +
		"\": 0, \"passed\": true, \"duration_ms\": 1}\n  ]\n}")
	out, err := runValidator(t, report)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateTestReportRejectsNullArrays(t *testing.T) {
	report := `{"total":0,"passed":0,"failed":0,"duration_ms":0,"files":null,"results":null}`
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "files must be an array") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsUnknownFields(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 1,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 1,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 1, \"passed\": 1, \"failed\": 0, \"duration_ms\": 1}]," +
		"\n  \"results\": [{\"name\": \"ok\", \"filename\": \"a.tetra\"" +
		", \"index\": 0, \"function_name\": \"__tetra_test_0_ok\", \"ex" +
		"it_code\": 0, \"passed\": true, \"duration_ms\": 1}],\n  \"ext" +
		"ra\": true\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unknown field") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsCountMismatch(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 1,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 1,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 1, \"passed\": 1, \"failed\": 0, \"duration_ms\": 1}]," +
		"\n  \"results\": [{\"name\": \"bad\", \"filename\": \"a.tetra" +
		"\", \"index\": 0, \"function_name\": \"__tetra_test_0_bad\", " +
		"\"exit_code\": 1, \"passed\": false, \"duration_ms\": 1, \"err" +
		"or\": \"exit code 1\"}]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "report counts mismatch") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsPassedResultWithNonZeroExit(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 1,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 1,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 1, \"passed\": 1, \"failed\": 0, \"duration_ms\": 1}]," +
		"\n  \"results\": [{\"name\": \"impossible\", \"filename\": \"a" +
		".tetra\", \"index\": 0, \"function_name\": \"__tetra_test_0_im" +
		"possible\", \"exit_code\": 1, \"passed\": true, \"duration_ms" +
		"\": 1}]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "passed result has non-zero exit code") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsFailedResultWithoutFailureDetail(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 0,\n  \"failed\": 1,\n  \"du" +
		"ration_ms\": 1,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 1, \"passed\": 0, \"failed\": 1, \"duration_ms\": 1}]," +
		"\n  \"results\": [{\"name\": \"silent\", \"filename\": \"a.tet" +
		"ra\", \"index\": 0, \"function_name\": \"__tetra_test_0_silent" +
		"\", \"exit_code\": 0, \"passed\": false, \"duration_ms\": 1}]" +
		"\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"failed result must include a non-zero exit code or error",
	) {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsDuplicateResultNameInFile(t *testing.T) {
	report := ("{\n  \"total\": 2,\n  \"passed\": 2,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 2,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 2, \"passed\": 2, \"failed\": 0, \"duration_ms\": 2}]," +
		"\n  \"results\": [\n    {\"name\": \"math\", \"filename\": \"a" +
		".tetra\", \"index\": 0, \"function_name\": \"__tetra_test_0_ma" +
		"th\", \"exit_code\": 0, \"passed\": true, \"duration_ms\": 1}," +
		"\n    {\"name\": \"math\", \"filename\": \"a.tetra\", \"index" +
		"\": 1, \"function_name\": \"__tetra_test_1_math\", \"exit_code" +
		"\": 0, \"passed\": true, \"duration_ms\": 1}\n  ]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "duplicate test result") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsNegativeDurations(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 1,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": -1,\n  \"files\": [{\"filename\": \"a.tetra\", \"" +
		"total\": 1, \"passed\": 1, \"failed\": 0, \"duration_ms\": -1}" +
		"],\n  \"results\": [{\"name\": \"math\", \"filename\": \"a.tet" +
		"ra\", \"index\": 0, \"function_name\": \"__tetra_test_0_math\"" +
		", \"exit_code\": 0, \"passed\": true, \"duration_ms\": -1}]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "negative duration") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsDuplicateIndexInFile(t *testing.T) {
	report := ("{\n  \"total\": 2,\n  \"passed\": 2,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 2,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 2, \"passed\": 2, \"failed\": 0, \"duration_ms\": 2}]," +
		"\n  \"results\": [\n    {\"name\": \"a\", \"filename\": \"a.te" +
		"tra\", \"index\": 0, \"function_name\": \"__tetra_test_0_a\", " +
		"\"exit_code\": 0, \"passed\": true, \"duration_ms\": 1},\n    " +
		"{\"name\": \"b\", \"filename\": \"a.tetra\", \"index\": 0, \"f" +
		"unction_name\": \"__tetra_test_0_b\", \"exit_code\": 0, \"pass" +
		"ed\": true, \"duration_ms\": 1}\n  ]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "duplicate test index") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsMissingSyntheticFunction(t *testing.T) {
	report := ("{\n  \"total\": 1,\n  \"passed\": 1,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 1,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 1, \"passed\": 1, \"failed\": 0, \"duration_ms\": 1}]," +
		"\n  \"results\": [{\"name\": \"math\", \"filename\": \"a.tetra" +
		"\", \"index\": 0, \"exit_code\": 0, \"passed\": true, \"durati" +
		"on_ms\": 1}]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "missing function_name") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsNonSequentialIndex(t *testing.T) {
	report := ("{\n  \"total\": 2,\n  \"passed\": 2,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 2,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 2, \"passed\": 2, \"failed\": 0, \"duration_ms\": 2}]," +
		"\n  \"results\": [\n    {\"name\": \"a\", \"filename\": \"a.te" +
		"tra\", \"index\": 0, \"function_name\": \"__tetra_test_0_a\", " +
		"\"exit_code\": 0, \"passed\": true, \"duration_ms\": 1},\n    " +
		"{\"name\": \"b\", \"filename\": \"a.tetra\", \"index\": 2, \"f" +
		"unction_name\": \"__tetra_test_2_b\", \"exit_code\": 0, \"pass" +
		"ed\": true, \"duration_ms\": 1}\n  ]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "missing test index 1") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateTestReportRejectsUnsortedResultOrder(t *testing.T) {
	report := ("{\n  \"total\": 2,\n  \"passed\": 2,\n  \"failed\": 0,\n  \"du" +
		"ration_ms\": 2,\n  \"files\": [{\"filename\": \"a.tetra\", \"t" +
		"otal\": 2, \"passed\": 2, \"failed\": 0, \"duration_ms\": 2}]," +
		"\n  \"results\": [\n    {\"name\": \"b\", \"filename\": \"a.te" +
		"tra\", \"index\": 1, \"function_name\": \"__tetra_test_1_b\", " +
		"\"exit_code\": 0, \"passed\": true, \"duration_ms\": 1},\n    " +
		"{\"name\": \"a\", \"filename\": \"a.tetra\", \"index\": 0, \"f" +
		"unction_name\": \"__tetra_test_0_a\", \"exit_code\": 0, \"pass" +
		"ed\": true, \"duration_ms\": 1}\n  ]\n}")
	out, err := runValidator(t, report)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "sorted by filename then index") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func runValidator(t *testing.T, report string) ([]byte, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", "./tools/cmd/repo", "validate-test-report", "--report", path)
	cmd.Dir = "../../../.."
	return cmd.CombinedOutput()
}

func TestValidateTestReportRejectsEmptySelection(t *testing.T) {
	raw := []byte(`{"total":0,"passed":0,"failed":0,"duration_ms":0,"files":[],"results":[]}`)
	if err := validateTestReport(raw, nil); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty report: %v", err)
	}
}
