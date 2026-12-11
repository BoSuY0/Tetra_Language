// Package tsir defines the portable, signed Tetra Semantic IR v1 format.
package tsir

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/ir/scalar"
)

// Portable programs have no raw address, arbitrary external call, or mutable global.
const (
	MaxBundleSize = 16 << 20
	MaxFunctions  = 4096
	MaxBlocks     = 2048
	MaxParams     = 256
	MaxBody       = 8192
	MaxLiteral    = 1 << 16
)

// Type identifies scalar bit carriers. The operation determines how to read
// the bits, such as signed integer or IEEE floating point.
type Type uint8

const (
	Void Type = iota
	I32
	I64
	Multiple // Function signature marker only, never a value type.
	OwnedBytes
	OwnedShorts
	OwnedWords
	ReadBytes
	ReadShorts
	ReadWords
	MutableBytes
	MutableShorts
	MutableWords
)

func Carrier(kind scalar.Kind) Type {
	switch kind.Bits() {
	case 64:
		return I64
	case 8, 16, 32:
		return I32
	default:
		return Void
	}
}

type Effects uint8

const (
	IO             Effects = 1
	Mem            Effects = 2 // Local memory effect; it grants no host access.
	Alloc          Effects = 4
	Surface        Effects = 8
	SurfaceLibrary Effects = 16 // Only the bundled Tetra provider, never arbitrary FFI.
	ServiceLibrary Effects = 32 // Closed service modules; transport is bound by the host.
)

type Program struct {
	Main          string
	Allow         Effects
	Functions     []Function // Sorted by name.
	Memory        []MemoryFact
	Render        renderir.Module
	TargetCaps    renderir.TargetCaps
	Units         []Unit
	LibraryDigest string
}

type Function struct {
	Name    string
	Params  []Type
	Result  Type
	Results []Type // Only when Result is Multiple.
	Uses    Effects
	Generic *Instance
	Blocks  []Block // Block zero is the entry.
}

func (f Function) ReturnTypes() []Type {
	switch f.Result {
	case Void:
		return nil
	case Multiple:
		return f.Results
	default:
		return []Type{f.Result}
	}
}

// Instance records a closed scalar specialization. No template is executed at load time.
type Instance struct {
	Template  string
	Arguments []Type
}

type Block struct {
	Params []Type
	Code   []Instr
	End    Terminator
}

// Ref is a one-based SSA definition in the current block. Parameters come
// first, then instructions in order. A void instruction has no usable value.
type Ref uint32
type Op uint8

const (
	Const Op = 1 + iota
	Add
	Sub
	Mul
	Div
	Mod
	Neg
	Eq
	Ne
	Lt
	Le
	Gt
	Ge
	Call
	Write
	ConstUnsigned
	ConstWide
	Scalar
	NewBuffer
	ReadBuffer
	WriteBuffer
	DropBuffer
	WindowBuffer
	LiteralBuffer
	SurfaceExchange
	SurfaceWait
)

type Numeric struct {
	Op        scalar.Op
	Kind, Aux scalar.Kind
}

type Instr struct {
	Op      Op
	Args    []Ref
	Int     int32   // Const
	Bits    uint64  // ConstUnsigned or ConstWide
	Numeric Numeric // Scalar
	Buffer  Type    // NewBuffer owns a buffer of this type.
	Name    string  // Call
	Text    string  // Write or LiteralBuffer: arbitrary literal bytes.
}

type Term uint8

const (
	Return Term = 1 + iota
	Jump
	Branch
	ReturnMany
)

type Terminator struct {
	Kind   Term
	Value  Ref   // A single return value or the condition of a branch.
	Values []Ref // ReturnMany, in signature order.
	Next   Edge  // Jump or nonzero branch.
	Zero   Edge  // Zero branch.
}

type Edge struct {
	Block uint32
	Args  []Ref
}

// MemoryFact binds a byte limit to an instruction that creates a buffer or
// borrows a literal. The verifier regenerates each fact from that instruction.
type MemoryFact struct {
	Function, Block, Instruction uint32
	Bytes                        uint32
}

func MemoryFacts(p Program) []MemoryFact {
	var facts []MemoryFact
	for f, fn := range p.Functions {
		for b, block := range fn.Blocks {
			for i, in := range block.Code {
				var limit uint32
				switch in.Op {
				case Write, LiteralBuffer:
					limit = uint32(len(in.Text))
				case NewBuffer:
					limit = MaxBufferBytes
				default:
					continue
				}
				facts = append(facts, MemoryFact{uint32(f), uint32(b), uint32(i), limit})
			}
		}
	}
	return facts
}

func memoryGraph(p Program) (*memoryfacts.Graph, error) {
	if !slices.Equal(p.Memory, MemoryFacts(p)) {
		return nil, fmt.Errorf("TSIR: memory facts do not match the program")
	}
	g := memoryfacts.NewGraph("tsir-1:" + p.Main)
	for _, fact := range p.Memory {
		fn := p.Functions[fact.Function]
		block := fmt.Sprint(fact.Block)
		value := fmt.Sprint(fact.Instruction)
		id := memoryfacts.FactID(fn.Name + ":" + block + ":" + value)
		evidence := memoryfacts.Fact{
			ID: id, FunctionID: fn.Name, BlockID: block, ValueID: value,
			SourceStage: memoryfacts.StageSemantics, UnsafeClass: memoryfacts.UnsafeSafe,
			ProvenanceClass: memoryfacts.ProvenanceSafeKnown,
			BorrowState:     memoryfacts.BorrowImmutable, AliasState: memoryfacts.AliasSharedReadonly,
			TransferKind: memoryfacts.TransferBorrowed, EscapeState: memoryfacts.EscapeNoEscape,
			ProofRange: fmt.Sprintf("[0,%d)", fact.Bytes),
		}
		proof := "tsir_literal_borrow"
		if fn.Blocks[fact.Block].Code[fact.Instruction].Op == NewBuffer {
			evidence.ProvenanceClass = memoryfacts.ProvenanceSafeOwned
			evidence.BorrowState = memoryfacts.BorrowNone
			evidence.AliasState = memoryfacts.AliasUnique
			evidence.TransferKind = memoryfacts.TransferMove
			evidence.EscapeState = memoryfacts.EscapeReturn
			proof = "tsir_buffer_owner"
		}
		_, err := g.AddFact(evidence)
		if err != nil {
			return nil, err
		}
		if err := g.MarkValidated(id, proof); err != nil {
			return nil, err
		}
	}
	return g, g.Validate()
}

// FunctionDigest is independent of other functions and the bundle signature.
func FunctionDigest(f Function) [sha256.Size]byte {
	var e encoder
	e.function(f)
	return sha256.Sum256(e.buf)
}
