package opt

import (
	"strings"
	"testing"
	"tetra_language/compiler/ir/model"
)

func TestBasicScalarPassDoesNotReuseUnsafeKnownLocalDivModExpression(t *testing.T) {
	tests := []struct {
		name  string
		kind  ir.IRInstrKind
		op    string
		denom int32
	}{
		{name: "division by zero", kind: ir.IRDivI32, op: "div_i32", denom: 0},
		{name: "division by minus one", kind: ir.IRDivI32, op: "div_i32", denom: -1},
		{name: "modulo by zero", kind: ir.IRModI32, op: "mod_i32", denom: 0},
		{name: "modulo by minus one", kind: ir.IRModI32, op: "mod_i32", denom: -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prog := &ir.IRProgram{
				MainIndex: 0,
				MainName:  "main",
				Funcs: []ir.IRFunc{{
					Name:        "main",
					LocalSlots:  4,
					ReturnSlots: 1,
					Instrs: []ir.IRInstr{
						{Kind: ir.IRConstI32, Imm: 20},
						{Kind: ir.IRStoreLocal, Local: 0},
						{Kind: ir.IRConstI32, Imm: tc.denom},
						{Kind: ir.IRStoreLocal, Local: 1},
						{Kind: ir.IRConstI32, Imm: 20},
						{Kind: ir.IRStoreLocal, Local: 3},
						{Kind: ir.IRLoadLocal, Local: 0},
						{Kind: ir.IRLoadLocal, Local: 1},
						{Kind: tc.kind},
						{Kind: ir.IRStoreLocal, Local: 2},
						{Kind: ir.IRLoadLocal, Local: 3},
						{Kind: ir.IRLoadLocal, Local: 1},
						{Kind: tc.kind},
						{Kind: ir.IRLoadLocal, Local: 2},
						{Kind: ir.IRAddI32},
						{Kind: ir.IRReturn},
					},
				}},
			}

			report, err := NewManager().Run(prog, BasicScalarPass())
			if err != nil {
				t.Fatalf("Run BasicScalarPass: %v", err)
			}
			after := report.Passes[0].AfterDump
			if got := countDumpOccurrences(after, tc.op); got != 2 {
				t.Fatalf(
					"optimized unsafe %s count = %d, want both expressions preserved; dump:\n%s",
					tc.op,
					got,
					after,
				)
			}
			if !strings.Contains(
				after,
				"load_local local:3\n  load_local local:1\n  "+tc.op,
			) {
				t.Fatalf(
					"unsafe known-local div/mod expression was not preserved:\n%s",
					after,
				)
			}
		})
	}
}

func TestBasicScalarPassEliminatesSafeKnownLocalUnaryNegExpressionWithCSE(
	t *testing.T,
) {
	prog := &ir.IRProgram{
		MainIndex: 0,
		MainName:  "main",
		Funcs: []ir.IRFunc{{
			Name:        "main",
			LocalSlots:  4,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: -6},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRConstI32, Imm: -6},
				{Kind: ir.IRStoreLocal, Local: 3},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRNegI32},
				{Kind: ir.IRStoreLocal, Local: 2},
				{Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRNegI32},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		}},
	}
	before := cloneProgram(prog)

	report, err := NewManager().Run(prog, BasicScalarPass())
	if err != nil {
		t.Fatalf("Run BasicScalarPass: %v", err)
	}
	after := report.Passes[0].AfterDump
	if got := countDumpOccurrences(after, "neg_i32"); got != 1 {
		t.Fatalf(
			"optimized neg_i32 count = %d, want one safe known-local unary expression; dump:\n%s",
			got,
			after,
		)
	}
	if got := countDumpOccurrences(after, "load_local local:2"); got != 2 {
		t.Fatalf(
			"cached unary-expression loads = %d, want repeated known-local neg to reuse local 2; dump:\n%s",
			got,
			after,
		)
	}
	if strings.Contains(after, "load_local local:3\n  neg_i32\n  load_local local:2") {
		t.Fatalf(
			"known-local unary expression was recomputed instead of reusing cached local:\n%s",
			after,
		)
	}
	beforeExit := runOptLinuxX64(t, before.Funcs, "before-safe-known-local-unary-gvn")
	afterExit := runOptLinuxX64(t, prog.Funcs, "after-safe-known-local-unary-gvn")
	if beforeExit != afterExit || afterExit != 12 {
		t.Fatalf("native exits before=%d after=%d want 12", beforeExit, afterExit)
	}
}
