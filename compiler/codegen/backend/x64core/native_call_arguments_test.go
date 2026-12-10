package x64core

import (
	"bytes"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/ssair"
)

func TestNativeArgumentMovesSaveBothSourcesInACycle(t *testing.T) {
	e := &x64.Emitter{}
	f := nativeFrame{e: e, a: machine.NativeAllocation{
		Homes: []machine.NativeHome{{}, {Register: "r9"}, {Register: "r8"}},
	}}
	f.moveCallArguments([]ssair.NativeValue{1, 2}, scalarCallABISysV, 4)
	want := []byte{
		0x4c, 0x89, 0xc0, // mov rax, r8
		0x4d, 0x89, 0xc8, // mov r8, r9
		0x49, 0x89, 0xc1, // mov r9, rax
	}
	if !bytes.Equal(e.Buf, want) {
		t.Fatalf("register swap = % x, want % x", e.Buf, want)
	}
}

func TestNativeArgumentMovesPreserveRepeatedSource(t *testing.T) {
	e := &x64.Emitter{}
	f := nativeFrame{e: e, a: machine.NativeAllocation{
		Homes:      []machine.NativeHome{{}, {}, {Register: "r8"}},
		Immediates: map[ssair.NativeValue]uint64{1: 123},
	}}
	f.moveCallArguments([]ssair.NativeValue{2, 1, 2}, scalarCallABIWin64, 1)
	want := []byte{
		0x4c, 0x89, 0xc2, // mov rdx, r8
		0x4d, 0x89, 0xc1, // mov r9, r8
		0x41, 0xb8, 123, 0, 0, 0, // mov r8d, 123
	}
	if !bytes.Equal(e.Buf, want) {
		t.Fatalf("argument fan-out = % x, want % x", e.Buf, want)
	}
}
