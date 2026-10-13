package trustedunits_test

import (
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

func TestActorRuntimeEntryBridgeV2ClosedConstructor(t *testing.T) {
	object, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := trustedunits.ValidateActorRuntimeEntryBridgeObjectV2(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 128 || object.BSSBytes != 0 ||
		len(object.Symbols) != 2 || len(object.Relocs) != 2 ||
		object.Relocs[0].Kind != tobj.RelocDataDisp32 ||
		object.Relocs[1].Kind != tobj.RelocCallRel32 ||
		object.Relocs[1].Name != trustedunits.ActorRuntimeRootBootstrapSymbolV2 ||
		object.Symbols[0].Name != trustedunits.ActorRuntimeEntryBridgeSymbolV2 ||
		object.Symbols[1].Name != trustedunits.ActorRuntimeEntrySourceSymbolV2 {
		t.Fatal("Actor entry bridge does not have the closed Code/Data inventory")
	}
	t.Logf("closed bridge code=%d data=%d", len(object.Code), len(object.Data))
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"code", func(o *tobj.Object) { o.Code[0] ^= 1 }},
		{"source-data", func(o *tobj.Object) { o.Data[8] = 1 }},
		{"stage-edge", func(o *tobj.Object) { o.Relocs[1].Name = "other" }},
		{"source-symbol", func(o *tobj.Object) { o.Symbols[1].Name = "other" }},
		{"profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *object
			changed.Code = append([]byte(nil), object.Code...)
			changed.Data = append([]byte(nil), object.Data...)
			changed.Symbols = append([]tobj.Symbol(nil), object.Symbols...)
			changed.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			mutation.edit(&changed)
			if trustedunits.ValidateActorRuntimeEntryBridgeObjectV2(&changed) == nil {
				t.Fatal("substituted Actor entry bridge was accepted")
			}
		})
	}
}
