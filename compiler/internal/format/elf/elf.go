package elf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

type Image struct {
	Code []byte
	// RData is read-only initialized data placed after the code; RDataAlign is
	// the alignment its objects asked for (a power of two, zero means default).
	RData      []byte
	RDataAlign int
	Data       []byte
	// BSSSize bytes of zero NOBITS memory follow the writable data at BSSAlign
	// without occupying file bytes. LifecycleV1 images carve their own fixed
	// NOBITS regions instead and leave these zero.
	BSSSize     int
	BSSAlign    int
	LifecycleV1 bool
	Lifecycle   *LifecycleMetadataV1
	// ActorTaskNOBITSV2 selects a separate, exact two-region lifecycle
	// geometry. It is a layout request, never a source or capability proof.
	ActorTaskNOBITSV2   *ActorTaskNOBITSRequestV2
	EntryOffset         uint64
	PositionIndependent bool
	DynamicImports      []DynamicImport
	DynamicCallRelocs   []DynamicCallReloc
	Debug               *DebugInfo
}

// LifecycleMetadataV1 names the linker-synthesized immutable records and the
// one manifest-pinned private helper. NOBITS addresses are derived from the
// canonical LinuxX64LayoutV8 lifecycle offsets.
type LifecycleMetadataV1 struct {
	ProfileRDataOffset       uint64
	ConfigurationRDataOffset uint64
	FreezeHelperCodeOffset   uint64
	ManifestDigest           [32]byte
	CapabilityUnionDigest    [32]byte
}

type DynamicImport struct {
	Library string
	Symbol  string
}

type DynamicCallReloc struct {
	At      int
	Library string
	Symbol  string
}

const LinuxX64BaseVaddr = 0x400000
const LinuxX32BaseVaddr = 0x400000
const LinuxX86BaseVaddr = 0x08048000

type LinuxX64LayoutInfo struct {
	CodeOffset               int
	RDataOffset              int
	DataOffset               int
	DataFileSize             int
	LifecycleControlOffset   int
	LifecycleEvidenceOffset  int
	LifecyclePlanOffset      int
	LifecycleLogicalBytes    int
	LifecyclePageExtentBytes int
	DataMemorySize           int
	FileSize                 int
	// BSSOffset is the file-relative offset a generic NOBITS region would start
	// at; it is zero for LifecycleV1 images and for images without one.
	BSSOffset int
	// These are nonzero only for the explicit Actor/Task successor layout.
	ActorTaskLocatorOffset int
	ActorTaskTicketOffset  int
}

type LinuxX32LayoutInfo struct {
	CodeOffset  int
	RDataOffset int
	DataOffset  int
	FileSize    int
}

type LinuxX86LayoutInfo struct {
	CodeOffset  int
	RDataOffset int
	DataOffset  int
	FileSize    int
}

func LinuxX64Layout(codeSize, dataSize int) LinuxX64LayoutInfo {
	return LinuxX64LayoutV8(codeSize, 0, dataSize, false)
}

// NOBITSRequest describes a generic zero-filled region placed after the
// writable data. It occupies memory but no file bytes.
type NOBITSRequest struct {
	Size  int
	Align int
}

// LinuxX64LayoutV8 places the segments of a static linux-x64 image. A
// LifecycleV1 image carves its own fixed control, evidence and plan pages; any
// other image may instead request one generic NOBITS region through nobits.
func LinuxX64LayoutV8(
	codeSize, rdataSize, dataSize int,
	lifecycleV1 bool,
	nobits ...NOBITSRequest,
) LinuxX64LayoutInfo {
	const (
		elfHeaderSize  = 64
		programHdrSize = 56
		programHdrNum  = 3
		pageAlign      = 0x1000
	)

	codeOffset := elfHeaderSize + (programHdrSize * programHdrNum)
	textEnd := codeOffset + codeSize
	rdataOffset := alignUp(textEnd, pageAlign)
	rdataEnd := rdataOffset + rdataSize
	dataOffset := alignUp(rdataEnd, pageAlign)
	dataEnd := dataOffset + dataSize
	fileSize := dataEnd
	dataFileSize := dataSize
	controlOffset := 0
	evidenceOffset := 0
	planOffset := 0
	lifecycleLogicalBytes := 0
	lifecyclePageExtentBytes := 0
	dataMemorySize := dataSize
	if lifecycleV1 {
		controlOffset = alignUp(dataEnd, pageAlign)
		evidenceOffset = controlOffset + LifecycleControlPageBytesV1
		planOffset = evidenceOffset + LifecycleEvidencePageBytesV1
		lifecycleLogicalBytes = LifecycleLogicalBytesV1
		lifecyclePageExtentBytes = LifecyclePageExtentBytesV1
		fileSize = controlOffset
		dataFileSize = controlOffset - dataOffset
		dataMemorySize = dataFileSize + LifecyclePageExtentBytesV1
	}
	bssOffset := 0
	if !lifecycleV1 && len(nobits) != 0 && nobits[0].Size > 0 {
		align := nobits[0].Align
		if align <= 0 {
			align = 16
		}
		bssOffset = alignUp(dataEnd, align)
		dataMemorySize = bssOffset - dataOffset + nobits[0].Size
	}
	return LinuxX64LayoutInfo{
		BSSOffset:                bssOffset,
		CodeOffset:               codeOffset,
		RDataOffset:              rdataOffset,
		DataOffset:               dataOffset,
		DataFileSize:             dataFileSize,
		LifecycleControlOffset:   controlOffset,
		LifecycleEvidenceOffset:  evidenceOffset,
		LifecyclePlanOffset:      planOffset,
		LifecycleLogicalBytes:    lifecycleLogicalBytes,
		LifecyclePageExtentBytes: lifecyclePageExtentBytes,
		DataMemorySize:           dataMemorySize,
		FileSize:                 fileSize,
	}
}

const (
	LifecycleProfileBytesV1       = 256
	LifecycleConfigurationBytesV1 = 512
	LifecycleAuthorityBytesV1     = 256
	LifecycleMutableBytesV1       = 192
	LifecycleControlPageBytesV1   = 4096
	LifecycleEvidenceLogicalV1    = 1344
	LifecycleEvidencePageBytesV1  = 4096
	LifecyclePlanLogicalV1        = 525376
	LifecyclePlanPageBytesV1      = 528384
	LifecycleLogicalBytesV1       = LifecycleAuthorityBytesV1 +
		LifecycleMutableBytesV1 + LifecycleEvidenceLogicalV1 +
		LifecyclePlanLogicalV1
	LifecyclePageExtentBytesV1 = LifecycleControlPageBytesV1 +
		LifecycleEvidencePageBytesV1 + LifecyclePlanPageBytesV1
)

func LinuxX32Layout(codeSize, dataSize int) LinuxX32LayoutInfo {
	return LinuxX32LayoutV8(codeSize, 0, dataSize)
}

func LinuxX32LayoutV8(codeSize, rdataSize, dataSize int) LinuxX32LayoutInfo {
	const (
		elfHeaderSize  = 52
		programHdrSize = 32
		programHdrNum  = 3
		pageAlign      = 0x1000
	)

	codeOffset := elfHeaderSize + (programHdrSize * programHdrNum)
	textEnd := codeOffset + codeSize
	rdataOffset := alignUp(textEnd, pageAlign)
	dataOffset := alignUp(rdataOffset+rdataSize, pageAlign)
	fileSize := dataOffset + dataSize
	return LinuxX32LayoutInfo{
		CodeOffset:  codeOffset,
		RDataOffset: rdataOffset,
		DataOffset:  dataOffset,
		FileSize:    fileSize,
	}
}

func LinuxX86Layout(codeSize, dataSize int) LinuxX86LayoutInfo {
	return LinuxX86LayoutV8(codeSize, 0, dataSize)
}

func LinuxX86LayoutV8(codeSize, rdataSize, dataSize int) LinuxX86LayoutInfo {
	const (
		elfHeaderSize  = 52
		programHdrSize = 32
		programHdrNum  = 3
		pageAlign      = 0x1000
	)

	codeOffset := elfHeaderSize + (programHdrSize * programHdrNum)
	textEnd := codeOffset + codeSize
	rdataOffset := alignUp(textEnd, pageAlign)
	dataOffset := alignUp(rdataOffset+rdataSize, pageAlign)
	fileSize := dataOffset + dataSize
	return LinuxX86LayoutInfo{
		CodeOffset:  codeOffset,
		RDataOffset: rdataOffset,
		DataOffset:  dataOffset,
		FileSize:    fileSize,
	}
}

func WriteELF64LinuxX64(path string, img *Image) error {
	if img != nil && img.ActorTaskNOBITSV2 != nil &&
		(!img.LifecycleV1 || img.BSSSize != 0 || img.BSSAlign != 0) {
		return fmt.Errorf("Actor/Task lifecycle NOBITS request is not an exact lifecycle image")
	}
	if img != nil && (len(img.DynamicImports) != 0 || len(img.DynamicCallRelocs) != 0) &&
		!img.LifecycleV1 {
		return writeELF64LinuxX64Dynamic(path, img)
	}
	raw, err := renderELF64LinuxX64StaticV3(img)
	if err != nil {
		return err
	}
	return writeExecutableFile(path, raw)
}

// renderELF64LinuxX64StaticV3 is shared by the legacy writer and the private
// frozen-image path. It builds the image in storage of its own and keeps no
// reference to it, so the caller is the only holder of the returned bytes.
func renderELF64LinuxX64StaticV3(img *Image) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("missing ELF image")
	}
	if img.ActorTaskNOBITSV2 != nil &&
		(!img.LifecycleV1 || img.BSSSize != 0 || img.BSSAlign != 0) {
		return nil, fmt.Errorf("Actor/Task lifecycle NOBITS request is not an exact lifecycle image")
	}
	if len(img.DynamicImports) != 0 || len(img.DynamicCallRelocs) != 0 {
		if img.LifecycleV1 {
			return nil, fmt.Errorf("dynamic ELF lifecycle NOBITS is not permitted")
		}
		return nil, fmt.Errorf("frozen static ELF cannot contain dynamic imports")
	}
	if img.EntryOffset > uint64(len(img.Code)) {
		return nil, fmt.Errorf("entry offset out of range")
	}
	if img.LifecycleV1 {
		if img.Debug != nil {
			return nil, fmt.Errorf("frozen lifecycle ELF cannot contain ordinary debug metadata")
		}
		if err := validateLifecycleMetadataV1(img); err != nil {
			return nil, err
		}
	}

	var layout LinuxX64LayoutInfo
	if img.ActorTaskNOBITSV2 != nil {
		var err error
		layout, err = LinuxX64ActorTaskLifecycleLayoutV2(
			len(img.Code), len(img.RData), len(img.Data),
		)
		if err != nil {
			return nil, err
		}
	} else {
		layout = LinuxX64LayoutV8(
			len(img.Code), len(img.RData), len(img.Data), img.LifecycleV1,
			NOBITSRequest{Size: img.BSSSize, Align: img.BSSAlign},
		)
	}
	if img.LifecycleV1 && img.PositionIndependent {
		return nil, fmt.Errorf("frozen lifecycle images require a fixed virtual address")
	}
	base, fileType := img.linuxX64Identity()
	entry := uint64(base+layout.CodeOffset) + img.EntryOffset

	var buf bytes.Buffer
	// The size of the image is known from the layout. Reserving it writes the
	// image once instead of moving it each time the buffer doubles.
	if img.LifecycleV1 {
		buf.Grow(layout.FileSize + lifecycleELFMetadataBoundV1)
	} else {
		buf.Grow(layout.FileSize)
	}
	eIdent := [16]byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0}
	if _, err := buf.Write(eIdent[:]); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, fileType); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(0x3E)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint32(1)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(entry)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(64)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(0)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(64)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(56)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(3)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return nil, err
	}

	const (
		ptLoad = 1
		pfX    = 1
		pfW    = 2
		pfR    = 4
	)

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint32(pfR|pfX)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(0)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(base)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(base)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(layout.RDataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(layout.RDataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(0x1000)); err != nil {
		return nil, err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint32(pfR)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(layout.RDataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(base+layout.RDataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(base+layout.RDataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(len(img.RData))); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(len(img.RData))); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(0x1000)); err != nil {
		return nil, err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint32(pfR|pfW)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(layout.DataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(base+layout.DataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(base+layout.DataOffset)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(layout.DataFileSize)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(layout.DataMemorySize)); err != nil {
		return nil, err
	}
	if err := writeLE(&buf, uint64(0x1000)); err != nil {
		return nil, err
	}

	if buf.Len() > layout.CodeOffset {
		return nil, fmt.Errorf("unexpected header size")
	}
	pad := make([]byte, layout.CodeOffset-buf.Len())
	if _, err := buf.Write(pad); err != nil {
		return nil, err
	}
	if _, err := buf.Write(img.Code); err != nil {
		return nil, err
	}
	if buf.Len() > layout.RDataOffset {
		return nil, fmt.Errorf("unexpected text size")
	}
	if _, err := buf.Write(make([]byte, layout.RDataOffset-buf.Len())); err != nil {
		return nil, err
	}
	if _, err := buf.Write(img.RData); err != nil {
		return nil, err
	}
	if buf.Len() > layout.DataOffset {
		return nil, fmt.Errorf("unexpected rdata size")
	}
	dataPad := make([]byte, layout.DataOffset-buf.Len())
	if _, err := buf.Write(dataPad); err != nil {
		return nil, err
	}
	if len(img.Data) > 0 {
		if _, err := buf.Write(img.Data); err != nil {
			return nil, err
		}
	}
	if buf.Len() > layout.FileSize {
		return nil, fmt.Errorf("unexpected data size")
	}
	if _, err := buf.Write(make([]byte, layout.FileSize-buf.Len())); err != nil {
		return nil, err
	}

	imageBytes := buf.Bytes()
	if img.LifecycleV1 {
		var err error
		if img.ActorTaskNOBITSV2 != nil {
			imageBytes, err = appendLifecycleActorTaskELF64MetadataV2(imageBytes, img, layout)
		} else {
			imageBytes, err = appendLifecycleELF64MetadataV1(imageBytes, img, layout)
		}
		if err != nil {
			return nil, err
		}
	}
	return appendELFDebug(imageBytes, img, base, layout.CodeOffset, layout.RDataOffset,
		layout.DataOffset, layout.BSSOffset, nil, 0, 0)
}

func validateLifecycleMetadataV1(img *Image) error {
	if img == nil || img.Lifecycle == nil {
		return fmt.Errorf("lifecycle ELF metadata is absent")
	}
	profileOffset := img.Lifecycle.ProfileRDataOffset
	configurationOffset := img.Lifecycle.ConfigurationRDataOffset
	if profileOffset%64 != 0 || configurationOffset%64 != 0 ||
		profileOffset > uint64(len(img.RData)) ||
		configurationOffset > uint64(len(img.RData)) ||
		uint64(len(img.RData))-profileOffset < LifecycleProfileBytesV1 ||
		uint64(len(img.RData))-configurationOffset < LifecycleConfigurationBytesV1 {
		return fmt.Errorf("lifecycle RData metadata is out of range or unaligned")
	}
	profileEnd := profileOffset + LifecycleProfileBytesV1
	configurationEnd := configurationOffset + LifecycleConfigurationBytesV1
	if profileOffset < configurationEnd && configurationOffset < profileEnd {
		return fmt.Errorf("lifecycle RData records overlap")
	}
	if img.Lifecycle.FreezeHelperCodeOffset >= uint64(len(img.Code)) {
		return fmt.Errorf("lifecycle freeze helper is out of Code range")
	}
	return nil
}

type elf64SectionHeaderV1 struct {
	Name      uint32
	Type      uint32
	Flags     uint64
	Address   uint64
	Offset    uint64
	Size      uint64
	Link      uint32
	Info      uint32
	Alignment uint64
	EntrySize uint64
}

type elf64LifecycleSymbolV1 struct {
	name         string
	sectionIndex uint16
	value        uint64
	size         uint64
	typeID       uint8
}

// lifecycleELFMetadataBoundV1 is at least the size of the metadata a lifecycle
// image carries after its loaded extent: the symbol and string tables, the
// section headers and the padding in front of them.
const lifecycleELFMetadataBoundV1 = 4096

// appendLifecycleELF64MetadataV1 appends the lifecycle sections and symbols to
// base and records the section table in the ELF header at its start. It writes
// into the storage of base where that has room, so base belongs to the result
// afterwards.
func appendLifecycleELF64MetadataV1(
	base []byte,
	img *Image,
	layout LinuxX64LayoutInfo,
) ([]byte, error) {
	if len(base) != layout.FileSize {
		return nil, fmt.Errorf("lifecycle ELF load extent mismatch")
	}
	const (
		sectionNull     = 0
		sectionText     = 1
		sectionRData    = 2
		sectionData     = 3
		sectionControl  = 4
		sectionEvidence = 5
		sectionPlan     = 6
		sectionSymtab   = 7
		sectionStrtab   = 8
		sectionShstrtab = 9
		sectionCount    = 10

		shtProgBits = 1
		shtSymtab   = 2
		shtStrtab   = 3
		shtNoBits   = 8

		shfWrite     = 1
		shfAlloc     = 2
		shfExecInstr = 4

		sttObject = 1
		sttFunc   = 2
		stvHidden = 2
	)
	sectionNames := []string{
		"",
		".text",
		".rodata",
		".data",
		".bss.tetra.memrt.lifecycle.control",
		".bss.tetra.memrt.lifecycle.evidence",
		".bss.tetra.memrt.plan",
		".symtab",
		".strtab",
		".shstrtab",
	}
	shstrtab, sectionNameOffsets := elfStringTableV1(sectionNames)
	symbols := []elf64LifecycleSymbolV1{
		{
			name: "__tetra_memrt_lifecycle_profile_v1", sectionIndex: sectionRData,
			value: uint64(LinuxX64BaseVaddr+layout.RDataOffset) + img.Lifecycle.ProfileRDataOffset,
			size:  LifecycleProfileBytesV1, typeID: sttObject,
		},
		{
			name: "__tetra_memrt_teardown_configuration_v3", sectionIndex: sectionRData,
			value: uint64(LinuxX64BaseVaddr+layout.RDataOffset) + img.Lifecycle.ConfigurationRDataOffset,
			size:  LifecycleConfigurationBytesV1, typeID: sttObject,
		},
		{
			name: "__tetra_memrt_lifecycle_authority_v1", sectionIndex: sectionControl,
			value: uint64(LinuxX64BaseVaddr + layout.LifecycleControlOffset),
			size:  LifecycleAuthorityBytesV1, typeID: sttObject,
		},
		{
			name: "__tetra_memrt_lifecycle_mutable_v2", sectionIndex: sectionControl,
			value: uint64(LinuxX64BaseVaddr+layout.LifecycleControlOffset) + LifecycleAuthorityBytesV1,
			size:  LifecycleMutableBytesV1, typeID: sttObject,
		},
		{
			name: "__tetra_memrt_lifecycle_evidence_v1", sectionIndex: sectionEvidence,
			value: uint64(LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset),
			size:  LifecycleEvidenceLogicalV1, typeID: sttObject,
		},
		{
			name: "__tetra_memrt_teardown_plan_v5", sectionIndex: sectionPlan,
			value: uint64(LinuxX64BaseVaddr + layout.LifecyclePlanOffset),
			size:  LifecyclePlanLogicalV1, typeID: sttObject,
		},
		{
			name: "__tetra_memrt_freeze_teardown_plan_v5", sectionIndex: sectionText,
			value:  uint64(LinuxX64BaseVaddr+layout.CodeOffset) + img.Lifecycle.FreezeHelperCodeOffset,
			typeID: sttFunc,
		},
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
		entry[4] = symbol.typeID // STB_LOCAL is zero.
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
		Flags:   shfAlloc | shfExecInstr,
		Address: uint64(LinuxX64BaseVaddr + layout.CodeOffset),
		Offset:  uint64(layout.CodeOffset), Size: uint64(len(img.Code)), Alignment: 16,
	}
	sections[sectionRData] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionRData], Type: shtProgBits, Flags: shfAlloc,
		Address: uint64(LinuxX64BaseVaddr + layout.RDataOffset),
		Offset:  uint64(layout.RDataOffset), Size: uint64(len(img.RData)), Alignment: 64,
	}
	sections[sectionData] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionData], Type: shtProgBits, Flags: shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.DataOffset),
		Offset:  uint64(layout.DataOffset), Size: uint64(len(img.Data)), Alignment: 64,
	}
	sections[sectionControl] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionControl], Type: shtNoBits, Flags: shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.LifecycleControlOffset),
		Offset:  uint64(layout.LifecycleControlOffset),
		Size:    LifecycleAuthorityBytesV1 + LifecycleMutableBytesV1, Alignment: 4096,
	}
	sections[sectionEvidence] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionEvidence], Type: shtNoBits, Flags: shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset),
		Offset:  uint64(layout.LifecycleEvidenceOffset),
		Size:    LifecycleEvidenceLogicalV1, Alignment: 4096,
	}
	sections[sectionPlan] = elf64SectionHeaderV1{
		Name: sectionNameOffsets[sectionPlan], Type: shtNoBits, Flags: shfAlloc | shfWrite,
		Address: uint64(LinuxX64BaseVaddr + layout.LifecyclePlanOffset),
		Offset:  uint64(layout.LifecyclePlanOffset),
		Size:    LifecyclePlanLogicalV1, Alignment: 4096,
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
		return nil, fmt.Errorf("invalid lifecycle ELF section table")
	}
	binary.LittleEndian.PutUint64(imageBytes[40:48], uint64(sectionHeaderOffset))
	binary.LittleEndian.PutUint16(imageBytes[58:60], 64)
	binary.LittleEndian.PutUint16(imageBytes[60:62], sectionCount)
	binary.LittleEndian.PutUint16(imageBytes[62:64], sectionShstrtab)
	return imageBytes, nil
}

func elfStringTableV1(values []string) ([]byte, []uint32) {
	table := []byte{0}
	offsets := make([]uint32, len(values))
	for index, value := range values {
		if value == "" {
			continue
		}
		offsets[index] = uint32(len(table))
		table = append(table, value...)
		table = append(table, 0)
	}
	return table, offsets
}

func appendELFAlignmentV1(value []byte, alignment int) []byte {
	want := alignUp(len(value), alignment)
	return append(value, make([]byte, want-len(value))...)
}

func WriteELF32LinuxX32(path string, img *Image) error {
	if img == nil {
		return fmt.Errorf("missing ELF image")
	}
	if img.EntryOffset > uint64(len(img.Code)) {
		return fmt.Errorf("entry offset out of range")
	}

	layout := LinuxX32LayoutV8(len(img.Code), len(img.RData), len(img.Data))
	entry := uint64(LinuxX32BaseVaddr+layout.CodeOffset) + img.EntryOffset
	const maxUint32 = uint64(^uint32(0))
	if entry > maxUint32 || uint64(layout.FileSize) > maxUint32 {
		return fmt.Errorf("x32 ELF image exceeds 32-bit addressable range")
	}

	var buf bytes.Buffer
	eIdent := [16]byte{0x7f, 'E', 'L', 'F', 1, 1, 1, 0}
	if _, err := buf.Write(eIdent[:]); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(2)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0x3E)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(1)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(entry)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(52)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(52)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(32)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(3)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return err
	}

	const (
		ptLoad = 1
		pfX    = 1
		pfW    = 2
		pfR    = 4
	)

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX32BaseVaddr)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX32BaseVaddr)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR|pfX)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0x1000)); err != nil {
		return err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX32BaseVaddr+layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX32BaseVaddr+layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.RData))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.RData))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0x1000)); err != nil {
		return err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX32BaseVaddr+layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX32BaseVaddr+layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.Data))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.Data))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR|pfW)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0x1000)); err != nil {
		return err
	}

	if buf.Len() > layout.CodeOffset {
		return fmt.Errorf("unexpected header size")
	}
	pad := make([]byte, layout.CodeOffset-buf.Len())
	if _, err := buf.Write(pad); err != nil {
		return err
	}
	if _, err := buf.Write(img.Code); err != nil {
		return err
	}
	if buf.Len() > layout.RDataOffset {
		return fmt.Errorf("unexpected text size")
	}
	if _, err := buf.Write(make([]byte, layout.RDataOffset-buf.Len())); err != nil {
		return err
	}
	if _, err := buf.Write(img.RData); err != nil {
		return err
	}
	if buf.Len() > layout.DataOffset {
		return fmt.Errorf("unexpected RData size")
	}
	if _, err := buf.Write(make([]byte, layout.DataOffset-buf.Len())); err != nil {
		return err
	}
	if len(img.Data) > 0 {
		if _, err := buf.Write(img.Data); err != nil {
			return err
		}
	}

	if err := writeExecutableFile(path, buf.Bytes()); err != nil {
		return err
	}
	return nil
}

func WriteELF32LinuxX86(path string, img *Image) error {
	if img == nil {
		return fmt.Errorf("missing ELF image")
	}
	if img.EntryOffset > uint64(len(img.Code)) {
		return fmt.Errorf("entry offset out of range")
	}

	layout := LinuxX86LayoutV8(len(img.Code), len(img.RData), len(img.Data))
	entry := uint64(LinuxX86BaseVaddr+layout.CodeOffset) + img.EntryOffset
	const maxUint32 = uint64(^uint32(0))
	if entry > maxUint32 || uint64(layout.FileSize) > maxUint32 {
		return fmt.Errorf("x86 ELF image exceeds 32-bit addressable range")
	}

	var buf bytes.Buffer
	eIdent := [16]byte{0x7f, 'E', 'L', 'F', 1, 1, 1, 0}
	if _, err := buf.Write(eIdent[:]); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(2)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(3)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(1)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(entry)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(52)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(52)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(32)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(3)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(0)); err != nil {
		return err
	}

	const (
		ptLoad = 1
		pfX    = 1
		pfW    = 2
		pfR    = 4
	)

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX86BaseVaddr)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX86BaseVaddr)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR|pfX)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0x1000)); err != nil {
		return err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX86BaseVaddr+layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX86BaseVaddr+layout.RDataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.RData))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.RData))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0x1000)); err != nil {
		return err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX86BaseVaddr+layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(LinuxX86BaseVaddr+layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.Data))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(len(img.Data))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR|pfW)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0x1000)); err != nil {
		return err
	}

	if buf.Len() > layout.CodeOffset {
		return fmt.Errorf("unexpected header size")
	}
	pad := make([]byte, layout.CodeOffset-buf.Len())
	if _, err := buf.Write(pad); err != nil {
		return err
	}
	if _, err := buf.Write(img.Code); err != nil {
		return err
	}
	if buf.Len() > layout.RDataOffset {
		return fmt.Errorf("unexpected text size")
	}
	if _, err := buf.Write(make([]byte, layout.RDataOffset-buf.Len())); err != nil {
		return err
	}
	if _, err := buf.Write(img.RData); err != nil {
		return err
	}
	if buf.Len() > layout.DataOffset {
		return fmt.Errorf("unexpected RData size")
	}
	if _, err := buf.Write(make([]byte, layout.DataOffset-buf.Len())); err != nil {
		return err
	}
	if len(img.Data) > 0 {
		if _, err := buf.Write(img.Data); err != nil {
			return err
		}
	}

	if err := writeExecutableFile(path, buf.Bytes()); err != nil {
		return err
	}
	return nil
}

func writeExecutableFile(path string, raw []byte) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".tetra-elf-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	closed := false
	defer func() {
		if !closed {
			_ = temporary.Close()
		}
		_ = os.Remove(temporaryPath)
	}()

	if _, err := temporary.Write(raw); err != nil {
		return err
	}
	if err := temporary.Chmod(0o755); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	closed = true
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return nil
}

func writeLE(w *bytes.Buffer, v interface{}) error {
	return binary.Write(w, binary.LittleEndian, v)
}

func alignUp(v, align int) int {
	if align <= 0 {
		return v
	}
	rem := v % align
	if rem == 0 {
		return v
	}
	return v + (align - rem)
}
