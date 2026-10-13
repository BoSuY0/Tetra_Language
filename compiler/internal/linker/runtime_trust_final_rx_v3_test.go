package linker

import (
	"testing"

	"tetra_language/compiler/internal/format/elf"
)

func TestRuntimeTrustFrozenRXRejectsNonzeroMappedRWTailV3(t *testing.T) {
	image := &elf.Image{
		Code:        []byte{0xc3},
		RData:       make([]byte, elf.LifecycleProfileBytesV1+elf.LifecycleConfigurationBytesV1),
		Data:        []byte{7},
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ConfigurationRDataOffset: elf.LifecycleProfileBytesV1,
		},
	}
	frozen, err := elf.FreezeLinuxX64V3(image)
	if err != nil {
		t.Fatal(err)
	}
	raw := frozen.BytesCopyV3()
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	dataEnd := layout.DataOffset + len(image.Data)
	if dataEnd >= layout.FileSize || layout.FileSize >= len(raw) {
		t.Fatalf("fixture lacks a distinct mapped RW tail and metadata: %+v, raw=%d", layout, len(raw))
	}
	if !p68ZeroMappedDataTailV3(raw, dataEnd, layout.FileSize) {
		t.Fatal("actual lifecycle renderer wrote nonzero mapped RW padding")
	}
	raw[dataEnd] = 1
	if p68ZeroMappedDataTailV3(raw, dataEnd, layout.FileSize) {
		t.Fatal("nonzero first mapped RW padding byte was accepted")
	}
	raw[dataEnd] = 0
	raw[layout.FileSize-1] = 1
	if p68ZeroMappedDataTailV3(raw, dataEnd, layout.FileSize) {
		t.Fatal("nonzero last mapped RW padding byte was accepted")
	}
	raw[layout.FileSize-1] = 0
	raw[layout.FileSize] = 1 // ELF section metadata is outside PT_LOAD.
	if !p68ZeroMappedDataTailV3(raw, dataEnd, layout.FileSize) {
		t.Fatal("unmapped ELF section metadata was mistaken for RW PT_LOAD padding")
	}
	if p68ZeroMappedDataTailV3(raw, dataEnd, len(raw)+1) ||
		p68ZeroMappedDataTailV3(raw, layout.FileSize+1, layout.FileSize) {
		t.Fatal("invalid mapped RW padding bounds were accepted")
	}
}
