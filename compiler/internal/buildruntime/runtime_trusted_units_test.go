package buildruntime

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1TrustedUnitProducersAreDeterministicAndClosed(t *testing.T) {
	first, err := BuildRuntimeTrustedUnitsV1()
	if err != nil {
		t.Fatalf("first producer run: %v", err)
	}
	second, err := BuildRuntimeTrustedUnitsV1()
	if err != nil {
		t.Fatalf("second producer run: %v", err)
	}
	if len(first) != 4 || len(second) != 4 {
		t.Fatalf("unit count = %d/%d, want 4/4", len(first), len(second))
	}
	for index := range first {
		firstWire, err := tobj.MarshalObject(first[index].Object)
		if err != nil {
			t.Fatalf("first wire %d: %v", index, err)
		}
		secondWire, err := tobj.MarshalObject(second[index].Object)
		if err != nil {
			t.Fatalf("second wire %d: %v", index, err)
		}
		if !bytes.Equal(firstWire, secondWire) {
			t.Fatalf("unit %d is not byte deterministic", index)
		}
		if len(first[index].ClosedTargets) == 0 || len(first[index].Object.Relocs) == 0 {
			t.Fatalf("unit %d lacks its closed ordinary target surface", index)
		}
		for relocIndex, reloc := range first[index].Object.Relocs {
			var kindMask, useMask uint32
			switch reloc.Kind {
			case tobj.RelocCallRel32:
				kindMask, useMask = 1, 1
			case tobj.RelocRDataDisp32:
				kindMask, useMask = 1<<6, 4
			case tobj.RelocDataDisp32:
				kindMask, useMask = 1<<7, 4
			default:
				t.Fatalf(
					"unit %d relocation %d kind = %d, want trusted ordinary kind",
					index,
					relocIndex,
					reloc.Kind,
				)
			}
			if reloc.Name == "" {
				t.Fatalf("unit %d relocation %d has an empty target", index, relocIndex)
			}
			matches := 0
			for _, target := range first[index].ClosedTargets {
				if target.Name == reloc.Name && target.RelocKindMask == kindMask &&
					target.UseMask == useMask {
					matches++
				}
			}
			if matches != 1 {
				t.Fatalf(
					"unit %d relocation %d target %q has %d exact declarations, want 1",
					index,
					relocIndex,
					reloc.Name,
					matches,
				)
			}
		}
		if len(first[index].Sites) == 0 {
			t.Fatalf("unit %d has no privileged site", index)
		}
		for siteIndex, site := range first[index].Sites {
			if site.SiteOrdinal != uint32(siteIndex) || site.PatchWidth != 4 {
				t.Fatalf("unit %d site %d = %#v", index, siteIndex, site)
			}
		}
	}
	if first[3].EvidenceStopSyscallOffset == 0 {
		t.Fatal("kernel-combined coordinator lacks the pinned stop syscall")
	}
	offset := first[3].EvidenceStopSyscallOffset
	if !bytes.Equal(first[3].Object.Code[offset:offset+2], []byte{0x0f, 0x05}) {
		t.Fatalf("pinned stop bytes = %x", first[3].Object.Code[offset:offset+2])
	}
}

func TestPrivilegedRelocMemrtProviderOwnsEveryLifecycleFirstV2Entry(t *testing.T) {
	units, err := BuildRuntimeTrustedUnitsV1()
	if err != nil {
		t.Fatalf("trusted-unit producer: %v", err)
	}
	if len(units) != 4 {
		t.Fatalf("unit count = %d, want 4", len(units))
	}
	for _, unit := range units[:2] {
		symbols := make(map[string]tobj.Symbol, len(unit.Object.Symbols))
		for _, symbol := range unit.Object.Symbols {
			if _, duplicate := symbols[symbol.Name]; duplicate {
				t.Fatalf("provider profile %d duplicates symbol %q", unit.Profile, symbol.Name)
			}
			symbols[symbol.Name] = symbol
		}
		for _, name := range runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols() {
			if _, ok := symbols[name]; !ok {
				t.Fatalf("provider profile %d omits %q", unit.Profile, name)
			}
		}
		providerEntry, ok := symbols["__rtm_memrt_provider_entry_v1"]
		if !ok {
			t.Fatalf("provider profile %d omits its closed coordinator entry", unit.Profile)
		}
		if uint64(providerEntry.Offset) == unit.FreezeHelperCodeOffset {
			t.Fatalf(
				"provider profile %d aliases ordinary entry and private freeze helper at %d",
				unit.Profile,
				providerEntry.Offset,
			)
		}
		for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
			symbol := symbols[contract.Name]
			found := false
			for _, site := range unit.Sites {
				if site.InstructionOffset == uint64(symbol.Offset) &&
					site.TargetKind == 3 && site.TargetOffset == 0 &&
					site.AccessClass == 3 && site.AccessBytes == 8 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf(
					"provider profile %d symbol %q lacks lifecycle-first authority site",
					unit.Profile,
					contract.Name,
				)
			}
		}
	}

	for _, unit := range units[2:] {
		const providerEntry = "__rtm_memrt_provider_entry_v1"
		closed := false
		for _, target := range unit.ClosedTargets {
			if target.Namespace == 2 && target.RelocKindMask == 1 &&
				target.UseMask == 1 && target.Name == providerEntry {
				closed = true
				break
			}
		}
		if !closed {
			t.Fatalf("coordinator profile %d lacks its exact closed provider target", unit.Profile)
		}
		calls := 0
		for _, reloc := range unit.Object.Relocs {
			if reloc.Kind == tobj.RelocCallRel32 && reloc.Name == providerEntry &&
				reloc.Addend == 0 {
				calls++
			}
		}
		if calls != 3 {
			t.Fatalf(
				"coordinator profile %d provider calls = %d, want init, final trim, and shutdown",
				unit.Profile,
				calls,
			)
		}
	}
}

func TestPrivilegedRelocLifecycleSealsEveryDedicatedMutableVMA(t *testing.T) {
	units, err := BuildRuntimeTrustedUnitsV1()
	if err != nil {
		t.Fatalf("trusted-unit producer: %v", err)
	}
	if len(units) != 4 {
		t.Fatalf("unit count = %d, want 4", len(units))
	}
	mprotect := []byte{0xb8, 10, 0, 0, 0, 0x0f, 0x05}
	// memrt is the memory provider of both profiles, so the three lifecycle
	// seals live in its own hidden coordinators instead of the retired
	// coordinator-owned freeze helper that once preceded the first symbol:
	// the plan page in the freeze transaction, the freeze receipt in the
	// freeze coordinator and the control page in the seal coordinator.
	for _, unit := range units[:2] {
		for _, sealed := range []string{
			"__tetra_memrt_freeze_teardown_plan_v5",
			"__tetra_memrt_freeze_coordinator_v1",
			"__tetra_memrt_seal_coordinator_v1",
		} {
			span, ok := runtimeTrustedCodeSpanV1(unit.Object, sealed)
			if !ok {
				t.Fatalf("provider profile %d lacks %q", unit.Profile, sealed)
			}
			if got := bytes.Count(span, mprotect); got != 1 {
				t.Fatalf(
					"provider profile %d %s mprotect count = %d, want its one seal",
					unit.Profile,
					sealed,
					got,
				)
			}
		}
	}
	for _, unit := range units[2:] {
		want := 3
		wantDetail := "Island downgrade, shared evidence seal, and control seal"
		if unit.Profile == uint32(runtimeobjecttrust.ProfileKernelCombined) {
			want = 5
			wantDetail = "three external-owner downgrades plus evidence and control seals"
		}
		if got := bytes.Count(unit.Object.Code, mprotect); got != want {
			t.Fatalf(
				"coordinator profile %d mprotect count = %d, want %d for %s",
				unit.Profile,
				got,
				want,
				wantDetail,
			)
		}
	}
}

// runtimeTrustedCodeSpanV1 returns the Code bytes of one symbol: from its own
// offset to the next Code symbol that starts after it.
func runtimeTrustedCodeSpanV1(obj *tobj.Object, name string) ([]byte, bool) {
	start := -1
	for _, symbol := range obj.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 && symbol.Name == name {
			start = int(symbol.Offset)
			break
		}
	}
	if start < 0 {
		return nil, false
	}
	end := len(obj.Code)
	for _, symbol := range obj.Symbols {
		if symbol.Section != tobj.SymbolSectionCodeV1 {
			continue
		}
		if offset := int(symbol.Offset); offset > start && offset < end {
			end = offset
		}
	}
	return obj.Code[start:end], true
}
