package asyncauthorityabi

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

// The package B v2 interface receipt pins these exact closed bytes. Moving
// the construction into this leaf package must not change one byte.
func TestTaskTerminalJoinV3LeafKeepsReceiptBytes(t *testing.T) {
	object, err := BuildTaskTerminalJoinObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	wireSum := sha256.Sum256(wire)
	codeSum := sha256.Sum256(object.Code)
	for _, check := range []struct {
		name, got, want string
		gotLen, wantLen int
	}{
		{"object", hex.EncodeToString(wireSum[:]),
			"59e81048acd7b3f9eae9ab1289939d00a0a0eec098c559eb78934dfc016235c6",
			len(wire), 7_364},
		{"code", hex.EncodeToString(codeSum[:]),
			"9028f9a70ba655d56c228b52e958781e284a9992b710345e0ecaeeb511a13daf",
			len(object.Code), 2_208},
	} {
		if check.got != check.want || check.gotLen != check.wantLen {
			t.Fatalf("%s = %s (%d bytes), want %s (%d bytes)",
				check.name, check.got, check.gotLen, check.want, check.wantLen)
		}
	}
	if err := ValidateTaskTerminalJoinObjectV3(object); err != nil {
		t.Fatal(err)
	}
	object.Code[0] ^= 1
	if err := ValidateTaskTerminalJoinObjectV3(object); err == nil {
		t.Fatal("changed join code was accepted")
	}
	if err := ValidateTaskTerminalJoinObjectV3(nil); err == nil {
		t.Fatal("absent join object was accepted")
	}
}
