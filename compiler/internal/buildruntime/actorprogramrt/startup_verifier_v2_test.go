package actorprogramrt

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
)

func TestBuildStartupVerifierV2Deterministic(t *testing.T) {
	first, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Code, second.Code) ||
		first.RootRel32 != second.RootRel32 || first.TicketRel32 != second.TicketRel32 ||
		first.LocatorRel32 != second.LocatorRel32 || first.ProfileRel32 != second.ProfileRel32 ||
		first.DescriptorRel32 != second.DescriptorRel32 || first.FatalRel32 != second.FatalRel32 {
		t.Fatal("startup verifier Code is not deterministic")
	}
}

func TestBuildStartupVerifierV2Shape(t *testing.T) {
	verifier, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	if len(verifier.Code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		t.Fatalf("startup verifier owned Code exceeds provider bound: %d", len(verifier.Code))
	}
	if verifier.Code[0] != 0x55 || verifier.Code[1] != 0xfc {
		t.Fatalf("startup verifier prologue is not push rbp; cld: %x", verifier.Code[:2])
	}
	for _, field := range []struct {
		name   string
		offset uint32
		opcode []byte
	}{
		{"root", verifier.RootRel32, []byte{0x48, 0x8d, 0x3d}},
		{"ticket", verifier.TicketRel32, []byte{0x48, 0x8d, 0x35}},
		{"locator", verifier.LocatorRel32, []byte{0x48, 0x8d, 0x15}},
		{"profile", verifier.ProfileRel32, []byte{0x48, 0x8d, 0x0d}},
		{"descriptor", verifier.DescriptorRel32, []byte{0x4c, 0x8d, 0x05}},
	} {
		if field.offset < 3 || int(field.offset)+4 > len(verifier.Code) {
			t.Fatalf("%s capability field offset %d is out of range", field.name, field.offset)
		}
		if !bytes.Equal(verifier.Code[field.offset-3:field.offset], field.opcode) {
			t.Fatalf("%s capability lacks its LEA opcode: %x",
				field.name, verifier.Code[field.offset-3:field.offset])
		}
		if value := binary.LittleEndian.Uint32(verifier.Code[field.offset:]); value != 0 {
			t.Fatalf("%s capability displacement is not an unresolved field: %x", field.name, value)
		}
	}
	if field := verifier.FatalRel32; field < 1 || int(field)+4 > len(verifier.Code) ||
		verifier.Code[field-1] != 0xe9 {
		t.Fatalf("fatal edge is not a direct jmp field at %d", verifier.FatalRel32)
	}
	if binary.LittleEndian.Uint32(verifier.Code[verifier.FatalRel32:]) != 0 {
		t.Fatal("fatal displacement is not an unresolved field")
	}
	offsets := []uint32{verifier.RootRel32, verifier.TicketRel32, verifier.LocatorRel32,
		verifier.ProfileRel32, verifier.DescriptorRel32, verifier.FatalRel32}
	for i := range offsets {
		for j := i + 1; j < len(offsets); j++ {
			if offsets[i] == offsets[j] {
				t.Fatalf("duplicate field offset %d", offsets[i])
			}
		}
	}
}
