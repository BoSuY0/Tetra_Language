package spirv

import (
	"encoding/binary"
	"slices"
	"testing"

	ir "tetra_language/compiler/ir/renderir"
)

func TestSPIRVVerifierRejectsCorruptStructure(t *testing.T) {
	valid, err := Emit(ir.Kernel{
		Name: "work", Stage: ir.Compute, WorkgroupSize: [3]uint32{1, 1, 1},
		Body: ir.Block{Return: &ir.Return{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func([]byte) []byte{
		"truncated": func(b []byte) []byte { return b[:len(b)-4] },
		"magic":     func(b []byte) []byte { b[0] = 0; return b },
		"bound":     func(b []byte) []byte { binary.LittleEndian.PutUint32(b[12:], 2); return b },
		"count":     func(b []byte) []byte { b[22] = 0; return b },
		"opcode":    func(b []byte) []byte { b[20] = 0; return b },
		"entry id": func(b []byte) []byte {
			for at := 20; at < len(b); {
				if binary.LittleEndian.Uint16(b[at:]) == opEntryPoint {
					binary.LittleEndian.PutUint32(b[at+8:], 0)
					break
				}
				at += 4 * int(binary.LittleEndian.Uint16(b[at+2:]))
			}
			return b
		},
	} {
		t.Run(name, func(t *testing.T) {
			if Verify(change(slices.Clone(valid))) == nil {
				t.Fatal("accepted corrupt module")
			}
		})
	}
}
