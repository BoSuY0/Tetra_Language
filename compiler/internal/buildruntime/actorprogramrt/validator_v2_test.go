package actorprogramrt

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
)

func TestValidatorV2Constructor(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		body, err := BuildValidatorV2(kind)
		if err != nil {
			t.Fatal(err)
		}
		again, err := BuildValidatorV2(kind)
		if err != nil || !bytes.Equal(body.Code, again.Code) ||
			body.LocatorRel32 != again.LocatorRel32 || body.QueryRel32 != again.QueryRel32 ||
			body.FatalRel32 != again.FatalRel32 {
			t.Fatalf("validator is not deterministic: %v", err)
		}
		if len(body.Code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
			t.Fatal("validator exceeds the exact owned provider slice bound")
		}
		for _, site := range []struct {
			offset uint32
			opcode []byte
		}{
			{body.LocatorRel32, []byte{0x48, 0x8d, 0x3d}},
			{body.QueryRel32, []byte{0xe8}}, {body.FatalRel32, []byte{0xe9}},
		} {
			at := int(site.offset)
			if at < len(site.opcode) || at+4 > len(body.Code) ||
				!bytes.Equal(body.Code[at-len(site.opcode):at], site.opcode) ||
				binary.LittleEndian.Uint32(body.Code[at:at+4]) != 0 {
				t.Fatalf("invalid unresolved constructor field: %#v", site)
			}
		}
		if body.LocatorRel32 >= body.QueryRel32 || body.QueryRel32 >= body.FatalRel32 {
			t.Fatal("external edges are not in the required proof/query/failure order")
		}
		body.Code[0] ^= 1
		if bytes.Equal(body.Code, again.Code) {
			t.Fatal("constructor results share mutable code storage")
		}
	}
	for _, kind := range []actorprogram.EntryKindV1{0, 3} {
		if body, err := BuildValidatorV2(kind); err == nil || body.Code != nil {
			t.Fatalf("validator accepted unknown kind %d", kind)
		}
	}
}
