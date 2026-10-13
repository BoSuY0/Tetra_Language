package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
)

const (
	p68LocatorBSSBytesV3 = 4096
	p68TicketBSSBytesV3  = 1_572_864
	p68TotalBSSBytesV3   = p68LocatorBSSBytesV3 + p68TicketBSSBytesV3
	// This exact TOBJ wire comes from the closed execkernel V2 constructor.
	// The independent test compares the pin with that constructor on every run.
	p68TicketArenaWireSHA256V3 = "0ddcb28b364709c17d22893384938dfff5b04761beb9ca8ac26ad9ff11072d7e"
)

// P68NOBITSPlacementV3 is placement data, not a permit. It cannot authorize
// an ELF mode, private-root patch, startup capability, or Actor admission.
// PlaceP68NOBITSFinalV3 rechecks exact Code/relocation bytes before its patch.
type P68NOBITSPlacementV3 struct {
	locatorBSSOffset      int
	ticketBSSOffset       int
	ticketBootstrapCodeAt int
}

func (placement P68NOBITSPlacementV3) LocatorBSSOffsetV3() int {
	return placement.locatorBSSOffset
}

func (placement P68NOBITSPlacementV3) TicketBSSOffsetV3() int {
	return placement.ticketBSSOffset
}

func (placement P68NOBITSPlacementV3) TicketBootstrapCodeAtV3() int {
	return placement.ticketBootstrapCodeAt
}

// InspectP68NOBITSOriginsV3 binds the two closed constructors to the actual
// ordinary RTM link placement and its retained relocation records. Identical
// caller-supplied bytes without an exact retained object pointer and ledger
// entry are insufficient. This is still only a prerequisite for a later
// same-image permit, not proof of producer call origin or no writable alias.
func InspectP68NOBITSOriginsV3(
	result *Result,
	locator *tobj.Object,
	ticket *tobj.Object,
) (P68NOBITSPlacementV3, error) {
	var zero P68NOBITSPlacementV3
	if result == nil || result.p68OriginLedgerV3 == nil ||
		result.p68OriginLedgerV3.image != result || locator == nil || ticket == nil ||
		locator == ticket {
		return zero, fmt.Errorf("P68 NOBITS: retained RTM origin is missing")
	}
	if err := actorprogramrt.ValidateLinuxX64StartupLocatorPageObjectV2(locator); err != nil {
		return zero, fmt.Errorf("P68 NOBITS: locator source: %w", err)
	}
	ticketWire, err := tobj.MarshalObject(ticket)
	if err != nil {
		return zero, fmt.Errorf("P68 NOBITS: ticket source wire: %w", err)
	}
	ticketSHA := sha256.Sum256(ticketWire)
	if hex.EncodeToString(ticketSHA[:]) != p68TicketArenaWireSHA256V3 {
		return zero, fmt.Errorf("P68 NOBITS: ticket source differs from closed constructor")
	}
	ledger := result.p68OriginLedgerV3
	if err := ledger.validateCurrentV3(); err != nil {
		return zero, err
	}
	locatorPlacement, err := ledger.placementForV3(locator)
	if err != nil {
		return zero, err
	}
	ticketPlacement, err := ledger.placementForV3(ticket)
	if err != nil {
		return zero, err
	}
	if result.BSSSize != p68TotalBSSBytesV3 || result.BSSAlign != 4096 ||
		locatorPlacement.bssBase != 0 ||
		ticketPlacement.bssBase != p68LocatorBSSBytesV3 {
		return zero, fmt.Errorf("P68 NOBITS: final BSS extent or order changed")
	}
	bssOwners := 0
	for _, entry := range ledger.entries {
		if entry.object.BSSBytes == 0 {
			continue
		}
		bssOwners++
		if (entry.object != locator && entry.object != ticket) ||
			(entry.object == locator && entry.placement.bssBase != 0) ||
			(entry.object == ticket && entry.placement.bssBase != p68LocatorBSSBytesV3) {
			return zero, fmt.Errorf("P68 NOBITS: unowned or reordered BSS object")
		}
	}
	if bssOwners != 2 ||
		!p68ExactSectionBytesV3(result.Text, ticketPlacement.codeBase, ticket.Code) ||
		!p68ExactSectionBytesV3(result.Data, ticketPlacement.dataBase, ticket.Data) {
		return zero, fmt.Errorf("P68 NOBITS: source body or final ordinary bytes changed")
	}
	if len(result.BSSRelocs) != 1 {
		return zero, fmt.Errorf("P68 NOBITS: bootstrap BSS relocation is not unique")
	}
	var expectedBSSAt int = -1
	expectedDataSites := make(map[int]struct{}, 2)
	for _, relocation := range ticket.Relocs {
		switch relocation.Kind {
		case tobj.RelocBSSDisp32:
			if expectedBSSAt >= 0 || relocation.Name != "" || relocation.Addend != 0 {
				return zero, fmt.Errorf("P68 NOBITS: bootstrap BSS addend or kind changed")
			}
			expectedBSSAt = ticketPlacement.codeBase + int(relocation.At)
		case tobj.RelocDataDisp32:
			if relocation.Name != "" || relocation.Addend != 0 {
				return zero, fmt.Errorf("P68 NOBITS: bootstrap guard relocation changed")
			}
			expectedDataSites[ticketPlacement.codeBase+int(relocation.At)] = struct{}{}
		default:
			return zero, fmt.Errorf("P68 NOBITS: unexpected ticket relocation kind")
		}
	}
	if expectedBSSAt < ticketPlacement.codeBase+3 ||
		expectedBSSAt+4 > ticketPlacement.codeBase+len(ticket.Code) ||
		len(expectedDataSites) != 2 ||
		result.BSSRelocs[0].At != expectedBSSAt ||
		result.BSSRelocs[0].TargetOff != ticketPlacement.bssBase ||
		!bytes.Equal(result.Text[expectedBSSAt-3:expectedBSSAt], []byte{0x4c, 0x8d, 0x05}) {
		return zero, fmt.Errorf("P68 NOBITS: bootstrap final BSS relocation site changed")
	}
	matchedDataSites := make(map[int]struct{}, 2)
	for _, relocation := range result.DataRelocs {
		if !p68InSectionV3(relocation.At, ticketPlacement.codeBase, len(ticket.Code)) {
			continue
		}
		if _, wanted := expectedDataSites[relocation.At]; !wanted ||
			relocation.TargetOff != ticketPlacement.dataBase {
			return zero, fmt.Errorf("P68 NOBITS: ticket guard target changed")
		}
		if _, duplicate := matchedDataSites[relocation.At]; duplicate {
			return zero, fmt.Errorf("P68 NOBITS: ticket guard relocation duplicated")
		}
		matchedDataSites[relocation.At] = struct{}{}
	}
	if len(matchedDataSites) != 2 ||
		p68UnexpectedTicketRelocationsV3(
			result,
			ticketPlacement,
			len(ticket.Code),
			len(ticket.Data),
			expectedBSSAt,
		) {
		return zero, fmt.Errorf("P68 NOBITS: excluded ticket relocation is not closed")
	}
	return P68NOBITSPlacementV3{
		locatorBSSOffset:      0,
		ticketBSSOffset:       p68LocatorBSSBytesV3,
		ticketBootstrapCodeAt: expectedBSSAt,
	}, nil
}

func p68ExactSectionBytesV3(section []byte, base int, want []byte) bool {
	return base >= 0 && base <= len(section) && len(want) <= len(section)-base &&
		bytes.Equal(section[base:base+len(want)], want)
}

func p68InSectionV3(at, base, bytes int) bool {
	return at >= base && at < base+bytes
}

func p68UnexpectedTicketRelocationsV3(
	result *Result,
	placement p68ObjectPlacementV3,
	codeBytes, dataBytes int,
	bssAt int,
) bool {
	codeBase := placement.codeBase
	for _, relocation := range result.RDataRelocs {
		if p68InSectionV3(relocation.At, codeBase, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.DataAbsRelocs {
		if p68InSectionV3(relocation.At, codeBase, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.FuncAbsRelocs {
		if p68InSectionV3(relocation.At, codeBase, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.IATRelocs {
		if p68InSectionV3(relocation.At, codeBase, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.ImportCalls {
		if p68InSectionV3(relocation.At, codeBase, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.BSSRelocs {
		if p68InSectionV3(relocation.At, codeBase, codeBytes) && relocation.At != bssAt {
			return true
		}
	}
	for _, relocation := range result.DataFuncDispRelocs {
		if p68InSectionV3(relocation.At, placement.dataBase, dataBytes) {
			return true
		}
	}
	for _, relocation := range result.DataFuncAbsRelocs {
		if p68InSectionV3(relocation.At, placement.dataBase, dataBytes) {
			return true
		}
	}
	for _, relocation := range result.DataDataAbsRelocs {
		if p68InSectionV3(relocation.At, placement.dataBase, dataBytes) {
			return true
		}
	}
	return false
}

// P68NOBITSFinalV3 is the one final-image placement of the runtime locator v2
// page and the fixed Kernel ticket arena in the Actor/Task lifecycle ELF
// layout V2. The P68 origin ledger v3 retains it, so a later startup verifier
// can authenticate the exact extent. It is placement data, never a permit,
// startup capability, scheduler input or Actor admission.
type P68NOBITSFinalV3 struct {
	layout            elf.LinuxX64LayoutInfo
	codeBytes         int
	rdataBytes        int
	dataBytes         int
	codeVAddr         uint64
	dataVAddr         uint64
	locatorVAddr      uint64
	ticketVAddr       uint64
	ticketGuardVAddr  uint64
	ticketBootstrapAt int
}

func (final P68NOBITSFinalV3) LayoutV3() elf.LinuxX64LayoutInfo {
	return final.layout
}

func (final P68NOBITSFinalV3) LocatorVAddrV3() uint64 {
	return final.locatorVAddr
}

func (final P68NOBITSFinalV3) LocatorBytesV3() uint64 {
	return p68LocatorBSSBytesV3
}

func (final P68NOBITSFinalV3) TicketVAddrV3() uint64 {
	return final.ticketVAddr
}

func (final P68NOBITSFinalV3) TicketBytesV3() uint64 {
	return p68TicketBSSBytesV3
}

func (final P68NOBITSFinalV3) TicketBootstrapCodeAtV3() int {
	return final.ticketBootstrapAt
}

// p68NOBITSFinalRecordV3 binds the final placement to the exact retained
// source pointers and the one patched bootstrap displacement.
type p68NOBITSFinalRecordV3 struct {
	locator      *tobj.Object
	ticket       *tobj.Object
	placement    P68NOBITSFinalV3
	displacement [4]byte
}

// PlaceP68NOBITSFinalV3 is the versioned final placement of the locator page
// and the ticket arena for elf.LinuxX64ActorTaskLifecycleLayoutV2. The caller
// runs it after the RTM plan link and the ordinary ELF-address relocations,
// then renders the image with elf.ActorTaskNOBITSRequestV2. It authenticates
// the retained ordinary origin, the exact final geometry and every unpatched
// ticket byte, patches only the bootstrap NOBITS displacement, and records the
// placement once in the origin ledger. A second placement, a size mismatch and
// an overlapping extent are rejected. Default image selection never calls it.
func PlaceP68NOBITSFinalV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	locator *tobj.Object,
	ticket *tobj.Object,
) (P68NOBITSFinalV3, error) {
	var zero P68NOBITSFinalV3
	ordinary, err := InspectP68NOBITSOriginsV3(result, locator, ticket)
	if err != nil {
		return zero, err
	}
	ledger := result.p68OriginLedgerV3
	if len(ledger.nobitsFinal) != 0 {
		return zero, fmt.Errorf(
			"RTM1018 permit_or_placement_reuse: P68 NOBITS final placement already exists",
		)
	}
	origin, err := p68NOBITSFinalOriginV3(result, linked)
	if err != nil {
		return zero, err
	}
	layout, err := elf.LinuxX64ActorTaskLifecycleLayoutV2(
		len(linked.Code), len(linked.RData), len(linked.Data),
	)
	if err != nil {
		return zero, fmt.Errorf("RTM1010 output_layout_violation: %w", err)
	}
	final := P68NOBITSFinalV3{
		layout:            layout,
		codeBytes:         len(linked.Code),
		rdataBytes:        len(linked.RData),
		dataBytes:         len(linked.Data),
		codeVAddr:         uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset),
		dataVAddr:         uint64(elf.LinuxX64BaseVaddr + layout.DataOffset),
		locatorVAddr:      uint64(elf.LinuxX64BaseVaddr + layout.ActorTaskLocatorOffset),
		ticketVAddr:       uint64(elf.LinuxX64BaseVaddr + layout.ActorTaskTicketOffset),
		ticketBootstrapAt: ordinary.ticketBootstrapCodeAt,
	}
	if err := p68NOBITSFinalExtentsV3(final); err != nil {
		return zero, err
	}
	ticketPlacement, err := ledger.placementForV3(ticket)
	if err != nil {
		return zero, err
	}
	final.ticketGuardVAddr = final.dataVAddr + uint64(ticketPlacement.dataBase)
	if err := p68CheckFinalTicketBytesV3(
		result, origin, linked, ticket, ticketPlacement, final,
	); err != nil {
		return zero, err
	}
	at := final.ticketBootstrapAt
	displacement, ok := p68RIPDisp32V3(final.codeVAddr, at, final.ticketVAddr)
	if !ok {
		return zero, fmt.Errorf("RTM1008 relocation_overflow: P68 ticket arena is out of range")
	}
	binary.LittleEndian.PutUint32(linked.Code[at:at+4], uint32(displacement))
	if target, ok := p68DecodeRIPDisp32V3(linked.Code, final.codeVAddr, at); !ok ||
		target != final.ticketVAddr {
		clear(linked.Code[at : at+4])
		return zero, fmt.Errorf("RTM1008 relocation_overflow: P68 ticket arena patch differs")
	}
	record := p68NOBITSFinalRecordV3{locator: locator, ticket: ticket, placement: final}
	copy(record.displacement[:], linked.Code[at:at+4])
	ledger.nobitsFinal = append(ledger.nobitsFinal, record)
	return final, nil
}

// InspectP68NOBITSFinalV3 returns the one retained final NOBITS placement after
// rechecking the ordinary sources, the final geometry and the patched
// bootstrap displacement in the supplied final Code. A later startup verifier
// uses it to authenticate the arena extent; it grants no capability itself.
func InspectP68NOBITSFinalV3(result *Result, code []byte) (P68NOBITSFinalV3, error) {
	var zero P68NOBITSFinalV3
	if result == nil || result.p68OriginLedgerV3 == nil ||
		result.p68OriginLedgerV3.image != result {
		return zero, fmt.Errorf("P68 NOBITS final: retained RTM origin is missing")
	}
	ledger := result.p68OriginLedgerV3
	if err := ledger.validateCurrentV3(); err != nil {
		return zero, err
	}
	if len(ledger.nobitsFinal) != 1 {
		return zero, fmt.Errorf("P68 NOBITS final: exactly one placement is not retained")
	}
	record := ledger.nobitsFinal[0]
	ordinary, err := InspectP68NOBITSOriginsV3(result, record.locator, record.ticket)
	if err != nil {
		return zero, err
	}
	final := record.placement
	layout, err := elf.LinuxX64ActorTaskLifecycleLayoutV2(
		final.codeBytes, final.rdataBytes, final.dataBytes,
	)
	if err != nil || layout != final.layout || len(code) != final.codeBytes ||
		ordinary.ticketBootstrapCodeAt != final.ticketBootstrapAt {
		return zero, fmt.Errorf("P68 NOBITS final: retained geometry or image changed")
	}
	if err := p68NOBITSFinalExtentsV3(final); err != nil {
		return zero, err
	}
	at := final.ticketBootstrapAt
	target, ok := p68DecodeRIPDisp32V3(code, final.codeVAddr, at)
	if !ok || target != final.ticketVAddr ||
		!bytes.Equal(code[at-3:at], []byte{0x4c, 0x8d, 0x05}) ||
		!bytes.Equal(code[at:at+4], record.displacement[:]) {
		return zero, fmt.Errorf("P68 NOBITS final: bootstrap arena address changed")
	}
	return final, nil
}

// p68NOBITSFinalOriginV3 binds the final sections to the one-use RTM plan
// link of this exact ordinary result. Caller-built outputs have no origin.
func p68NOBITSFinalOriginV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
) (*p68FinalRXOriginV3, error) {
	if linked == nil || linked.p68FinalRXOriginV3 == nil || !linked.OriginRegistryClosed {
		return nil, fmt.Errorf("RTM1002 origin_missing: P68 NOBITS final RTM origin is absent")
	}
	origin := linked.p68FinalRXOriginV3
	if origin.ordinary != result || origin.plan == nil ||
		origin.plan.state.Load() != runtimeTrustPlanLinkedV1 || len(origin.postCode) == 0 {
		return nil, fmt.Errorf("RTM1002 origin_missing: P68 NOBITS final RTM origin changed")
	}
	wire, err := json.Marshal(result)
	if err != nil || sha256.Sum256(wire) != origin.ordinaryHash ||
		!bytes.Equal(result.Text, origin.ordinaryCode) ||
		!bytes.Equal(result.RData, origin.ordinaryRData) ||
		!bytes.Equal(result.Data, origin.ordinaryData) {
		return nil, fmt.Errorf("RTM1009 post_lto_mutation: P68 NOBITS ordinary result changed")
	}
	if hash, err := p68FinalRXMetadataHashV3(*linked); err != nil || hash != origin.postMetaHash {
		return nil, fmt.Errorf("RTM1009 post_lto_mutation: P68 NOBITS plan metadata changed")
	}
	if len(linked.Code) != linked.Layout.CodeBytes ||
		len(linked.RData) != linked.Layout.RDataBytes ||
		len(linked.Data) != linked.Layout.DataBytes ||
		len(origin.postCode) != len(linked.Code) || len(origin.postData) != len(linked.Data) {
		return nil, fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS final sections changed")
	}
	return origin, nil
}

// p68NOBITSFinalExtentsV3 requires the unchanged V1 lifecycle geometry, the
// exact page-aligned locator and arena sizes, the arena as the end of the RW
// mapping, and pairwise disjoint section extents.
func p68NOBITSFinalExtentsV3(final P68NOBITSFinalV3) error {
	layout := final.layout
	if elf.ActorTaskLocatorPageBytesV2 != p68LocatorBSSBytesV3 ||
		elf.ActorTaskTicketArenaBytesV2 != p68TicketBSSBytesV3 {
		return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS size mismatch")
	}
	if final.codeBytes < 0 || final.rdataBytes < 0 || final.dataBytes < 0 {
		return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS section size is invalid")
	}
	v1 := elf.LinuxX64LayoutV8(final.codeBytes, final.rdataBytes, final.dataBytes, true)
	if layout.CodeOffset != v1.CodeOffset || layout.RDataOffset != v1.RDataOffset ||
		layout.DataOffset != v1.DataOffset || layout.DataFileSize != v1.DataFileSize ||
		layout.LifecycleControlOffset != v1.LifecycleControlOffset ||
		layout.LifecycleEvidenceOffset != v1.LifecycleEvidenceOffset ||
		layout.LifecyclePlanOffset != v1.LifecyclePlanOffset ||
		layout.LifecycleLogicalBytes != v1.LifecycleLogicalBytes ||
		layout.LifecyclePageExtentBytes != v1.LifecyclePageExtentBytes ||
		layout.FileSize != v1.FileSize || layout.BSSOffset != 0 ||
		layout.FileSize != layout.LifecycleControlOffset {
		return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS changed V1 geometry")
	}
	locator, ticket := layout.ActorTaskLocatorOffset, layout.ActorTaskTicketOffset
	if locator <= 0 || locator%4096 != 0 || ticket%4096 != 0 ||
		ticket != locator+p68LocatorBSSBytesV3 ||
		layout.DataMemorySize != ticket+p68TicketBSSBytesV3-layout.DataOffset {
		return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS size mismatch")
	}
	type extent struct{ start, end int }
	extents := []extent{
		{layout.CodeOffset, layout.CodeOffset + final.codeBytes},
		{layout.RDataOffset, layout.RDataOffset + final.rdataBytes},
		{layout.DataOffset, layout.DataOffset + final.dataBytes},
		{layout.LifecycleControlOffset,
			layout.LifecycleControlOffset + elf.LifecycleControlPageBytesV1},
		{layout.LifecycleEvidenceOffset,
			layout.LifecycleEvidenceOffset + elf.LifecycleEvidencePageBytesV1},
		{layout.LifecyclePlanOffset, layout.LifecyclePlanOffset + elf.LifecyclePlanPageBytesV1},
		{locator, locator + p68LocatorBSSBytesV3},
		{ticket, ticket + p68TicketBSSBytesV3},
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].start < extents[j].start })
	for index := 1; index < len(extents); index++ {
		if extents[index].start < extents[index-1].end {
			return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS extents overlap")
		}
	}
	codeVAddr := uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	if final.codeVAddr != codeVAddr ||
		final.dataVAddr != uint64(elf.LinuxX64BaseVaddr+layout.DataOffset) ||
		final.locatorVAddr != uint64(elf.LinuxX64BaseVaddr+locator) ||
		final.ticketVAddr != uint64(elf.LinuxX64BaseVaddr+ticket) {
		return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS address changed")
	}
	return nil
}

// p68CheckFinalTicketBytesV3 requires the plan link to leave the ticket
// source untouched, the ELF-address relocations to bind both guard fields to
// the ticket's own Data, and the bootstrap NOBITS field to be still unpatched.
func p68CheckFinalTicketBytesV3(
	result *Result,
	origin *p68FinalRXOriginV3,
	linked *RuntimeTrustLinkOutputV1,
	ticket *tobj.Object,
	placement p68ObjectPlacementV3,
	final P68NOBITSFinalV3,
) error {
	codeBase, dataBase := placement.codeBase, placement.dataBase
	codeEnd, dataEnd := codeBase+len(ticket.Code), dataBase+len(ticket.Data)
	if codeBase < 0 || dataBase < 0 || codeEnd > len(result.Text) ||
		dataEnd > len(result.Data) || codeEnd > len(linked.Code) ||
		dataEnd > len(linked.Data) || dataEnd > len(origin.postData) ||
		!bytes.Equal(origin.postCode[codeBase:codeEnd], ticket.Code) ||
		!bytes.Equal(origin.postData[dataBase:dataEnd], ticket.Data) ||
		!bytes.Equal(linked.Data[dataBase:dataEnd], ticket.Data) {
		return fmt.Errorf("RTM1009 post_lto_mutation: P68 ticket source changed in final image")
	}
	fields := make(map[int]tobj.RelocKind, len(ticket.Relocs))
	for _, relocation := range ticket.Relocs {
		fields[codeBase+int(relocation.At)] = relocation.Kind
	}
	if len(fields) != 3 || fields[final.ticketBootstrapAt] != tobj.RelocBSSDisp32 {
		return fmt.Errorf("RTM1006 site_set_mismatch: P68 ticket relocation fields changed")
	}
	covered := make(map[int]struct{}, 12)
	for at, kind := range fields {
		for offset := 0; offset < 4; offset++ {
			covered[at+offset] = struct{}{}
		}
		switch kind {
		case tobj.RelocBSSDisp32:
			if binary.LittleEndian.Uint32(linked.Code[at:at+4]) != 0 {
				return fmt.Errorf("RTM1007 placeholder_mismatch: P68 ticket field was patched")
			}
		case tobj.RelocDataDisp32:
			target, ok := p68DecodeRIPDisp32V3(linked.Code, final.codeVAddr, at)
			if !ok || target != final.ticketGuardVAddr {
				return fmt.Errorf("RTM1006 site_set_mismatch: P68 ticket guard target changed")
			}
		default:
			return fmt.Errorf("RTM1006 site_set_mismatch: P68 ticket relocation kind changed")
		}
	}
	for at := codeBase; at < codeEnd; at++ {
		if _, field := covered[at]; !field && linked.Code[at] != ticket.Code[at-codeBase] {
			return fmt.Errorf("RTM1009 post_lto_mutation: P68 ticket Code changed in final image")
		}
	}
	return nil
}

func p68RIPDisp32V3(codeVAddr uint64, at int, target uint64) (int32, bool) {
	if at < 0 || codeVAddr > 1<<47 || target > 1<<47 || uint64(at) > 1<<47 {
		return 0, false
	}
	next := int64(codeVAddr) + int64(at) + 4
	displacement := int64(target) - next
	if displacement < -1<<31 || displacement > 1<<31-1 {
		return 0, false
	}
	return int32(displacement), true
}

func p68DecodeRIPDisp32V3(code []byte, codeVAddr uint64, at int) (uint64, bool) {
	if at < 3 || at > len(code)-4 || codeVAddr > 1<<47 {
		return 0, false
	}
	displacement := int64(int32(binary.LittleEndian.Uint32(code[at : at+4])))
	target := int64(codeVAddr) + int64(at) + 4 + displacement
	if target < 0 {
		return 0, false
	}
	return uint64(target), true
}
