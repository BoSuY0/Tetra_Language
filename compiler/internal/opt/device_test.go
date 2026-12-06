package opt

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestVolatileAccessesSurviveScalarOptimization(t *testing.T) {
	prog := &ir.IRProgram{MainName: "device", Funcs: []ir.IRFunc{{
		Name: "device", LocalSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI64, Imm64: 0x1000},
			{Kind: ir.IRRawLoad, Volatile: true, Imm: 8},
			{Kind: ir.IRStoreLocal},
			{Kind: ir.IRDeviceOperation, Imm64: uint64(ir.DeviceFenceCompiler), Volatile: true},
			{Kind: ir.IRConstI64, Imm64: 0x1000},
			{Kind: ir.IRRawLoad, Volatile: true, Imm: 8},
			{Kind: ir.IRStoreLocal},
			{Kind: ir.IRReturn},
		},
	}}}
	want := collectOrderedDevice(prog)
	if len(want["device"]) != 3 {
		t.Fatal("volatile reads and compiler fence must be ordered")
	}
	if _, err := (Manager{}).Run(prog, BasicScalarPass(), Mem2RegPass(), SCCPPass()); err != nil {
		t.Fatal(err)
	}
	if err := verifyOrderedDevice(want, prog); err != nil {
		t.Fatal(err)
	}
	prog.Funcs[0].Instrs[1].Volatile = false
	if err := verifyOrderedDevice(want, prog); err == nil {
		t.Fatal("optimizer verifier accepted a lost volatile access")
	}
}
