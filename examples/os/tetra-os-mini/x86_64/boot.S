/* Both Multiboot headers enter in 32-bit protected mode. */
.section .multiboot,"a",@progbits
.balign 4
.long 0x1badb002, 0, -0x1badb002
.balign 8
mb2_header:
    .long 0xe85250d6, 0, mb2_end - mb2_header
    .long -0xe85250d6 - (mb2_end - mb2_header)
    .word 0, 0
    .long 8
mb2_end:

.section .text.boot,"ax",@progbits
.code32
.globl _start
.type _start,@function
_start:
    cli
    mov $stack_top, %esp
    mov $page_root, %eax
    mov %eax, %cr3
    mov %cr4, %eax
    or $0x20, %eax
    mov %eax, %cr4
    mov $0xc0000080, %ecx
    rdmsr
    or $0x100, %eax
    wrmsr
    lgdt gdt_descriptor
    mov %cr0, %eax
    or $0x80000000, %eax
    mov %eax, %cr0
    ljmp $8, $long_start

.code64
long_start:
    mov $16, %eax
    mov %eax, %ds
    mov %eax, %es
    mov %eax, %ss
    lea stack_top(%rip), %rsp
    lea pit_irq(%rip), %rax
    lea idt+32*16(%rip), %rdx
    mov %ax, (%rdx)
    movw $8, 2(%rdx)
    movw $0x8e00, 4(%rdx)
    shr $16, %rax
    mov %ax, 6(%rdx)
    shr $16, %rax
    mov %eax, 8(%rdx)
    lidt idt_descriptor(%rip)
    cld
    call kernel_main
1:  cli
    hlt
    jmp 1b
.size _start, . - _start

.section .rodata.boot,"a",@progbits
.balign 8
gdt:
    .quad 0, 0x00af9a000000ffff, 0x00cf92000000ffff
gdt_descriptor:
    .word . - gdt - 1
    .long gdt
idt_descriptor:
    .word idt_end - idt - 1
    .quad idt

.section .data.boot,"aw",@progbits
.balign 4096
page_root: .quad page_pointers + 3
.balign 4096
page_pointers: .quad page_directory + 3
.balign 4096
page_directory: .quad 0x83
.balign 4096

.section .bss.boot,"aw",@nobits
.balign 16
idt: .space 256 * 16
idt_end:
.space 16384
stack_top:

.section .note.GNU-stack,"",@progbits
