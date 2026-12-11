package tsir

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"strings"
	"testing"

	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/ir/scalar"
)

func testKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
}

func testProgram() Program {
	p := Program{
		Main: "main", Allow: IO,
		Functions: []Function{
			{
				Name: "id__T_i32", Params: []Type{I32}, Result: I32,
				Generic: &Instance{Template: "id", Arguments: []Type{I32}},
				Blocks:  []Block{{Params: []Type{I32}, End: Terminator{Kind: Return, Value: 1}}},
			},
			{
				Name: "main", Result: I32, Uses: IO,
				Blocks: []Block{{
					Code: []Instr{
						{Op: Write, Text: "sample\n"},
						{Op: Const, Int: -107},
						{Op: Call, Name: "id__T_i32", Args: []Ref{2}},
					},
					End: Terminator{Kind: Return, Value: 3},
				}},
			},
		},
		TargetCaps: renderir.TargetCaps{PixelFormat: renderir.RGBA32F},
		Render: renderir.Module{Kernels: []renderir.Kernel{{
			Name: "green", Stage: renderir.Fragment, Outputs: []renderir.Type{renderir.Vec4},
			Body: renderir.Block{
				Instructions: []renderir.Instruction{
					{Op: renderir.Const, ID: 1, Type: renderir.F32, Imm: 0x3f800000},
					{Op: renderir.Compose, ID: 2, Type: renderir.Vec4, Args: []renderir.Value{1, 1, 1, 1}},
				},
				Return: &renderir.Return{Values: []renderir.Value{2}},
			},
		}}},
	}
	p.Memory = MemoryFacts(p)
	return p
}

func TestTodexCanonicalRoundTrip(t *testing.T) {
	key := testKey()
	raw, err := Sign(testProgram(), key)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if b.Digest() != sha256.Sum256(raw) ||
		b.Signer() != sha256.Sum256(key.Public().(ed25519.PublicKey)) {
		t.Fatal("wrong envelope identity")
	}
	next, err := Sign(b.Program(), key)
	if err != nil || !bytes.Equal(raw, next) {
		t.Fatalf("non-deterministic round trip: %v", err)
	}
	p := b.Program()
	p.Functions[1].Blocks[0].Code[0].Text = "mutated"
	if b.Program().Functions[1].Blocks[0].Code[0].Text != "sample\n" {
		t.Fatal("caller altered a verified bundle")
	}
	tampered := bytes.Clone(raw)
	tampered[len(magic)+ed25519.PublicKeySize] ^= 1
	for _, candidate := range [][]byte{tampered, raw[:len(raw)-1], append(bytes.Clone(raw), 0)} {
		if _, err := Open(bytes.NewReader(candidate)); err == nil {
			t.Fatal("accepted modified bytes")
		}
	}
}

func TestTodexRejectsSignedInvalidSemantics(t *testing.T) {
	tests := []struct {
		name, want string
		edit       func(*Program)
	}{
		{"type", "invalid signature", func(p *Program) { p.Functions[0].Params[0] = Type(19) }},
		{"effects", "missing from allow", func(p *Program) { p.Allow = 0 }},
		{"write", "stdout requires uses", func(p *Program) { p.Functions[1].Uses = 0 }},
		{"borrow length", "memory facts", func(p *Program) { p.Memory[0].Bytes++ }},
		{"borrow missing", "memory facts", func(p *Program) { p.Memory = nil }},
		{"unverified call", "unresolved", func(p *Program) {
			p.Functions[1].Blocks[0].Code[2].Name = "other"
		}},
		{"future value", "invalid SSA operands", func(p *Program) {
			p.Functions[1].Blocks[0].Code[2].Args[0] = 3
		}},
		{"void value", "invalid SSA operands", func(p *Program) {
			p.Functions[1].Blocks[0].Code[2].Args[0] = 1
		}},
		{"wide call argument", "invalid SSA operands", func(p *Program) {
			p.Functions[1].Blocks[0].Code[1] = Instr{Op: ConstWide, Bits: 1 << 32}
		}},
		{"wide return", "invalid terminator", func(p *Program) {
			p.Functions[1].Blocks[0].Code[2] = Instr{Op: ConstWide, Bits: 0}
		}},
		{"single return encoded as multiple", "invalid signature", func(p *Program) {
			p.Functions[0].Result = Multiple
			p.Functions[0].Results = []Type{I32}
		}},
		{"wrong multiple return widths", "invalid terminator", func(p *Program) {
			f := &p.Functions[0]
			f.Result, f.Results = Multiple, []Type{I32, I64}
			f.Blocks[0].Code = []Instr{{Op: ConstWide, Bits: 1 << 32}}
			f.Blocks[0].End = Terminator{Kind: ReturnMany, Values: []Ref{2, 1}}
		}},
		{"float width mismatch", "invalid SSA operands", func(p *Program) {
			p.Functions[1].Blocks[0].Code[2] = Instr{
				Op: Scalar, Numeric: Numeric{Op: scalar.Neg, Kind: scalar.F64}, Args: []Ref{2},
			}
		}},
		{"float shift", "invalid scalar operation", func(p *Program) {
			p.Functions[1].Blocks[0].Code[2] = Instr{
				Op: Scalar, Numeric: Numeric{Op: scalar.Shl, Kind: scalar.F32, Aux: scalar.I32},
				Args: []Ref{2, 2},
			}
		}},
		{"invalid render", "without a return", func(p *Program) {
			p.Render.Kernels[0].Body.Return = nil
		}},
		{"unknown opcode", "unknown opcode", func(p *Program) {
			p.Functions[1].Blocks[0].Code[0].Op = Op(255)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := testProgram()
			test.edit(&p)
			err := openMalformed(t, p)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("wanted %q, got %v", test.want, err)
			}
		})
	}
}

func openMalformed(t *testing.T, p Program) error {
	t.Helper()
	key := testKey()
	e := encoder{buf: append([]byte(magic), key.Public().(ed25519.PublicKey)...)}
	e.program(p)
	if e.err != nil {
		t.Fatal(e.err)
	}
	sig := ed25519.Sign(key, e.buf)
	_, err := Open(bytes.NewReader(append(e.buf, sig...)))
	return err
}

func TestTodexRejectsNonCanonicalPayload(t *testing.T) {
	key := testKey()
	e := encoder{buf: append([]byte(magic), key.Public().(ed25519.PublicKey)...)}
	e.program(testProgram())
	header := len(magic) + ed25519.PublicKeySize
	payload := []byte{e.buf[header] | 0x80, 0}
	malformed := append(bytes.Clone(e.buf[:header]), payload...)
	malformed = append(malformed, e.buf[header+1:]...)
	malformed = append(malformed, ed25519.Sign(key, malformed)...)
	if _, err := Open(bytes.NewReader(malformed)); err == nil ||
		!strings.Contains(err.Error(), "non-canonical") {
		t.Fatalf("accepted overlong integer: %v", err)
	}
}
