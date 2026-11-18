package lower

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/testkit/clonecheck"
)

// instrDigestArraysForTest gives instruction lists of the shapes the digest
// tells apart, and lists long enough to leave the digest writer's buffer in
// several pieces.
func instrDigestArraysForTest(t *testing.T) map[string][]ir.IRInstr {
	t.Helper()
	var filled []ir.IRInstr
	// An instruction holds collection layouts that hold layouts of their own
	// kind, so the fill stops a few lists and pointers down.
	clonecheck.FillTo(t, &filled, 5)
	if len(filled) == 0 {
		t.Fatal("no filled instruction")
	}
	mixed := make([]ir.IRInstr, 0, 400)
	for index := 0; index < cap(mixed); index++ {
		instr := filled[index%len(filled)]
		switch index % 4 {
		case 0:
			instr = ir.IRInstr{Kind: ir.IRInstrKind(index), Local: -index}
		case 1:
			instr.Name = `<"module">&\function`
			instr.CollectionOptionalV4 = nil
			instr.IslandResultPlansV2 = nil
		case 2:
			instr.GuardedConsumeTransportV2 = ir.IRGuardedConsumeTransportV2{}
			instr.AsyncSuspendPoint = ir.IRAsyncSuspendPointV1{}
			instr.Str = []byte{}
		}
		mixed = append(mixed, instr)
	}
	arrays := map[string][]ir.IRInstr{
		"no list":            nil,
		"an empty list":      {},
		"filled":             filled,
		"mixed instructions": mixed,
	}
	// Somewhere in this range the buffer is handed over right after the last
	// instruction, and right before it.
	for length := 1; length <= 64; length++ {
		arrays["zero instructions"+string(rune('0'+length/10))+string(rune('0'+length%10))] =
			make([]ir.IRInstr, length)
	}
	return arrays
}

func TestWriteIRInstrDigestArrayWritesWhatTheEncoderWrites(t *testing.T) {
	handedOverInPieces := false
	for name, instrs := range instrDigestArraysForTest(t) {
		raw, err := json.Marshal(instrs)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		handedOverInPieces = handedOverInPieces || len(raw) > 4*irInstrDigestChunkBytes
		want := sha256.Sum256(append([]byte("before"), append(raw, "after"...)...))

		for _, write := range []func(*jsonDigestEncoder, []ir.IRInstr) error{
			writeIRInstrDigestArray,
			writeJSONDigestArray[ir.IRInstr],
		} {
			encoder := newJSONDigestEncoder()
			if err := encoder.writePart("before"); err != nil {
				t.Fatal(err)
			}
			if err := write(encoder, instrs); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if err := encoder.writePart("after"); err != nil {
				t.Fatalf("%s: the writer is left unusable: %v", name, err)
			}
			if got := encoder.digest.Sum(nil); !bytes.Equal(got, want[:]) {
				t.Fatalf("%s: digest = %x, want %x", name, got, want)
			}
		}
	}
	if !handedOverInPieces {
		t.Fatal("no list was long enough to reach the digest in pieces")
	}
}

// One encoder writes every function of a module, so the text of a long
// function must not show up in the next one.
func TestModuleLoweringPayloadSHA256WritesInstructionsLikeJSONMarshal(t *testing.T) {
	arrays := instrDigestArraysForTest(t)
	payload := moduleLoweringDigestPayload{Schema: "tetra.lowering.module.v1", Module: "main"}
	for _, name := range []string{
		"mixed instructions", "zero instructions01", "no list", "filled", "an empty list",
		"zero instructions21", "mixed instructions", "zero instructions64",
	} {
		instrs, ok := arrays[name]
		if !ok {
			t.Fatalf("no list named %q", name)
		}
		payload.Funcs = append(payload.Funcs, ir.IRFunc{Name: name, Instrs: instrs})
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	got, err := moduleLoweringPayloadSHA256(payload)
	if err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256(raw); got != want {
		t.Fatalf("module digest = %x, want %x", got, want)
	}
}

// A value the encoder has not finished is refused, as every other part is.
func TestWriteIRInstrDigestArrayRefusesAnUnfinishedValue(t *testing.T) {
	for name, instrs := range map[string][]ir.IRInstr{
		"no list": nil, "an empty list": {}, "one instruction": make([]ir.IRInstr, 1),
	} {
		encoder := newJSONDigestEncoder()
		encoder.writer.hasTail = true
		want := encoder.writePart("[")
		got := writeIRInstrDigestArray(encoder, instrs)
		if want == nil || got == nil || got.Error() != want.Error() {
			t.Fatalf("%s: error = %v, want %v", name, got, want)
		}
	}
}
