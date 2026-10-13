//go:build linux && amd64

package trustedunits_test

import (
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorRuntimeRootBootstrapV2ClosedConstructor(t *testing.T) {
	object, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := trustedunits.ValidateActorRuntimeRootBootstrapObjectV2(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 8 || object.BSSBytes != 0 || len(object.Relocs) != 5 ||
		object.Relocs[0].Kind != tobj.RelocDataDisp32 ||
		object.Relocs[1].Kind != tobj.RelocCallRel32 ||
		object.Relocs[1].Name != runtimeabi.MemoryRuntimeDomainOpenV2Symbol ||
		object.Relocs[2].Kind != tobj.RelocCallRel32 ||
		object.Relocs[2].Name != trustedunits.ActorTaskOwnerBootstrapSymbolV2 ||
		object.Relocs[3].Kind != tobj.RelocDataDisp32 ||
		object.Relocs[4].Kind != tobj.RelocCallRel32 ||
		object.Relocs[4].Name != runtimeabi.MemoryRuntimeDomainCloseV2Symbol {
		t.Fatal("Actor Runtime stage has an unexpected data or call inventory")
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"code", func(o *tobj.Object) { o.Code[0] ^= 1 }},
		{"guard", func(o *tobj.Object) { o.Data[0] = 1 }},
		{"open-target", func(o *tobj.Object) { o.Relocs[1].Name = "other" }},
		{"actor-target", func(o *tobj.Object) { o.Relocs[2].Name = "other" }},
		{"close-target", func(o *tobj.Object) { o.Relocs[4].Name = "other" }},
		{"profile", func(o *tobj.Object) { o.RequirementProfile = nil }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *object
			changed.Code = append([]byte(nil), object.Code...)
			changed.Data = append([]byte(nil), object.Data...)
			changed.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			mutation.edit(&changed)
			if trustedunits.ValidateActorRuntimeRootBootstrapObjectV2(&changed) == nil {
				t.Fatal("substituted Actor Runtime stage was accepted")
			}
		})
	}
}
