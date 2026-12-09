package elf

import (
	"bytes"
	debugelf "debug/elf"
	"encoding/binary"
	"testing"
)

// These fixtures check layout and serialization only. They do not issue a
// runtime role, source origin, ACTIVE witness, or native admission proof.
func actorRetainedELFLayoutFixtureV3() *Image {
	return &Image{
		Code:        []byte{0x0f, 0x0b},
		RData:       make([]byte, 768),
		Data:        make([]byte, 2112),
		BSSSize:     8_425_472,
		BSSAlign:    4096,
		LifecycleV1: true,
		Lifecycle: &LifecycleMetadataV1{
			ProfileRDataOffset:       0,
			ConfigurationRDataOffset: 256,
			FreezeHelperCodeOffset:   0,
		},
	}
}

func TestActorRetainedNativeCandidateELFV3PreservesProtectedPagesAndZeroOwnedTail(t *testing.T) {
	img := actorRetainedELFLayoutFixtureV3()
	layout, err := LinuxX64ActorRetainedNativeCandidateLayoutV3(
		len(img.Code),
		len(img.RData),
		len(img.Data),
		NOBITSRequest{Size: img.BSSSize, Align: img.BSSAlign},
	)
	if err != nil {
		t.Fatal(err)
	}
	old := LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), true)
	if layout.CodeOffset != old.CodeOffset || layout.RDataOffset != old.RDataOffset ||
		layout.DataOffset != old.DataOffset || layout.FileSize != old.FileSize ||
		layout.LifecycleControlOffset != old.LifecycleControlOffset ||
		layout.LifecycleEvidenceOffset != old.LifecycleEvidenceOffset ||
		layout.LifecyclePlanOffset != old.LifecyclePlanOffset ||
		layout.BSSOffset != old.LifecyclePlanOffset+LifecyclePlanPageBytesV1 ||
		layout.BSSOffset%4096 != 0 ||
		layout.BSSOffset+img.BSSSize-layout.DataOffset != layout.DataMemorySize {
		t.Fatal("ordinary BSS changed or aliased protected lifecycle geometry")
	}
	const logical = 8_423_424
	if img.BSSSize-logical != 2048 || (logical+4095)&^4095 != img.BSSSize {
		t.Fatal("complete reactor zero-tail geometry changed")
	}
	wire, err := RenderActorRetainedNativeCandidateV3(img)
	if err != nil {
		t.Fatal(err)
	}
	file, err := debugelf.NewFile(bytes.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if len(file.Progs) != 3 || file.Progs[0].Flags != debugelf.PF_R|debugelf.PF_X ||
		file.Progs[1].Flags != debugelf.PF_R || file.Progs[2].Flags != debugelf.PF_R|debugelf.PF_W {
		t.Fatal("candidate segment permissions changed")
	}
	rw := file.Progs[2]
	if rw.Off+rw.Filesz != uint64(layout.LifecycleControlOffset) ||
		rw.Vaddr+rw.Memsz != uint64(LinuxX64BaseVaddr+layout.BSSOffset+img.BSSSize) ||
		rw.Align != 4096 || rw.Memsz-rw.Filesz != uint64(LifecyclePageExtentBytesV1+img.BSSSize) {
		t.Fatal("complete NOBITS owner interval is not virgin zero-filled memory")
	}
	// Existing selected layout and writer still ignore generic lifecycle BSS.
	component := *img
	component.BSSSize, component.BSSAlign = 0, 0
	base, err := renderELF64LinuxX64StaticV3(&component)
	if err != nil {
		t.Fatal(err)
	}
	const changed = 64 + 2*56 + 40
	if len(base) != len(wire) {
		t.Fatal("BSS occupied file bytes")
	}
	for at := range base {
		if at >= changed && at < changed+8 {
			continue
		}
		if base[at] != wire[at] {
			t.Fatalf("unrelated ELF byte %d changed", at)
		}
	}
}

func TestActorRetainedNativeCandidateELFV3RejectsBadBoundsAndAlignment(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	for _, test := range []struct {
		code, rdata, data int
		bss               NOBITSRequest
	}{
		{0, 768, 2112, NOBITSRequest{4096, 4096}},
		{-1, 768, 2112, NOBITSRequest{4096, 4096}},
		{2, -1, 2112, NOBITSRequest{4096, 4096}},
		{2, 768, -1, NOBITSRequest{4096, 4096}},
		{2, 768, 2112, NOBITSRequest{-1, 4096}},
		{2, 768, 2112, NOBITSRequest{0, 4096}},
		{2, 768, 2112, NOBITSRequest{1, 4096}},
		{2, 768, 2112, NOBITSRequest{4097, 4096}},
		{2, 768, 2112, NOBITSRequest{4096, 64}},
		{2, 768, 2112, NOBITSRequest{4096, 6144}},
		{2, 768, 2112, NOBITSRequest{4096, 8192}},
		{2, 768, 2112, NOBITSRequest{4096, 8 * 1024 * 1024}},
		{maxInt, 768, 2112, NOBITSRequest{4096, 4096}},
		{2, 768, 2112, NOBITSRequest{maxInt, 4096}},
	} {
		if _, err := LinuxX64ActorRetainedNativeCandidateLayoutV3(
			test.code,
			test.rdata,
			test.data,
			test.bss,
		); err == nil {
			t.Fatalf("invalid layout accepted: %+v", test)
		}
	}
	if uint64(maxInt) >= uint64(1<<47) {
		canonicalEnd := uint64(1) << 47
		for _, request := range []NOBITSRequest{
			{Size: 4096, Align: int(canonicalEnd)},
			{Size: int(canonicalEnd - uint64(LinuxX64BaseVaddr)), Align: 4096},
		} {
			if _, err := LinuxX64ActorRetainedNativeCandidateLayoutV3(2, 768, 2112, request); err == nil {
				t.Fatalf("noncanonical final virtual extent accepted: %+v", request)
			}
		}
	}
	for _, mutate := range []func(*Image){
		func(img *Image) { img.LifecycleV1 = false },
		func(img *Image) { img.Lifecycle = nil },
		func(img *Image) { img.Lifecycle.ConfigurationRDataOffset = 64 },
		func(img *Image) { img.ActorTaskNOBITSV2 = &ActorTaskNOBITSRequestV2{} },
		func(img *Image) { img.EntryOffset = 1 },
		func(img *Image) { img.DynamicImports = []DynamicImport{{Library: "libc", Symbol: "read"}} },
	} {
		img := actorRetainedELFLayoutFixtureV3()
		mutate(img)
		if _, err := RenderActorRetainedNativeCandidateV3(img); err == nil {
			t.Fatal("invalid candidate image accepted")
		}
	}
}

func TestActorRetainedNativeCandidateELFV3RejectsSegmentAndWireMutation(t *testing.T) {
	img := actorRetainedELFLayoutFixtureV3()
	layout, err := LinuxX64ActorRetainedNativeCandidateLayoutV3(
		len(img.Code),
		len(img.RData),
		len(img.Data),
		NOBITSRequest{img.BSSSize, img.BSSAlign},
	)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := RenderActorRetainedNativeCandidateV3(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func([]byte){
		func(raw []byte) { raw[64+2*56+4] |= 1 },
		func(raw []byte) {
			binary.LittleEndian.PutUint64(raw[64+2*56+40:64+2*56+48], uint64(layout.DataMemorySize-2048))
		},
		func(raw []byte) { raw[layout.CodeOffset] ^= 1 },
		func(raw []byte) { raw[layout.DataOffset] = 1 },
	} {
		changed := bytes.Clone(wire)
		mutate(changed)
		if err := validateActorRetainedNativeWireV3(changed, img, layout); err == nil {
			t.Fatal("altered final ELF accepted")
		}
	}
	aliased := layout
	aliased.BSSOffset -= 4096
	if err := validateActorRetainedNativeWireV3(wire, img, aliased); err == nil {
		t.Fatal("ordinary BSS aliased the protected plan page")
	}
}
