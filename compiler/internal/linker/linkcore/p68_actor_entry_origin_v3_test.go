package linkcore

import (
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func p68ActorBridgeOrdinaryFixtureV3(
	t *testing.T,
) (*Result, *tobj.Object, *tobj.Object, *tobj.Object) {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := memrt.BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	bridge, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	actor, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	main := &tobj.Object{
		Target: "linux-x64", Module: "p68-actor-entry-probe",
		RequirementProfile: &profile, Code: []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileKernelCombined, provider)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan, []*tobj.Object{main, provider, maintenance, bridge, root, actor}, "main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	return ordinary, bridge, root, actor
}

func TestP68ActorBridgeOriginV3RetainsActualOrdinaryPlacement(t *testing.T) {
	image, bridge, root, actor := p68ActorBridgeOrdinaryFixtureV3(t)
	origin, err := InspectP68ActorBridgeOriginV3(image, bridge, root, actor)
	if err != nil {
		t.Fatal(err)
	}
	if origin.BridgeCodeOffsetV3() != image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2] ||
		origin.RootCodeOffsetV3() != image.Symbols[trustedunits.ActorRuntimeRootBootstrapSymbolV2] ||
		origin.ActorCodeOffsetV3() != image.Symbols[trustedunits.ActorTaskOwnerBootstrapSymbolV2] ||
		origin.SourceDataOffsetV3() != image.DataSymbols[trustedunits.ActorRuntimeEntrySourceSymbolV2] {
		t.Fatalf("retained Actor bridge placement = %+v", origin)
	}
	copyBridge, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectP68ActorBridgeOriginV3(image, copyBridge, root, actor); err == nil {
		t.Fatal("byte-identical unretained bridge was accepted")
	}
	copyRoot, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectP68ActorBridgeOriginV3(image, bridge, copyRoot, actor); err == nil {
		t.Fatal("byte-identical unretained root was accepted")
	}
	copyActor, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectP68ActorBridgeOriginV3(image, bridge, root, copyActor); err == nil {
		t.Fatal("byte-identical unretained Actor owner was accepted")
	}
}

func TestP68ActorBridgeOriginV3RejectsMutation(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Result, *tobj.Object, *tobj.Object)
	}{
		{"lost ledger", func(image *Result, _, _ *tobj.Object) { image.p68OriginLedgerV3 = nil }},
		{"bridge constructor", func(_ *Result, bridge, _ *tobj.Object) { bridge.Code[0] ^= 1 }},
		{"root constructor", func(_ *Result, _, root *tobj.Object) { root.Data[0] = 1 }},
		{"final bridge Code", func(image *Result, bridge, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2]
			image.Text[at] = bridge.Code[0] ^ 1
		}},
		{"final root Code", func(image *Result, _, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeRootBootstrapSymbolV2]
			image.Text[at] ^= 1
		}},
		{"source Data", func(image *Result, _, _ *tobj.Object) {
			image.Data[image.DataSymbols[trustedunits.ActorRuntimeEntrySourceSymbolV2]+8] = 1
		}},
		{"root CALL", func(image *Result, bridge, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2] + int(bridge.Relocs[1].At)
			image.Text[at] ^= 1
		}},
		{"Data LEA site", func(image *Result, bridge, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2] + int(bridge.Relocs[0].At)
			for index := range image.DataRelocs {
				if image.DataRelocs[index].At == at {
					image.DataRelocs[index].At++
					return
				}
			}
		}},
		{"Data LEA field", func(image *Result, bridge, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2] + int(bridge.Relocs[0].At)
			image.Text[at] = 1
		}},
		{"Data LEA target", func(image *Result, _, _ *tobj.Object) {
			for index := range image.DataRelocs {
				if image.DataRelocs[index].TargetOff ==
					image.DataSymbols[trustedunits.ActorRuntimeEntrySourceSymbolV2] {
					image.DataRelocs[index].TargetOff++
					return
				}
			}
		}},
		{"root ordinary CALL", func(image *Result, _, root *tobj.Object) {
			for _, relocation := range root.Relocs {
				if relocation.Kind == tobj.RelocCallRel32 &&
					relocation.Name == trustedunits.ActorTaskOwnerBootstrapSymbolV2 {
					at := image.Symbols[trustedunits.ActorRuntimeRootBootstrapSymbolV2] + int(relocation.At)
					image.Text[at] ^= 1
					return
				}
			}
		}},
		{"root deferred CALL field", func(image *Result, _, root *tobj.Object) {
			for _, relocation := range root.Relocs {
				if relocation.Kind == tobj.RelocCallRel32 &&
					relocation.Name != trustedunits.ActorTaskOwnerBootstrapSymbolV2 {
					at := image.Symbols[trustedunits.ActorRuntimeRootBootstrapSymbolV2] + int(relocation.At)
					image.Text[at] = 1
					return
				}
			}
		}},
		{"root deferred target record", func(image *Result, _, root *tobj.Object) {
			base := image.Symbols[trustedunits.ActorRuntimeRootBootstrapSymbolV2]
			for index := range image.runtimeTrustOrdinary.deferredCalls {
				at := image.runtimeTrustOrdinary.deferredCalls[index].At
				if at >= base && at < base+len(root.Code) {
					image.runtimeTrustOrdinary.deferredCalls[index].Name = "foreign"
					return
				}
			}
		}},
		{"root Data LEA target", func(image *Result, _, root *tobj.Object) {
			base := image.Symbols[trustedunits.ActorRuntimeRootBootstrapSymbolV2]
			for index := range image.DataRelocs {
				at := image.DataRelocs[index].At
				if at >= base && at < base+len(root.Code) {
					image.DataRelocs[index].TargetOff++
					return
				}
			}
		}},
		{"extra import", func(image *Result, _, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2]
			image.ImportCalls = append(image.ImportCalls, ImportCallRel32Reloc{At: at, Name: "foreign"})
		}},
		{"extra BSS", func(image *Result, _, _ *tobj.Object) {
			at := image.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2]
			image.BSSRelocs = append(image.BSSRelocs, BSSDisp32Reloc{At: at})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			image, bridge, root, actor := p68ActorBridgeOrdinaryFixtureV3(t)
			test.mutate(image, bridge, root)
			if _, err := InspectP68ActorBridgeOriginV3(image, bridge, root, actor); err == nil {
				t.Fatal("changed Actor entry source or final placement was accepted")
			}
		})
	}
}
