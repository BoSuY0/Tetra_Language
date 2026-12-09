.text
.hidden tetra_broker_start_v1
.hidden __libc_start_main
.globl tetra_broker_start_v1
.type tetra_broker_start_v1,@function
tetra_broker_start_v1:
    endbr64
    xor %rbp, %rbp
    mov %rsp, %r12
    and $-16, %rsp
    lea tetra_broker_rust_main_v1(%rip), %rdi
    mov (%r12), %esi
    lea 8(%r12), %rdx
    xor %ecx, %ecx
    xor %r8d, %r8d
    xor %r9d, %r9d
    pushq $0
    pushq $0
    call __libc_start_main
    ud2
.size tetra_broker_start_v1,.-tetra_broker_start_v1
.section .note.GNU-stack,"",@progbits
