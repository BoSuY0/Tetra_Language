package elf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
)

const (
	linuxX64DynamicProgramHeaders = 7
	linuxX64DynamicHeaderBytes    = 64 + linuxX64DynamicProgramHeaders*56
	linuxX64Interpreter           = "/lib64/ld-linux-x86-64.so.2\x00"
	linuxX64PLTEntryBytes         = 16
)

type LinuxX64DynamicLayoutInfo struct {
	CodeOffset  int
	RDataOffset int
	DataOffset  int
}

func LinuxX64DynamicLayoutV8(codeSize, rdataSize, importCount int) LinuxX64DynamicLayoutInfo {
	codeOffset := linuxX64DynamicCodeOffset()
	pltBytes := (importCount + 1) * linuxX64PLTEntryBytes
	rdataOffset := alignUp(codeOffset+codeSize+pltBytes, 0x1000)
	dataOffset := alignUp(rdataOffset+rdataSize, 0x1000)
	return LinuxX64DynamicLayoutInfo{
		CodeOffset:  codeOffset,
		RDataOffset: rdataOffset,
		DataOffset:  dataOffset,
	}
}

func LinuxX64DynamicDataStartRelV8(codeSize, rdataSize, importCount int) int {
	layout := LinuxX64DynamicLayoutV8(codeSize, rdataSize, importCount)
	return layout.DataOffset - layout.CodeOffset
}

func LinuxX64DynamicRDataStartRelV8(codeSize, rdataSize, importCount int) int {
	layout := LinuxX64DynamicLayoutV8(codeSize, rdataSize, importCount)
	return layout.RDataOffset - layout.CodeOffset
}

func LinuxX64DynamicDataVaddrV8(codeSize, rdataSize, importCount int) int {
	return LinuxX64BaseVaddr + LinuxX64DynamicLayoutV8(codeSize, rdataSize, importCount).DataOffset
}

func LinuxX64DynamicCodeVaddrV8(codeSize, rdataSize, importCount int) int {
	return LinuxX64BaseVaddr + LinuxX64DynamicLayoutV8(codeSize, rdataSize, importCount).CodeOffset
}

// LinuxX64DynamicBSSStartRelV8 reports the code-relative start of the generic
// NOBITS region of a dynamic linux-x64 image. The region follows the dynamic
// metadata inside the writable segment, so its place depends on the imports the
// image links against and on the string table they build.
func LinuxX64DynamicBSSStartRelV8(
	codeSize, rdataSize, dataSize int,
	rawImports []DynamicImport,
	nobits NOBITSRequest,
) (int, error) {
	imports, _, libraries, err := validateDynamicImports(rawImports)
	if err != nil {
		return 0, err
	}
	dynstr, _ := buildDynamicStringTable(imports, libraries)
	layout := makeLinuxX64DynamicLayout(
		codeSize,
		rdataSize,
		dataSize,
		len(imports),
		len(libraries),
		len(dynstr),
		nobits,
	)
	return layout.dataOffset + layout.bssOffset - layout.codeOffset, nil
}

func linuxX64DynamicCodeOffset() int {
	return alignUp(linuxX64DynamicHeaderBytes+len(linuxX64Interpreter), 16)
}

type linuxX64DynamicLayout struct {
	codeOffset    int
	rdataOffset   int
	dataOffset    int
	gotOffset     int
	relaOffset    int
	dynsymOffset  int
	dynstrOffset  int
	hashOffset    int
	dynamicOffset int
	dynamicSize   int
	rwSize        int
	// bssOffset is the data-relative start of the generic NOBITS region and is
	// zero for an image without one; memSize covers the region in memory.
	bssOffset int
	memSize   int
}

func writeELF64LinuxX64Dynamic(path string, img *Image) error {
	if img == nil {
		return fmt.Errorf("missing ELF image")
	}
	if img.EntryOffset > uint64(len(img.Code)) {
		return fmt.Errorf("entry offset out of range")
	}
	imports, importIndex, libraries, err := validateDynamicImports(img.DynamicImports)
	if err != nil {
		return err
	}
	if len(imports) == 0 || len(img.DynamicCallRelocs) == 0 {
		return fmt.Errorf("dynamic ELF requires imports and call relocations")
	}
	dynstr, stringOffsets := buildDynamicStringTable(imports, libraries)
	layout := makeLinuxX64DynamicLayout(
		len(img.Code),
		len(img.RData),
		len(img.Data),
		len(imports),
		len(libraries),
		len(dynstr),
		NOBITSRequest{Size: img.BSSSize, Align: img.BSSAlign},
	)

	text := append([]byte(nil), img.Code...)
	pltOffset := len(text)
	text = append(text, make([]byte, (len(imports)+1)*linuxX64PLTEntryBytes)...)
	base, fileType := img.linuxX64Identity()
	dataVaddr := uint64(base + layout.dataOffset)
	gotVaddr := dataVaddr + uint64(layout.gotOffset)
	dynamicVaddr := dataVaddr + uint64(layout.dynamicOffset)
	if err := encodeLinuxX64PLT(
		text, pltOffset, base+layout.codeOffset, gotVaddr, imports,
	); err != nil {
		return err
	}
	for _, relocation := range img.DynamicCallRelocs {
		identity := relocation.Library + ":" + relocation.Symbol
		index, ok := importIndex[identity]
		if !ok {
			return fmt.Errorf("dynamic call relocation references missing import %q", identity)
		}
		if relocation.At < 0 || relocation.At+4 > len(img.Code) {
			return fmt.Errorf("dynamic call relocation for %q is out of range", identity)
		}
		target := pltOffset + (index+1)*linuxX64PLTEntryBytes
		if err := patchRel32(text, relocation.At, target); err != nil {
			return fmt.Errorf("patch dynamic call %q: %w", identity, err)
		}
	}

	rw := make([]byte, layout.rwSize)
	copy(rw, img.Data)
	putU64(rw, layout.gotOffset, dynamicVaddr)
	for index := range imports {
		entryVaddr := uint64(
			base + layout.codeOffset + pltOffset + (index+1)*linuxX64PLTEntryBytes,
		)
		putU64(rw, layout.gotOffset+(index+3)*8, entryVaddr+6)
		rela := layout.relaOffset + index*24
		putU64(rw, rela, gotVaddr+uint64(index+3)*8)
		putU64(rw, rela+8, uint64(index+1)<<32|7)
		putU64(rw, rela+16, 0)
		sym := layout.dynsymOffset + (index+1)*24
		putU32(rw, sym, stringOffsets[imports[index].Symbol])
		rw[sym+4] = 0x12
	}
	copy(rw[layout.dynstrOffset:], dynstr)
	writeDynamicHash(rw[layout.hashOffset:], len(imports))
	writeDynamicTable(
		rw[layout.dynamicOffset:layout.dynamicOffset+layout.dynamicSize],
		imports,
		libraries,
		stringOffsets,
		dataVaddr,
		layout,
		len(dynstr),
		img.PositionIndependent,
	)

	var out bytes.Buffer
	entry := uint64(base+layout.codeOffset) + img.EntryOffset
	if err := writeDynamicELFHeader(&out, entry, fileType); err != nil {
		return err
	}
	interpOffset := linuxX64DynamicHeaderBytes
	if err := writeDynamicProgramHeaders(&out, interpOffset, layout, uint64(base)); err != nil {
		return err
	}
	if out.Len() != linuxX64DynamicHeaderBytes {
		return fmt.Errorf(
			"dynamic ELF header size = %d, want %d",
			out.Len(),
			linuxX64DynamicHeaderBytes,
		)
	}
	if _, err := out.WriteString(linuxX64Interpreter); err != nil {
		return err
	}
	if out.Len() > layout.codeOffset {
		return fmt.Errorf("dynamic ELF interpreter overlaps code")
	}
	if _, err := out.Write(make([]byte, layout.codeOffset-out.Len())); err != nil {
		return err
	}
	if _, err := out.Write(text); err != nil {
		return err
	}
	if out.Len() > layout.rdataOffset {
		return fmt.Errorf("dynamic ELF text overlaps RData")
	}
	if _, err := out.Write(make([]byte, layout.rdataOffset-out.Len())); err != nil {
		return err
	}
	if _, err := out.Write(img.RData); err != nil {
		return err
	}
	if out.Len() > layout.dataOffset {
		return fmt.Errorf("dynamic ELF RData overlaps data")
	}
	if _, err := out.Write(make([]byte, layout.dataOffset-out.Len())); err != nil {
		return err
	}
	if _, err := out.Write(rw); err != nil {
		return err
	}
	image, err := appendELFDebug(out.Bytes(), img, base, layout.codeOffset, layout.rdataOffset,
		layout.dataOffset, layout.dataOffset+layout.bssOffset, &layout, len(imports), len(dynstr))
	if err != nil {
		return err
	}
	return writeExecutableFile(path, image)
}

func validateDynamicImports(
	input []DynamicImport,
) ([]DynamicImport, map[string]int, []string, error) {
	imports := append([]DynamicImport(nil), input...)
	if len(imports) == 0 || len(imports) > 4096 {
		return nil, nil, nil, fmt.Errorf(
			"dynamic import count %d is outside [1,4096]",
			len(imports),
		)
	}
	identities := make([]string, len(imports))
	symbols := make(map[string]string, len(imports))
	for index, item := range imports {
		if item.Library == "" || item.Symbol == "" {
			return nil, nil, nil, fmt.Errorf("dynamic import %d has empty library or symbol", index)
		}
		identities[index] = item.Library + ":" + item.Symbol
		if index > 0 && identities[index-1] >= identities[index] {
			return nil, nil, nil, fmt.Errorf("dynamic imports must be strictly sorted and unique")
		}
		if library, exists := symbols[item.Symbol]; exists && library != item.Library {
			return nil, nil, nil, fmt.Errorf(
				"dynamic symbol %q has multiple libraries",
				item.Symbol,
			)
		}
		symbols[item.Symbol] = item.Library
	}
	index := make(map[string]int, len(imports))
	librarySet := make(map[string]struct{})
	for i, identity := range identities {
		index[identity] = i
		librarySet[imports[i].Library] = struct{}{}
	}
	libraries := make([]string, 0, len(librarySet))
	for library := range librarySet {
		libraries = append(libraries, library)
	}
	sort.Strings(libraries)
	return imports, index, libraries, nil
}

func buildDynamicStringTable(
	imports []DynamicImport,
	libraries []string,
) ([]byte, map[string]uint32) {
	data := []byte{0}
	offsets := make(map[string]uint32, len(imports)+len(libraries))
	appendValue := func(value string) {
		if _, exists := offsets[value]; exists {
			return
		}
		offsets[value] = uint32(len(data))
		data = append(data, value...)
		data = append(data, 0)
	}
	for _, library := range libraries {
		appendValue(library)
	}
	for _, item := range imports {
		appendValue(item.Symbol)
	}
	return data, offsets
}

func makeLinuxX64DynamicLayout(
	codeSize, rdataSize, dataSize, importCount, libraryCount, dynstrSize int,
	nobits NOBITSRequest,
) linuxX64DynamicLayout {
	segmentLayout := LinuxX64DynamicLayoutV8(codeSize, rdataSize, importCount)
	layout := linuxX64DynamicLayout{
		codeOffset:  segmentLayout.CodeOffset,
		rdataOffset: segmentLayout.RDataOffset,
		dataOffset:  segmentLayout.DataOffset,
	}
	cursor := alignUp(dataSize, 8)
	layout.gotOffset = cursor
	cursor += (importCount + 3) * 8
	layout.relaOffset = cursor
	cursor += importCount * 24
	layout.dynsymOffset = cursor
	cursor += (importCount + 1) * 24
	layout.dynstrOffset = cursor
	cursor += dynstrSize
	cursor = alignUp(cursor, 4)
	layout.hashOffset = cursor
	cursor += (importCount + 5) * 4
	cursor = alignUp(cursor, 8)
	layout.dynamicOffset = cursor
	layout.dynamicSize = (libraryCount + 12) * 16
	layout.rwSize = cursor + layout.dynamicSize
	layout.memSize = layout.rwSize
	if nobits.Size > 0 {
		align := nobits.Align
		if align <= 0 {
			align = 16
		}
		layout.bssOffset = alignUp(layout.rwSize, align)
		layout.memSize = layout.bssOffset + nobits.Size
	}
	return layout
}

func encodeLinuxX64PLT(
	text []byte,
	pltOffset, codeVaddr int,
	gotVaddr uint64,
	imports []DynamicImport,
) error {
	pltVaddr := uint64(codeVaddr + pltOffset)
	plt0 := text[pltOffset : pltOffset+16]
	copy(plt0, []byte{0xff, 0x35, 0, 0, 0, 0, 0xff, 0x25, 0, 0, 0, 0, 0x0f, 0x1f, 0x40, 0x00})
	if err := putDisp32(plt0, 2, gotVaddr+8, pltVaddr+6); err != nil {
		return err
	}
	if err := putDisp32(plt0, 8, gotVaddr+16, pltVaddr+12); err != nil {
		return err
	}
	for index := range imports {
		start := pltOffset + (index+1)*16
		entry := text[start : start+16]
		copy(entry, []byte{0xff, 0x25, 0, 0, 0, 0, 0x68, 0, 0, 0, 0, 0xe9, 0, 0, 0, 0})
		entryVaddr := uint64(codeVaddr + start)
		if err := putDisp32(entry, 2, gotVaddr+uint64(index+3)*8, entryVaddr+6); err != nil {
			return err
		}
		binary.LittleEndian.PutUint32(entry[7:11], uint32(index))
		if err := putDisp32(entry, 12, pltVaddr, entryVaddr+16); err != nil {
			return err
		}
	}
	return nil
}

func patchRel32(code []byte, at, target int) error {
	if at < 0 || at+4 > len(code) || target < 0 || target > len(code) {
		return fmt.Errorf("rel32 patch is out of range")
	}
	disp := int64(target) - int64(at+4)
	if disp < math.MinInt32 || disp > math.MaxInt32 {
		return fmt.Errorf("rel32 displacement is out of range")
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(disp)))
	return nil
}

func putDisp32(out []byte, at int, target, next uint64) error {
	disp := int64(target) - int64(next)
	if at < 0 || at+4 > len(out) || disp < math.MinInt32 || disp > math.MaxInt32 {
		return fmt.Errorf("dynamic displacement is out of range")
	}
	binary.LittleEndian.PutUint32(out[at:at+4], uint32(int32(disp)))
	return nil
}

func writeDynamicHash(out []byte, importCount int) {
	putU32(out, 0, 1)
	putU32(out, 4, uint32(importCount+1))
	if importCount > 0 {
		putU32(out, 8, 1)
	}
	for index := 1; index <= importCount; index++ {
		next := uint32(0)
		if index < importCount {
			next = uint32(index + 1)
		}
		putU32(out, 8+index*4, next)
	}
}

func writeDynamicTable(
	out []byte,
	imports []DynamicImport,
	libraries []string,
	offsets map[string]uint32,
	dataVaddr uint64,
	layout linuxX64DynamicLayout,
	dynstrSize int,
	pie bool,
) {
	cursor := 0
	put := func(tag int64, value uint64) {
		putU64(out, cursor, uint64(tag))
		putU64(out, cursor+8, value)
		cursor += 16
	}
	for _, library := range libraries {
		put(1, uint64(offsets[library]))
	}
	put(4, dataVaddr+uint64(layout.hashOffset))
	put(5, dataVaddr+uint64(layout.dynstrOffset))
	put(6, dataVaddr+uint64(layout.dynsymOffset))
	put(10, uint64(dynstrSize))
	put(11, 24)
	put(3, dataVaddr+uint64(layout.gotOffset))
	put(2, uint64(len(imports)*24))
	put(20, 7)
	put(23, dataVaddr+uint64(layout.relaOffset))
	put(9, 24)
	if pie {
		put(0x6ffffffb, 0x08000000) // DT_FLAGS_1, DF_1_PIE.
	}
	put(0, 0)
}

func writeDynamicELFHeader(out *bytes.Buffer, entry uint64, fileType uint16) error {
	ident := [16]byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0}
	if _, err := out.Write(ident[:]); err != nil {
		return err
	}
	values := []any{
		fileType, uint16(0x3e), uint32(1), entry, uint64(64), uint64(0),
		uint32(0), uint16(64), uint16(56), uint16(linuxX64DynamicProgramHeaders),
		uint16(0), uint16(0), uint16(0),
	}
	for _, value := range values {
		if err := binary.Write(out, binary.LittleEndian, value); err != nil {
			return err
		}
	}
	return nil
}

func writeDynamicProgramHeaders(
	out *bytes.Buffer,
	interpOffset int,
	layout linuxX64DynamicLayout,
	base uint64,
) error {
	rdataVaddr := base + uint64(layout.rdataOffset)
	dataVaddr := base + uint64(layout.dataOffset)
	const phdrBytes = linuxX64DynamicProgramHeaders * 56
	headers := [][8]uint64{
		{6, 4, 64, base + 64, base + 64, phdrBytes, phdrBytes, 8},
		{
			3,
			4,
			uint64(interpOffset),
			base + uint64(interpOffset),
			base + uint64(interpOffset),
			uint64(len(linuxX64Interpreter)),
			uint64(len(linuxX64Interpreter)),
			1,
		},
		{
			1,
			5,
			0,
			base,
			base,
			uint64(layout.rdataOffset),
			uint64(layout.rdataOffset),
			0x1000,
		},
		{
			1,
			4,
			uint64(layout.rdataOffset),
			rdataVaddr,
			rdataVaddr,
			uint64(layout.dataOffset - layout.rdataOffset),
			uint64(layout.dataOffset - layout.rdataOffset),
			0x1000,
		},
		{
			1,
			6,
			uint64(layout.dataOffset),
			dataVaddr,
			dataVaddr,
			uint64(layout.rwSize),
			uint64(layout.memSize),
			0x1000,
		},
		{
			2,
			6,
			uint64(layout.dataOffset + layout.dynamicOffset),
			dataVaddr + uint64(layout.dynamicOffset),
			dataVaddr + uint64(layout.dynamicOffset),
			uint64(layout.dynamicSize),
			uint64(layout.dynamicSize),
			8,
		},
		{0x6474e551, 6, 0, 0, 0, 0, 0, 16},
	}
	for _, header := range headers {
		if err := writeProgramHeader64(out, uint32(header[0]), uint32(header[1]), header[2], header[3], header[4], header[5], header[6], header[7]); err != nil {
			return err
		}
	}
	return nil
}

func writeProgramHeader64(
	out *bytes.Buffer,
	kind, flags uint32,
	offset, vaddr, paddr, fileSize, memSize, align uint64,
) error {
	for _, value := range []any{kind, flags, offset, vaddr, paddr, fileSize, memSize, align} {
		if err := binary.Write(out, binary.LittleEndian, value); err != nil {
			return err
		}
	}
	return nil
}

func putU32(out []byte, offset int, value uint32) {
	binary.LittleEndian.PutUint32(out[offset:offset+4], value)
}

func putU64(out []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(out[offset:offset+8], value)
}
