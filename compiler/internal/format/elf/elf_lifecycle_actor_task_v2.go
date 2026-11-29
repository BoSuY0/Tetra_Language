package elf

import (
	"encoding/binary"
	"fmt"
)

const (
	ActorTaskLocatorPageBytesV2 = 4096
	ActorTaskTicketArenaBytesV2 = 1_572_864
)

// ActorTaskNOBITSRequestV2 selects only the fixed Actor/Task lifecycle
// geometry. The linker must independently prove both source objects and all
// privileged patch sites. This request itself conveys no provenance.
type ActorTaskNOBITSRequestV2 struct{}

// LinuxX64ActorTaskLifecycleLayoutV2 preserves every V1 file-backed and
// lifecycle NOBITS offset. It appends a virgin locator page and the fixed
// ticket arena as two distinct page-aligned NOBITS regions in the RW segment.
// The ordinary linker must place the locator object at BSS offset zero and
// the ticket object at offset 4096; this function does not authenticate them.
func LinuxX64ActorTaskLifecycleLayoutV2(
	codeSize, rdataSize, dataSize int,
) (LinuxX64LayoutInfo, error) {
	maxInt := int(^uint(0) >> 1)
	overhead := 3*4096 + LifecyclePageExtentBytesV1 +
		ActorTaskLocatorPageBytesV2 + ActorTaskTicketArenaBytesV2 + 512
	if codeSize < 0 || rdataSize < 0 || dataSize < 0 ||
		codeSize > maxInt-overhead ||
		rdataSize > maxInt-overhead-codeSize ||
		dataSize > maxInt-overhead-codeSize-rdataSize {
		return LinuxX64LayoutInfo{}, fmt.Errorf("Actor/Task lifecycle ELF sections exceed layout range")
	}
	layout := LinuxX64LayoutV8(codeSize, rdataSize, dataSize, true)
	locator := layout.LifecyclePlanOffset + LifecyclePlanPageBytesV1
	ticket := locator + ActorTaskLocatorPageBytesV2
	end := ticket + ActorTaskTicketArenaBytesV2
	if locator%4096 != 0 || ticket%4096 != 0 ||
		locator < layout.LifecyclePlanOffset || end < ticket ||
		end < layout.DataOffset || layout.FileSize != layout.LifecycleControlOffset {
		return LinuxX64LayoutInfo{}, fmt.Errorf("Actor/Task lifecycle NOBITS geometry is invalid")
	}
	layout.ActorTaskLocatorOffset = locator
	layout.ActorTaskTicketOffset = ticket
	layout.DataMemorySize = end - layout.DataOffset
	return layout, nil
}

// appendLifecycleActorTaskELF64MetadataV2 emits an explicit section and one
// hidden local symbol for each successor NOBITS region. These symbols are for
// inspection only; the linker must never use .symtab as capability authority.
// Like appendLifecycleELF64MetadataV1 it writes into the storage of base.
func appendLifecycleActorTaskELF64MetadataV2(
	base []byte,
	img *Image,
	layout LinuxX64LayoutInfo,
) ([]byte, error) {
	if img == nil || img.ActorTaskNOBITSV2 == nil ||
		len(base) != layout.FileSize ||
		layout.ActorTaskLocatorOffset == 0 || layout.ActorTaskTicketOffset == 0 {
		return nil, fmt.Errorf("Actor/Task lifecycle ELF load extent is invalid")
	}
	const (
		sectionNull = iota
		sectionText
		sectionRData
		sectionData
		sectionControl
		sectionEvidence
		sectionPlan
		sectionLocator
		sectionTicket
		sectionSymtab
		sectionStrtab
		sectionShstrtab
		sectionCount
	)
	const (
		shtProgBits = 1
		shtSymtab   = 2
		shtStrtab   = 3
		shtNoBits   = 8
		shfWrite    = 1
		shfAlloc    = 2
		shfExec     = 4
		sttObject   = 1
		sttFunc     = 2
		stvHidden   = 2
	)
	sectionNames := []string{
		"", ".text", ".rodata", ".data",
		".bss.tetra.memrt.lifecycle.control",
		".bss.tetra.memrt.lifecycle.evidence",
		".bss.tetra.memrt.plan",
		".bss.tetra.actor.p68.locator.v2",
		".bss.tetra.kernel.actor_ticket_arena.v2",
		".symtab", ".strtab", ".shstrtab",
	}
	shstrtab, sectionNameOffsets := elfStringTableV1(sectionNames)
	symbols := []elf64LifecycleSymbolV1{
		{name: "__tetra_memrt_lifecycle_profile_v1", sectionIndex: sectionRData,
			value: uint64(LinuxX64BaseVaddr+layout.RDataOffset) + img.Lifecycle.ProfileRDataOffset,
			size:  LifecycleProfileBytesV1, typeID: sttObject},
		{name: "__tetra_memrt_teardown_configuration_v3", sectionIndex: sectionRData,
			value: uint64(LinuxX64BaseVaddr+layout.RDataOffset) + img.Lifecycle.ConfigurationRDataOffset,
			size:  LifecycleConfigurationBytesV1, typeID: sttObject},
		{name: "__tetra_memrt_lifecycle_authority_v1", sectionIndex: sectionControl,
			value: uint64(LinuxX64BaseVaddr + layout.LifecycleControlOffset),
			size:  LifecycleAuthorityBytesV1, typeID: sttObject},
		{name: "__tetra_memrt_lifecycle_mutable_v2", sectionIndex: sectionControl,
			value: uint64(LinuxX64BaseVaddr+layout.LifecycleControlOffset) + LifecycleAuthorityBytesV1,
			size:  LifecycleMutableBytesV1, typeID: sttObject},
		{name: "__tetra_memrt_lifecycle_evidence_v1", sectionIndex: sectionEvidence,
			value: uint64(LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset),
			size:  LifecycleEvidenceLogicalV1, typeID: sttObject},
		{name: "__tetra_memrt_teardown_plan_v5", sectionIndex: sectionPlan,
			value: uint64(LinuxX64BaseVaddr + layout.LifecyclePlanOffset),
			size:  LifecyclePlanLogicalV1, typeID: sttObject},
		{name: "__tetra_memrt_freeze_teardown_plan_v5", sectionIndex: sectionText,
			value:  uint64(LinuxX64BaseVaddr+layout.CodeOffset) + img.Lifecycle.FreezeHelperCodeOffset,
			typeID: sttFunc},
		{name: "__tetra_actor_task_p68_locator_page_v2", sectionIndex: sectionLocator,
			value: uint64(LinuxX64BaseVaddr + layout.ActorTaskLocatorOffset),
			size:  ActorTaskLocatorPageBytesV2, typeID: sttObject},
		{name: "__tetra_kernel_ticket_arena_v2", sectionIndex: sectionTicket,
			value: uint64(LinuxX64BaseVaddr + layout.ActorTaskTicketOffset),
			size:  ActorTaskTicketArenaBytesV2, typeID: sttObject},
	}
	symbolNames := make([]string, 1, len(symbols)+1)
	for _, symbol := range symbols {
		symbolNames = append(symbolNames, symbol.name)
	}
	strtab, symbolNameOffsets := elfStringTableV1(symbolNames)
	symtab := make([]byte, 24*(len(symbols)+1))
	for index, symbol := range symbols {
		entry := symtab[(index+1)*24 : (index+2)*24]
		binary.LittleEndian.PutUint32(entry[0:4], symbolNameOffsets[index+1])
		entry[4] = symbol.typeID
		entry[5] = stvHidden
		binary.LittleEndian.PutUint16(entry[6:8], symbol.sectionIndex)
		binary.LittleEndian.PutUint64(entry[8:16], symbol.value)
		binary.LittleEndian.PutUint64(entry[16:24], symbol.size)
	}
	imageBytes := appendELFAlignmentV1(base, 8)
	symtabOffset := len(imageBytes)
	imageBytes = append(imageBytes, symtab...)
	strtabOffset := len(imageBytes)
	imageBytes = append(imageBytes, strtab...)
	shstrtabOffset := len(imageBytes)
	imageBytes = append(imageBytes, shstrtab...)
	imageBytes = appendELFAlignmentV1(imageBytes, 8)
	sectionHeaderOffset := len(imageBytes)
	sections := make([]elf64SectionHeaderV1, sectionCount)
	sections[sectionText] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionText], Type: shtProgBits,
		Flags: shfAlloc | shfExec, Address: uint64(LinuxX64BaseVaddr + layout.CodeOffset),
		Offset: uint64(layout.CodeOffset), Size: uint64(len(img.Code)), Alignment: 16,
	}
	sections[sectionRData] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionRData], Type: shtProgBits,
		Flags: shfAlloc, Address: uint64(LinuxX64BaseVaddr + layout.RDataOffset),
		Offset: uint64(layout.RDataOffset), Size: uint64(len(img.RData)), Alignment: 64,
	}
	sections[sectionData] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionData], Type: shtProgBits,
		Flags: shfAlloc | shfWrite, Address: uint64(LinuxX64BaseVaddr + layout.DataOffset),
		Offset: uint64(layout.DataOffset), Size: uint64(len(img.Data)), Alignment: 64,
	}
	sections[sectionControl] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionControl], Type: shtNoBits,
		Flags:   shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.LifecycleControlOffset),
		Offset:  uint64(layout.LifecycleControlOffset),
		Size:    LifecycleAuthorityBytesV1 + LifecycleMutableBytesV1, Alignment: 4096,
	}
	sections[sectionEvidence] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionEvidence], Type: shtNoBits,
		Flags:   shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset),
		Offset:  uint64(layout.LifecycleEvidenceOffset),
		Size:    LifecycleEvidenceLogicalV1, Alignment: 4096,
	}
	sections[sectionPlan] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionPlan], Type: shtNoBits,
		Flags:   shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.LifecyclePlanOffset),
		Offset:  uint64(layout.LifecyclePlanOffset),
		Size:    LifecyclePlanLogicalV1, Alignment: 4096,
	}
	sections[sectionLocator] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionLocator], Type: shtNoBits,
		Flags:   shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.ActorTaskLocatorOffset),
		Offset:  uint64(layout.ActorTaskLocatorOffset),
		Size:    ActorTaskLocatorPageBytesV2, Alignment: 4096,
	}
	sections[sectionTicket] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionTicket], Type: shtNoBits,
		Flags:   shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.ActorTaskTicketOffset),
		Offset:  uint64(layout.ActorTaskTicketOffset),
		Size:    ActorTaskTicketArenaBytesV2, Alignment: 4096,
	}
	sections[sectionSymtab] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionSymtab], Type: shtSymtab,
		Offset: uint64(symtabOffset), Size: uint64(len(symtab)),
		Link: sectionStrtab, Info: uint32(len(symbols) + 1), Alignment: 8, EntrySize: 24,
	}
	sections[sectionStrtab] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionStrtab], Type: shtStrtab,
		Offset: uint64(strtabOffset), Size: uint64(len(strtab)), Alignment: 1,
	}
	sections[sectionShstrtab] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionShstrtab], Type: shtStrtab,
		Offset: uint64(shstrtabOffset), Size: uint64(len(shstrtab)), Alignment: 1,
	}
	for _, section := range sections {
		entry := make([]byte, 64)
		binary.LittleEndian.PutUint32(entry[0:4], section.Name)
		binary.LittleEndian.PutUint32(entry[4:8], section.Type)
		binary.LittleEndian.PutUint64(entry[8:16], section.Flags)
		binary.LittleEndian.PutUint64(entry[16:24], section.Address)
		binary.LittleEndian.PutUint64(entry[24:32], section.Offset)
		binary.LittleEndian.PutUint64(entry[32:40], section.Size)
		binary.LittleEndian.PutUint32(entry[40:44], section.Link)
		binary.LittleEndian.PutUint32(entry[44:48], section.Info)
		binary.LittleEndian.PutUint64(entry[48:56], section.Alignment)
		binary.LittleEndian.PutUint64(entry[56:64], section.EntrySize)
		imageBytes = append(imageBytes, entry...)
	}
	if sectionNull != 0 || len(imageBytes) < 64 {
		return nil, fmt.Errorf("invalid Actor/Task lifecycle ELF section table")
	}
	binary.LittleEndian.PutUint64(imageBytes[40:48], uint64(sectionHeaderOffset))
	binary.LittleEndian.PutUint16(imageBytes[58:60], 64)
	binary.LittleEndian.PutUint16(imageBytes[60:62], sectionCount)
	binary.LittleEndian.PutUint16(imageBytes[62:64], sectionShstrtab)
	return imageBytes, nil
}
