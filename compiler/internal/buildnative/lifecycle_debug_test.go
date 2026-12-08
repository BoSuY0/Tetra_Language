package buildnative

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestDebugTextMatchesOnlyOnePlacement(t *testing.T) {
	obj := &tobj.Object{
		Code:   []byte{0x45, 0xe8, 0, 0, 0, 0, 0x90, 0xc3},
		Relocs: []tobj.Reloc{{Kind: tobj.RelocCallRel32, At: 2}},
	}
	placed := []byte{0x45, 0xe8, 1, 2, 3, 4, 0x90, 0xc3}
	text := append([]byte{0x90, 0x90}, placed...)
	if got := linkedDebugObjectOffset(text, obj); got != 2 {
		t.Fatalf("resolved offset = %d, want 2", got)
	}
	for name, candidate := range map[string][]byte{
		"ambiguous": append(bytes.Clone(text), placed...),
		"different": append([]byte{0x66}, placed[1:]...),
	} {
		if got := linkedDebugObjectOffset(candidate, obj); got != -1 {
			t.Errorf("%s: resolved offset = %d, want no match", name, got)
		}
	}
}
