package driver

import (
	"strings"
	"testing"
)

func TestPerformanceReportCoversP20BenchmarkBlockers(t *testing.T) {
	t.Parallel()
	report := buildPerformanceReport("linux-x64")
	if report.SchemaVersion != 3 || report.MatrixScope != "p20.0_benchmark_matrix" {
		t.Fatalf(
			"performance report schema/scope = %d/%q, want P20.1 schema over P20.0 matrix",
			report.SchemaVersion,
			report.MatrixScope,
		)
	}
	if report.MatrixReport != ("reports/benchmark-matrix-hardening-v1/benchmarks/p20-matrix-" +
		"hardening-report.json") {
		t.Fatalf("matrix report path = %q", report.MatrixReport)
	}
	gotReasons := map[string]performanceBlockerRow{}
	for _, blocker := range report.Blockers {
		gotReasons[blocker.Code] = blocker
		if blocker.Message == "" || blocker.Evidence == "" || blocker.NextStep == "" ||
			blocker.CostClass == "" {
			t.Fatalf("incomplete blocker row: %+v", blocker)
		}
	}
	for code, want := range map[string]struct {
		message   string
		costClass string
	}{
		"bounds.missing_dominance": {
			message:   "left bounds check: missing dominance",
			costClass: "dynamic_check_required",
		},
		"allocation.return_escape": {
			message:   "heap allocation: escapes through return",
			costClass: "conservative_fallback",
		},
		"allocation.unknown_call": {
			message:   "heap allocation: unknown call",
			costClass: "conservative_fallback",
		},
		"allocation.local_call_heap_fallback": {
			message:   "heap allocation: local call boundary heap fallback",
			costClass: "conservative_fallback",
		},
		"vector.no_noalias_proof": {
			message:   "not vectorized: no noalias proof",
			costClass: "dynamic_check_required",
		},
		"inline.code_size_budget": {
			message:   "not inlined: code-size budget",
			costClass: "instrumentation_only",
		},
		"register_spill.live_range_pressure": {
			message:   "register spill: live range pressure",
			costClass: "instrumentation_only",
		},
		"stack_fallback.unsupported_aggregate_return": {
			message:   "stack fallback: unsupported aggregate return",
			costClass: "conservative_fallback",
		},
		"actor_copy.borrowed_data_boundary": {
			message:   "actor copy: borrowed data crosses boundary",
			costClass: "conservative_fallback",
		},
	} {
		row, ok := gotReasons[code]
		if !ok {
			t.Fatalf("performance report missing P20.1 blocker code %q: %+v", code, report.Blockers)
		}
		if row.Message != want.message || row.CostClass != want.costClass {
			t.Fatalf(
				"blocker %s = %+v, want message=%q cost_class=%q",
				code,
				row,
				want.message,
				want.costClass,
			)
		}
	}
	gotBenchmarks := map[string]performanceBenchmarkExplanation{}
	for _, row := range report.Benchmarks {
		gotBenchmarks[row.Benchmark] = row
		if row.Category == "" || row.Explanation == "" || row.NextStep == "" {
			t.Fatalf("incomplete benchmark explanation row: %+v", row)
		}
		if row.MatrixScope != report.MatrixScope || row.MatrixReport != report.MatrixReport {
			t.Fatalf(
				"benchmark row %s matrix linkage = %q/%q",
				row.Benchmark,
				row.MatrixScope,
				row.MatrixReport,
			)
		}
		if len(row.ReasonCodes) == 0 {
			t.Fatalf("benchmark row %s missing reason codes", row.Benchmark)
		}
		for _, code := range row.ReasonCodes {
			if _, ok := gotReasons[code]; !ok {
				t.Fatalf("benchmark row %s cites unknown reason code %q", row.Benchmark, code)
			}
		}
	}
	for _, want := range []string{
		"integer_loops_tetra",
		"slice_sum_tetra",
		"bounds_check_loops_tetra",
		"function_calls_tetra",
		"recursion_tetra",
		"matrix_multiply_tetra",
		"hash_table_tetra",
		"allocation_tetra",
		"region_island_allocation_tetra",
		"json_parse_stringify_tetra",
		"http_plaintext_json_tetra",
		"postgresql_single_multiple_update_tetra",
		"actor_ping_pong_tetra",
		"parallel_map_reduce_tetra",
		"startup_time_tetra",
		"binary_size_tetra",
		"compile_time_tetra",
	} {
		if _, ok := gotBenchmarks[want]; !ok {
			t.Fatalf("performance report missing P20.0 benchmark explanation %q", want)
		}
	}
	if err := ValidatePerformanceBlockerReport(report); err != nil {
		t.Fatalf("ValidatePerformanceBlockerReport: %v", err)
	}
	hash := gotBenchmarks["hash_table_tetra"]
	if !containsReasonCode(hash.ReasonCodes, "allocation.local_call_heap_fallback") ||
		containsReasonCode(hash.ReasonCodes, "allocation.unknown_call") {
		t.Fatalf(
			("hash_table_tetra reason codes = %+v, want local call heap " +
				"fallback without unknown-call blocker"),
			hash.ReasonCodes,
		)
	}
}

func TestValidatePerformanceBlockerReportRejectsWeakP20Evidence(t *testing.T) {
	t.Parallel()
	report := buildPerformanceReport("linux-x64")
	report.Blockers = report.Blockers[:len(report.Blockers)-1]
	err := ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "actor_copy.borrowed_data_boundary") {
		t.Fatalf("accepted report missing actor-copy blocker: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Benchmarks = report.Benchmarks[:len(report.Benchmarks)-1]
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "compile_time_tetra") {
		t.Fatalf("accepted report missing compile-time benchmark explanation: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Benchmarks[0].ReasonCodes = []string{"unknown.reason"}
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "unknown reason code") {
		t.Fatalf("accepted unknown benchmark reason code: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Benchmarks[0].Explanation = "TODO"
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("accepted placeholder explanation: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Claims = []string{"This proves C++/Rust parity and measured speed superiority."}
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "C++/Rust parity") {
		t.Fatalf("accepted fake performance claim: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Blockers[0].CostClass = "mystery_cost"
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "unknown cost_class") {
		t.Fatalf("accepted unknown cost class: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Claims = append(
		report.Claims,
		"dynamic_check_required rows prove zero-cost bounds_check_eliminated",
	)
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "dynamic_check_required") {
		t.Fatalf("accepted fake dynamic zero-cost claim: %v", err)
	}

	report = buildPerformanceReport("linux-x64")
	report.Claims = append(report.Claims, "unsafe_unknown is optimized as trusted storage")
	err = ValidatePerformanceBlockerReport(report)
	if err == nil || !strings.Contains(err.Error(), "unsafe_unknown") {
		t.Fatalf("accepted trusted unsafe_unknown claim: %v", err)
	}
}

func containsReasonCode(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
