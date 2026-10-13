package memrt

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64KernelPartialStartupReclaimCandidateV3ConstructorAndFence(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, sites, err := buildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64KernelPartialStartupReclaimCandidateV3(
		identity,
		bindings,
		object,
	); err != nil {
		t.Fatal(err)
	}
	if object.Symbols[0].Name != KernelPartialStartupReclaimSymbolV3 ||
		!object.Symbols[0].HasSignature ||
		object.Symbols[0].ParamSlots != 0 || object.Symbols[0].ReturnSlots != 1 ||
		!object.Symbols[0].HasContractDigest ||
		len(object.Data) != 640 ||
		!bytes.Equal(object.Data, make([]byte, 640)) {
		t.Fatal("separate fixed noarg receiver or virgin admission640 differs")
	}
	last := object.Symbols[len(object.Symbols)-1]
	if last.Name != KernelPartialStartupAdmissionSymbolV3 ||
		last.Section != tobj.SymbolSectionDataV1 ||
		last.Offset != 0 {
		t.Fatal("Memory-owned admission definition differs")
	}
	if err := validateKernelPartialStartupSitesV3(object, sites); err != nil {
		t.Fatal(err)
	}
	fence := object.Code[sites.FenceOffset:sites.MutationOffset]
	if len(fence) != 10 || fence[0] != 0xb8 ||
		binary.LittleEndian.Uint32(fence[1:]) != uint32(runtimeabi.MemoryRuntimeV2StatusBusy) ||
		fence[5] != 0xe9 {
		t.Fatal("actual unconditional BUSY is absent")
	}
	target := int64(sites.MutationOffset) + int64(int32(binary.LittleEndian.Uint32(fence[6:])))
	if target != int64(sites.FenceTarget) || sites.FenceTarget >= sites.GetterReturn ||
		!bytes.Contains(object.Code[sites.MutationOffset:], []byte{0xb8, 11, 0, 0, 0, 0x0f, 0x05}) {
		t.Fatal("refusal no longer exits before genuine dynamic release")
	}
	for _, name := range []string{
		runtimeabi.KernelDeadlineConstructionAbortGetSymbolV3,
		KernelPartialStartupCapabilityGetterSymbolV3,
		KernelPartialStartupRegistrationGetterSymbolV3,
		KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3,
	} {
		found := 0
		for _, reloc := range object.Relocs {
			if reloc.Name == name && reloc.Kind == tobj.RelocCallRel32 {
				found++
			}
		}
		if found != 1 {
			t.Fatalf("actual fixed getter %s occurs %d times", name, found)
		}
	}
	for _, reloc := range object.Relocs {
		if reloc.Name == KernelNormalStackCloneOwnerInternalOwnerGetterSymbolV2 ||
			strings.Contains(reloc.Name, "fd_capability_table_get_candidate_v3") ||
			strings.Contains(reloc.Name, "fd_registration_table_get_candidate_v3") {
			t.Fatal("complete retirement/getter authority entered partial receiver")
		}
	}
	again, err := LinuxX64KernelPartialStartupReclaimSitesV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if again != sites {
		t.Fatal("detached actual instruction observations differ")
	}
	sites.FenceTemplate[0] ^= 1
	fresh, err := LinuxX64KernelPartialStartupReclaimSitesV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.FenceTemplate[0] != 0xb8 {
		t.Fatal("observation escaped by alias")
	}
}

func TestLinuxX64KernelPartialStartupReclaimCandidateV3RejectsSubstitution(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	original, sites, err := buildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	mutateReloc := func(o *tobj.Object, name string, kind tobj.RelocKind, change func(*tobj.Reloc)) {
		for i := range o.Relocs {
			if o.Relocs[i].Name == name && o.Relocs[i].Kind == kind {
				change(&o.Relocs[i])
				return
			}
		}
		t.Fatalf("constructor relocation %s absent", name)
	}
	for _, test := range []struct {
		name   string
		change func(*tobj.Object)
	}{
		{"predecessor-origin", func(o *tobj.Object) {
			mutateReloc(
				o,
				KernelPartialStartupReclaimReturnSymbolV3,
				tobj.RelocFuncAddrDisp32,
				func(r *tobj.Reloc) { r.Name = "__tetra_actor_reactor_stack_reclaim_return_v3" },
			)
		}},
		{"complete-getter", func(o *tobj.Object) {
			mutateReloc(
				o,
				runtimeabi.KernelDeadlineConstructionAbortGetSymbolV3,
				tobj.RelocCallRel32,
				func(r *tobj.Reloc) { r.Name = KernelNormalStackCloneOwnerInternalOwnerGetterSymbolV2 },
			)
		}},
		{"complete-futex", func(o *tobj.Object) {
			mutateReloc(
				o,
				"__tetra_actor_reactor_partial_join_futex_syscall_candidate_v4",
				tobj.RelocFuncAddrDisp32,
				func(r *tobj.Reloc) { r.Name = "__tetra_actor_reactor_join_futex_syscall_candidate_v3" },
			)
		}},
		{
			"truncated-context",
			func(o *tobj.Object) {
				binary.LittleEndian.PutUint64(
					o.Code[sites.Context.LiteralFieldOffset:],
					1,
				)
			},
		},
		{
			"capture-after-bind",
			func(o *tobj.Object) {
				binary.LittleEndian.PutUint64(
					o.Code[sites.Capture.LiteralFieldOffset:],
					4,
				)
			},
		},
		{"armed-record", func(o *tobj.Object) { o.Data[0] = 2 }},
		{"double-owner", func(o *tobj.Object) {
			o.Symbols = append(
				o.Symbols,
				tobj.Symbol{Name: KernelNormalStackCloneOwnerLedgerSymbolV2, Section: tobj.SymbolSectionDataV1},
			)
		}},
		{"wrong-shared-output", func(o *tobj.Object) {
			mutateReloc(
				o,
				KernelNormalStackCloneOwnerOutputSymbolV2,
				tobj.RelocDataDisp32,
				func(r *tobj.Reloc) { r.Addend = 256 },
			)
		}},
		{
			"fence-bypass",
			func(o *tobj.Object) { binary.LittleEndian.PutUint32(o.Code[sites.FenceOffset+6:], 0) },
		},
		{"caller-tuple-param", func(o *tobj.Object) { o.Symbols[0].ParamSlots = 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := actorNativeCopyObjectForTestV2(t, original)
			test.change(o)
			if err := ValidateLinuxX64KernelPartialStartupReclaimCandidateV3(
				identity,
				bindings,
				o,
			); err == nil {
				t.Fatal("substituted native admission accepted")
			}
		})
	}
	if _, err := BuildLinuxX64KernelPartialStartupReclaimCandidateV3(nil, bindings); err == nil {
		t.Fatal("missing identity accepted")
	}
	if err := ValidateLinuxX64KernelPartialStartupReclaimCandidateV3(
		identity,
		bindings,
		nil,
	); err == nil {
		t.Fatal("absent source accepted")
	}
}

func TestLinuxX64KernelPartialStartupReclaimCandidateV3SharedOwnershipModes(t *testing.T) {
	for _, test := range []struct {
		kind   kernelNormalStackCloneOwnerDataKindV3
		output bool
		name   string
		addend uint32
	}{
		{cloneStackOwnDataV2, false, "", 0}, {cloneStackOwnDataV2, true, "", 256},
		{cloneStackSharedDataForPartialV3, false, KernelNormalStackCloneOwnerLedgerSymbolV2, 0},
		{cloneStackSharedDataForPartialV3, true, KernelNormalStackCloneOwnerOutputSymbolV2, 0},
	} {
		name, addend := kernelNormalStackCloneOwnerDataReferenceV3(test.kind, test.output)
		if name != test.name || addend != test.addend {
			t.Fatal("default/named defining-owner reference differs")
		}
	}
	if kernelNormalStackCloneOwnerJoinSiteV3(
		cloneStackCompleteJoinV2,
	) != "__tetra_actor_reactor_join_futex_syscall_candidate_v3" ||
		kernelNormalStackCloneOwnerJoinSiteV3(
			cloneStackPartialJoinV3,
		) != "__tetra_actor_reactor_partial_join_futex_syscall_candidate_v4" {
		t.Fatal("fixed default/partial join origins differ")
	}
	for _, test := range []struct {
		name string
		call func()
	}{
		{"unknown-data-kind", func() { kernelNormalStackCloneOwnerDataReferenceV3(255, false) }},
		{"unknown-join-kind", func() { kernelNormalStackCloneOwnerJoinSiteV3(255) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("unknown private kind accepted")
				}
			}()
			test.call()
		})
	}
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		KernelNormalStackCloneOwnerLedgerSymbolV2,
		KernelNormalStackCloneOwnerOutputSymbolV2,
		ActorChildNativeLedgerSymbolV2,
	} {
		if count := func() int {
			n := 0
			for _, s := range object.Symbols {
				if s.Name == name {
					n++
				}
			}
			return n
		}(); count != 0 {
			t.Fatal("partial fragment defines another ledger/lease")
		}
		found := false
		for _, r := range object.Relocs {
			if r.Name == name && r.Kind == tobj.RelocDataDisp32 {
				found = true
				if r.Addend != 0 {
					t.Fatal("named definition shifted")
				}
			}
		}
		if !found {
			t.Fatal("genuine shared-owner LEA is absent")
		}
	}
}
