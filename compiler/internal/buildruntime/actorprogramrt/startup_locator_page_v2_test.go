package actorprogramrt

import (
	"bytes"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestStartupLocatorPageV2ClosedNOBITSSource(t *testing.T) {
	object, err := BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64StartupLocatorPageObjectV2(object); err != nil {
		t.Fatal(err)
	}
	if object.Module != StartupLocatorPageModuleV2 ||
		object.BSSBytes != 4096 || object.BSSAlign != 4096 ||
		len(object.Code) != 0 || len(object.RData) != 0 ||
		len(object.Data) != 0 || len(object.Symbols) != 0 ||
		len(object.Relocs) != 0 {
		t.Fatal("locator source has substituted storage or a serial capability")
	}
	wantProfile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if object.RequirementProfile == nil ||
		!reflect.DeepEqual(*object.RequirementProfile, wantProfile) {
		t.Fatal("locator source requirement profile changed")
	}
	first, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	second, err := tobj.MarshalObject(again)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("locator source wire is not deterministic: %v", err)
	}
}

func TestStartupLocatorPageV2RejectsSubstitutedSource(t *testing.T) {
	if ValidateLinuxX64StartupLocatorPageObjectV2(nil) == nil {
		t.Fatal("missing locator source was accepted")
	}
	for _, test := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"module", func(o *tobj.Object) { o.Module = "other" }},
		{"compiler", func(o *tobj.Object) { o.CompilerVersion = "other" }},
		{"extent", func(o *tobj.Object) { o.BSSBytes = 8192 }},
		{"short_extent", func(o *tobj.Object) { o.BSSBytes = 4095 }},
		{"alignment", func(o *tobj.Object) { o.BSSAlign = 64 }},
		{"code", func(o *tobj.Object) { o.Code = []byte{0xc3} }},
		{"rdata", func(o *tobj.Object) { o.RData = []byte{1} }},
		{"data", func(o *tobj.Object) { o.Data = []byte{1} }},
		{"symbol", func(o *tobj.Object) {
			o.Code = []byte{0xc3}
			o.Symbols = []tobj.Symbol{{Name: "extra", Section: tobj.SymbolSectionCodeV1}}
		}},
		{"relocation", func(o *tobj.Object) {
			o.Code = []byte{0x48, 0x8d, 0x15, 0, 0, 0, 0}
			o.Relocs = []tobj.Reloc{{Kind: tobj.RelocBSSDisp32, At: 3}}
		}},
		{"profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildLinuxX64StartupLocatorPageObjectV2()
			if err != nil {
				t.Fatal(err)
			}
			test.edit(object)
			if ValidateLinuxX64StartupLocatorPageObjectV2(object) == nil {
				t.Fatal("substituted locator source was accepted")
			}
		})
	}
}
