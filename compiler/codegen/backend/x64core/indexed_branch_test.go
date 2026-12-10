package x64core

import (
	"bytes"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

func TestIndexedBranchFusesOnlyReadsThatNeedNoNewBoundsCheck(t *testing.T) {
	for _, tc := range []struct {
		name   string
		uses   []ssair.NativeValue
		opcode byte
	}{
		{"memory left", []ssair.NativeValue{5, 4}, 0x39},
		{"memory right", []ssair.NativeValue{4, 5}, 0x3b},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &x64.Emitter{}
			frame := nativeFrame{
				e: e, fast: true, useCount: []uint8{0, 1, 1, 1, 1, 1, 1},
				a: machine.NativeAllocation{
					Homes: []machine.NativeHome{
						{}, {Register: "r8"}, {Register: "r9"}, {Register: "r10"},
						{Register: "r11"}, {Register: "r12"}, {Register: "r13"},
					},
				},
			}
			load := ir.IRInstr{Kind: ir.IRIndexLoadI32}
			compare := ir.IRInstr{Kind: ir.IRCmpLtI32}
			branch := ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 11}
			body := machine.NativeFunction{Ops: []machine.NativeInstruction{
				{Encoding: &load, Uses: []ssair.NativeValue{1, 2, 3}, Defs: []ssair.NativeValue{5}},
				{Encoding: &compare, Uses: tc.uses, Defs: []ssair.NativeValue{6}},
				{Encoding: &branch, Uses: []ssair.NativeValue{6}},
			}}
			bounds := 0
			patch, skip, err := frame.emitBranchAt(
				&body, &machine.NativeBlock{End: 3}, 0, profileEmitter{e: e}, func(at int) {
					bounds = at
				},
			)
			if err != nil || skip != 0 || len(e.Buf) != 0 {
				t.Fatalf("fused a checked load: skip %d, error %v", skip, err)
			}
			body.Ops[0].IndexCheckReused = true
			patch, skip, err = frame.emitBranchAt(
				&body, &machine.NativeBlock{End: 3}, 0, profileEmitter{e: e}, func(at int) {
					bounds = at
				},
			)
			if err != nil || skip != 2 || patch.label != 11 || bounds != 0 {
				t.Fatalf("indexed branch: %v; skip %d, patch %+v, bounds %d", err, skip, patch, bounds)
			}
			want := []byte{0x47, tc.opcode, 0x1c, 0x90}
			if !bytes.Contains(e.Buf, want) {
				t.Fatalf("indexed comparison %x missing from %x", want, e.Buf)
			}
			frame.useCount[5] = 2
			if _, skipped, err := frame.emitBranchAt(
				&body, &machine.NativeBlock{End: 3}, 0, profileEmitter{e: e}, func(int) {},
			); err != nil || skipped != 0 {
				t.Fatalf("fused a load whose value was still needed: skip %d, error %v", skipped, err)
			}
		})
	}
}
