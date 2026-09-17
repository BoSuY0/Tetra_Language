package x64core

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func TestCanonicalSRetRejectsNarrowPointersAndRegisters(t *testing.T) {
	for _, caller := range []bool{false, true} {
		for _, opt := range []x64.CodegenOptions{
			{PointerWidthBits: 32}, {RegisterWidthBits: 32},
		} {
			fn := ir.IRFunc{Name: "callee", ReturnSlots: 11, UsesCanonicalSRetV2: true}
			if caller {
				fn = ir.IRFunc{Name: "caller", Instrs: []ir.IRInstr{{
					Kind: ir.IRCall, Name: "callee", RetSlots: 11, UsesCanonicalSRetV2: true,
				}}}
			}
			e := &x64.Emitter{}
			var data [][]byte
			var lea []x64obj.LeaPatch
			var calls []x64obj.CallPatch
			var imports []x64obj.ImportPatch
			err := NewEmitFunc(x64abi.LinuxSysV())(e, fn, &data, &lea, &calls, &imports, opt)
			if err == nil || len(e.Buf) != 0 || len(data)+len(lea)+len(calls)+len(imports) != 0 {
				t.Fatalf("narrow canonical SRet mutated emission: caller=%t error=%v", caller, err)
			}
		}
	}
}
