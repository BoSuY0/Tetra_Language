// Package x64decode holds the Tetra-owned x86-64 instruction facts that the
// P68 Code witnesses, the final-RX observations and the standalone-static
// provider replays read. It has no dependency outside the standard library,
// so it can stay inside the RTM v1 source closures.
//
// The package does not decode by itself. Exactly one decoder implementation
// is registered by code outside those closures. Until one is registered,
// Decode returns ErrNoDecoder, and every verifier that needs instruction
// facts refuses its input; nothing skips decoding or accepts by default.
package x64decode

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// Op identifies the operation of one decoded instruction.
//
// Values from OpCALL to OpMOV are Tetra-owned names for the operations that
// the verifiers test. A decoder reports every other valid operation as an
// opaque value built with OpaqueOp. Opaque values are injective, so two
// decoded instructions have equal Op values exactly when the decoder reports
// the same operation. OpInvalid never names a valid instruction.
type Op uint64

const (
	OpInvalid Op = iota
	OpCALL
	OpJMP
	OpJA
	OpJAE
	OpJB
	OpJBE
	OpJCXZ
	OpJE
	OpJECXZ
	OpJG
	OpJGE
	OpJL
	OpJLE
	OpJNE
	OpJNO
	OpJNP
	OpJNS
	OpJO
	OpJP
	OpJRCXZ
	OpJS
	OpLOOP
	OpLOOPE
	OpLOOPNE
	OpLCALL
	OpLJMP
	OpLRET
	OpIRET
	OpIRETD
	OpIRETQ
	OpSYSENTER
	OpSYSEXIT
	OpSYSRET
	OpINT
	OpINTO
	OpICEBP
	OpBOUND
	OpRSM
	OpXBEGIN
	OpXABORT
	OpXEND
	OpRET
	OpUD2
	OpHLT
	OpSYSCALL
	OpLEA
	OpMOV
	opNamedEnd
)

const opOpaqueBase Op = 1 << 32

var opNames = [opNamedEnd]string{
	OpCALL: "CALL", OpJMP: "JMP",
	OpJA: "JA", OpJAE: "JAE", OpJB: "JB", OpJBE: "JBE",
	OpJCXZ: "JCXZ", OpJE: "JE", OpJECXZ: "JECXZ", OpJG: "JG",
	OpJGE: "JGE", OpJL: "JL", OpJLE: "JLE", OpJNE: "JNE",
	OpJNO: "JNO", OpJNP: "JNP", OpJNS: "JNS", OpJO: "JO",
	OpJP: "JP", OpJRCXZ: "JRCXZ", OpJS: "JS",
	OpLOOP: "LOOP", OpLOOPE: "LOOPE", OpLOOPNE: "LOOPNE",
	OpLCALL: "LCALL", OpLJMP: "LJMP", OpLRET: "LRET",
	OpIRET: "IRET", OpIRETD: "IRETD", OpIRETQ: "IRETQ",
	OpSYSENTER: "SYSENTER", OpSYSEXIT: "SYSEXIT", OpSYSRET: "SYSRET",
	OpINT: "INT", OpINTO: "INTO", OpICEBP: "ICEBP", OpBOUND: "BOUND",
	OpRSM: "RSM", OpXBEGIN: "XBEGIN", OpXABORT: "XABORT", OpXEND: "XEND",
	OpRET: "RET", OpUD2: "UD2", OpHLT: "HLT", OpSYSCALL: "SYSCALL",
	OpLEA: "LEA", OpMOV: "MOV",
}

// NamedOps returns every Tetra-owned operation name in Op order.
func NamedOps() []Op {
	ops := make([]Op, 0, opNamedEnd-OpCALL)
	for op := OpCALL; op < opNamedEnd; op++ {
		ops = append(ops, op)
	}
	return ops
}

// OpaqueOp returns the opaque Op for a decoder-specific operation id.
func OpaqueOp(id uint32) Op { return opOpaqueBase | Op(id) }

// Named reports whether op is one of the Tetra-owned operation names.
func (op Op) Named() bool { return op >= OpCALL && op < opNamedEnd }

// Opaque reports whether op is a decoder-reported operation without a
// Tetra-owned name.
func (op Op) Opaque() bool { return op >= opOpaqueBase }

func (op Op) String() string {
	if op.Named() {
		return opNames[op]
	}
	if op.Opaque() {
		return fmt.Sprintf("Op(opaque %d)", uint32(op-opOpaqueBase))
	}
	return fmt.Sprintf("Op(%d)", uint64(op))
}

// ArgKind classifies one instruction operand.
type ArgKind uint8

const (
	ArgNone ArgKind = iota
	ArgRegister
	ArgImmediate
	ArgMemory
	ArgRelative
)

// Arg holds the operand facts the verifiers read. Rel is meaningful only for
// ArgRelative. RIPBase and Disp are meaningful only for ArgMemory.
type Arg struct {
	Kind    ArgKind
	Rel     int32
	RIPBase bool
	Disp    int64
}

// Relative returns the branch displacement of an ArgRelative operand.
func (arg Arg) Relative() (int32, bool) {
	if arg.Kind != ArgRelative {
		return 0, false
	}
	return arg.Rel, true
}

// Memory reports whether the operand is a memory reference.
func (arg Arg) Memory() bool { return arg.Kind == ArgMemory }

// RIPMemory returns the displacement of a memory operand based on RIP.
func (arg Arg) RIPMemory() (int64, bool) {
	if arg.Kind != ArgMemory || !arg.RIPBase {
		return 0, false
	}
	return arg.Disp, true
}

// Inst is one decoded 64-bit mode instruction. Args follow the decoder's
// destination-first operand order and unused entries have Kind ArgNone.
// PCRel is the width in bytes of the PC-relative field (0 when absent) and
// PCRelOff is its offset from the start of the instruction. Name is the
// decoder's mnemonic for diagnostics only; it is never an identity.
type Inst struct {
	Op       Op
	Name     string
	Len      int
	PCRel    int
	PCRelOff int
	Args     [6]Arg
}

// HasRelative reports whether any operand is a PC-relative displacement.
func (inst Inst) HasRelative() bool {
	for _, arg := range inst.Args {
		if arg.Kind == ArgRelative {
			return true
		}
	}
	return false
}

// Decoder decodes one x86-64 instruction in 64-bit mode from the start of
// code. It must report the facts exactly as its underlying decoder does.
type Decoder interface {
	DecodeX64(code []byte) (Inst, error)
}

// ErrNoDecoder is returned by Decode when no decoder has been registered.
var ErrNoDecoder = errors.New("x64decode: no x86-64 instruction decoder is registered")

type registrationV1 struct{ decoder Decoder }

var registered atomic.Pointer[registrationV1]

// Register installs the process decoder. It may be called once; a nil
// decoder or a second registration is a programming error and panics.
func Register(decoder Decoder) {
	if decoder == nil {
		panic("x64decode: nil decoder")
	}
	if !registered.CompareAndSwap(nil, &registrationV1{decoder: decoder}) {
		panic("x64decode: a decoder is already registered")
	}
}

// Registered reports whether a decoder has been registered.
func Registered() bool { return registered.Load() != nil }

// Decode decodes one instruction in 64-bit mode with the registered decoder.
// Without a registered decoder it returns ErrNoDecoder.
func Decode(code []byte) (Inst, error) {
	registration := registered.Load()
	if registration == nil {
		return Inst{}, ErrNoDecoder
	}
	return registration.decoder.DecodeX64(code)
}
