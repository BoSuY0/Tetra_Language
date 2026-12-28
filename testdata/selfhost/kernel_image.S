// Runs kernel_image.t4 as a program under Linux. An argument selects a check that fails.
.set FIRST, 1000

.macro load reg, at
    movabsq $(FIRST * \at + 0x123400000000), \reg
.endm

.macro same reg, at
    movabsq $(FIRST * \at + 0x123400000000), %rax
    cmpq %rax, \reg
    jne changed
.endm

// What the processor does for an interrupt in front of the label at the end.
.macro enter handler, back
    movq %rsp, stack(%rip)
    movq %rsp, %rcx
    movl %ss, %edx
    pushq %rdx
    pushq %rcx
    std
    pushfq
    movl %cs, %edx
    pushq %rdx
    leaq \back(%rip), %rdx
    pushq %rdx
.endm

.macro set_registers
    load %rbx, 2
    load %rcx, 3
    load %rdx, 4
    load %rsi, 5
    load %rdi, 6
    load %rbp, 7
    load %r8, 8
    load %r9, 9
    load %r10, 10
    load %r11, 11
    load %r12, 12
    load %r13, 13
    load %r14, 14
    load %r15, 15
    load %rax, 1
.endm

.macro check_registers
    // The direction flag of the interrupted code comes back too.
    movq %rax, kept(%rip)
    pushfq
    popq %rax
    cld
    testq $0x400, %rax
    jz changed
    movq kept(%rip), %rax
    pushq %rbx
    movq %rax, %rbx
    same %rbx, 1
    popq %rbx
    same %rbx, 2
    same %rcx, 3
    same %rdx, 4
    same %rsi, 5
    same %rdi, 6
    same %rbp, 7
    same %r8, 8
    same %r9, 9
    same %r10, 10
    same %r11, 11
    same %r12, 12
    same %r13, 13
    same %r14, 14
    same %r15, 15
    cmpq %rsp, stack(%rip)
    jne changed
.endm

.section .text.start,"ax"
.globl _start
_start:
    movq (%rsp), %rbx
    cmpq $2, %rbx
    je divide
    cmpq $3, %rbx
    je reach
    call memory_works
    testl %eax, %eax
    jnz finish
    movl $3, %ebx
1:
    movq %rbx, turns(%rip)
    enter on_tick, 2f
    set_registers
    jmp on_tick
2:
    check_registers
    enter on_fault, 3f
    pushq $119
    set_registers
    jmp on_fault
3:
    check_registers
    movq turns(%rip), %rbx
    decl %ebx
    jnz 1b
    call interrupts_seen
    testl %eax, %eax
    jnz finish
    // The code of C keeps these registers, and so does an exported function.
    movl $21, %ebx
    movl $22, %ebp
    movl $23, %r12d
    movl $-3, %edi
    movq $-4, %rsi
    movl $250, %edx
    movl $65000, %ecx
    movq $6, %r8
    movl $-7, %r9d
    pushq $9
    pushq $-8
    call weighted
    addq $16, %rsp
    // -3 - 8 + 750 + 260000 + 30 - 42 - 56 + 72
    cmpq $260743, %rax
    jne changed
    cmpq $21, %rbx
    jne changed
    cmpq $22, %rbp
    jne changed
    cmpq $23, %r12
    jne changed
    // A naked function changes only what its author says.
    movq $24, %rax
    call quiet
    cmpq $24, %rax
    jne changed
    movl $84, %edi
    movl $2, %esi
    call halved
finish:
    movl %eax, %edi
    movl $60, %eax
    syscall
changed:
    movl $9, %eax
    jmp finish
divide:
    movl $84, %edi
    xorl %esi, %esi
    call halved
    jmp finish
reach:
    movl $40, %edi
    call numbered
    jmp finish

.section .data.start,"aw"
stack: .quad 0
kept: .quad 0
turns: .quad 0
