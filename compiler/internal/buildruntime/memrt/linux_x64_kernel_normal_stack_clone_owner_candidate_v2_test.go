package memrt

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64KernelNormalStackCloneOwnerCandidateV2DistinctConstructor(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
		identity,
		bindings,
		object,
	); err != nil {
		t.Fatal(err)
	}
	if len(object.Symbols) != 10 || len(object.Data) != 320 ||
		!bytes.Equal(object.Data, make([]byte, 320)) {
		t.Fatal("distinct private ledger256 and public lease64 geometry differ")
	}
	for _, name := range []string{
		KernelNormalStackCloneOwnerCreateSymbolV2, KernelNormalStackCloneOwnerArmSymbolV2,
		KernelNormalStackCloneOwnerResultSymbolV2, KernelNormalStackCloneOwnerAbortSymbolV2,
		KernelNormalStackCloneOwnerReclaimSymbolV2, KernelNormalStackCloneOwnerBindChildrenSymbolV2,
	} {
		var symbol tobj.Symbol
		for _, candidate := range object.Symbols {
			if candidate.Name == name {
				symbol = candidate
				break
			}
		}
		if symbol.Name != name || !symbol.HasSignature || symbol.ParamSlots != 0 ||
			symbol.ReturnSlots != 1 || !symbol.HasContractDigest {
			t.Fatal("fixed noarg native operation differs")
		}
		actorNativeSymbolCodeForTestV2(t, object, name)
	}
	if object.Symbols[len(object.Symbols)-2].Name != KernelNormalStackCloneOwnerLedgerSymbolV2 ||
		object.Symbols[len(object.Symbols)-2].Section != tobj.SymbolSectionDataV1 ||
		object.Symbols[len(object.Symbols)-2].Offset != 0 ||
		object.Symbols[len(object.Symbols)-1].Name != KernelNormalStackCloneOwnerOutputSymbolV2 ||
		object.Symbols[len(object.Symbols)-1].Section != tobj.SymbolSectionDataV1 ||
		object.Symbols[len(object.Symbols)-1].Offset != 256 {
		t.Fatal("constructor-owned private ledger/output origins differ")
	}
	if runtimeabi.KernelNormalStackCandidateLeaseBytesV1 != 64 ||
		runtimeabi.WorkerShadowContextBytesV1 != 64 ||
		runtimeabi.KernelNormalStackCandidateExtentV1 != 270336 {
		t.Fatal("public predecessor geometry changed")
	}
	create := actorNativeSymbolCodeForTestV2(t, object, KernelNormalStackCloneOwnerCreateSymbolV2)
	for _, number := range []byte{9, 10} {
		if !bytes.Contains(create, []byte{0xb8, number, 0, 0, 0, 0x0f, 0x05}) {
			t.Fatal("real guarded mmap/center mprotect is absent")
		}
	}
	arm := actorNativeSymbolCodeForTestV2(t, object, KernelNormalStackCloneOwnerArmSymbolV2)
	bind := actorNativeSymbolCodeForTestV2(t, object, KernelNormalStackCloneOwnerBindChildrenSymbolV2)
	for _, body := range [][]byte{arm, bind} {
		if bytes.Contains(body, []byte{0xb8, 11, 0, 0, 0, 0x0f, 0x05}) {
			t.Fatal("irreversible arm or reader bind can unmap")
		}
	}
	for _, reloc := range object.Relocs {
		if strings.Contains(reloc.Name, "__memrt_kernel_normal_stack_abort_candidate_v1") {
			t.Fatal("clone-aware ownership calls predecessor abort")
		}
	}
}

func TestLinuxX64KernelNormalStackCloneOwnerCandidateV2RejectsSourceAndChargeSubstitution(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	original, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{
			"caller-origin",
			func(o *tobj.Object) { o.Relocs[0].Name = "__tetra_actor_reactor_stack_arm_return_v3" },
		},
		{"caller-result-slot", func(o *tobj.Object) { o.Symbols[2].ParamSlots = 1 }},
		{"predecessor-ledger-state", func(o *tobj.Object) { o.Data[0] = 1 }},
		{"reader-bound", func(o *tobj.Object) { o.Data[168] = 1 }},
		{"startup-join-assertion", func(o *tobj.Object) { o.Data[176] = 1 }},
		{"source-full-generation", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == KernelNormalStackCloneOwnerFDSourceSymbolV2 &&
					o.Relocs[index].Addend == 128 {
					o.Relocs[index].Addend = 136
					return
				}
			}
			t.Fatal("exact issuer source absent")
		}},
		{"native-clone-site", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == "__tetra_actor_reactor_clone_syscall_candidate_v3" {
					o.Relocs[index].Addend = 2
					return
				}
			}
			t.Fatal("fixed actual clone site absent")
		}},
		{"startup-joined-source", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == KernelNormalStackCloneOwnerStartupJoinedSymbolV2 {
					o.Relocs[index].Name = KernelNormalStackCloneOwnerCaptureSymbolV2
					return
				}
			}
			t.Fatal("distinct startup source absent")
		}},
		{"owned-charge-extent", func(o *tobj.Object) { o.Symbols[0].ContractDigest[0] ^= 1 }},
		{"lease-publication", func(o *tobj.Object) { o.Symbols[len(o.Symbols)-1].Offset = 248 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := actorNativeCopyObjectForTestV2(t, original)
			test.mutate(candidate)
			if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
				identity,
				bindings,
				candidate,
			); err == nil {
				t.Fatal("substituted clone ownership accepted")
			}
		})
	}
	if _, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(nil, bindings); err == nil {
		t.Fatal("clone owner accepted missing integrated identity")
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
		identity,
		bindings,
		nil,
	); err == nil {
		t.Fatal("clone owner validator accepted absent actual body")
	}
}

func TestLinuxX64KernelNormalStackCloneOwnerCandidateV2ReaderAndStartupAreSeparate(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		operation string
		required  []string
	}{
		{KernelNormalStackCloneOwnerBindChildrenSymbolV2, []string{
			"__tetra_actor_reactor_stack_bind_children_return_v3", ActorChildNativeLedgerSymbolV2,
			ActorChildNativeCoordinatorSymbolV2, KernelNormalStackCloneOwnerReaderSymbolV2,
		}},
		{KernelNormalStackCloneOwnerReclaimSymbolV2, []string{
			"__tetra_actor_reactor_stack_reclaim_return_v3",
			KernelNormalStackCloneOwnerStartupJoinedSymbolV2,
			KernelNormalStackCloneOwnerInternalOwnerGetterSymbolV2,
			KernelNormalStackCloneOwnerInternalOwnerSymbolV2,
			KernelNormalStackCloneOwnerImageResourceGetterSymbolV2,
			KernelNormalStackCloneOwnerDrainSymbolV2,
			"__tetra_actor_reactor_join_futex_syscall_candidate_v3",
			"__tetra_actor_reactor_fd_capability_table_get_candidate_v3",
			"__tetra_actor_reactor_fd_registration_table_get_candidate_v3", ActorChildNativeLedgerSymbolV2,
		}},
	} {
		body := actorNativeSymbolCodeForTestV2(t, object, test.operation)
		var start uint32
		for _, symbol := range object.Symbols {
			if symbol.Name == test.operation {
				start = symbol.Offset
			}
		}
		end := start + uint32(len(body))
		for _, name := range test.required {
			present := false
			for _, reloc := range object.Relocs {
				present = present || (reloc.At >= start && reloc.At < end && reloc.Name == name)
			}
			if !present {
				t.Fatalf("fixed proof input absent: %s/%s", test.operation, name)
			}
		}
	}
	var getterCall uint32
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 &&
			reloc.Name == KernelNormalStackCloneOwnerInternalOwnerGetterSymbolV2 {
			getterCall = reloc.At
		}
	}
	var getterReturn tobj.Symbol
	for _, symbol := range object.Symbols {
		if symbol.Name == KernelNormalStackCloneOwnerInternalOwnerReturnSymbolV2 {
			getterReturn = symbol
		}
	}
	if getterCall == 0 || getterReturn.Section != tobj.SymbolSectionCodeV1 ||
		getterReturn.Offset != getterCall+4 ||
		getterReturn.HasSignature ||
		object.Code[getterCall-1] != 0xe8 {
		t.Fatal("private owner getter origin is not its actual emitted E8 return")
	}
	var resourceCall uint32
	var resourceReturn tobj.Symbol
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 &&
			reloc.Name == KernelNormalStackCloneOwnerImageResourceGetterSymbolV2 {
			resourceCall = reloc.At
		}
	}
	for _, symbol := range object.Symbols {
		if symbol.Name == KernelNormalStackCloneOwnerImageResourceReturnSymbolV2 {
			resourceReturn = symbol
		}
	}
	if resourceCall == 0 || resourceReturn.Offset != resourceCall+4 ||
		resourceReturn.Section != tobj.SymbolSectionCodeV1 ||
		resourceReturn.HasSignature ||
		object.Code[resourceCall-1] != 0xe8 {
		t.Fatal("static image evidence origin is not its actual noarg E8 return")
	}
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocRDataDisp32 && strings.Contains(reloc.Name, "image_resource") {
			t.Fatal("Memory borrows an external RData authority relocation")
		}
	}
	reclaim := actorNativeSymbolCodeForTestV2(t, object, KernelNormalStackCloneOwnerReclaimSymbolV2)
	if !bytes.Contains(reclaim, []byte{0xb8, byte(runtimeabi.MemoryRuntimeV2StatusBusy), 0, 0, 0}) {
		t.Fatal("missing whole-image writer/resource-row proof was silently accepted")
	}
}

// This is constructor agreement evidence only. The buildruntime cross-source
// regression compares these observations to the actual reactor issuer bytes.
// Neither this detached view nor a native denial fixture issues source authority.
func TestLinuxX64KernelNormalStackCloneOwnerCandidateV2ReceiverPhaseAndFullGenerations(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateKernelNormalStackCloneOwnerReceiverSitesV2(object, sites); err != nil {
		t.Fatal(err)
	}
	for _, entry := range sites {
		if binary.LittleEndian.Uint64(entry.Capture.LiteralTemplate[2:]) != 2 ||
			binary.LittleEndian.Uint64(entry.Activation.LiteralTemplate[2:]) != 0x0000010000000001 ||
			binary.LittleEndian.Uint64(entry.Context.LiteralTemplate[2:]) != 0x0000020000000001 {
			t.Fatal("receiver disagrees with genuine CAPTURED2 and distinct full64 issuer generations")
		}
	}
	bind := sites[len(sites)-1]
	if bind.Name != KernelNormalStackCloneOwnerBindChildrenSymbolV2 ||
		bind.Capture.SourceSymbol != KernelNormalStackCloneOwnerCaptureSymbolV2 ||
		bind.Context.SourceAddend != 128 || bind.Context.SourceOffset != 16 {
		t.Fatal("reader bind does not consume the real preadmission capture and issuer fields")
	}
	for _, test := range []struct {
		name  string
		site  KernelNormalStackCloneOwnerReceiverCompareV2
		value uint64
	}{
		{"premature-retained-bind", bind.Capture, 4},
		{"context-as-activation", bind.Context, cloneStackIssuedActivationGenerationV2},
		{"truncated-context", bind.Context, cloneStackIssuedContextGenerationV2 & 0xffffffff},
		{"wrong-high-activation", bind.Activation, cloneStackIssuedActivationGenerationV2 ^ (1 << 48)},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := actorNativeCopyObjectForTestV2(t, object)
			binary.LittleEndian.PutUint64(
				copy.Code[test.site.LiteralFieldOffset:test.site.LiteralFieldOffset+8],
				test.value,
			)
			if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
				identity,
				bindings,
				copy,
			); err == nil {
				t.Fatal("wrong source phase or full64 generation accepted")
			}
			if err := validateKernelNormalStackCloneOwnerReceiverSitesV2(copy, sites); err == nil {
				t.Fatal("receiver observation accepted a different actual semantic comparison")
			}
		})
	}
	detached := append([]KernelNormalStackCloneOwnerReceiverEntryV2(nil), sites...)
	detached[len(detached)-1].Capture.LiteralTemplate[2] = 4
	fresh, err := LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if fresh[len(fresh)-1].Capture.LiteralTemplate[2] != 2 {
		t.Fatal("detached mutation changed the fixed receiver constructor")
	}
	if err := validateKernelNormalStackCloneOwnerReceiverSitesV2(object, detached); err == nil {
		t.Fatal("mutated observation accepted")
	}
}

// These tests inspect real constructor rechecks and the unconditional final
// refusal. They do not supply native state, prove race freedom or execute a
// successful clone/reader/reclaim fixture.
func TestLinuxX64KernelNormalStackCloneOwnerCandidateV2FinalRechecksKeepPublicationClosed(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateKernelNormalStackCloneOwnerReceiverSitesV2(object, sites); err != nil {
		t.Fatal(err)
	}
	load64 := func(offset int32) []byte {
		out := []byte{0x48, 0x8b, 0x87, 0, 0, 0, 0}
		binary.LittleEndian.PutUint32(out[3:], uint32(offset))
		return out
	}
	for _, entry := range sites[4:] {
		t.Run(entry.Name, func(t *testing.T) {
			final := entry.Final
			if final.BeginOffset <= entry.Context.CompareOffset ||
				final.ChildSetOffset != final.BeginOffset ||
				final.ReaderOffset >= final.RuntimeOffset || final.RuntimeOffset >= final.CloneOffset ||
				final.CloneOffset >= final.ShadowOffset || final.ShadowOffset >= final.FenceOffset {
				t.Fatal("final source/runtime/clone checks do not follow the original scans")
			}
			for _, pair := range [][2]KernelNormalStackCloneOwnerReceiverCompareV2{
				{entry.Capture, final.Capture}, {
					entry.Activation,
					final.Activation,
				}, {entry.Context, final.Context},
			} {
				if pair[0].SourceSymbol != pair[1].SourceSymbol ||
					pair[0].SourceAddend != pair[1].SourceAddend ||
					pair[0].SourceOffset != pair[1].SourceOffset ||
					pair[0].LiteralTemplate != pair[1].LiteralTemplate ||
					pair[1].LoadOffset < final.BeginOffset ||
					pair[1].CompareOffset >= final.RuntimeOffset {
					t.Fatal("final phase/full generation check changed or refreshed its source")
				}
			}
			for _, offset := range []int32{8, 48, 56} {
				if !bytes.Contains(object.Code[final.CloneOffset:final.FenceOffset], load64(offset)) {
					t.Fatal("final actual clone/proof/exit observation is absent")
				}
			}
			if entry.Name == KernelNormalStackCloneOwnerReclaimSymbolV2 {
				for _, reloc := range object.Relocs {
					if reloc.At >= entry.CodeOffset && reloc.At < entry.CodeOffset+entry.CodeBytes &&
						reloc.Kind == tobj.RelocCallRel32 && reloc.At >= final.BeginOffset {
						t.Fatal("a getter/callback follows the final reclaimed-source scan")
					}
				}
			}
			fence := object.Code[final.FenceOffset:final.NextMutationOffset]
			if fence[0] != 0xb8 ||
				binary.LittleEndian.Uint32(fence[1:5]) != uint32(runtimeabi.MemoryRuntimeV2StatusBusy) ||
				fence[5] != 0xe9 ||
				int64(final.NextMutationOffset)+int64(
					int32(binary.LittleEndian.Uint32(fence[6:])),
				) != int64(final.FenceTarget) {
				t.Fatal("missing writer/accounting proof can reach publication or unmap")
			}
			for _, mutation := range []struct {
				name   string
				change func(*tobj.Object)
			}{
				{"final-runtime-check", func(o *tobj.Object) { o.Code[final.RuntimeOffset] ^= 1 }},
				{
					"final-capture-phase",
					func(o *tobj.Object) {
						binary.LittleEndian.PutUint64(
							o.Code[final.Capture.LiteralFieldOffset:],
							4,
						)
					},
				},
				{"final-context-generation", func(o *tobj.Object) {
					binary.LittleEndian.PutUint64(
						o.Code[final.Context.LiteralFieldOffset:],
						cloneStackIssuedActivationGenerationV2,
					)
				}},
				{"final-exit-check", func(o *tobj.Object) {
					at := bytes.Index(o.Code[final.CloneOffset:final.FenceOffset], load64(56))
					if at < 0 {
						t.Fatal("actual final exit load absent")
					}
					o.Code[int(final.CloneOffset)+at] ^= 1
				}},
				{"refusal-status", func(o *tobj.Object) {
					binary.LittleEndian.PutUint32(
						o.Code[final.FenceOffset+1:],
						uint32(runtimeabi.MemoryRuntimeV2StatusOK),
					)
				}},
				{
					"refusal-fallthrough",
					func(o *tobj.Object) { binary.LittleEndian.PutUint32(o.Code[final.FenceOffset+6:], 0) },
				},
			} {
				t.Run(mutation.name, func(t *testing.T) {
					copy := actorNativeCopyObjectForTestV2(t, object)
					mutation.change(copy)
					if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
						identity,
						bindings,
						copy,
					); err == nil {
						t.Fatal("changed final recheck or refusal accepted")
					}
				})
			}
			detached := append([]KernelNormalStackCloneOwnerReceiverEntryV2(nil), sites...)
			for index := range detached {
				if detached[index].Name == entry.Name {
					detached[index].Final.FenceTemplate[5] = 0x90
				}
			}
			if err := validateKernelNormalStackCloneOwnerReceiverSitesV2(object, detached); err == nil {
				t.Fatal("changed final observation accepted")
			}
			fresh, err := LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
			if err != nil {
				t.Fatal(err)
			}
			for _, actual := range fresh {
				if actual.Name == entry.Name && actual.Final.FenceTemplate[5] != 0xe9 {
					t.Fatal("detached final view changed the constructor")
				}
			}
		})
	}
}
