package machine

import (
	"testing"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/ssair"
)

func TestNativeAllocationPrefersKeepingTheLoopAddress(t *testing.T) {
	program := NativeFunction{
		Types: []ssair.Type{
			ssair.TypeVoid, ssair.TypeI64, ssair.TypeI32, ssair.TypeI32, ssair.TypeI32,
		},
		Blocks: []NativeBlock{
			{End: 4, Edges: []ssair.NativeEdge{{To: 1}}},
			{Start: 4, End: 6, Edges: []ssair.NativeEdge{{To: 1}, {To: 2}}},
			{Start: 6, End: 7},
		},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI64}, Defs: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI32}, Defs: []ssair.NativeValue{2}},
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI32}, Defs: []ssair.NativeValue{3}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
			{
				Encoding: &ir.IRInstr{Kind: ir.IRIndexLoadI32},
				Uses:     []ssair.NativeValue{1, 2, 3},
				Defs:     []ssair.NativeValue{4},
			},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmpIfZero}, Uses: []ssair.NativeValue{4}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}},
		},
	}
	regs := NativeRegisterSet{GPR: []PhysReg{"r10"}}
	clobbers := func(*NativeInstruction) bool { return false }
	baseline, err := AllocateNative(&program, regs, clobbers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.Homes[1].Register != "" {
		t.Fatal("unweighted scan should spill the long interval")
	}
	regs.WeightLoopSpills = true
	weighted, err := AllocateNative(&program, regs, clobbers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if weighted.Homes[1].Register != "r10" || weighted.Homes[4].Register != "" {
		t.Fatalf("weighted scan should keep the address in the loop: %+v", weighted.Homes)
	}
}

func TestNativeAllocationAliasesOnlyLoadsThatPrecedeTheNextWrite(t *testing.T) {
	read := &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}
	program := NativeFunction{
		Types: []ssair.Type{
			ssair.TypeSlot, ssair.TypeI32, ssair.TypeI32, ssair.TypeI32, ssair.TypeI32,
		},
		Blocks:    []NativeBlock{{Start: 0, End: 7, Reachable: true}},
		HotLocals: []int{1},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI32, Imm: 11}, Defs: []ssair.NativeValue{1}},
			{Encoding: read, Defs: []ssair.NativeValue{2}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{1}},
			{Encoding: read, Defs: []ssair.NativeValue{3}},
			{Encoding: &ir.IRInstr{Kind: ir.IRAddI32}, Uses: []ssair.NativeValue{2, 3},
				Defs: []ssair.NativeValue{4}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{4}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}, Uses: []ssair.NativeValue{4}},
		},
	}
	a, err := AllocateNative(&program, NativeRegisterSet{
		GPR: []PhysReg{"r10", "r11", "rbx"}, Volatile: []PhysReg{"r10", "r11"},
		RematerializeConstants: true,
	}, func(*NativeInstruction) bool { return false }, new(NativeAllocationTrace))
	if err != nil {
		t.Fatal(err)
	}
	home := a.LocalHomes[1]
	if a.LocalAliases[2] != "" || a.LocalAliases[3] != home ||
		a.LocalAliases[4] != home || home == "" {
		t.Fatalf("aliases = %v, want the second load and addition in the local home", a.LocalAliases)
	}
}

func TestNativeAllocationKeepsLoadsUsedInEarlierBlocks(t *testing.T) {
	program := NativeFunction{
		Types: []ssair.Type{ssair.TypeVoid, ssair.TypeI32},
		Blocks: []NativeBlock{
			{End: 1, Edges: []ssair.NativeEdge{{To: 2}}},
			{Start: 1, End: 2},
			{Start: 2, End: 6, Edges: []ssair.NativeEdge{{To: 1}}},
		},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}, Defs: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
		},
	}
	if aliases := nativeLocalAliases(&program, map[int]PhysReg{1: "rbx"}); aliases[1] != "" {
		t.Fatalf("aliases = %v, a load used in another block must have its own home", aliases)
	}
}

func TestNativeAllocationSharesArithmeticHomeWithoutOverwritingOldReads(t *testing.T) {
	rot := ir.ScalarInstruction(ir.ScalarRotl, scalar.U64, scalar.U64, frontend.Position{})
	xor := ir.ScalarInstruction(ir.ScalarXor, scalar.U64, scalar.Invalid, frontend.Position{})
	for _, tc := range []struct {
		name      string
		laterRead int
		result    ssair.NativeValue
		share     bool
	}{
		{"previous value ends at rotate", 2, 5, true},
		{"previous value still live", 2, 1, true},
		{"same local read again", 1, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := NativeFunction{
				Types:  make([]ssair.Type, 6),
				Blocks: []NativeBlock{{End: 7}},
				Ops: []NativeInstruction{
					{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}, Defs: []ssair.NativeValue{1}},
					{Encoding: &ir.IRInstr{Kind: ir.IRConstI64, Imm64: 7}, Defs: []ssair.NativeValue{2}},
					{Encoding: &rot, Defs: []ssair.NativeValue{3}, Uses: []ssair.NativeValue{1, 2}},
					{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: tc.laterRead},
						Defs: []ssair.NativeValue{4}},
					{Encoding: &xor, Defs: []ssair.NativeValue{5}, Uses: []ssair.NativeValue{3, 4}},
					{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{5}},
					{Encoding: &ir.IRInstr{Kind: ir.IRReturn}, Uses: []ssair.NativeValue{tc.result}},
				},
			}
			aliases := nativeLocalAliases(&program, map[int]PhysReg{1: "rbx"})
			if (aliases[3] == "rbx") != tc.share || aliases[5] != "rbx" ||
				(aliases[1] == "rbx") != (tc.result != 1) {
				t.Fatalf("bad aliases for the old value, rotate, or final result: %v", aliases)
			}
		})
	}
}

func TestNativeAllocationSeparatesBanksAndPreservesLiveValuesAtCalls(t *testing.T) {
	call := ir.IRInstr{Kind: ir.IRCall}
	plain := ir.IRInstr{}
	program := NativeFunction{
		Types:  []ssair.Type{ssair.TypeVoid, ssair.TypeI64, ssair.TypeF64, ssair.TypeF64, ssair.TypeI64},
		Blocks: []NativeBlock{{End: 5}},
		Ops: []NativeInstruction{
			{Encoding: &plain, Defs: []ssair.NativeValue{1, 2}},
			{Encoding: &call},
			{Encoding: &plain, Uses: []ssair.NativeValue{2}, Defs: []ssair.NativeValue{3}},
			{Encoding: &plain, Uses: []ssair.NativeValue{1}, Defs: []ssair.NativeValue{4}},
			{Encoding: &plain, Uses: []ssair.NativeValue{3, 4}},
		},
	}
	allocation, err := AllocateNative(&program, NativeRegisterSet{
		GPR: []PhysReg{"r10", "r12"}, XMM: []PhysReg{"xmm3"}, Volatile: []PhysReg{"r10", "xmm3"},
	}, func(op *NativeInstruction) bool { return op.Encoding.Kind == ir.IRCall }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if homes := allocation.Homes; homes[1].Register != "r12" || homes[2].Register != "" ||
		homes[2].Spill < 0 || homes[3].Register != "xmm3" || homes[4].Register != homes[1].Register {
		t.Fatalf("incorrect native homes: %+v", homes)
	}
	if allocation.SpillSlots != 1 || len(allocation.Saved) != 1 || allocation.Saved[0] != "r12" {
		t.Fatalf("incorrect native frame: %+v", allocation)
	}
}

func TestNativeAllocationIgnoresClobbersOnOtherPaths(t *testing.T) {
	program := NativeFunction{
		Types: []ssair.Type{ssair.TypeVoid, ssair.TypeI32},
		Blocks: []NativeBlock{
			{End: 2, Edges: []ssair.NativeEdge{{To: 1}, {To: 2}}},
			{Start: 2, End: 4},
			{Start: 4, End: 5},
		},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI32}, Defs: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmpIfZero}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRCall}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}, Uses: []ssair.NativeValue{1}},
		},
	}
	allocate := func() NativeHome {
		t.Helper()
		result, err := AllocateNative(&program, NativeRegisterSet{
			GPR: []PhysReg{"r10"}, Volatile: []PhysReg{"r10"},
		}, func(op *NativeInstruction) bool {
			return op.Encoding.Kind == ir.IRCall || op.Encoding.Kind == ir.IRReturn
		}, new(NativeAllocationTrace))
		if err != nil {
			t.Fatal(err)
		}
		return result.Homes[1]
	}
	if home := allocate(); home.Register != "r10" {
		t.Fatalf("an unrelated call forced a spill: %+v", home)
	}
	// Now the call rejoins the other path. The value must survive the call.
	program.Ops[3].Encoding = &ir.IRInstr{Kind: ir.IRJmp}
	program.Blocks[1].Edges = []ssair.NativeEdge{{To: 2}}
	if home := allocate(); home.Register != "" || home.Spill < 0 {
		t.Fatalf("value live through the call has no safe home: %+v", home)
	}
}

func TestNativeAllocationPreservesValuesAcrossCallOnLoopBackEdge(t *testing.T) {
	program := NativeFunction{
		Types: []ssair.Type{ssair.TypeVoid, ssair.TypeI32},
		Blocks: []NativeBlock{
			{End: 1, Edges: []ssair.NativeEdge{{To: 1}}},
			{Start: 1, End: 2, Edges: []ssair.NativeEdge{{To: 2}, {To: 3}}},
			{Start: 2, End: 4, Edges: []ssair.NativeEdge{{To: 1}}},
			{Start: 4, End: 5},
		},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI32}, Defs: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmpIfZero}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRCall}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}},
		},
	}
	result, err := AllocateNative(&program, NativeRegisterSet{
		GPR: []PhysReg{"r11", "rbx"}, Volatile: []PhysReg{"r11"},
	}, func(op *NativeInstruction) bool {
		return op.Encoding.Kind == ir.IRCall
	}, new(NativeAllocationTrace))
	if err != nil {
		t.Fatal(err)
	}
	if home := result.Homes[1]; home.Register != "rbx" {
		t.Fatalf("back-edge use lost its saved register: %+v", home)
	}
}

func TestLinearScanReusesSpillSlotsOnlyAfterTheirLastUse(t *testing.T) {
	intervals := []Interval{
		{Reg: "first", Start: 0, End: 3, Avoid: []PhysReg{"r10"}},
		{Reg: "overlap", Start: 3, End: 5, Avoid: []PhysReg{"r10"}},
		{Reg: "later", Start: 4, End: 6, Avoid: []PhysReg{"r10"}},
	}
	allocation, err := LinearScan(intervals, []PhysReg{"r10"})
	if err != nil {
		t.Fatal(err)
	}
	if len(allocation.Spills) != 3 || allocation.Spills["first"] != allocation.Spills["later"] ||
		allocation.Spills["overlap"] == allocation.Spills["first"] {
		t.Fatalf("incorrect spill reuse: %+v", allocation.Spills)
	}
}
