// Walks the stack of a Tetra library from every single instruction of a call, as a debugger or
// a crash report of Windows does, and checks the registers that the library must keep.
typedef unsigned long long u64;
typedef unsigned int u32;
typedef struct { u32 code, flags; } record;
typedef struct { record *exception; unsigned char *context; } pointers;

__declspec(dllimport) void *AddVectoredExceptionHandler(u32, long (*)(pointers *));
__declspec(dllimport) void *RtlLookupFunctionEntry(u64, u64 *, void *);
__declspec(dllimport) void *RtlVirtualUnwind(u32, u64, u64, void *, void *, void **, u64 *, void *);
__declspec(dllimport) void ExitProcess(u32);
__declspec(dllimport) int tetra_steps(int);

enum { FLAGS = 0x44, RSP = 0x98, RIP = 0xf8, SIZE = 1232, SINGLE_STEP = 0x80000004, TRAP = 0x100 };
#define AT(context, place) (*(u64 *)((context) + (place)))

static u64 home, stack;
static u32 steps, lost;
static int answer, kept;
__declspec(align(16)) static unsigned char copy[SIZE];

static int walks(const unsigned char *context) {
  for (int k = 0; k < SIZE; k++)
    copy[k] = ((const volatile unsigned char *)context)[k];
  for (int depth = 0; depth < 200 && AT(copy, RSP) <= stack; depth++) {
    if (AT(copy, RIP) == home)
      return AT(copy, RSP) == stack;
    u64 base, frame;
    void *data, *row = RtlLookupFunctionEntry(AT(copy, RIP), &base, 0);
    if (row) {
      RtlVirtualUnwind(0, base, AT(copy, RIP), row, copy, &data, &frame, 0);
    } else {
      // Only the running function can do without a row: it has no frame yet or no longer.
      if (depth != 0)
        return 0;
      AT(copy, RIP) = *(u64 *)AT(copy, RSP);
      AT(copy, RSP) += 8;
    }
  }
  return 0;
}

static long step(pointers *found) {
  if (found->exception->code != SINGLE_STEP)
    return 0;
  u32 *flags = (u32 *)(found->context + FLAGS);
  if (AT(found->context, RIP) == home) {
    *flags &= ~TRAP;
    return -1;
  }
  steps++;
  lost += !walks(found->context);
  *flags |= TRAP;
  return -1;
}

int main(void) {
  AddVectoredExceptionHandler(1, step);
  __asm__ volatile(
      "leaq 1f(%%rip), %%rax\n movq %%rax, %0\n movq %%rsp, %1\n"
      "movl $11, %%ebx\n movl $12, %%esi\n movl $13, %%edi\n movl $14, %%r12d\n"
      "movl $15, %%r13d\n movl $16, %%r14d\n movl $17, %%r15d\n"
      "movl $4, %%ecx\n pushfq\n orl $0x100, (%%rsp)\n popfq\n"
      "callq tetra_steps\n"
      "1: movl %%eax, %2\n"
      "imull $3, %%ebx, %%eax\n addl %%esi, %%eax\n imull $3, %%eax\n addl %%edi, %%eax\n"
      "imull $3, %%eax\n addl %%r12d, %%eax\n imull $3, %%eax\n addl %%r13d, %%eax\n"
      "imull $3, %%eax\n addl %%r14d, %%eax\n imull $3, %%eax\n addl %%r15d, %%eax\n"
      "movl %%eax, %3\n"
      : "=m"(home), "=m"(stack), "=m"(answer), "=m"(kept)
      :
      : "rax", "rbx", "rcx", "rdx", "rsi", "rdi", "r8", "r9", "r10", "r11", "r12", "r13", "r14",
        "r15", "xmm0", "xmm1", "xmm2", "xmm3", "xmm4", "xmm5", "memory", "cc");
  int whole = 11;
  for (int k = 12; k <= 17; k++)
    whole = whole * 3 + k;
  if (steps < 500)
    ExitProcess(2);
  if (lost)
    ExitProcess(100 + (lost > 99 ? 99 : lost));
  if (kept != whole)
    ExitProcess(3);
  ExitProcess(answer != tetra_steps(4));
}
