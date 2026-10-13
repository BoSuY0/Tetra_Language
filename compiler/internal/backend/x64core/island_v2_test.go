package x64core

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandCapabilityEmissionRejectsMissingBinding(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ir.IRFunc, *ir.IRInstr)
	}{
		{"function", func(fn *ir.IRFunc, _ *ir.IRInstr) { fn.RequiresMemDomain = false }},
		{"instruction", func(_ *ir.IRFunc, in *ir.IRInstr) { in.RequiresMemDomain = false }},
		{"domain", func(_ *ir.IRFunc, in *ir.IRInstr) { in.MemoryDomainLocal = 1 }},
		{"authority", func(_ *ir.IRFunc, in *ir.IRInstr) { in.AllocatorAuthorityLocal = 0 }},
		{"negative", func(fn *ir.IRFunc, in *ir.IRInstr) {
			fn.MemoryDomainLocal, in.MemoryDomainLocal = -1, -1
		}},
		{"outside", func(fn *ir.IRFunc, in *ir.IRInstr) {
			fn.AllocatorAuthorityLocal, in.AllocatorAuthorityLocal = 2, 2
		}},
		{"same-slot", func(fn *ir.IRFunc, in *ir.IRInstr) {
			fn.AllocatorAuthorityLocal, in.AllocatorAuthorityLocal = 0, 0
		}},
		{"domain-displacement-overflow", func(fn *ir.IRFunc, in *ir.IRInstr) {
			fn.LocalSlots = 1 << 29
			fn.MemoryDomainLocal, in.MemoryDomainLocal = 1<<28, 1<<28
		}},
		{"authority-displacement-overflow", func(fn *ir.IRFunc, in *ir.IRInstr) {
			fn.LocalSlots = 1 << 29
			fn.AllocatorAuthorityLocal, in.AllocatorAuthorityLocal = 1<<28, 1<<28
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := ir.IRFunc{LocalSlots: 2, RequiresMemDomain: true, AllocatorAuthorityLocal: 1}
			in := ir.IRInstr{Kind: ir.IRIslandNew, RequiresMemDomain: true, AllocatorAuthorityLocal: 1}
			test.edit(&fn, &in)
			e, depth := &x64.Emitter{}, 1
			var patches []x64obj.CallPatch
			err := emitIslandCapabilityV2(e, fn, in, &depth, &patches, false)
			if err == nil || !strings.Contains(err.Error(), "hidden Memory binding") ||
				len(e.Buf) != 0 || len(patches) != 0 || depth != 1 {
				t.Fatalf("malformed binding changed emission state: %v", err)
			}
		})
	}
}

func TestIslandCapabilityEmissionKeepsCallsInOptimizedLoop(t *testing.T) {
	fn := regionIslandAllocationMainStackIRFunc()
	fn.RequiresMemDomain = true
	fn.MemoryDomainLocal, fn.AllocatorAuthorityLocal = fn.LocalSlots, fn.LocalSlots+1
	fn.LocalSlots += 2
	for index := range fn.Instrs {
		if fn.Instrs[index].Kind == ir.IRIslandNew {
			fn.Instrs[index].RequiresMemDomain = true
			fn.Instrs[index].MemoryDomainLocal = fn.MemoryDomainLocal
			fn.Instrs[index].AllocatorAuthorityLocal = fn.AllocatorAuthorityLocal
		}
	}
	got := emitWithArtifacts(t, x64abi.LinuxSysV(), fn)
	want := []string{runtimeabi.MemoryRuntimeIslandNewV2Symbol,
		runtimeabi.MemoryRuntimeIslandMakeV2Symbol, runtimeabi.MemoryRuntimeIslandDropV2Symbol}
	if len(got.callPatches) != len(want) || len(got.importPaches) != 0 {
		t.Fatalf("native Island operation set = %#v", got.callPatches)
	}
	for i, name := range want {
		if got.callPatches[i].Name != name || got.code[got.callPatches[i].At-1] != 0xe8 {
			t.Fatalf("Island operation %d did not keep its canonical direct call", i)
		}
	}
}
