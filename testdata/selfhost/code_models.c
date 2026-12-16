// Exercise the ELF objects as ordinary user-space functions. No kernel module is loaded.
typedef unsigned int u32;
typedef unsigned char u8;

extern int apply(int);
extern int tetra_ring_open(u32, u32);
extern u32 tetra_ring_write(u8 *, u32, u32 *, const u8 *, u32);
extern u32 tetra_ring_peek(const u8 *, u32, u32, u8 *, u32);
extern void tetra_ring_consume(u32 *, u32 *, u32);
extern int tetra_ring_ioctl(u32, u32, u32 *);

int delta;

__attribute__((section(".foreign"))) int project(int n) { return n * 2; }

int check(void) {
    delta = 3;
    if (apply(7) != 24 || apply(7) != 30)
        return 1;
    u32 head = 255, used = 0, actual = 0;
    u8 storage[256], input[3] = {1, 2, 3}, output[3];
    if (tetra_ring_open(head, used) || tetra_ring_open(256, 0) != -5)
        return 2;
    if (tetra_ring_write(storage, head, &used, input, 3) != 3 || used != 3)
        return 3;
    if (storage[0] != 2 || tetra_ring_peek(storage, head, used, output, 3) != 3)
        return 4;
    if (output[0] != 1 || output[1] != 2 || output[2] != 3)
        return 5;
    tetra_ring_consume(&head, &used, 2);
    if (head != 1 || used != 1)
        return 6;
    if (tetra_ring_ioctl(0x80045401, used, &actual) != 0 || actual != 1)
        return 7;
    return 0;
}

__asm__(".text\n"
        ".globl __x86_return_thunk\n"
        "__x86_return_thunk: ret\n"
        ".globl _start\n"
        "_start: call check\n"
        "mov %eax,%edi\n"
        "mov $60,%eax\n"
        "syscall\n");
