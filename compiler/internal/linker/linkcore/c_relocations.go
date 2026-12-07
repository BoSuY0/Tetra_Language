package linkcore

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func applyInternalCRelocation(result *Result, obj *tobj.Object, textBase int, r tobj.Reloc) error {
	if !tobj.ValidCLinkName(r.Name) || r.Addend != 0 {
		return fmt.Errorf("invalid C relocation in module %q", obj.Module)
	}
	target, ok := result.CExports[r.Name]
	importName, allowed := platformImportName(obj.Target, r.Name)
	if !ok && !allowed {
		return fmt.Errorf("unresolved C symbol %q; link a native definition with a system linker",
			r.Name)
	}
	at, err := checkedPatchOffset(textBase, r.At, 4, len(result.Text), "C relocation")
	if err != nil {
		return err
	}
	switch r.Kind {
	case tobj.RelocCCallRel32:
		if r.At < 1 || result.Text[at-1] != 0xe8 {
			return fmt.Errorf("C call relocation for %q does not name a call", r.Name)
		}
	case tobj.RelocCGOTDisp32:
		if r.At < 3 || !bytes.Equal(result.Text[at-3:at], []byte{0x48, 0x8b, 0x05}) {
			return fmt.Errorf("C address relocation for %q does not name a GOT load", r.Name)
		}
		if ok {
			// The internal linker has one local definition and no interposition.
			result.Text[at-2] = 0x8d // Replace MOV with LEA.
		}
	}
	if !ok {
		result.cImports = append(result.cImports, cImportRelocation{
			at: at, name: importName, direct: r.Kind == tobj.RelocCCallRel32,
		})
		return nil
	}
	return x64.PatchRel32(result.Text, at, target)
}
