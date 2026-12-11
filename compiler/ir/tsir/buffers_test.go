package tsir

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"
)

func bufferProgram() Program {
	return Program{Main: "main", Functions: []Function{{
		Name: "main", Result: I32, Uses: Mem | Alloc,
		Blocks: []Block{{
			Code: []Instr{
				{Op: Const, Int: 16},
				{Op: NewBuffer, Buffer: OwnedBytes, Args: []Ref{1}},
				{Op: Const, Int: 3},
				{Op: Const, Int: 9},
				{Op: WriteBuffer, Args: []Ref{2, 1, 3, 4}},
				{Op: ReadBuffer, Args: []Ref{2, 1, 3}},
				{Op: DropBuffer, Args: []Ref{2}},
			},
			End: Terminator{Kind: Return, Value: 6},
		}},
	}}}
}

func TestTodexBufferFactsRoundTrip(t *testing.T) {
	p := bufferProgram()
	p.Memory = MemoryFacts(p)
	if len(p.Memory) != 1 || p.Memory[0].Bytes != MaxBufferBytes || p.Memory[0].Instruction != 1 {
		t.Fatalf("allocation fact missing: %+v", p.Memory)
	}
	raw, err := Sign(p, testKey())
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := Open(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	again, err := Sign(bundle.Program(), testKey())
	if err != nil || !bytes.Equal(again, raw) {
		t.Fatalf("unstable signed buffer: %v", err)
	}
}

func TestTodexRejectsInvalidBufferUse(t *testing.T) {
	tests := []struct {
		name, want string
		edit       func(*Program, *Block)
	}{
		{"write after release", "invalid SSA operands", func(_ *Program, b *Block) {
			b.Code[4], b.Code[6] = b.Code[6], b.Code[4]
		}},
		{"missing release", "invalid terminator", func(_ *Program, b *Block) {
			b.Code = b.Code[:6]
		}},
		{"wrong release order", "newest live owner", func(_ *Program, b *Block) {
			b.Code[5] = Instr{Op: NewBuffer, Buffer: OwnedWords, Args: []Ref{1}}
		}},
		{"forged buffer address", "expected a bounded buffer", func(_ *Program, b *Block) {
			b.Code[5].Args[0] = 1
		}},
		{"access without memory effect", "requires uses alloc, mem", func(p *Program, _ *Block) {
			p.Functions[0].Uses = Alloc
		}},
		{"alias in call", "aliased mutable buffer", func(p *Program, b *Block) {
			b.Code[4] = Instr{Op: Call, Name: "use", Args: []Ref{2, 2}}
			p.Functions = append(p.Functions, Function{
				Name: "use", Params: []Type{ReadBytes, MutableBytes}, Uses: Mem,
				Blocks: []Block{{
					Params: []Type{ReadBytes, MutableBytes}, End: Terminator{Kind: Return},
				}},
			})
		}},
		{"duplicated owner on an edge", "invalid terminator", func(p *Program, b *Block) {
			b.Code = b.Code[:2]
			b.End = Terminator{Kind: Jump, Next: Edge{Block: 1, Args: []Ref{2, 2}}}
			fn := &p.Functions[0]
			fn.Blocks = append(fn.Blocks, Block{Params: []Type{OwnedBytes, OwnedBytes},
				Code: []Instr{
					{Op: DropBuffer, Args: []Ref{2}}, {Op: DropBuffer, Args: []Ref{1}}, {Op: Const},
				},
				End: Terminator{Kind: Return, Value: 5},
			})
		}},
		{"read borrow escapes", "invalid signature", func(p *Program, _ *Block) {
			p.Functions = append(p.Functions, Function{
				Name: "use", Params: []Type{ReadBytes}, Result: ReadBytes,
				Blocks: []Block{{Params: []Type{ReadBytes}, End: Terminator{Kind: Return, Value: 1}}},
			})
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := bufferProgram()
			test.edit(&p, &p.Functions[0].Blocks[0])
			assertInvalidBuffer(t, p, test.want)
		})
	}
}

func assertInvalidBuffer(t *testing.T, p Program, want string) {
	t.Helper()
	p.Memory = MemoryFacts(p)
	key := testKey()
	e := encoder{buf: append([]byte(magic), key.Public().(ed25519.PublicKey)...)}
	e.program(p)
	sig := ed25519.Sign(key, e.buf)
	_, err := Open(bytes.NewReader(append(e.buf, sig...)))
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("wanted %q, got %v", want, err)
	}
}

func TestTodexTracksViewOrigins(t *testing.T) {
	viewProgram := func() Program {
		p := bufferProgram()
		f := &p.Functions[0]
		f.Blocks = []Block{{
			Code: []Instr{
				{Op: Const, Int: 16},
				{Op: NewBuffer, Buffer: OwnedBytes, Args: []Ref{1}},
				{Op: NewBuffer, Buffer: OwnedBytes, Args: []Ref{1}},
				{Op: Const},
				{Op: WindowBuffer, Args: []Ref{2, 1, 4, 1}},
				{Op: WindowBuffer, Args: []Ref{3, 1, 4, 1}},
			},
			End: Terminator{
				Kind: Branch, Value: 1,
				Next: Edge{Block: 1, Args: []Ref{2, 3, 5, 1, 4}},
				Zero: Edge{Block: 1, Args: []Ref{2, 3, 5, 1, 4}},
			},
		}, {
			Params: []Type{OwnedBytes, OwnedBytes, ReadBytes, I32, I32},
			Code: []Instr{
				{Op: DropBuffer, Args: []Ref{2}},
				{Op: ReadBuffer, Args: []Ref{3, 4, 5}},
				{Op: DropBuffer, Args: []Ref{1}},
			},
			End: Terminator{Kind: Return, Value: 7},
		}}
		return p
	}
	p := viewProgram()
	p.Memory = MemoryFacts(p)
	if _, err := Sign(p, testKey()); err != nil {
		t.Fatal(err)
	}
	t.Run("different origins at join", func(t *testing.T) {
		p := viewProgram()
		p.Functions[0].Blocks[0].End.Zero.Args[2] = 6
		assertInvalidBuffer(t, p, "inconsistent buffer origins")
	})
	t.Run("read after parent release", func(t *testing.T) {
		p := viewProgram()
		code := p.Functions[0].Blocks[1].Code
		code[1], code[2] = code[2], code[1]
		assertInvalidBuffer(t, p, "invalid SSA operands")
	})
	t.Run("call with parent and view", func(t *testing.T) {
		p := viewProgram()
		p.Functions[0].Blocks[1].Code[1] = Instr{Op: Call, Name: "use", Args: []Ref{3, 1}}
		p.Functions = append(p.Functions, Function{
			Name: "use", Uses: Mem, Params: []Type{ReadBytes, MutableBytes}, Result: I32,
			Blocks: []Block{{
				Params: []Type{ReadBytes, MutableBytes}, Code: []Instr{{Op: Const}},
				End: Terminator{Kind: Return, Value: 3},
			}},
		})
		assertInvalidBuffer(t, p, "aliased mutable buffer")
	})
}
