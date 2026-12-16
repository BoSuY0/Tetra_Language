// Link and run without a system 32-bit libc. The external calls cross
// the i386 ABI in both directions and keep the compiler's initializer live.
typedef unsigned long long u64;
extern u64 advance_counter(signed char, unsigned short, u64);
extern double weighted_value(float, double);
extern unsigned read_next(const unsigned *);
extern int kernel_main(void);

double scale_value(int a, double b) { return a * b; }

static int verify(void) {
    const unsigned words[2] = {99, 27};
    if (advance_counter(-3, 65000, 0x400000000ULL) != 0x40000fdecULL) return 1;
    if (advance_counter(2, 1, 0) != 7) return 2;
    if (weighted_value(0.5f, 2.25) != 14.0) return 3;
    if (read_next(words) != 27) return 4;
    if (kernel_main() != 7) return 5;
    return 0;
}

__attribute__((force_align_arg_pointer, noreturn)) void _start(void) {
    int status = verify();
    __asm__ volatile("int $0x80" : : "a"(1), "b"(status) : "memory");
    __builtin_unreachable();
}
