package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandBackingV1ObjectCannotBypassPrivateRootTrust(t *testing.T) {
	backing, err := BuildLinuxX64IslandBackingObject()
	if err != nil {
		t.Fatal(err)
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	main := memoryRuntimeMainObjectForTest([]byte{0x31, 0xc0, 0xc3}, nil)
	prepareMemoryRuntimeObjectsV8ForTest(t, main, full, backing)
	_, err = linker.LinkLinuxX64([]*tobj.Object{main, full, backing}, "main")
	if err == nil || !strings.Contains(err.Error(), "private memrt root relocation") {
		t.Fatalf("unactivated companion must fail its exact private-root trust boundary, got %v", err)
	}
}

func TestIslandBackingV1ObjectHasClosedCompanionShape(t *testing.T) {
	object, err := BuildLinuxX64IslandBackingObject()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateIslandBackingObject(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Symbols) != 2 || len(object.RequirementProfile.Rows) != 18 ||
		object.Symbols[0].ParamSlots != 9 || object.Symbols[1].ParamSlots != 8 {
		t.Fatal("the closed companion shape changed")
	}
	if err := ValidateMaintenanceObject(object); err == nil {
		t.Fatal("Island backing substituted for the Kernel companion")
	}
	if _, err := ValidateProviderObject(object); err == nil {
		t.Fatal("Island backing substituted for the full Memory provider")
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	public, err := memoryRuntimeProviderSymbols(full)
	if err != nil {
		t.Fatal(err)
	}
	if len(public) != 18 {
		t.Fatalf("full provider changed to %d public symbols", len(public))
	}
	for _, symbol := range full.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol ||
			symbol.Name == runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol {
			t.Fatal("backing symbol leaked into the full Memory provider")
		}
	}
}

func TestIslandBackingV1ObjectRejectsSubstitution(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"target", func(o *tobj.Object) { o.Target = "linux-x32" }},
		{"module", func(o *tobj.Object) { o.Module = runtimeabi.MemoryRuntimeMaintenanceModuleV1 }},
		{"partial", func(o *tobj.Object) { o.Symbols = o.Symbols[:1] }},
		{"reordered", func(o *tobj.Object) { o.Symbols[0], o.Symbols[1] = o.Symbols[1], o.Symbols[0] }},
		{"parameters", func(o *tobj.Object) { o.Symbols[0].ParamSlots = 8 }},
		{"returns", func(o *tobj.Object) { o.Symbols[1].ReturnSlots = 2 }},
		{"symbol-digest", func(o *tobj.Object) { o.Symbols[0].ContractDigest[0] ^= 1 }},
		{"missing-digest", func(o *tobj.Object) { o.Symbols[1].HasContractDigest = false }},
		{"bad-offset", func(o *tobj.Object) { o.Symbols[1].Offset = uint32(len(o.Code)) }},
		{"missing-profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
		{"profile-target", func(o *tobj.Object) { o.RequirementProfile.Target = "macos-x64" }},
		{"extra-requirement", func(o *tobj.Object) {
			o.RequirementProfile.Requirements |= tobj.ObjectRequirementKernelMemrtV1
		}},
		{"missing-row", func(o *tobj.Object) {
			o.RequirementProfile.Rows = o.RequirementProfile.Rows[:17]
		}},
		{"row-digest", func(o *tobj.Object) { o.RequirementProfile.Rows[0].Digest[0] ^= 1 }},
		{"missing-root", func(o *tobj.Object) { o.Relocs = o.Relocs[:1] }},
		{"root-name", func(o *tobj.Object) { o.Relocs[0].Name = "ordinary-root" }},
		{"root-addend", func(o *tobj.Object) { o.Relocs[0].Addend = 8 }},
		{"root-kind", func(o *tobj.Object) { o.Relocs[0].Kind = tobj.RelocFuncAddrDisp32 }},
		{"root-bounds", func(o *tobj.Object) { o.Relocs[0].At = ^uint32(0) }},
		{"root-owner", func(o *tobj.Object) { o.Relocs[1].At = o.Relocs[0].At }},
		{"root-opcode", func(o *tobj.Object) { o.Code[o.Relocs[0].At-1] ^= 1 }},
		{"root-alignment", func(o *tobj.Object) { o.Code[o.Relocs[0].At+8] ^= 1 }},
		{"data", func(o *tobj.Object) { o.Data = []byte{0} }},
		{"bss", func(o *tobj.Object) { o.BSSBytes = 4096 }},
		{"bss-alignment", func(o *tobj.Object) { o.BSSAlign = 4096 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildLinuxX64IslandBackingObject()
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if err := ValidateIslandBackingObject(object); err == nil {
				t.Fatal("altered backing provider accepted")
			}
		})
	}
}
