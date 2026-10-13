package trustedunits

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func TestActorAttachedMainSourceGuardNativeCandidateV3FixedFrames(t *testing.T) {
	for _, test := range []struct {
		name  string
		emit  func(*x64.Emitter) (ActorAttachedMainGuardEmissionV3, error)
		frame uint32
	}{
		{"source01-through05", EmitActorChildAttachedMainGuardV3, 96},
		{"coordinator", EmitActorCoordinatorAttachedMainGuardV3, 48},
		{"deadline06-with-scratch32", EmitActorDeadlineAttachedMainGuardV3, 128},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := &x64.Emitter{Buf: []byte{0xcc}}
			out, err := test.emit(e)
			if err != nil {
				t.Fatal(err)
			}
			f := out.Facts
			if f.InstructionOffset != 1 || f.FrameInstructionOffset != 1 ||
				f.CodeEndOffset != uint32(len(e.Buf)) || f.RetainedFrameDelta != test.frame ||
				f.FrameDisplacementOffset != f.FrameInstructionOffset+4 ||
				!bytes.Equal(
					e.Buf[f.FrameInstructionOffset:f.FrameDisplacementOffset],
					[]byte{0x4c, 0x8d, 0xa4, 0x24},
				) ||
				binary.LittleEndian.Uint32(
					e.Buf[f.FrameDisplacementOffset:f.FrameDisplacementOffset+4],
				) != test.frame {
				t.Fatal("fixed actual-frame derivation changed")
			}
			if len(out.Relocations) != 1 || out.Relocations[0] != (tobj.Reloc{
				Kind: tobj.RelocDataDisp32,
				At:   f.KernelGlobalDisplacementOffset,
				Name: "__tetra_kernel_runtime_global_v1"}) ||
				f.KernelGlobalDisplacementOffset != f.KernelGlobalInstructionOffset+3 ||
				!bytes.Equal(
					e.Buf[f.KernelGlobalInstructionOffset:f.KernelGlobalDisplacementOffset+4],
					[]byte{0x4c, 0x8d, 0x15, 0, 0, 0, 0},
				) {
				t.Fatal("guard accepted a caller Global pointer or nonzero native field")
			}
			if f.RawFSSyscallOffset >= f.FirstFSReadOffset ||
				!bytes.Equal(e.Buf[f.RawFSSyscallOffset:f.RawFSSyscallOffset+2], []byte{0x0f, 0x05}) ||
				f.BindingStateLoadOffset >= f.FirstFSReadOffset ||
				f.FinalBindingStateLoadOffset <= f.FirstFSReadOffset ||
				!bytes.Equal(e.Buf[f.R15CompareOffset:f.R15CompareOffset+3], []byte{0x4d, 0x39, 0xcf}) {
				t.Fatal("actual attached FS/R15/binding checks are not ordered")
			}
			for index, field := range []uint32{0, 24, 32, 8, 8, 368, 16} {
				at := f.FSReadInstructionOffsets[index]
				if at <= f.RawFSSyscallOffset || uint64(at)+9 > uint64(len(e.Buf)) ||
					!bytes.Equal(e.Buf[at:at+5], []byte{0x64, 0x48, 0x8b, 0x04, 0x25}) ||
					binary.LittleEndian.Uint32(e.Buf[at+5:at+9]) != field || field == 56 {
					t.Fatal("Kernel guard decoded private Memory control or changed an opaque equality")
				}
			}
			if len(out.RefusalBranches) == 0 {
				t.Fatal("guard has no refusal path")
			}
			for _, at := range out.RefusalBranches {
				if at < 2 || at+4 > len(e.Buf) || e.Buf[at-2] != 0x0f ||
					(e.Buf[at-1] != 0x82 && e.Buf[at-1] != 0x84 && e.Buf[at-1] != 0x85 && e.Buf[at-1] != 0x86) ||
					!bytes.Equal(e.Buf[at:at+4], make([]byte, 4)) {
					t.Fatal("source refusal branch is not an emitted zero rel32 field")
				}
			}
		})
	}
}

func TestActorAttachedMainSourceGuardNativeCandidateV3NoAuthorityInput(t *testing.T) {
	for _, emit := range []func(*x64.Emitter) (ActorAttachedMainGuardEmissionV3, error){
		EmitActorChildAttachedMainGuardV3,
		EmitActorCoordinatorAttachedMainGuardV3,
		EmitActorDeadlineAttachedMainGuardV3,
	} {
		if _, err := emit(nil); err == nil {
			t.Fatal("missing actual emitter accepted")
		}
	}
	e := &x64.Emitter{}
	out, err := EmitActorChildAttachedMainGuardV3(e)
	if err != nil {
		t.Fatal(err)
	}
	wire := append([]byte(nil), e.Buf...)
	out.Facts.RetainedFrameDelta = 1
	out.Relocations[0].Name = "__caller_global"
	out.RefusalBranches[0] = 0
	if !bytes.Equal(e.Buf, wire) {
		t.Fatal("detached source observations changed emitted instructions")
	}
	// This fixture inspects emission only. It supplies no native caller, image,
	// role, actual Runtime/FS source, or execution-success evidence.
}
