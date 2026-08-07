#include <stdarg.h>
#include <stddef.h>
#include <stdint.h>

typedef struct {
    size_t mapped_bytes;
    size_t requested_bytes;
	void *next_free;
} tetra_alloc_header;

static int tetra_errno_value;
static tetra_alloc_header *tetra_alloc_free_list;
static size_t tetra_alloc_retained_bytes;
static const size_t tetra_alloc_retained_limit = 4u * 1024u * 1024u;
static uint64_t tetra_alloc_total_count;
static uint64_t tetra_alloc_total_requested;
static uint64_t tetra_alloc_live_count;
static uint64_t tetra_alloc_live_requested;

static int32_t tetra_alloc_i32(uint64_t value) {
    return value > 0x7fffffffULL ? 0x7fffffff : (int32_t)value;
}

void tetra_surface_v2_allocator_snapshot(int32_t *out_words) {
    out_words[0] = tetra_alloc_i32(tetra_alloc_total_count);
    out_words[1] = tetra_alloc_i32(tetra_alloc_total_requested);
    out_words[2] = tetra_alloc_i32(tetra_alloc_live_count);
    out_words[3] = tetra_alloc_i32(tetra_alloc_live_requested);
}

/* FreeType's cmap validator uses setjmp/longjmp to reject malformed tables.
 * The pinned Linux runtime has no libc, so keep the SysV x86-64 callee-saved
 * state directly in the first eight words of jmp_buf. */
__attribute__((naked, returns_twice))
int _setjmp(void *environment) {
    __asm__ volatile(
        "movq %rbx, 0(%rdi)\n\t"
        "movq %rbp, 8(%rdi)\n\t"
        "movq %r12, 16(%rdi)\n\t"
        "movq %r13, 24(%rdi)\n\t"
        "movq %r14, 32(%rdi)\n\t"
        "movq %r15, 40(%rdi)\n\t"
        "leaq 8(%rsp), %rax\n\t"
        "movq %rax, 48(%rdi)\n\t"
        "movq (%rsp), %rax\n\t"
        "movq %rax, 56(%rdi)\n\t"
        "xorl %eax, %eax\n\t"
        "retq"
    );
}

__attribute__((naked, noreturn))
void longjmp(void *environment, int value) {
    __asm__ volatile(
        "movl %esi, %eax\n\t"
        "testl %eax, %eax\n\t"
        "jne 1f\n\t"
        "incl %eax\n"
        "1:\n\t"
        "movq 0(%rdi), %rbx\n\t"
        "movq 8(%rdi), %rbp\n\t"
        "movq 16(%rdi), %r12\n\t"
        "movq 24(%rdi), %r13\n\t"
        "movq 32(%rdi), %r14\n\t"
        "movq 40(%rdi), %r15\n\t"
        "movq 48(%rdi), %rsp\n\t"
        "jmpq *56(%rdi)"
    );
}

static size_t tetra_page_bytes(size_t bytes) {
    if (bytes > (size_t)-1 - 4095u) return 0;
    return (bytes + 4095u) & ~(size_t)4095u;
}

static long tetra_syscall_mmap(size_t bytes) {
    register long r10 __asm__("r10") = 0x22;
    register long r8 __asm__("r8") = -1;
    register long r9 __asm__("r9") = 0;
    long result;
    __asm__ volatile(
        "syscall"
        : "=a"(result)
        : "a"(9L), "D"(0L), "S"((long)bytes), "d"(3L),
          "r"(r10), "r"(r8), "r"(r9)
        : "rcx", "r11", "memory"
    );
    return result;
}

static long tetra_syscall_munmap(void *pointer, size_t bytes) {
    long result;
    __asm__ volatile(
        "syscall"
        : "=a"(result)
        : "a"(11L), "D"(pointer), "S"((long)bytes)
        : "rcx", "r11", "memory"
    );
    return result;
}

int *__errno_location(void) {
    return &tetra_errno_value;
}

void *memcpy(void *target, const void *source, size_t count) {
    uint8_t *out = (uint8_t *)target;
    const uint8_t *in = (const uint8_t *)source;
    for (size_t index = 0; index < count; ++index) out[index] = in[index];
    return target;
}

void *memmove(void *target, const void *source, size_t count) {
    uint8_t *out = (uint8_t *)target;
    const uint8_t *in = (const uint8_t *)source;
    if (out <= in || out >= in + count) {
        for (size_t index = 0; index < count; ++index) out[index] = in[index];
    } else {
        while (count > 0) {
            --count;
            out[count] = in[count];
        }
    }
    return target;
}

void *memset(void *target, int value, size_t count) {
    uint8_t *out = (uint8_t *)target;
    for (size_t index = 0; index < count; ++index) out[index] = (uint8_t)value;
    return target;
}

int memcmp(const void *left, const void *right, size_t count) {
    const uint8_t *a = (const uint8_t *)left;
    const uint8_t *b = (const uint8_t *)right;
    for (size_t index = 0; index < count; ++index) {
        if (a[index] != b[index]) return a[index] < b[index] ? -1 : 1;
    }
    return 0;
}

void *memchr(const void *data, int value, size_t count) {
    const uint8_t *bytes = (const uint8_t *)data;
    for (size_t index = 0; index < count; ++index) {
        if (bytes[index] == (uint8_t)value) return (void *)(bytes + index);
    }
    return NULL;
}

size_t strlen(const char *value) {
    size_t length = 0;
    while (value[length] != 0) ++length;
    return length;
}

int strcmp(const char *left, const char *right) {
    while (*left != 0 && *left == *right) { ++left; ++right; }
    return (unsigned char)*left - (unsigned char)*right;
}

int strncmp(const char *left, const char *right, size_t count) {
    for (size_t index = 0; index < count; ++index) {
        unsigned char a = (unsigned char)left[index];
        unsigned char b = (unsigned char)right[index];
        if (a != b || a == 0) return (int)a - (int)b;
    }
    return 0;
}

long strtol(const char *value, char **end, int base) {
    const unsigned char *origin = (const unsigned char *)value;
    const unsigned char *cursor = origin;
    const unsigned long long_max = (~0UL) >> 1;
    unsigned long limit;
    unsigned long result = 0;
    int negative = 0;
    int any = 0;
    int overflow = 0;

    if (base != 0 && (base < 2 || base > 36)) {
        tetra_errno_value = 22;
        if (end != NULL) *end = (char *)value;
        return 0;
    }
    while (*cursor == ' ' || *cursor == '\t' || *cursor == '\n' ||
           *cursor == '\r' || *cursor == '\f' || *cursor == '\v') {
        ++cursor;
    }
    if (*cursor == '+' || *cursor == '-') {
        negative = *cursor == '-';
        ++cursor;
    }
    if ((base == 0 || base == 16) && cursor[0] == '0' &&
        (cursor[1] == 'x' || cursor[1] == 'X')) {
        base = 16;
        cursor += 2;
    } else if (base == 0) {
        base = cursor[0] == '0' ? 8 : 10;
    }
    limit = negative ? long_max + 1UL : long_max;
    for (;;) {
        unsigned char ch = *cursor;
        unsigned int digit;
        if (ch >= '0' && ch <= '9') digit = (unsigned int)(ch - '0');
        else if (ch >= 'a' && ch <= 'z') digit = (unsigned int)(ch - 'a') + 10U;
        else if (ch >= 'A' && ch <= 'Z') digit = (unsigned int)(ch - 'A') + 10U;
        else break;
        if (digit >= (unsigned int)base) break;
        any = 1;
        if (result > (limit - digit) / (unsigned int)base) overflow = 1;
        else if (!overflow) result = result * (unsigned int)base + digit;
        ++cursor;
    }
    if (end != NULL) *end = (char *)(any ? cursor : origin);
    if (!any) return 0;
    if (overflow) {
        tetra_errno_value = 34;
        return negative ? (long)(-long_max - 1L) : (long)long_max;
    }
    if (negative && result == long_max + 1UL) return (long)(-long_max - 1L);
    return negative ? -(long)result : (long)result;
}

char *strcpy(char *target, const char *source) {
    char *out = target;
    do { *out++ = *source; } while (*source++ != 0);
    return target;
}

char *strncpy(char *target, const char *source, size_t count) {
    size_t index = 0;
    while (index < count && source[index] != 0) {
        target[index] = source[index];
        ++index;
    }
    while (index < count) target[index++] = 0;
    return target;
}

char *strcat(char *target, const char *source) {
    char *end = target + strlen(target);
    strcpy(end, source);
    return target;
}

char *strchr(const char *value, int needle) {
    char target = (char)needle;
    do {
        if (*value == target) return (char *)value;
    } while (*value++ != 0);
    return NULL;
}

char *strrchr(const char *value, int needle) {
    const char *match = NULL;
    char target = (char)needle;
    do {
        if (*value == target) match = value;
    } while (*value++ != 0);
    return (char *)match;
}

char *strstr(const char *value, const char *needle) {
    size_t length = strlen(needle);
    if (length == 0) return (char *)value;
    while (*value != 0) {
        if (strncmp(value, needle, length) == 0) return (char *)value;
        ++value;
    }
    return NULL;
}

void *malloc(size_t bytes) {
    if (bytes == 0) bytes = 1;
    if (bytes > (size_t)-1 - sizeof(tetra_alloc_header)) return NULL;
    size_t mapped = tetra_page_bytes(bytes + sizeof(tetra_alloc_header));
    if (mapped == 0) return NULL;
	tetra_alloc_header **best_link = NULL;
	tetra_alloc_header *best = NULL;
	for (tetra_alloc_header **link = &tetra_alloc_free_list; *link != NULL;
	     link = (tetra_alloc_header **)&(*link)->next_free) {
		tetra_alloc_header *candidate = *link;
		if (candidate->mapped_bytes >= mapped &&
		    (best == NULL || candidate->mapped_bytes < best->mapped_bytes)) {
			best = candidate;
			best_link = link;
			if (candidate->mapped_bytes == mapped) break;
		}
	}
	if (best != NULL) {
		*best_link = (tetra_alloc_header *)best->next_free;
		best->next_free = NULL;
		best->requested_bytes = bytes;
		if (tetra_alloc_retained_bytes >= best->mapped_bytes) {
			tetra_alloc_retained_bytes -= best->mapped_bytes;
		} else {
			tetra_alloc_retained_bytes = 0;
		}
		if (tetra_alloc_live_count != UINT64_MAX) tetra_alloc_live_count += 1;
		if (tetra_alloc_live_requested <= UINT64_MAX - bytes) tetra_alloc_live_requested += bytes;
		else tetra_alloc_live_requested = UINT64_MAX;
		return best + 1;
	}
    long raw = tetra_syscall_mmap(mapped);
    if (raw < 0) {
        tetra_errno_value = (int)-raw;
        return NULL;
    }
    tetra_alloc_header *header = (tetra_alloc_header *)raw;
    header->mapped_bytes = mapped;
    header->requested_bytes = bytes;
	header->next_free = NULL;
	if (tetra_alloc_total_count != UINT64_MAX) tetra_alloc_total_count += 1;
	if (tetra_alloc_total_requested <= UINT64_MAX - bytes) tetra_alloc_total_requested += bytes;
	else tetra_alloc_total_requested = UINT64_MAX;
	if (tetra_alloc_live_count != UINT64_MAX) tetra_alloc_live_count += 1;
	if (tetra_alloc_live_requested <= UINT64_MAX - bytes) tetra_alloc_live_requested += bytes;
	else tetra_alloc_live_requested = UINT64_MAX;
    return header + 1;
}

void free(void *pointer) {
    if (pointer == NULL) return;
    tetra_alloc_header *header = (tetra_alloc_header *)pointer - 1;
	if (tetra_alloc_live_count > 0) tetra_alloc_live_count -= 1;
	if (tetra_alloc_live_requested >= header->requested_bytes) {
		tetra_alloc_live_requested -= header->requested_bytes;
	} else {
		tetra_alloc_live_requested = 0;
	}
	if (header->mapped_bytes <= tetra_alloc_retained_limit - tetra_alloc_retained_bytes) {
		header->requested_bytes = 0;
		header->next_free = tetra_alloc_free_list;
		tetra_alloc_free_list = header;
		tetra_alloc_retained_bytes += header->mapped_bytes;
		return;
	}
	(void)tetra_syscall_munmap(header, header->mapped_bytes);
}

void *calloc(size_t count, size_t bytes) {
    if (count != 0 && bytes > (size_t)-1 / count) return NULL;
    size_t total = count * bytes;
    void *pointer = malloc(total);
    if (pointer != NULL) memset(pointer, 0, total);
    return pointer;
}

void *realloc(void *pointer, size_t bytes) {
    if (pointer == NULL) return malloc(bytes);
    if (bytes == 0) { free(pointer); return NULL; }
    tetra_alloc_header *old_header = (tetra_alloc_header *)pointer - 1;
    if (bytes <= old_header->requested_bytes) {
		size_t released = old_header->requested_bytes - bytes;
		if (tetra_alloc_live_requested >= released) tetra_alloc_live_requested -= released;
		else tetra_alloc_live_requested = 0;
        old_header->requested_bytes = bytes;
        return pointer;
    }
    void *replacement = malloc(bytes);
    if (replacement == NULL) return NULL;
    memcpy(replacement, pointer, old_header->requested_bytes);
    free(pointer);
    return replacement;
}

void qsort(void *base, size_t count, size_t size, int (*compare)(const void *, const void *)) {
    uint8_t *bytes = (uint8_t *)base;
    if (size == 0) return;
    for (size_t index = 1; index < count; ++index) {
        size_t cursor = index;
        while (cursor > 0) {
            uint8_t *left = bytes + (cursor - 1) * size;
            uint8_t *right = bytes + cursor * size;
            if (compare(left, right) <= 0) break;
            for (size_t byte = 0; byte < size; ++byte) {
                uint8_t temporary = left[byte];
                left[byte] = right[byte];
                right[byte] = temporary;
            }
            --cursor;
        }
    }
}

int abs(int value) { return value < 0 ? -value : value; }
float fabsf(float value) { return value < 0.0f ? -value : value; }
double fabs(double value) { return value < 0.0 ? -value : value; }
float floorf(float value) {
    int64_t integer = (int64_t)value;
    if ((float)integer > value) --integer;
    return (float)integer;
}
float ceilf(float value) {
    int64_t integer = (int64_t)value;
    if ((float)integer < value) ++integer;
    return (float)integer;
}

int vsnprintf(char *target, size_t capacity, const char *format, va_list args) {
    (void)format;
    (void)args;
    if (capacity > 0 && target != NULL) target[0] = 0;
    return 0;
}

int snprintf(char *target, size_t capacity, const char *format, ...) {
    va_list args;
    va_start(args, format);
    int result = vsnprintf(target, capacity, format, args);
    va_end(args);
    return result;
}

char *getenv(const char *name) { (void)name; return NULL; }
int open(const char *path, int flags, ...) { (void)path; (void)flags; tetra_errno_value = 38; return -1; }
int close(int file) { (void)file; tetra_errno_value = 38; return -1; }
long read(int file, void *buffer, unsigned long count) { (void)file; (void)buffer; (void)count; tetra_errno_value = 38; return -1; }
int fstat(int file, void *status) { (void)file; (void)status; tetra_errno_value = 38; return -1; }
int fcntl(int file, int operation, ...) { (void)file; (void)operation; tetra_errno_value = 38; return -1; }

void *mmap(void *address, size_t bytes, int protection, int flags, int file, long offset) {
    (void)address; (void)protection; (void)flags; (void)file; (void)offset;
    size_t mapped = tetra_page_bytes(bytes);
    long raw = mapped == 0 ? -12 : tetra_syscall_mmap(mapped);
    if (raw < 0) { tetra_errno_value = (int)-raw; return (void *)-1; }
    return (void *)raw;
}

int munmap(void *address, size_t bytes) {
    size_t mapped = tetra_page_bytes(bytes);
    long result = mapped == 0 ? -22 : tetra_syscall_munmap(address, mapped);
    if (result < 0) { tetra_errno_value = (int)-result; return -1; }
    return 0;
}
