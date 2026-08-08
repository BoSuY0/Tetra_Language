package compiler_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler"
)

func TestBuildFailIfHeapRejectsHeapFallback(t *testing.T) {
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
	_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:       1,
		FailIfHeap: true,
	})
	if err == nil || !strings.Contains(err.Error(), "RAM_CONTRACT_HEAP") {
		t.Fatalf("BuildFileWithStatsOpt error = %v, want RAM_CONTRACT_HEAP", err)
	}
}

func TestBuildFailIfCopyRejectsRequiredCopy(t *testing.T) {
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
	_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:       1,
		FailIfCopy: true,
	})
	if err == nil || !strings.Contains(err.Error(), "RAM_CONTRACT_COPY") {
		t.Fatalf("BuildFileWithStatsOpt error = %v, want RAM_CONTRACT_COPY", err)
	}
}

func TestBuildFailIfUnboundedRejectsUnknownHeap(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "unbounded.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func allocate(n: Int) -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(n)
    return xs.len

func main() -> Int
uses alloc, mem:
    return allocate(3)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:            1,
		FailIfUnbounded: true,
	})
	if err == nil || !strings.Contains(err.Error(), "RAM_CONTRACT_UNBOUNDED") {
		t.Fatalf("BuildFileWithStatsOpt error = %v, want RAM_CONTRACT_UNBOUNDED", err)
	}
}

func TestBuildMemoryBudgetRejectsOverBudget(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "budget.tetra")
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
	_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:              1,
		MemoryBudgetBytes: 4,
	})
	if err == nil || !strings.Contains(err.Error(), "RAM_CONTRACT_BUDGET") {
		t.Fatalf("BuildFileWithStatsOpt error = %v, want RAM_CONTRACT_BUDGET", err)
	}
}

func TestBuildRAMContractFileMaxGradeRejectsHeap(t *testing.T) {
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
	_, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:            1,
		RAMContractFile: contractPath,
	})
	if err == nil || !strings.Contains(err.Error(), "RAM_CONTRACT_GRADE") {
		t.Fatalf("BuildFileWithStatsOpt error = %v, want RAM_CONTRACT_GRADE", err)
	}
}

func TestBuildEmitRAMContractReportWritesValidatedReports(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 7
    xs[1] = 8
    return xs[0] + xs[1]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:                  1,
		EmitRAMContractReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	for _, suffix := range []string{".ram-contract.json", ".memory-grade.json", ".proof-store-summary.json", ".validation-pipeline-coverage.json", ".heap-blockers.json", ".copy-blockers.json"} {
		if _, err := os.Stat(outPath + suffix); err != nil {
			t.Fatalf("missing RAM report %s: %v", outPath+suffix, err)
		}
	}
}

func TestObjectBuildPathEmitsPipelineCoverage(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "app.tobj")
	src := `func main() -> Int:
    return 42
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:                  1,
		Emit:                  compiler.EmitObject,
		EmitRAMContractReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt object: %v", err)
	}
	coverage := readPipelineCoverageForTest(t, outPath+".validation-pipeline-coverage.json")
	entry := requireSinglePipelineEntry(t, coverage)
	if entry.Entrypoint != "buildObjectFileWithStatsOpt" || entry.ArtifactPath != outPath || entry.Status != "validated_by_pipeline" || !hasString(entry.Validators, "ramcontract.ValidateReport") {
		t.Fatalf("pipeline entry = %+v", entry)
	}
}

func TestWASMBuildPathEmitsPipelineCoverage(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "app.wasm")
	src := `func main() -> Int:
    return 42
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "wasm32-wasi", compiler.BuildOptions{
		Jobs:                  1,
		EmitRAMContractReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt wasm: %v", err)
	}
	coverage := readPipelineCoverageForTest(t, outPath+".validation-pipeline-coverage.json")
	entry := requireSinglePipelineEntry(t, coverage)
	if entry.Entrypoint != "buildWASM32WASIWithStatsOpt" || entry.ArtifactPath != outPath || entry.Status != "validated_by_pipeline" || !hasString(entry.Validators, "ramcontract.ValidateReport") {
		t.Fatalf("pipeline entry = %+v", entry)
	}
}

func TestInterfaceOnlyHasFormalExemption(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "lib.tetra")
	outPath := filepath.Join(dir, "iface")
	src := `func add(a: Int, b: Int) -> Int:
    return a + b
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:                  1,
		InterfaceOnly:         true,
		EmitRAMContractReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt interface-only: %v", err)
	}
	if _, err := os.Stat(outPath); err == nil {
		t.Fatalf("interface-only unexpectedly wrote artifact %s", outPath)
	}
	coverage := readPipelineCoverageForTest(t, outPath+".validation-pipeline-coverage.json")
	entry := requireSinglePipelineEntry(t, coverage)
	if entry.Entrypoint != "InterfaceOnly" || entry.ArtifactPath != "" || entry.Status != "formal_exemption_with_reason" || entry.Exemption == "" {
		t.Fatalf("pipeline entry = %+v", entry)
	}
}

func TestExplainPathCannotBypassRAMValidation(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "app")
	src := `func main() -> Int:
    return 42
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:    1,
		Explain: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt explain: %v", err)
	}
	coverage := readPipelineCoverageForTest(t, outPath+".validation-pipeline-coverage.json")
	entry := requireSinglePipelineEntry(t, coverage)
	for _, want := range []string{"plir.VerifyProgram", "allocplan.VerifyPlan", "validation.ValidateAllocationLowering", "validation.CheckBoundsProofsWithPLIR", "ramcontract.ValidateReport"} {
		if !hasString(entry.Validators, want) {
			t.Fatalf("pipeline validators = %+v, missing %s", entry.Validators, want)
		}
	}
}

type pipelineCoverageForTest struct {
	Entries []pipelineEntryForTest `json:"entries"`
}

type pipelineEntryForTest struct {
	Entrypoint   string   `json:"entrypoint"`
	ArtifactPath string   `json:"artifact_path"`
	Status       string   `json:"status"`
	Validators   []string `json:"validators"`
	Exemption    string   `json:"exemption"`
}

func readPipelineCoverageForTest(t *testing.T, path string) pipelineCoverageForTest {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pipeline coverage %s: %v", path, err)
	}
	var coverage pipelineCoverageForTest
	if err := json.Unmarshal(raw, &coverage); err != nil {
		t.Fatalf("decode pipeline coverage %s: %v\n%s", path, err, raw)
	}
	return coverage
}

func requireSinglePipelineEntry(t *testing.T, coverage pipelineCoverageForTest) pipelineEntryForTest {
	t.Helper()
	if len(coverage.Entries) != 1 {
		t.Fatalf("pipeline entries = %+v, want one", coverage.Entries)
	}
	return coverage.Entries[0]
}

func hasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
