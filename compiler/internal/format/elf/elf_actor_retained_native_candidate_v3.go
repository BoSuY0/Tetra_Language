package elf

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// LinuxX64ActorRetainedNativeCandidateLayoutV3 preserves the V1 file-backed
// sections and all three protected lifecycle pages. Ordinary, constructor-
// owned NOBITS follows those pages. This numeric layout carries no source
// origin or runtime permit. The private linker must prove every owned span.
func LinuxX64ActorRetainedNativeCandidateLayoutV3(
	codeSize, rdataSize, dataSize int,
	nobits NOBITSRequest,
) (LinuxX64LayoutInfo, error) {
	maxInt := int(^uint(0) >> 1)
	if codeSize <= 0 || rdataSize < 0 || dataSize < 0 || nobits.Size < 0 ||
		(nobits.Size == 0 && nobits.Align != 0) {
		return LinuxX64LayoutInfo{}, fmt.Errorf("retained native ELF: invalid section extent")
	}
	align := nobits.Align
	if nobits.Size != 0 && align != 4096 {
		return LinuxX64LayoutInfo{}, fmt.Errorf(
			"retained native ELF: NOBITS alignment is not the candidate page alignment",
		)
	}
	// The request must own its complete page tail. This helper must not add
	// memory that the source-bound private placement did not reserve.
	if nobits.Size != 0 && nobits.Size%4096 != 0 {
		return LinuxX64LayoutInfo{}, fmt.Errorf(
			"retained native ELF: NOBITS extent does not own a complete page tail",
		)
	}
	if align == 0 {
		align = 4096
	}
	// Bound every unchecked sum/alignment used by the unchanged V8 helper.
	margin := 3*4096 + LifecyclePageExtentBytesV1 + 512
	remaining := maxInt - margin
	for _, size := range []int{codeSize, rdataSize, dataSize, align, nobits.Size} {
		if size < 0 || size > remaining {
			return LinuxX64LayoutInfo{}, fmt.Errorf("retained native ELF: layout exceeds host integer range")
		}
		remaining -= size
	}
	layout := LinuxX64LayoutV8(codeSize, rdataSize, dataSize, true)
	protectedEnd := layout.LifecyclePlanOffset + LifecyclePlanPageBytesV1
	// Keep every later BaseVaddr+offset addition inside both host int and
	// the lower canonical x64 address range. This is a layout bound only.
	const maximumVirtualAddress = uint64(1<<47) - 1
	maximumOffset := uint64(maxInt) - uint64(LinuxX64BaseVaddr)
	if canonicalOffset := maximumVirtualAddress - uint64(
		LinuxX64BaseVaddr,
	); canonicalOffset < maximumOffset {
		maximumOffset = canonicalOffset
	}
	if protectedEnd < 0 || uint64(protectedEnd) > maximumOffset {
		return LinuxX64LayoutInfo{}, fmt.Errorf(
			"retained native ELF: protected extent exceeds address range",
		)
	}
	if layout.CodeOffset != 64+3*56 || layout.RDataOffset%4096 != 0 ||
		layout.DataOffset%4096 != 0 || layout.LifecycleControlOffset%4096 != 0 ||
		layout.LifecycleEvidenceOffset != layout.LifecycleControlOffset+LifecycleControlPageBytesV1 ||
		layout.LifecyclePlanOffset != layout.LifecycleEvidenceOffset+LifecycleEvidencePageBytesV1 ||
		layout.FileSize != layout.LifecycleControlOffset ||
		protectedEnd-layout.DataOffset != layout.DataMemorySize {
		return LinuxX64LayoutInfo{}, fmt.Errorf(
			"retained native ELF: protected lifecycle geometry changed",
		)
	}
	if nobits.Size != 0 {
		ordinaryBase := (protectedEnd + align - 1) &^ (align - 1)
		end := ordinaryBase + nobits.Size
		if ordinaryBase < protectedEnd || ordinaryBase%align != 0 ||
			end <= ordinaryBase || end < layout.DataOffset ||
			uint64(end) > maximumOffset {
			return LinuxX64LayoutInfo{}, fmt.Errorf(
				"retained native ELF: ordinary NOBITS overflows or aliases protected pages",
			)
		}
		layout.BSSOffset = ordinaryBase
		layout.DataMemorySize = end - layout.DataOffset
	}
	return layout, nil
}

// RenderActorRetainedNativeCandidateV3 is an unselected in-memory renderer.
// It does not write a file, execute an image, authenticate caller objects, or
// grant admission. The actual-entry adapter calls it only after its full
// source, placement and final-Code audit. The selected writer is unchanged.
func RenderActorRetainedNativeCandidateV3(img *Image) ([]byte, error) {
	if img == nil || !img.LifecycleV1 || img.Lifecycle == nil ||
		img.ActorTaskNOBITSV2 != nil || len(img.DynamicImports) != 0 ||
		len(img.DynamicCallRelocs) != 0 || img.EntryOffset != 0 {
		return nil, fmt.Errorf("retained native ELF: exact static lifecycle candidate is absent")
	}
	layout, err := LinuxX64ActorRetainedNativeCandidateLayoutV3(
		len(img.Code), len(img.RData), len(img.Data),
		NOBITSRequest{Size: img.BSSSize, Align: img.BSSAlign},
	)
	if err != nil {
		return nil, err
	}
	if err := validateLifecycleMetadataV1(img); err != nil {
		return nil, err
	}
	// The old renderer cannot place ordinary BSS in a lifecycle image. Render
	// its exact component first; change only the RW segment's memory extent.
	component := *img
	component.BSSSize, component.BSSAlign = 0, 0
	raw, err := renderELF64LinuxX64StaticV3(&component)
	if err != nil {
		return nil, err
	}
	base := LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), true)
	const rwHeader = 64 + 2*56
	if len(raw) < rwHeader+56 ||
		binary.LittleEndian.Uint32(raw[rwHeader:rwHeader+4]) != 1 ||
		binary.LittleEndian.Uint32(raw[rwHeader+4:rwHeader+8]) != 6 ||
		binary.LittleEndian.Uint64(raw[rwHeader+8:rwHeader+16]) != uint64(base.DataOffset) ||
		binary.LittleEndian.Uint64(raw[rwHeader+32:rwHeader+40]) != uint64(base.DataFileSize) ||
		binary.LittleEndian.Uint64(raw[rwHeader+40:rwHeader+48]) != uint64(base.DataMemorySize) ||
		binary.LittleEndian.Uint64(raw[rwHeader+48:rwHeader+56]) != 4096 {
		return nil, fmt.Errorf("retained native ELF: canonical RW segment differs")
	}
	wire := bytes.Clone(raw)
	binary.LittleEndian.PutUint64(wire[rwHeader+40:rwHeader+48], uint64(layout.DataMemorySize))
	if err := validateActorRetainedNativeWireV3(wire, img, layout); err != nil {
		return nil, err
	}
	for at := range raw {
		if at >= rwHeader+40 && at < rwHeader+48 {
			continue
		}
		if wire[at] != raw[at] {
			return nil, fmt.Errorf("retained native ELF: unrelated canonical byte changed")
		}
	}
	return wire, nil
}

func validateActorRetainedNativeWireV3(wire []byte, img *Image, layout LinuxX64LayoutInfo) error {
	if len(wire) < layout.FileSize || len(wire) < 64+3*56 ||
		!bytes.Equal(wire[:4], []byte{0x7f, 'E', 'L', 'F'}) ||
		binary.LittleEndian.Uint64(wire[24:32]) != uint64(LinuxX64BaseVaddr+layout.CodeOffset) ||
		binary.LittleEndian.Uint64(wire[32:40]) != 64 ||
		binary.LittleEndian.Uint16(wire[54:56]) != 56 || binary.LittleEndian.Uint16(wire[56:58]) != 3 {
		return fmt.Errorf("retained native ELF: canonical header differs")
	}
	for index, segment := range []struct {
		flags                 uint32
		offset, files, memory int
	}{
		{5, 0, layout.RDataOffset, layout.RDataOffset},
		{4, layout.RDataOffset, len(img.RData), len(img.RData)},
		{6, layout.DataOffset, layout.DataFileSize, layout.DataMemorySize},
	} {
		at := 64 + index*56
		if binary.LittleEndian.Uint32(wire[at:at+4]) != 1 ||
			binary.LittleEndian.Uint32(wire[at+4:at+8]) != segment.flags ||
			binary.LittleEndian.Uint64(wire[at+8:at+16]) != uint64(segment.offset) ||
			binary.LittleEndian.Uint64(wire[at+16:at+24]) != uint64(LinuxX64BaseVaddr+segment.offset) ||
			binary.LittleEndian.Uint64(wire[at+24:at+32]) != uint64(LinuxX64BaseVaddr+segment.offset) ||
			binary.LittleEndian.Uint64(wire[at+32:at+40]) != uint64(segment.files) ||
			binary.LittleEndian.Uint64(wire[at+40:at+48]) != uint64(segment.memory) ||
			binary.LittleEndian.Uint64(wire[at+48:at+56]) != 4096 || segment.memory < segment.files {
			return fmt.Errorf("retained native ELF: segment %d permissions or extent differs", index)
		}
	}
	if layout.RDataOffset+len(img.RData) > layout.DataOffset ||
		layout.DataOffset+len(img.Data) > layout.LifecycleControlOffset ||
		layout.BSSOffset != 0 && layout.BSSOffset < layout.LifecyclePlanOffset+LifecyclePlanPageBytesV1 {
		return fmt.Errorf("retained native ELF: loaded sections alias")
	}
	for _, section := range []struct {
		at   int
		data []byte
	}{
		{layout.CodeOffset, img.Code}, {layout.RDataOffset, img.RData}, {layout.DataOffset, img.Data},
	} {
		if section.at < 0 || section.at > len(wire)-len(section.data) ||
			!bytes.Equal(wire[section.at:section.at+len(section.data)], section.data) {
			return fmt.Errorf("retained native ELF: serialized section differs")
		}
	}
	// p_filesz stops before protected NOBITS. All protected pages, alignment
	// gaps, ordinary owner spans and their full rounded tails are zero-filled
	// by the ELF load rule; no file-backed byte overlaps that virgin region.
	if layout.DataOffset+layout.DataFileSize != layout.LifecycleControlOffset ||
		layout.DataOffset+layout.DataMemorySize < layout.LifecyclePlanOffset+LifecyclePlanPageBytesV1 {
		return fmt.Errorf("retained native ELF: zero-fill extent differs")
	}
	return nil
}
