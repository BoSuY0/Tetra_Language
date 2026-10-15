package memrt

import (
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestSparseMetadataV10cFullObjectDigest(t *testing.T) {
	object, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("full object SHA-256: %x", sha256.Sum256(wire))
	t.Logf("full Code=%d relocations=%d bridge[89:94]=%x",
		len(object.Code), len(object.Relocs), object.Code[89:94])
}
