// Package xarchdecoder registers the golang.org/x/arch/x86/x86asm decoder as
// the x64decode process decoder. Importing it for its side effect is the only
// supported use.
//
// Neither RTM v1 source closure (./compiler/runtimeobjecttrustgen and
// ./compiler/internal/linker) may import this package: they stay free of
// modules outside the main module. Production entry points and test binaries
// that run the instruction verifiers import it instead.
package xarchdecoder

import (
	"fmt"

	"golang.org/x/arch/x86/x86asm"

	"tetra_language/compiler/internal/backend/x64decode"
)

var namedOpsV1 = map[x86asm.Op]x64decode.Op{
	x86asm.CALL:     x64decode.OpCALL,
	x86asm.JMP:      x64decode.OpJMP,
	x86asm.JA:       x64decode.OpJA,
	x86asm.JAE:      x64decode.OpJAE,
	x86asm.JB:       x64decode.OpJB,
	x86asm.JBE:      x64decode.OpJBE,
	x86asm.JCXZ:     x64decode.OpJCXZ,
	x86asm.JE:       x64decode.OpJE,
	x86asm.JECXZ:    x64decode.OpJECXZ,
	x86asm.JG:       x64decode.OpJG,
	x86asm.JGE:      x64decode.OpJGE,
	x86asm.JL:       x64decode.OpJL,
	x86asm.JLE:      x64decode.OpJLE,
	x86asm.JNE:      x64decode.OpJNE,
	x86asm.JNO:      x64decode.OpJNO,
	x86asm.JNP:      x64decode.OpJNP,
	x86asm.JNS:      x64decode.OpJNS,
	x86asm.JO:       x64decode.OpJO,
	x86asm.JP:       x64decode.OpJP,
	x86asm.JRCXZ:    x64decode.OpJRCXZ,
	x86asm.JS:       x64decode.OpJS,
	x86asm.LOOP:     x64decode.OpLOOP,
	x86asm.LOOPE:    x64decode.OpLOOPE,
	x86asm.LOOPNE:   x64decode.OpLOOPNE,
	x86asm.LCALL:    x64decode.OpLCALL,
	x86asm.LJMP:     x64decode.OpLJMP,
	x86asm.LRET:     x64decode.OpLRET,
	x86asm.IRET:     x64decode.OpIRET,
	x86asm.IRETD:    x64decode.OpIRETD,
	x86asm.IRETQ:    x64decode.OpIRETQ,
	x86asm.SYSENTER: x64decode.OpSYSENTER,
	x86asm.SYSEXIT:  x64decode.OpSYSEXIT,
	x86asm.SYSRET:   x64decode.OpSYSRET,
	x86asm.INT:      x64decode.OpINT,
	x86asm.INTO:     x64decode.OpINTO,
	x86asm.ICEBP:    x64decode.OpICEBP,
	x86asm.BOUND:    x64decode.OpBOUND,
	x86asm.RSM:      x64decode.OpRSM,
	x86asm.XBEGIN:   x64decode.OpXBEGIN,
	x86asm.XABORT:   x64decode.OpXABORT,
	x86asm.XEND:     x64decode.OpXEND,
	x86asm.RET:      x64decode.OpRET,
	x86asm.UD2:      x64decode.OpUD2,
	x86asm.HLT:      x64decode.OpHLT,
	x86asm.SYSCALL:  x64decode.OpSYSCALL,
	x86asm.LEA:      x64decode.OpLEA,
	x86asm.MOV:      x64decode.OpMOV,
}

type decoderV1 struct{}

func init() {
	x64decode.Register(decoderV1{})
}

// DecodeX64 projects one x86asm 64-bit mode decode into x64decode facts.
// The decode error, length, PC-relative field and operands pass through
// unchanged; an operand type outside x86asm's Reg, Mem, Imm and Rel set is
// refused.
func (decoderV1) DecodeX64(code []byte) (x64decode.Inst, error) {
	inst, err := x86asm.Decode(code, 64)
	result := x64decode.Inst{
		Op:       projectOpV1(inst.Op),
		Name:     inst.Op.String(),
		Len:      inst.Len,
		PCRel:    inst.PCRel,
		PCRelOff: inst.PCRelOff,
	}
	for index, arg := range inst.Args {
		projected, ok := projectArgV1(arg)
		if !ok {
			return x64decode.Inst{}, fmt.Errorf(
				"x64decode: x86asm operand %d has unsupported type %T", index, arg,
			)
		}
		result.Args[index] = projected
	}
	return result, err
}

func projectOpV1(op x86asm.Op) x64decode.Op {
	if op == 0 {
		return x64decode.OpInvalid
	}
	if named, ok := namedOpsV1[op]; ok {
		return named
	}
	return x64decode.OpaqueOp(uint32(op))
}

func projectArgV1(arg x86asm.Arg) (x64decode.Arg, bool) {
	switch value := arg.(type) {
	case nil:
		return x64decode.Arg{}, true
	case x86asm.Reg:
		return x64decode.Arg{Kind: x64decode.ArgRegister}, true
	case x86asm.Imm:
		return x64decode.Arg{Kind: x64decode.ArgImmediate}, true
	case x86asm.Mem:
		return x64decode.Arg{
			Kind: x64decode.ArgMemory, RIPBase: value.Base == x86asm.RIP, Disp: value.Disp,
		}, true
	case x86asm.Rel:
		return x64decode.Arg{Kind: x64decode.ArgRelative, Rel: int32(value)}, true
	default:
		return x64decode.Arg{}, false
	}
}
