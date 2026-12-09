package driver

import (
	"fmt"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func TestValidateAllocationPlanReportRejectsMismatch(t *testing.T) {
	t.Parallel()
	plan := &allocplan.Plan{
		Totals: allocplan.Totals{Stack: 1},
		Functions: []allocplan.FunctionPlan{{
			Name: "main",
			Allocations: []allocplan.Allocation{{
				ID:                    "xs",
				SiteID:                "allocsite:main:xs:line_1_1",
				ValueID:               "alloc_intent:xs",
				Builtin:               "core.make_u8",
				ElementType:           "u8",
				ElementSize:           1,
				LengthExpr:            "4",
				LengthStatus:          allocplan.LengthStatusNormal,
				ZeroGuardStatus:       "valid_empty_no_allocator",
				NegativeGuardStatus:   "reject_before_allocation",
				OverflowGuardStatus:   "reject_before_allocation",
				ByteSize:              4,
				Escape:                allocplan.EscapeNoEscape,
				Storage:               allocplan.StorageStack,
				PlannedStorage:        allocplan.StorageStack,
				ActualLoweringStorage: allocplan.StorageStack,
				ValidationStatus:      "validated_no_escape",
				LoweringStatus:        "stack_lowering",
				Reason:                "test",
			}},
		}},
	}
	report := wrapAllocationPlanReport(plan, "linux-x64")
	report.Totals.Stack = 0

	err := validateAllocationPlanReport(plan, report)
	if err == nil || !strings.Contains(err.Error(), "allocation report mismatch") {
		t.Fatalf("validateAllocationPlanReport error = %v, want mismatch rejection", err)
	}
}

func TestValidateMemoryReportForEmissionRejectsAlteredProjection(t *testing.T) {
	t.Parallel()
	graph := emissionProjectionGraph(t)
	report := memoryfacts.BuildReportFromGraph(graph)
	report.Rows[0].CostClass = memoryfacts.CostConservativeFallback

	err := validateMemoryReportForEmission(graph, report)
	if err == nil || !strings.Contains(err.Error(), "validate memory report projection") ||
		!strings.Contains(err.Error(), "cost_class") {
		t.Fatalf(
			"validateMemoryReportForEmission error = %v, want projection cost_class rejection",
			err,
		)
	}
}

func TestValidateMemoryReportForEmissionRejectsDroppedProjectedFact(t *testing.T) {
	t.Parallel()
	graph := emissionProjectionGraph(t)
	report := memoryfacts.BuildReportFromGraph(graph)
	report.Rows = report.Rows[:1]

	err := validateMemoryReportForEmission(graph, report)
	if err == nil || !strings.Contains(err.Error(), "missing report row") {
		t.Fatalf(
			"validateMemoryReportForEmission error = %v, want missing projected fact rejection",
			err,
		)
	}
}

func emissionProjectionGraph(t *testing.T) *memoryfacts.Graph {
	t.Helper()

	graph := memoryfacts.NewGraph("program")
	if _, err := graph.AddFact(memoryfacts.Fact{
		ID:               "fact:emission:borrow",
		FunctionID:       "main",
		SiteID:           "site:borrow",
		SourceStage:      memoryfacts.StagePLIR,
		Claim:            "borrowed view",
		ProvenanceClass:  memoryfacts.ProvenanceSafeBorrowed,
		BorrowState:      memoryfacts.BorrowImmutable,
		UnsafeClass:      memoryfacts.UnsafeSafe,
		ValidationState:  memoryfacts.ValidationPass,
		ValidatorName:    "test-emission",
		CostClass:        memoryfacts.CostDynamicCheckRequired,
		NormalBuildCheck: true,
	}); err != nil {
		t.Fatalf("add borrow fact: %v", err)
	}
	if _, err := graph.AddFact(memoryfacts.Fact{
		ID:              "fact:emission:borrow-sibling",
		FunctionID:      "main",
		SiteID:          "site:borrow-sibling",
		SourceStage:     memoryfacts.StagePLIR,
		Claim:           "borrowed sibling view",
		ProvenanceClass: memoryfacts.ProvenanceSafeBorrowed,
		BorrowState:     memoryfacts.BorrowImmutable,
		UnsafeClass:     memoryfacts.UnsafeSafe,
		CostClass:       memoryfacts.CostInstrumentationOnly,
	}); err != nil {
		t.Fatalf("add sibling borrow fact: %v", err)
	}
	return graph
}

func TestBuildLayoutReportRecordsP21DefaultReprCAndExportDecisions(t *testing.T) {
	t.Parallel()
	checked := &semantics.CheckedProgram{
		Structs: []semantics.CheckedStruct{
			{
				Name:   "main.Packet",
				Module: "main",
				Decl: &frontend.StructDecl{
					Name: "Packet",
					Repr: frontend.StructReprDefault,
					Fields: []frontend.FieldDecl{
						{Name: "tag"},
						{Name: "code"},
					},
				},
			},
			{
				Name:   "main.Header",
				Module: "main",
				Decl: &frontend.StructDecl{
					Name: "Header",
					Repr: frontend.StructReprC,
					Fields: []frontend.FieldDecl{
						{Name: "tag"},
						{Name: "code"},
					},
				},
			},
		},
		Types: map[string]*semantics.TypeInfo{
			"main.Packet": {
				Name:      "main.Packet",
				Kind:      semantics.TypeStruct,
				Repr:      frontend.StructReprDefault,
				SlotCount: 2,
				Fields: []semantics.FieldInfo{
					{Name: "tag", TypeName: "c_int", Offset: 0, SlotCount: 1},
					{Name: "code", TypeName: "c_int", Offset: 1, SlotCount: 1},
				},
			},
			"main.Header": {
				Name:      "main.Header",
				Kind:      semantics.TypeStruct,
				Repr:      frontend.StructReprC,
				SlotCount: 2,
				Fields: []semantics.FieldInfo{
					{Name: "tag", TypeName: "c_int", Offset: 0, SlotCount: 1},
					{Name: "code", TypeName: "c_int", Offset: 1, SlotCount: 1},
				},
			},
		},
		Funcs: []semantics.CheckedFunc{
			{
				Name:   "main.ffi_header",
				Module: "main",
				Decl:   &frontend.FuncDecl{Name: "ffi_header", ExportName: "ffi_header_c"},
			},
		},
		FuncSigs: map[string]semantics.FuncSig{
			"main.ffi_header": {
				ParamNames: []string{"header"},
				ParamTypes: []string{"main.Header"},
				ReturnType: "c_int",
			},
		},
	}

	report := buildLayoutReport("linux-x64", checked)
	if report.SchemaVersion != 2 || report.Kind != "layout" || report.Policy != p21LayoutPolicy {
		t.Fatalf("layout report header = %+v", report.ReportEnvelope)
	}
	if report.Summary.Structs != 2 || report.Summary.DefaultCompilerOwned != 1 ||
		report.Summary.ReprCABILocked != 1 ||
		report.Summary.ExportedPublicABI != 1 {
		t.Fatalf("layout summary = %+v, want default/reprC/export counts", report.Summary)
	}
	byName := map[string]layoutDecisionRow{}
	for _, row := range report.Decisions {
		byName[row.Type] = row
	}
	packet := byName["main.Packet"]
	if packet.Decision != "compiler_owned_default" || packet.ABILocked ||
		packet.PublicABI != "not_public_abi" {
		t.Fatalf("default packet row = %+v", packet)
	}
	for _, want := range []string{
		"field_reordering",
		"padding_removal",
		"hot_cold_splitting",
		"scalar_replacement",
		"aos_to_soa",
	} {
		if !containsString(packet.AllowedTransforms, want) {
			t.Fatalf(
				"default packet allowed transforms = %+v, want %q",
				packet.AllowedTransforms,
				want,
			)
		}
	}
	header := byName["main.Header"]
	if header.Decision != "abi_locked_repr_c" || !header.ABILocked ||
		header.PublicABI != "exported_ffi_explicit_repr_c" {
		t.Fatalf("repr(C) header row = %+v", header)
	}
	if len(header.AllowedTransforms) != 0 ||
		!containsString(header.DeniedTransforms, "field_reordering") {
		t.Fatalf(
			"repr(C) transforms = allowed %+v denied %+v",
			header.AllowedTransforms,
			header.DeniedTransforms,
		)
	}
	if err := ValidateLayoutReport(report); err != nil {
		t.Fatalf("ValidateLayoutReport: %v", err)
	}
}

func TestValidateLayoutReportRejectsFakeP21Decisions(t *testing.T) {
	t.Parallel()
	report := layoutReport{
		ReportEnvelope: reportEnvelope{SchemaVersion: 2, Kind: "layout", Target: "linux-x64"},
		Policy:         p21LayoutPolicy,
		Summary: layoutSummary{
			Structs:              2,
			DefaultCompilerOwned: 1,
			ReprCABILocked:       1,
			ExportedPublicABI:    1,
		},
		Decisions: []layoutDecisionRow{
			{
				Type:      "main.Packet",
				Repr:      frontend.StructReprDefault,
				Decision:  "compiler_owned_default",
				PublicABI: "not_public_abi",
				AllowedTransforms: []string{
					"field_reordering",
					"padding_removal",
					"hot_cold_splitting",
					"scalar_replacement",
					"aos_to_soa",
				},
				Reason: "default struct layout is compiler-owned",
			},
			{
				Type:      "main.Header",
				Repr:      frontend.StructReprC,
				ABILocked: true,
				Decision:  "abi_locked_repr_c",
				PublicABI: "exported_ffi_explicit_repr_c",
				DeniedTransforms: []string{
					"field_reordering",
					"padding_removal",
					"hot_cold_splitting",
					"scalar_replacement",
					"aos_to_soa",
				},
				Reason: "repr(C) locks layout",
			},
		},
	}
	report.Decisions[1].AllowedTransforms = []string{"field_reordering"}
	err := ValidateLayoutReport(report)
	if err == nil || !strings.Contains(err.Error(), "repr(C)") {
		t.Fatalf("ValidateLayoutReport accepted repr(C) layout freedom: %v", err)
	}

	report = buildMinimalValidLayoutReportForTest()
	report.Decisions[0].ABILocked = true
	err = ValidateLayoutReport(report)
	if err == nil || !strings.Contains(err.Error(), "default") {
		t.Fatalf("ValidateLayoutReport accepted default ABI lock: %v", err)
	}

	report = buildMinimalValidLayoutReportForTest()
	report.Decisions[0].PublicABI = "exported_ffi_missing_explicit_repr"
	err = ValidateLayoutReport(report)
	if err == nil || !strings.Contains(err.Error(), "explicit repr(C)") {
		t.Fatalf("ValidateLayoutReport accepted exported default-layout ABI row: %v", err)
	}

	report = buildMinimalValidLayoutReportForTest()
	report.Decisions[0].PublicABI = "exported_ffi_explicit_repr_c"
	err = ValidateLayoutReport(report)
	if err == nil || !strings.Contains(err.Error(), "without repr(C)") {
		t.Fatalf("ValidateLayoutReport accepted spoofed explicit repr(C) ABI row: %v", err)
	}
}

func buildMinimalValidLayoutReportForTest() layoutReport {
	return layoutReport{
		ReportEnvelope: reportEnvelope{SchemaVersion: 2, Kind: "layout", Target: "linux-x64"},
		Policy:         p21LayoutPolicy,
		Summary: layoutSummary{
			Structs:              2,
			DefaultCompilerOwned: 1,
			ReprCABILocked:       1,
			ExportedPublicABI:    1,
		},
		Decisions: []layoutDecisionRow{
			{
				Type:      "main.Packet",
				Repr:      frontend.StructReprDefault,
				Decision:  "compiler_owned_default",
				PublicABI: "not_public_abi",
				AllowedTransforms: []string{
					"field_reordering",
					"padding_removal",
					"hot_cold_splitting",
					"scalar_replacement",
					"aos_to_soa",
				},
				Reason: "default struct layout is compiler-owned",
			},
			{
				Type:      "main.Header",
				Repr:      frontend.StructReprC,
				ABILocked: true,
				Decision:  "abi_locked_repr_c",
				PublicABI: "exported_ffi_explicit_repr_c",
				DeniedTransforms: []string{
					"field_reordering",
					"padding_removal",
					"hot_cold_splitting",
					"scalar_replacement",
					"aos_to_soa",
				},
				Reason: "repr(C) locks layout",
			},
		},
	}
}

func TestWrapAllocationPlanReportV2IncludesRuntimeSummary(t *testing.T) {
	t.Parallel()
	plan := &allocplan.Plan{
		Totals: allocplan.Totals{Stack: 1, ExplicitIsland: 1},
		Functions: []allocplan.FunctionPlan{{
			Name: "main",
			Allocations: []allocplan.Allocation{
				{
					ID:                    "xs",
					SiteID:                "allocsite:main:xs:line_1_1",
					ValueID:               "alloc_intent:xs",
					Builtin:               "core.make_u8",
					ElementType:           "u8",
					ElementSize:           1,
					LengthExpr:            "32",
					LengthStatus:          allocplan.LengthStatusNormal,
					ByteSize:              32,
					Escape:                allocplan.EscapeNoEscape,
					Storage:               allocplan.StorageStack,
					PlannedStorage:        allocplan.StorageStack,
					ActualLoweringStorage: allocplan.StorageStack,
					ValidationStatus:      "validated_no_escape",
					LoweringStatus:        "stack_lowering",
					RuntimePath:           "stack_frame",
					BytesRequested:        32,
					BytesReserved:         32,
					Reason:                "test stack",
				},
				{
					ID:                    "ys",
					SiteID:                "allocsite:main:ys:line_2_1",
					ValueID:               "alloc_intent:ys",
					Builtin:               "core.island_make_u8",
					ElementType:           "u8",
					ElementSize:           1,
					LengthExpr:            "17",
					LengthStatus:          allocplan.LengthStatusNormal,
					ByteSize:              17,
					Escape:                allocplan.EscapeNoEscape,
					Storage:               allocplan.StorageExplicitIsland,
					PlannedStorage:        allocplan.StorageExplicitIsland,
					ActualLoweringStorage: allocplan.StorageExplicitIsland,
					ValidationStatus:      "validated_explicit_island_scope",
					LoweringStatus:        "explicit_island_lowering",
					RuntimePath:           "explicit_island",
					BytesRequested:        17,
					BytesReserved:         32,
					RegionID:              "island:isl",
					Lifetime:              "island:isl:scope",
					Reason:                "test island",
				},
			},
		}},
	}

	report := wrapAllocationPlanReport(plan, "linux-x64")
	if report.SchemaVersion != 2 {
		t.Fatalf("allocation report schema_version = %d, want 2", report.SchemaVersion)
	}
	if report.Summary.AllocationCount != 2 {
		t.Fatalf("allocation_count = %d, want 2", report.Summary.AllocationCount)
	}
	if report.Summary.StorageClasses[string(allocplan.StorageStack)] != 1 ||
		report.Summary.StorageClasses[string(allocplan.StorageExplicitIsland)] != 1 {
		t.Fatalf(
			"storage class summary = %+v, want Stack and ExplicitIsland counts",
			report.Summary.StorageClasses,
		)
	}
	if report.Summary.ActualLoweringStorageClasses[string(allocplan.StorageStack)] != 1 ||
		report.Summary.ActualLoweringStorageClasses[string(allocplan.StorageExplicitIsland)] != 1 {
		t.Fatalf(
			"actual storage summary = %+v, want Stack and ExplicitIsland counts",
			report.Summary.ActualLoweringStorageClasses,
		)
	}
	if report.Summary.RuntimePaths["stack_frame"] != 1 ||
		report.Summary.RuntimePaths["explicit_island"] != 1 {
		t.Fatalf(
			"runtime path summary = %+v, want stack_frame and explicit_island counts",
			report.Summary.RuntimePaths,
		)
	}
	if report.Summary.BytesRequested != 49 || report.Summary.BytesReserved != 64 {
		t.Fatalf(
			"byte summary = requested %d reserved %d, want 49/64",
			report.Summary.BytesRequested,
			report.Summary.BytesReserved,
		)
	}
	if len(report.Summary.Regions) != 1 || report.Summary.Regions[0].RegionID != "island:isl" ||
		report.Summary.Regions[0].Lifetime != "island:isl:scope" {
		t.Fatalf("regions summary = %+v, want island region", report.Summary.Regions)
	}
	if err := validateAllocationPlanReport(plan, report); err != nil {
		t.Fatalf("validateAllocationPlanReport: %v", err)
	}
}

func TestWrapAllocationPlanReportV2IncludesFunctionTempRegionSummary(t *testing.T) {
	t.Parallel()
	plan := &allocplan.Plan{
		Totals: allocplan.Totals{FunctionTempRegion: 1},
		Functions: []allocplan.FunctionPlan{{
			Name: "local_copy",
			Allocations: []allocplan.Allocation{{
				ID:                    "copied",
				SiteID:                "allocsite:local_copy:copied:line_4_5",
				ValueID:               "alloc_intent:copied",
				Builtin:               "core.slice_copy_u8",
				ElementType:           "u8",
				ElementSize:           1,
				LengthExpr:            "n",
				LengthStatus:          allocplan.LengthStatusNormal,
				ByteSize:              0,
				Escape:                allocplan.EscapeNoEscape,
				Storage:               allocplan.StorageFunctionTempRegion,
				PlannedStorage:        allocplan.StorageFunctionTempRegion,
				ActualLoweringStorage: allocplan.StorageFunctionTempRegion,
				ValidationStatus:      "validated_function_temp_region_scope",
				LoweringStatus:        "function_temp_region_lowering",
				RuntimePath:           "region",
				AllocatorClass:        "function_temp_region",
				BytesRequested:        0,
				BytesReserved:         0,
				RegionID:              "region:local_copy:temp",
				Lifetime:              "function:local_copy",
				DebugMode:             "region_reset_when_enabled",
				Reason:                "function-local temporary copy lowers through region enter/reset IR",
			}},
		}},
	}

	report := wrapAllocationPlanReport(plan, "linux-x64")
	if report.Summary.StorageClasses["FunctionTempRegion"] != 1 ||
		report.Summary.ActualLoweringStorageClasses["FunctionTempRegion"] != 1 ||
		report.Summary.RuntimePaths["region"] != 1 {
		t.Fatalf("function-temp region summary missing region counts: %+v", report.Summary)
	}
	if len(report.Summary.Regions) != 1 {
		t.Fatalf("regions summary = %+v, want one function-temp region", report.Summary.Regions)
	}
	region := report.Summary.Regions[0]
	if region.RegionID != "region:local_copy:temp" ||
		region.Lifetime != "function:local_copy" ||
		region.StorageClass != "FunctionTempRegion" ||
		region.RuntimePath != "region" ||
		region.AllocationCount != 1 {
		t.Fatalf("function-temp region summary row = %+v", region)
	}
	if err := validateAllocationPlanReport(plan, report); err != nil {
		t.Fatalf("validateAllocationPlanReport: %v", err)
	}
}

func TestValidateAllocationPlanReportRejectsRuntimeSummaryMismatch(t *testing.T) {
	t.Parallel()
	plan := &allocplan.Plan{
		Totals: allocplan.Totals{Heap: 1},
		Functions: []allocplan.FunctionPlan{{
			Name: "main",
			Allocations: []allocplan.Allocation{{
				ID:                    "xs",
				SiteID:                "allocsite:main:xs:line_1_1",
				ValueID:               "alloc_intent:xs",
				Builtin:               "core.make_u8",
				ElementType:           "u8",
				ElementSize:           1,
				LengthExpr:            "5000",
				LengthStatus:          allocplan.LengthStatusNormal,
				ByteSize:              5000,
				Escape:                allocplan.EscapeReturn,
				Storage:               allocplan.StorageHeap,
				PlannedStorage:        allocplan.StorageHeap,
				ActualLoweringStorage: allocplan.StorageHeap,
				ValidationStatus:      "validated_heap_fallback",
				LoweringStatus:        "large_mmap_runtime",
				RuntimePath:           "large_mmap",
				BytesRequested:        5000,
				BytesReserved:         5000,
				Reason:                "test heap",
			}},
		}},
	}
	report := wrapAllocationPlanReport(plan, "linux-x64")
	report.Summary.RuntimePaths["large_mmap"] = 0

	err := validateAllocationPlanReport(plan, report)
	if err == nil || !strings.Contains(err.Error(), "allocation report mismatch") {
		t.Fatalf("validateAllocationPlanReport error = %v, want summary mismatch rejection", err)
	}
}

func TestBackendReportAllocatesCheckedIndexAndScalarFunctions(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "add",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "checked_get",
			ParamSlots:  3,
			LocalSlots:  3,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRIndexLoadI32},
				{Kind: ir.IRReturn},
			},
		},
	}})
	assertNativeBackendCoverage(t, report)
}

func TestBackendReportLowersCallsInLoop(t *testing.T) {
	t.Parallel()
	src := `module p25.function_calls

func mix(a: Int, b: Int) -> Int:
    return (a * 3 + b) % 97

func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 200000:
        total = total + mix(i, total)
        i = i + 1
    if total >= 0:
        return 0
    return 1
`
	file, err := ParseFile([]byte(src), "function_calls.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.function_calls",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.function_calls": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	prog, err := Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", prog))
}

func TestBackendReportLowersNestedCallGraph(t *testing.T) {
	t.Parallel()
	src := `module p25.compile_time

func f0(x: Int) -> Int:
    return x + 1

func f1(x: Int) -> Int:
    return f0(x) * 3

func f2(x: Int) -> Int:
    return f1(x) + f0(x)

func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 200000:
        total = total + f2(i)
        i = i + 1
    if total == 0:
        return 1
    return 0
`
	file, err := ParseFile([]byte(src), "compile_time.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.compile_time",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.compile_time": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	prog, err := Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", prog))
}

func TestBackendReportLowersRecursiveFunctions(t *testing.T) {
	t.Parallel()
	src := `module p25.recursion

func fib(n: Int) -> Int:
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 40:
        total = total + fib(10)
        i = i + 1
    if total == 2200:
        return 0
    return 1
`
	file, err := ParseFile([]byte(src), "recursion.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.recursion",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.recursion": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	prog, err := Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", prog))
}

func TestBackendReportLowersIntegerRemainderLoop(t *testing.T) {
	t.Parallel()
	src := `module p25.integer_loops

func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 200000:
        total = total + (i % 7)
        i = i + 1
    if total >= 0:
        return 0
    return 1
`
	file, err := ParseFile([]byte(src), "integer_loops.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.integer_loops",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.integer_loops": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	prog, err := Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", prog))
}

func TestBackendReportLowersCheckedLoop(t *testing.T) {
	t.Parallel()
	src := `module p25.bounds_check_loops

func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    i = 0
    while i < 200000:
        let idx: Int = (i * 17) % n
        total = total + xs[idx]
        i = i + 1
    if total >= 0:
        return 0
    return 1
`
	file, err := ParseFile([]byte(src), "bounds_check_loops.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.bounds_check_loops",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.bounds_check_loops": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	prog := lowerCheckedForBackendReport(t, checked, "linux-x64")

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", prog))
}

func TestBackendCoverageAuditClassifiesFallbackReasonsAndHotness(t *testing.T) {
	t.Parallel()
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "response_cost",
			ParamSlots:  1,
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "slice_return",
			ReturnSlots: 2,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "aggregate_return",
			ReturnSlots: 3,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "wide_call",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRConstI32, Imm: 2},
				{Kind: ir.IRConstI32, Imm: 3},
				{Kind: ir.IRConstI32, Imm: 4},
				{Kind: ir.IRConstI32, Imm: 5},
				{Kind: ir.IRConstI32, Imm: 6},
				{Kind: ir.IRConstI32, Imm: 7},
				{Kind: ir.IRCall, Name: "callee", ArgSlots: 7, RetSlots: 1},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "alloc_runtime",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 8},
				{Kind: ir.IRAllocBytes},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "branchy",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRJmpIfZero, Label: 1},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRReturn},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRConstI32, Imm: 2},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "checked_get",
			ParamSlots:  3,
			LocalSlots:  3,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRIndexLoadI32},
				{Kind: ir.IRReturn},
			},
		},
	}}
	report := buildBackendReport("linux-x64", prog)
	if len(report.Functions) != len(prog.Funcs) {
		t.Fatalf(
			"backend coverage rows = %d, want one row per %d functions: %+v",
			len(report.Functions),
			len(prog.Funcs),
			report.Functions,
		)
	}
	rows := backendRowsByFunction(report.Functions)
	assertBackendCoverageRow(
		t,
		rows["response_cost"],
		"register",
		"register_path",
		"machine_ir_linear_scan",
	)
	if rows["response_cost"].HotnessRank != 1 ||
		rows["response_cost"].HotnessSource != (("examples/cli/benchmarks/systems/techempower_"+
			"plaintext_kernel.tet")+
			"ra") {
		t.Fatalf(
			"response_cost hotness = rank %d source %q, want rank 1 from TechEmpower plaintext corpus row",
			rows["response_cost"].HotnessRank,
			rows["response_cost"].HotnessSource,
		)
	}
	assertBackendCoverageRow(
		t,
		rows["slice_return"],
		"stack",
		"unsupported_slice_string_return",
		"unsupported_slice_or_string_return_uses_stack_fallback",
	)
	assertBackendCoverageRow(
		t,
		rows["aggregate_return"],
		"stack",
		"unsupported_aggregate_return",
		"unsupported_aggregate_return_uses_stack_fallback",
	)
	for _, name := range []string{"wide_call", "alloc_runtime", "branchy", "checked_get"} {
		assertBackendCoverageRow(t, rows[name], "register", "register_path", "machine_ir_linear_scan")
	}
	if rows["checked_get"].HotnessRank != 0 ||
		rows["checked_get"].HotnessSource != "not_in_benchmark_corpus" {
		t.Fatalf(
			"checked_get hotness = rank %d source %q, want explicit non-corpus marker",
			rows["checked_get"].HotnessRank,
			rows["checked_get"].HotnessSource,
		)
	}
}

func TestBackendCoverageStackSliceFallsThroughToControlFlowBlocker(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		kind ir.IRInstrKind
	}{
		{name: "stack_u8", kind: ir.IRStackSliceU8},
		{name: "stack_u16", kind: ir.IRStackSliceU16},
		{name: "stack_i32", kind: ir.IRStackSliceI32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
				Name:        tc.name,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 4},
					{Kind: tc.kind, Local: 0, ArgSlots: 4, Imm: 4, Name: "xs"},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRJmpIfZero, Label: 1},
					{Kind: ir.IRConstI32, Imm: 1},
					{Kind: ir.IRReturn},
					{Kind: ir.IRLabel, Label: 1},
					{Kind: ir.IRConstI32, Imm: 2},
					{Kind: ir.IRReturn},
				},
			}}})

			rows := backendRowsByFunction(report.Functions)
			assertBackendCoverageRow(
				t,
				rows[tc.name],
				"stack",
				"unsupported_control_flow",
				"unsupported_control_flow_uses_stack_fallback",
			)
		})
	}
}

func TestBackendCoverageIndexStoreFallsThroughToControlFlowBlocker(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		stackKind ir.IRInstrKind
		storeKind ir.IRInstrKind
	}{
		{name: "store_i32", stackKind: ir.IRStackSliceI32, storeKind: ir.IRIndexStoreI32},
		{name: "store_u8", stackKind: ir.IRStackSliceU8, storeKind: ir.IRIndexStoreU8},
		{name: "store_u16", stackKind: ir.IRStackSliceU16, storeKind: ir.IRIndexStoreU16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
				Name:        tc.name,
				LocalSlots:  2,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 4},
					{Kind: tc.stackKind, Local: 0, ArgSlots: 4, Imm: 4, Name: "xs"},
					{Kind: ir.IRLoadLocal, Local: 0},
					{Kind: ir.IRLoadLocal, Local: 1},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRConstI32, Imm: 7},
					{Kind: tc.storeKind},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRJmpIfZero, Label: 1},
					{Kind: ir.IRConstI32, Imm: 1},
					{Kind: ir.IRReturn},
					{Kind: ir.IRLabel, Label: 1},
					{Kind: ir.IRConstI32, Imm: 2},
					{Kind: ir.IRReturn},
				},
			}}})

			rows := backendRowsByFunction(report.Functions)
			assertBackendCoverageRow(
				t,
				rows[tc.name],
				"stack",
				"unsupported_control_flow",
				"unsupported_control_flow_uses_stack_fallback",
			)
		})
	}
}

func TestBackendReportLowersAllocationLoop(t *testing.T) {
	t.Parallel()
	assertNativeBackendCoverage(t, buildBackendReport(
		"linux-x64",
		&ir.IRProgram{Funcs: []ir.IRFunc{allocationLoopBenchmarkIRFuncForReport()}},
	))
}

func TestBackendCoverageRuntimeAllocationIRStillBlocksBeforeControlFlow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		kind ir.IRInstrKind
	}{
		{name: "heap_alloc", kind: ir.IRAllocBytes},
		{name: "make_slice_u8", kind: ir.IRMakeSliceU8},
		{name: "make_slice_u16", kind: ir.IRMakeSliceU16},
		{name: "make_slice_i32", kind: ir.IRMakeSliceI32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
				Name:        tc.name,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 4},
					{Kind: tc.kind},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRJmpIfZero, Label: 1},
					{Kind: ir.IRConstI32, Imm: 1},
					{Kind: ir.IRReturn},
					{Kind: ir.IRLabel, Label: 1},
					{Kind: ir.IRConstI32, Imm: 2},
					{Kind: ir.IRReturn},
				},
			}}})

			rows := backendRowsByFunction(report.Functions)
			assertBackendCoverageRow(
				t,
				rows[tc.name],
				"stack",
				"unsupported_effect_runtime_call",
				"unsupported_effect_runtime_call_uses_stack_fallback",
			)
		})
	}
}

func TestBackendCoverageRegionIslandIRUsesPreciseFallbackBeforeControlFlow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		kind    ir.IRInstrKind
		feature string
	}{
		{name: "island_new", kind: ir.IRIslandNew, feature: "island_allocator"},
		{name: "island_make_slice_u8", kind: ir.IRIslandMakeSliceU8, feature: "island_allocator"},
		{name: "island_make_slice_u16", kind: ir.IRIslandMakeSliceU16, feature: "island_allocator"},
		{name: "island_make_slice_i32", kind: ir.IRIslandMakeSliceI32, feature: "island_allocator"},
		{name: "island_free", kind: ir.IRIslandFree, feature: "island_allocator"},
		{name: "island_reset", kind: ir.IRIslandReset, feature: "island_allocator"},
		{name: "region_enter", kind: ir.IRRegionEnter, feature: "region_allocator"},
		{name: "region_make_slice_u8", kind: ir.IRRegionMakeSliceU8, feature: "region_allocator"},
		{name: "region_make_slice_u16", kind: ir.IRRegionMakeSliceU16, feature: "region_allocator"},
		{name: "region_make_slice_i32", kind: ir.IRRegionMakeSliceI32, feature: "region_allocator"},
		{name: "region_reset", kind: ir.IRRegionReset, feature: "region_allocator"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
				Name:        tc.name,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 4},
					{Kind: tc.kind},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRJmpIfZero, Label: 1},
					{Kind: ir.IRConstI32, Imm: 1},
					{Kind: ir.IRReturn},
					{Kind: ir.IRLabel, Label: 1},
					{Kind: ir.IRConstI32, Imm: 2},
					{Kind: ir.IRReturn},
				},
			}}})

			rows := backendRowsByFunction(report.Functions)
			row := rows[tc.name]
			assertBackendCoverageRow(
				t,
				row,
				"stack",
				"unsupported_island_domain_primitive",
				"unsupported_island_domain_primitive_uses_stack_fallback",
			)
			if row.Detail != fmt.Sprintf("ir_kind=%d", tc.kind) {
				t.Fatalf("%s detail = %q, want ir_kind=%d", tc.name, row.Detail, tc.kind)
			}
			assertRuntimeFeatureEvidenceMarker(
				t,
				row.RuntimeFeatureEvidenceClass,
				row.RuntimeFeatureEvidenceMethod,
			)
			assertStringSliceEqual(
				t,
				tc.name+" runtime_features_required",
				row.RuntimeFeaturesRequired,
				[]string{tc.feature},
			)
			assertStringSliceEqual(
				t,
				tc.name+" runtime_features_linked",
				row.RuntimeFeaturesLinked,
				[]string{tc.feature},
			)
			assertStringSliceEqual(
				t,
				tc.name+" runtime_features_initialized",
				row.RuntimeFeaturesInitialized,
				[]string{tc.feature},
			)
		})
	}
}

func TestBackendCoverageSummaryCountsRowsAndCategories(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "add",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "slice_return",
			ReturnSlots: 2,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRReturn},
			},
		},
	}})
	if report.Summary.FunctionCount != 2 || report.Summary.RegisterPath != 1 ||
		report.Summary.StackFallback != 1 {
		t.Fatalf(
			"backend summary = %+v, want one register row and one stack fallback row",
			report.Summary,
		)
	}
	if report.Summary.Categories["register_path"] != 1 ||
		report.Summary.Categories["unsupported_slice_string_return"] != 1 {
		t.Fatalf(
			("backend summary categories = %+v, want register_path and " +
				"unsupported_slice_string_return counts"),
			report.Summary.Categories,
		)
	}
	if report.Summary.HotnessSource != "benchmark-corpus-static-map" {
		t.Fatalf(
			"backend summary hotness source = %q, want benchmark corpus source marker",
			report.Summary.HotnessSource,
		)
	}
}

func TestBackendReportRuntimeFeaturesAreEmptyForSimpleScalar(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "add",
		ParamSlots:  2,
		LocalSlots:  2,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRReturn},
		},
	}}})

	assertRuntimeFeatureEvidenceMarker(
		t,
		report.Summary.RuntimeFeatureEvidenceClass,
		report.Summary.RuntimeFeatureEvidenceMethod,
	)
	assertStringSliceEqual(
		t,
		"summary runtime_features_required",
		report.Summary.RuntimeFeaturesRequired,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"summary runtime_features_linked",
		report.Summary.RuntimeFeaturesLinked,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"summary runtime_features_initialized",
		report.Summary.RuntimeFeaturesInitialized,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"summary runtime_lazy_init_blockers",
		report.Summary.RuntimeLazyInitBlockers,
		[]string{},
	)

	rows := backendRowsByFunction(report.Functions)
	row := rows["add"]
	assertRuntimeFeatureEvidenceMarker(
		t,
		row.RuntimeFeatureEvidenceClass,
		row.RuntimeFeatureEvidenceMethod,
	)
	assertStringSliceEqual(
		t,
		"add runtime_features_required",
		row.RuntimeFeaturesRequired,
		[]string{},
	)
	assertStringSliceEqual(t, "add runtime_features_linked", row.RuntimeFeaturesLinked, []string{})
	assertStringSliceEqual(
		t,
		"add runtime_features_initialized",
		row.RuntimeFeaturesInitialized,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"add runtime_lazy_init_blockers",
		row.RuntimeLazyInitBlockers,
		[]string{},
	)
}

func TestBackendReportRuntimeFeaturesClassifyHeapActorTaskAndUnknownRuntime(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "heap_alloc",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 8},
				{Kind: ir.IRAllocBytes},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "actor_send",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "__tetra_actor_send_i32", ArgSlots: 2, RetSlots: 1},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "task_spawn",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "__tetra_task_spawn_i32", ArgSlots: 1, RetSlots: 1},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "future_runtime",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "__tetra_future_runtime_probe", ArgSlots: 0, RetSlots: 1},
				{Kind: ir.IRReturn},
			},
		},
	}})

	assertStringSliceEqual(
		t,
		"summary runtime_features_required",
		report.Summary.RuntimeFeaturesRequired,
		[]string{"actor_runtime", "heap_runtime", "task_runtime", "unknown_runtime"},
	)
	assertStringSliceEqual(
		t,
		"summary runtime_features_linked",
		report.Summary.RuntimeFeaturesLinked,
		[]string{"actor_runtime", "heap_runtime", "task_runtime"},
	)
	assertStringSliceEqual(
		t,
		"summary runtime_features_initialized",
		report.Summary.RuntimeFeaturesInitialized,
		[]string{"actor_runtime", "heap_runtime", "task_runtime"},
	)
	assertStringSliceEqual(
		t,
		"summary runtime_lazy_init_blockers",
		report.Summary.RuntimeLazyInitBlockers,
		[]string{"unknown_runtime_call:__tetra_future_runtime_probe"},
	)

	rows := backendRowsByFunction(report.Functions)
	assertStringSliceEqual(
		t,
		"heap_alloc runtime_features_required",
		rows["heap_alloc"].RuntimeFeaturesRequired,
		[]string{"heap_runtime"},
	)
	assertStringSliceEqual(
		t,
		"actor_send runtime_features_required",
		rows["actor_send"].RuntimeFeaturesRequired,
		[]string{"actor_runtime"},
	)
	assertStringSliceEqual(
		t,
		"task_spawn runtime_features_required",
		rows["task_spawn"].RuntimeFeaturesRequired,
		[]string{"task_runtime"},
	)
	assertStringSliceEqual(
		t,
		"future_runtime runtime_features_required",
		rows["future_runtime"].RuntimeFeaturesRequired,
		[]string{"unknown_runtime"},
	)
	assertStringSliceEqual(
		t,
		"future_runtime runtime_features_linked",
		rows["future_runtime"].RuntimeFeaturesLinked,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"future_runtime runtime_lazy_init_blockers",
		rows["future_runtime"].RuntimeLazyInitBlockers,
		[]string{"unknown_runtime_call:__tetra_future_runtime_probe"},
	)
}

func TestBackendReportRuntimeObjectPlanEvidenceForSimpleProgram(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredProgram(t, `
func main() -> Int:
    return 0
`)
	report := buildBackendReport("linux-x64", irProg)
	if err := annotateBackendReportRuntimeObjectPlan(
		&report,
		"linux-x64",
		checked,
		BuildOptions{},
	); err != nil {
		t.Fatalf("annotateBackendReportRuntimeObjectPlan: %v", err)
	}

	plan := report.Summary.RuntimeObjectPlan
	assertRuntimeObjectEvidenceMarker(t, plan)
	if plan.RuntimeUsed || plan.RuntimeObjectLinked || plan.RuntimeObjectInitialized {
		t.Fatalf("runtime object plan = %+v, want no runtime object for simple program", plan)
	}
	assertStringSliceEqual(
		t,
		"simple runtime_object_features_required",
		plan.RuntimeObjectFeaturesRequired,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"simple runtime_object_features_linked",
		plan.RuntimeObjectFeaturesLinked,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"simple runtime_object_features_initialized",
		plan.RuntimeObjectFeaturesInitialized,
		[]string{},
	)
	assertStringSliceEqual(
		t,
		"simple runtime_object_lazy_init_blockers",
		plan.RuntimeObjectLazyInitBlockers,
		[]string{},
	)
}

func TestBackendReportRuntimeObjectPlanEvidenceForTaskRuntime(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredProgram(t, `
func worker() -> Int:
    return 41

func main() -> Int
uses runtime:
    let task: task.i32 = core.task_spawn_i32("worker")
    return core.task_join_i32(task)
`)
	report := buildBackendReport("linux-x64", irProg)
	if err := annotateBackendReportRuntimeObjectPlan(
		&report,
		"linux-x64",
		checked,
		BuildOptions{},
	); err != nil {
		t.Fatalf("annotateBackendReportRuntimeObjectPlan: %v", err)
	}

	plan := report.Summary.RuntimeObjectPlan
	assertRuntimeObjectEvidenceMarker(t, plan)
	if !plan.RuntimeUsed || !plan.RuntimeObjectLinked || !plan.RuntimeObjectInitialized {
		t.Fatalf("runtime object plan = %+v, want linked/initialized task runtime object", plan)
	}
	assertStringSliceEqual(
		t,
		"task runtime_object_features_required",
		plan.RuntimeObjectFeaturesRequired,
		[]string{"task_runtime"},
	)
	assertStringSliceEqual(
		t,
		"task runtime_object_features_linked",
		plan.RuntimeObjectFeaturesLinked,
		[]string{"task_runtime"},
	)
	assertStringSliceEqual(
		t,
		"task runtime_object_features_initialized",
		plan.RuntimeObjectFeaturesInitialized,
		[]string{"task_runtime"},
	)
	assertStringSliceEqual(
		t,
		"task runtime_object_lazy_init_blockers",
		plan.RuntimeObjectLazyInitBlockers,
		[]string{},
	)
}

func TestBackendMachineReportsRequireSSAVerifiedPath(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "add",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "sum",
			ParamSlots:  2,
			LocalSlots:  4,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRStoreLocal, Local: 2},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRStoreLocal, Local: 3},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRCmpLtI32},
				{Kind: ir.IRJmpIfZero, Label: 2},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRIndexLoadI32Unchecked, ProofID: "proof:while:test"},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRStoreLocal, Local: 2},
				{Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRStoreLocal, Local: 3},
				{Kind: ir.IRJmp, Label: 1},
				{Kind: ir.IRLabel, Label: 2},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRReturn},
			},
		},
	}})
	if len(report.MachineFunctions) != 2 {
		t.Fatalf(
			"machine reports = %d, want add and slice sum paths: %+v",
			len(report.MachineFunctions),
			report.MachineFunctions,
		)
	}
	for _, row := range report.MachineFunctions {
		if !row.SSAVerified || row.SSAPath != "native-ssa" {
			t.Fatalf(
				"machine report %s SSA gate = verified:%v path:%q, want verified native SSA",
				row.Function,
				row.SSAVerified,
				row.SSAPath,
			)
		}
	}
}

func TestBackendMachineReportIncludesDivModInstructionSelection(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "div_mod",
		ParamSlots:  2,
		LocalSlots:  2,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRDivI32},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRModI32},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRReturn},
		},
	}}})
	rows := backendRowsByFunction(report.Functions)
	assertBackendCoverageRow(
		t,
		rows["div_mod"],
		"register",
		"register_path",
		"machine_ir_linear_scan",
	)
	if len(report.MachineFunctions) != 1 {
		t.Fatalf("machine reports = %+v, want div_mod machine report", report.MachineFunctions)
	}
	machineRow := report.MachineFunctions[0]
	for _, want := range []string{"div", "mod"} {
		if !containsReportString(machineRow.InstructionSelection, want) {
			t.Fatalf("instruction selection = %+v, want %s", machineRow.InstructionSelection, want)
		}
	}
	if machineRow.Validation.StackChurnOps != 0 ||
		machineRow.Validation.MachineVerifier != "pass" ||
		machineRow.Validation.AllocationVerifier != "pass" {
		t.Fatalf(
			"machine validation = %+v, want verifier pass and no push/pop stack churn",
			machineRow.Validation,
		)
	}
}

func TestBackendReportIncludesMultiSlotReturnABIBoundary(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "add",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name: "slice_header_return", ReturnSlots: 2,
			Instrs: []ir.IRInstr{{Kind: ir.IRConstI64}, {Kind: ir.IRConstI32}, {Kind: ir.IRReturn}},
		},
		{
			Name: "aggregate_return", ReturnSlots: 11,
			Instrs: makeReturnConstants(11),
		},
	}})
	rows := backendRowsByFunction(report.Functions)
	if rows["add"].ABI.MultiSlotReturnPolicy != "register_return" ||
		rows["add"].ABI.ReturnSlots != 1 {
		t.Fatalf("add ABI boundary = %+v, want single-slot register return", rows["add"].ABI)
	}
	if rows["slice_header_return"].ABI.MultiSlotReturnPolicy != "register_return" {
		t.Fatalf("slice return ABI = %+v", rows["slice_header_return"].ABI)
	}
	if rows["aggregate_return"].ABI.MultiSlotReturnPolicy != "caller_return_buffer" {
		t.Fatalf("aggregate return ABI = %+v", rows["aggregate_return"].ABI)
	}
	assertNativeBackendCoverage(t, report)
}

func makeReturnConstants(slots int) []ir.IRInstr {
	code := make([]ir.IRInstr, slots+1)
	for i := range slots {
		code[i] = ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i)}
	}
	code[slots] = ir.IRInstr{Kind: ir.IRReturn}
	return code
}

func TestBackendCoverageSummaryCountsAllOrdinaryNativeFunctions(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		scalarCorpusFunc("response_cost", ir.IRAddI32),
		scalarCorpusFunc("flip_count", ir.IRMulI32),
		scalarCorpusFunc("safe_pair", ir.IRSubI32),
		{
			Name:        "branch",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRJmpIfZero, Label: 1},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRReturn},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRConstI32, Imm: 2},
				{Kind: ir.IRReturn},
			},
		},
	}})

	corpus := report.Summary.OrdinaryCorpus
	if corpus.FunctionCount != 4 || corpus.RegisterPath != 4 || corpus.StackFallback != 0 {
		t.Fatalf("ordinary corpus summary = %+v, want four native allocations", corpus)
	}
	assertNativeBackendCoverage(t, report)
}

func TestBackendReportBoundsMultiSlotHeaderAndAggregateBoundaryEvidence(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "simple_pair_return",
			ReturnSlots: 2,
			Instrs:      []ir.IRInstr{{Kind: ir.IRReturn}},
		},
		{
			Name:        "string_header_return",
			ReturnSlots: 2,
			Instrs:      []ir.IRInstr{{Kind: ir.IRReturn}},
		},
		{
			Name:        "aggregate_return",
			ReturnSlots: 3,
			Instrs:      []ir.IRInstr{{Kind: ir.IRReturn}},
		},
		{
			Name:        "call_returns_header",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "string_header_return", ArgSlots: 0, RetSlots: 2},
				{Kind: ir.IRReturn},
			},
		},
	}})
	rows := backendRowsByFunction(report.Functions)

	for _, name := range []string{"simple_pair_return", "string_header_return"} {
		row := rows[name]
		assertBackendCoverageRow(
			t,
			row,
			"stack",
			"unsupported_slice_string_return",
			"unsupported_slice_or_string_return_uses_stack_fallback",
		)
		if row.ABI.ValueClass != "unverified_header_or_pair" ||
			row.ABI.BoundaryStatus != "stack_fallback_until_multi_slot_abi_verified" {
			t.Fatalf(
				"%s ABI boundary = %+v, want bounded unverified header-or-pair stack fallback",
				name,
				row.ABI,
			)
		}
	}
	if rows["aggregate_return"].ABI.ValueClass != "unverified_aggregate" ||
		rows["aggregate_return"].ABI.BoundaryStatus != "stack_fallback_until_multi_slot_abi_verified" {
		t.Fatalf(
			"aggregate ABI boundary = %+v, want bounded aggregate stack fallback",
			rows["aggregate_return"].ABI,
		)
	}
	if rows["call_returns_header"].ABI.ValueClass != "callee_multi_slot_return_unverified" ||
		rows["call_returns_header"].ABI.BoundaryStatus != "stack_fallback_until_multi_slot_abi_verified" {
		t.Fatalf(
			"call multi-slot ABI boundary = %+v, want bounded callee multi-slot fallback",
			rows["call_returns_header"].ABI,
		)
	}
	if report.Summary.ABIBoundaries.MultiSlotReturnStackFallback != 3 ||
		report.Summary.ABIBoundaries.CallMultiSlotReturnStackFallback != 1 ||
		report.Summary.ABIBoundaries.ValueClasses["unverified_header_or_pair"] != 2 ||
		report.Summary.ABIBoundaries.ValueClasses["unverified_aggregate"] != 1 {
		t.Fatalf(
			"ABI boundary summary = %+v, want bounded multi-slot/header/aggregate evidence",
			report.Summary.ABIBoundaries,
		)
	}
}
