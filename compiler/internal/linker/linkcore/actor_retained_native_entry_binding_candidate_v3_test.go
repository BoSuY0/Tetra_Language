package linkcore

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// These are ordinary placement fixtures. They issue no successor root, role,
// native entry origin, runtime frame, FS identity or admission capability.
func actorRetainedOrdinaryPlacementInputsV3(
	t *testing.T,
) ([]*tobj.Object, *tobj.Object, []tobj.ObjectRequirementProfileV1) {
	t.Helper()
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	main := &tobj.Object{
		Target:             "linux-x64",
		Module:             "ordinary-placement-main-only",
		RequirementProfile: &profile,
		Code:               []byte{0x0f, 0x0b, 0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{
			{
				Name:         "__rtm_actor_retained_native_fatal_main_v3",
				Section:      tobj.SymbolSectionCodeV1,
				HasSignature: true,
				ReturnSlots:  1,
			},
		},
		Relocs: []tobj.Reloc{
			{At: 3, Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeWorkerAttachV2Symbol},
		},
	}
	bss := &tobj.Object{
		Target: "linux-x64", Module: "ordinary-placement-owned-bss-only", RequirementProfile: &profile,
		Code: []byte{0x48, 0x8d, 0x05, 0, 0, 0, 0, 0xc3}, Data: make([]byte, 16),
		BSSBytes: 4096, BSSAlign: 4096,
		Relocs: []tobj.Reloc{{At: 3, Kind: tobj.RelocBSSDisp32}},
	}
	return []*tobj.Object{main, bss}, full, []tobj.ObjectRequirementProfileV1{profile}
}

func TestActorRetainedNativeUnboundPlacementV3IsInertAndBreaksAllViews(t *testing.T) {
	objects, full, roots := actorRetainedOrdinaryPlacementInputsV3(t)
	placement, err := LinkActorRetainedNativeUnboundPlacementV3(objects, full, roots, 64)
	if err != nil {
		t.Fatal(err)
	}
	if placement.result.runtimeTrustOrdinary.plan != nil || len(placement.reserved) != 18 ||
		len(
			placement.public,
		) != 1 || placement.placements[1].BSSBytes != 4096 || placement.placements[1].BSSAlign != 4096 ||
		len(
			placement.result.Text,
		) >= 64+len(
			full.Code,
		) || !bytes.Equal(placement.result.Text[:2], []byte{0x0f, 0x0b}) {
		t.Fatal("lower helper exposed authority, full Memory body, or executable reservation")
	}
	view, err := placement.ResultViewV3()
	if err != nil {
		t.Fatal(err)
	}
	if view.runtimeTrustOrdinary != nil || view.p68OriginLedgerV3 != nil ||
		view.objectBSSBases != nil {
		t.Fatal("ordinary view leaked private binding or origin ledger")
	}
	refs, err := placement.DeferredPublicReferencesV3()
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(view.Text[refs[0].At:refs[0].At+4]) != 0 {
		t.Fatal("public provider CALL was armed")
	}
	places, err := placement.PlacementsV3()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := placement.OrdinaryOutputDigestV3()
	if err != nil {
		t.Fatal(err)
	}
	view.Text[0] = 0
	view.Data[0] = 1
	view.ObjectContractTable[0] ^= 1
	refs[0].At = 0
	places[1].BSSOffset = 0
	objects[0].Code[0] = 0
	objects[0].Symbols[0].Name = "caller-copy-only"
	full.Code[0] ^= 1
	roots[0].Rows[0].Digest[0] ^= 1
	if err := placement.VerifyUnboundV3(); err != nil {
		t.Fatal("detached/caller alias changed inert owner", err)
	}
	current, err := placement.OrdinaryOutputDigestV3()
	if err != nil || current != digest {
		t.Fatal("view mutation changed output identity", err)
	}
}

func TestActorRetainedNativeUnboundPlacementV3RefusesSourceAndOutputMutation(t *testing.T) {
	for _, mutate := range []func(*ActorRetainedNativeUnboundPlacementV3){
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.result.Text[0] = 0x90 },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.result.Data[0] = 1 },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.objects[0].Code[0] ^= 1 },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.full.Code[0] ^= 1 },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.placements[1].BSSOffset++ },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.public[0].At++ },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.public[0].SourceIndex = 1 },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.public[0].Kind = tobj.RelocFuncAddrDisp32 },
		func(p *ActorRetainedNativeUnboundPlacementV3) { p.placements[0].BSSAlign = 4096 },
		func(p *ActorRetainedNativeUnboundPlacementV3) {
			delete(
				p.result.runtimeTrustOrdinary.providerSymbols,
				runtimeabi.MemoryRuntimeWorkerAttachV2Symbol,
			)
		},
	} {
		objects, full, roots := actorRetainedOrdinaryPlacementInputsV3(t)
		p, err := LinkActorRetainedNativeUnboundPlacementV3(objects, full, roots, 64)
		if err != nil {
			t.Fatal(err)
		}
		mutate(p)
		if err := p.VerifyUnboundV3(); err == nil {
			t.Fatal("mutated ordinary source/output accepted")
		}
		if _, err := p.ResultViewV3(); err == nil {
			t.Fatal("mutated owner yielded a view")
		}
	}
}

func TestActorRetainedNativeUnboundPlacementV3RefusesReservedDuplicateUnresolvedAndPrivateRoot(
	t *testing.T,
) {
	for _, mutate := range []func([]*tobj.Object, *tobj.Object){
		func(objects []*tobj.Object, full *tobj.Object) { full.Code[0] ^= 1 },
		func(objects []*tobj.Object, full *tobj.Object) { objects[1] = full },
		func(objects []*tobj.Object, full *tobj.Object) {
			objects[1].Symbols = []tobj.Symbol{
				{Name: runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, Section: tobj.SymbolSectionCodeV1},
			}
		},
		func(objects []*tobj.Object, full *tobj.Object) {
			objects[1].Symbols = []tobj.Symbol{objects[0].Symbols[0]}
		},
		func(objects []*tobj.Object, full *tobj.Object) {
			objects[0].Relocs[0].Name = "unrelated_missing_target"
		},
		func(objects []*tobj.Object, full *tobj.Object) {
			objects[0].Relocs[0].Name = runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1
		},
		func(objects []*tobj.Object, full *tobj.Object) { objects[0].Relocs[0].Addend = 1 },
		func(objects []*tobj.Object, full *tobj.Object) { objects[0].Code[3] = 1 },
	} {
		objects, full, roots := actorRetainedOrdinaryPlacementInputsV3(t)
		mutate(objects, full)
		if _, err := LinkActorRetainedNativeUnboundPlacementV3(objects, full, roots, 64); err == nil {
			t.Fatal("invalid ordinary exclusion/reservation/target accepted")
		}
	}
	objects, full, roots := actorRetainedOrdinaryPlacementInputsV3(t)
	for _, size := range []uint32{0, 5, (64 << 10) + 1} {
		if _, err := LinkActorRetainedNativeUnboundPlacementV3(objects, full, roots, size); err == nil {
			t.Fatal("invalid inert reservation size accepted")
		}
	}
	var nilPlacement *ActorRetainedNativeUnboundPlacementV3
	if nilPlacement.VerifyUnboundV3() == nil {
		t.Fatal("nil ordinary placement accepted")
	}
}
