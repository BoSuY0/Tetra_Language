package materialize

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/tsir"
)

const sandboxSymbol = "__tetra_todex_entry"

// The only host operation in this TSIR profile is literal output. Its sandbox
// admits exit and, for allow: io, write to file descriptor 1. The kernel
// installs the filter before the program gets control; setup errors abort.
func sandboxEntry(main string, slots int, allow tsir.Effects) (*tobj.Object, error) {
	filter := syscallFilter(allow)
	e := &x64.Emitter{}
	e.SubRspImm32(24) // aligned frame with a Linux sock_fprog
	e.Emit(0x66, 0xc7, 0x04, 0x24, byte(len(filter)/8), 0)
	lea := e.LeaRaxRipDisp()
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x08) // mov [rsp+8], rax
	e.MovEaxImm32(157)                   // prctl
	e.MovEdiImm32(38)                    // PR_SET_NO_NEW_PRIVS
	e.MovEsiImm32(1)
	e.MovEdxImm32(0)
	e.MovR10dImm32(0)
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.Syscall()
	e.TestRaxRax()
	prctlFailed := e.JnzRel32()
	e.MovEaxImm32(317) // seccomp
	e.MovEdiImm32(1)   // SECCOMP_SET_MODE_FILTER
	e.MovEsiImm32(0)
	e.Emit(0x48, 0x89, 0xe2) // mov rdx, rsp
	e.Syscall()
	e.TestRaxRax()
	seccompFailed := e.JnzRel32()
	call := e.CallRel32()
	e.AddRspImm32(24)
	e.Ret()
	failed := len(e.Buf)
	e.MovEdiImm32(125)
	e.MovEaxImm32(231) // exit_group
	e.Syscall()
	e.Emit(0x0f, 0x0b) // ud2
	for _, at := range []int{prctlFailed, seccompFailed} {
		if err := x64.PatchRel32(e.Buf, at, failed); err != nil {
			return nil, fmt.Errorf("TSIR: patch sandbox entry: %w", err)
		}
	}
	return &tobj.Object{
		Module: sandboxSymbol, Target: "linux-x64", Code: e.Buf, RData: filter, RDataAlign: 8,
		Symbols: []tobj.Symbol{{
			Name: sandboxSymbol, Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: slots,
		}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocRDataDisp32, At: uint32(lea)},
			{Kind: tobj.RelocCallRel32, At: uint32(call), Name: main},
		},
	}, nil
}

func syscallFilter(allow tsir.Effects) []byte {
	const load, equal, ret = 0x20, 0x15, 0x06
	const archX86_64, permit, kill = 0xc000003e, 0x7fff0000, 0x80000000
	extra := uint8(0)
	if allow&tsir.IO != 0 {
		extra = 3
	}
	var filter []byte
	emit := func(op uint16, yes, no uint8, arg uint32) {
		filter = binary.LittleEndian.AppendUint16(filter, op)
		filter = append(filter, yes, no)
		filter = binary.LittleEndian.AppendUint32(filter, arg)
	}
	emit(load, 0, 0, 4) // seccomp_data.arch
	emit(equal, 0, 3+extra, archX86_64)
	emit(load, 0, 0, 0) // seccomp_data.nr
	emit(equal, 2+extra, 0, 60)
	emit(equal, 1+extra, 0, 231)
	if extra != 0 {
		emit(equal, 0, 2, 1)
		emit(load, 0, 0, 16) // low word of args[0], the kernel's int fd
		emit(equal, 1, 0, 1)
	}
	emit(ret, 0, 0, kill)
	emit(ret, 0, 0, permit)
	return filter
}
