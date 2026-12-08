#include "textflag.h"

// The creator starts one control reader and one subject. The tracer withholds
// the second clone event. The fixture starts no more threads during group exit.
TEXT ·clonePair(SB), NOSPLIT, $0-48
	MOVQ socket+0(FP), R12
	MOVQ marker+8(FP), R13
	MOVQ flags+16(FP), DI
	MOVQ control+24(FP), SI
	XORQ DX, DX
	XORQ R10, R10
	XORQ R8, R8
	MOVQ $56, AX // clone
	SYSCALL
	TESTQ AX, AX
	JZ control_thread
	JS done

	MOVQ flags+16(FP), DI
	MOVQ newborn+32(FP), SI
	MOVQ $56, AX // clone
	SYSCALL
	TESTQ AX, AX
	JNZ done

	// The subject reaches this instruction only if something resumes it.
	MOVQ $4, DI
	MOVQ $60, AX // exit
	SYSCALL
	UNDEF

control_thread:
	SUBQ $16, SP
read_marker:
	MOVQ R12, DI
	MOVQ SP, SI
	MOVQ $1, DX
	XORQ AX, AX // read
	SYSCALL
	CMPQ AX, $-4 // EINTR
	JE read_marker
	CMPQ AX, $1
	JNE failed
	MOVBQZX (SP), DI
	CMPQ DI, R13
	JNE failed
	XORQ DI, DI
	JMP exit_group
failed:
	MOVQ $3, DI
exit_group:
	MOVQ $231, AX // exit_group
	SYSCALL
	UNDEF

done:
	MOVQ AX, ret+40(FP)
	RET
