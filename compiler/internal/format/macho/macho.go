package macho

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

const (
	machoMagic64          = 0xFEEDFACF
	machoCpuTypeX86_64    = 0x01000007
	machoCpuSubtypeX86_64 = 3
	machoFiletypeExecute  = 2
	machoCmdSegment64     = 0x19
	machoCmdMain          = 0x80000028
	machoCmdUnixThread    = 0x5
	machoX86ThreadState64 = 4
	machoX86ThreadCount64 = 42
	machoX86RegisterRIP   = 16
	machoPageSize         = 0x1000
	machoBaseAddr         = 0x100000000
)

const (
	MachOMagic64          = machoMagic64
	MachOCpuTypeX86_64    = machoCpuTypeX86_64
	MachOCpuSubtypeX86_64 = machoCpuSubtypeX86_64
	MachOFiletypeExecute  = machoFiletypeExecute
	MachOCmdSegment64     = machoCmdSegment64
	MachOCmdMain          = machoCmdMain
	MachOCmdUnixThread    = machoCmdUnixThread
)

type DataReloc struct {
	At        int
	TargetOff uint32
}

type MachOImage struct {
	Text              []byte
	RData             []byte
	Data              []byte
	EntryTextOff      uint32
	DataRelocs        []DataReloc
	MutableDataRelocs []DataReloc
}

func WriteMachO64MacOSX64(path string, img *MachOImage) error {
	if img == nil {
		return fmt.Errorf("missing Mach-O image")
	}
	if uint64(img.EntryTextOff) >= uint64(len(img.Text)) {
		return fmt.Errorf("entry offset out of range")
	}

	textData := append([]byte(nil), img.Text...)
	rdataData := append([]byte(nil), img.RData...)
	dataData := append([]byte(nil), img.Data...)

	segmentCmdSize := 72
	sectionSize := 80
	textCmdSize := segmentCmdSize + sectionSize
	rdataCmdSize := segmentCmdSize + sectionSize
	dataCmdSize := segmentCmdSize + sectionSize
	threadCmdSize := 16 + machoX86ThreadCount64*4
	sizeofcmds := segmentCmdSize + textCmdSize + rdataCmdSize + dataCmdSize + threadCmdSize

	headerSize := 32 + sizeofcmds
	textFileOff := alignUp(headerSize, machoPageSize)
	textFileSize := alignUp(len(textData), machoPageSize)
	rdataFileOff := textFileOff + textFileSize
	rdataFileSize := alignUp(len(rdataData), machoPageSize)
	dataFileOff := rdataFileOff + rdataFileSize
	dataFileSize := alignUp(len(dataData), machoPageSize)

	textVMAddr := machoBaseAddr + uint64(textFileOff)
	rdataVMAddr := machoBaseAddr + uint64(rdataFileOff)
	dataVMAddr := machoBaseAddr + uint64(dataFileOff)

	for _, reloc := range img.DataRelocs {
		if !validDisp32PatchOffset(textData, reloc.At) {
			return fmt.Errorf("rdata relocation out of range")
		}
		if reloc.TargetOff >= uint32(len(rdataData)) {
			return fmt.Errorf("rdata relocation target out of range")
		}
		target := rdataVMAddr + uint64(reloc.TargetOff)
		if err := patchRipDisp32From64(textData, reloc.At, textVMAddr, target); err != nil {
			return err
		}
	}
	for _, reloc := range img.MutableDataRelocs {
		if !validDisp32PatchOffset(textData, reloc.At) {
			return fmt.Errorf("mutable data relocation out of range")
		}
		if reloc.TargetOff >= uint32(len(dataData)) {
			return fmt.Errorf("mutable data relocation target out of range")
		}
		target := dataVMAddr + uint64(reloc.TargetOff)
		if err := patchRipDisp32From64(textData, reloc.At, textVMAddr, target); err != nil {
			return err
		}
	}

	var buf bytes.Buffer
	if err := writeMachOU32(&buf, machoMagic64); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, machoCpuTypeX86_64); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, machoCpuSubtypeX86_64); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, machoFiletypeExecute); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, 5); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, uint32(sizeofcmds)); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, 0); err != nil {
		return err
	}
	if err := writeMachOU32(&buf, 0); err != nil {
		return err
	}

	if err := writeSegment64(
		&buf, "__PAGEZERO", segmentCmdSize, 0, machoBaseAddr, 0, 0, 0, 0, 0,
	); err != nil {
		return err
	}
	if err := writeSegment64(
		&buf,
		"__TEXT",
		textCmdSize,
		machoBaseAddr,
		uint64(rdataFileOff),
		0,
		uint64(rdataFileOff),
		0x5,
		0x5,
		1,
	); err != nil {
		return err
	}
	if err := writeSection64(
		&buf,
		"__text",
		"__TEXT",
		textVMAddr,
		uint64(len(textData)),
		uint32(textFileOff),
		4,
		0x80000400,
	); err != nil {
		return err
	}

	if err := writeSegment64(
		&buf,
		"__TEXT",
		rdataCmdSize,
		rdataVMAddr,
		uint64(rdataFileSize),
		uint64(rdataFileOff),
		uint64(rdataFileSize),
		0x1,
		0x1,
		1,
	); err != nil {
		return err
	}
	if err := writeSection64(
		&buf,
		"__const",
		"__TEXT",
		rdataVMAddr,
		uint64(len(rdataData)),
		uint32(rdataFileOff),
		6,
		0,
	); err != nil {
		return err
	}

	if err := writeSegment64(
		&buf,
		"__DATA",
		dataCmdSize,
		dataVMAddr,
		uint64(dataFileSize),
		uint64(dataFileOff),
		uint64(dataFileSize),
		0x3,
		0x3,
		1,
	); err != nil {
		return err
	}
	if err := writeSection64(
		&buf,
		"__data",
		"__DATA",
		dataVMAddr,
		uint64(len(dataData)),
		uint32(dataFileOff),
		6,
		0,
	); err != nil {
		return err
	}

	if err := writeUnixThread64(&buf, threadCmdSize, textVMAddr+uint64(img.EntryTextOff)); err != nil {
		return err
	}

	if buf.Len() > textFileOff {
		return fmt.Errorf("unexpected header size")
	}
	if err := writePadding(&buf, textFileOff-buf.Len()); err != nil {
		return err
	}
	if _, err := buf.Write(textData); err != nil {
		return err
	}
	if err := writePadding(&buf, textFileSize-len(textData)); err != nil {
		return err
	}
	if _, err := buf.Write(rdataData); err != nil {
		return err
	}
	if err := writePadding(&buf, rdataFileSize-len(rdataData)); err != nil {
		return err
	}
	if _, err := buf.Write(dataData); err != nil {
		return err
	}
	if err := writePadding(&buf, dataFileSize-len(dataData)); err != nil {
		return err
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o755); err != nil {
		return err
	}
	return nil
}

func writeUnixThread64(w *bytes.Buffer, size int, entry uint64) error {
	// LC_MAIN requires dyld. A standalone image must supply a thread state.
	header := []uint32{
		machoCmdUnixThread, uint32(size), machoX86ThreadState64, machoX86ThreadCount64,
	}
	for _, word := range header {
		if err := writeMachOU32(w, word); err != nil {
			return err
		}
	}
	var registers [machoX86ThreadCount64 / 2]uint64
	registers[machoX86RegisterRIP] = entry
	for _, register := range registers {
		if err := writeMachOU64(w, register); err != nil {
			return err
		}
	}
	return nil
}

func writeSegment64(
	w *bytes.Buffer,
	name string,
	cmdsize int,
	vmaddr, vmsize, fileoff, filesize uint64,
	maxprot, initprot uint32,
	nsects uint32,
) error {
	if err := writeMachOU32(w, machoCmdSegment64); err != nil {
		return err
	}
	if err := writeMachOU32(w, uint32(cmdsize)); err != nil {
		return err
	}
	if err := writeMachOName(w, name); err != nil {
		return err
	}
	if err := writeMachOU64(w, vmaddr); err != nil {
		return err
	}
	if err := writeMachOU64(w, vmsize); err != nil {
		return err
	}
	if err := writeMachOU64(w, fileoff); err != nil {
		return err
	}
	if err := writeMachOU64(w, filesize); err != nil {
		return err
	}
	if err := writeMachOU32(w, maxprot); err != nil {
		return err
	}
	if err := writeMachOU32(w, initprot); err != nil {
		return err
	}
	if err := writeMachOU32(w, nsects); err != nil {
		return err
	}
	if err := writeMachOU32(w, 0); err != nil {
		return err
	}
	return nil
}

func writeSection64(
	w *bytes.Buffer,
	sectName, segName string,
	addr, size uint64,
	offset uint32,
	align uint32,
	flags uint32,
) error {
	if err := writeMachOName(w, sectName); err != nil {
		return err
	}
	if err := writeMachOName(w, segName); err != nil {
		return err
	}
	if err := writeMachOU64(w, addr); err != nil {
		return err
	}
	if err := writeMachOU64(w, size); err != nil {
		return err
	}
	if err := writeMachOU32(w, offset); err != nil {
		return err
	}
	if err := writeMachOU32(w, align); err != nil {
		return err
	}
	if err := writeMachOU32(w, 0); err != nil {
		return err
	}
	if err := writeMachOU32(w, 0); err != nil {
		return err
	}
	if err := writeMachOU32(w, flags); err != nil {
		return err
	}
	if err := writeMachOU32(w, 0); err != nil {
		return err
	}
	if err := writeMachOU32(w, 0); err != nil {
		return err
	}
	if err := writeMachOU32(w, 0); err != nil {
		return err
	}
	return nil
}

func writeMachOName(w *bytes.Buffer, name string) error {
	var buf [16]byte
	copy(buf[:], name)
	_, err := w.Write(buf[:])
	return err
}

func writeMachOU32(w *bytes.Buffer, v uint32) error {
	return binary.Write(w, binary.LittleEndian, v)
}

func writeMachOU64(w *bytes.Buffer, v uint64) error {
	return binary.Write(w, binary.LittleEndian, v)
}

func alignUp(size, align int) int {
	if align <= 0 {
		return size
	}
	rem := size % align
	if rem == 0 {
		return size
	}
	return size + (align - rem)
}

func writePadding(w *bytes.Buffer, size int) error {
	if size < 0 {
		return fmt.Errorf("negative padding size")
	}
	if size == 0 {
		return nil
	}
	_, err := w.Write(make([]byte, size))
	return err
}

func patchRipDisp32From64(code []byte, at int, srcVA, targetVA uint64) error {
	if !validDisp32PatchOffset(code, at) {
		return fmt.Errorf("rel32 patch offset out of range")
	}
	next := srcVA + uint64(at+4)
	disp := int64(targetVA) - int64(next)
	if disp < -2147483648 || disp > 2147483647 {
		return fmt.Errorf("rel32 target out of range")
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(disp)))
	return nil
}

func validDisp32PatchOffset(code []byte, at int) bool {
	return at >= 0 && at <= len(code)-4
}
