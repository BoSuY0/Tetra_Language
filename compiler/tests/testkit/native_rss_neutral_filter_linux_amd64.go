//go:build linux && amd64

package testkit

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"testing"
)

// nativeRSSResidentNeutralCallV20 reports whether the entry arguments of a
// call prove that it leaves the resident set of a simple image as it is: it
// removes no page, and its return adds none. A simple image has one thread,
// no locked memory and only proven mappings.
//
// A protection change to no access or to read/write keeps every page and
// faults none. A non-fixed anonymous private map only adds virtual space. No
// sample at either edge of such a call can be the only one that holds the
// peak, so the observation filter lets it pass without a stop. The next
// sample is taken at the entry of the next call that can remove pages, or at
// exit, and nothing removes a page before it.
func nativeRSSResidentNeutralCallV20(regs syscall.PtraceRegs) bool {
	switch regs.Orig_rax {
	case syscall.SYS_MPROTECT:
		return nativeRSSNonGrowingCallV10c(regs)
	case syscall.SYS_MMAP:
		return regs.R10 == 0x22 && nativeRSSNonGrowingCallV10c(regs)
	}
	return false
}

// nativeRSSProvenNonGrowingEntryV20 accepts a seccomp stop whose kernel
// payload repeats the registers of a call that cannot add a resident page,
// whether it succeeds or fails. Its return needs no second stop.
func nativeRSSProvenNonGrowingEntryV20(regs syscall.PtraceRegs,
	info nativeRSSSyscallInfoV10c, size uintptr, simpleImage bool,
) bool {
	// Linux ptrace_syscall_info: SECCOMP=3. Its payload ends at byte 84.
	return simpleImage && size >= 84 && info.Op == 3 && info.Arch == 0xc000003e &&
		nativeRSSNonGrowingCallV10c(regs) &&
		info.Data[0] == regs.Orig_rax && info.Data[1] == regs.Rdi &&
		info.Data[2] == regs.Rsi && info.Data[3] == regs.Rdx && info.Data[4] == regs.R10 &&
		info.Data[5] == regs.R8 && info.Data[6] == regs.R9
}

const (
	nativeRSSFilterTraceV20 = 0x7ff00000 // SECCOMP_RET_TRACE, data=0
	nativeRSSFilterAllowV20 = 0x7fff0000 // SECCOMP_RET_ALLOW
)

// nativeRSSFilterAssemblerV20 writes a classic BPF program whose jumps name
// their targets. Every jump goes forward, by at most 255 instructions.
type nativeRSSFilterAssemblerV20 struct {
	code   []byte
	labels map[string]int
	jumps  []nativeRSSFilterJumpV20
}

type nativeRSSFilterJumpV20 struct {
	at             int
	taken, skipped string
}

func (asm *nativeRSSFilterAssemblerV20) instruction(code uint16, value uint32) {
	var bytes [8]byte
	binary.LittleEndian.PutUint16(bytes[:], code)
	binary.LittleEndian.PutUint32(bytes[4:], value)
	asm.code = append(asm.code, bytes[:]...)
}

// load reads one 32-bit word of seccomp_data.
func (asm *nativeRSSFilterAssemblerV20) load(offset uint32) { asm.instruction(0x20, offset) }

func (asm *nativeRSSFilterAssemblerV20) result(value uint32) { asm.instruction(0x06, value) }

// equal jumps to taken when the loaded word equals value and to skipped when
// it does not. An empty name continues with the next instruction.
func (asm *nativeRSSFilterAssemblerV20) equal(value uint32, taken, skipped string) {
	asm.jumps = append(asm.jumps, nativeRSSFilterJumpV20{len(asm.code) / 8, taken, skipped})
	asm.instruction(0x15, value)
}

func (asm *nativeRSSFilterAssemblerV20) label(name string) {
	if asm.labels == nil {
		asm.labels = make(map[string]int)
	}
	asm.labels[name] = len(asm.code) / 8
}

func (asm *nativeRSSFilterAssemblerV20) program() ([]byte, error) {
	for _, jump := range asm.jumps {
		for side, name := range [2]string{jump.taken, jump.skipped} {
			if name == "" {
				continue
			}
			target, ok := asm.labels[name]
			distance := target - jump.at - 1
			if !ok || distance < 0 || distance > 255 {
				return nil, fmt.Errorf("filter jump %d cannot reach %q", jump.at, name)
			}
			asm.code[jump.at*8+2+side] = byte(distance)
		}
	}
	return asm.code, nil
}

// nativeRSSNeutralFilterProgramV20 selects the calls of the complete
// observation filter, except those nativeRSSResidentNeutralCallV20 accepts.
// seccomp_data holds the call number at byte 0, the ABI at byte 4 and the six
// arguments from byte 16, each as a low and a high 32-bit word.
func nativeRSSNeutralFilterProgramV20(t *testing.T) []byte {
	t.Helper()
	asm := &nativeRSSFilterAssemblerV20{}
	word := func(argument uint32) (low, high uint32) {
		return 16 + 8*argument, 20 + 8*argument
	}
	protLow, protHigh := word(2)
	flagsLow, flagsHigh := word(3)
	fdLow, fdHigh := word(4)
	offsetLow, offsetHigh := word(5)
	const readWrite = syscall.PROT_READ | syscall.PROT_WRITE
	asm.load(4)
	asm.equal(0xc000003e, "x86-64", "") // AUDIT_ARCH_X86_64
	asm.result(nativeRSSFilterTraceV20) // unknown ABIs notify the ptracer too
	asm.label("x86-64")
	asm.load(0)
	asm.equal(syscall.SYS_MPROTECT, "", "not mprotect")
	asm.load(protHigh)
	asm.equal(0, "", "trace")
	asm.load(protLow)
	asm.equal(syscall.PROT_NONE, "allow", "")
	asm.equal(readWrite, "allow", "trace")
	asm.label("not mprotect")
	asm.equal(syscall.SYS_MMAP, "", "not mmap")
	asm.load(protHigh)
	asm.equal(0, "", "trace")
	asm.load(protLow)
	asm.equal(syscall.PROT_NONE, "mmap flags", "")
	asm.equal(readWrite, "", "trace")
	asm.label("mmap flags")
	asm.load(flagsHigh)
	asm.equal(0, "", "trace")
	asm.load(flagsLow)
	asm.equal(0x22, "", "trace") // MAP_PRIVATE | MAP_ANONYMOUS, not fixed
	asm.load(fdLow)
	asm.equal(0xffffffff, "", "trace")
	asm.load(fdHigh)
	asm.equal(0xffffffff, "mmap offset", "")
	asm.equal(0, "", "trace")
	asm.label("mmap offset")
	asm.load(offsetHigh)
	asm.equal(0, "", "trace")
	asm.load(offsetLow)
	asm.equal(0, "allow", "trace")
	asm.label("not mmap")
	for _, calls := range [2][]uint32{
		nativeRSSCheckpointSyscallsV12[:], nativeRSSFilterControlSyscallsV12[:],
	} {
		for _, number := range calls {
			asm.equal(number, "trace", "")
		}
	}
	asm.label("allow")
	asm.result(nativeRSSFilterAllowV20)
	asm.label("trace")
	asm.result(nativeRSSFilterTraceV20)
	program, err := asm.program()
	if err != nil {
		t.Fatal(err)
	}
	return program
}
