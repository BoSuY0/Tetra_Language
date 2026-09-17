package x64core

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRawMemoryRejectsUnsupportedTargetBeforeEmission(t *testing.T) {
	for _, abi := range []x64abi.ABI{x64abi.LinuxSysV(), x64abi.MacSysV(), x64abi.NewWin64()} {
		for _, opt := range []x64.CodegenOptions{{}, {PointerWidthBits: 32}, {RegisterWidthBits: 32}} {
			if unix, ok := abi.(*x64abi.SysVUnix); ok && unix.SysExit == 60 &&
				opt.PointerWidthBits == 0 && opt.RegisterWidthBits == 0 {
				continue
			}
			for _, kind := range []ir.IRInstrKind{
				ir.IRRawAllocateV1, ir.IRRawDropV1, ir.IRRawFreeV1,
				ir.IRRawAllocatorV1, ir.IRRawAllocatorDropV1,
				ir.IRRawLoadI32V1, ir.IRRawStoreI32V1, ir.IRRawLoadU8V1, ir.IRRawStoreU8V1,
			} {
				e := &x64.Emitter{}
				var data [][]byte
				var lea []x64obj.LeaPatch
				var calls []x64obj.CallPatch
				var imports []x64obj.ImportPatch
				fn := ir.IRFunc{Name: "raw", ParamSlots: 2, LocalSlots: 2,
					UsesInheritedMemoryBindingV3: true, Instrs: []ir.IRInstr{{Kind: kind}}}
				err := NewEmitFunc(abi)(e, fn, &data, &lea, &calls, &imports, opt)
				if err == nil || !strings.Contains(err.Error(), "raw memory v1 requires linux-x64") {
					t.Fatalf("unsupported target accepted: kind=%v options=%+v error=%v", kind, opt, err)
				}
				if len(e.Buf)+len(data)+len(lea)+len(calls)+len(imports) != 0 {
					t.Fatal("unsupported raw target mutated emission")
				}
			}
		}
	}
}

func TestRawMemoryFreeContainsIdenticalTrustedDrop(t *testing.T) {
	for _, extra := range []int{0, 1, 2} {
		drop, free := &x64.Emitter{}, &x64.Emitter{}
		dropDepth, freeDepth := 5+extra, 6+extra
		var dropCalls, freeCalls []x64obj.CallPatch
		if err := emitRawMemoryV1(drop, ir.IRRawDropV1, &dropDepth, &dropCalls); err != nil {
			t.Fatal(err)
		}
		if err := emitRawMemoryV1(free, ir.IRRawFreeV1, &freeDepth, &freeCalls); err != nil {
			t.Fatal(err)
		}
		if dropDepth != extra || freeDepth != extra+6 || !bytes.Contains(free.Buf, drop.Buf) {
			t.Fatal("free does not embed the identical drop sequence with exact stack effects")
		}
		for _, calls := range [][]x64obj.CallPatch{dropCalls, freeCalls} {
			if len(calls) != 2 || calls[0].Name != runtimeabi.MemoryRuntimeDropBeginV2Symbol ||
				calls[1].Name != runtimeabi.MemoryRuntimeDropFinishV2Symbol {
				t.Fatalf("unexpected trusted cleanup calls: %+v", calls)
			}
		}
		// The failure path must stop the whole process with exit_group(70).
		fatal := &x64.Emitter{}
		emitRawMemoryFatalV1(fatal)
		if bytes.Count(drop.Buf, fatal.Buf) != 2 {
			t.Fatal("both provider failures must use the terminal process exit")
		}
	}
}

func TestRawMemoryRejectsStackUnderflow(t *testing.T) {
	for kind, inputs := range map[ir.IRInstrKind]int{
		ir.IRRawAllocateV1: 5, ir.IRRawDropV1: 5, ir.IRRawFreeV1: 6,
		ir.IRRawAllocatorV1: 1, ir.IRRawAllocatorDropV1: 2,
	} {
		for depth := 0; depth < inputs; depth++ {
			e := &x64.Emitter{}
			var calls []x64obj.CallPatch
			stack := depth
			if err := emitRawMemoryV1(e, kind, &stack, &calls); err == nil ||
				len(e.Buf)+len(calls) != 0 || stack != depth {
				t.Fatal("underflow mutated raw emission state")
			}
		}
	}
}

func TestRawAllocatorNativeOperationsHaveNoRuntimeCalls(t *testing.T) {
	for kind, inputs := range map[ir.IRInstrKind]int{
		ir.IRRawAllocatorV1: 1, ir.IRRawAllocatorDropV1: 2,
	} {
		e := &x64.Emitter{}
		var calls []x64obj.CallPatch
		depth := inputs
		if err := emitRawMemoryV1(e, kind, &depth, &calls); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 0 {
			t.Fatal("affine allocator operation calls the provider")
		}
		want := 0
		if kind == ir.IRRawAllocatorV1 {
			want = 2
		}
		if depth != want {
			t.Fatalf("wrong allocator stack effect: got %d want %d", depth, want)
		}
	}
}
