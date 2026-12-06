// Package faultabi bridges Linux x64 signal and trap entry to the Tetra reporter.
package faultabi

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	Init       = "__tetra_fault_init"
	Index      = "tetra_trace_index"
	Origin     = "tetra_trace_origin"
	Syscall    = "tetra_trace_syscall"
	Report     = "__tetra_report_failure"
	Bounds     = "__tetra_fault_bounds"
	Alloc      = "__tetra_fault_alloc"
	AllocError = "__tetra_fault_alloc_rejected"
	Panic      = runtimeabi.FaultPanicSymbol
	Magic      = 0x54465254
	Records    = 136
	RowSize    = 32

	contextRBP = 120 // Offsets in the kernel x64 ucontext.
	contextRSP = 160
	contextRIP = 168
)

var labels = [...]string{
	"tetra: bounds trap\n",
	"tetra: out of memory\n",
	"tetra: panic: ",
	"tetra: actor stack guard page fault\n",
	"tetra: worker stack guard page fault\n",
	"tetra: invalid memory access (SIGSEGV)\n",
	"tetra: bus error (SIGBUS)\n",
	"tetra: abort (SIGABRT)\n",
	"tetra: interrupt (SIGINT)\n",
	"tetra: termination (SIGTERM)\n",
	"  at ",
	" +0x",
	"\n",
	"tetra: allocation rejected\n",
}

func Labels() [14]string { return labels }

func EmitSignalContext(e *x64.Emitter) {
	// rdx = ucontext. rdi already holds the Tetra diagnostic reason.
	e.Emit(0x48, 0x89, 0xd0)                      // mov rax, rdx
	e.Emit(0x48, 0x8b, 0xb0, contextRIP, 0, 0, 0) // mov rsi, [rax + rip]
	e.Emit(0x48, 0x8b, 0x90, contextRSP, 0, 0, 0) // mov rdx, [rax + rsp]
	e.Emit(0x48, 0x8b, 0x48, contextRBP)          // mov rcx, [rax + rbp]
	e.Emit(0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)    // clear the optional message
}

func EmitReport(e *x64.Emitter) int {
	// The caller cannot resume. Give the Tetra reporter a private scratch area
	// on this stack, and keep the captured stack pointer in the record.
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	e.SubRspImm32(112)
	e.Emit(0x48, 0x89, 0x3c, 0x24)       // reason
	e.Emit(0x48, 0x89, 0x74, 0x24, 0x08) // pc
	e.Emit(0x48, 0x89, 0x54, 0x24, 0x10) // sp
	e.Emit(0x48, 0x89, 0x4c, 0x24, 0x18) // bp
	e.Emit(0x4c, 0x89, 0x44, 0x24, 0x20) // message
	e.Emit(0x4c, 0x89, 0x4c, 0x24, 0x28) // length
	e.Emit(0x48, 0x89, 0xe7)             // mov rdi, rsp
	at := e.CallRel32()
	e.Emit(0x0f, 0x0b) // The reporter exits the process.
	return at
}

func Build() (*tobj.Object, error) {
	e := &x64.Emitter{}
	obj := &tobj.Object{Target: "linux-x64", Module: "__fault_abi", RData: []byte{0}}
	symbol := func(name string, params, results int) {
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name: name, Offset: uint32(len(e.Buf)), HasSignature: true,
			ParamSlots: params, ReturnSlots: results,
		})
	}
	report := func() {
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocCallRel32, Name: Report, At: uint32(EmitReport(e)),
		})
	}

	symbol(Index, 0, 1)
	obj.Relocs = append(obj.Relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: uint32(e.LeaRaxRipDisp()),
	})
	e.Ret()
	symbol(Origin, 0, 1)
	origin := len(e.Buf)
	originAt := e.LeaRaxRipDisp()
	if err := x64.PatchRel32(e.Buf, originAt, origin); err != nil {
		return nil, err
	}
	e.Ret()
	// Convert the System V arguments to the Linux syscall register order.
	symbol(Syscall, 7, 1)
	e.MovEaxEdi()
	e.MovRdiRsi()
	e.Emit(0x48, 0x89, 0xd6) // mov rsi, rdx
	e.Emit(0x48, 0x89, 0xca) // mov rdx, rcx
	e.Emit(0x4d, 0x89, 0xc2) // mov r10, r8
	e.Emit(0x4d, 0x89, 0xc8) // mov r8, r9
	e.MovR9FromRspDisp(8)
	e.Syscall()
	e.Ret()
	for _, trap := range []struct {
		name   string
		reason uint32
		params int
	}{{Bounds, 1, 0}, {Alloc, 2, 0}, {Panic, 3, 2}, {AllocError, 6, 0}} {
		symbol(trap.name, trap.params, 0)
		if trap.params == 2 {
			e.Emit(0x49, 0x89, 0xf8, 0x49, 0x89, 0xf1) // mov r8,rdi; mov r9,rsi
		} else {
			e.Emit(0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
		}
		e.MovEdiImm32(trap.reason)
		e.MovRsiFromRspDisp(0)
		e.Emit(0x48, 0x83, 0xee, 1)          // sub rsi, 1: point to the call
		e.Emit(0x48, 0x8d, 0x54, 0x24, 0x08) // lea rdx, [rsp + 8]
		e.Emit(0x48, 0x89, 0xe9)             // mov rcx, rbp
		report()
	}

	signal := len(e.Buf)
	e.Emit(0x81, 0xc7, 0, 1, 0, 0) // add edi, 256
	EmitSignalContext(e)
	report()
	restore := len(e.Buf)
	e.MovEaxImm32(15) // rt_sigreturn
	e.Syscall()
	e.Emit(0x0f, 0x0b)

	symbol(Init, 0, 0)
	if err := emitInit(e, signal, restore); err != nil {
		return nil, err
	}
	obj.Code = e.Buf
	return obj, nil
}

func emitInit(e *x64.Emitter, signal, restore int) error {
	const stackBytes = 65536
	e.SubRspImm32(32)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.MovEsiImm32(stackBytes)
	e.MovEdxImm32(3)                                 // PROT_READ | PROT_WRITE
	e.MovR10dImm32(0x22)                             // MAP_PRIVATE | MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d, r9d
	e.MovEaxImm32(9)                                 // mmap
	e.Syscall()
	e.TestRaxRax()
	noStack := e.JlRel32()
	e.MovMem64RspDispRax(0)
	e.XorEaxEax()
	e.MovMem64RspDispRax(8)
	e.MovEaxImm32(stackBytes)
	e.MovMem64RspDispRax(16)
	e.Emit(0x48, 0x89, 0xe7, 0x31, 0xf6) // mov rdi, rsp; xor esi, esi
	e.MovEaxImm32(131)                   // sigaltstack
	e.Syscall()
	if err := x64.PatchRel32(e.Buf, noStack, len(e.Buf)); err != nil {
		return err
	}
	signalAt := e.LeaRaxRipDisp()
	if err := x64.PatchRel32(e.Buf, signalAt, signal); err != nil {
		return err
	}
	e.MovMem64RspDispRax(0)
	e.MovEaxImm32(0x0c000004) // SA_ONSTACK | SA_RESTORER | SA_SIGINFO
	e.MovMem64RspDispRax(8)
	restoreAt := e.LeaRaxRipDisp()
	if err := x64.PatchRel32(e.Buf, restoreAt, restore); err != nil {
		return err
	}
	e.MovMem64RspDispRax(16)
	e.MovEaxImm32(0x4462) // Mask these signals while reporting.
	e.MovMem64RspDispRax(24)
	for _, number := range []uint32{2, 6, 7, 11, 15} {
		e.MovEdiImm32(number)
		e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
		e.XorEdxEdx()
		e.MovR10dImm32(8)
		e.MovEaxImm32(13) // rt_sigaction
		e.Syscall()
	}
	e.AddRspImm32(32)
	e.Ret()
	return nil
}
