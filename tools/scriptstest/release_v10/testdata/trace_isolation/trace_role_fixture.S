#ifndef TETRA_TRACE_ROLE
#error TETRA_TRACE_ROLE must be one through six
#endif

#if TETRA_TRACE_ROLE < 1 || TETRA_TRACE_ROLE > 6
#error TETRA_TRACE_ROLE must be one through six
#endif

.section .note.tetra.trace,"a",@note
.balign 4
.long 6
.long 64
.long 0x54545201
.ascii "TETRA\0"
.zero 2
.long 1
.long 64
.quad 7
.byte 0x29,0x8f,0xa5,0xb0,0x2e,0xb3,0xdb,0x26
.byte 0x50,0x80,0xdb,0x93,0x7c,0xdc,0x70,0xe4
.byte 0x9c,0xd3,0x22,0xea,0xcd,0x1b,0xe3,0x96
.byte 0x52,0x1c,0x71,0x53,0x75,0xfa,0x5f,0x7f
.long TETRA_TRACE_ROLE
.long 1
.quad 0

.section .text.entry,"ax",@progbits
.global _start
.type _start,@function
_start:
    mov $60, %rax
    xor %rdi, %rdi
    syscall
.size _start, .-_start

.section .note.GNU-stack,"",@progbits
