package buildlink

import (
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestOrdinaryCRelocationsDoNotGrantRuntimeLinkAuthority(t *testing.T) {
	for kind, name := range map[tobj.RelocKind]string{
		tobj.RelocCCallRel32: "foreign_function",
		tobj.RelocCGOTDisp32: "foreign_data",
	} {
		obj := &tobj.Object{Relocs: []tobj.Reloc{{Kind: kind, Name: name}}}
		if err := RejectTrustedRuntimeOnlyRelocations(obj, "test"); err != nil {
			t.Fatal(err)
		}
		obj.Relocs[0].Name = "__tetra_private_root"
		if err := RejectTrustedRuntimeOnlyRelocations(obj, "test"); err == nil {
			t.Fatal("ordinary C relocation reached a trusted symbol")
		}
	}
}
