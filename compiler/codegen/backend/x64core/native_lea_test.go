package x64core

import (
	"bytes"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/ssair"
)

func TestNativeRegisterLEAUsesTheCorrectRegistersAndScale(t *testing.T) {
	e := &x64.Emitter{}
	f := nativeFrame{
		e: e,
		a: machine.NativeAllocation{
			Homes: []machine.NativeHome{
				{}, {Register: "r13"}, {Register: "r12"}, {Register: "r10"},
			},
		},
	}
	op := &machine.NativeInstruction{
		Uses: []ssair.NativeValue{1, 2}, Defs: []ssair.NativeValue{3},
	}
	add := ir.ScalarInstructionInfo{Op: ir.ScalarAdd, Kind: scalar.I64}
	if !f.emitRegisterArithmetic(op, add) || !bytes.Equal(e.Buf, []byte{0x4f, 0x8d, 0x54, 0x25, 0}) {
		t.Fatalf("three-register add emitted %x", e.Buf)
	}
	f.a.Immediates = map[ssair.NativeValue]uint64{2: 5}
	e.Buf = nil
	mul := ir.ScalarInstructionInfo{Op: ir.ScalarMul, Kind: scalar.I32}
	if !f.emitRegisterArithmetic(op, mul) || !bytes.Equal(e.Buf, []byte{0x47, 0x8d, 0x54, 0xad, 0}) {
		t.Fatalf("scaled register multiply emitted %x", e.Buf)
	}
}

func TestNativeRegisterLEADisplacements(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  machine.PhysReg
		kind scalar.Kind
		op   ir.ScalarOp
		imm  uint64
		want []byte
	}{
		{"negative byte displacement", "r13", scalar.I32, ir.ScalarSub, 48,
			[]byte{0x45, 0x8d, 0x55, 0xd0}},
		{"wide SIB displacement", "r12", scalar.I64, ir.ScalarAdd, 128,
			[]byte{0x4d, 0x8d, 0x94, 0x24, 0x80, 0, 0, 0}},
		{"subtraction outside wide displacement range", "r13", scalar.I64, ir.ScalarSub,
			0xffffffff80000000, []byte{0x4d, 0x89, 0xea, 0x49, 0x81, 0xea, 0, 0, 0, 0x80}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nativeFrame{
				e: &x64.Emitter{},
				a: machine.NativeAllocation{
					Homes:      []machine.NativeHome{{}, {Register: tc.src}, {}, {Register: "r10"}},
					Immediates: map[ssair.NativeValue]uint64{2: tc.imm},
				},
			}
			inst := &machine.NativeInstruction{
				Uses: []ssair.NativeValue{1, 2}, Defs: []ssair.NativeValue{3},
			}
			info := ir.ScalarInstructionInfo{Op: tc.op, Kind: tc.kind}
			if !f.emitRegisterArithmetic(inst, info) || !bytes.Equal(f.e.Buf, tc.want) {
				t.Fatalf("got %x, want %x", f.e.Buf, tc.want)
			}
		})
	}
}
