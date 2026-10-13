package x64core

import (
	"bytes"
	"encoding/binary"
	"testing"

	"golang.org/x/arch/x86/x86asm"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func emitTerminalLabelCaseV1(t *testing.T, instructions []ir.IRInstr) []byte {
	t.Helper()
	emit := NewEmitFunc(x64abi.LinuxSysV())
	e := &x64.Emitter{}
	var data [][]byte
	var leas []x64obj.LeaPatch
	var calls []x64obj.CallPatch
	var imports []x64obj.ImportPatch
	if err := emit(e, ir.IRFunc{
		Name: "terminal", Instrs: instructions,
	}, &data, &leas, &calls, &imports, x64.CodegenOptions{}); err != nil {
		t.Fatal(err)
	}
	return e.Buf
}

func TestReferencedTerminalLabelBranchesToInFunctionTrapV1(t *testing.T) {
	code := emitTerminalLabelCaseV1(t, []ir.IRInstr{
		{Kind: ir.IRJmp, Label: 7},
		{Kind: ir.IRLabel, Label: 7},
	})
	if !bytes.Equal(code[len(code)-2:], []byte{0x0f, 0x0b}) {
		t.Fatalf("terminal label lacks UD2: % x", code)
	}
	jumpAt := len(code) - 7
	if code[jumpAt] != 0xe9 {
		t.Fatalf("terminal branch opcode = %02x", code[jumpAt])
	}
	target := jumpAt + 5 + int(int32(binary.LittleEndian.Uint32(code[jumpAt+1:])))
	if target != len(code)-2 {
		t.Fatalf("terminal branch target = %d, want UD2 at %d", target, len(code)-2)
	}
}

func TestTerminalLabelTrapPreservesExplicitReturnBytesV1(t *testing.T) {
	returned := emitTerminalLabelCaseV1(t, []ir.IRInstr{{Kind: ir.IRReturn}})
	unreferenced := emitTerminalLabelCaseV1(t, []ir.IRInstr{
		{Kind: ir.IRReturn}, {Kind: ir.IRLabel, Label: 7},
	})
	if !bytes.Equal(returned, unreferenced) {
		t.Fatalf(
			"unreferenced terminal label changed returned Code: % x versus % x",
			returned,
			unreferenced,
		)
	}
	if len(returned) < 2 || bytes.Equal(returned[len(returned)-2:], []byte{0x0f, 0x0b}) {
		t.Fatalf("ordinary explicit return gained trap: % x", returned)
	}
}

func TestConditionalTerminalLabelBranchesToInFunctionTrapV1(t *testing.T) {
	code := emitTerminalLabelCaseV1(t, []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: 7},
	})
	trapAt := len(code) - 2
	if !bytes.Equal(code[trapAt:], []byte{0x0f, 0x0b}) {
		t.Fatalf("conditional terminal label lacks UD2: % x", code)
	}
	found := false
	for at := 0; at < len(code); {
		instruction, err := x86asm.Decode(code[at:], 64)
		if err != nil || instruction.Len == 0 {
			t.Fatalf("decode at %d: %v", at, err)
		}
		if instruction.Op == x86asm.JE {
			relative, ok := instruction.Args[0].(x86asm.Rel)
			if !ok || at+instruction.Len+int(relative) != trapAt {
				t.Fatalf("conditional branch at %d misses trap at %d", at, trapAt)
			}
			found = true
		}
		at += instruction.Len
	}
	if !found {
		t.Fatal("no conditional branch reached the terminal label")
	}
}
