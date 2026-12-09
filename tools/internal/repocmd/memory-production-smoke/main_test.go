package command

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/validators/memoryprod"
)

func TestBuildReportProducesValidMemoryProductionEvidence(t *testing.T) {
	report := buildReport(
		"tools/internal/repocmd/memory-production-smoke",
		[]memoryprod.ProcessReport{
			{
				Name:     "tetra build",
				Kind:     "build",
				Path:     "/tmp/tetra",
				Ran:      true,
				Pass:     true,
				ExitCode: intPtr(0),
			},
			{
				Name:     "memory smoke app",
				Kind:     "app",
				Path:     "/tmp/memory-smoke",
				Ran:      true,
				Pass:     true,
				ExitCode: intPtr(0),
			},
			{
				Name:     "memory stress",
				Kind:     "stress",
				Path:     "/tmp/memory-stress",
				Ran:      true,
				Pass:     true,
				ExitCode: intPtr(0),
			},
			{
				Name:     "memory fuzz",
				Kind:     "stress",
				Path:     "/tmp/memory-fuzz",
				Ran:      true,
				Pass:     true,
				ExitCode: intPtr(0),
			},
			{
				Name: "actornet close-without-cancel leak coverage",
				Kind: "stress",
				Path: ("go test -buildvcs=false ./cli/internal/actornet -run " +
					"TestBrokerCloseWithoutCancelStopsServeWatcher -count=1"),
				Ran:      true,
				Pass:     true,
				ExitCode: intPtr(0),
			},
			{
				Name: "compiler resource finalization diagnostics",
				Kind: "stress",
				Path: ("go test -buildvcs=false ./compiler/tests/runtime -run " +
					"^(TestTaskHandleFinalization|TestTaskGroupFinalization|TestIslandFinaliz" +
					"ation) -count=1"),
				Ran:      true,
				Pass:     true,
				ExitCode: intPtr(0),
			},
		},
		requiredPassingBenchmarks(),
		requiredPassingCases(),
	)
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := memoryprod.ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestSmokeRunnerWriteReportStreamsValidatedReport(t *testing.T) {
	exit0 := 0
	reportPath := filepath.Join(t.TempDir(), "memory-production-linux-x64.json")
	r := &smokeRunner{
		opt: smokeOptions{
			ReportPath: reportPath,
			GitHead:    "0123456789abcdef0123456789abcdef01234567",
		},
		processes: []memoryprod.ProcessReport{
			{
				Name:     "tetra build",
				Kind:     "build",
				Path:     "go build ./cli/cmd/tetra",
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
			{
				Name:     "memory smoke app",
				Kind:     "app",
				Path:     "examples/core_memory_smoke",
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
			{
				Name:     "memory stress",
				Kind:     "stress",
				Path:     "tools/internal/repocmd/memory-production-smoke",
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
			{
				Name: "actornet close-without-cancel leak coverage",
				Kind: "stress",
				Path: ("go test -buildvcs=false ./cli/internal/actornet -run " +
					"TestBrokerCloseWithoutCancelStopsServeWatcher -count=1"),
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
			{
				Name: "compiler resource finalization diagnostics",
				Kind: "stress",
				Path: ("go test -buildvcs=false ./compiler/tests/runtime -run " +
					"^(TestTaskHandleFinalization|TestTaskGroupFinalization|TestIslandFinaliz" +
					"ation) -count=1"),
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
		},
		benchmarks: requiredPassingBenchmarks(),
		cases:      requiredPassingCases(),
	}
	if err := r.writeReport(); err != nil {
		t.Fatalf("writeReport: %v", err)
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("written report should end with newline")
	}
	if err := memoryprod.ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed for streamed report: %v\n%s", err, raw)
	}
}

func TestWriteMemoryProductionJSONFileKeepsIndentedJSONFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	value := struct {
		Schema string   `json:"schema"`
		Rows   []string `json:"rows"`
	}{
		Schema: "tetra.test.schema.v1",
		Rows:   []string{"one", "two"},
	}
	if err := writeMemoryProductionJSONFile(path, value); err != nil {
		t.Fatalf("writeMemoryProductionJSONFile: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written json: %v", err)
	}
	want := ("{\n  \"schema\": \"tetra.test.schema.v1\",\n  \"rows\": [\n   " +
		" \"one\",\n    \"two\"\n  ]\n}\n")
	if string(raw) != want {
		t.Fatalf("written JSON = %q, want %q", raw, want)
	}
}

func TestWriteRAMMeasurementReportCapturesMemStatsSnapshots(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "ram-measurement.json")
	r := &smokeRunner{
		opt: smokeOptions{
			RAMMeasurementPath: reportPath,
			GitHead:            "0123456789abcdef0123456789abcdef01234567",
		},
	}
	r.recordRAMSnapshot("start")
	r.recordRAMSnapshot("end")
	if err := r.writeRAMMeasurementReport(); err != nil {
		t.Fatalf("writeRAMMeasurementReport: %v", err)
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read RAM measurement report: %v", err)
	}
	var report ramMeasurementReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode RAM measurement report: %v\n%s", err, raw)
	}
	if report.Schema != ramMeasurementSchema {
		t.Fatalf("schema = %q, want %q", report.Schema, ramMeasurementSchema)
	}
	if report.Status != "pass" || report.EvidenceClass != "runtime_measured" ||
		report.Method != "MemStats" {
		t.Fatalf(
			"classification = status %q evidence_class %q method %q",
			report.Status,
			report.EvidenceClass,
			report.Method,
		)
	}
	if len(report.Snapshots) != 2 {
		t.Fatalf("snapshots = %d, want 2", len(report.Snapshots))
	}
	if report.Snapshots[0].Name != "start" || report.Snapshots[1].Name != "end" {
		t.Fatalf("snapshot names = %#v", report.Snapshots)
	}
	if report.Snapshots[0].SysBytes == 0 || report.Snapshots[1].HeapSysBytes == 0 {
		t.Fatalf("snapshots missing MemStats byte values: %#v", report.Snapshots)
	}
	if report.Summary.HeapAllocBytes == 0 {
		t.Fatalf("summary missing heap_alloc_bytes: %#v", report.Summary)
	}
	samples := map[string]ramMeasurementMetricSample{}
	for _, sample := range report.MetricSamples {
		samples[sample.Name] = sample
	}
	for _, name := range []string{
		"heap_alloc_bytes",
		"bytes_requested",
		"bytes_reserved",
		"bytes_copied",
		"rss_current",
		"rss_peak",
		"per_actor_domain_bytes",
	} {
		if _, ok := samples[name]; !ok {
			t.Fatalf("metric_samples missing %s: %#v", name, report.MetricSamples)
		}
	}
	if samples["heap_alloc_bytes"].EvidenceClass != "runtime_measured" ||
		samples["heap_alloc_bytes"].Method != "MemStats" {
		t.Fatalf(
			"heap metric sample = %+v, want runtime_measured MemStats",
			samples["heap_alloc_bytes"],
		)
	}
	if samples["rss_current"].EvidenceClass != "unsupported" ||
		samples["rss_peak"].EvidenceClass != "unsupported" {
		t.Fatalf(
			"rss samples = current %+v peak %+v, want unsupported",
			samples["rss_current"],
			samples["rss_peak"],
		)
	}
}

func TestSmallHeapBenchmarkSourceCreatesSmallHeapRuntimeCandidates(t *testing.T) {
	src := smallHeapBenchmarkSource(3, 32)
	for _, want := range []string{
		"func make_00() -> []u8",
		"var xs: []u8 = make_u8(32)",
		"return xs",
		"let keep_02: []u8 = make_02()",
		"return keep_00.len + keep_01.len + keep_02.len",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("smallHeapBenchmarkSource missing %q:\n%s", want, src)
		}
	}
}

func TestRequiredPassingCasesIncludeMemoryProductionEdgeCases(t *testing.T) {
	cases := requiredPassingCases()
	for _, want := range []string{
		"cap.mem unsafe boundary",
		"callable mutable capture heap escape",
		"function-typed slice aggregate borrow escape coverage",
		"raw ptr_add negative offset bounds",
		"raw ptr_add allocation upper bound",
		"raw allocation-base i32 access width",
		"raw allocation-base ptr access width",
		"raw allocation-base store_i32 access width",
		"raw allocation-base load_ptr access width",
		"raw slice negative length",
		"raw slice i32 length byte overflow",
		"allocation make zero length canonical empty",
		"allocation make negative length",
		"allocation make byte-size overflow",
		"allocation island zero length no metadata",
		"allocation island negative length",
		"allocation island byte-size overflow",
		"allocation length contract report",
		"actornet broker close-without-cancel leak smoke",
		"compiler resource finalization diagnostics",
	} {
		if !hasCase(cases, want) {
			t.Fatalf("requiredPassingCases missing %q", want)
		}
	}
}

func TestResourceFinalizationCoverageIsReleaseBlocking(t *testing.T) {
	exit0 := 0
	report := buildReport(
		"tools/internal/repocmd/memory-production-smoke",
		[]memoryprod.ProcessReport{
			{
				Name:     "tetra build",
				Kind:     "build",
				Path:     "go build ./cli/cmd/tetra",
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
			{
				Name:     "memory smoke app",
				Kind:     "app",
				Path:     "examples/core_memory_smoke",
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
			{
				Name:     "memory stress",
				Kind:     "stress",
				Path:     "tools/internal/repocmd/memory-production-smoke",
				Ran:      true,
				Pass:     true,
				ExitCode: &exit0,
			},
		},
		requiredPassingBenchmarks(),
		requiredPassingCases(),
	)
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	err = memoryprod.ValidateReport(raw)
	if err == nil {
		t.Fatalf(
			"ValidateReport accepted release evidence without leak/resource process rows",
		)
	}
	for _, want := range []string{
		"actornet close-without-cancel leak coverage",
		"compiler resource finalization diagnostics",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("ValidateReport error missing %q:\n%v", want, err)
		}
	}
}

func TestRuntimeDiagnosticPassRequiresExpectedErrorText(t *testing.T) {
	if runtimeDiagnosticPass(
		processResult{exitCode: 2, output: "different runtime trap"},
		2,
		"negative ptr_add offset",
		true,
	) {
		t.Fatalf(
			"runtimeDiagnosticPass accepted matching exit code without expected error text",
		)
	}
	if !runtimeDiagnosticPass(
		processResult{exitCode: 2, output: "fatal: negative ptr_add offset"},
		2,
		"negative ptr_add offset",
		true,
	) {
		t.Fatalf(
			"runtimeDiagnosticPass rejected matching exit code and expected error text",
		)
	}
	if !runtimeDiagnosticPass(
		processResult{exitCode: 2, output: ""},
		2,
		"legacy diagnostic",
		false,
	) {
		t.Fatalf("runtimeDiagnosticPass rejected legacy exit-code-only diagnostic")
	}
}

func TestRawSliceRuntimeDiagnosticSourcesAvoidPreCallAllocationTrap(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{name: "negative", source: rawSliceNegativeLengthSource},
		{name: "i32 byte overflow", source: rawSliceI32LengthOverflowSource},
	} {
		if strings.Contains(tc.source, "alloc_bytes") {
			t.Fatalf(
				"%s raw slice diagnostic source must not contain a pre-call alloc trap:\n%s",
				tc.name,
				tc.source,
			)
		}
		if !strings.Contains(tc.source, "let p: ptr = 0") {
			t.Fatalf(
				"%s raw slice diagnostic source must use a non-trapping null raw pointer:\n%s",
				tc.name,
				tc.source,
			)
		}
		if !strings.Contains(tc.source, "return xs.len + 98") {
			t.Fatalf(
				"%s raw slice diagnostic source must keep a fallthrough data dependency on xs.len:\n%s",
				tc.name,
				tc.source,
			)
		}
	}
}

func TestEmbeddedSourcesUseFrozenRawOwnerAPI(t *testing.T) {
	allSources := []struct {
		name   string
		source string
	}{
		{name: "positive", source: memoryPositiveSource},
		{name: "stress", source: memoryStressSource},
		{name: "fuzz", source: memoryFuzzSource},
		{name: "invalid size", source: allocInvalidSizeSource},
		{name: "negative ptr_add", source: rawPtrAddNegativeSource},
		{name: "upper ptr_add", source: rawPtrAddUpperSource},
		{name: "i32 width", source: rawI32WidthSource},
		{name: "ptr width", source: rawPtrWidthSource},
		{name: "store i32 width", source: rawStoreI32WidthSource},
		{name: "load ptr width", source: rawLoadPtrWidthSource},
		{name: "negative helper length", source: memoryNegativeLengthSource},
	}
	for _, tc := range allSources {
		for _, forbidden := range []string{
			"core.alloc_bytes",
			"core.__alloc_bytes_internal",
		} {
			if strings.Contains(tc.source, forbidden) {
				t.Fatalf("%s source contains removed API %q:\n%s", tc.name, forbidden, tc.source)
			}
		}
		for _, required := range []string{
			"core.memrt_allocator",
			"core.allocate_raw",
			"raw.Layout(",
		} {
			if !strings.Contains(tc.source, required) {
				t.Fatalf("%s source missing frozen owner API %q:\n%s", tc.name, required, tc.source)
			}
		}
	}
	if strings.Contains(rawPointerBoundsMetadataSource, "core.alloc_bytes") {
		t.Fatalf(
			"metadata source contains removed public raw allocation API:\n%s",
			rawPointerBoundsMetadataSource,
		)
	}
	for _, required := range []string{
		"core.memrt_allocator",
		"core.allocate_raw",
		"core.borrow_raw",
		"raw.Layout(",
	} {
		if !strings.Contains(rawPointerBoundsMetadataSource, required) {
			t.Fatalf(
				"metadata source missing frozen owner API %q:\n%s",
				required,
				rawPointerBoundsMetadataSource,
			)
		}
	}
	if strings.Count(rawPointerBoundsMetadataSource, "core.__alloc_bytes_internal") != 1 {
		t.Fatalf(
			("metadata source must confine the compiler-internal allocation root to one " +
				"raw-slice proof fixture:\n%s"),
			rawPointerBoundsMetadataSource,
		)
	}
}

func TestPositiveSourceExercisesOwnerFreeAndOwnerMemoryHelpers(t *testing.T) {
	for _, required := range []string{
		"core.free_raw",
		"memory.memset_raw_u8",
		"memory.memcpy_raw_u8",
	} {
		if !strings.Contains(memoryPositiveSource, required) {
			t.Fatalf("memoryPositiveSource missing %q:\n%s", required, memoryPositiveSource)
		}
	}
}

func TestParseMemoryReportClaimsCountsRawBoundsRows(t *testing.T) {
	claims, err := parseMemoryReportClaims([]byte(`{
		"schema_version": "tetra.memory-report.v2",
		"budget_rollup": {"finite_budget_bytes_sum": 0, "unlimited_domain_count": 1},
		"domain_summaries": [{
			"budget_bytes": 0,
			"budget_mode": "unlimited",
			"domain_id": "domain:process",
			"domain_kind": "process",
			"domain_owner_id": "current",
			"row_count": 0
		}],
		"rows": [
			{"claim": "allocation_base_metadata"},
			{"claim": "derived_allocation_offset"},
			{"claim": "rejected_negative_offset"},
			{"claim": "rejected_upper_bound"},
			{"claim": "rejected_access_width_overflow"},
			{"claim": "checked_external_unknown"},
			{"claim": "rejected_negative_length"},
			{"claim": "rejected_length_overflow"},
			{"claim": "external_unknown"},
			{"claim": "external_unknown"}
		]
	}`))
	if err != nil {
		t.Fatalf("parseMemoryReportClaims: %v", err)
	}
	for _, want := range []string{
		"allocation_base_metadata",
		"derived_allocation_offset",
		"rejected_negative_offset",
		"rejected_upper_bound",
		"rejected_access_width_overflow",
		"checked_external_unknown",
		"rejected_negative_length",
		"rejected_length_overflow",
	} {
		if claims[want] != 1 {
			t.Fatalf("claim %s count = %d, want 1 in %+v", want, claims[want], claims)
		}
	}
	if claims["external_unknown"] != 2 {
		t.Fatalf(
			"external_unknown count = %d, want 2 in %+v",
			claims["external_unknown"],
			claims,
		)
	}
}

func TestParseAllocationReportSummaryIncludesLengthContractRows(t *testing.T) {
	report, err := parseAllocationReportSummary([]byte(`{
		"schema_version": 2,
		"kind": "allocation_plan",
		"summary": {
			"allocation_count": 2,
			"runtime_paths": {"heap": 1, "explicit_island": 1},
			"allocator_reuse_policies": {},
			"bytes_reserved": 16
		},
		"functions": [
			{
				"name": "main",
				"allocations": [
					{
						"id": "alloc:0",
						"builtin": "core.make_u8",
						"length_status": "valid_empty_allocation",
						"zero_guard_status": "valid_empty_no_allocator",
						"negative_guard_status": "reject_before_allocation",
						"overflow_guard_status": "reject_before_allocation"
					},
					{
						"id": "alloc:1",
						"builtin": "core.island_make_i32",
						"length_status": "rejected_byte_size_overflow",
						"zero_guard_status": "valid_empty_no_metadata_access",
						"negative_guard_status": "reject_before_metadata_access",
						"overflow_guard_status": "reject_before_metadata_access"
					}
				]
			}
		]
	}`))
	if err != nil {
		t.Fatalf("parseAllocationReportSummary: %v", err)
	}
	if len(report.Functions) != 1 || len(report.Functions[0].Allocations) != 2 {
		t.Fatalf(
			"parsed allocation rows = %+v, want function allocations",
			report.Functions,
		)
	}
	if report.Functions[0].Allocations[0].LengthStatus != "valid_empty_allocation" {
		t.Fatalf(
			"first allocation length_status = %q",
			report.Functions[0].Allocations[0].LengthStatus,
		)
	}
	if report.Functions[0].Allocations[1].OverflowGuardStatus != "reject_before_metadata_access" {
		t.Fatalf(
			"second allocation overflow_guard_status = %q",
			report.Functions[0].Allocations[1].OverflowGuardStatus,
		)
	}
}

func TestParseAllocationReportSummaryAllowsReportsWithoutAllocatorReusePolicy(
	t *testing.T,
) {
	if _, err := parseAllocationReportSummary([]byte(`{
		"schema_version": 2,
		"kind": "allocation_plan",
		"summary": {
			"allocation_count": 1,
			"runtime_paths": {"explicit_island": 1},
			"bytes_reserved": 0
		},
		"functions": [
			{
				"name": "main",
				"allocations": [
					{
						"id": "alloc:0",
						"builtin": "core.island_make_u8",
						"length_status": "valid_empty_allocation",
						"zero_guard_status": "valid_empty_no_metadata_access",
						"negative_guard_status": "reject_before_metadata_access",
						"overflow_guard_status": "reject_before_metadata_access"
					}
				]
			}
		]
	}`)); err != nil {
		t.Fatalf(
			"parseAllocationReportSummary rejected allocation report without allocator_reuse_policies: %v",
			err,
		)
	}
}

func TestRawPointerBoundsMetadataSourceCoversRuntimeRawFailureClasses(t *testing.T) {
	for _, want := range []string{
		"return core.load_i32(address, mem)",
		"core.store_ptr(address, null, mem)",
		"return core.store_i32(address, 123, mem)",
		"core.load_ptr(address, mem)",
		"let raw_slice_overflow: []i32 = core.raw_slice_i32_from_parts(",
		"536870912,",
	} {
		if !strings.Contains(rawPointerBoundsMetadataSource, want) {
			t.Fatalf(
				"rawPointerBoundsMetadataSource missing runtime-correlated source %q:\n%s",
				want,
				rawPointerBoundsMetadataSource,
			)
		}
	}
}

func TestRawPointerBoundsMetadataReportValidationUsesPairedAllocReport(t *testing.T) {
	args := validateMemoryReportCommand("out/raw-pointer-bounds-metadata")
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--report out/raw-pointer-bounds-metadata.memory.json",
		"--alloc-report out/raw-pointer-bounds-metadata.alloc.json",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("validate memory report command missing %q: %v", want, args)
		}
	}
}

func TestValidateRawPointerBoundsCorrelationRejectsClaimOnlyRows(t *testing.T) {
	err := validateRawPointerBoundsCorrelation(requiredPassingCases(), []byte(`{
		"schema_version": "tetra.memory-report.v2",
		"budget_rollup": {"finite_budget_bytes_sum": 0, "unlimited_domain_count": 1},
		"domain_summaries": [{
			"budget_bytes": 0,
			"budget_mode": "unlimited",
			"domain_id": "domain:process",
			"domain_kind": "process",
			"domain_owner_id": "current",
			"row_count": 0
		}],
		"rows": [
			{"claim": "allocation_base_metadata"},
			{"claim": "derived_allocation_offset"},
			{"claim": "rejected_negative_offset"},
			{"claim": "rejected_upper_bound"},
			{"claim": "rejected_access_width_overflow"},
			{"claim": "rejected_access_width_overflow"},
			{"claim": "rejected_access_width_overflow"},
			{"claim": "rejected_access_width_overflow"},
			{"claim": "checked_external_unknown"},
			{"claim": "external_unknown"},
			{"claim": "raw_slice_verified_allocation_root"},
			{"claim": "rejected_negative_length"},
			{"claim": "raw_bounds_runtime_check_normal_build"}
		]
	}`))
	if err == nil || !strings.Contains(err.Error(), "source_fact_id") {
		t.Fatalf(
			"validateRawPointerBoundsCorrelation error = %v, want source_fact_id rejection",
			err,
		)
	}
}

func TestValidateRawPointerBoundsCorrelationRequiresParentedNormalBuildChecks(
	t *testing.T,
) {
	err := validateRawPointerBoundsCorrelation(
		requiredPassingCases(),
		[]byte(correlatedRawBoundsMemoryReport(false)),
	)
	if err == nil ||
		!strings.Contains(err.Error(), "raw_bounds_runtime_check_normal_build") ||
		!strings.Contains(err.Error(), "normal_build_check") {
		t.Fatalf(
			"validateRawPointerBoundsCorrelation error = %v, want parented normal-build check rejection",
			err,
		)
	}
}

func TestValidateRawPointerBoundsCorrelationAcceptsRuntimeAndReportEvidence(
	t *testing.T,
) {
	if err := validateRawPointerBoundsCorrelation(
		requiredPassingCases(),
		[]byte(correlatedRawBoundsMemoryReport(true)),
	); err != nil {
		t.Fatalf("validateRawPointerBoundsCorrelation: %v", err)
	}
}

func TestValidateRawPointerBoundsCorrelationRejectsCapMemProofRows(t *testing.T) {
	err := validateRawPointerBoundsCorrelation(
		requiredPassingCases(),
		[]byte(correlatedRawBoundsMemoryReportWithCapMemProof()),
	)
	if err == nil || !strings.Contains(err.Error(), "cap.mem") ||
		!strings.Contains(err.Error(), "no_alias") {
		t.Fatalf(
			"validateRawPointerBoundsCorrelation error = %v, want cap.mem no_alias proof rejection",
			err,
		)
	}
}

func TestValidateRawSliceGatewayCorrelationRejectsClaimOnlyRows(t *testing.T) {
	err := validateRawSliceGatewayCorrelation(requiredPassingCases(), []byte(`{
		"schema_version": "tetra.memory-report.v2",
		"budget_rollup": {"finite_budget_bytes_sum": 0, "unlimited_domain_count": 1},
		"domain_summaries": [{
			"budget_bytes": 0,
			"budget_mode": "unlimited",
			"domain_id": "domain:process",
			"domain_kind": "process",
			"domain_owner_id": "current",
			"row_count": 0
		}],
		"rows": [
			{"claim": "external_unknown"},
			{"claim": "raw_slice_verified_allocation_root"},
			{"claim": "rejected_negative_length"},
			{"claim": "rejected_length_overflow"},
			{"claim": "raw_bounds_runtime_check_normal_build"}
		]
	}`))
	if err == nil || !strings.Contains(err.Error(), "source_fact_id") {
		t.Fatalf(
			"validateRawSliceGatewayCorrelation error = %v, want source_fact_id rejection",
			err,
		)
	}
}

func TestValidateRawSliceGatewayCorrelationRequiresParentedOverflowCheck(t *testing.T) {
	err := validateRawSliceGatewayCorrelation(
		requiredPassingCases(),
		[]byte(correlatedRawBoundsMemoryReport(false)),
	)
	if err == nil || !strings.Contains(err.Error(), "rejected_length_overflow") ||
		!strings.Contains(err.Error(), "raw_bounds_runtime_check_normal_build") {
		t.Fatalf(
			("validateRawSliceGatewayCorrelation error = %v, want raw-slice " +
				"overflow normal-build check rejection"),
			err,
		)
	}
}

func TestValidateRawSliceGatewayCorrelationAcceptsRuntimeAndReportEvidence(
	t *testing.T,
) {
	if err := validateRawSliceGatewayCorrelation(
		requiredPassingCases(),
		[]byte(correlatedRawBoundsMemoryReport(true)),
	); err != nil {
		t.Fatalf("validateRawSliceGatewayCorrelation: %v", err)
	}
}

func TestRunCommandKeepsBoundedOutputTailForSpam(t *testing.T) {
	res := runCommand(
		context.Background(),
		5*time.Second,
		os.Args[0],
		"-test.run=TestMemoryProductionSmokeHelperProcess",
		"--",
		"spam-output",
	)
	if res.err != nil || res.exitCode != 0 {
		t.Fatalf(
			"runCommand helper failed: exit=%d err=%v output=%q",
			res.exitCode,
			res.err,
			res.output,
		)
	}
	if len(res.output) > 96*1024 {
		t.Fatalf(
			"runCommand output length = %d, want bounded tail <= 96KiB",
			len(res.output),
		)
	}
	if !strings.Contains(res.output, "output truncated") {
		t.Fatalf("runCommand output missing truncation marker; len=%d", len(res.output))
	}
	if strings.Contains(res.output, "spam-prefix") {
		t.Fatalf("runCommand kept the beginning of spam output instead of tail")
	}
	if !strings.Contains(res.output, "spam-tail") {
		t.Fatalf("runCommand output missing tail marker")
	}
}

func TestMemoryProductionSmokeHelperProcess(t *testing.T) {
	helperArg := ""
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) {
			helperArg = os.Args[i+1]
			break
		}
	}
	if helperArg != "spam-output" {
		return
	}
	fmt.Fprintln(os.Stdout, "spam-prefix")
	chunk := strings.Repeat("x", 1024)
	for i := 0; i < 2048; i++ {
		fmt.Fprint(os.Stdout, chunk)
	}
	fmt.Fprintln(os.Stdout, "spam-tail")
	os.Exit(0)
}

func requiredPassingBenchmarks() []memoryprod.BenchmarkReport {
	return []memoryprod.BenchmarkReport{{
		Name:             "small heap allocation syscall reduction",
		Kind:             "allocator",
		Metric:           "estimated_os_syscalls",
		Unit:             "syscalls",
		EvidenceClass:    "allocation_report_estimate",
		Method:           "allocation_report_summary",
		BaselineValue:    64,
		MeasuredValue:    1,
		ImprovementRatio: 64,
		Evidence: ("allocation report schema v2 estimates 64 process_bump_small_heap_v0 " +
			"allocation intents inside one 64KiB chunk refill; allocation_report_" +
			"estimate only, not a runtime measurement or reuse claim"),
		Ran:  true,
		Pass: true,
	}}
}

func TestRequiredPassingBenchmarksClassifySmallHeapEvidence(t *testing.T) {
	benchmarks := requiredPassingBenchmarks()
	if len(benchmarks) != 1 {
		t.Fatalf("requiredPassingBenchmarks returned %d rows, want 1", len(benchmarks))
	}
	row := benchmarks[0]
	if row.EvidenceClass != "allocation_report_estimate" {
		t.Fatalf(
			"EvidenceClass = %q, want allocation_report_estimate",
			row.EvidenceClass,
		)
	}
	if row.Method != "allocation_report_summary" {
		t.Fatalf("Method = %q, want allocation_report_summary", row.Method)
	}
	if row.MeasurementArtifact != "" {
		t.Fatalf(
			"MeasurementArtifact = %q, want empty for allocation report estimate",
			row.MeasurementArtifact,
		)
	}
	lower := strings.ToLower(row.Evidence)
	for _, forbidden := range []string{
		"same_core_same_size_class_free_list",
		"free-list",
		"reuse policy",
	} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf(
				"Evidence = %q, contains runtime free-list wording %q",
				row.Evidence,
				forbidden,
			)
		}
	}
}

func hasCase(cases []memoryprod.CaseReport, name string) bool {
	for _, c := range cases {
		if c.Name == name {
			return true
		}
	}
	return false
}

func correlatedRawBoundsMemoryReport(includeChecks bool) string {
	rows := []string{
		capMemAuthorizationReportRow("fact:cap-mem-authorization"),
		rawMemoryReportRow(
			"fact:alloc",
			"",
			"allocation_base_metadata",
			"validated",
			"unsafe_verified_root",
			"unsafe_verified_root",
			"zero_cost_proven",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:derived",
			"",
			"derived_allocation_offset",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"dynamic_check_required",
			true,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:negative",
			"",
			"rejected_negative_offset",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:upper",
			"",
			"rejected_upper_bound",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:width-load-i32",
			"",
			"rejected_access_width_overflow",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:width-store-ptr",
			"",
			"rejected_access_width_overflow",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:width-store-i32",
			"",
			"rejected_access_width_overflow",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:width-load-ptr",
			"",
			"rejected_access_width_overflow",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:unknown",
			"",
			"checked_external_unknown",
			"conservative",
			"unsafe_unknown",
			"unsafe_unknown",
			"conservative_fallback",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:external-slice",
			"",
			"external_unknown",
			"conservative",
			"unsafe_unknown",
			"unsafe_unknown",
			"conservative_fallback",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:raw-slice-root",
			"",
			"raw_slice_verified_allocation_root",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"dynamic_check_required",
			true,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:raw-slice-negative",
			"",
			"rejected_negative_length",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
		rawMemoryReportRow(
			"fact:raw-slice-overflow",
			"",
			"rejected_length_overflow",
			"evidence_only",
			"unsafe_checked",
			"unsafe_checked",
			"unsupported_rejected",
			false,
			"raw_bounds_validator",
		),
	}
	if includeChecks {
		for _, parent := range []string{
			"fact:width-load-i32",
			"fact:width-store-ptr",
			"fact:width-store-i32",
			"fact:width-load-ptr",
			"fact:raw-slice-overflow",
		} {
			rows = append(
				rows,
				rawMemoryReportRow(
					"fact:check:"+parent,
					parent,
					"raw_bounds_runtime_check_normal_build",
					"validated",
					"unsafe_checked",
					"unsafe_checked",
					"dynamic_check_required",
					true,
					"raw_bounds_width_validator",
				),
			)
		}
	}
	return `{
		"schema_version": "tetra.memory-report.v2",
		"budget_rollup": {"finite_budget_bytes_sum": 0, "unlimited_domain_count": 1},
		"domain_summaries": [{
			"budget_bytes": 0,
			"budget_mode": "unlimited",
			"domain_id": "domain:process",
			"domain_kind": "process",
			"domain_owner_id": "current",
			"row_count": 0
		}],
		"rows": [
			` + strings.Join(rows, ",\n") + `
		]
	}`
}

func correlatedRawBoundsMemoryReportWithCapMemProof() string {
	report := correlatedRawBoundsMemoryReport(true)
	badRow := rawMemoryReportRow(
		"fact:cap-mem-noalias",
		"",
		"no_alias",
		"validated",
		"safe_known",
		"safe",
		"zero_cost_proven",
		false,
		"cap_mem_authorization_validator",
	)
	return strings.Replace(report, "\n\t\t]\n\t}", ",\n"+badRow+"\n\t\t]\n\t}", 1)
}

func capMemAuthorizationReportRow(sourceFactID string) string {
	return fmt.Sprintf(`{
			"source_fact_id": %q,
			"source_stage": "plir",
			"claim": "cap_mem_authorization_only",
			"claim_level": "evidence_only",
			"provenance_class": "unsafe_checked",
			"unsafe_class": "unsafe_checked",
			"cost_class": "instrumentation_only",
			"validator_status": "not_run",
			"reason": "cap.mem authorizes raw operations only"
		}`, sourceFactID)
}

func rawMemoryReportRow(
	sourceFactID, parentFactID, claim, claimLevel, provenance, unsafeClass, cost string,
	normalBuildCheck bool,
	validator string,
) string {
	parent := ""
	if parentFactID != "" {
		parent = fmt.Sprintf(`,
			"parent_fact_id": %q`, parentFactID)
	}
	normalCheck := ""
	if normalBuildCheck {
		normalCheck = `,
			"normal_build_check": true`
	}
	return fmt.Sprintf(
		("{\n\t\t\t\"source_fact_id\": %q%s,\n\t\t\t\"source_stage\": \"" +
			"plir\",\n\t\t\t\"claim\": %q,\n\t\t\t\"claim_level\": %q,\n\t" +
			"\t\t\"provenance_class\": %q,\n\t\t\t\"unsafe_class\": %q,\n\t" +
			"\t\t\"cost_class\": %q%s,\n\t\t\t\"validator_name\": %q,\n\t\t" +
			("\t\"validator_status\": \"pass\"\n\t\t" +
				"}")),
		sourceFactID,
		parent,
		claim,
		claimLevel,
		provenance,
		unsafeClass,
		cost,
		normalCheck,
		validator,
	)
}
