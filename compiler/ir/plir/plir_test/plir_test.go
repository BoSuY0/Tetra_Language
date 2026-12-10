package plir_test

import (
	"strconv"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	. "tetra_language/compiler/ir/plir"
	"tetra_language/compiler/sema/semantics"
)

func checkedProgram(t *testing.T, src string) *semantics.CheckedProgram {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return checked
}

func checkedFileProgram(t *testing.T, src string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "p25/hash_table.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semantics.CheckOptions{RequireMain: true},
	)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	return checked
}

func checkedPLIRProgram(t *testing.T, src string) *Program {
	t.Helper()
	prog, err := FromCheckedProgram(checkedProgram(t, src))
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	return prog
}

func checkedFilePLIRProgram(t *testing.T, src string) *Program {
	t.Helper()
	prog, err := FromCheckedProgram(checkedFileProgram(t, src))
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	return prog
}

func TestCopyLoopProofUsesAssignedCopyTargetName(t *testing.T) {
	prog := checkedPLIRProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    xs[0] = 10
    xs[1] = 20
    let ys: []i32 = xs.window(1, 2).copy()
    return ys[0]
`)
	var mainFn Function
	for _, fn := range prog.Funcs {
		if fn.Name == "main" {
			mainFn = fn
			break
		}
	}
	if mainFn.Name == "" {
		t.Fatalf("main PLIR function not found: %s", FormatText(prog))
	}
	for _, guard := range mainFn.ProofGuards {
		if strings.HasPrefix(guard.ID, "proof:copy-loop:ys:") {
			return
		}
	}
	t.Fatalf(
		"copy-loop proof guards = %#v, want proof:copy-loop:ys prefix\n%s",
		mainFn.ProofGuards,
		FormatText(prog),
	)
}

func TestDefaultLaneCopyAllocationsKeepDistinctCarrierEvidenceV1(t *testing.T) {
	prog := checkedPLIRProgram(t, `
func main() -> Int uses alloc, mem:
    var s: String = "abc".copy()
    s = "defg".copy()
    return s.len - 4
`)
	fn := findFunction(t, prog, "main")
	allocations := map[string]bool{}
	for _, value := range fn.Values {
		if value.Kind == ValueAllocIntent {
			allocations[value.ID] = true
		}
	}
	if len(allocations) != 2 || !allocations["alloc_intent:s"] {
		t.Fatalf("copy allocation values = %#v, want two sites including s\n%s", allocations,
			FormatText(prog))
	}
	for allocation := range allocations {
		name := strings.TrimPrefix(allocation, "alloc_intent:")
		found := false
		for _, guard := range fn.ProofGuards {
			if strings.HasPrefix(guard.ID, "proof:copy-loop:"+name+":") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("copy allocation %q has no matching proof guard\n%s", allocation,
				FormatText(prog))
		}
	}
}

func TestDefaultLaneCopyAggregatesKeepAllocationCarriersV1(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		function   string
		wantKind   OperationKind
		wantOutput string
		wantCount  int
	}{
		{
			name: "optional injection",
			source: `
func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    return 0
`,
			function:   "main",
			wantKind:   OpAggregate,
			wantOutput: "s",
			wantCount:  1,
		},
		{
			name: "match result",
			source: `
enum Choice:
    case left
    case right
func pick(c: Choice) -> String uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
func main() -> Int:
    return 0
`,
			function:   "pick",
			wantKind:   OpAssign,
			wantOutput: "__match_expr_result_6_21",
			wantCount:  2,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			prog := checkedPLIRProgram(t, test.source)
			fn := findFunction(t, prog, test.function)
			count := 0
			for _, op := range fn.Ops {
				if op.Kind != test.wantKind || len(op.Outputs) != 1 ||
					op.Outputs[0] != test.wantOutput || len(op.Inputs) != 1 ||
					!strings.HasPrefix(op.Inputs[0], "copy_") {
					continue
				}
				count++
			}
			if count != test.wantCount {
				t.Fatalf("carrier operations = %d, want %d\n%s", count, test.wantCount,
					FormatText(prog))
			}
		})
	}
}

func TestFunctionSummaryRecordsBorrowReturnOwnership(t *testing.T) {
	prog := checkedPLIRProgram(t, `
func view_bytes(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int:
    return 0
`)
	fn := findFunction(t, prog, "view_bytes")
	if fn.Summary == nil {
		t.Fatalf("view_bytes missing FunctionSummary")
	}
	if got := fn.Summary.ReturnOwnership; got != "borrow" {
		t.Fatalf("FunctionSummary.ReturnOwnership = %q, want borrow", got)
	}
	if got := fn.Summary.ReturnRegionSummary[""]; got != 0 {
		t.Fatalf(
			"FunctionSummary.ReturnRegionSummary = %#v, want return from param 0",
			fn.Summary.ReturnRegionSummary,
		)
	}
}

func TestFunctionSummaryKeepsOwnedSliceReturnOwnershipCanonical(t *testing.T) {
	prog := checkedPLIRProgram(t, `
func owned_bytes() -> []u8
uses alloc, mem:
    return make_u8(1)

func main() -> Int:
    return 0
`)
	fn := findFunction(t, prog, "owned_bytes")
	if fn.Summary == nil {
		t.Fatalf("owned_bytes missing FunctionSummary")
	}
	if got := fn.Summary.ReturnOwnership; got != "owned" {
		t.Fatalf("FunctionSummary.ReturnOwnership = %q, want owned", got)
	}
}

func TestFromCheckedProgramRecordsSliceLoopFacts(t *testing.T) {
	checked := checkedProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    for x in xs:
        total = total + x
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	var fn Function
	for _, candidate := range prog.Funcs {
		if candidate.Name == "sum" {
			fn = candidate
			break
		}
	}
	if fn.Name == "" {
		t.Fatalf("missing PLIR function sum: %#v", prog.Funcs)
	}
	for _, fact := range []FactKind{
		FactProvenanceKnown,
		FactLenStable,
		FactIndexInRange,
		FactRegionAlive,
		FactBorrowedImm,
	} {
		if !fn.HasFact(fact) {
			t.Fatalf("PLIR function facts missing %s: %#v", fact, fn.Facts)
		}
	}
	if len(fn.RangeFacts) != 1 ||
		!containsString(fn.RangeFacts[0].Derivation, "less_than_len") {
		t.Fatalf("for collection range derivation = %#v", fn.RangeFacts)
	}
	dump := FormatText(prog)
	for _, want := range []string{
		"func sum",
		"provenance: param:xs",
		"fact index_in_range",
		"range: 0..xs.len",
	} {
		if !strings.Contains(dump, want) {
			t.Fatalf("PLIR dump missing %q:\n%s", want, dump)
		}
	}
}

func TestFromCheckedProgramRecordsNoAliasForExclusiveInoutSliceParam(t *testing.T) {
	checked := checkedProgram(t, `
func mutate(xs: inout []u8) -> Int
uses mem:
    xs[0] = 1
    return xs[0]

func main() -> Int
uses alloc, mem:
    var xs: []u8 = make_u8(1)
    return mutate(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "mutate")
	param := findValue(t, fn, "param:xs")
	if param.Borrow != BorrowMut || param.Provenance.Kind != ProvenanceParam {
		t.Fatalf("param:xs = %+v, want mutable param provenance", param)
	}
	if !hasFactForValue(fn, FactBorrowedMut, "param:xs") {
		t.Fatalf("mutate missing borrowed_mut for param:xs: %#v", fn.Facts)
	}
	if !hasFactForValue(fn, FactNoAlias, "param:xs") {
		t.Fatalf(
			"mutate missing no_alias for exclusive inout param:\n%s",
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramDoesNotClaimNoAliasAfterRawInoutExposure(t *testing.T) {
	checked := checkedProgram(t, `
func expose(xs: inout []u8) -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        var raw: []u8 = core.raw_slice_u8_from_parts(xs.ptr, xs.len, mem)
        raw[0] = 1
        return raw[0]
    return 0

func main() -> Int
uses alloc, capability, mem:
    var xs: []u8 = make_u8(1)
    return expose(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "expose")
	if !hasFactForValue(fn, FactBorrowedMut, "param:xs") {
		t.Fatalf("expose missing borrowed_mut for inout param: %#v", fn.Facts)
	}
	if hasFactForValue(fn, FactNoAlias, "param:xs") {
		t.Fatalf(
			"raw pointer exposure must kill no_alias for param:xs:\n%s",
			FormatText(prog),
		)
	}
	if !hasFactForValue(fn, FactProvenanceUnknown, "view:raw") {
		t.Fatalf(
			"raw gateway missing conservative provenance_unknown fact:\n%s",
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramDoesNotClaimNoAliasAfterCallbackInoutBoundary(t *testing.T) {
	checked := checkedProgram(t, `
func touch(view: inout []i32) -> Int
uses mem:
    return view.len

func sum_callback(view: inout []i32, cb: fn(inout []i32) -> Int uses mem) -> Int
uses mem:
    cb(view)
    return view.len

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return sum_callback(xs, touch)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "sum_callback")
	if !hasFactForValue(fn, FactBorrowedMut, "param:view") {
		t.Fatalf("sum_callback missing borrowed_mut for inout param: %#v", fn.Facts)
	}
	if hasFactForValue(fn, FactNoAlias, "param:view") {
		t.Fatalf(
			"callback inout boundary must kill no_alias for param:view:\n%s",
			FormatText(prog),
		)
	}
	foundBoundaryNote := false
	for _, op := range fn.Ops {
		if op.Kind == OpCall &&
			strings.Contains(op.Note, "alias_boundary:function_typed_inout") {
			foundBoundaryNote = true
			break
		}
	}
	if !foundBoundaryNote {
		t.Fatalf(
			"callback inout call missing alias boundary note:\n%s",
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramTiesIslandAllocationFactsToIslandHandle(t *testing.T) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var xs: []u8 = core.island_make_u8(isl, 3)
        xs[0] = 1
        return xs[0]
    return 0
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	fn := findFunction(t, prog, "main")

	var alloc Value
	for _, candidate := range fn.Values {
		if candidate.ID == "alloc_intent:xs" {
			alloc = candidate
			break
		}
	}
	if alloc.ID == "" {
		t.Fatalf("missing island allocation value: %#v", fn.Values)
	}
	if alloc.Provenance.Kind != ProvenanceIsland || alloc.Provenance.Root != "isl" {
		t.Fatalf(
			"island allocation provenance = %+v, want island rooted at isl",
			alloc.Provenance,
		)
	}
	if alloc.Region != "island:isl" {
		t.Fatalf("island allocation region = %q, want island:isl", alloc.Region)
	}

	var sawAllocOp bool
	var sawAlignedFact bool
	var sawIslandMemoryRefFact bool
	for _, op := range fn.Ops {
		if op.Kind == OpAllocIntent && containsString(op.Outputs, "alloc_intent:xs") {
			sawAllocOp = true
			if !containsString(op.Inputs, "isl") || !containsString(op.Inputs, "3") {
				t.Fatalf(
					"island alloc op inputs = %#v, want island handle and length",
					op.Inputs,
				)
			}
		}
	}
	for _, fact := range fn.Facts {
		if fact.Kind == FactAligned && fact.ValueID == "alloc_intent:xs" &&
			fact.Region == "island:isl" {
			sawAlignedFact = true
		}
		if fact.ValueID == "alloc_intent:xs" && fact.IslandID == "island:isl" &&
			fact.Epoch == 1 &&
			fact.BaseID == "alloc_intent:xs" {
			sawIslandMemoryRefFact = true
		}
	}
	if !sawAllocOp {
		t.Fatalf("missing alloc_intent operation for xs: %#v", fn.Ops)
	}
	if !sawAlignedFact {
		t.Fatalf("missing island allocation alignment fact: %#v", fn.Facts)
	}
	if !sawIslandMemoryRefFact {
		t.Fatalf(
			"missing island memory ref identity on allocation facts: %#v",
			fn.Facts,
		)
	}
}

func TestFromCheckedProgramRecordsIslandResetEpochFact(t *testing.T) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe {
        let isl: island = core.island_new(16)
        let next: island = core.island_reset(isl)
        let xs: []u8 = core.island_make_u8(next, 1)
        let length: Int = xs.len
        drop(next)
        return length
    }
    return 0
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "main")
	found := false
	foundResetAllocation := false
	for _, fact := range fn.Facts {
		if fact.ValueID == "alloc_intent:xs" && fact.IslandID == "island:isl" &&
			fact.Epoch == 2 &&
			fact.BaseID == "alloc_intent:xs" {
			foundResetAllocation = true
		}
		if fact.Kind != FactIslandEpochAdvanced {
			continue
		}
		found = true
		if fact.IslandID != "island:isl" || fact.Epoch != 2 || fact.BaseID == "" {
			t.Fatalf(
				"island reset fact = %+v, want island:isl epoch 2 with base_id\n%s",
				fact,
				FormatText(prog),
			)
		}
	}
	if !found {
		t.Fatalf("main missing island_epoch_advanced fact:\n%s", FormatText(prog))
	}
	if !foundResetAllocation {
		t.Fatalf(
			"reset allocation xs missing island:isl epoch 2 identity:\n%s",
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramRecordsTypedActorMovedFacts(t *testing.T) {
	checked := checkedProgram(t, `
enum MoveMsg:
    case region(island, []i32)

func main() -> Int
uses actors, alloc, islands, mem:
    unsafe:
        var region: island = core.island_new(128)
        var xs: []i32 = core.island_make_i32(region, 2)
        let sent: Int = core.send_typed(core.self(), MoveMsg.region(region, xs))
        return sent
    return 0
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "main")
	if !hasOperationKind(fn, OpActorSend) {
		t.Fatalf("main missing actor_send operation:\n%s", FormatText(prog))
	}
	for _, valueID := range []string{"local:region", "local:xs"} {
		fact, ok := findFactForValue(fn, FactMoved, valueID)
		if !ok {
			t.Fatalf("main missing moved fact for %s:\n%s", valueID, FormatText(prog))
		}
		for _, want := range []string{"core.send_typed", "typed actor ownership transfer"} {
			if !strings.Contains(fact.Source+" "+fact.Reason, want) {
				t.Fatalf("moved fact for %s missing %q: %#v", valueID, want, fact)
			}
		}
	}
	sliceMove, _ := findFactForValue(fn, FactMoved, "local:xs")
	if !containsString(sliceMove.Uses, "local:region") {
		t.Fatalf("slice moved fact should cite region owner use: %#v", sliceMove)
	}
}

func TestVerifyProgramRejectsFakeActorMovedFactClaims(t *testing.T) {
	err := VerifyFunction(Function{
		Name: "fake",
		Values: []Value{{
			ID:         "local:view",
			Kind:       ValueLocal,
			Type:       "[]u8",
			Provenance: Provenance{Kind: ProvenanceStack, Root: "local:view"},
			Borrow:     BorrowImm,
		}},
		Facts: []Fact{{
			ID:      "fake-move",
			Kind:    FactMoved,
			ValueID: "local:view",
			Source:  "core.send_typed",
			Reason:  "typed actor ownership transfer",
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "moved") ||
		!strings.Contains(err.Error(), "borrowed") {
		t.Fatalf(
			"fake moved borrowed fact error = %v, want moved/borrowed rejection",
			err,
		)
	}
}

func TestVerifyFunctionRejectsModuleBoundaryBorrowedReturnWithoutRegionSummary(
	t *testing.T,
) {
	err := VerifyFunction(Function{
		Name:   "borrowView",
		Module: "math",
		Summary: &FunctionSummary{
			Public:          true,
			ParamNames:      []string{"xs"},
			ParamTypes:      []string{"[]u8"},
			ParamOwnership:  []string{"borrow"},
			ReturnType:      "[]u8",
			ReturnOwnership: "borrow",
		},
		Values: []Value{
			{
				ID:         "param:xs",
				Kind:       ValueParam,
				Type:       "[]u8",
				Source:     "math.tetra:2:17",
				Region:     "fn:borrowView",
				Provenance: Provenance{Kind: ProvenanceParam, Root: "xs"},
				Lifetime:   Lifetime{Birth: "entry", Death: "return", Owner: "xs"},
				Borrow:     BorrowImm,
				Escape:     EscapeReturn,
			},
		},
		Ops: []Operation{
			{
				ID:     "return_xs",
				Kind:   OpReturn,
				Source: "math.tetra:3:5",
				Inputs: []string{"xs"},
			},
		},
		Facts: []Fact{
			{
				ID:      "prov_xs",
				Kind:    FactProvenanceKnown,
				ValueID: "param:xs",
				Source:  "math.tetra:2:17",
				Reason:  "parameter provenance",
			},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "summary completeness") ||
		!strings.Contains(err.Error(), "return_region_summary") {
		t.Fatalf(
			"VerifyFunction error = %v, want borrowed return summary completeness rejection",
			err,
		)
	}
}

func TestVerifyFunctionAllowsResourceModuleValueReturnWithoutBorrowRegionSummary(
	t *testing.T,
) {
	summary, err := FunctionSummaryFromFuncSig("pass", semantics.FuncSig{
		Public:              true,
		ParamNames:          []string{"msg"},
		ParamTypes:          []string{"resources.MoveMsg"},
		ParamOwnership:      []string{""},
		ReturnType:          "resources.MoveMsg",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	err = VerifyFunction(Function{
		Name:    "pass",
		Module:  "lib.resources",
		Summary: summary,
		Values: []Value{{
			ID:         "param:msg",
			Kind:       ValueParam,
			Type:       "resources.MoveMsg",
			Source:     "resources.tetra:16:11",
			Region:     "fn:pass",
			Provenance: Provenance{Kind: ProvenanceParam, Root: "msg"},
			Lifetime:   Lifetime{Birth: "entry", Death: "return", Owner: "msg"},
			Borrow:     BorrowImm,
			Escape:     EscapeReturn,
		}},
		Ops: []Operation{
			{
				ID:     "return_msg",
				Kind:   OpReturn,
				Source: "resources.tetra:17:5",
				Inputs: []string{"msg"},
			},
		},
	})
	if err != nil {
		t.Fatalf(
			"VerifyFunction rejected value return from resources module as borrowed region return: %v",
			err,
		)
	}
}

func TestVerifyFunctionAllowsOwnedIslandReturnWithResourceSummary(t *testing.T) {
	summary, err := FunctionSummaryFromFuncSig("alias_region", semantics.FuncSig{
		Public:              true,
		ParamNames:          []string{"region"},
		ParamTypes:          []string{"island"},
		ParamOwnership:      []string{""},
		ReturnType:          "island",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
		ReturnResourceSummary: semantics.ReturnResourceSummary{
			"": {{ParamIndex: 0}},
		},
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	err = VerifyFunction(Function{
		Name:    "alias_region",
		Module:  "examples.services.microservices.memory_island_alias_region_service",
		Summary: summary,
		Values: []Value{{
			ID:         "param:region",
			Kind:       ValueParam,
			Type:       "island",
			Source:     "memory_island_alias_region_service.tetra:7:19",
			Region:     "fn:alias_region",
			Provenance: Provenance{Kind: ProvenanceParam, Root: "region"},
			Lifetime:   Lifetime{Birth: "entry", Death: "return", Owner: "region"},
			Borrow:     BorrowImm,
			Escape:     EscapeReturn,
		}},
		Ops: []Operation{
			{
				ID:     "return_region",
				Kind:   OpReturn,
				Source: "memory_island_alias_region_service.tetra:8:5",
				Inputs: []string{"region"},
			},
		},
	})
	if err != nil {
		t.Fatalf(
			"VerifyFunction rejected owned island resource return as borrowed region return: %v",
			err,
		)
	}
}

func TestFromCheckedProgramRecordsWhileRangeCFGAndProofUse(t *testing.T) {
	checked := checkedProgram(t, `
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
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.Blocks) == 0 {
		t.Fatalf("sum missing CFG blocks: %#v", fn)
	}
	if len(fn.Dominators) == 0 {
		t.Fatalf("sum missing dominance rows: %#v", fn)
	}
	if len(fn.ProofGuards) != 1 {
		t.Fatalf("sum proof guards = %#v, want one while guard", fn.ProofGuards)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf("sum proof uses = %#v, want one index load use", fn.ProofUses)
	}
	guard := fn.ProofGuards[0]
	use := fn.ProofUses[0]
	if guard.Kind != "range" || guard.Condition != "i < xs.len" {
		t.Fatalf("guard = %+v, want i < xs.len range guard", guard)
	}
	if !Dominates(fn, guard.Block, use.Block) {
		t.Fatalf(
			"guard block %s should dominate use block %s in %+v",
			guard.Block,
			use.Block,
			fn.Dominators,
		)
	}
	if len(fn.RangeFacts) != 1 {
		t.Fatalf("range facts = %#v, want one while range fact", fn.RangeFacts)
	}
	if fn.RangeFacts[0].ProofID != guard.ID ||
		fn.RangeFacts[0].Reason != "while loop range proof" {
		t.Fatalf("range fact = %+v, guard = %+v", fn.RangeFacts[0], guard)
	}
	if !containsString(fn.RangeFacts[0].Derivation, "non_negative") ||
		!containsString(fn.RangeFacts[0].Derivation, "less_than_len") {
		t.Fatalf(
			"range derivation = %#v, want non_negative and less_than_len",
			fn.RangeFacts[0].Derivation,
		)
	}
	if len(fn.ProofTerms) != 1 {
		t.Fatalf("sum proof terms = %#v, want one typed proof term", fn.ProofTerms)
	}
	term := fn.ProofTerms[0]
	if term.ID != guard.ID ||
		term.Kind != "bounds_check" ||
		term.SubjectBaseID != "xs" ||
		term.IndexValueID != "local:i" ||
		term.Operation != "index_load" ||
		term.Range != "i in [0, xs.len)" {
		t.Fatalf("proof term = %+v, guard = %+v", term, guard)
	}
}

func TestAllocatedSliceLiteralZeroProofSurvivesInoutNativeContentCall(t *testing.T) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, mem, surface:
    var device: []i32 = core.make_i32(4)
    var stats: []i32 = core.make_i32(2)
    let status: Int = core.surface_v2_vulkan_stats(device, stats)
    return stats[0] + status
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	fn := findFunction(t, prog, "main")
	for _, guard := range fn.ProofGuards {
		if strings.HasPrefix(guard.ID, "proof:allocation-zero:literal0:stats:") {
			return
		}
	}
	t.Fatalf("missing post-inout allocation-zero proof guard: %#v", fn.ProofGuards)
}

func TestP50HashTableLookupRecordsCallBoundaryProofUses(t *testing.T) {
	prog := checkedFilePLIRProgram(t, `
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

	fn := findFunction(t, prog, "p25.hash_table.lookup")
	termsByBase := map[string]ProofTerm{}
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:call-boundary:i:") {
			termsByBase[term.SubjectBaseID] = term
		}
	}
	if len(termsByBase) != 2 {
		t.Fatalf(
			"lookup should have call-boundary proof terms for keys and values, got %#v\n%s",
			fn.ProofTerms,
			FormatText(prog),
		)
	}
	for _, base := range []string{"keys", "values"} {
		term := termsByBase[base]
		if term.SubjectBaseID != base ||
			term.IndexValueID != "local:i" ||
			term.Operation != "index_load" ||
			term.Range != "i in [0, "+base+".len)" ||
			!containsString(term.FactsUsed, "call_boundary_length") {
			t.Fatalf("call-boundary proof term for %s = %+v", base, term)
		}

		guard, ok := proofGuardForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing call-boundary proof guard for %s/%s: %#v",
				base,
				term.ID,
				fn.ProofGuards,
			)
		}
		if guard.Kind != "range" ||
			!strings.Contains(guard.Condition, "i < n") ||
			!strings.Contains(guard.Condition, "n <= "+base+".len") {
			t.Fatalf("call-boundary proof guard for %s = %+v", base, guard)
		}

		use, ok := proofUseForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing call-boundary proof use for %s/%s: %#v",
				base,
				term.ID,
				fn.ProofUses,
			)
		}
		if !Dominates(fn, guard.Block, use.Block) {
			t.Fatalf(
				"call-boundary guard block %s should dominate use block %s in %+v",
				guard.Block,
				use.Block,
				fn.Dominators,
			)
		}
		op, ok := operationForID(fn, use.OpID)
		if !ok || op.Kind != OpIndexLoad || len(op.Inputs) < 2 ||
			op.Inputs[0] != base ||
			op.Inputs[1] != "i" {
			t.Fatalf(
				"call-boundary proof use for %s should target lookup index_load, use=%+v op=%+v",
				base,
				use,
				op,
			)
		}

		rangeFact, ok := rangeFactForProofID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing call-boundary range fact for %s/%s: %#v",
				base,
				term.ID,
				fn.RangeFacts,
			)
		}
		if rangeFact.Value != "local:i" ||
			rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
			rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: base + ".len"}) ||
			!rangeFact.InclusiveLower ||
			rangeFact.InclusiveUpper ||
			!containsString(rangeFact.Derivation, "call_boundary_length") {
			t.Fatalf("call-boundary range fact for %s = %+v", base, rangeFact)
		}
	}
}

func TestP50HashTableLookupRejectsUnsafeCallBoundaryProofUses(t *testing.T) {
	prog := checkedFilePLIRProgram(t, `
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
    let short: Int = 128
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(short)
    return lookup(keys, values, n, 7)
`)

	fn := findFunction(t, prog, "p25.hash_table.lookup")
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:call-boundary:") {
			t.Fatalf(
				"unsafe lookup call unexpectedly received call-boundary proof term: %+v\n%s",
				term,
				FormatText(prog),
			)
		}
	}
	for _, use := range fn.ProofUses {
		if strings.HasPrefix(use.ProofID, "proof:call-boundary:") {
			t.Fatalf(
				"unsafe lookup call unexpectedly received call-boundary proof use: %+v\n%s",
				use,
				FormatText(prog),
			)
		}
	}
}

func TestFromCheckedProgramRecordsJsonWriteMessageObjectHelperSummaryProof(
	t *testing.T,
) {
	prog := checkedFilePLIRProgram(t, jsonParseStringifyPLIRHelperSummarySource)
	fn := findFunction(t, prog, "p25.json_parse_stringify.write_message_object")
	termsByIndex := map[string]ProofTerm{}
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:helper-summary:") {
			termsByIndex[term.IndexValueID] = term
		}
	}
	if len(termsByIndex) != 27 {
		t.Fatalf(
			"helper-summary proof terms = %d, want 27; terms=%#v\n%s",
			len(termsByIndex),
			fn.ProofTerms,
			FormatText(prog),
		)
	}
	for i := 0; i < 27; i++ {
		index := strconv.Itoa(i)
		indexValueID := "local:" + index
		term, ok := termsByIndex[indexValueID]
		if !ok {
			t.Fatalf(
				"missing helper-summary proof term for index %s; terms=%#v",
				index,
				fn.ProofTerms,
			)
		}
		if term.Kind != "bounds_check" ||
			term.SubjectBaseID != "dst" ||
			term.Operation != "index_store" ||
			term.Range != index+" in [0, dst.len)" ||
			!containsString(term.FactsUsed, "helper_summary_local_call") ||
			!containsString(term.FactsUsed, "caller_known_length:128") {
			t.Fatalf("helper-summary proof term for index %s = %+v", index, term)
		}
		guard, ok := proofGuardForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing helper-summary proof guard for %s/%s: %#v",
				index,
				term.ID,
				fn.ProofGuards,
			)
		}
		if guard.Kind != "range" ||
			!strings.Contains(
				guard.Condition,
				"main -> p25.json_parse_stringify.write_message_object",
			) ||
			!strings.Contains(guard.Condition, index+" < 128") ||
			!strings.Contains(guard.Condition, "dst.len >= 128") {
			t.Fatalf("helper-summary proof guard for index %s = %+v", index, guard)
		}
		use, ok := proofUseForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing helper-summary proof use for %s/%s: %#v",
				index,
				term.ID,
				fn.ProofUses,
			)
		}
		if !Dominates(fn, guard.Block, use.Block) {
			t.Fatalf(
				"helper-summary guard block %s should dominate use block %s in %+v",
				guard.Block,
				use.Block,
				fn.Dominators,
			)
		}
		op, ok := operationForID(fn, use.OpID)
		if !ok || op.Kind != OpIndexStore || len(op.Inputs) < 2 ||
			op.Inputs[0] != "dst" ||
			op.Inputs[1] != index {
			t.Fatalf(
				"helper-summary proof use for index %s should target dst index_store, use=%+v op=%+v",
				index,
				use,
				op,
			)
		}
		rangeFact, ok := rangeFactForProofID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing helper-summary range fact for %s/%s: %#v",
				index,
				term.ID,
				fn.RangeFacts,
			)
		}
		if rangeFact.Value != indexValueID ||
			rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
			rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: "dst.len"}) ||
			!rangeFact.InclusiveLower ||
			rangeFact.InclusiveUpper ||
			!containsString(rangeFact.Derivation, "helper_summary_local_call") {
			t.Fatalf("helper-summary range fact for index %s = %+v", index, rangeFact)
		}
	}
}

func TestFromCheckedProgramRecordsHTTPMultiHelperSummaryProofs(t *testing.T) {
	prog := checkedFilePLIRProgram(t, httpPlaintextJSONPLIRHelperSummarySource)
	tests := []struct {
		fnName string
		want   int
	}{
		{fnName: "p25.http_plaintext_json.write_plaintext_response", want: 24},
		{fnName: "p25.http_plaintext_json.write_json_response", want: 21},
	}
	for _, tt := range tests {
		t.Run(tt.fnName, func(t *testing.T) {
			fn := findFunction(t, prog, tt.fnName)
			termsByIndex := map[string]ProofTerm{}
			for _, term := range fn.ProofTerms {
				if strings.HasPrefix(term.ID, "proof:helper-offset:") {
					t.Fatalf(
						"%s accidentally received helper-offset proof term: %+v\n%s",
						tt.fnName,
						term,
						FormatText(prog),
					)
				}
				if strings.HasPrefix(term.ID, "proof:helper-summary:") {
					termsByIndex[term.IndexValueID] = term
				}
			}
			if len(termsByIndex) != tt.want {
				t.Fatalf(
					"%s helper-summary proof terms = %d, want %d; terms=%#v\n%s",
					tt.fnName,
					len(termsByIndex),
					tt.want,
					fn.ProofTerms,
					FormatText(prog),
				)
			}
			for i := 0; i < tt.want; i++ {
				index := strconv.Itoa(i)
				indexValueID := "local:" + index
				term, ok := termsByIndex[indexValueID]
				if !ok {
					t.Fatalf(
						"%s missing helper-summary proof term for index %s; terms=%#v",
						tt.fnName,
						index,
						fn.ProofTerms,
					)
				}
				if term.Kind != "bounds_check" ||
					term.SubjectBaseID != "dst" ||
					term.Operation != "index_store" ||
					term.Range != index+" in [0, dst.len)" ||
					!containsString(term.FactsUsed, "helper_summary_local_call") ||
					!containsString(term.FactsUsed, "caller_known_length:192") {
					t.Fatalf(
						"%s helper-summary proof term for index %s = %+v",
						tt.fnName,
						index,
						term,
					)
				}
				guard, ok := proofGuardForID(fn, term.ID)
				if !ok {
					t.Fatalf(
						"%s missing helper-summary proof guard for %s/%s: %#v",
						tt.fnName,
						index,
						term.ID,
						fn.ProofGuards,
					)
				}
				if guard.Kind != "range" ||
					!strings.Contains(guard.Condition, "main -> "+tt.fnName) ||
					!strings.Contains(guard.Condition, index+" < 192") ||
					!strings.Contains(guard.Condition, "dst.len >= 192") {
					t.Fatalf(
						"%s helper-summary proof guard for index %s = %+v",
						tt.fnName,
						index,
						guard,
					)
				}
				use, ok := proofUseForID(fn, term.ID)
				if !ok {
					t.Fatalf(
						"%s missing helper-summary proof use for %s/%s: %#v",
						tt.fnName,
						index,
						term.ID,
						fn.ProofUses,
					)
				}
				if !Dominates(fn, guard.Block, use.Block) {
					t.Fatalf(
						"%s helper-summary guard block %s should dominate use block %s in %+v",
						tt.fnName,
						guard.Block,
						use.Block,
						fn.Dominators,
					)
				}
				op, ok := operationForID(fn, use.OpID)
				if !ok || op.Kind != OpIndexStore || len(op.Inputs) < 2 ||
					op.Inputs[0] != "dst" ||
					op.Inputs[1] != index {
					t.Fatalf(
						"%s helper-summary proof use for index %s should target dst index_store, use=%+v op=%+v",
						tt.fnName,
						index,
						use,
						op,
					)
				}
				rangeFact, ok := rangeFactForProofID(fn, term.ID)
				if !ok {
					t.Fatalf(
						"%s missing helper-summary range fact for %s/%s: %#v",
						tt.fnName,
						index,
						term.ID,
						fn.RangeFacts,
					)
				}
				if rangeFact.Value != indexValueID ||
					rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
					rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: "dst.len"}) ||
					!rangeFact.InclusiveLower ||
					rangeFact.InclusiveUpper ||
					!containsString(rangeFact.Derivation, "helper_summary_local_call") {
					t.Fatalf(
						"%s helper-summary range fact for index %s = %+v",
						tt.fnName,
						index,
						rangeFact,
					)
				}
			}
			for _, use := range fn.ProofUses {
				if strings.HasPrefix(use.ProofID, "proof:helper-offset:") {
					t.Fatalf(
						"%s accidentally received helper-offset proof use: %+v\n%s",
						tt.fnName,
						use,
						FormatText(prog),
					)
				}
			}
		})
	}
}

func TestFromCheckedProgramRejectsUnsafeJsonHelperSummaryProofUses(t *testing.T) {
	prog := checkedFilePLIRProgram(t, `
module p25.json_parse_stringify

func write_message_object(dst: inout []u8) -> Int
uses mem:
    unsafe:
        dst[0] = 125
    return 1

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(128)
    return write_message_object(buf)
`)
	fn := findFunction(t, prog, "p25.json_parse_stringify.write_message_object")
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:helper-summary:") {
			t.Fatalf(
				"unsafe helper unexpectedly received helper-summary proof term: %+v\n%s",
				term,
				FormatText(prog),
			)
		}
	}
	for _, use := range fn.ProofUses {
		if strings.HasPrefix(use.ProofID, "proof:helper-summary:") {
			t.Fatalf(
				"unsafe helper unexpectedly received helper-summary proof use: %+v\n%s",
				use,
				FormatText(prog),
			)
		}
	}
}

func TestFromCheckedProgramRecordsPostgreSQLHelperOffsetProofs(t *testing.T) {
	prog := checkedFilePLIRProgram(t, postgresqlHelperOffsetPLIRSource)

	tests := []struct {
		fnName    string
		base      string
		operation string
		indexes   []string
	}{
		{
			fnName:    "p25.postgresql_single_multiple_update.frame_type_at",
			base:      "src",
			operation: "index_load",
			indexes:   []string{"0"},
		},
		{
			fnName:    "p25.postgresql_single_multiple_update.write_i32_be_at",
			base:      "dst",
			operation: "index_store",
			indexes:   []string{"1", "2", "3", "4"},
		},
		{
			fnName:    "p25.postgresql_single_multiple_update.write_i16_be_at",
			base:      "dst",
			operation: "index_store",
			indexes:   []string{"5", "6"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fnName, func(t *testing.T) {
			fn := findFunction(t, prog, tt.fnName)
			termsByRange := map[string]ProofTerm{}
			for _, term := range fn.ProofTerms {
				if strings.HasPrefix(term.ID, "proof:helper-offset:") {
					termsByRange[term.Range] = term
				}
			}
			if len(termsByRange) != len(tt.indexes) {
				t.Fatalf(
					"%s helper-offset proof terms = %d, want %d; terms=%#v\n%s",
					tt.fnName,
					len(termsByRange),
					len(tt.indexes),
					fn.ProofTerms,
					FormatText(prog),
				)
			}
			for _, index := range tt.indexes {
				wantRange := index + " in [0, " + tt.base + ".len)"
				term, ok := termsByRange[wantRange]
				if !ok {
					t.Fatalf(
						"missing helper-offset proof term for range %s; terms=%#v",
						wantRange,
						fn.ProofTerms,
					)
				}
				if term.Kind != "bounds_check" ||
					term.SubjectBaseID != tt.base ||
					term.Operation != tt.operation ||
					!containsString(term.FactsUsed, "helper_offset_local_call") ||
					!containsString(term.FactsUsed, "caller_known_length:64") {
					t.Fatalf(
						"helper-offset proof term for range %s = %+v",
						wantRange,
						term,
					)
				}
				guard, ok := proofGuardForID(fn, term.ID)
				if !ok {
					t.Fatalf(
						"missing helper-offset proof guard for %s/%s: %#v",
						wantRange,
						term.ID,
						fn.ProofGuards,
					)
				}
				if guard.Kind != "range" ||
					!strings.Contains(guard.Condition, "main -> "+tt.fnName) ||
					!strings.Contains(guard.Condition, index+" < 64") ||
					!strings.Contains(guard.Condition, tt.base+".len >= 64") {
					t.Fatalf(
						"helper-offset proof guard for range %s = %+v",
						wantRange,
						guard,
					)
				}
				use, ok := proofUseForID(fn, term.ID)
				if !ok {
					t.Fatalf(
						"missing helper-offset proof use for %s/%s: %#v",
						wantRange,
						term.ID,
						fn.ProofUses,
					)
				}
				if !Dominates(fn, guard.Block, use.Block) {
					t.Fatalf(
						"helper-offset guard block %s should dominate use block %s in %+v",
						guard.Block,
						use.Block,
						fn.Dominators,
					)
				}
				op, ok := operationForID(fn, use.OpID)
				if !ok || string(op.Kind) != tt.operation || len(op.Inputs) < 1 ||
					op.Inputs[0] != tt.base {
					t.Fatalf(
						"helper-offset proof use for range %s should target %s %s, use=%+v op=%+v",
						wantRange,
						tt.base,
						tt.operation,
						use,
						op,
					)
				}
				rangeFact, ok := rangeFactForProofID(fn, term.ID)
				if !ok {
					t.Fatalf(
						"missing helper-offset range fact for %s/%s: %#v",
						wantRange,
						term.ID,
						fn.RangeFacts,
					)
				}
				if rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
					rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: tt.base + ".len"}) ||
					!rangeFact.InclusiveLower ||
					rangeFact.InclusiveUpper ||
					!containsString(rangeFact.Derivation, "helper_offset_local_call") {
					t.Fatalf(
						"helper-offset range fact for range %s = %+v",
						wantRange,
						rangeFact,
					)
				}
			}
		})
	}
}

const postgresqlHelperOffsetPLIRSource = `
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
    var i: Int = 0
    var total: Int = 0
    while i < 2048:
        frame[0] = frame_data_row()
        var pos: Int = write_i32_be_at(frame, 1, 12)
        pos = write_i16_be_at(frame, pos, 2)
        total = total + frame_type_at(frame, 0) + frame_payload_start(0)
        i = i + 1
    if total > 0:
        return 0
    return 1
`

const jsonParseStringifyPLIRHelperSummarySource = `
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
    var i: Int = 0
    var total: Int = 0
    while i < 2048:
        total = total + write_message_object(buf)
        i = i + 1
    if total == 55296:
        return 0
    return 1
`

const httpPlaintextJSONPLIRHelperSummarySource = `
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
    var i: Int = 0
    var total: Int = 0
    while i < 1024:
        total = total + write_plaintext_response(plain)
        total = total + write_json_response(json_buf)
        i = i + 1
    if total > 0:
        return 0
    return 1
`

func TestP50UnrelatedPublicHelperRejectsCallBoundaryProofUses(t *testing.T) {
	prog := checkedFilePLIRProgram(t, `
module p25.hash_table

pub func probe(keys: []i32, values: []i32, n: Int, key: Int) -> Int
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
    return probe(keys, values, n, 7)
`)

	fn := findFunction(t, prog, "p25.hash_table.probe")
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:call-boundary:") {
			t.Fatalf(
				"unrelated public helper unexpectedly received call-boundary proof term: %+v\n%s",
				term,
				FormatText(prog),
			)
		}
	}
	for _, use := range fn.ProofUses {
		if strings.HasPrefix(use.ProofID, "proof:call-boundary:") {
			t.Fatalf(
				"unrelated public helper unexpectedly received call-boundary proof use: %+v\n%s",
				use,
				FormatText(prog),
			)
		}
	}
}

func TestFromCheckedProgramRecordsCommutedWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i = 1 + i
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.ProofGuards) != 1 || fn.ProofGuards[0].Condition != "i < xs.len" {
		t.Fatalf(
			"commuted increment proof guards = %#v, want one while guard",
			fn.ProofGuards,
		)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf(
			"commuted increment proof uses = %#v, want one index load use",
			fn.ProofUses,
		)
	}
}
