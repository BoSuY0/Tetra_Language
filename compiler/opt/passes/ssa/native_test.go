package ssa

import (
	"slices"
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/ssair"
	"tetra_language/compiler/opt/optlevel"
)

func TestPromoteOnlySourceLocalsInFrameWithAuthority(t *testing.T) {
	fn := ir.IRFunc{
		Name: "count", ParamSlots: 2, LocalSlots: 3, ReturnSlots: 1,
		RequiresMemDomain: true, SourceValueBaseLocal: 2, AllocatorAuthorityLocal: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRConstI32, Imm: 8},
			{Kind: ir.IRCmpLtI32}, {Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32}, {Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRJmp, Label: 1}, {Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRReturn},
		},
	}
	out := optimizeForTest(t, fn, Options{Level: optlevel.O2})
	if !slices.Equal(out.HotLocals, []int{2}) {
		t.Fatalf("preferred locals = %v, want source counter only", out.HotLocals)
	}
	var authorityLoads, authorityStores [2]int
	for _, b := range out.Blocks {
		for _, op := range b.Instructions {
			in := out.Encoding(&op)
			if in.Local >= 2 {
				continue
			}
			switch in.Kind {
			case ir.IRLoadLocal:
				authorityLoads[in.Local]++
			case ir.IRStoreLocal:
				authorityStores[in.Local]++
			}
		}
	}
	if authorityLoads != [2]int{1, 1} || authorityStores != [2]int{1, 1} {
		t.Fatalf("hidden authority accesses changed: loads %v stores %v",
			authorityLoads, authorityStores)
	}
}

func optimizeForTest(t *testing.T, fn ir.IRFunc, opt Options) ssair.NativeFunction {
	t.Helper()
	program, err := plir.NativeFromLegalized(fn)
	if err != nil {
		t.Fatal(err)
	}
	out := ssair.NativeFromPLIR(program)
	if err := Prepare(&out, opt); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNativeHotInlineRetainsPurityAndInlineAttributes(t *testing.T) {
	callee := ir.IRFunc{Name: "work.transform", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1}
	callee.Instrs = append(callee.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal})
	for range 4 {
		callee.Instrs = append(callee.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 3}, ir.IRInstr{Kind: ir.IRMulI32})
	}
	callee.Instrs = append(callee.Instrs, ir.IRInstr{Kind: ir.IRReturn})
	caller := ir.IRFunc{Name: "entry.dispatch", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal},
			{Kind: ir.IRCall, Name: callee.Name, ArgSlots: 1, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}
	opt := Options{Level: optlevel.O2, Resolve: func(name string) (ir.IRFunc, bool) {
		return callee, name == callee.Name
	}}
	hasCall := func() bool {
		out := optimizeForTest(t, caller, opt)
		for _, block := range out.Blocks {
			for _, op := range block.Instructions {
				if out.Encoding(&op).Kind == ir.IRCall {
					return true
				}
			}
		}
		return false
	}
	if !hasCall() {
		t.Fatal("the unprofiled call should exceed the ordinary inlining budget")
	}
	opt.HotCall = func(caller, callee string) bool {
		return caller == "entry.dispatch" && callee == "work.transform"
	}
	if hasCall() {
		t.Fatal("the hot call was not inlined")
	}
	callee.Driver.Inline = "never"
	if !hasCall() {
		t.Fatal("profile overrode the inline attribute")
	}
	callee.Driver.Inline = ""
	callee.Instrs[1] = ir.IRInstr{Kind: ir.IRCall, Name: "effect", RetSlots: 1}
	if !hasCall() {
		t.Fatal("profile admitted an effectful callee")
	}
}

func TestPropagateConstantThroughTakenPhiEdge(t *testing.T) {
	fn := ir.IRFunc{Name: "select_value", ReturnSlots: 1, Instrs: []ir.IRInstr{
		{Kind: ir.IRConstI32}, {Kind: ir.IRJmpIfZero, Label: 1},
		{Kind: ir.IRConstI32, Imm: 57}, {Kind: ir.IRJmp, Label: 2},
		{Kind: ir.IRLabel, Label: 1}, {Kind: ir.IRConstI32, Imm: 41},
		{Kind: ir.IRLabel, Label: 2}, {Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRAddI32}, {Kind: ir.IRReturn},
	}}
	out := optimizeForTest(t, fn, Options{Level: optlevel.O1})
	if len(out.Blocks[1].Instructions) != 0 {
		t.Fatal("dead arm remains in the CFG")
	}
	for _, op := range out.Blocks[3].Instructions {
		if v, ok := literal(out.Encoding(&op)); ok && v == 42 {
			return
		}
	}
	t.Fatal("constant from executable edge did not reach the join")
}

func TestReuseLoadAcrossStoreOnlyWithExclusiveParameters(t *testing.T) {
	fn := ir.IRFunc{Name: "read_then_write", ParamSlots: 5, LocalSlots: 5, ReturnSlots: 1}
	load := []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRLoadLocal, Local: 4}, {Kind: ir.IRIndexLoadI32},
	}
	fn.Instrs = append(fn.Instrs, load...)
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 9},
		ir.IRInstr{Kind: ir.IRIndexStoreI32},
	)
	fn.Instrs = append(fn.Instrs, load...)
	fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRAddI32}, ir.IRInstr{Kind: ir.IRReturn})
	for _, tc := range []struct {
		params []int
		loads  int
	}{{nil, 2}, {[]int{0, 2}, 1}} {
		fn.NoAliasSliceParams = tc.params
		out := optimizeForTest(t, fn, Options{Level: optlevel.O2})
		loads := 0
		for _, op := range out.Blocks[0].Instructions {
			if out.Encoding(&op).Kind == ir.IRIndexLoadI32 {
				loads++
			}
		}
		if loads != tc.loads {
			t.Fatalf("with exclusive slots %v: %d loads, want %d", tc.params, loads, tc.loads)
		}
	}
}

func TestConstantDivisionByZeroRemainsEffectful(t *testing.T) {
	fn := ir.IRFunc{Name: "div_zero", ReturnSlots: 1, Instrs: []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRConstI32},
		{Kind: ir.IRDivI32}, {Kind: ir.IRReturn},
	}}
	out := optimizeForTest(t, fn, Options{Level: optlevel.O2})
	for _, op := range out.Blocks[0].Instructions {
		if out.Encoding(&op).Kind == ir.IRDivI32 && op.Effect == ssair.EffectMayTrap {
			return
		}
	}
	t.Fatal("optimization removed a required division trap")
}
