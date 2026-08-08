package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildCommandRAMContractFlagsWriteReports(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 4
    xs[1] = 5
    return xs[0] + xs[1]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := runCLI([]string{"build", "--target", "linux-x64", "--emit-ram-contract-report", "-o", outPath, srcPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(outPath + ".ram-contract.json"); err != nil {
		t.Fatalf("missing RAM contract report: %v", err)
	}
}

func TestBuildCommandFailIfHeapJSONDiagnostic(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "heap.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2048)
    xs[0] = 7
    return xs[0]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	diag := runCLIJSONDiagnostic(t, []string{"build", "--diagnostics=json", "--target", "linux-x64", "--fail-if-heap", "-o", outPath, srcPath}, 1)
	if diag.Code != "TETRA4100" || !strings.Contains(diag.Message, "RAM_CONTRACT_HEAP") {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestBuildRAMContractDiagnosticIsMachineReadable(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "copy.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(4)
    xs[0] = 7
    let copied: []u8 = xs.window(0, 2).copy()
    return copied[0]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	diag := runCLIJSONDiagnostic(t, []string{"build", "--diagnostics=json", "--target", "linux-x64", "--fail-if-copy", "-o", outPath, srcPath}, 1)
	if diag.Code != "TETRA4100" || diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
	assertDiagnosticStringDetail(t, diag.Details, "rule", "RAM_CONTRACT_COPY")
	assertDiagnosticStringDetail(t, diag.Details, "function", "main")
	assertDiagnosticStringDetail(t, diag.Details, "grade", "M0")
	if got := diagnosticStringDetail(t, diag.Details, "site_id"); got == "" {
		t.Fatalf("details.site_id is empty: %#v", diag.Details)
	}
	if got := diagnosticStringSliceDetail(t, diag.Details, "blockers"); len(got) == 0 || !strings.Contains(got[0], "copy") {
		t.Fatalf("details.blockers = %#v, want copy blocker", got)
	}
	if got := diagnosticStringSliceDetail(t, diag.Details, "proof_ids"); len(got) == 0 || !strings.HasPrefix(got[0], "proof:ram:") {
		t.Fatalf("details.proof_ids = %#v, want RAM proof id", got)
	}
}

func TestBuildCommandRAMContractFileRejectsMaxGradeJSONDiagnostic(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "heap.tetra")
	outPath := filepath.Join(dir, "app")
	contractPath := filepath.Join(dir, "ram-contract.json")
	src := `func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2048)
    xs[0] = 7
    return xs[0]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(contractPath, []byte(`{"schema_version":"tetra.ram-contract-file.v1","max_grade":"M0"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diag := runCLIJSONDiagnostic(t, []string{"build", "--diagnostics=json", "--target", "linux-x64", "--ram-contract", contractPath, "-o", outPath, srcPath}, 1)
	if diag.Code != "TETRA4100" || !strings.Contains(diag.Message, "RAM_CONTRACT_GRADE") {
		t.Fatalf("diagnostic = %#v", diag)
	}
	assertDiagnosticStringDetail(t, diag.Details, "rule", "RAM_CONTRACT_GRADE")
	assertDiagnosticStringDetail(t, diag.Details, "grade", "M4")
	assertDiagnosticStringDetail(t, diag.Details, "contract_max_grade", "M0")
}

func assertDiagnosticStringDetail(t *testing.T, details map[string]json.RawMessage, key string, want string) {
	t.Helper()
	if got := diagnosticStringDetail(t, details, key); got != want {
		t.Fatalf("details.%s = %q, want %q; details=%#v", key, got, want, details)
	}
}

func diagnosticStringDetail(t *testing.T, details map[string]json.RawMessage, key string) string {
	t.Helper()
	if details == nil {
		t.Fatalf("diagnostic details missing")
	}
	raw, ok := details[key]
	if !ok {
		t.Fatalf("diagnostic details missing %q: %#v", key, details)
	}
	var got string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("details.%s is not a string: %v; raw=%s", key, err, raw)
	}
	return got
}

func diagnosticStringSliceDetail(t *testing.T, details map[string]json.RawMessage, key string) []string {
	t.Helper()
	if details == nil {
		t.Fatalf("diagnostic details missing")
	}
	raw, ok := details[key]
	if !ok {
		t.Fatalf("diagnostic details missing %q: %#v", key, details)
	}
	var got []string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("details.%s is not a string array: %v; raw=%s", key, err, raw)
	}
	return got
}
