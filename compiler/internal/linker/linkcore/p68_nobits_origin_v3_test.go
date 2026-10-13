package linkcore

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func p68NOBITSOriginFixtureV3(t *testing.T) (*Result, *tobj.Object, *tobj.Object) {
	t.Helper()
	locator, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := execkernel.BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	const codeBase = 16
	text := make([]byte, codeBase+len(ticket.Code))
	copy(text[codeBase:], ticket.Code)
	image := &Result{
		Text: text, Data: append([]byte(nil), ticket.Data...),
		BSSSize: p68TotalBSSBytesV3, BSSAlign: 4096,
		Symbols:      map[string]int{execkernel.KernelTicketArenaBootstrapSymbolV2: codeBase},
		RDataSymbols: map[string]int{}, DataSymbols: map[string]int{},
	}
	for _, relocation := range ticket.Relocs {
		at := codeBase + int(relocation.At)
		switch relocation.Kind {
		case tobj.RelocBSSDisp32:
			image.BSSRelocs = append(
				image.BSSRelocs,
				BSSDisp32Reloc{At: at, TargetOff: p68LocatorBSSBytesV3},
			)
		case tobj.RelocDataDisp32:
			image.DataRelocs = append(image.DataRelocs, DataDisp32Reloc{At: at, TargetOff: 0})
		default:
			t.Fatalf("unexpected constructor relocation kind %d", relocation.Kind)
		}
	}
	ledger, err := captureP68OriginLedgerV3(image, []*tobj.Object{locator, ticket},
		map[*tobj.Object]p68ObjectPlacementV3{
			locator: {codeBase: 0, rdataBase: 0, dataBase: 0, bssBase: 0},
			ticket:  {codeBase: codeBase, rdataBase: 0, dataBase: 0, bssBase: p68LocatorBSSBytesV3},
		})
	if err != nil {
		t.Fatal(err)
	}
	image.p68OriginLedgerV3 = ledger
	return image, locator, ticket
}

func TestP68NOBITSOriginsV3RetainExactConstructorsAndSites(t *testing.T) {
	image, locator, ticket := p68NOBITSOriginFixtureV3(t)
	placement, err := InspectP68NOBITSOriginsV3(image, locator, ticket)
	if err != nil {
		t.Fatal(err)
	}
	if placement.LocatorBSSOffsetV3() != 0 ||
		placement.TicketBSSOffsetV3() != p68LocatorBSSBytesV3 ||
		placement.TicketBootstrapCodeAtV3() != image.BSSRelocs[0].At {
		t.Fatalf("unexpected retained placement: %+v", placement)
	}
	// A byte-identical object supplied after the ordinary link is not a
	// retained source. Identity and wire must both match the capture.
	copyTicket, err := execkernel.BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectP68NOBITSOriginsV3(image, locator, copyTicket); err == nil {
		t.Fatal("unretained identical ticket source was accepted")
	}
}

func TestP68TicketArenaConstructorWirePinV3(t *testing.T) {
	ticket, err := execkernel.BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateLinuxX64KernelTicketArenaObjectV2(ticket); err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(ticket)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wire)
	if got := fmt.Sprintf("%x", sum); got != p68TicketArenaWireSHA256V3 {
		t.Fatalf("closed ticket arena wire SHA-256 = %s, want %s", got, p68TicketArenaWireSHA256V3)
	}
}

func TestP68NOBITSOriginsV3RejectsSubstitutionAndMutation(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Result, *tobj.Object, *tobj.Object)
	}{
		{"lost origin", func(image *Result, _, _ *tobj.Object) { image.p68OriginLedgerV3 = nil }},
		{"stale ticket wire", func(_ *Result, _, ticket *tobj.Object) { ticket.Code[0] ^= 1 }},
		{
			"stale locator wire",
			func(_ *Result, locator, _ *tobj.Object) { locator.CompilerVersion = "changed" },
		},
		{"final ticket Code", func(image *Result, _, _ *tobj.Object) { image.Text[16] ^= 1 }},
		{"final ticket Data", func(image *Result, _, _ *tobj.Object) { image.Data[0] = 1 }},
		{"BSS extent", func(image *Result, _, _ *tobj.Object) { image.BSSSize++ }},
		{"BSS alignment", func(image *Result, _, _ *tobj.Object) { image.BSSAlign = 64 }},
		{"BSS order", func(image *Result, _, _ *tobj.Object) {
			image.p68OriginLedgerV3.entries[0].placement.bssBase = p68LocatorBSSBytesV3
			image.p68OriginLedgerV3.entries[1].placement.bssBase = 0
		}},
		{"bootstrap site", func(image *Result, _, _ *tobj.Object) { image.BSSRelocs[0].At++ }},
		{"bootstrap addend", func(image *Result, _, _ *tobj.Object) { image.BSSRelocs[0].TargetOff++ }},
		{
			"duplicate bootstrap",
			func(image *Result, _, _ *tobj.Object) {
				image.BSSRelocs = append(
					image.BSSRelocs,
					image.BSSRelocs[0],
				)
			},
		},
		{"guard site", func(image *Result, _, _ *tobj.Object) { image.DataRelocs[0].At++ }},
		{"guard target", func(image *Result, _, _ *tobj.Object) { image.DataRelocs[0].TargetOff++ }},
		{"duplicate guard", func(image *Result, _, _ *tobj.Object) {
			image.DataRelocs = append(image.DataRelocs, image.DataRelocs[0])
		}},
		{"excluded Code relocation", func(image *Result, _, _ *tobj.Object) {
			image.FuncAbsRelocs = append(image.FuncAbsRelocs, FuncAbs32Reloc{At: 16})
		}},
		{"excluded Data relocation", func(image *Result, _, _ *tobj.Object) {
			image.DataDataAbsRelocs = append(image.DataDataAbsRelocs, DataDataAbs64Reloc{At: 0})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			image, locator, ticket := p68NOBITSOriginFixtureV3(t)
			test.mutate(image, locator, ticket)
			if _, err := InspectP68NOBITSOriginsV3(image, locator, ticket); err == nil {
				t.Fatal("changed NOBITS source or final placement was accepted")
			}
		})
	}
}

func TestP68NOBITSOriginsV3RejectsExtraOwnerAndLedgerAlias(t *testing.T) {
	image, locator, ticket := p68NOBITSOriginFixtureV3(t)
	image.p68OriginLedgerV3.entries = append(image.p68OriginLedgerV3.entries,
		image.p68OriginLedgerV3.entries[0])
	if _, err := InspectP68NOBITSOriginsV3(image, locator, ticket); err == nil {
		t.Fatal("duplicate retained owner was accepted")
	}

	image, locator, ticket = p68NOBITSOriginFixtureV3(t)
	image.p68OriginLedgerV3.entries[1].placement.codeBase = 0
	if _, err := InspectP68NOBITSOriginsV3(image, locator, ticket); err == nil {
		t.Fatal("aliased retained Code placement was accepted")
	}
}

func TestP68OriginLedgerV3CapturedByActualRTMOrdinaryLink(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	probe := &tobj.Object{
		Target: "linux-x64", Module: "p68-origin-probe",
		RequirementProfile: &profile,
		Code:               []byte{0xc3},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, provider)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan, []*tobj.Object{probe, provider}, "main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if ordinary.p68OriginLedgerV3 == nil ||
		ordinary.p68OriginLedgerV3.image != ordinary ||
		len(ordinary.p68OriginLedgerV3.entries) != 1 {
		t.Fatal("ordinary RTM link did not retain exact filtered source origin")
	}
	placement, err := ordinary.p68OriginLedgerV3.placementForV3(probe)
	if err != nil || placement.codeBase != ordinary.Symbols["main"] ||
		placement.bssBase != -1 {
		t.Fatalf("probe source placement = %+v, %v", placement, err)
	}
	if _, err := ordinary.p68OriginLedgerV3.placementForV3(provider); err == nil {
		t.Fatal("filtered replaceable provider appeared in ordinary origin ledger")
	}
}

func TestP68NOBITSOriginsV3InspectActualRTMOrdinaryPlacement(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	locator, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := execkernel.BuildLinuxX64KernelTicketArenaObjectV2()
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
		Target: "linux-x64", Module: "p68-nobits-probe",
		RequirementProfile: &profile, Code: []byte{0xc3},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileKernelCombined, provider)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan, []*tobj.Object{main, locator, ticket, provider}, "main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	placement, err := InspectP68NOBITSOriginsV3(ordinary, locator, ticket)
	if err != nil {
		t.Fatal(err)
	}
	if placement.LocatorBSSOffsetV3() != 0 ||
		placement.TicketBSSOffsetV3() != p68LocatorBSSBytesV3 ||
		placement.TicketBootstrapCodeAtV3() != ordinary.BSSRelocs[0].At {
		t.Fatalf("actual RTM ordinary placement = %+v", placement)
	}
	// This ordinary placement check does not select the V1 RTM image, which
	// cannot carry or patch these NOBITS regions in its final ELF.
}
