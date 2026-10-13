package memrt

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandConsumerV2CannotBypassPrivateRootTrust(t *testing.T) {
	consumer, err := BuildLinuxX64IslandConsumerObject()
	if err != nil {
		t.Fatal(err)
	}
	backing, err := BuildLinuxX64IslandBackingObject()
	if err != nil {
		t.Fatal(err)
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	main := memoryRuntimeMainObjectForTest([]byte{0x31, 0xc0, 0xc3}, nil)
	prepareMemoryRuntimeObjectsV8ForTest(t, main, full, consumer, backing)
	_, err = linker.LinkLinuxX64([]*tobj.Object{main, full, consumer, backing}, "main")
	if err == nil || !strings.Contains(err.Error(), "private memrt root relocation") {
		t.Fatalf("unactivated consumer must fail private-root trust, got %v", err)
	}
}

func TestIslandConsumerV2ClosedDeterministicObject(t *testing.T) {
	first, err := BuildLinuxX64IslandConsumerObject()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildLinuxX64IslandConsumerObject()
	if err != nil {
		t.Fatal(err)
	}
	left, err := tobj.MarshalObject(first)
	if err != nil {
		t.Fatal(err)
	}
	right, err := tobj.MarshalObject(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(left, right) {
		t.Fatal("consumer construction is not deterministic")
	}
	if len(first.Symbols) != 6 || len(first.Relocs) != 15 || len(first.RequirementProfile.Rows) != 18 {
		t.Fatal("consumer entry, relocation or requirement closure changed")
	}
	if err := ValidateIslandBackingObject(first); err == nil {
		t.Fatal("consumer substituted for the backing provider")
	}
	if err := ValidateMaintenanceObject(first); err == nil {
		t.Fatal("consumer substituted for the Kernel companion")
	}
	if _, err := ValidateProviderObject(first); err == nil {
		t.Fatal("consumer substituted for the Memory provider")
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	public, err := memoryRuntimeProviderSymbols(full)
	if err != nil || len(public) != 18 {
		t.Fatalf("full provider changed: symbols=%d, error=%v", len(public), err)
	}
	for _, symbol := range full.Symbols {
		for _, private := range first.Symbols {
			if symbol.Name == private.Name {
				t.Fatal("private consumer entry leaked into the full provider")
			}
		}
	}
}

func TestIslandConsumerV2RejectsSubstitution(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"target", func(o *tobj.Object) { o.Target = "linux-x32" }},
		{"module", func(o *tobj.Object) { o.Module = runtimeabi.MemoryRuntimeIslandBackingModuleV1 }},
		{"partial", func(o *tobj.Object) { o.Symbols = o.Symbols[:4] }},
		{"reordered", func(o *tobj.Object) { o.Symbols[0], o.Symbols[1] = o.Symbols[1], o.Symbols[0] }},
		{"parameters", func(o *tobj.Object) { o.Symbols[0].ParamSlots = 1 }},
		{"returns", func(o *tobj.Object) { o.Symbols[4].ReturnSlots = 1 }},
		{"section", func(o *tobj.Object) { o.Symbols[0].Section = tobj.SymbolSectionDataV1 }},
		{"symbol-digest", func(o *tobj.Object) { o.Symbols[0].ContractDigest[0] ^= 1 }},
		{"missing-digest", func(o *tobj.Object) { o.Symbols[1].HasContractDigest = false }},
		{"physical-digest", func(o *tobj.Object) { o.Symbols[0].CallABIDigest[0] ^= 1 }},
		{"missing-physical", func(o *tobj.Object) { o.Symbols[1].HasCallABIDigest = false }},
		{"bad-offset", func(o *tobj.Object) { o.Symbols[4].Offset = uint32(len(o.Code)) }},
		{"shared-offset", func(o *tobj.Object) { o.Symbols[4].Offset = o.Symbols[3].Offset }},
		{"missing-profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
		{"profile-target", func(o *tobj.Object) { o.RequirementProfile.Target = "macos-x64" }},
		{"extra-requirement", func(o *tobj.Object) {
			o.RequirementProfile.Requirements |= tobj.ObjectRequirementKernelMemrtV1
		}},
		{"missing-row", func(o *tobj.Object) {
			o.RequirementProfile.Rows = o.RequirementProfile.Rows[:17]
		}},
		{"row-digest", func(o *tobj.Object) { o.RequirementProfile.Rows[0].Digest[0] ^= 1 }},
		{"missing-relocation", func(o *tobj.Object) { o.Relocs = o.Relocs[:12] }},
		{"root-name", func(o *tobj.Object) { o.Relocs[0].Name = "ordinary-root" }},
		{"root-addend", func(o *tobj.Object) { o.Relocs[0].Addend = 8 }},
		{"root-kind", func(o *tobj.Object) { o.Relocs[0].Kind = tobj.RelocFuncAddrDisp32 }},
		{"root-bounds", func(o *tobj.Object) { o.Relocs[0].At = ^uint32(0) }},
		{"root-owner", func(o *tobj.Object) { o.Relocs[4].At = o.Relocs[0].At }},
		{"root-opcode", func(o *tobj.Object) { o.Code[o.Relocs[0].At-1] ^= 1 }},
		{"root-alignment", func(o *tobj.Object) { o.Code[o.Relocs[0].At+8] ^= 1 }},
		{"call-target", func(o *tobj.Object) { o.Relocs[1].Name = runtimeabi.MemoryRuntimeTrimV2Symbol }},
		{"call-kind", func(o *tobj.Object) { o.Relocs[1].Kind = tobj.RelocImportCallRel32 }},
		{"call-order", func(o *tobj.Object) { o.Relocs[1], o.Relocs[2] = o.Relocs[2], o.Relocs[1] }},
		{"call-addend", func(o *tobj.Object) { o.Relocs[1].Addend = 1 }},
		{"call-opcode", func(o *tobj.Object) { o.Code[o.Relocs[1].At-1] = 0xe9 }},
		{"call-displacement", func(o *tobj.Object) { o.Code[o.Relocs[1].At] = 1 }},
		{"call-overlap", func(o *tobj.Object) { o.Relocs[1].At = o.Relocs[0].At + 4 }},
		{"data", func(o *tobj.Object) { o.Data = []byte{0} }},
		{"rdata", func(o *tobj.Object) { o.RData = []byte{0} }},
		{"bss", func(o *tobj.Object) { o.BSSBytes = 4096 }},
		{"rdata-alignment", func(o *tobj.Object) { o.RDataAlign = 4096 }},
		{"bss-alignment", func(o *tobj.Object) { o.BSSAlign = 4096 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildLinuxX64IslandConsumerObject()
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if err := ValidateIslandConsumerObject(object); err == nil {
				t.Fatal("altered consumer accepted")
			}
		})
	}
}
