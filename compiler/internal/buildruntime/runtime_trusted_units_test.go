package buildruntime

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestRuntimeObjectManifestV1TrustedUnitProducersAreDeterministicAndClosed(t *testing.T) {
	first, err := BuildRuntimeTrustedUnitsV1()
	if err != nil {
		t.Fatalf("first producer run: %v", err)
	}
	second, err := BuildRuntimeTrustedUnitsV1()
	if err != nil {
		t.Fatalf("second producer run: %v", err)
	}
	if len(first) != 4 || len(second) != 4 {
		t.Fatalf("unit count = %d/%d, want 4/4", len(first), len(second))
	}
	for index := range first {
		firstWire, err := tobj.MarshalObject(first[index].Object)
		if err != nil {
			t.Fatalf("first wire %d: %v", index, err)
		}
		secondWire, err := tobj.MarshalObject(second[index].Object)
		if err != nil {
			t.Fatalf("second wire %d: %v", index, err)
		}
		if !bytes.Equal(firstWire, secondWire) {
			t.Fatalf("unit %d is not byte deterministic", index)
		}
		if len(first[index].ClosedTargets) != 0 || len(first[index].Object.Relocs) != 0 {
			t.Fatalf("unit %d has an open ordinary target surface", index)
		}
		if len(first[index].Sites) == 0 {
			t.Fatalf("unit %d has no privileged site", index)
		}
		for siteIndex, site := range first[index].Sites {
			if site.SiteOrdinal != uint32(siteIndex) || site.PatchWidth != 4 {
				t.Fatalf("unit %d site %d = %#v", index, siteIndex, site)
			}
		}
	}
	if first[3].EvidenceStopSyscallOffset == 0 {
		t.Fatal("kernel-combined coordinator lacks the pinned stop syscall")
	}
	offset := first[3].EvidenceStopSyscallOffset
	if !bytes.Equal(first[3].Object.Code[offset:offset+2], []byte{0x0f, 0x05}) {
		t.Fatalf("pinned stop bytes = %x", first[3].Object.Code[offset:offset+2])
	}
}
