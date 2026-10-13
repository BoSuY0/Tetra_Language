package x64core

import (
	"bytes"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/ir"
)

func TestBulkCopyV1EmissionRequiresExactProofAndLinuxX64(t *testing.T) {
	op := ir.IRBulkCopyV1{SourcePointerLocal: 0, SourceLengthLocal: 1,
		DestinationPointerLocal: 2, DestinationLengthLocal: 3,
		IndexLocal: 4, ValueLocal: 5, StartLabel: 10, EndLabel: 11,
		ProofID: "proof:copy-loop:fixture"}
	for _, tc := range []struct {
		name string
		abi  x64abi.ABI
		opt  x64.CodegenOptions
		want bool
	}{
		{"linux-x64", x64abi.LinuxSysV(), x64.CodegenOptions{}, true},
		{"linux-x32", x64abi.LinuxSysV(), x64.CodegenOptions{PointerWidthBits: 32}, false},
		{"disabled", x64abi.LinuxSysV(), x64.CodegenOptions{DisableMachinePaths: true}, false},
		{"macos", x64abi.MacSysV(), x64.CodegenOptions{}, false},
		{"windows", x64abi.NewWin64(), x64.CodegenOptions{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := ir.IRFunc{Name: "copy", LocalSlots: 6, Instrs: op.ProofLoopV1()}
			e := &x64.Emitter{}
			consumed, err := emitCopyBulkLoopV1(e, fn, 0, 0, tc.abi, nil, tc.opt)
			if err != nil || (consumed != 0) != tc.want {
				t.Fatalf("consumed=%d err=%v, want matched=%t", consumed, err, tc.want)
			}
			if tc.want && !bytes.Contains(e.Buf, []byte{0xfc, 0xf3, 0xa4}) {
				t.Fatal("missing cld; rep movsb")
			}
		})
	}
}

func TestBulkCopyV1RejectsInvalidElementWidths(t *testing.T) {
	for _, shift := range []int32{-1, 3, 63} {
		t.Run(fmt.Sprint(shift), func(t *testing.T) {
			err := emitBulkCopyV1(&x64.Emitter{}, ir.IRBulkCopyV1{ElementShift: shift},
				0, x64abi.LinuxSysV(), nil)
			if err == nil {
				t.Fatal("accepted invalid primitive element width")
			}
		})
	}
}
