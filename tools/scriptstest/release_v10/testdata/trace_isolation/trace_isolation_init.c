/* Static, libc-free boot sentinel for the V1-041T initramfs. */
#include <stddef.h>
#include <stdint.h>

#include "trace_isolation_fixture.h"

#ifndef TETRA_TRACE_ROLE
#define TETRA_TRACE_ROLE 1
#endif

__asm__(
    ".section .note.tetra.trace,\"a\",@note\n"
    ".balign 4\n"
    ".long 6\n"
    ".long 64\n"
    ".long 0x54545201\n"
    ".ascii \"TETRA\\0\"\n"
    ".zero 2\n"
    ".long 1\n"
    ".long 64\n"
    ".quad 7\n"
    ".byte 0x29,0x8f,0xa5,0xb0,0x2e,0xb3,0xdb,0x26\n"
    ".byte 0x50,0x80,0xdb,0x93,0x7c,0xdc,0x70,0xe4\n"
    ".byte 0x9c,0xd3,0x22,0xea,0xcd,0x1b,0xe3,0x96\n"
    ".byte 0x52,0x1c,0x71,0x53,0x75,0xfa,0x5f,0x7f\n"
    ".long " TETRA_TRACE_STRINGIFY(TETRA_TRACE_ROLE) "\n"
    ".long 1\n"
    ".quad 0\n"
    ".previous\n");

static long tetra_syscall1(long number, long a1)
{
    register long rax __asm__("rax") = number;
    register long rdi __asm__("rdi") = a1;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi) : "rcx", "r11", "memory");
    return rax;
}

static long tetra_syscall3(long number, long a1, long a2, long a3)
{
    register long rax __asm__("rax") = number;
    register long rdi __asm__("rdi") = a1;
    register long rsi __asm__("rsi") = a2;
    register long rdx __asm__("rdx") = a3;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi), "S"(rsi), "d"(rdx)
                     : "rcx", "r11", "memory");
    return rax;
}

static size_t tetra_strlen(const char *text)
{
    size_t size = 0;
    while (text[size] != '\0')
        ++size;
    return size;
}

__attribute__((noreturn, visibility("default"))) void _start(void)
{
    static const char ready[] = "TETRA_TRACE_BOOT_READY\n";

    (void)tetra_syscall3(1, 1, (long)ready, (long)tetra_strlen(ready));
    for (;;)
        (void)tetra_syscall1(34, 0);
}
