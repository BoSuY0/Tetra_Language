package linkcore

import (
	"bytes"
	debugelf "debug/elf"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

const (
	p68NOBITSFinalEnterAtV3    = 6
	p68NOBITSFinalShutdownAtV3 = 11
	p68NOBITSFinalMainCallAtV3 = 16
)

type p68NOBITSFinalFixtureV3 struct {
	ordinary *Result
	linked   RuntimeTrustLinkOutputV1
	locator  *tobj.Object
	ticket   *tobj.Object
}

// p68NOBITSFinalEntryStubV3 jumps over the two coordinator call sites that
// the RTM plan patches, calls main and exits with its status. The fixture
// never enters the lifecycle coordinator.
func p68NOBITSFinalEntryStubV3() []byte {
	return []byte{
		0xe9, 0x0a, 0, 0, 0, // jmp to the main call
		0xe8, 0, 0, 0, 0, // coordinator enter (not executed)
		0xe8, 0, 0, 0, 0, // coordinator shutdown (not executed)
		0xe8, 0, 0, 0, 0, // call main
		0x89, 0xc7, // mov edi,eax
		0xb8, 0x3c, 0, 0, 0, // mov eax,60
		0x0f, 0x05, // syscall
	}
}

// p68NOBITSFinalMainV3 calls the closed bootstrap, checks two arena rows,
// writes the returned arena base to stdout and requires a failed retry.
func p68NOBITSFinalMainV3(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	activation, ok := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindActivationV1, runtimeabi.ActivationTicketUnboundV1, 1,
	)
	if !ok {
		t.Fatal("activation ticket control is invalid")
	}
	batch, ok := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindBatchV1, runtimeabi.BatchTicketFreeV1, 1,
	)
	if !ok {
		t.Fatal("batch ticket control is invalid")
	}
	e := &x64.Emitter{}
	e.PushR12() // align RSP before calls
	firstCall := e.CallRel32()
	e.TestRaxRax()
	fail := []int{e.JzRel32()}
	e.Emit(0x49, 0x89, 0xc4)                   // mov r12,rax
	e.Emit(0x49, 0xf7, 0xc4, 0xff, 0x0f, 0, 0) // test r12,4095
	fail = append(fail, e.JnzRel32())
	for _, check := range []struct {
		offset uint32
		value  uint64
	}{
		{0, activation},
		{8191 * 192, batch},
	} {
		e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax,[r12+disp32]
		e.Emit(binary.LittleEndian.AppendUint32(nil, check.offset)...)
		e.MovRdxImm64(check.value)
		e.CmpRdxRax()
		fail = append(fail, e.JnzRel32())
	}
	e.PushR12()                    // the arena base is the 8 output bytes
	e.MovEaxImm32(1)               // write
	e.Emit(0xbf, 1, 0, 0, 0)       // mov edi,1
	e.Emit(0x48, 0x89, 0xe6)       // mov rsi,rsp
	e.Emit(0xba, 8, 0, 0, 0)       // mov edx,8
	e.Emit(0x0f, 0x05)             // syscall
	e.Emit(0x48, 0x83, 0xc4, 0x08) // add rsp,8
	e.Emit(0x48, 0x83, 0xf8, 0x08) // cmp rax,8
	fail = append(fail, e.JnzRel32())
	secondCall := e.CallRel32()
	e.TestRaxRax()
	fail = append(fail, e.JnzRel32()) // the one-shot retry must fail
	e.Emit(0x31, 0xc0)
	e.PopR12()
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	e.PopR12()
	e.Ret()
	for _, at := range fail {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "p68-nobits-final-probe",
		RequirementProfile: &profile, Code: e.Buf,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocCallRel32, At: uint32(firstCall),
				Name: execkernel.KernelTicketArenaBootstrapSymbolV2},
			{Kind: tobj.RelocCallRel32, At: uint32(secondCall),
				Name: execkernel.KernelTicketArenaBootstrapSymbolV2},
		},
	}
}

// newP68NOBITSFinalFixtureV3 runs the actual ordinary RTM link and one-use plan
// link, then applies the ordinary ELF-address relocations the way the Linux
// RTM writer does. Only the bootstrap NOBITS field is left unpatched.
func newP68NOBITSFinalFixtureV3(t *testing.T, extra ...*tobj.Object) p68NOBITSFinalFixtureV3 {
	t.Helper()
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
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileKernelCombined, provider)
	if err != nil {
		t.Fatal(err)
	}
	objects := []*tobj.Object{p68NOBITSFinalMainV3(t), locator, ticket, provider}
	objects = append(objects, extra...)
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan, objects, "main",
		p68NOBITSFinalEntryStubV3(), p68NOBITSFinalMainCallAtV3, 0, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	profile := make([]byte, elf.LifecycleProfileBytesV1)
	configuration := make([]byte, elf.LifecycleConfigurationBytesV1)
	sections, err := plan.SectionLayoutV1(
		len(ordinary.Text), len(ordinary.RData), len(ordinary.Data), profile, configuration,
	)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := elf.LinuxX64ActorTaskLifecycleLayoutV2(
		sections.CodeBytes, sections.RDataBytes, sections.DataBytes,
	)
	if err != nil {
		t.Fatal(err)
	}
	codeVAddr := uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	rdataVAddr := uint64(elf.LinuxX64BaseVaddr + layout.RDataOffset)
	dataVAddr := uint64(elf.LinuxX64BaseVaddr + layout.DataOffset)
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: profile, ConfigurationBytes: configuration,
		CodeVAddr: codeVAddr, RDataVAddr: rdataVAddr, DataVAddr: dataVAddr,
		ControlVAddr:          uint64(elf.LinuxX64BaseVaddr + layout.LifecycleControlOffset),
		EvidenceVAddr:         uint64(elf.LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset),
		PlanVAddr:             uint64(elf.LinuxX64BaseVaddr + layout.LifecyclePlanOffset),
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary,
		EntryStubPatches: &RuntimeTrustEntryStubPatchesV1{
			EnterAt: p68NOBITSFinalEnterAtV3, ShutdownAt: p68NOBITSFinalShutdownAtV3,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if linked.p68FinalRXOriginV3 == nil {
		t.Fatal("RTM plan link did not retain its private final origin")
	}
	if len(ordinary.FuncAbsRelocs) != 0 || len(ordinary.DataAbsRelocs) != 0 ||
		len(ordinary.DataFuncDispRelocs) != 0 || len(ordinary.DataFuncAbsRelocs) != 0 ||
		len(ordinary.DataDataAbsRelocs) != 0 || len(ordinary.IATRelocs) != 0 {
		t.Fatal("fixture has an ordinary relocation kind this helper does not apply")
	}
	for _, relocation := range ordinary.RDataRelocs {
		p68PatchFixtureDisp32V3(t, linked.Code, relocation.At, codeVAddr,
			rdataVAddr+uint64(relocation.TargetOff))
	}
	for _, relocation := range ordinary.DataRelocs {
		p68PatchFixtureDisp32V3(t, linked.Code, relocation.At, codeVAddr,
			dataVAddr+uint64(relocation.TargetOff))
	}
	return p68NOBITSFinalFixtureV3{
		ordinary: ordinary, linked: linked, locator: locator, ticket: ticket,
	}
}

func p68PatchFixtureDisp32V3(t *testing.T, code []byte, at int, codeVAddr, target uint64) {
	t.Helper()
	displacement, ok := p68RIPDisp32V3(codeVAddr, at, target)
	if !ok || at < 0 || at+4 > len(code) {
		t.Fatalf("fixture relocation at %d is out of range", at)
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(displacement))
}

func (fixture p68NOBITSFinalFixtureV3) imageV3() *elf.Image {
	linked := fixture.linked
	return &elf.Image{
		Code: linked.Code, RData: linked.RData, Data: linked.Data,
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
			ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
			FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
			ManifestDigest:           linked.ManifestDigest,
			CapabilityUnionDigest:    linked.CapabilityUnionDigest,
		},
		ActorTaskNOBITSV2: &elf.ActorTaskNOBITSRequestV2{},
		EntryOffset:       uint64(fixture.ordinary.EntryOffset),
	}
}

func (fixture p68NOBITSFinalFixtureV3) placeV3() (P68NOBITSFinalV3, error) {
	return PlaceP68NOBITSFinalV3(
		fixture.ordinary, &fixture.linked, fixture.locator, fixture.ticket,
	)
}

func TestP68NOBITSFinalV3PlacesExactNOBITSTicketArenaSection(t *testing.T) {
	fixture := newP68NOBITSFinalFixtureV3(t)
	final, err := fixture.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	ledger := fixture.ordinary.p68OriginLedgerV3
	if len(ledger.nobitsFinal) != 1 || ledger.nobitsFinal[0].locator != fixture.locator ||
		ledger.nobitsFinal[0].ticket != fixture.ticket ||
		ledger.nobitsFinal[0].placement != final {
		t.Fatalf("origin ledger did not record exactly one final NOBITS origin")
	}
	if final.TicketBytesV3() != 1_572_864 || final.LocatorBytesV3() != 4096 ||
		final.TicketVAddrV3()%4096 != 0 ||
		final.TicketVAddrV3() != final.LocatorVAddrV3()+4096 ||
		final.TicketBootstrapCodeAtV3() != fixture.ordinary.BSSRelocs[0].At {
		t.Fatalf("final NOBITS placement = %+v", final)
	}
	inspected, err := InspectP68NOBITSFinalV3(fixture.ordinary, fixture.linked.Code)
	if err != nil || inspected != final {
		t.Fatalf("retained final placement = %+v, %v", inspected, err)
	}

	path := filepath.Join(t.TempDir(), "p68-nobits-final")
	if err := elf.WriteELF64LinuxX64(path, fixture.imageV3()); err != nil {
		t.Fatal(err)
	}
	file, err := debugelf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var ticketSection, locatorSection *debugelf.Section
	nobits := 0
	for _, section := range file.Sections {
		switch section.Name {
		case ".bss.tetra.kernel.actor_ticket_arena.v2":
			if ticketSection != nil {
				t.Fatal("ticket arena section is duplicated")
			}
			ticketSection = section
		case ".bss.tetra.actor.p68.locator.v2":
			locatorSection = section
		}
		if section.Type == debugelf.SHT_NOBITS {
			nobits++
		}
	}
	if ticketSection == nil || ticketSection.Type != debugelf.SHT_NOBITS ||
		ticketSection.Size != 1_572_864 || ticketSection.Addralign != 4096 ||
		ticketSection.Flags != debugelf.SHF_ALLOC|debugelf.SHF_WRITE ||
		ticketSection.Addr != final.TicketVAddrV3() {
		t.Fatalf("ticket arena section = %#v, final %#x", ticketSection, final.TicketVAddrV3())
	}
	if locatorSection == nil || locatorSection.Type != debugelf.SHT_NOBITS ||
		locatorSection.Size != 4096 || locatorSection.Addr != final.LocatorVAddrV3() ||
		nobits != 5 {
		t.Fatalf("locator section = %#v, NOBITS sections %d", locatorSection, nobits)
	}
	ticketStart, ticketEnd := ticketSection.Addr, ticketSection.Addr+ticketSection.Size
	for _, section := range file.Sections {
		if section == ticketSection || section.Flags&debugelf.SHF_ALLOC == 0 {
			continue
		}
		if section.Addr < ticketEnd && ticketStart < section.Addr+section.Size {
			t.Fatalf("section %s overlaps the ticket arena", section.Name)
		}
	}
	var rw *debugelf.Prog
	for _, prog := range file.Progs {
		if prog.Type == debugelf.PT_LOAD && prog.Flags == debugelf.PF_R|debugelf.PF_W {
			rw = prog
		}
	}
	if rw == nil || rw.Vaddr+rw.Memsz != ticketEnd {
		t.Fatalf("RW load does not end at the ticket arena: %#v", rw)
	}
	text := file.Section(".text")
	if text == nil {
		t.Fatal("final image has no .text")
	}
	code, err := text.Data()
	if err != nil {
		t.Fatal(err)
	}
	at := final.TicketBootstrapCodeAtV3()
	target, ok := p68DecodeRIPDisp32V3(code, text.Addr, at)
	if !ok || target != ticketSection.Addr ||
		!bytes.Equal(code[at-3:at], []byte{0x4c, 0x8d, 0x05}) {
		t.Fatalf("final bootstrap LEA targets %#x, want arena %#x", target, ticketSection.Addr)
	}
	symbols, err := file.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, symbol := range symbols {
		if symbol.Name == "__tetra_kernel_ticket_arena_v2" {
			found = symbol.Value == ticketSection.Addr && symbol.Size == 1_572_864
		}
	}
	if !found {
		t.Fatal("ticket arena inspection symbol does not name the placed extent")
	}
}

func TestP68NOBITSFinalV3RejectsSecondPlacement(t *testing.T) {
	fixture := newP68NOBITSFinalFixtureV3(t)
	first, err := fixture.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	code := bytes.Clone(fixture.linked.Code)
	if _, err := fixture.placeV3(); err == nil ||
		!strings.Contains(err.Error(), "RTM1018") {
		t.Fatalf("second final placement was not rejected as reuse: %v", err)
	}
	ledger := fixture.ordinary.p68OriginLedgerV3
	if len(ledger.nobitsFinal) != 1 || ledger.nobitsFinal[0].placement != first ||
		!bytes.Equal(code, fixture.linked.Code) {
		t.Fatal("rejected second placement changed the ledger or final Code")
	}
	ledger.nobitsFinal = append(ledger.nobitsFinal, ledger.nobitsFinal[0])
	if _, err := InspectP68NOBITSFinalV3(fixture.ordinary, fixture.linked.Code); err == nil {
		t.Fatal("ledger with two final NOBITS origins was accepted")
	}

	// A second NOBITS owner in the same image cannot be placed beside the arena.
	extra, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	extra.Module = "p68-second-nobits-owner"
	second := newP68NOBITSFinalFixtureV3(t, extra)
	if _, err := second.placeV3(); err == nil ||
		!strings.Contains(err.Error(), "final BSS extent") {
		t.Fatalf("image with a second NOBITS owner was not rejected: %v", err)
	}
	if len(second.ordinary.p68OriginLedgerV3.nobitsFinal) != 0 {
		t.Fatal("rejected second NOBITS owner left a final origin")
	}
}

func TestP68NOBITSFinalV3RejectsSizeMismatch(t *testing.T) {
	for _, test := range []struct {
		name   string
		want   string
		mutate func(*p68NOBITSFinalFixtureV3)
	}{
		{"ordinary BSS extent", "final BSS extent", func(f *p68NOBITSFinalFixtureV3) {
			f.ordinary.BSSSize += 4096
		}},
		{"ticket source extent", "ticket source differs", func(f *p68NOBITSFinalFixtureV3) {
			f.ticket.BSSBytes -= 4096
		}},
		{"locator source extent", "locator source", func(f *p68NOBITSFinalFixtureV3) {
			f.locator.BSSBytes = 8192
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newP68NOBITSFinalFixtureV3(t)
			code := bytes.Clone(fixture.linked.Code)
			test.mutate(&fixture)
			_, err := fixture.placeV3()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("NOBITS size mismatch was not rejected by %q: %v", test.want, err)
			}
			if len(fixture.ordinary.p68OriginLedgerV3.nobitsFinal) != 0 ||
				!bytes.Equal(code, fixture.linked.Code) {
				t.Fatal("rejected size mismatch changed the ledger or final Code")
			}
		})
	}

	fixture := newP68NOBITSFinalFixtureV3(t)
	final, err := fixture.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*P68NOBITSFinalV3)
	}{
		{"short arena", func(f *P68NOBITSFinalV3) { f.layout.DataMemorySize -= 4096 }},
		{"long arena", func(f *P68NOBITSFinalV3) { f.layout.DataMemorySize++ }},
		{"locator gap", func(f *P68NOBITSFinalV3) {
			f.layout.ActorTaskTicketOffset += 4096
			f.layout.DataMemorySize += 4096
			f.ticketVAddr += 4096
		}},
		{"unaligned arena", func(f *P68NOBITSFinalV3) {
			f.layout.ActorTaskLocatorOffset += 64
			f.layout.ActorTaskTicketOffset += 64
			f.layout.DataMemorySize += 64
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := final
			test.mutate(&changed)
			if err := p68NOBITSFinalExtentsV3(changed); err == nil ||
				!strings.Contains(err.Error(), "size mismatch") {
				t.Fatalf("changed NOBITS extent was not a size mismatch: %v", err)
			}
		})
	}
}

func TestP68NOBITSFinalV3RejectsOverlap(t *testing.T) {
	fixture := newP68NOBITSFinalFixtureV3(t)
	final, err := fixture.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := p68NOBITSFinalExtentsV3(final); err != nil {
		t.Fatal(err)
	}
	for _, shift := range []int{
		4096,                           // locator inside the plan pages
		elf.LifecyclePlanPageBytesV1,   // locator on the plan base
		elf.LifecyclePageExtentBytesV1, // locator on the control page
		elf.LifecyclePageExtentBytesV1 + // arena over file-backed Data
			(final.layout.LifecycleControlOffset - final.layout.DataOffset),
	} {
		changed := final
		changed.layout.ActorTaskLocatorOffset -= shift
		changed.layout.ActorTaskTicketOffset -= shift
		changed.layout.DataMemorySize -= shift
		changed.locatorVAddr -= uint64(shift)
		changed.ticketVAddr -= uint64(shift)
		if err := p68NOBITSFinalExtentsV3(changed); err == nil ||
			!strings.Contains(err.Error(), "overlap") {
			t.Fatalf("NOBITS extent shifted by %d was not an overlap: %v", shift, err)
		}
	}
}

func TestP68NOBITSFinalV3RejectsChangedV1Geometry(t *testing.T) {
	fixture := newP68NOBITSFinalFixtureV3(t)
	final, err := fixture.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*P68NOBITSFinalV3)
	}{
		{"plan page", func(f *P68NOBITSFinalV3) { f.layout.LifecyclePlanOffset += 4096 }},
		{"file-backed NOBITS", func(f *P68NOBITSFinalV3) { f.layout.FileSize += 4096 }},
		{"generic NOBITS", func(f *P68NOBITSFinalV3) { f.layout.BSSOffset = 4096 }},
		{"Code size", func(f *P68NOBITSFinalV3) { f.codeBytes += 4096 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := final
			test.mutate(&changed)
			if err := p68NOBITSFinalExtentsV3(changed); err == nil ||
				!strings.Contains(err.Error(), "V1 geometry") {
				t.Fatalf("changed V1 lifecycle geometry was accepted: %v", err)
			}
		})
	}
}

func TestP68NOBITSFinalV3RejectsUnboundOrChangedFinalImage(t *testing.T) {
	ticketPlacement := func(t *testing.T, f *p68NOBITSFinalFixtureV3) p68ObjectPlacementV3 {
		t.Helper()
		placement, err := f.ordinary.p68OriginLedgerV3.placementForV3(f.ticket)
		if err != nil {
			t.Fatal(err)
		}
		return placement
	}
	for _, test := range []struct {
		name   string
		want   string
		mutate func(*testing.T, *p68NOBITSFinalFixtureV3)
	}{
		{"caller-built output", "RTM1002", func(_ *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked.p68FinalRXOriginV3 = nil
		}},
		{"other plan output", "RTM1002", func(t *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked = newP68NOBITSFinalFixtureV3(t).linked
		}},
		{"plan metadata", "RTM1009", func(_ *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked.ManifestDigest[0] ^= 1
		}},
		{"ordinary result", "RTM1009", func(_ *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.ordinary.EntryOffset++
		}},
		{"ticket Code", "RTM1009", func(_ *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked.Code[f.ordinary.BSSRelocs[0].At-1] ^= 1
		}},
		{"bootstrap field", "RTM1007", func(_ *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked.Code[f.ordinary.BSSRelocs[0].At] = 1
		}},
		{"guard field", "RTM1006", func(t *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked.Code[ticketPlacement(t, f).codeBase+int(f.ticket.Relocs[0].At)] ^= 1
		}},
		{"guard Data", "RTM1009", func(t *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.linked.Data[ticketPlacement(t, f).dataBase] = 1
		}},
		{"lost ledger", "retained RTM origin", func(_ *testing.T, f *p68NOBITSFinalFixtureV3) {
			f.ordinary.p68OriginLedgerV3 = nil
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newP68NOBITSFinalFixtureV3(t)
			ledger := fixture.ordinary.p68OriginLedgerV3
			test.mutate(t, &fixture)
			_, err := fixture.placeV3()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("changed final image was not rejected by %q: %v", test.want, err)
			}
			if len(ledger.nobitsFinal) != 0 {
				t.Fatal("rejected final image left a NOBITS origin")
			}
		})
	}

	fixture := newP68NOBITSFinalFixtureV3(t)
	if _, err := fixture.placeV3(); err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(fixture.linked.Code)
	changed[fixture.ordinary.BSSRelocs[0].At] ^= 1
	if _, err := InspectP68NOBITSFinalV3(fixture.ordinary, changed); err == nil {
		t.Fatal("changed final bootstrap displacement was authenticated")
	}
}
