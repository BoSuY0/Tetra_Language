package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/tests/testkit"
)

func TestBackendMachineReportValidatesCallClobbersAndSpillReloadEvidence(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "apply",
		ParamSlots:  1,
		LocalSlots:  1,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRCall, Name: "callee", ArgSlots: 1, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}}})
	if len(report.MachineFunctions) != 1 {
		t.Fatalf("machine reports = %+v, want call machine report", report.MachineFunctions)
	}
	callRow := report.MachineFunctions[0]
	if callRow.Validation.CallClobbers != "validated" ||
		callRow.Validation.SpillReload != "validated_no_spills" ||
		!containsReportString(callRow.InstructionSelection, "call") {
		t.Fatalf(
			"call validation = %+v selection=%+v, want clobbers validated and no spills",
			callRow.Validation,
			callRow.InstructionSelection,
		)
	}

	spillFn := machine.Function{
		Name:   "spill_reload_evidence",
		Target: "test",
		Params: []machine.VReg{"a"},
		Blocks: []machine.Block{{
			Name: "entry",
			Instrs: []machine.Instr{
				{Op: machine.OpSpill, Uses: []machine.VReg{"a"}, Imm: 0},
				{Op: machine.OpReload, Defs: []machine.VReg{"b"}, Imm: 0},
				{Op: machine.OpReturn, Uses: []machine.VReg{"b"}},
			},
		}},
	}
	spillRow, ok := buildMachineBackendFunctionReport(
		spillFn,
		"machine-ir-spill-reload-evidence",
		machine.LinuxX64CallerSaved(),
		true,
	)
	if !ok {
		t.Fatalf("buildMachineBackendFunctionReport did not accept spill/reload evidence function")
	}
	if spillRow.Validation.SpillReload != "validated_spill_reload_ops" ||
		spillRow.Validation.CallClobbers != "not_applicable" ||
		spillRow.Validation.MachineVerifier != "pass" ||
		spillRow.Validation.AllocationVerifier != "pass" {
		t.Fatalf(
			"spill/reload validation = %+v, want explicit spill/reload validation evidence",
			spillRow.Validation,
		)
	}
}

func TestBoundsAndProofReportsRemoveSliceSumProofTaggedStore(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredProgram(t, `
func slice_sum(xs: inout []i32) -> Int
uses mem:
    var i: Int = 0
    while i < xs.len:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    var r: Int = 0
    while r < 64:
        i = 0
        while i < xs.len:
            total = total + xs[i]
            i = i + 1
        r = r + 1
    if total > 0:
        return 0
    return 1

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4096)
    return slice_sum(xs)
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 2 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"slice_sum bounds totals = removed:%d left:%d, want removed:2 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	if len(bounds.Functions) != 1 || bounds.Functions[0].Removed != 2 ||
		bounds.Functions[0].Left != 0 {
		t.Fatalf("slice_sum bounds row = %+v, want one row removed:2 left:0", bounds.Functions)
	}
	storeSite := findBoundsSiteByKind(t, bounds, "i32.store")
	if !storeSite.Removed || storeSite.ProofID == "" ||
		storeSite.Reason != "removed_by_while_range" {
		t.Fatalf("slice_sum store site = %+v, want removed proof-tagged while range", storeSite)
	}
	loadSite := findBoundsSiteByKind(t, bounds, "i32.load")
	if !loadSite.Removed || loadSite.ProofID == "" || loadSite.Reason != "removed_by_while_range" {
		t.Fatalf(
			"slice_sum load site = %+v, want preserved removed proof-tagged while range",
			loadSite,
		)
	}

	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	if !proofEvidenceDominates(proof.Proofs, storeSite.ProofID, "bounds_check op") {
		t.Fatalf(
			"slice_sum store proof %q missing bounds_check dominance evidence: %+v",
			storeSite.ProofID,
			proof.Proofs,
		)
	}
	if !proofEvidenceDominates(proof.Proofs, loadSite.ProofID, "bounds_check op") {
		t.Fatalf(
			"slice_sum load proof %q missing existing bounds_check dominance evidence: %+v",
			loadSite.ProofID,
			proof.Proofs,
		)
	}
}

func TestNumericSliceRangeChecksMatchTheSavedLength(t *testing.T) {
	checked, irProg := checkedAndLoweredFileProgram(t, `
module range_cases

func sum(samples: []i32) -> Int uses mem:
    var total = 0
    for i in 0..<samples.len:
        total += samples[i]
    return total

func mutable_header(samples: []i32) -> Int uses mem:
    var total = 0
    var current = samples
    for j in 0..<current.len:
        total += current[j]
    return total

func main() -> Int uses alloc, mem:
    let samples = core.make_i32(3)
    return sum(samples)
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 1 || bounds.Totals.Left != 1 {
		t.Fatalf("want one proved access and one access with a mutable header: %+v", bounds)
	}
	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatal(err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	for _, row := range bounds.Functions {
		if row.Function != "range_cases.sum" || len(row.Sites) != 1 {
			continue
		}
		site := row.Sites[0]
		if !site.Removed || !strings.HasPrefix(site.ProofID, "proof:for-index:") ||
			!proofEvidenceDominates(proof.Proofs, site.ProofID, "bounds_check op") {
			t.Fatalf("immutable slice range lost its dominating proof: %+v", site)
		}
		return
	}
	t.Fatal("missing immutable slice range access")
}

func TestP50BoundsAndProofReportsRemoveHashLookupCallBoundaryLoads(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredFileProgram(t, `
module p25.hash_table

func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

pub func main() -> Int
uses alloc, mem:
    let n: Int = 256
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(n)
    return lookup(keys, values, n, 7)
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 2 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"hash lookup bounds totals = removed:%d left:%d, want removed:2 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	var lookupRow boundsFunctionRow
	for _, row := range bounds.Functions {
		if row.Function == "p25.hash_table.lookup" {
			lookupRow = row
			break
		}
	}
	if lookupRow.Function == "" || lookupRow.Removed != 2 || lookupRow.Left != 0 {
		t.Fatalf(
			"hash lookup bounds row = %+v, rows=%+v; want removed:2 left:0",
			lookupRow,
			bounds.Functions,
		)
	}
	if len(lookupRow.Sites) != 2 {
		t.Fatalf("hash lookup sites = %+v, want two removed load sites", lookupRow.Sites)
	}
	for _, site := range lookupRow.Sites {
		if !site.Removed || site.Kind != "i32.load" ||
			!strings.HasPrefix(site.ProofID, "proof:call-boundary:i:") ||
			site.Reason != "removed_by_call_boundary_range" {
			t.Fatalf("hash lookup bounds site = %+v, want removed call-boundary load", site)
		}
	}

	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	for _, site := range lookupRow.Sites {
		if !proofEvidenceDominates(proof.Proofs, site.ProofID, "bounds_check op") {
			t.Fatalf(
				"hash lookup proof %q missing bounds_check dominance evidence: %+v",
				site.ProofID,
				proof.Proofs,
			)
		}
	}
}

func TestP55BoundsAndProofReportsRemoveAllocationLiteralZeroStoreLoad(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredFileProgram(t, `
module p25.allocation

func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(32)
    xs[0] = 7
    return xs[0] - 7
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 2 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"allocation_tetra bounds totals = removed:%d left:%d, want removed:2 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	if len(bounds.Functions) != 1 || bounds.Functions[0].Function != "p25.allocation.main" ||
		bounds.Functions[0].Removed != 2 ||
		bounds.Functions[0].Left != 0 {
		t.Fatalf(
			"allocation_tetra bounds row = %+v, want p25.allocation.main removed:2 left:0",
			bounds.Functions,
		)
	}
	storeSite := findBoundsSiteByKind(t, bounds, "i32.store")
	if !storeSite.Removed ||
		!strings.HasPrefix(storeSite.ProofID, "proof:allocation-zero:literal0:xs:") ||
		storeSite.Reason != "removed_by_allocation_literal_zero_length" {
		t.Fatalf(
			"allocation_tetra store site = %+v, want removed allocation literal-zero proof",
			storeSite,
		)
	}
	loadSite := findBoundsSiteByKind(t, bounds, "i32.load")
	if !loadSite.Removed ||
		!strings.HasPrefix(loadSite.ProofID, "proof:allocation-zero:literal0:xs:") ||
		loadSite.Reason != "removed_by_allocation_literal_zero_length" {
		t.Fatalf(
			"allocation_tetra load site = %+v, want removed allocation literal-zero proof",
			loadSite,
		)
	}

	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	if !proofEvidenceDominates(proof.Proofs, storeSite.ProofID, "bounds_check op") {
		t.Fatalf(
			"allocation_tetra store proof %q missing bounds_check dominance evidence: %+v",
			storeSite.ProofID,
			proof.Proofs,
		)
	}
	if !proofEvidenceDominates(proof.Proofs, loadSite.ProofID, "bounds_check op") {
		t.Fatalf(
			"allocation_tetra load proof %q missing bounds_check dominance evidence: %+v",
			loadSite.ProofID,
			proof.Proofs,
		)
	}
}

func TestP58BoundsAndProofReportsRemoveRegionIslandLiteralZeroStoreLoad(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredFileProgram(t, `
module p25.region_island_allocation

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(256)
        var xs: []i32 = core.island_make_i32(isl, 16)
        xs[0] = 7
        return xs[0] - 7
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 2 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"region_island_allocation bounds totals = removed:%d left:%d, want removed:2 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	if len(bounds.Functions) != 1 ||
		bounds.Functions[0].Function != "p25.region_island_allocation.main" ||
		bounds.Functions[0].Removed != 2 ||
		bounds.Functions[0].Left != 0 {
		t.Fatalf(
			("region_island_allocation bounds row = %+v, want " +
				"p25.region_island_allocation.main removed:2 left:0"),
			bounds.Functions,
		)
	}
	storeSite := findBoundsSiteByKind(t, bounds, "i32.store")
	if !storeSite.Removed ||
		!strings.HasPrefix(storeSite.ProofID, "proof:allocation-zero:literal0:xs:") ||
		storeSite.Reason != "removed_by_allocation_literal_zero_length" {
		t.Fatalf(
			"region_island_allocation store site = %+v, want removed allocation literal-zero proof",
			storeSite,
		)
	}
	loadSite := findBoundsSiteByKind(t, bounds, "i32.load")
	if !loadSite.Removed ||
		!strings.HasPrefix(loadSite.ProofID, "proof:allocation-zero:literal0:xs:") ||
		loadSite.Reason != "removed_by_allocation_literal_zero_length" {
		t.Fatalf(
			"region_island_allocation load site = %+v, want removed allocation literal-zero proof",
			loadSite,
		)
	}

	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	if !proofEvidenceDominates(proof.Proofs, storeSite.ProofID, "bounds_check op") {
		t.Fatalf(
			"region_island_allocation store proof %q missing bounds_check dominance evidence: %+v",
			storeSite.ProofID,
			proof.Proofs,
		)
	}
	if !proofEvidenceDominates(proof.Proofs, loadSite.ProofID, "bounds_check op") {
		t.Fatalf(
			"region_island_allocation load proof %q missing bounds_check dominance evidence: %+v",
			loadSite.ProofID,
			proof.Proofs,
		)
	}

	backend := buildBackendReport("linux-x64", irProg)
	rows := backendRowsByFunction(backend.Functions)
	mainRow := rows["p25.region_island_allocation.main"]
	if mainRow.BackendPath != "stack" ||
		mainRow.Category != "unsupported_island_domain_primitive" ||
		mainRow.Reason != "unsupported_island_domain_primitive_uses_stack_fallback" {
		t.Fatalf(
			"region_island_allocation backend row = %+v, want explicit island fallback",
			mainRow,
		)
	}
}

func TestP110BackendReportKeepsCanonicalRegionIslandMainFailClosed(t *testing.T) {
	t.Parallel()
	_, irProg := checkedAndLoweredFileProgram(t, `
module p25.region_island_allocation

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(256)
        var xs: []i32 = core.island_make_i32(isl, 16)
        xs[0] = 7
        return xs[0] - 7
`)
	report := buildBackendReport("linux-x64", irProg)
	rows := backendRowsByFunction(report.Functions)
	mainRow := rows["p25.region_island_allocation.main"]
	if mainRow.BackendPath != "stack" ||
		mainRow.Category != "unsupported_island_domain_primitive" ||
		mainRow.Reason != "unsupported_island_domain_primitive_uses_stack_fallback" {
		t.Fatalf(
			"region_island_allocation backend row = %+v, want explicit island fallback",
			mainRow,
		)
	}
	if report.Summary.FunctionCount != 1 || report.Summary.RegisterPath != 0 ||
		report.Summary.StackFallback != 1 ||
		report.Summary.Categories["unsupported_island_domain_primitive"] != 1 {
		t.Fatalf(
			"region_island_allocation backend summary = %+v, want one explicit fallback",
			report.Summary,
		)
	}
	if len(report.MachineFunctions) != 0 {
		t.Fatalf(
			"region_island_allocation machine rows = %+v, want no fabricated register path",
			report.MachineFunctions,
		)
	}
	assertStringSliceEqual(
		t,
		"region_island_allocation runtime_features_required",
		mainRow.RuntimeFeaturesRequired,
		[]string{"island_allocator"},
	)
}

func TestP63BoundsAndProofReportsRemoveJsonWriteMessageObjectStores(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredFileProgram(t, `
module p25.json_parse_stringify

func write_message_object(dst: inout []u8) -> Int
uses mem:
    dst[0] = 123
    dst[1] = 34
    dst[2] = 109
    dst[3] = 101
    dst[4] = 115
    dst[5] = 115
    dst[6] = 97
    dst[7] = 103
    dst[8] = 101
    dst[9] = 34
    dst[10] = 58
    dst[11] = 34
    dst[12] = 72
    dst[13] = 101
    dst[14] = 108
    dst[15] = 108
    dst[16] = 111
    dst[17] = 44
    dst[18] = 32
    dst[19] = 87
    dst[20] = 111
    dst[21] = 114
    dst[22] = 108
    dst[23] = 100
    dst[24] = 33
    dst[25] = 34
    dst[26] = 125
    return 27

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(128)
    return write_message_object(buf) - 27
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 27 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"json helper bounds totals = removed:%d left:%d, want removed:27 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	var helperRow boundsFunctionRow
	for _, row := range bounds.Functions {
		if row.Function == "p25.json_parse_stringify.write_message_object" {
			helperRow = row
			break
		}
	}
	if helperRow.Function == "" || helperRow.Removed != 27 || helperRow.Left != 0 {
		t.Fatalf(
			"json helper bounds row = %+v, rows=%+v; want removed:27 left:0",
			helperRow,
			bounds.Functions,
		)
	}
	if len(helperRow.Sites) != 27 {
		t.Fatalf("json helper sites = %+v, want 27 removed store sites", helperRow.Sites)
	}
	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	for _, site := range helperRow.Sites {
		if !site.Removed ||
			site.Kind != "u8.store" ||
			!strings.HasPrefix(site.ProofID, "proof:helper-summary:") ||
			site.Reason != "removed_by_helper_summary_range" {
			t.Fatalf("json helper bounds site = %+v, want removed helper-summary u8.store", site)
		}
		if !proofEvidenceDominates(proof.Proofs, site.ProofID, "bounds_check op") {
			t.Fatalf(
				"json helper proof %q missing bounds_check dominance evidence: %+v",
				site.ProofID,
				proof.Proofs,
			)
		}
	}
}

func TestP65BoundsAndProofReportsRemovePostgreSQLHelperOffsetAccesses(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredFileProgram(t, `
module p25.postgresql_single_multiple_update

func frame_data_row() -> Int:
    return 68

func frame_payload_start(offset: Int) -> Int:
    return offset + 5

func frame_type_at(src: []u8, offset: Int) -> Int
uses mem:
    return src[offset]

func write_i32_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 16777216) % 256
    dst[start + 1] = (value / 65536) % 256
    dst[start + 2] = (value / 256) % 256
    dst[start + 3] = value % 256
    return start + 4

func write_i16_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 256) % 256
    dst[start + 1] = value % 256
    return start + 2

pub func main() -> Int
uses alloc, mem:
    var frame: []u8 = core.make_u8(64)
    frame[0] = frame_data_row()
    var pos: Int = write_i32_be_at(frame, 1, 12)
    pos = write_i16_be_at(frame, pos, 2)
    return frame_type_at(frame, 0) + frame_payload_start(0) + pos - 79
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 8 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"postgresql helper-offset bounds totals = removed:%d left:%d, want removed:8 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	rows := map[string]boundsFunctionRow{}
	for _, row := range bounds.Functions {
		rows[row.Function] = row
	}
	expected := map[string]struct {
		removed int
		kind    string
	}{
		"p25.postgresql_single_multiple_update.frame_type_at":   {removed: 1, kind: "u8.load"},
		"p25.postgresql_single_multiple_update.write_i32_be_at": {removed: 4, kind: "u8.store"},
		"p25.postgresql_single_multiple_update.write_i16_be_at": {removed: 2, kind: "u8.store"},
		"p25.postgresql_single_multiple_update.main":            {removed: 1, kind: "u8.store"},
	}
	for fnName, want := range expected {
		row := rows[fnName]
		if row.Function == "" || row.Removed != want.removed || row.Left != 0 ||
			len(row.Sites) != want.removed {
			t.Fatalf(
				"%s bounds row = %+v, want removed:%d left:0 sites:%d",
				fnName,
				row,
				want.removed,
				want.removed,
			)
		}
	}

	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	for fnName, row := range rows {
		for _, site := range row.Sites {
			switch fnName {
			case "p25.postgresql_single_multiple_update.frame_type_at",
				"p25.postgresql_single_multiple_update.write_i32_be_at",
				"p25.postgresql_single_multiple_update.write_i16_be_at":
				if !site.Removed ||
					!strings.HasPrefix(site.ProofID, "proof:helper-offset:") ||
					site.Reason != "removed_by_helper_offset_range" {
					t.Fatalf(
						"postgresql helper-offset bounds site = %+v, want removed helper-offset",
						site,
					)
				}
				if !proofEvidenceDominates(proof.Proofs, site.ProofID, "bounds_check op") {
					t.Fatalf(
						"postgresql helper-offset proof %q missing bounds_check dominance evidence: %+v",
						site.ProofID,
						proof.Proofs,
					)
				}
			case "p25.postgresql_single_multiple_update.main":
				if !site.Removed ||
					!strings.HasPrefix(site.ProofID, "proof:allocation-zero:") ||
					site.Reason != "removed_by_allocation_literal_zero_length" {
					t.Fatalf(
						"postgresql allocation-zero bounds site = %+v, want retained allocation-zero proof",
						site,
					)
				}
			}
		}
	}
}

func TestBackendReportLowersIndexedByteRead(t *testing.T) {
	t.Parallel()
	_, irProg := checkedAndLoweredFileProgram(t, `
module p25.postgresql_single_multiple_update

func frame_data_row() -> Int:
    return 68

func frame_payload_start(offset: Int) -> Int:
    return offset + 5

func frame_type_at(src: []u8, offset: Int) -> Int
uses mem:
    return src[offset]

func write_i32_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 16777216) % 256
    dst[start + 1] = (value / 65536) % 256
    dst[start + 2] = (value / 256) % 256
    dst[start + 3] = value % 256
    return start + 4

func write_i16_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 256) % 256
    dst[start + 1] = value % 256
    return start + 2

func main() -> Int
uses alloc, mem:
    var frame: []u8 = core.make_u8(64)
    frame[0] = frame_data_row()
    var pos: Int = write_i32_be_at(frame, 1, 12)
    pos = write_i16_be_at(frame, pos, 2)
    return frame_type_at(frame, 0) + frame_payload_start(0) + pos - 79
`)
	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", irProg))
}

func TestBackendReportLowersInoutWriters(t *testing.T) {
	t.Parallel()
	_, irProg := checkedAndLoweredFileProgram(t, `
module p25.postgresql_single_multiple_update

func frame_data_row() -> Int:
    return 68

func frame_payload_start(offset: Int) -> Int:
    return offset + 5

func frame_type_at(src: []u8, offset: Int) -> Int
uses mem:
    return src[offset]

func write_i32_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 16777216) % 256
    dst[start + 1] = (value / 65536) % 256
    dst[start + 2] = (value / 256) % 256
    dst[start + 3] = value % 256
    return start + 4

func write_i16_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 256) % 256
    dst[start + 1] = value % 256
    return start + 2

func main() -> Int
uses alloc, mem:
    var frame: []u8 = core.make_u8(64)
    frame[0] = frame_data_row()
    var pos: Int = write_i32_be_at(frame, 1, 12)
    pos = write_i16_be_at(frame, pos, 2)
    return frame_type_at(frame, 0) + frame_payload_start(0) + pos - 79
`)
	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", irProg))
}

func TestBackendReportLowersByteWriters(t *testing.T) {
	t.Parallel()
	_, jsonIR := checkedAndLoweredFileProgram(t, `
module p25.json_parse_stringify

func write_message_object(dst: inout []u8) -> Int
uses mem:
    dst[0] = 123
    dst[1] = 34
    dst[2] = 109
    dst[3] = 101
    dst[4] = 115
    dst[5] = 115
    dst[6] = 97
    dst[7] = 103
    dst[8] = 101
    dst[9] = 34
    dst[10] = 58
    dst[11] = 34
    dst[12] = 72
    dst[13] = 101
    dst[14] = 108
    dst[15] = 108
    dst[16] = 111
    dst[17] = 44
    dst[18] = 32
    dst[19] = 87
    dst[20] = 111
    dst[21] = 114
    dst[22] = 108
    dst[23] = 100
    dst[24] = 33
    dst[25] = 34
    dst[26] = 125
    return 27

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(128)
    return write_message_object(buf) - 27
`)
	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", jsonIR))

	_, httpIR := checkedAndLoweredFileProgram(t, `
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 72
    dst[20] = 101
    dst[21] = 108
    dst[22] = 108
    dst[23] = 111
    return 24

func write_json_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 123
    dst[20] = 125
    return 21

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8(192)
    var json_buf: []u8 = core.make_u8(192)
    return write_plaintext_response(plain) + write_json_response(json_buf) - 45
`)
	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", httpIR))
}

func TestP90BackendReportKeepsGenericAggregateAndMixedCallsFallback(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "aggregate_return",
			ReturnSlots: 3,
			Instrs:      []ir.IRInstr{{Kind: ir.IRReturn}},
		},
		{
			Name:        "p25.json_parse_stringify.write_message_object",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 3,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRConstI32, Imm: 123},
				{Kind: ir.IRIndexStoreU8, ProofID: "proof:helper-summary:wrong-shape"},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "p25.json_parse_stringify.write_message_object_wrong",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 3,
			Instrs:      []ir.IRInstr{{Kind: ir.IRReturn}},
		},
		{
			Name:        "p25.json_parse_stringify.main",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{
					Kind:     ir.IRCall,
					Name:     "p25.json_parse_stringify.write_message_object",
					ArgSlots: 2,
					RetSlots: 3,
				},
				{
					Kind:     ir.IRCall,
					Name:     "p25.json_parse_stringify.unverified_writer",
					ArgSlots: 2,
					RetSlots: 3,
				},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
	}})
	rows := backendRowsByFunction(report.Functions)

	for _, name := range []string{
		"aggregate_return",
		"p25.json_parse_stringify.write_message_object_wrong",
	} {
		assertBackendCoverageRow(
			t,
			rows[name],
			"stack",
			"unsupported_aggregate_return",
			"unsupported_aggregate_return_uses_stack_fallback",
		)
		if rows[name].Detail == "machine-ir-inout-writer-helper-summary" {
			t.Fatalf("%s incorrectly received helper-summary detail: %+v", name, rows[name])
		}
	}
	assertBackendCoverageRow(
		t,
		rows["p25.json_parse_stringify.main"],
		"stack",
		"unsupported_call_abi",
		"unsupported_call_abi_uses_stack_fallback",
	)
	if rows["p25.json_parse_stringify.write_message_object"].BackendPath != "register" {
		t.Fatal("a valid aggregate return must have a native allocation")
	}
}

func TestBackendReportLowersTaskSpawnAndJoin(t *testing.T) {
	t.Parallel()
	_, irProg := checkedAndLoweredFileProgram(t, `
module p25.parallel_map_reduce

func left_worker() -> Int:
    return 13

func mid_worker() -> Int:
    return 17

func right_worker() -> Int:
    return 12

func main() -> Int
uses runtime:
    let left: task.i32 = core.task_spawn_i32("left_worker")
    let mid: task.i32 = core.task_spawn_i32("mid_worker")
    let right: task.i32 = core.task_spawn_i32("right_worker")
    let total: Int = core.task_join_i32(left) + core.task_join_i32(mid) + core.task_join_i32(right)
    if total == 42:
        return 0
    return total
`)
	mainFn := findIRFunc(t, irProg.Funcs, "p25.parallel_map_reduce.main")
	spawnCalls := 0
	joinCalls := 0
	for _, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "__tetra_task_spawn_i32" {
			spawnCalls++
			if instr.ArgSlots != 1 || instr.RetSlots != 2 {
				t.Fatalf("spawn call ABI = args %d rets %d, want 1 -> 2", instr.ArgSlots, instr.RetSlots)
			}
		}
		if instr.Kind == ir.IRCall && instr.Name == "__tetra_task_join_i32" {
			joinCalls++
			if instr.ArgSlots != 2 || instr.RetSlots != 1 {
				t.Fatalf("join call ABI = args %d rets %d, want 2 -> 1", instr.ArgSlots, instr.RetSlots)
			}
		}
	}
	if spawnCalls != 3 || joinCalls != 3 {
		t.Fatalf(
			"parallel_map_reduce calls = spawns %d joins %d, want 3/3: %#v",
			spawnCalls,
			joinCalls,
			mainFn.Instrs,
		)
	}

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", irProg))
}

func TestP93BackendReportKeepsUnrelatedMultiReturnCallsFallback(t *testing.T) {
	t.Parallel()
	report := buildBackendReport("linux-x64", &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "different_runtime_ret2",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRCall, Name: "__tetra_task_poll_i32", ArgSlots: 2, RetSlots: 2},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "ret_slots_three_call",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRCall, Name: "__tetra_task_spawn_i32", ArgSlots: 1, RetSlots: 3},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "aggregate_helper",
			ReturnSlots: 3,
			Instrs:      []ir.IRInstr{{Kind: ir.IRReturn}},
		},
	}})
	rows := backendRowsByFunction(report.Functions)
	for _, name := range []string{"different_runtime_ret2", "ret_slots_three_call"} {
		assertBackendCoverageRow(
			t,
			rows[name],
			"stack",
			"unsupported_call_abi",
			"unsupported_call_abi_uses_stack_fallback",
		)
		if rows[name].Detail == "machine-ir-parallel-map-reduce-main" {
			t.Fatalf("%s incorrectly received parallel map/reduce detail: %+v", name, rows[name])
		}
	}
	assertBackendCoverageRow(
		t,
		rows["aggregate_helper"],
		"stack",
		"unsupported_aggregate_return",
		"unsupported_aggregate_return_uses_stack_fallback",
	)
}

func TestP67BoundsAndProofReportsRemoveHTTPMultiHelperSummaryStores(t *testing.T) {
	t.Parallel()
	checked, irProg := checkedAndLoweredFileProgram(t, `
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 72
    dst[20] = 101
    dst[21] = 108
    dst[22] = 108
    dst[23] = 111
    return 24

func write_json_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 123
    dst[20] = 125
    return 21

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8(192)
    var json_buf: []u8 = core.make_u8(192)
    return write_plaintext_response(plain) + write_json_response(json_buf) - 45
`)
	bounds := buildBoundsReport(irProg, checked, "linux-x64")
	if bounds.Totals.Removed != 45 || bounds.Totals.Left != 0 {
		t.Fatalf(
			"http helper-summary bounds totals = removed:%d left:%d, want removed:45 left:0; report=%+v",
			bounds.Totals.Removed,
			bounds.Totals.Left,
			bounds,
		)
	}
	rows := map[string]boundsFunctionRow{}
	for _, row := range bounds.Functions {
		rows[row.Function] = row
	}
	expected := map[string]int{
		"p25.http_plaintext_json.write_plaintext_response": 24,
		"p25.http_plaintext_json.write_json_response":      21,
	}
	proofProg, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("PLIR: %v", err)
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		t.Fatalf("PLIR verify: %v", err)
	}
	proof := buildProofReport(proofProg, bounds, "linux-x64")
	for fnName, wantRemoved := range expected {
		row := rows[fnName]
		if row.Function == "" || row.Removed != wantRemoved || row.Left != 0 ||
			len(row.Sites) != wantRemoved {
			t.Fatalf(
				"%s bounds row = %+v, want removed:%d left:0 sites:%d; rows=%+v",
				fnName,
				row,
				wantRemoved,
				wantRemoved,
				bounds.Functions,
			)
		}
		for _, site := range row.Sites {
			if !site.Removed ||
				site.Kind != "u8.store" ||
				!strings.HasPrefix(site.ProofID, "proof:helper-summary:") ||
				strings.HasPrefix(site.ProofID, "proof:helper-offset:") ||
				site.Reason != "removed_by_helper_summary_range" {
				t.Fatalf("%s bounds site = %+v, want removed helper-summary u8.store", fnName, site)
			}
			if !proofEvidenceDominates(proof.Proofs, site.ProofID, "bounds_check op") {
				t.Fatalf(
					"%s proof %q missing bounds_check dominance evidence: %+v",
					fnName,
					site.ProofID,
					proof.Proofs,
				)
			}
		}
	}
}

func TestBackendReportLowersNestedSliceSum(t *testing.T) {
	t.Parallel()
	src := `module p25.slice_sum

func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    var r: Int = 0
    while r < 64:
        i = 0
        while i < n:
            total = total + xs[i]
            i = i + 1
        r = r + 1
    if total > 0:
        return 0
    return 1
`
	file, err := ParseFile([]byte(src), "slice_sum.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.slice_sum",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.slice_sum": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	irProg := lowerCheckedForBackendReport(t, checked, "linux-x64")
	mainFn := findIRFunc(t, irProg.Funcs, "p25.slice_sum.main")
	if _, ok, err := machine.ScalarI32SliceSumLoopFunctionFromStackIR(mainFn); err != nil || ok {
		t.Fatalf(
			"helper slice-sum recognizer ok=%v err=%v for full main row, want strict fallback",
			ok,
			err,
		)
	}

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", irProg))
}

func TestBackendReportLowersMatrixMultiply(t *testing.T) {
	t.Parallel()
	src := `module p25.matrix_multiply

func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var b: []i32 = core.make_i32(9)
    var c: []i32 = core.make_i32(9)
    var i: Int = 0
    while i < 9:
        a[i] = i + 1
        b[i] = 9 - i
        c[i] = 0
        i = i + 1
    var checksum: Int = 0
    var r: Int = 0
    while r < 2000:
        var row: Int = 0
        while row < 3:
            var col: Int = 0
            while col < 3:
                var k: Int = 0
                var total: Int = 0
                while k < 3:
                    total = total + a[row * 3 + k] * b[k * 3 + col]
                    k = k + 1
                c[row * 3 + col] = total
                col = col + 1
            row = row + 1
        checksum = checksum + c[r % 9]
        r = r + 1
    if checksum > 0:
        return 0
    return 1
`
	file, err := ParseFile([]byte(src), "matrix_multiply.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: "p25.matrix_multiply",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"p25.matrix_multiply": file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	irProg := lowerCheckedForBackendReport(t, checked, "linux-x64")

	assertNativeBackendCoverage(t, buildBackendReport("linux-x64", irProg))
}

func TestNativeBuildLowersAndRunsHashTable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "p25", "hash_table.tetra")
	outPath := filepath.Join(tmp, "hash_table_tetra")
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatalf("mkdir source dir: %v", err)
	}
	if err := os.WriteFile(srcPath, []byte(`
module p25.hash_table

func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

func main() -> Int
uses alloc, mem:
    let n: Int = 256
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        keys[i] = i * 2 + 1
        values[i] = i + 7
        i = i + 1
    var checksum: Int = 0
    var q: Int = 0
    while q < n:
        let key: Int = q * 2 + 1
        checksum = checksum + lookup(keys, values, n, key)
        q = q + 1
    if checksum > 0:
        return 0
    return 1
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", BuildOptions{
		MemoryRuntimePolicy: MemoryRuntimeLegacy,
		Runtime:             RuntimeBuiltin,
		Explain:             true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	raw, err := os.ReadFile(outPath + ".backend.json")
	if err != nil {
		t.Fatalf("read backend report: %v", err)
	}
	var report backendReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode backend report: %v\n%s", err, raw)
	}
	assertNativeBackendCoverage(t, report)
	if runOut, exitCode := testkit.RunBinaryCombined(t, outPath); exitCode != 0 {
		t.Fatalf(
			"CallABI v3 hash machine path execution failed: exit %d output=%q",
			exitCode,
			runOut,
		)
	} else if len(runOut) != 0 {
		t.Fatalf("CallABI v3 hash machine path stdout = %q, want empty", runOut)
	}
}

func TestCallABIV3LinuxX64SRetBindingRunsEndToEnd(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	out, code := buildAndRun(t, `
struct Eleven:
    a: Int
    b: Int
    c: Int
    d: Int
    e: Int
    f: Int
    g: Int
    h: Int
    i: Int
    j: Int
    k: Int

func large(value: Int) -> Eleven
uses mem:
    return Eleven(a: value, b: 2, c: 3, d: 4, e: 5, f: 6, g: 7, h: 8, i: 9, j: 10, k: 11)

func main() -> Int
uses mem:
    let result: Eleven = large(1)
    return result.k
`)
	if out != "" || code != 11 {
		t.Fatalf("CallABI v3 sret run = output %q code %d, want empty/11", out, code)
	}
}

func TestP120WindowsBackendReportDoesNotPromoteHashTableMainWithoutEmitterSupport(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "p25", "hash_table.tetra")
	outPath := filepath.Join(tmp, "hash_table_tetra_windows")
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatalf("mkdir source dir: %v", err)
	}
	if err := os.WriteFile(srcPath, []byte(`
module p25.hash_table

func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

func main() -> Int
uses alloc, mem:
    let n: Int = 256
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        keys[i] = i * 2 + 1
        values[i] = i + 7
        i = i + 1
    var checksum: Int = 0
    var q: Int = 0
    while q < n:
        let key: Int = q * 2 + 1
        checksum = checksum + lookup(keys, values, n, key)
        q = q + 1
    if checksum > 0:
        return 0
    return 1
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(srcPath, outPath, "windows-x64", BuildOptions{
		Runtime: RuntimeBuiltin,
		Explain: true,
	}); err == nil || !strings.Contains(
		err.Error(),
		`target "windows-x64" has no physical adapter for hidden Memory or owner-token CallABI v3`,
	) {
		t.Fatalf("BuildFileWithStatsOpt windows-x64 error = %v", err)
	}
	for _, path := range []string{outPath, outPath + ".backend.json"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unsupported CallABI v3 target wrote %s (stat error %v)", path, err)
		}
	}
}

func scalarCorpusFunc(name string, op ir.IRInstrKind) ir.IRFunc {
	return ir.IRFunc{
		Name:        name,
		ParamSlots:  2,
		LocalSlots:  2,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: op},
			{Kind: ir.IRReturn},
		},
	}
}

func allocationLoopBenchmarkIRFuncForReport() ir.IRFunc {
	return ir.IRFunc{
		Name:        "p25.allocation.main",
		ExportName:  "main",
		LocalSlots:  20,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRLabel, Label: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 1024},
			{Kind: ir.IRCmpLtI32},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32, Imm: 32},
			{Kind: ir.IRStackSliceI32, Local: 4, ArgSlots: 16, Imm: 32, Name: "xs"},
			{Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRIndexStoreI32},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRIndexLoadI32},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRJmp, Label: 0},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRCmpGtI32},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRReturn},
		},
	}
}

func assertNativeBackendCoverage(t *testing.T, report backendReport) {
	t.Helper()
	if len(report.Functions) == 0 || len(report.MachineFunctions) != len(report.Functions) {
		t.Fatalf("backend report has %d functions and %d allocations",
			len(report.Functions), len(report.MachineFunctions))
	}
	rows := backendRowsByFunction(report.Functions)
	for _, row := range report.MachineFunctions {
		assertBackendCoverageRow(
			t, rows[row.Function], "register", "register_path", "machine_ir_linear_scan",
		)
		if row.Path != "machine-ir-linear-scan" || !row.SSAVerified ||
			len(row.Intervals) != len(row.Allocation.Assignments)+len(row.Allocation.Spills) {
			t.Fatalf("missing validated allocation for %s: %+v", row.Function, row)
		}
	}
}

func backendRowsByFunction(rows []backendFunctionPathReport) map[string]backendFunctionPathReport {
	out := make(map[string]backendFunctionPathReport, len(rows))
	for _, row := range rows {
		out[row.Function] = row
	}
	return out
}

func assertBackendCoverageRow(
	t *testing.T,
	row backendFunctionPathReport,
	path string,
	category string,
	reason string,
) {
	t.Helper()
	if row.BackendPath != path || row.Category != category || row.Reason != reason {
		t.Fatalf(
			"backend row for %s = %+v, want path=%q category=%q reason=%q",
			row.Function,
			row,
			path,
			category,
			reason,
		)
	}
}

func assertRuntimeFeatureEvidenceMarker(t *testing.T, class string, method string) {
	t.Helper()
	if class != "lowered_ir_static_plan" || method != "backend_report_lowered_ir_scan_v1" {
		t.Fatalf(
			("runtime feature evidence marker = (%q, %q), want " +
				"lowered_ir_static_plan/backend_report_lowered_ir_scan_v1"),
			class,
			method,
		)
	}
}

func assertRuntimeObjectEvidenceMarker(t *testing.T, plan backendRuntimeObjectPlan) {
	t.Helper()
	if plan.EvidenceClass != "native_runtime_object_plan" ||
		plan.EvidenceMethod != "native_link_runtime_object_plan_v1" {
		t.Fatalf(
			("runtime object evidence marker = (%q, %q), want " +
				"native_runtime_object_plan/native_link_runtime_object_plan_v" +
				"1"),
			plan.EvidenceClass,
			plan.EvidenceMethod,
		)
	}
}

func assertStringSliceEqual(t *testing.T, label string, got []string, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %#v, want %#v", label, got, want)
	}
}

func checkedAndLoweredProgram(t *testing.T, src string) (*CheckedProgram, *IRProgram) {
	t.Helper()
	prog, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	return checked, irProg
}

func checkedAndLoweredFileProgram(t *testing.T, src string) (*CheckedProgram, *IRProgram) {
	t.Helper()
	file, err := ParseFile([]byte(src), "p25/hash_table.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	irProg, err := Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	return checked, irProg
}

func findBoundsSiteByKind(t *testing.T, report boundsReport, kind string) boundsCheckSite {
	t.Helper()
	for _, fn := range report.Functions {
		for _, site := range fn.Sites {
			if site.Kind == kind {
				return site
			}
		}
	}
	t.Fatalf("missing bounds site kind %q in %+v", kind, report)
	return boundsCheckSite{}
}

func proofEvidenceDominates(proofs []proofEvidence, proofID string, dominatesPrefix string) bool {
	for _, evidence := range proofs {
		if (evidence.ProofID == proofID || strings.HasPrefix(evidence.ProofID, proofID+":")) &&
			evidence.RemovedBoundsCheck &&
			strings.HasPrefix(evidence.Dominates, dominatesPrefix) {
			return true
		}
	}
	return false
}

func containsReportString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestBuildOptionsExposeNoBackendSemanticMode(t *testing.T) {
	t.Parallel()
	buildOptionsType := reflect.TypeOf(BuildOptions{})
	for i := 0; i < buildOptionsType.NumField(); i++ {
		field := buildOptionsType.Field(i)
		// Profile files carry counts. Neither path selects a backend semantic mode.
		if field.Name == "PGOGenerate" || field.Name == "PGOUse" {
			if field.Type != reflect.TypeOf("") {
				t.Fatalf("%s must be a profile file path", field.Name)
			}
			var opt BuildOptions
			reflect.ValueOf(&opt).Elem().Field(i).SetString("counts.pgo")
			if !reflect.DeepEqual(nativeCodegenOptions(opt), nativeCodegenOptions(BuildOptions{})) {
				t.Fatalf("%s changed native codegen options", field.Name)
			}
			continue
		}
		fieldName := strings.ToLower(field.Name)
		for _, forbidden := range []string{
			"backend",
			"machine",
			"register",
			"pgo",
			"profile",
			"lto",
			"targetcpu",
			"target_cpu",
			"targetfeature",
		} {
			if strings.Contains(fieldName, forbidden) {
				t.Fatalf(
					("BuildOptions exposes semantic tuning field %q; " +
						"backend/profile/LTO/target-cpu selection must remain " +
						"internal or evidence-only"),
					buildOptionsType.Field(i).Name,
				)
			}
		}
	}
	if nativeCodegenOptions(BuildOptions{}).DisableMachinePaths {
		t.Fatalf(
			"native codegen options should not set DisableMachinePaths from public BuildOptions",
		)
	}
}

func TestNativeCodegenOptionsCarryRuntimeHeapTelemetry(t *testing.T) {
	t.Parallel()
	got := nativeCodegenOptions(BuildOptions{
		EmitRuntimeHeapTelemetry:         true,
		RuntimeHeapTelemetryActorDomains: true,
		RuntimeHeapTelemetryDir:          "reports/heap",
	})
	if !got.EmitRuntimeHeapTelemetry || got.RuntimeHeapTelemetryDir != "reports/heap" {
		t.Fatalf(
			"native codegen telemetry options = enabled:%v dir:%q",
			got.EmitRuntimeHeapTelemetry,
			got.RuntimeHeapTelemetryDir,
		)
	}
	if !got.RuntimeHeapTelemetryActorDomains {
		t.Fatalf("native codegen telemetry actor-domain option was not preserved")
	}
}

func TestPerformanceReportIncludesBlockerDiagnostics(t *testing.T) {
	t.Parallel()
	report := buildPerformanceReport("linux-x64")
	got := map[string]bool{}
	for _, blocker := range report.Blockers {
		got[blocker.Message] = true
		if blocker.Code == "" || blocker.Component == "" || blocker.Evidence == "" ||
			blocker.CostClass == "" {
			t.Fatalf("incomplete blocker row: %+v", blocker)
		}
	}
	for _, want := range []string{
		"left bounds check: missing dominance",
		"heap allocation: escapes through return",
		"heap allocation: unknown call",
		"heap allocation: local call boundary heap fallback",
		"not vectorized: no noalias proof",
		"not inlined: code-size budget",
		"register spill: live range pressure",
		"stack fallback: unsupported aggregate return",
		"actor copy: borrowed data crosses boundary",
	} {
		if !got[want] {
			t.Fatalf("performance report missing blocker %q: %+v", want, report.Blockers)
		}
	}
	if len(report.Claims) == 0 ||
		strings.Contains(strings.ToLower(strings.Join(report.Claims, " ")), "fastest language") {
		t.Fatalf("performance claims are not claim-disciplined: %+v", report.Claims)
	}
}
