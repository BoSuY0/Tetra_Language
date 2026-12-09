package driver_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/tests/testkit"
)

func TestBuildExplainReportsTruthProofAndAllocationArtifacts(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
repr(C) struct Header:
    tag: c_int
    code: c_int

struct Packet:
    tag: Int
    code: Int

func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    for x in xs:
        total = total + x
    return total

func get(xs: []i32, i: Int) -> Int
uses mem:
    return xs[i]

func scratch() -> Int
uses alloc, mem:
    var buf: []u8 = make_u8(4)
    buf[0] = 7
    return 0

func returned_heap() -> []u8
uses alloc, mem:
    var out: []u8 = make_u8(4)
    return out

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs) + get(xs, 0)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
		Jobs:                1,
		Explain:             true,
		EmitPLIR:            true,
		EmitProof:           true,
		EmitBoundsReport:    true,
		EmitAllocReport:     true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	for _, suffix := range []string{
		".plir.txt",
		".plir.json",
		".proof.json",
		".bounds.json",
		".alloc.json",
		".alloc.txt",
		".explain.txt",
		".backend.json",
		".layout.json",
		".perf.json",
	} {
		if _, err := os.Stat(outPath + suffix); err != nil {
			t.Fatalf("missing report %s: %v", outPath+suffix, err)
		}
	}
	var bounds struct {
		Totals struct {
			Removed int `json:"removed"`
			Left    int `json:"left"`
		} `json:"totals"`
	}
	raw, err := os.ReadFile(outPath + ".bounds.json")
	if err != nil {
		t.Fatalf("read bounds report: %v", err)
	}
	if err := json.Unmarshal(raw, &bounds); err != nil {
		t.Fatalf("parse bounds report: %v", err)
	}
	if bounds.Totals.Removed == 0 || bounds.Totals.Left == 0 {
		t.Fatalf("bounds totals = %+v, want removed and left checks", bounds.Totals)
	}
	var alloc struct {
		Totals struct {
			Heap  int `json:"heap"`
			Stack int `json:"stack"`
		} `json:"totals"`
	}
	raw, err = os.ReadFile(outPath + ".alloc.json")
	if err != nil {
		t.Fatalf("read alloc report: %v", err)
	}
	if err := json.Unmarshal(raw, &alloc); err != nil {
		t.Fatalf("parse alloc report: %v", err)
	}
	if alloc.Totals.Heap == 0 || alloc.Totals.Stack == 0 {
		t.Fatalf(
			"alloc totals = %+v, want conservative heap and planned stack allocations",
			alloc.Totals,
		)
	}
	if !strings.Contains(string(raw), "fixed_small_read_only_local_call_no_escape") {
		t.Fatalf("alloc report missing call-aware stack evidence:\n%s", raw)
	}
	raw, err = os.ReadFile(outPath + ".perf.json")
	if err != nil {
		t.Fatalf("read perf report: %v", err)
	}
	perfText := string(raw)
	for _, want := range []string{
		"p20.0_benchmark_matrix",
		"reports/benchmark-matrix-hardening-v1/benchmarks/p20-matrix-hardening-report.json",
		"left bounds check: missing dominance",
		"heap allocation: escapes through return",
		"not vectorized: no noalias proof",
		"not inlined: code-size budget",
		"register spill: live range pressure",
		"stack fallback: unsupported aggregate return",
		"actor copy: borrowed data crosses boundary",
		"compile_time_tetra",
	} {
		if !strings.Contains(perfText, want) {
			t.Fatalf("perf report missing %q:\n%s", want, perfText)
		}
	}

	raw, err = os.ReadFile(outPath + ".layout.json")
	if err != nil {
		t.Fatalf("read layout report: %v", err)
	}
	layoutText := string(raw)
	for _, want := range []string{
		`"schema_version": 2`,
		`"policy": "p21.0_default_layout_freedom_v1"`,
		`"decisions"`,
		`"compiler_owned_default"`,
		`"field_reordering"`,
		`"repr(C) locks layout"`,
		`"public ABI/exported FFI requires explicit repr(C)"`,
	} {
		if !strings.Contains(layoutText, want) {
			t.Fatalf("layout report missing %q:\n%s", want, layoutText)
		}
	}
}

func TestBuildCompilerPhaseProfileRecordsP7PhaseRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    xs[0] = 10
    xs[1] = 11
    xs[2] = 12
    xs[3] = 9
    return xs[0] + xs[1] + xs[2] + xs[3]
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{
			Jobs:                    2,
			Explain:                 true,
			EmitCompilerPhaseReport: true,
		},
	)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	profilePath := outPath + ".compiler-profile.json"
	if stats.CompilerPhaseProfilePath != profilePath {
		t.Fatalf(
			"CompilerPhaseProfilePath = %q, want %q",
			stats.CompilerPhaseProfilePath,
			profilePath,
		)
	}
	raw, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("read compiler phase profile: %v", err)
	}
	var profile struct {
		Schema          string `json:"schema"`
		Target          string `json:"target"`
		ReportMode      string `json:"report_mode"`
		RequestedJobs   int    `json:"requested_jobs"`
		WorkerCount     int    `json:"worker_count"`
		WorkerReason    string `json:"worker_reason"`
		RSSPeakBytes    uint64 `json:"rss_peak_bytes"`
		GoHeapPeakBytes uint64 `json:"go_heap_peak_alloc_bytes"`
		Phases          []struct {
			Name             string `json:"name"`
			UnixNano         int64  `json:"unix_nano"`
			GoHeapAllocBytes uint64 `json:"go_heap_alloc_bytes"`
			RSSCurrentBytes  uint64 `json:"rss_current_bytes"`
			ModuleCount      int    `json:"module_count"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse compiler phase profile: %v\n%s", err, raw)
	}
	if profile.Schema != "tetra.compiler.phase-profile.v1" ||
		profile.Target != "linux-x64" ||
		profile.ReportMode != "explain" ||
		profile.RequestedJobs != 2 ||
		profile.WorkerCount <= 0 ||
		profile.WorkerReason == "" ||
		profile.RSSPeakBytes == 0 ||
		profile.GoHeapPeakBytes == 0 {
		t.Fatalf("unexpected compiler phase profile header: %+v", profile)
	}
	seen := map[string]bool{}
	for _, phase := range profile.Phases {
		seen[phase.Name] = true
		if phase.UnixNano == 0 ||
			phase.GoHeapAllocBytes == 0 ||
			phase.RSSCurrentBytes == 0 ||
			phase.ModuleCount == 0 {
			t.Fatalf("phase missing P7 memory/count fields: %+v", phase)
		}
	}
	for _, phase := range []string{
		"source_loading_parsing",
		"semantic_analysis",
		"plir_construction",
		"allocation_planning",
		"ir_lowering",
		"module_codegen",
		"object_retention_link",
		"report_generation",
		"final_cleanup",
	} {
		if !seen[phase] {
			t.Fatalf("compiler phase profile missing phase %q: %s", phase, raw)
		}
	}
}

func TestP7CompilerPhaseProfileDropsObjectReferencesBeforeReports(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func helper(x: Int) -> Int:
    return x + 1

func main() -> Int:
    return helper(41)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Explain:                 true,
		EmitCompilerPhaseReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	raw, err := os.ReadFile(outPath + ".compiler-profile.json")
	if err != nil {
		t.Fatalf("read compiler phase profile: %v", err)
	}
	var profile struct {
		Phases []struct {
			Name        string `json:"name"`
			ObjectCount int    `json:"object_count"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse compiler phase profile: %v\n%s", err, raw)
	}
	phaseObjects := map[string]int{}
	for _, phase := range profile.Phases {
		phaseObjects[phase.Name] = phase.ObjectCount
	}
	if got := phaseObjects["object_retention_link"]; got <= 0 {
		t.Fatalf(
			"object_retention_link object_count = %d, want retained objects before link release",
			got,
		)
	}
	for _, phase := range []string{"report_generation", "final_cleanup"} {
		if got := phaseObjects[phase]; got != 0 {
			t.Fatalf(
				"%s object_count = %d, want 0 after link releases object references",
				phase,
				got,
			)
		}
	}
}

func TestP7CompilerPhaseProfileReleasesTransientIRBeforeModuleCodegen(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func helper(x: Int) -> Int:
    return x + 1

func main() -> Int:
    return helper(41)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		MemoryRuntimePolicy:     compiler.MemoryRuntimeLegacy,
		Explain:                 true,
		EmitCompilerPhaseReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	raw, err := os.ReadFile(outPath + ".compiler-profile.json")
	if err != nil {
		t.Fatalf("read compiler phase profile: %v", err)
	}
	var profile struct {
		Phases []struct {
			Name                        string `json:"name"`
			TransientIRFunctionCount    int    `json:"transient_ir_function_count"`
			AllocationPlanFunctionCount int    `json:"allocation_plan_function_count"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse compiler phase profile: %v\n%s", err, raw)
	}
	byPhase := map[string]struct {
		TransientIRFunctionCount    int
		AllocationPlanFunctionCount int
	}{}
	for _, phase := range profile.Phases {
		byPhase[phase.Name] = struct {
			TransientIRFunctionCount    int
			AllocationPlanFunctionCount int
		}{
			TransientIRFunctionCount:    phase.TransientIRFunctionCount,
			AllocationPlanFunctionCount: phase.AllocationPlanFunctionCount,
		}
	}
	if got := byPhase["plir_construction"].TransientIRFunctionCount; got <= 0 {
		t.Fatalf(
			"plir_construction transient_ir_function_count = %d, want retained PLIR functions",
			got,
		)
	}
	if got := byPhase["allocation_planning"].AllocationPlanFunctionCount; got <= 0 {
		t.Fatalf(
			("allocation_planning allocation_plan_function_count = %d, want " +
				"retained allocation plan functions\n%s"),
			got,
			raw,
		)
	}
	if got := byPhase["ir_lowering"].TransientIRFunctionCount; got <= 0 {
		t.Fatalf(
			"ir_lowering transient_ir_function_count = %d, want retained lowering summary functions",
			got,
		)
	}
	for _, phase := range []string{
		"module_codegen",
		"object_retention_link",
		"report_generation",
		"final_cleanup",
	} {
		counts, ok := byPhase[phase]
		if !ok {
			t.Fatalf("missing phase %q in compiler profile: %s", phase, raw)
		}
		if counts.TransientIRFunctionCount != 0 ||
			counts.AllocationPlanFunctionCount != 0 {
			t.Fatalf(
				"%s transient counts = %+v, want no retained transient IR/allocation plan after module codegen",
				phase,
				counts,
			)
		}
	}
}

func TestP7CompilerPhaseProfileReleasesSemanticStateAtFinalCleanup(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func helper(x: Int) -> Int:
    return x + 1

func main() -> Int:
    return helper(41)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Explain:                 true,
		EmitCompilerPhaseReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	raw, err := os.ReadFile(outPath + ".compiler-profile.json")
	if err != nil {
		t.Fatalf("read compiler phase profile: %v", err)
	}
	var profile struct {
		Phases []struct {
			Name                 string `json:"name"`
			SourceFileCount      int    `json:"source_file_count"`
			CheckedFunctionCount int    `json:"checked_function_count"`
			CheckedTypeCount     int    `json:"checked_type_count"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse compiler phase profile: %v\n%s", err, raw)
	}
	byPhase := map[string]struct {
		SourceFileCount      int
		CheckedFunctionCount int
		CheckedTypeCount     int
	}{}
	for _, phase := range profile.Phases {
		byPhase[phase.Name] = struct {
			SourceFileCount      int
			CheckedFunctionCount int
			CheckedTypeCount     int
		}{
			SourceFileCount:      phase.SourceFileCount,
			CheckedFunctionCount: phase.CheckedFunctionCount,
			CheckedTypeCount:     phase.CheckedTypeCount,
		}
	}
	semanticCounts, ok := byPhase["semantic_analysis"]
	if !ok {
		t.Fatalf("missing semantic_analysis phase in compiler profile: %s", raw)
	}
	if semanticCounts.SourceFileCount <= 0 ||
		semanticCounts.CheckedFunctionCount <= 0 ||
		semanticCounts.CheckedTypeCount <= 0 {
		t.Fatalf(
			"semantic_analysis retained counts = %+v, want source and checked graph counts",
			semanticCounts,
		)
	}
	reportCounts, ok := byPhase["report_generation"]
	if !ok {
		t.Fatalf("missing report_generation phase in compiler profile: %s", raw)
	}
	if reportCounts.CheckedFunctionCount <= 0 || reportCounts.CheckedTypeCount <= 0 {
		t.Fatalf(
			"report_generation retained counts = %+v, want checked graph retained for reports",
			reportCounts,
		)
	}
	finalCounts, ok := byPhase["final_cleanup"]
	if !ok {
		t.Fatalf("missing final_cleanup phase in compiler profile: %s", raw)
	}
	if finalCounts.SourceFileCount != 0 ||
		finalCounts.CheckedFunctionCount != 0 ||
		finalCounts.CheckedTypeCount != 0 {
		t.Fatalf(
			"final_cleanup retained counts = %+v, want released source and checked graph state",
			finalCounts,
		)
	}
}

func TestBuildMemoryReportMarksSliceViewDynamicBoundsChecks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = make_u8(4)
    var words: []u16 = make_u16(4)
    var nums: []i32 = make_i32(4)
    let b: []u8 = bytes.window(1, 2)
    let w: []u16 = words.prefix(2)
    let n: []i32 = nums.suffix(1)
    let text: String = "abcdef".window(1, 3)
    return b.len + w.len + n.len + text.len
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		EmitMemoryReport: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	raw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatalf("read memory report: %v", err)
	}
	if err := memoryfacts.ValidateReportJSON(raw); err != nil {
		t.Fatalf("ValidateReportJSON: %v\n%s", err, raw)
	}
	var report memoryfacts.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("parse memory report: %v", err)
	}
	var retained int
	for _, row := range report.Rows {
		if row.Claim != "bounds_check_retained_dynamic" {
			continue
		}
		retained++
		if row.ParentFactID == "" ||
			row.CostClass != memoryfacts.CostDynamicCheckRequired ||
			!row.NormalBuildCheck ||
			row.ValidatorName != "safe_view_bounds_validator" ||
			row.ValidatorStatus != memoryfacts.ValidatorPass ||
			!strings.Contains(row.Reason, "elem_width:") ||
			!strings.Contains(row.Reason, "elem_shift:") {
			t.Fatalf("safe view retained-bounds row = %+v", row)
		}
	}
	if retained < 4 {
		t.Fatalf(
			"bounds_check_retained_dynamic rows = %d, want at least 4:\n%+v",
			retained,
			report.Rows,
		)
	}
}

func TestBuildMemoryReportValidatesExplicitIslandHelperLowering(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func make_buf(isl: island, n: Int) -> borrow []bool
uses alloc, islands, mem:
    var buf: []bool = core.island_make_bool(isl, n)
    return buf

func main() -> Int
uses alloc, islands, mem:
    var result: Int = 0
    island(64) as isl:
        var out: []bool = make_buf(isl, 4)
        out[0] = true
        if out[0]:
            result = 7
    return result
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	prog, err := compiler.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if _, err := compiler.BuildPLIR(checked); err != nil {
		t.Fatalf("BuildPLIR: %v", err)
	}
	_, err = compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:             1,
		EmitMemoryReport: true,
		EmitAllocReport:  true,
	})
	if err != nil {
		t.Fatalf("closed Auto Island build: %v", err)
	}
	raw, err := os.ReadFile(outPath + ".memory.json")
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	if header.SchemaVersion != "tetra.memory-report.v2" {
		t.Fatalf("Island report schema=%q, want tetra.memory-report.v2", header.SchemaVersion)
	}
	if !decodeMemoryReportTestProjection(t, raw).hasPLIRSourceFact {
		t.Fatal("Island report has no checked PLIR source fact")
	}
	if raw, err := os.ReadFile(outPath + ".alloc.json"); err != nil || !json.Valid(raw) {
		t.Fatalf("Island allocation report is missing or invalid JSON: %v", err)
	}
	testkit.RequireIslandNativeReleaseV2(t, outPath, 7, "")
}

func TestBuildExplainReportsMachineScalarBackendPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func add(a: Int, b: Int) -> Int:
    return a + b

func main() -> Int:
    return add(40, 2)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:    1,
		Explain: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	raw, err := os.ReadFile(outPath + ".backend.json")
	if err != nil {
		t.Fatalf("read backend report: %v", err)
	}
	if !strings.Contains(string(raw), "machine-ir-linear-scan") {
		t.Fatalf("backend report missing machine scalar path:\n%s", raw)
	}
	cmd := exec.Command(outPath)
	runOut, runErr := cmd.CombinedOutput()
	if string(runOut) != "" {
		t.Fatalf("runtime stdout mismatch: %q", runOut)
	}
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("runtime exit = %v, want exit status 42", runErr)
	}
	if exitErr.ExitCode() != 42 {
		t.Fatalf("runtime exit code = %d, want 42", exitErr.ExitCode())
	}
}

func TestBuildExplainReportsMachineLoopBackendPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func sum_n(n: Int) -> Int:
    var i = 0
    var total = 0
    while i < n:
        total = total + i
        i = i + 1
    return total

func main() -> Int:
    return sum_n(10)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:    1,
		Explain: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	raw, err := os.ReadFile(outPath + ".backend.json")
	if err != nil {
		t.Fatalf("read backend report: %v", err)
	}
	for _, want := range []string{
		"machine-ir-linear-scan",
		`"liveness"`,
		`"allocation"`,
		`"spills": {}`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("backend report missing %s:\n%s", want, raw)
		}
	}
	cmd := exec.Command(outPath)
	runOut, runErr := cmd.CombinedOutput()
	if string(runOut) != "" {
		t.Fatalf("runtime stdout mismatch: %q", runOut)
	}
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("runtime exit = %v, want exit status 45", runErr)
	}
	if exitErr.ExitCode() != 45 {
		t.Fatalf("runtime exit code = %d, want 45", exitErr.ExitCode())
	}
}

func TestBuildExplainReportsMachineSliceSumBackendPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(3)
    xs[0] = 1
    xs[1] = 2
    xs[2] = 3
    return sum(xs)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
		Jobs:                1,
		Explain:             true,
		EmitBoundsReport:    true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	backendRaw, err := os.ReadFile(outPath + ".backend.json")
	if err != nil {
		t.Fatalf("read backend report: %v", err)
	}
	for _, want := range []string{
		"machine-ir-linear-scan",
		"index_load",
		"proof:while:",
		`"liveness"`,
		`"allocation"`,
		`"spills": {}`,
	} {
		if !strings.Contains(string(backendRaw), want) {
			t.Fatalf("backend report missing %s:\n%s", want, backendRaw)
		}
	}
	boundsRaw, err := os.ReadFile(outPath + ".bounds.json")
	if err != nil {
		t.Fatalf("read bounds report: %v", err)
	}
	if !strings.Contains(string(boundsRaw), `"reason": "removed_by_while_range"`) {
		t.Fatalf("bounds report missing removed while range reason:\n%s", boundsRaw)
	}
	cmd := exec.Command(outPath)
	runOut, runErr := cmd.CombinedOutput()
	if string(runOut) != "" {
		t.Fatalf("runtime stdout mismatch: %q", runOut)
	}
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("runtime exit = %v, want exit status 6", runErr)
	}
	if exitErr.ExitCode() != 6 {
		t.Fatalf("runtime exit code = %d, want 6", exitErr.ExitCode())
	}
}

func TestBuildExplainReportsMachineCallBackendPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	outPath := filepath.Join(dir, "app")
	src := `
func inc(x: Int) -> Int:
    return x + 1

func main() -> Int:
    return inc(inc(40))
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", compiler.BuildOptions{
		Jobs:    1,
		Explain: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}

	raw, err := os.ReadFile(outPath + ".backend.json")
	if err != nil {
		t.Fatalf("read backend report: %v", err)
	}
	for _, want := range []string{
		"machine-ir-linear-scan",
		"symbol:inc",
		`"call_clobbers": "validated"`,
		`"liveness"`,
		`"allocation"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("backend report missing %s:\n%s", want, raw)
		}
	}
	cmd := exec.Command(outPath)
	runOut, runErr := cmd.CombinedOutput()
	if string(runOut) != "" {
		t.Fatalf("runtime stdout mismatch: %q", runOut)
	}
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("runtime exit = %v, want exit status 42", runErr)
	}
	if exitErr.ExitCode() != 42 {
		t.Fatalf("runtime exit code = %d, want 42", exitErr.ExitCode())
	}
}

func TestBackendReportRequiresExplain(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "app.tetra")
	plainOutPath := filepath.Join(dir, "plain")
	explainOutPath := filepath.Join(dir, "explain")
	src := `
func add(a: Int, b: Int) -> Int:
    return a + b

func get(xs: []i32, i: Int) -> Int
uses mem:
    return xs[i]

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 40
    return add(get(xs, 0), 2)
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		plainOutPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("plain BuildFileWithStatsOpt: %v", err)
	}
	if _, err := os.Stat(plainOutPath + ".backend.json"); !os.IsNotExist(err) {
		t.Fatalf(
			"plain build backend report stat = %v, want no backend report without --explain",
			err,
		)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		explainOutPath,
		"linux-x64",
		compiler.BuildOptions{

			Jobs: 1,

			Explain: true,
		},
	); err != nil {
		t.Fatalf("explain BuildFileWithStatsOpt: %v", err)
	}
	raw, err := os.ReadFile(explainOutPath + ".backend.json")
	if err != nil {
		t.Fatalf("read backend report: %v", err)
	}
	for _, want := range []string{
		`"backend_path": "register"`,
		`"function": "add"`,
		`"function": "get"`,
		`"reason": "machine_ir_linear_scan"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("backend selection report missing %s:\n%s", want, raw)
		}
	}
	cmd := exec.Command(explainOutPath)
	runOut, runErr := cmd.CombinedOutput()
	if string(runOut) != "" {
		t.Fatalf("runtime stdout mismatch: %q", runOut)
	}
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("runtime exit = %v, want exit status 42", runErr)
	}
	if exitErr.ExitCode() != 42 {
		t.Fatalf("runtime exit code = %d, want 42", exitErr.ExitCode())
	}
}
