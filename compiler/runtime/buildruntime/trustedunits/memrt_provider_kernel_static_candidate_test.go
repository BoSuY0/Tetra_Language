package trustedunits

import (
	"bytes"
	"encoding/binary"
	"golang.org/x/arch/x86/x86asm"
	"reflect"
	"strings"
	"testing"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/runtimeabi"
)

func kernelStaticSourceV5(t *testing.T) *tobj.Object {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func kernelStaticCloneObjectV5(t *testing.T, original *tobj.Object) *tobj.Object {
	t.Helper()
	wire, err := tobj.MarshalObject(original)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	return clone
}

func TestKernelStaticCandidateV5RemapsOnlyOriginalTrimBridge(t *testing.T) {
	provider := kernelStaticSourceV5(t)
	providerWire, err := tobj.MarshalObject(provider)
	if err != nil {
		t.Fatal(err)
	}
	oldUnits, err := BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	oldWires := make([][]byte, len(oldUnits))
	for index, unit := range oldUnits {
		oldWires[index], err = tobj.MarshalObject(unit.Object)
		if err != nil {
			t.Fatal(err)
		}
	}
	newUnits, err := BuildRuntimeTrustedUnitsKernelStaticCandidateV5(provider)
	if err == nil ||
		err.Error() != "kernel static candidate V5: predecessor unit 0 differs from frozen V1 wire" ||
		newUnits != nil {
		t.Fatalf("frozen V5 changed-predecessor refusal = %v, units = %+v", err, newUnits)
	}
	providerAgain, err := tobj.MarshalObject(provider)
	if err != nil || !bytes.Equal(providerAgain, providerWire) {
		t.Fatal("source provider changed during candidate construction")
	}
	oldAgain, err := BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	for index, unit := range oldAgain {
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil || !bytes.Equal(wire, oldWires[index]) {
			t.Fatalf("frozen V1 unit %d changed after candidate construction: %v", index, err)
		}
	}
}

func TestKernelStaticCandidateV5RejectsChangedFullProvider(t *testing.T) {
	provider := kernelStaticSourceV5(t)
	cases := []struct {
		name   string
		change func(*tobj.Object)
	}{
		{"call-field", func(o *tobj.Object) { o.Code[90] ^= 1 }},
		{"nearby-code", func(o *tobj.Object) { o.Code[211070] ^= 1 }},
		{"trim-symbol", func(o *tobj.Object) {
			for index := range o.Symbols {
				if o.Symbols[index].Name == "__tetra_memory_trim_v2" {
					o.Symbols[index].Offset++
					return
				}
			}
		}},
		{"source-relocation", func(o *tobj.Object) { o.Relocs[0].At++ }},
		{"rdata", func(o *tobj.Object) { o.RData[0] ^= 1 }},
		{"data", func(o *tobj.Object) { o.Data[0] ^= 1 }},
		{"compiler-version", func(o *tobj.Object) { o.CompilerVersion += "-forged" }},
		{"requirement-profile", func(o *tobj.Object) { o.RequirementProfile.Requirements++ }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			candidate := kernelStaticCloneObjectV5(t, provider)
			test.change(candidate)
			if _, err := BuildRuntimeTrustedUnitsKernelStaticCandidateV5(candidate); err == nil {
				t.Fatal("changed full-provider source was accepted")
			}
		})
	}
}

func TestKernelStaticCandidateV5RejectsChangedKernelReplay(t *testing.T) {
	provider := kernelStaticSourceV5(t)
	oldUnits, err := BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	base := oldUnits[1]
	clone := func(t *testing.T) RuntimeTrustedUnitV1 {
		t.Helper()
		unit := base
		unit.Object = kernelStaticCloneObjectV5(t, base.Object)
		unit.Sites = append([]RuntimeTrustedSiteV1(nil), base.Sites...)
		return unit
	}
	t.Run("already-corrected-call", func(t *testing.T) {
		unit := clone(t)
		var target int
		for _, symbol := range unit.Object.Symbols {
			if symbol.Name == "__tetra_memory_trim_v2" {
				target = int(symbol.Offset)
			}
		}
		binary.LittleEndian.PutUint32(unit.Object.Code[90:94], uint32(int32(target-94)))
		if _, _, err := kernelStaticProviderPCFieldV5(provider, &unit); err == nil {
			t.Fatal("a changed predecessor CALL was accepted")
		}
	})
	t.Run("kernel-gate-symbol", func(t *testing.T) {
		unit := clone(t)
		for index := range unit.Object.Symbols {
			if unit.Object.Symbols[index].Name == runtimeabi.MemoryRuntimeInitV2Symbol &&
				unit.Object.Symbols[index].Section == tobj.SymbolSectionCodeV1 {
				unit.Object.Symbols[index].Offset++
				break
			}
		}
		if _, _, err := kernelStaticProviderPCFieldV5(provider, &unit); err == nil {
			t.Fatal("a changed Kernel gate map was accepted")
		}
	})
	t.Run("privileged-site", func(t *testing.T) {
		unit := clone(t)
		var changed bool
		for index := range unit.Sites {
			if unit.Sites[index].PatchKind == RuntimeTrustedPatchLEAR11V1 {
				unit.Sites[index].PatchOffset++
				changed = true
				break
			}
		}
		if !changed {
			t.Fatal("no privileged site exists in Kernel provider")
		}
		if _, _, err := kernelStaticProviderPCFieldV5(provider, &unit); err == nil {
			t.Fatal("a changed privileged site was accepted")
		}
	})
	t.Run("placed-relocation", func(t *testing.T) {
		unit := clone(t)
		unit.Object.Relocs[0].At++
		if _, _, err := kernelStaticProviderPCFieldV5(provider, &unit); err == nil {
			t.Fatal("a changed placed relocation was accepted")
		}
	})
	t.Run("unknown-raw-field", func(t *testing.T) {
		unit := clone(t)
		field := kernelStaticOtherRawFieldV5(t, provider, unit.Object)
		unit.Object.Code[field] ^= 1
		_, _, err := kernelStaticProviderPCFieldV5(provider, &unit)
		if err == nil || err.Error() != "kernel static candidate V5: canonical source bridge changed" {
			t.Fatalf("changed non-trim raw field was not specifically rejected: %v", err)
		}
	})
}

func kernelStaticOtherRawFieldV5(t *testing.T, source, placed *tobj.Object) int {
	t.Helper()
	gates, err := kernelStaticGatesV5(source, placed)
	if err != nil {
		t.Fatal(err)
	}
	relocFields := make(map[int]bool, len(source.Relocs))
	for _, reloc := range source.Relocs {
		relocFields[int(reloc.At)] = true
	}
	seen := make(map[int]bool)
	work := make([]int, 0, len(source.Symbols))
	for _, symbol := range source.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			work = append(work, int(symbol.Offset))
		}
	}
	for len(work) != 0 {
		at := work[len(work)-1]
		work = work[:len(work)-1]
		if at < 0 || at >= len(source.Code) || seen[at] {
			continue
		}
		seen[at] = true
		inst, err := x86asm.Decode(source.Code[at:], 64)
		if err != nil || inst.Len < 1 || at+inst.Len > len(source.Code) {
			continue
		}
		next := at + inst.Len
		if inst.PCRel == 4 && at != 89 && !relocFields[at+inst.PCRelOff] {
			return standaloneStaticBodyOffsetV2(gates, at) + inst.PCRelOff
		}
		follow := true
		if rel, direct := inst.Args[0].(x86asm.Rel); direct {
			work = append(work, next+int(rel))
			if inst.Op == x86asm.JMP {
				follow = false
			}
		} else if inst.Op == x86asm.JMP || inst.Op == x86asm.RET ||
			inst.Op == x86asm.UD2 || inst.Op == x86asm.HLT {
			follow = false
		}
		if follow && next < len(source.Code) {
			work = append(work, next)
		}
	}
	t.Fatal("no other raw rel32 field exists")
	return 0
}

func TestKernelStaticCandidateV7RemapsOnlyOriginalTrimBridge(t *testing.T) {
	provider := kernelStaticSourceV5(t)
	providerWire, err := tobj.MarshalObject(provider)
	if err != nil {
		t.Fatal(err)
	}
	oldUnits, err := BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	oldWires := make([][]byte, len(oldUnits))
	for index, unit := range oldUnits {
		oldWires[index], err = tobj.MarshalObject(unit.Object)
		if err != nil {
			t.Fatal(err)
		}
	}
	newUnits, err := BuildRuntimeTrustedUnitsKernelStaticCandidateV7(provider)
	if err != nil {
		t.Fatal(err)
	}
	if len(newUnits) != 4 || newUnits[1].GeneratorVersion != 7 ||
		newUnits[1].Role != RuntimeTrustedRoleProviderV1 ||
		newUnits[1].Profile != RuntimeTrustedProfileKernelCombinedV1 {
		t.Fatal("candidate did not retain the original four-role inventory")
	}
	for index, unit := range newUnits {
		if index == 1 {
			continue
		}
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil {
			t.Fatal(err)
		}
		if unit.GeneratorVersion != 1 || !bytes.Equal(wire, oldWires[index]) {
			t.Fatalf("original V1 unit %d changed", index)
		}
	}
	before, after := oldUnits[1].Object, newUnits[1].Object
	if len(before.Code) != 281470 || len(newUnits[1].Sites) != 73 {
		t.Fatal("frozen KernelCombined Code or privileged-site inventory changed")
	}
	if len(before.Code) != len(after.Code) || !bytes.Equal(before.Code[:90], after.Code[:90]) ||
		!bytes.Equal(before.Code[94:], after.Code[94:]) {
		t.Fatal("Kernel provider Code changed outside the trim CALL displacement")
	}
	beforeCopy, afterCopy := *before, *after
	beforeCopy.Code, afterCopy.Code = nil, nil
	beforeCopy.CompilerVersion = afterCopy.CompilerVersion
	if !reflect.DeepEqual(beforeCopy, afterCopy) ||
		!reflect.DeepEqual(oldUnits[1].Sites, newUnits[1].Sites) ||
		!reflect.DeepEqual(oldUnits[1].ClosedTargets, newUnits[1].ClosedTargets) ||
		oldUnits[1].EvidenceStopSyscallOffset != newUnits[1].EvidenceStopSyscallOffset ||
		oldUnits[1].FreezeHelperCodeOffset != newUnits[1].FreezeHelperCodeOffset {
		t.Fatal("Kernel provider sections, sites, or closed targets changed")
	}
	if !bytes.Equal(before.Code[89:94], []byte{0xe8, 0x4d, 0x4d, 0x03, 0x00}) {
		t.Fatalf("original trim CALL changed: %x", before.Code[89:94])
	}
	var target, count int
	for _, symbol := range after.Symbols {
		if symbol.Name == "__tetra_memory_trim_v2" && symbol.Section == tobj.SymbolSectionCodeV1 {
			target = int(symbol.Offset)
			count++
		}
	}
	decoded := 94 + int(int32(binary.LittleEndian.Uint32(after.Code[90:94])))
	t.Logf(
		"original trim target=216491 corrected Kernel target=%d corrected CALL=%x",
		decoded,
		after.Code[89:94],
	)
	if count != 1 || decoded != target || decoded != kernelStaticTrimPlacedV7 ||
		!bytes.Equal(after.Code[89:94], []byte{0xe8, 0xbe, 0x98, 0x03, 0x00}) {
		t.Fatalf("corrected trim CALL target=%d symbol=%d count=%d", decoded, target, count)
	}
	providerAgain, err := tobj.MarshalObject(provider)
	if err != nil || !bytes.Equal(providerAgain, providerWire) {
		t.Fatal("source provider changed during candidate construction")
	}
	oldAgain, err := BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	for index, unit := range oldAgain {
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil || !bytes.Equal(wire, oldWires[index]) {
			t.Fatalf("frozen V1 unit %d changed after candidate construction: %v", index, err)
		}
	}
}

func TestKernelStaticCandidateV7RejectsChangedFullProvider(t *testing.T) {
	provider := kernelStaticSourceV5(t)
	cases := []struct {
		name   string
		change func(*tobj.Object)
	}{
		{"call-field", func(o *tobj.Object) { o.Code[90] ^= 1 }},
		{"nearby-code", func(o *tobj.Object) { o.Code[213066] ^= 1 }},
		{"trim-symbol", func(o *tobj.Object) {
			for index := range o.Symbols {
				if o.Symbols[index].Name == "__tetra_memory_trim_v2" {
					o.Symbols[index].Offset++
					return
				}
			}
		}},
		{"source-relocation", func(o *tobj.Object) { o.Relocs[0].At++ }},
		{"rdata", func(o *tobj.Object) { o.RData[0] ^= 1 }},
		{"data", func(o *tobj.Object) { o.Data[0] ^= 1 }},
		{"compiler-version", func(o *tobj.Object) { o.CompilerVersion += "-forged" }},
		{"requirement-profile", func(o *tobj.Object) { o.RequirementProfile.Requirements++ }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			candidate := kernelStaticCloneObjectV5(t, provider)
			test.change(candidate)
			if _, err := BuildRuntimeTrustedUnitsKernelStaticCandidateV7(candidate); err == nil {
				t.Fatal("changed full-provider source was accepted")
			}
		})
	}
}

func TestKernelStaticCandidateV7RejectsChangedKernelReplay(t *testing.T) {
	provider := kernelStaticSourceV5(t)
	oldUnits, err := BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	base := oldUnits[1]
	clone := func(t *testing.T) RuntimeTrustedUnitV1 {
		t.Helper()
		unit := base
		unit.Object = kernelStaticCloneObjectV5(t, base.Object)
		unit.Sites = append([]RuntimeTrustedSiteV1(nil), base.Sites...)
		return unit
	}
	t.Run("already-corrected-call", func(t *testing.T) {
		unit := clone(t)
		var target int
		for _, symbol := range unit.Object.Symbols {
			if symbol.Name == "__tetra_memory_trim_v2" {
				target = int(symbol.Offset)
			}
		}
		binary.LittleEndian.PutUint32(unit.Object.Code[90:94], uint32(int32(target-94)))
		if _, _, err := kernelStaticProviderPCFieldV7(provider, &unit); err == nil {
			t.Fatal("a changed predecessor CALL was accepted")
		}
	})
	t.Run("kernel-gate-symbol", func(t *testing.T) {
		unit := clone(t)
		for index := range unit.Object.Symbols {
			if unit.Object.Symbols[index].Name == runtimeabi.MemoryRuntimeInitV2Symbol &&
				unit.Object.Symbols[index].Section == tobj.SymbolSectionCodeV1 {
				unit.Object.Symbols[index].Offset++
				break
			}
		}
		if _, _, err := kernelStaticProviderPCFieldV7(provider, &unit); err == nil {
			t.Fatal("a changed Kernel gate map was accepted")
		}
	})
	t.Run("privileged-site", func(t *testing.T) {
		unit := clone(t)
		var changed bool
		for index := range unit.Sites {
			if unit.Sites[index].PatchKind == RuntimeTrustedPatchLEAR11V1 {
				unit.Sites[index].PatchOffset++
				changed = true
				break
			}
		}
		if !changed {
			t.Fatal("no privileged site exists in Kernel provider")
		}
		if _, _, err := kernelStaticProviderPCFieldV7(provider, &unit); err == nil {
			t.Fatal("a changed privileged site was accepted")
		}
	})
	t.Run("placed-relocation", func(t *testing.T) {
		unit := clone(t)
		unit.Object.Relocs[0].At++
		if _, _, err := kernelStaticProviderPCFieldV7(provider, &unit); err == nil {
			t.Fatal("a changed placed relocation was accepted")
		}
	})
	t.Run("unknown-raw-field", func(t *testing.T) {
		unit := clone(t)
		field := kernelStaticOtherRawFieldV5(t, provider, unit.Object)
		unit.Object.Code[field] ^= 1
		_, _, err := kernelStaticProviderPCFieldV7(provider, &unit)
		if err == nil || !strings.Contains(err.Error(), "unknown raw PC-relative change") {
			t.Fatalf("changed non-trim raw field was not specifically rejected: %v", err)
		}
	})
}
