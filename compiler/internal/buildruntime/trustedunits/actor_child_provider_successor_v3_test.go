package trustedunits_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func actorChildCandidateSourcesV3(t *testing.T) (*tobj.Object, *tobj.Object) {
	t.Helper()
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := memrt.BuildLinuxX64ActorChildExternalUnselectedFragmentV1()
	if err != nil {
		t.Fatal(err)
	}
	return full, fragment
}

func actorChildCandidateWireV3(t *testing.T, object *tobj.Object) []byte {
	t.Helper()
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

func actorChildCloneSourceV3(source *tobj.Object) *tobj.Object {
	clone := *source
	clone.Code = append([]byte(nil), source.Code...)
	clone.RData = append([]byte(nil), source.RData...)
	clone.Data = append([]byte(nil), source.Data...)
	clone.Symbols = append([]tobj.Symbol(nil), source.Symbols...)
	clone.Relocs = append([]tobj.Reloc(nil), source.Relocs...)
	if source.RequirementProfile != nil {
		profile := *source.RequirementProfile
		clone.RequirementProfile = &profile
	}
	return &clone
}

func TestActorChildProviderCandidateV3PreservesExactInputsAndPredecessor(t *testing.T) {
	full, fragment := actorChildCandidateSourcesV3(t)
	fullWire := actorChildCandidateWireV3(t, full)
	fragmentWire := actorChildCandidateWireV3(t, fragment)
	predecessors, err := trustedunits.BuildRuntimeTrustedUnitsActorTaskV2(full)
	if err != nil {
		t.Fatal(err)
	}
	predecessor := predecessors[0]
	predecessorWire := actorChildCandidateWireV3(t, predecessor.Object)
	unit, err := trustedunits.BuildRuntimeTrustedActorChildProviderCandidateV3(full, fragment)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fullWire, actorChildCandidateWireV3(t, full)) ||
		!bytes.Equal(fragmentWire, actorChildCandidateWireV3(t, fragment)) ||
		!bytes.Equal(predecessorWire, actorChildCandidateWireV3(t, predecessor.Object)) {
		t.Fatal("candidate construction mutated a canonical source or V2 predecessor")
	}
	if unit.Role != trustedunits.RuntimeTrustedRoleProviderV1 ||
		unit.Profile != trustedunits.RuntimeTrustedProfileKernelCombinedV1 ||
		unit.Target != trustedunits.RuntimeTrustedTargetLinuxX64V1 ||
		unit.GeneratorVersion != 3 ||
		unit.Object.CompilerVersion != "tetra-runtime-trusted-actor-child-provider-candidate-v3" {
		t.Fatal("candidate has wrong distinct V3 identity")
	}
	codeBase := int(unit.Object.Symbols[len(predecessor.Object.Symbols)].Offset)
	appendedSourceCode := append([]byte(nil), unit.Object.Code[codeBase:]...)
	for _, reloc := range fragment.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 {
			copy(appendedSourceCode[reloc.At:reloc.At+4], fragment.Code[reloc.At:reloc.At+4])
		}
	}
	if codeBase%16 != 0 || codeBase < len(predecessor.Object.Code) ||
		!bytes.Equal(unit.Object.Code[:len(predecessor.Object.Code)], predecessor.Object.Code) ||
		!bytes.Equal(appendedSourceCode, fragment.Code) ||
		!bytes.Equal(
			unit.Object.Code[len(predecessor.Object.Code):codeBase],
			make([]byte, codeBase-len(predecessor.Object.Code)),
		) {
		t.Fatal("provider Code prefix, padding, or appended fragment changed")
	}
	ledgerBase := int(unit.Object.Symbols[len(unit.Object.Symbols)-1].Offset)
	if ledgerBase%64 != 0 || ledgerBase < len(predecessor.Object.Data) ||
		!bytes.Equal(unit.Object.Data[:len(predecessor.Object.Data)], predecessor.Object.Data) ||
		!bytes.Equal(unit.Object.Data[ledgerBase:], fragment.Data) ||
		!bytes.Equal(
			unit.Object.Data[len(predecessor.Object.Data):ledgerBase],
			make([]byte, ledgerBase-len(predecessor.Object.Data)),
		) ||
		!bytes.Equal(unit.Object.RData, predecessor.Object.RData) ||
		unit.Object.BSSBytes != predecessor.Object.BSSBytes ||
		unit.Object.BSSAlign != predecessor.Object.BSSAlign {
		t.Fatal("provider Data/RData/BSS policy or aligned ledger changed")
	}
	if !reflect.DeepEqual(
		unit.Object.Symbols[:len(predecessor.Object.Symbols)],
		predecessor.Object.Symbols,
	) ||
		!reflect.DeepEqual(
			unit.Object.Relocs[:len(predecessor.Object.Relocs)],
			predecessor.Object.Relocs,
		) {
		t.Fatal("predecessor symbol or relocation prefix changed")
	}
	if !reflect.DeepEqual(unit.Sites[:len(predecessor.Sites)], predecessor.Sites) {
		t.Fatal("predecessor privileged-site prefix changed")
	}
	for index, site := range unit.Sites {
		if site.SiteOrdinal != uint32(index) || site.PatchWidth != 4 ||
			(index > 0 && site.PatchOffset < unit.Sites[index-1].PatchOffset+4) {
			t.Fatalf("candidate privileged site %d has wrong order or shape: %+v", index, site)
		}
	}
	for _, name := range runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols() {
		var before, after *tobj.Symbol
		for index := range predecessor.Object.Symbols {
			if predecessor.Object.Symbols[index].Name == name {
				before = &predecessor.Object.Symbols[index]
				break
			}
		}
		for index := range unit.Object.Symbols {
			if unit.Object.Symbols[index].Name == name {
				after = &unit.Object.Symbols[index]
				break
			}
		}
		if before == nil || after == nil || *before != *after {
			t.Fatalf("full Memory public symbol %q changed", name)
		}
	}
	var root, ledger, lifecycle, sha int
	for _, reloc := range unit.Object.Relocs[len(predecessor.Object.Relocs):] {
		if reloc.Kind != tobj.RelocDataDisp32 || reloc.Addend != 0 {
			t.Fatalf("fragment left an ordinary non-Data relocation: %+v", reloc)
		}
		switch reloc.Name {
		case runtimeabi.MemoryActorChildRootSlotV1Symbol:
			root++
		case fmt.Sprintf("__rtm_memrt_data_%08x", ledgerBase):
			ledger++
		default:
			t.Fatalf("fragment Data target is not closed: %q", reloc.Name)
		}
	}
	for _, site := range unit.Sites {
		if site.PatchOffset >= uint64(codeBase) {
			lifecycle++
			if site.TargetKind != 3 || site.AccessClass != 12 || site.AccessBytes != 256 {
				t.Fatalf("fragment lifecycle site is not the authority base: %+v", site)
			}
		}
	}
	shaOffset := uint32(0)
	for _, symbol := range unit.Object.Symbols {
		if symbol.Name == "__tetra_memrt_sha256_v1" {
			shaOffset = symbol.Offset
		}
	}
	for _, reloc := range fragment.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 {
			sha++
			at := uint32(codeBase) + reloc.At
			delta := int32(binary.LittleEndian.Uint32(unit.Object.Code[at : at+4]))
			if uint32(int64(at)+4+int64(delta)) != shaOffset {
				t.Fatal("fragment SHA call does not reach the wrapped provider helper")
			}
		}
	}
	if root != 7 || ledger != 7 || lifecycle != 16 || sha != 2 {
		t.Fatalf("translated edges root=%d ledger=%d lifecycle=%d SHA=%d", root, ledger, lifecycle, sha)
	}
	ledgerTarget := fmt.Sprintf("__rtm_memrt_data_%08x", ledgerBase)
	ledgerDeclarations := 0
	for _, target := range unit.ClosedTargets {
		if target.Name == ledgerTarget {
			ledgerDeclarations++
			if target.Namespace != 1 || target.RelocKindMask != 1<<7 || target.UseMask != 4 {
				t.Fatalf("ledger closed target is not exact: %+v", target)
			}
		}
	}
	if ledgerDeclarations != 1 {
		t.Fatalf("ledger has %d closed declarations, want one", ledgerDeclarations)
	}
	if _, err := tobj.MarshalObject(unit.Object); err != nil {
		t.Fatal(err)
	}
	t.Logf(
		"candidate Code prefix=%d append@%d..%d Data prefix=%d ledger@%d..%d lifecycle sites=%d",
		len(predecessor.Object.Code),
		codeBase,
		len(unit.Object.Code),
		len(predecessor.Object.Data),
		ledgerBase,
		len(unit.Object.Data),
		lifecycle,
	)
}

func TestActorChildProviderCandidateV3RejectsMutatedInputsWithoutWritingThem(t *testing.T) {
	mutations := []struct {
		name string
		edit func(*tobj.Object, *tobj.Object)
	}{
		{"full-code", func(full, _ *tobj.Object) { full.Code[0] ^= 1 }},
		{
			"full-extra-symbol",
			func(full, _ *tobj.Object) { full.Symbols = append(full.Symbols, full.Symbols[0]) },
		},
		{"fragment-code", func(_, fragment *tobj.Object) { fragment.Code[0] ^= 1 }},
		{
			"fragment-extra-symbol",
			func(_, fragment *tobj.Object) {
				fragment.Symbols = append(
					fragment.Symbols,
					fragment.Symbols[0],
				)
			},
		},
		{
			"fragment-duplicate-symbol",
			func(_, fragment *tobj.Object) { fragment.Symbols[1].Name = fragment.Symbols[0].Name },
		},
		{"root-target", func(_, fragment *tobj.Object) {
			for index := range fragment.Relocs {
				if fragment.Relocs[index].Name == runtimeabi.MemoryActorChildRootSlotV1Symbol {
					fragment.Relocs[index].Name = "__rtm_memrt_data_00000008"
					return
				}
			}
		}},
		{"root-addend", func(_, fragment *tobj.Object) {
			for index := range fragment.Relocs {
				if fragment.Relocs[index].Name == runtimeabi.MemoryActorChildRootSlotV1Symbol {
					fragment.Relocs[index].Addend = 8
					return
				}
			}
		}},
		{"ledger-addend", func(_, fragment *tobj.Object) {
			for index := range fragment.Relocs {
				if fragment.Relocs[index].Kind == tobj.RelocDataDisp32 && fragment.Relocs[index].Name == "" {
					fragment.Relocs[index].Addend = 64
					return
				}
			}
		}},
		{"lifecycle-target", func(_, fragment *tobj.Object) {
			for index := range fragment.Relocs {
				if fragment.Relocs[index].Kind == tobj.RelocBSSDisp32 {
					fragment.Relocs[index].Addend = 256
					return
				}
			}
		}},
		{"sha-target", func(_, fragment *tobj.Object) {
			for index := range fragment.Relocs {
				if fragment.Relocs[index].Kind == tobj.RelocCallRel32 {
					fragment.Relocs[index].Name = "other_sha"
					return
				}
			}
		}},
		{
			"duplicate-relocation",
			func(_, fragment *tobj.Object) { fragment.Relocs = append(fragment.Relocs, fragment.Relocs[0]) },
		},
		{
			"overlapping-relocation",
			func(_, fragment *tobj.Object) { fragment.Relocs[1].At = fragment.Relocs[0].At + 1 },
		},
		{"ledger-byte", func(_, fragment *tobj.Object) { fragment.Data[0] = 1 }},
		{"fragment-bss", func(_, fragment *tobj.Object) { fragment.BSSBytes++ }},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			full, fragment := actorChildCandidateSourcesV3(t)
			mutation.edit(full, fragment)
			fullBefore := actorChildCloneSourceV3(full)
			fragmentBefore := actorChildCloneSourceV3(fragment)
			fullWireBefore, fullWireErr := tobj.MarshalObject(full)
			fragmentWireBefore, fragmentWireErr := tobj.MarshalObject(fragment)
			if unit, err := trustedunits.BuildRuntimeTrustedActorChildProviderCandidateV3(
				full,
				fragment,
			); err == nil ||
				unit.Object != nil {
				t.Fatal("mutated source was admitted as trusted candidate")
			}
			if !reflect.DeepEqual(full, fullBefore) || !reflect.DeepEqual(fragment, fragmentBefore) {
				t.Fatal("rejected source was modified")
			}
			fullWireAfter, fullAfterErr := tobj.MarshalObject(full)
			fragmentWireAfter, fragmentAfterErr := tobj.MarshalObject(fragment)
			if (fullWireErr == nil) != (fullAfterErr == nil) ||
				(fragmentWireErr == nil) != (fragmentAfterErr == nil) ||
				(fullWireErr == nil && !bytes.Equal(fullWireBefore, fullWireAfter)) ||
				(fragmentWireErr == nil && !bytes.Equal(fragmentWireBefore, fragmentWireAfter)) {
				t.Fatal("rejected source wire changed")
			}
		})
	}
}
