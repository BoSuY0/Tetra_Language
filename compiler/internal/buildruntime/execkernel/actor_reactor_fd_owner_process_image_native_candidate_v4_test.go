package execkernel

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestActorReactorFDOwnerProcessImageV4FixedReclaimVariant(t *testing.T) {
	predecessor, predecessorSites, err := buildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	object, err := BuildActorReactorFDOwnerProcessImageNativeCandidateV4()
	if err != nil {
		t.Fatal(err)
	}
	sites, err := ActorReactorFDOwnerProcessImageNativeCandidateSitesV4()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorReactorFDOwnerNativeCandidateV3(predecessor); err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(object); err != nil {
		t.Fatal(err)
	}
	if ValidateActorReactorFDOwnerNativeCandidateV3(object) == nil ||
		ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(predecessor) == nil {
		t.Fatal("distinct constructor identities were substituted")
	}
	if predecessor.Module != "__tetra_actor_reactor_fd_owner_native_candidate_v3" ||
		predecessor.CompilerVersion != "tetra-actor-reactor-fd-owner-native-candidate-v3" ||
		object.Module != actorReactorProcessImageModuleV4 ||
		object.CompilerVersion != actorReactorProcessImageCompilerVersionV4 {
		t.Fatal("genuine predecessor or process-image constructor identity changed")
	}
	if !bytes.Equal(object.Code, predecessor.Code) || !bytes.Equal(object.Data, predecessor.Data) ||
		len(
			object.Data,
		) != 2112 || object.BSSBytes != ActorReactorFDPhysicalBytesV3 || object.BSSAlign != 4096 {
		t.Fatal("process-image choice changed native Code, phase bytes, Data or owned BSS")
	}
	if len(object.Relocs) != len(predecessor.Relocs) {
		t.Fatal("native relocation inventory changed")
	}
	reclaimIndex := -1
	for index, previous := range predecessor.Relocs {
		actual := object.Relocs[index]
		if previous.Kind == tobj.RelocCallRel32 && previous.At == uint32(predecessorSites.ReclaimCallAt) {
			if reclaimIndex != -1 || previous.Name != actorReactorStackReclaimV3 ||
				actual.Name != actorReactorStackProcessImageReclaimV4 {
				t.Fatal("new Memory reclaim was not authored at the sole genuine E8")
			}
			reclaimIndex = index
			actual.Name = previous.Name
		}
		if !reflect.DeepEqual(actual, previous) {
			t.Fatalf("unexpected native relocation drift at %d", index)
		}
	}
	if reclaimIndex == -1 {
		t.Fatal("actual process-image reclaim edge absent")
	}
	at := sites.ReclaimCallAt
	if at < 1 || at+4 > len(object.Code) || object.Code[at-1] != 0xe8 ||
		actorReactorProcessImageReturnV4(
			t,
			object,
			"__tetra_actor_reactor_stack_reclaim_return_v3",
		) != uint32(
			at+4,
		) {
		t.Fatal("real noarg reclaim CALL/return origin changed")
	}
	matched := 0
	for index, edge := range sites.MemoryCalls {
		if edge.CallDisplacementAt != at {
			continue
		}
		matched++
		if edge.TargetSymbol != actorReactorStackProcessImageReclaimV4 ||
			edge.ReturnSymbol != "__tetra_actor_reactor_stack_reclaim_return_v3" ||
			edge.ExpectedTargetImmediateAt < 2 || edge.ExpectedTargetImmediateAt+8 > len(object.Code) ||
			binary.LittleEndian.Uint64(
				object.Code[edge.ExpectedTargetImmediateAt:edge.ExpectedTargetImmediateAt+8],
			) != 0 {
			t.Fatal("new reclaim origin is supplied, armed, or detached from its emitted gate")
		}
		sites.MemoryCalls[index].TargetSymbol = actorReactorStackReclaimV3
	}
	if matched != 1 || !reflect.DeepEqual(sites, predecessorSites) {
		t.Fatal("another native site or source edge changed")
	}
	// This test-only projection compares every other serialized field. The
	// production builder never copies, normalizes, or restamps a raw object.
	comparison := *object
	comparison.Module = predecessor.Module
	comparison.CompilerVersion = predecessor.CompilerVersion
	comparison.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
	comparison.Relocs[reclaimIndex].Name = actorReactorStackReclaimV3
	gotWire, err := tobj.MarshalObject(&comparison)
	if err != nil {
		t.Fatal(err)
	}
	wantWire, err := tobj.MarshalObject(predecessor)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotWire, wantWire) {
		t.Fatal("process-image variant changed another complete predecessor wire field")
	}
}

func TestActorReactorFDOwnerProcessImageV4RejectsSubstitution(t *testing.T) {
	object, err := BuildActorReactorFDOwnerProcessImageNativeCandidateV4()
	if err != nil {
		t.Fatal(err)
	}
	sites, err := ActorReactorFDOwnerProcessImageNativeCandidateSitesV4()
	if err != nil {
		t.Fatal(err)
	}
	if ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(nil) == nil {
		t.Fatal("absent constructor accepted")
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"old-reclaim-target", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Kind == tobj.RelocCallRel32 &&
					o.Relocs[index].At == uint32(sites.ReclaimCallAt) {
					o.Relocs[index].Name = actorReactorStackReclaimV3
					return
				}
			}
			t.Fatal("actual reclaim relocation absent")
		}},
		{"caller-armed-origin", func(o *tobj.Object) {
			for _, edge := range sites.MemoryCalls {
				if edge.CallDisplacementAt == sites.ReclaimCallAt {
					o.Code[edge.ExpectedTargetImmediateAt] = 1
					return
				}
			}
			t.Fatal("actual reclaim origin gate absent")
		}},
		{"borrowed-tail", func(o *tobj.Object) { o.BSSBytes = ActorReactorFDLogicalBytesV3 }},
		{"prefilled-join", func(o *tobj.Object) { o.Data[actorReactorStartupJoinedOffsetV3] = 2 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *object
			changed.Code = append([]byte(nil), object.Code...)
			changed.Data = append([]byte(nil), object.Data...)
			changed.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			mutation.edit(&changed)
			if ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(&changed) == nil {
				t.Fatal("substituted process-image constructor accepted")
			}
		})
	}
	if object, _, err := buildActorReactorFDOwnerNativeVariantV3(
		actorReactorNativeVariantV3(255),
	); err == nil ||
		object != nil {
		t.Fatal("unknown private choice fell back to an emitted constructor")
	}
}

func actorReactorProcessImageReturnV4(t *testing.T, object *tobj.Object, name string) uint32 {
	t.Helper()
	count := 0
	var offset uint32
	for _, symbol := range object.Symbols {
		if symbol.Name == name && symbol.Section == tobj.SymbolSectionCodeV1 {
			count++
			offset = symbol.Offset
		}
	}
	if count != 1 {
		t.Fatalf("return %s has %d actual Code origins", name, count)
	}
	return offset
}
