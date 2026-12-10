package x64core

import (
	"bytes"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/optlevel"
)

func TestRepeatedIndexCheckEmitsOneNativeTrapBranch(t *testing.T) {
	operands := []ir.IRInstr{
		{Kind: ir.IRLoadLocal}, {Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRLoadLocal, Local: 2},
	}
	fn := ir.IRFunc{Name: "replace", ParamSlots: 4, LocalSlots: 5, ReturnSlots: 1}
	fn.Instrs = append(fn.Instrs, operands...)
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRIndexLoadI32}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 4})
	fn.Instrs = append(fn.Instrs, operands...)
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3}, ir.IRInstr{Kind: ir.IRIndexStoreI32})
	fn.Instrs = append(fn.Instrs, operands...)
	fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRIndexLoadI32}, ir.IRInstr{Kind: ir.IRReturn})
	for _, tc := range []struct {
		level optlevel.Level
		want  int
	}{{optlevel.O0, 3}, {optlevel.O3, 1}} {
		opts := x64.CodegenOptions{Optimization: tc.level, ReleaseOptimize: tc.level == optlevel.O3}
		code := emitOneFuncWithOptions(t, x64abi.LinuxSysV(), fn, opts)
		if got := bytes.Count(code, []byte{0x0f, 0x83}); got != tc.want { // jae rel32
			t.Errorf("%s emitted %d bounds branches, want %d", tc.level, got, tc.want)
		}
	}
}
