package materialize

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/tsir"
)

const sandboxSymbol = "__tetra_todex_entry"

// The kernel installs the filter before the program gets control. Setup
// errors abort. The signed program determines which syscall rules to add.
func sandboxEntry(main string, slots int, allow tsir.Effects, buffers bool) (*tobj.Object, error) {
	filter := syscallFilter(allow, buffers)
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

func syscallFilter(allow tsir.Effects, buffers bool) []byte {
	const load, equal, greater, ret = 0x20, 0x15, 0x25, 0x06
	const archX86_64, permit, kill = 0xc000003e, 0x7fff0000, 0x80000000
	var filter []byte
	emit := func(op uint16, yes, no uint8, arg uint32) {
		filter = binary.LittleEndian.AppendUint16(filter, op)
		filter = append(filter, yes, no)
		filter = binary.LittleEndian.AppendUint32(filter, arg)
	}
	emit(load, 0, 0, 4) // seccomp_data.arch
	emit(equal, 1, 0, archX86_64)
	emit(ret, 0, 0, kill)
	emit(load, 0, 0, 0) // seccomp_data.nr

	type check struct {
		offset, value uint32
		atMost        bool
	}
	rule := func(syscall uint32, checks ...check) {
		if len(checks) == 0 {
			emit(equal, 0, 1, syscall)
			emit(ret, 0, 0, permit)
			return
		}
		emit(equal, 0, uint8(2*len(checks)+2), syscall)
		for i, c := range checks {
			emit(load, 0, 0, c.offset)
			deny := uint8(2*(len(checks)-i-1) + 1)
			if c.atMost {
				emit(greater, deny, 0, c.value)
			} else {
				emit(equal, 0, deny, c.value)
			}
		}
		emit(ret, 0, 0, permit)
		emit(ret, 0, 0, kill)
	}
	rule(60)  // exit
	rule(231) // exit_group
	if allow&tsir.IO != 0 {
		rule(1, check{offset: 16, value: 1}) // write: stdout only
	}
	if buffers {
		// Match the allocator emitted by SysVUnix. Only anonymous private
		// mappings at a kernel-chosen address can be reserved. No executable
		// mapping is allowed. The address and lifetime of each allocation
		// are checked by the TSIR verifier and the materialized code.
		length := []check{{offset: 24, value: tsir.MaxBufferBytes + 9, atMost: true}, {offset: 28}}
		rule(9, append(length, // mmap
			check{offset: 16}, check{offset: 20}, // addr = 0
			check{offset: 32}, check{offset: 36}, // PROT_NONE
			check{offset: 40, value: 0x22}, check{offset: 44}, // MAP_PRIVATE | MAP_ANONYMOUS
			check{offset: 48, value: 0xffffffff}, check{offset: 52}, // fd = -1 (low word)
			check{offset: 56}, check{offset: 60}, // offset = 0
		)...)
		rule(10, append(length, check{offset: 32, value: 3}, check{offset: 36})...) // mprotect RW
		rule(11, length...)                                                         // munmap
	}
	emit(ret, 0, 0, kill)
	return filter
}
