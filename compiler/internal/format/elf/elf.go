package elf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

type Image struct {
	Code []byte
	Data []byte
	// RData is read-only initialized data placed after the code inside the
	// executable segment at RDataAlign (a power of two, default 16).
	RData      []byte
	RDataAlign int
	// BSSSize bytes of zero NOBITS memory follow the writable data at
	// BSSAlign (a power of two, default 16) without occupying file bytes.
	BSSSize           int
	BSSAlign          int
	EntryOffset       uint64
	DynamicImports    []DynamicImport
	DynamicCallRelocs []DynamicCallReloc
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
	CodeOffset int
	// RDataOffset is the file offset of the read-only data inside the
	// executable segment; it equals the code end when there is none.
	RDataOffset int
	DataOffset  int
	// BSSOffset is the offset from the image base of the NOBITS region; it
	// equals FileSize when there is none.
	BSSOffset int
	FileSize  int
	// MemSize is the memory extent of the writable segment: data plus any
	// alignment padding and NOBITS bytes.
	MemSize int
}

type LinuxX32LayoutInfo struct {
	CodeOffset int
	DataOffset int
	FileSize   int
}

type LinuxX86LayoutInfo struct {
	CodeOffset int
	DataOffset int
	FileSize   int
}

func LinuxX64Layout(codeSize, dataSize int) LinuxX64LayoutInfo {
	return LinuxX64SectionLayout(SectionSizes{CodeSize: codeSize, DataSize: dataSize})
}

// SectionSizes describes every linked section an ELF layout places.
type SectionSizes struct {
	CodeSize   int
	RDataSize  int
	RDataAlign int
	DataSize   int
	BSSSize    int
	BSSAlign   int
}

// SectionAlignment normalizes a declared section alignment: zero or values
// below the 16-byte object data alignment fall back to 16.
func SectionAlignment(align int) int {
	if align < 16 {
		return 16
	}
	return align
}

// LinuxX64SectionLayout places code, read-only data, writable data and
// NOBITS. Images without read-only data or NOBITS keep the exact historical
// two-segment layout.
func LinuxX64SectionLayout(sizes SectionSizes) LinuxX64LayoutInfo {
	const (
		elfHeaderSize  = 64
		programHdrSize = 56
		programHdrNum  = 2
		pageAlign      = 0x1000
	)

	codeOffset := elfHeaderSize + (programHdrSize * programHdrNum)
	rdataOffset := codeOffset + sizes.CodeSize
	if sizes.RDataSize > 0 {
		rdataOffset = alignUp(rdataOffset, SectionAlignment(sizes.RDataAlign))
	}
	textEnd := rdataOffset + sizes.RDataSize
	dataOffset := alignUp(textEnd, pageAlign)
	fileSize := dataOffset + sizes.DataSize
	bssOffset := fileSize
	memSize := sizes.DataSize
	if sizes.BSSSize > 0 {
		bssOffset = dataOffset + alignUp(sizes.DataSize, SectionAlignment(sizes.BSSAlign))
		memSize = bssOffset - dataOffset + sizes.BSSSize
	}
	return LinuxX64LayoutInfo{
		CodeOffset:  codeOffset,
		RDataOffset: rdataOffset,
		DataOffset:  dataOffset,
		BSSOffset:   bssOffset,
		FileSize:    fileSize,
		MemSize:     memSize,
	}
}

func imageSectionSizes(img *Image) SectionSizes {
	return SectionSizes{
		CodeSize:   len(img.Code),
		RDataSize:  len(img.RData),
		RDataAlign: img.RDataAlign,
		DataSize:   len(img.Data),
		BSSSize:    img.BSSSize,
		BSSAlign:   img.BSSAlign,
	}
}

func rejectSectionsForTarget(img *Image, target string) error {
	if len(img.RData) != 0 || img.BSSSize != 0 {
		return fmt.Errorf("read-only data and NOBITS sections are not supported for %s", target)
	}
	return nil
}

func LinuxX32Layout(codeSize, dataSize int) LinuxX32LayoutInfo {
	const (
		elfHeaderSize  = 52
		programHdrSize = 32
		programHdrNum  = 2
		pageAlign      = 0x1000
	)

	codeOffset := elfHeaderSize + (programHdrSize * programHdrNum)
	textEnd := codeOffset + codeSize
	dataOffset := alignUp(textEnd, pageAlign)
	fileSize := dataOffset + dataSize
	return LinuxX32LayoutInfo{
		CodeOffset: codeOffset,
		DataOffset: dataOffset,
		FileSize:   fileSize,
	}
}

func LinuxX86Layout(codeSize, dataSize int) LinuxX86LayoutInfo {
	const (
		elfHeaderSize  = 52
		programHdrSize = 32
		programHdrNum  = 2
		pageAlign      = 0x1000
	)

	codeOffset := elfHeaderSize + (programHdrSize * programHdrNum)
	textEnd := codeOffset + codeSize
	dataOffset := alignUp(textEnd, pageAlign)
	fileSize := dataOffset + dataSize
	return LinuxX86LayoutInfo{
		CodeOffset: codeOffset,
		DataOffset: dataOffset,
		FileSize:   fileSize,
	}
}

func WriteELF64LinuxX64(path string, img *Image) error {
	if img == nil {
		return fmt.Errorf("missing ELF image")
	}
	if len(img.DynamicImports) != 0 || len(img.DynamicCallRelocs) != 0 {
		return writeELF64LinuxX64Dynamic(path, img)
	}
	if img.EntryOffset > uint64(len(img.Code)) {
		return fmt.Errorf("entry offset out of range")
	}

	layout := LinuxX64SectionLayout(imageSectionSizes(img))
	entry := uint64(LinuxX64BaseVaddr+layout.CodeOffset) + img.EntryOffset

	var buf bytes.Buffer
	eIdent := [16]byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0}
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
	if err := writeLE(&buf, uint64(entry)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(64)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(64)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(56)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint16(2)); err != nil {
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
	if err := writeLE(&buf, uint32(pfR|pfX)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(0)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(LinuxX64BaseVaddr)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(LinuxX64BaseVaddr)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(0x1000)); err != nil {
		return err
	}

	if err := writeLE(&buf, uint32(ptLoad)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(pfR|pfW)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(LinuxX64BaseVaddr+layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(LinuxX64BaseVaddr+layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(len(img.Data))); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(layout.MemSize)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint64(0x1000)); err != nil {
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
		return fmt.Errorf("unexpected code size")
	}
	if _, err := buf.Write(make([]byte, layout.RDataOffset-buf.Len())); err != nil {
		return err
	}
	if _, err := buf.Write(img.RData); err != nil {
		return err
	}
	if buf.Len() > layout.DataOffset {
		return fmt.Errorf("unexpected text size")
	}
	dataPad := make([]byte, layout.DataOffset-buf.Len())
	if _, err := buf.Write(dataPad); err != nil {
		return err
	}
	if len(img.Data) > 0 {
		if _, err := buf.Write(img.Data); err != nil {
			return err
		}
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o755); err != nil {
		return err
	}
	return nil
}

func WriteELF32LinuxX32(path string, img *Image) error {
	if img == nil {
		return fmt.Errorf("missing ELF image")
	}
	if img.EntryOffset > uint64(len(img.Code)) {
		return fmt.Errorf("entry offset out of range")
	}

	if err := rejectSectionsForTarget(img, "linux-x32"); err != nil {
		return err
	}
	layout := LinuxX32Layout(len(img.Code), len(img.Data))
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
	if err := writeLE(&buf, uint16(2)); err != nil {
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
	if err := writeLE(&buf, uint32(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.DataOffset)); err != nil {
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
	if buf.Len() > layout.DataOffset {
		return fmt.Errorf("unexpected text size")
	}
	dataPad := make([]byte, layout.DataOffset-buf.Len())
	if _, err := buf.Write(dataPad); err != nil {
		return err
	}
	if len(img.Data) > 0 {
		if _, err := buf.Write(img.Data); err != nil {
			return err
		}
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o755); err != nil {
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

	if err := rejectSectionsForTarget(img, "linux-x86"); err != nil {
		return err
	}
	layout := LinuxX86Layout(len(img.Code), len(img.Data))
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
	if err := writeLE(&buf, uint16(2)); err != nil {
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
	if err := writeLE(&buf, uint32(layout.DataOffset)); err != nil {
		return err
	}
	if err := writeLE(&buf, uint32(layout.DataOffset)); err != nil {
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
	if buf.Len() > layout.DataOffset {
		return fmt.Errorf("unexpected text size")
	}
	dataPad := make([]byte, layout.DataOffset-buf.Len())
	if _, err := buf.Write(dataPad); err != nil {
		return err
	}
	if len(img.Data) > 0 {
		if _, err := buf.Write(img.Data); err != nil {
			return err
		}
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o755); err != nil {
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
