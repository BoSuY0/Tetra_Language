package linker

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// LinkLinuxX64RuntimeTrustClosedIslandFrozenV3 is the actual source-bound
// Standalone writer path. It does not select Actor/Task or create a P68 permit.
func LinkLinuxX64RuntimeTrustClosedIslandFrozenV3(
	objects []*tobj.Object,
	mainName string,
	origin linkcore.ClosedIslandLinkOriginV1,
) (*elf.FrozenLinuxX64V3, error) {
	var frozen *elf.FrozenLinuxX64V3
	_, err := linkLinuxX64RuntimeTrustWithFrozenV3(
		objects, mainName, runtimeobjecttrust.ProfileStandalone, &origin, &frozen,
	)
	if err != nil {
		return nil, err
	}
	if frozen == nil {
		return nil, fmt.Errorf("P68 final RX: no frozen source-bound image")
	}
	return frozen, nil
}

// checkRuntimeTrustFrozenRXV3 checks the actual rendered file that the
// source-bound writer will consume. It verifies a static byte envelope, not
// indirect targets, return provenance, syscalls, or runtime VMA state.
func checkRuntimeTrustFrozenRXV3(
	frozen *elf.FrozenLinuxX64V3,
	image *elf.Image,
	proof *linkcore.P68FinalRXStaticV3,
) error {
	if frozen == nil || image == nil || proof == nil || !image.LifecycleV1 ||
		image.ActorTaskNOBITSV2 != nil || image.BSSSize != 0 || image.BSSAlign != 0 ||
		len(image.DynamicImports) != 0 || len(image.DynamicCallRelocs) != 0 {
		return fmt.Errorf("P68 final RX: frozen static image origin is incomplete")
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	codeVAddr := uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	if image.EntryOffset >= uint64(len(image.Code)) || !proof.MatchesCodeV3(image.Code, codeVAddr) {
		return fmt.Errorf("P68 final RX: frozen image Code or entry changed")
	}
	raw := frozen.BytesCopyV3()
	if len(raw) < layout.FileSize || len(raw) < 64+3*56 ||
		layout.CodeOffset < 64+3*56 || layout.RDataOffset < layout.CodeOffset+len(image.Code) ||
		layout.DataOffset < layout.RDataOffset+len(image.RData) ||
		layout.DataOffset > layout.FileSize || len(image.Data) > layout.FileSize-layout.DataOffset {
		return fmt.Errorf("P68 final RX: ELF geometry is incomplete")
	}
	if !bytes.Equal(raw[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}) ||
		binary.LittleEndian.Uint16(raw[16:18]) != 2 ||
		binary.LittleEndian.Uint16(raw[18:20]) != 0x3e ||
		binary.LittleEndian.Uint64(raw[24:32]) != codeVAddr+image.EntryOffset ||
		binary.LittleEndian.Uint64(raw[32:40]) != 64 ||
		binary.LittleEndian.Uint16(raw[52:54]) != 64 ||
		binary.LittleEndian.Uint16(raw[54:56]) != 56 ||
		binary.LittleEndian.Uint16(raw[56:58]) != 3 {
		return fmt.Errorf("P68 final RX: ELF header changed")
	}
	for index, want := range []struct {
		flags                          uint32
		offset, fileBytes, memoryBytes uint64
	}{
		{5, 0, uint64(layout.RDataOffset), uint64(layout.RDataOffset)},
		{4, uint64(layout.RDataOffset), uint64(len(image.RData)), uint64(len(image.RData))},
		{6, uint64(layout.DataOffset), uint64(layout.DataFileSize), uint64(layout.DataMemorySize)},
	} {
		ph := raw[64+index*56 : 64+(index+1)*56]
		if binary.LittleEndian.Uint32(ph[0:4]) != 1 ||
			binary.LittleEndian.Uint32(ph[4:8]) != want.flags ||
			binary.LittleEndian.Uint64(ph[8:16]) != want.offset ||
			binary.LittleEndian.Uint64(ph[16:24]) != uint64(elf.LinuxX64BaseVaddr)+want.offset ||
			binary.LittleEndian.Uint64(ph[24:32]) != uint64(elf.LinuxX64BaseVaddr)+want.offset ||
			binary.LittleEndian.Uint64(ph[32:40]) != want.fileBytes ||
			binary.LittleEndian.Uint64(ph[40:48]) != want.memoryBytes ||
			binary.LittleEndian.Uint64(ph[48:56]) != 4096 {
			return fmt.Errorf("P68 final RX: PT_LOAD %d changed or aliases another segment", index)
		}
	}
	if !p68ZeroRXBytesV3(raw[64+3*56:layout.CodeOffset]) ||
		!bytes.Equal(raw[layout.CodeOffset:layout.CodeOffset+len(image.Code)], image.Code) ||
		!p68ZeroRXBytesV3(raw[layout.CodeOffset+len(image.Code):layout.RDataOffset]) ||
		!bytes.Equal(raw[layout.RDataOffset:layout.RDataOffset+len(image.RData)], image.RData) ||
		!bytes.Equal(raw[layout.DataOffset:layout.DataOffset+len(image.Data)], image.Data) ||
		!p68ZeroMappedDataTailV3(raw, layout.DataOffset+len(image.Data), layout.FileSize) {
		return fmt.Errorf("P68 final RX: mapped bytes changed outside authenticated sections")
	}
	return nil
}

// The lifecycle control page starts in NOBITS memory. The file bytes between
// Data and that page are still mapped by the RW PT_LOAD and must be zero.
func p68ZeroMappedDataTailV3(raw []byte, dataEnd, fileEnd int) bool {
	return dataEnd >= 0 && fileEnd >= dataEnd && fileEnd <= len(raw) &&
		p68ZeroRXBytesV3(raw[dataEnd:fileEnd])
}

func p68ZeroRXBytesV3(raw []byte) bool {
	for _, b := range raw {
		if b != 0 {
			return false
		}
	}
	return true
}
