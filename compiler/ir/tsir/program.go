// Package tsir defines the portable, signed Tetra Semantic IR v1 format.
package tsir

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/renderir"
)

// The initial instruction set has scalar values and immutable stdout literals.
// It cannot express an address, external call, mutable global, or allocation.
const (
	MaxBundleSize = 16 << 20
	MaxFunctions  = 4096
	MaxBlocks     = 2048
	MaxParams     = 256
	MaxBody       = 8192
	MaxLiteral    = 1 << 16
)

type Type uint8

const (
	Void Type = iota
	I32
)

type Effects uint8

const IO Effects = 1

type Program struct {
	Main       string
	Allow      Effects
	Functions  []Function // Sorted by name.
	Memory     []LiteralFact
	Render     renderir.Module
	TargetCaps renderir.TargetCaps
}

type Function struct {
	Name    string
	Params  []Type
	Result  Type
	Uses    Effects
	Generic *Instance
	Blocks  []Block // Block zero is the entry.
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
)

type Instr struct {
	Op   Op
	Args []Ref
	Int  int32  // Const
	Name string // Call
	Text string // Write: arbitrary literal bytes, not necessarily UTF-8
}

type Term uint8

const (
	Return Term = 1 + iota
	Jump
	Branch
)

type Terminator struct {
	Kind  Term
	Value Ref  // A return value or the condition of a branch.
	Next  Edge // Jump or nonzero branch.
	Zero  Edge // Zero branch.
}

type Edge struct {
	Block uint32
	Args  []Ref
}

// LiteralFact is the v1 wire form of a read-only borrow for stdout. The
// verifier regenerates every fact from its exact instruction.
type LiteralFact struct {
	Function, Block, Instruction uint32
	Bytes                        uint32
}

func MemoryFacts(p Program) []LiteralFact {
	var facts []LiteralFact
	for f, fn := range p.Functions {
		for b, block := range fn.Blocks {
			for i, in := range block.Code {
				if in.Op == Write {
					facts = append(facts, LiteralFact{
						uint32(f), uint32(b), uint32(i), uint32(len(in.Text)),
					})
				}
			}
		}
	}
	return facts
}

func memoryGraph(p Program) (*memoryfacts.Graph, error) {
	if !slices.Equal(p.Memory, MemoryFacts(p)) {
		return nil, fmt.Errorf("TSIR: memory facts do not match the literal borrows")
	}
	g := memoryfacts.NewGraph("tsir-1:" + p.Main)
	for _, fact := range p.Memory {
		fn := p.Functions[fact.Function].Name
		block := fmt.Sprint(fact.Block)
		value := fmt.Sprint(fact.Instruction)
		id := memoryfacts.FactID(fn + ":" + block + ":" + value)
		_, err := g.AddFact(memoryfacts.Fact{
			ID: id, FunctionID: fn, BlockID: block, ValueID: value,
			SourceStage: memoryfacts.StageSemantics, UnsafeClass: memoryfacts.UnsafeSafe,
			ProvenanceClass: memoryfacts.ProvenanceSafeKnown,
			BorrowState:     memoryfacts.BorrowImmutable, AliasState: memoryfacts.AliasSharedReadonly,
			TransferKind: memoryfacts.TransferBorrowed, EscapeState: memoryfacts.EscapeNoEscape,
			ProofRange: fmt.Sprintf("[0,%d)", fact.Bytes),
		})
		if err != nil {
			return nil, err
		}
		if err := g.MarkValidated(id, "tsir_literal_borrow"); err != nil {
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
