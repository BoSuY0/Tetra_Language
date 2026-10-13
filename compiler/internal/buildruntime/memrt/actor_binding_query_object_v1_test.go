package memrt

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorBindingQueryObjectV1(t *testing.T) {
	first, err := BuildLinuxX64ActorBindingQueryObject()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildLinuxX64ActorBindingQueryObject()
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
	if !bytes.Equal(left, right) || ValidateActorBindingQueryObject(first) != nil {
		t.Fatal("query object is not deterministic and exact")
	}
	if len(first.Symbols) != 1 || len(first.Relocs) != 1 {
		t.Fatal("query must have one entry, one root relocation and no calls")
	}
	if _, err := ValidateProviderObject(first); err == nil {
		t.Fatal("query substituted for the Memory full provider")
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	public, err := memoryRuntimeProviderSymbols(full)
	if err != nil || len(public) != 18 {
		t.Fatalf("Memory provider shape changed: entries=%d, error=%v", len(public), err)
	}
	for _, symbol := range full.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1 {
			t.Fatal("private query added to the frozen full provider")
		}
	}
	main := memoryRuntimeMainObjectForTest([]byte{0x31, 0xc0, 0xc3}, nil)
	prepareMemoryRuntimeObjectsV8ForTest(t, main, full, first)
	_, err = linker.LinkLinuxX64([]*tobj.Object{main, full, first}, "main")
	if err == nil || !strings.Contains(err.Error(), "private memrt root relocation") {
		t.Fatalf("query obtained private-root authority without successor closure: %v", err)
	}
}

func TestActorBindingQueryObjectRejectsV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"target", func(o *tobj.Object) { o.Target = "linux-x32" }},
		{"module", func(o *tobj.Object) { o.Module += ".other" }},
		{"name", func(o *tobj.Object) { o.Symbols[0].Name += ".other" }},
		{"parameters", func(o *tobj.Object) { o.Symbols[0].ParamSlots-- }},
		{"returns", func(o *tobj.Object) { o.Symbols[0].ReturnSlots++ }},
		{"symbol-digest", func(o *tobj.Object) { o.Symbols[0].ContractDigest[0] ^= 1 }},
		{"physical-digest", func(o *tobj.Object) { o.Symbols[0].CallABIDigest[0] ^= 1 }},
		{"signature", func(o *tobj.Object) { o.Symbols[0].HasSignature = false }},
		{"section", func(o *tobj.Object) { o.Symbols[0].Section = tobj.SymbolSectionDataV1 }},
		{"offset", func(o *tobj.Object) { o.Symbols[0].Offset = 1 }},
		{"extra-symbol", func(o *tobj.Object) { o.Symbols = append(o.Symbols, o.Symbols[0]) }},
		{"code-byte", func(o *tobj.Object) { o.Code[len(o.Code)-1] ^= 1 }},
		{"code-tail", func(o *tobj.Object) { o.Code = append(o.Code, 0xc3) }},
		{"root-name", func(o *tobj.Object) { o.Relocs[0].Name = "ordinary-root" }},
		{"root-kind", func(o *tobj.Object) { o.Relocs[0].Kind = tobj.RelocFuncAddrDisp32 }},
		{"root-offset", func(o *tobj.Object) { o.Relocs[0].At++ }},
		{"root-addend", func(o *tobj.Object) { o.Relocs[0].Addend = 8 }},
		{"extra-edge", func(o *tobj.Object) { o.Relocs = append(o.Relocs, o.Relocs[0]) }},
		{"data", func(o *tobj.Object) { o.Data = []byte{0} }},
		{"rdata", func(o *tobj.Object) { o.RData = []byte{0} }},
		{"bss", func(o *tobj.Object) { o.BSSBytes = 4096 }},
		{"profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
		{"requirement", func(o *tobj.Object) {
			o.RequirementProfile.Requirements = 0
		}},
		{"dependency", func(o *tobj.Object) { o.RequirementProfile.Rows[0].Digest[0] ^= 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildLinuxX64ActorBindingQueryObject()
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if ValidateActorBindingQueryObject(object) == nil {
				t.Fatal("modified query accepted")
			}
		})
	}
	if ValidateActorBindingQueryObject(nil) == nil {
		t.Fatal("nil query accepted")
	}
}
