typedef __UINT8_TYPE__ u8;
typedef __UINT16_TYPE__ u16;
typedef __UINT32_TYPE__ u32;
typedef __UINT64_TYPE__ u64;
typedef __INT32_TYPE__ i32;
typedef __INT64_TYPE__ i64;
typedef __UINTPTR_TYPE__ uptr;

#define PUBLIC __attribute__((visibility("default"), used, noinline))
#define HIDDEN __attribute__((visibility("hidden"), noinline))
#define ALIGN64 __attribute__((aligned(64)))

#define EXEC_OK 0u
#define EXEC_INVALID_ARGUMENT 1u
#define EXEC_INVALID_STATE 2u
#define EXEC_STALE_HANDLE 3u
#define EXEC_RESOURCE_EXHAUSTED 4u
#define EXEC_CANCELED 5u
#define EXEC_DOMAIN_CLOSED 7u
#define EXEC_WORKER_FAILED 8u
#define EXEC_ABI_MISMATCH 10u
#define EXEC_CORRUPT 11u
#define EXEC_BUSY 13u

#define SURFACE_ABI 1u
#define SURFACE_JOB_BYTES 256u
#define SURFACE_LANE_BYTES 128u
#define SURFACE_COMPLETION_BYTES 128u
#define SURFACE_MAX_LANES 4u
#define SURFACE_MAX_WORKERS 64u
#define SURFACE_OWNER_ROWS 14u
#define SURFACE_SCRATCH_LIMIT 8388608ull

#define RUNTIME_GLOBAL_BINDING_OFFSET 12681408ull
#define RUNTIME_GLOBAL_LOCAL_OFFSET 12693696ull
#define RUNTIME_GLOBAL_OWNER_MAPPING_OFFSET 96ull
#define RUNTIME_OWNER_ROW_BYTES 64ull
#define PROCESS_ROOT_DOMAIN_HANDLE 0x0000000100000001ull
#define PROCESS_ROOT_AUTHORITY_HANDLE 0x0000000100000001ull

#define SYS_MMAP 9
#define SYS_MPROTECT 10
#define SYS_MUNMAP 11
#define SYS_EXIT 60
#define SYS_FUTEX 202
#define SYS_EXIT_GROUP 231
#define SYS_CLONE3 435
#define FUTEX_WAIT 0
#define FUTEX_WAIT_PRIVATE 128
#define FUTEX_WAKE_PRIVATE 129

#define PROT_NONE 0
#define PROT_READ_WRITE 3
#define MAP_PRIVATE_ANONYMOUS 0x22
#define PAGE_BYTES 4096ull
#define CPU_STACK_BYTES 2097152ull
#define CPU_STACK_MAPPING_BYTES (CPU_STACK_BYTES + 2ull * PAGE_BYTES)
#define CLONE_FLAGS 0x01bd0f00ull

typedef struct {
    u32 abi_version;
    u32 struct_bytes;
    u32 configured_cpu_cap;
    u32 enabled_domain_flags;
    u32 ticket_capacity;
    u32 blocking_queue_capacity;
    u32 reactor_capacity;
    u32 actor_deque_capacity;
    u32 actor_injection_capacity;
    u32 surface_lane_capacity;
    u8 reserved[24];
} ExecConfig;

typedef struct {
    u32 abi_version;
    u32 struct_bytes;
    u32 kind;
    u32 flags;
    u32 max_inflight;
    u32 lane_limit;
    u64 resource_budget;
    u64 owner_generation;
    u8 contract_digest[32];
    u8 reserved[8];
} ExecDomainConfig;

typedef struct {
    u32 abi_version;
    u32 header_bytes;
    u32 entry_id;
    u32 flags;
    u64 domain_handle;
    u64 descriptor_generation;
    u8 descriptor_digest[32];
    u64 payload_ptr;
    u64 payload_bytes;
    u64 result_ptr;
    u32 lane_count;
    u32 reserved;
} ExecJobHeader;

typedef struct {
    u32 abi_version;
    u32 struct_bytes;
    i32 status;
    u32 detail;
    u32 first_error_lane;
    u32 completed_lanes;
    u32 submitted_lanes;
    u32 canceled_lanes;
    u64 ticket_handle;
    u64 descriptor_generation;
    u8 reserved[16];
} ExecResult;

typedef struct ALIGN64 {
    u32 abi_version;
    u32 struct_bytes;
    volatile u32 state;
    u32 kind;
    u64 lifecycle_flags;
    u64 physical_id;
    u64 kernel_handle;
    u64 memrt_tls_base;
    u64 allocator_shard;
    u64 worker_local_ptr;
    u64 default_domain;
    u64 explicit_domain_policy;
    u8 memory_digest[32];
    u8 maintenance_digest[32];
    u8 kernel_digest[32];
    u64 memrt_route_handle;
    u8 reserved[8];
} WorkerBinding;

typedef struct ALIGN64 {
    u64 self;
    u64 runtime_global;
    u64 binding_ptr;
    u64 physical_id;
    u64 scheduler_rsp;
    u64 current_actor;
    u64 local_queue;
    u64 allocator_shard;
    volatile u64 park_epoch;
    volatile u32 state_flags;
    u32 abi_version;
    u32 struct_bytes;
    u32 reserved0;
    u64 default_domain;
    u64 scratch_base;
    u64 scratch_bytes;
    u64 handoff_actor;
    u64 handoff_lifecycle_word;
    u32 handoff_action;
    u32 reserved1;
    volatile u64 handoff_epoch;
    u64 handoff_payload_ptr;
    u64 handoff_payload_bytes;
    u64 handoff_completion_word;
    u64 remote_publisher_route;
    u64 shadow_context_ptr;
    u64 shadow_context_generation;
} WorkerLocal;

typedef struct {
    u32 abi_version;
    u32 start_bytes;
    u32 class_id;
    u32 shadow_row_index;
    u64 activation_generation;
    u64 shadow_context_ptr;
    u64 shadow_context_generation;
    u64 worker_local_ptr;
    u64 normal_stack_base;
    u64 normal_stack_size;
} KernelThreadStart;

typedef struct ALIGN64 {
    u32 abi_version;
    u32 struct_bytes;
    u64 generation;
    u8 descriptor_digest[32];
    u8 plan_digest[32];
    u64 topology_generation;
    u64 domain_handle;
    u32 batch_id;
    u32 terminal_pass_id;
    u32 entry_id;
    u32 lane_count;
    u64 plan_ptr;
    u64 plan_bytes;
    u64 lane_views_ptr;
    u64 lane_views_bytes;
    u64 completions_ptr;
    u64 completions_bytes;
    u64 cancel_ptr;
    u64 cancel_generation;
    u64 cache_snapshot_generation;
    u32 flags;
    u32 reserved;
    u8 immutable_digest[32];
    u8 nested_digest[32];
} SurfaceBatchJob;

typedef struct ALIGN64 {
    u32 abi_version;
    u32 struct_bytes;
    u64 generation;
    u32 batch_id;
    u32 lane_id;
    u32 first_node;
    u32 node_count;
    u64 plan_ptr;
    u64 plan_bytes;
    u64 immutable_ptr;
    u64 immutable_bytes;
    u64 cache_ptr;
    u64 cache_bytes;
    u64 scratch_ptr;
    u64 scratch_bytes;
    u64 output_ptr;
    u64 output_bytes;
    u64 completion_ptr;
    u32 required_worker_id;
    u32 reserved;
} SurfaceLaneView;

typedef struct ALIGN64 {
    u32 abi_version;
    u32 struct_bytes;
    u64 generation;
    u32 batch_id;
    u32 lane_id;
    volatile u32 state;
    i32 status;
    u32 detail;
    u32 flags;
    u32 completed_nodes;
    u32 cursor_node;
    u32 cursor_pixel;
    u32 slice_count;
    u64 written_bytes;
    u8 output_digest[32];
    u32 diagnostic_id;
    u32 executing_worker_id;
    u64 continuation_epoch;
    u8 reserved[16];
} SurfaceCompletion;

typedef struct {
    u32 abi_version;
    u32 descriptor_bytes;
    u32 resolver_class;
    u32 owner_kind_mask;
    u64 arena_base;
    u64 arena_generation;
    u32 arena_bytes;
    u32 row_bytes;
    u32 row_count;
    u32 state_offset;
    u32 generation_offset;
    u32 domain_offset;
    u32 authority_offset;
    u32 resolver_profile;
    u8 layout_digest[32];
} TypedOwnerDescriptor;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 ordinal;
    u64 generation;
    u64 render_domain;
    u64 render_authority;
    u64 text_domain;
    u64 text_authority;
    u64 registry_handle;
    u64 registry_generation;
} SurfaceOwnerRow;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 ordinal;
    u64 generation;
    u64 domain;
    u64 authority;
    u8 contract_digest[32];
} RuntimeOwnerRow;

typedef struct {
    u64 status;
    u64 value;
} ReturnPair;

typedef struct {
    u64 flags;
    u64 pidfd;
    u64 child_tid;
    u64 parent_tid;
    u64 exit_signal;
    u64 stack;
    u64 stack_size;
    u64 tls;
    u64 set_tid;
    u64 set_tid_size;
    u64 cgroup;
} CloneArgs;

typedef struct {
    u32 entry_id;
    u32 kind;
    u8 digest[32];
    u32 max_lanes;
} RegistryEntry;

typedef struct {
    u64 mapping_base;
    u64 mapping_bytes;
    u64 usable_base;
    u64 usable_bytes;
} SurfaceLaneMapping;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 generation;
    u64 handle;
    u32 lane_limit;
    u32 owner_row;
    volatile u32 live_batches;
    u32 retained_lanes;
    SurfaceLaneMapping lane_mappings[SURFACE_MAX_LANES];
} SurfaceDomain;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 generation;
    u64 handle;
    ExecJobHeader header;
    SurfaceBatchJob *job;
    SurfaceDomain *domain;
    volatile u32 terminal_lanes;
    volatile u32 first_error_lane;
    volatile u32 cancel_reason;
    u32 reserved;
    u64 immutable_ptr;
    u64 immutable_bytes;
    u8 immutable_digest[32];
} SurfaceBatch;

typedef struct ALIGN64 {
    u32 worker_id;
    u32 slot_index;
    volatile u32 child_tid;
    volatile u32 parent_tid;
    u64 stack_mapping;
    u64 stack_mapping_bytes;
    u64 tls_base;
    KernelThreadStart start;
    CloneArgs clone_args;
    u64 proof_scratch[4];
} SurfaceWorker;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 cpu_cap;
    u32 lane_cap;
    volatile u32 shutdown;
    volatile u32 epoch;
    u32 registry_count;
    u32 surface_entry_count;
    u32 started_workers;
    u64 runtime_global;
    u64 registry_ptr;
    u64 registry_bytes;
    u64 surface_arena;
    u64 process_domain;
    u64 process_authority;
    u64 runtime_surface_domain;
    u64 runtime_surface_authority;
    RegistryEntry registry[64];
    SurfaceDomain domains[SURFACE_OWNER_ROWS];
    SurfaceBatch batch;
    SurfaceWorker workers[SURFACE_MAX_WORKERS];
} SurfaceState;

_Static_assert(sizeof(ExecConfig) == 64, "ExecConfig size");
_Static_assert(sizeof(ExecDomainConfig) == 80, "ExecDomainConfig size");
_Static_assert(sizeof(ExecJobHeader) == 96, "ExecJobHeader size");
_Static_assert(sizeof(ExecResult) == 64, "ExecResult size");
_Static_assert(sizeof(WorkerBinding) == 192, "WorkerBinding size");
_Static_assert(sizeof(WorkerLocal) == 192, "WorkerLocal size");
_Static_assert(sizeof(KernelThreadStart) == 64, "KernelThreadStart size");
_Static_assert(sizeof(SurfaceBatchJob) == 256, "SurfaceBatchJob size");
_Static_assert(sizeof(SurfaceLaneView) == 128, "SurfaceLaneView size");
_Static_assert(sizeof(SurfaceCompletion) == 128, "SurfaceCompletion size");
_Static_assert(sizeof(TypedOwnerDescriptor) == 96, "TypedOwnerDescriptor size");
_Static_assert(sizeof(SurfaceOwnerRow) == 64, "SurfaceOwnerRow size");
_Static_assert(sizeof(RuntimeOwnerRow) == 64, "RuntimeOwnerRow size");
_Static_assert(sizeof(CloneArgs) == 88, "CloneArgs size");

extern ReturnPair __tetra_memory_worker_attach_v2(u64, u64, void *, u64, u64);
extern u64 __tetra_memory_worker_detach_v2(u64, u64);
extern u64 __tetra_memory_domain_open_v2(u64, u64, u64, u64, u64, u64, u64, void *);
extern u64 __tetra_memory_domain_close_v2(u64, u64, u64, u64, u64);
extern u64 __tetra_memrt_typed_owner_bind_v1(void *, u64);
extern u64 __tetra_exec_v1_dispatch(u64, void *, u64, u64, void *);
extern void __tetra_exec_surface_first_child_v1(void);

static SurfaceState surface_state;

static const u8 typed_owner_layout_digest[32] = {
    0x2d, 0xc4, 0xba, 0x34, 0xe8, 0xa9, 0x1e, 0x8e,
    0xe9, 0xbd, 0x37, 0x76, 0xa7, 0x2e, 0x08, 0x57,
    0x76, 0x96, 0xee, 0x5c, 0xee, 0x88, 0xed, 0x25,
    0x44, 0x7a, 0x65, 0xa5, 0x7e, 0xc0, 0x44, 0xd8,
};

static const u8 runtime_surface_digest[32] = {
    0x5f, 0xc4, 0x32, 0xfe, 0x61, 0x25, 0xa0, 0x06,
    0x8c, 0xf5, 0x1f, 0x89, 0xc1, 0x1c, 0x95, 0xf1,
    0x8f, 0x6c, 0x4d, 0xbf, 0x46, 0x2e, 0x96, 0x3b,
    0xc3, 0x7e, 0xb6, 0xb0, 0xdb, 0x6a, 0xd1, 0xad,
};

static const u8 surface_descriptor_digest[32] = {
    0x58, 0xec, 0x85, 0xcd, 0xab, 0x3a, 0x7c, 0x34,
    0x7f, 0xc2, 0x5d, 0xe0, 0x4c, 0x6c, 0xcf, 0xba,
    0xf1, 0x2e, 0xed, 0x08, 0x5e, 0x6a, 0x15, 0xbf,
    0x0e, 0x74, 0xe2, 0xf2, 0xbc, 0xca, 0xb3, 0xa2,
};

static inline u32 load32(const volatile u32 *value) {
    return __atomic_load_n(value, __ATOMIC_ACQUIRE);
}

static inline void store32(volatile u32 *target, u32 value) {
    __atomic_store_n(target, value, __ATOMIC_RELEASE);
}

static inline u32 add32(volatile u32 *target, u32 value) {
    return __atomic_add_fetch(target, value, __ATOMIC_ACQ_REL);
}

static inline int cas32(volatile u32 *target, u32 *expected, u32 value) {
    return __atomic_compare_exchange_n(target, expected, value, 0, __ATOMIC_ACQ_REL, __ATOMIC_ACQUIRE);
}

static void bytes_zero(void *pointer, u64 bytes) {
    u8 *out = (u8 *)pointer;
    for (u64 index = 0; index < bytes; ++index) {
        out[index] = 0;
    }
}

static void bytes_copy(void *destination, const void *source, u64 bytes) {
    u8 *out = (u8 *)destination;
    const u8 *in = (const u8 *)source;
    for (u64 index = 0; index < bytes; ++index) {
        out[index] = in[index];
    }
}

static int bytes_equal(const void *first, const void *second, u64 bytes) {
    const u8 *a = (const u8 *)first;
    const u8 *b = (const u8 *)second;
    u8 difference = 0;
    for (u64 index = 0; index < bytes; ++index) {
        difference |= a[index] ^ b[index];
    }
    return difference == 0;
}

static int bytes_are_zero(const void *pointer, u64 bytes) {
    const u8 *value = (const u8 *)pointer;
    u8 combined = 0;
    for (u64 index = 0; index < bytes; ++index) {
        combined |= value[index];
    }
    return combined == 0;
}

static long syscall6(long number, long a1, long a2, long a3, long a4, long a5, long a6) {
    register long rax __asm__("rax") = number;
    register long r10 __asm__("r10") = a4;
    register long r8 __asm__("r8") = a5;
    register long r9 __asm__("r9") = a6;
    __asm__ volatile("syscall"
                     : "+a"(rax)
                     : "D"(a1), "S"(a2), "d"(a3), "r"(r10), "r"(r8), "r"(r9)
                     : "rcx", "r11", "memory");
    return rax;
}

static int syscall_failed(long value) {
    return value < 0 && value >= -4095;
}

static void fatal70(void) {
    syscall6(SYS_EXIT_GROUP, 70, 0, 0, 0, 0, 0);
    for (;;) {
        __asm__ volatile("ud2");
    }
}

static int futex_wait(volatile u32 *word, u32 expected) {
    long result = syscall6(SYS_FUTEX, (long)word, FUTEX_WAIT_PRIVATE, expected, 0, 0, 0);
    return result == 0 || result == -11 || result == -4;
}

static int futex_wait_clear_tid(volatile u32 *word, u32 expected) {
    long result = syscall6(SYS_FUTEX, (long)word, FUTEX_WAIT, expected, 0, 0, 0);
    return result == 0 || result == -11 || result == -4;
}

static void futex_wake_all(volatile u32 *word) {
    (void)syscall6(SYS_FUTEX, (long)word, FUTEX_WAKE_PRIVATE, 0x7fffffff, 0, 0, 0);
}

static void *map_read_write(u64 bytes) {
    long result = syscall6(SYS_MMAP, 0, (long)bytes, PROT_READ_WRITE,
                           MAP_PRIVATE_ANONYMOUS, -1, 0);
    if (syscall_failed(result) || result == 0 || ((u64)result & (PAGE_BYTES - 1)) != 0) {
        return (void *)0;
    }
    return (void *)(uptr)result;
}

static int unmap(void *base, u64 bytes) {
    return syscall6(SYS_MUNMAP, (long)base, (long)bytes, 0, 0, 0, 0) == 0;
}

static void *map_guarded_stack(void **mapping_out) {
    void *mapping = map_read_write(CPU_STACK_MAPPING_BYTES);
    if (mapping == (void *)0) {
        return (void *)0;
    }
    u8 *bytes = (u8 *)mapping;
    if (syscall6(SYS_MPROTECT, (long)bytes, PAGE_BYTES, PROT_NONE, 0, 0, 0) != 0 ||
        syscall6(SYS_MPROTECT, (long)(bytes + PAGE_BYTES + CPU_STACK_BYTES), PAGE_BYTES,
                 PROT_NONE, 0, 0, 0) != 0) {
        (void)unmap(mapping, CPU_STACK_MAPPING_BYTES);
        return (void *)0;
    }
    *mapping_out = mapping;
    return bytes + PAGE_BYTES;
}

static int align_page(u64 bytes, u64 *out) {
    if (bytes == 0 || bytes > 0x7fffffffffffffffull - (PAGE_BYTES - 1ull)) {
        return 0;
    }
    *out = (bytes + PAGE_BYTES - 1ull) & ~(PAGE_BYTES - 1ull);
    return *out != 0;
}

static void *map_guarded_lane(u64 usable_bytes, void **mapping_out,
                              u64 *mapping_bytes_out, u64 *rounded_bytes_out) {
    u64 rounded = 0;
    if (!align_page(usable_bytes, &rounded) ||
        rounded > 0x7fffffffffffffffull - 2ull * PAGE_BYTES) {
        return (void *)0;
    }
    u64 mapping_bytes = rounded + 2ull * PAGE_BYTES;
    void *mapping = map_read_write(mapping_bytes);
    if (mapping == (void *)0) {
        return (void *)0;
    }
    u8 *bytes = (u8 *)mapping;
    if (syscall6(SYS_MPROTECT, (long)bytes, PAGE_BYTES, PROT_NONE, 0, 0, 0) != 0 ||
        syscall6(SYS_MPROTECT, (long)(bytes + PAGE_BYTES + rounded), PAGE_BYTES,
                 PROT_NONE, 0, 0, 0) != 0) {
        (void)unmap(mapping, mapping_bytes);
        return (void *)0;
    }
    *mapping_out = mapping;
    *mapping_bytes_out = mapping_bytes;
    *rounded_bytes_out = rounded;
    return bytes + PAGE_BYTES;
}

static u32 rotate_right(u32 value, u32 bits) {
    return (value >> bits) | (value << (32u - bits));
}

static u32 read_be32(const u8 *value) {
    return ((u32)value[0] << 24) | ((u32)value[1] << 16) |
           ((u32)value[2] << 8) | (u32)value[3];
}

static void write_be32(u8 *out, u32 value) {
    out[0] = (u8)(value >> 24);
    out[1] = (u8)(value >> 16);
    out[2] = (u8)(value >> 8);
    out[3] = (u8)value;
}

static void sha256_block(u32 state[8], const u8 block[64]) {
    static const u32 constants[64] = {
        0x428a2f98u, 0x71374491u, 0xb5c0fbcfu, 0xe9b5dba5u,
        0x3956c25bu, 0x59f111f1u, 0x923f82a4u, 0xab1c5ed5u,
        0xd807aa98u, 0x12835b01u, 0x243185beu, 0x550c7dc3u,
        0x72be5d74u, 0x80deb1feu, 0x9bdc06a7u, 0xc19bf174u,
        0xe49b69c1u, 0xefbe4786u, 0x0fc19dc6u, 0x240ca1ccu,
        0x2de92c6fu, 0x4a7484aau, 0x5cb0a9dcu, 0x76f988dau,
        0x983e5152u, 0xa831c66du, 0xb00327c8u, 0xbf597fc7u,
        0xc6e00bf3u, 0xd5a79147u, 0x06ca6351u, 0x14292967u,
        0x27b70a85u, 0x2e1b2138u, 0x4d2c6dfcu, 0x53380d13u,
        0x650a7354u, 0x766a0abbu, 0x81c2c92eu, 0x92722c85u,
        0xa2bfe8a1u, 0xa81a664bu, 0xc24b8b70u, 0xc76c51a3u,
        0xd192e819u, 0xd6990624u, 0xf40e3585u, 0x106aa070u,
        0x19a4c116u, 0x1e376c08u, 0x2748774cu, 0x34b0bcb5u,
        0x391c0cb3u, 0x4ed8aa4au, 0x5b9cca4fu, 0x682e6ff3u,
        0x748f82eeu, 0x78a5636fu, 0x84c87814u, 0x8cc70208u,
        0x90befffau, 0xa4506cebu, 0xbef9a3f7u, 0xc67178f2u,
    };
    u32 words[64];
    for (u32 index = 0; index < 16; ++index) {
        words[index] = read_be32(block + index * 4u);
    }
    for (u32 index = 16; index < 64; ++index) {
        u32 first = rotate_right(words[index - 15], 7) ^ rotate_right(words[index - 15], 18) ^
                    (words[index - 15] >> 3);
        u32 second = rotate_right(words[index - 2], 17) ^ rotate_right(words[index - 2], 19) ^
                     (words[index - 2] >> 10);
        words[index] = words[index - 16] + first + words[index - 7] + second;
    }
    u32 a = state[0], b = state[1], c = state[2], d = state[3];
    u32 e = state[4], f = state[5], g = state[6], h = state[7];
    for (u32 index = 0; index < 64; ++index) {
        u32 sum1 = rotate_right(e, 6) ^ rotate_right(e, 11) ^ rotate_right(e, 25);
        u32 choice = (e & f) ^ ((~e) & g);
        u32 first = h + sum1 + choice + constants[index] + words[index];
        u32 sum0 = rotate_right(a, 2) ^ rotate_right(a, 13) ^ rotate_right(a, 22);
        u32 majority = (a & b) ^ (a & c) ^ (b & c);
        u32 second = sum0 + majority;
        h = g;
        g = f;
        f = e;
        e = d + first;
        d = c;
        c = b;
        b = a;
        a = first + second;
    }
    state[0] += a;
    state[1] += b;
    state[2] += c;
    state[3] += d;
    state[4] += e;
    state[5] += f;
    state[6] += g;
    state[7] += h;
}

static void sha256(const void *pointer, u64 bytes, u8 out[32]) {
    u32 state[8] = {
        0x6a09e667u, 0xbb67ae85u, 0x3c6ef372u, 0xa54ff53au,
        0x510e527fu, 0x9b05688cu, 0x1f83d9abu, 0x5be0cd19u,
    };
    const u8 *input = (const u8 *)pointer;
    while (bytes >= 64) {
        sha256_block(state, input);
        input += 64;
        bytes -= 64;
    }
    u8 tail[128];
    bytes_zero(tail, sizeof(tail));
    bytes_copy(tail, input, bytes);
    tail[bytes] = 0x80;
    u64 total_tail = bytes < 56 ? 64 : 128;
    u64 total_bits = ((u64)(input - (const u8 *)pointer) + bytes) * 8ull;
    for (u32 index = 0; index < 8; ++index) {
        tail[total_tail - 1u - index] = (u8)(total_bits >> (index * 8u));
    }
    sha256_block(state, tail);
    if (total_tail == 128) {
        sha256_block(state, tail + 64);
    }
    for (u32 index = 0; index < 8; ++index) {
        write_be32(out + index * 4u, state[index]);
    }
}

static int hex_value(u8 value, u8 *out) {
    if (value >= '0' && value <= '9') {
        *out = value - '0';
        return 1;
    }
    if (value >= 'a' && value <= 'f') {
        *out = value - 'a' + 10u;
        return 1;
    }
    return 0;
}

static int consume_literal(const u8 *raw, u64 bytes, u64 *at, const char *literal) {
    for (u64 index = 0; literal[index] != 0; ++index) {
        if (*at >= bytes || raw[*at] != (u8)literal[index]) {
            return 0;
        }
        ++*at;
    }
    return 1;
}

static int parse_registry(const u8 *raw, u64 bytes) {
    if (raw == (const u8 *)0 || bytes == 0 || raw[bytes - 1] != '\n') {
        return 0;
    }
    u64 at = 0;
    if (!consume_literal(raw, bytes, &at, "tetra.exec.program-dispatch-registry.v1\nentry_count|")) {
        return 0;
    }
    u32 count = 0;
    u32 digits = 0;
    while (at < bytes && raw[at] >= '0' && raw[at] <= '9') {
        if (count > 429496729u) {
            return 0;
        }
        count = count * 10u + (u32)(raw[at++] - '0');
        ++digits;
    }
    if (digits == 0 || count == 0 || count > 64 || at >= bytes || raw[at++] != '\n') {
        return 0;
    }
    u32 previous = 0;
    u32 surface_count = 0;
    for (u32 row = 0; row < count; ++row) {
        if (!consume_literal(raw, bytes, &at, "entry|")) {
            return 0;
        }
        u32 entry_id = 0;
        for (u32 index = 0; index < 8; ++index) {
            u8 nibble = 0;
            if (at >= bytes || !hex_value(raw[at++], &nibble)) {
                return 0;
            }
            entry_id = (entry_id << 4) | nibble;
        }
        if (entry_id == 0 || entry_id <= previous || at >= bytes || raw[at++] != '|') {
            return 0;
        }
        previous = entry_id;
        if (at >= bytes || (raw[at] != '1' && raw[at] != '2')) {
            return 0;
        }
        u32 kind = (u32)(raw[at++] - '0');
        if (at >= bytes || raw[at++] != '|') {
            return 0;
        }
        RegistryEntry entry;
        bytes_zero(&entry, sizeof(entry));
        entry.entry_id = entry_id;
        entry.kind = kind;
        for (u32 index = 0; index < 32; ++index) {
            u8 high = 0, low = 0;
            if (at + 1 >= bytes || !hex_value(raw[at++], &high) || !hex_value(raw[at++], &low)) {
                return 0;
            }
            entry.digest[index] = (u8)((high << 4) | low);
        }
        if (!consume_literal(raw, bytes, &at, "|lanes=")) {
            return 0;
        }
        if (at >= bytes || raw[at] < '1' || raw[at] > '4') {
            return 0;
        }
        entry.max_lanes = (u32)(raw[at++] - '0');
        if (at >= bytes || raw[at++] != '\n') {
            return 0;
        }
        if (kind == 1) {
            if (entry.entry_id != surface_count + 1u || entry.max_lanes != SURFACE_MAX_LANES ||
                !bytes_equal(entry.digest, surface_descriptor_digest, 32)) {
                return 0;
            }
            ++surface_count;
        } else if (entry.entry_id < 0x1000u || entry.entry_id > 0x1fffu ||
                   entry.max_lanes != 1) {
            return 0;
        }
        surface_state.registry[row] = entry;
    }
    if (at != bytes || surface_count != 3) {
        return 0;
    }
    surface_state.registry_count = count;
    surface_state.surface_entry_count = surface_count;
    return 1;
}

static RegistryEntry *find_surface_entry(u32 entry_id) {
    for (u32 index = 0; index < surface_state.registry_count; ++index) {
        RegistryEntry *entry = &surface_state.registry[index];
        if (entry->entry_id == entry_id && entry->kind == 1) {
            return entry;
        }
    }
    return (RegistryEntry *)0;
}

static WorkerBinding *worker_binding(u32 slot) {
    return (WorkerBinding *)(uptr)(surface_state.runtime_global +
                                   RUNTIME_GLOBAL_BINDING_OFFSET + (u64)slot * 192ull);
}

static WorkerLocal *worker_local(u32 slot) {
    return (WorkerLocal *)(uptr)(surface_state.runtime_global +
                                 RUNTIME_GLOBAL_LOCAL_OFFSET + (u64)slot * 192ull);
}

static u64 load_u64(u64 base, u64 offset) {
    return *(const u64 *)(uptr)(base + offset);
}

static void fill_typed_owner_descriptor(TypedOwnerDescriptor *descriptor, u32 resolver_class,
                                        u32 owner_mask, u32 domain_offset,
                                        u32 authority_offset, u32 profile) {
    bytes_zero(descriptor, sizeof(*descriptor));
    descriptor->abi_version = 2;
    descriptor->descriptor_bytes = 96;
    descriptor->resolver_class = resolver_class;
    descriptor->owner_kind_mask = owner_mask;
    descriptor->arena_base = surface_state.surface_arena;
    descriptor->arena_generation = 1;
    descriptor->arena_bytes = 896;
    descriptor->row_bytes = 64;
    descriptor->row_count = 14;
    descriptor->state_offset = 0;
    descriptor->generation_offset = 8;
    descriptor->domain_offset = domain_offset;
    descriptor->authority_offset = authority_offset;
    descriptor->resolver_profile = profile;
    bytes_copy(descriptor->layout_digest, typed_owner_layout_digest, 32);
}

static int bootstrap_memory_domains(void) {
    surface_state.process_domain = PROCESS_ROOT_DOMAIN_HANDLE;
    surface_state.process_authority = PROCESS_ROOT_AUTHORITY_HANDLE;
    u64 runtime_mapping = load_u64(surface_state.runtime_global,
                                   RUNTIME_GLOBAL_OWNER_MAPPING_OFFSET);
    if (surface_state.process_domain == 0 || surface_state.process_authority == 0 ||
        runtime_mapping == 0 || (runtime_mapping & (PAGE_BYTES - 1)) != 0) {
        fatal70();
    }
    void *arena = map_read_write(PAGE_BYTES);
    if (arena == (void *)0) {
        fatal70();
    }
    surface_state.surface_arena = (u64)(uptr)arena;
    SurfaceOwnerRow *rows = (SurfaceOwnerRow *)arena;
    for (u32 index = 0; index < SURFACE_OWNER_ROWS; ++index) {
        rows[index].ordinal = index;
    }
    TypedOwnerDescriptor render_descriptor ALIGN64;
    TypedOwnerDescriptor text_descriptor ALIGN64;
    fill_typed_owner_descriptor(&render_descriptor, 5, 0x40, 16, 24, 5);
    fill_typed_owner_descriptor(&text_descriptor, 6, 0x80, 32, 40, 6);
    if (__tetra_memrt_typed_owner_bind_v1(&render_descriptor, 96) != 0) {
        fatal70();
    }
    if (__tetra_memrt_typed_owner_bind_v1(&text_descriptor, 96) != 0) {
        fatal70();
    }
    RuntimeOwnerRow *runtime_row = (RuntimeOwnerRow *)(uptr)(runtime_mapping + RUNTIME_OWNER_ROW_BYTES);
    if (load32(&runtime_row->state) != 0 || runtime_row->ordinal != 1 ||
        !bytes_are_zero((const u8 *)runtime_row + 8, 56)) {
        fatal70();
    }
    runtime_row->generation = 1;
    bytes_copy(runtime_row->contract_digest, runtime_surface_digest, 32);
    store32(&runtime_row->state, 1);
    u64 runtime_pair[2] ALIGN64 = {0, 0};
    u64 runtime_status = __tetra_memory_domain_open_v2(
        surface_state.process_domain, surface_state.process_authority,
        6, 6, 2, 1, 268435456ull, runtime_pair);
    if (runtime_status != 0) {
        fatal70();
    }
    if (runtime_pair[0] == 0 || runtime_pair[1] == 0) {
        fatal70();
    }
    runtime_row->domain = runtime_pair[0];
    runtime_row->authority = runtime_pair[1];
    store32(&runtime_row->state, 2);
    surface_state.runtime_surface_domain = runtime_pair[0];
    surface_state.runtime_surface_authority = runtime_pair[1];

    for (u32 index = 0; index < SURFACE_OWNER_ROWS; ++index) {
        SurfaceOwnerRow *row = &rows[index];
        row->generation = 1;
        row->registry_handle = (u64)index + 1ull;
        row->registry_generation = 1;
        store32(&row->state, 1);
        u64 render_pair[2] ALIGN64 = {0, 0};
        if (__tetra_memory_domain_open_v2(surface_state.process_domain,
                                          surface_state.process_authority,
                                          7, 7, (u64)index + 1ull, 1,
                                          176160768ull, render_pair) != 0 ||
            render_pair[0] == 0 || render_pair[1] == 0) {
            fatal70();
        }
        row->render_domain = render_pair[0];
        row->render_authority = render_pair[1];
        u64 text_pair[2] ALIGN64 = {0, 0};
        if (__tetra_memory_domain_open_v2(surface_state.process_domain,
                                          surface_state.process_authority,
                                          8, 8, (u64)index + 1ull, 1,
                                          100663296ull, text_pair) != 0 ||
            text_pair[0] == 0 || text_pair[1] == 0) {
            fatal70();
        }
        row->text_domain = text_pair[0];
        row->text_authority = text_pair[1];
        store32(&row->state, 2);
    }
    return 1;
}

static int close_memory_domains(void) {
    SurfaceOwnerRow *rows = (SurfaceOwnerRow *)(uptr)surface_state.surface_arena;
    if (rows == (SurfaceOwnerRow *)0) {
        return 0;
    }
    for (u32 reverse = SURFACE_OWNER_ROWS; reverse != 0; --reverse) {
        u32 index = reverse - 1;
        SurfaceOwnerRow *row = &rows[index];
        u32 expected = 2;
        if (!cas32(&row->state, &expected, 3)) {
            return 0;
        }
        if (__tetra_memory_domain_close_v2(row->text_domain, row->text_authority,
                                           8, (u64)index + 1ull, 1) != 0) {
            return 0;
        }
        row->text_domain = 0;
        row->text_authority = 0;
        if (__tetra_memory_domain_close_v2(row->render_domain, row->render_authority,
                                           7, (u64)index + 1ull, 1) != 0) {
            return 0;
        }
        bytes_zero(row, sizeof(*row));
        row->ordinal = index;
    }
    u64 runtime_mapping = load_u64(surface_state.runtime_global,
                                   RUNTIME_GLOBAL_OWNER_MAPPING_OFFSET);
    RuntimeOwnerRow *runtime_row = (RuntimeOwnerRow *)(uptr)(runtime_mapping + RUNTIME_OWNER_ROW_BYTES);
    u32 expected = 2;
    if (!cas32(&runtime_row->state, &expected, 3) ||
        __tetra_memory_domain_close_v2(runtime_row->domain, runtime_row->authority,
                                       6, 2, 1) != 0) {
        return 0;
    }
    bytes_zero(runtime_row, sizeof(*runtime_row));
    runtime_row->ordinal = 1;
    surface_state.runtime_surface_domain = 0;
    surface_state.runtime_surface_authority = 0;
    return 1;
}

__attribute__((naked, noinline)) static long clone3_launch(CloneArgs *arguments,
                                                           KernelThreadStart *start,
                                                           void *shadow_row,
                                                           void *scratch) {
    __asm__ volatile(
        "pushq %r12\n\t"
        "pushq %r13\n\t"
        "pushq %r14\n\t"
        "movq %rsi, %r12\n\t"
        "movq %rdx, %r13\n\t"
        "movq %rcx, %r14\n\t"
        "movl $435, %eax\n\t"
        "movl $88, %esi\n\t"
        "syscall\n\t"
        "testq %rax, %rax\n\t"
        "jz 1f\n\t"
        "popq %r14\n\t"
        "popq %r13\n\t"
        "popq %r12\n\t"
        "retq\n\t"
        "1: jmp __tetra_exec_surface_first_child_v1\n\t");
}

static int wait_for_state(volatile u32 *state, u32 wanted) {
    for (;;) {
        u32 current = load32(state);
        if (current == wanted) {
            return 1;
        }
        if (current > wanted || !futex_wait(state, current)) {
            return 0;
        }
    }
}

static int spawn_worker(u32 slot) {
    SurfaceWorker *worker = &surface_state.workers[slot];
    WorkerBinding *binding = worker_binding(slot);
    WorkerLocal *local = worker_local(slot);
    WorkerBinding *main_binding = worker_binding(0);
    if (load32(&binding->state) != 0 || !bytes_are_zero(binding, sizeof(*binding)) ||
        !bytes_are_zero(local, sizeof(*local))) {
        return 0;
    }
    u32 worker_id = slot + 1;
    worker->worker_id = worker_id;
    worker->slot_index = slot;
    binding->abi_version = 1;
    binding->struct_bytes = 192;
    binding->kind = 2;
    binding->physical_id = worker_id;
    binding->kernel_handle = worker_id;
    binding->worker_local_ptr = (u64)(uptr)local;
    binding->default_domain = surface_state.process_domain;
    binding->explicit_domain_policy = 1;
    bytes_copy(binding->memory_digest, main_binding->memory_digest, 32);
    bytes_copy(binding->maintenance_digest, main_binding->maintenance_digest, 32);
    bytes_copy(binding->kernel_digest, main_binding->kernel_digest, 32);
    store32(&binding->state, 1);

    local->self = (u64)(uptr)local;
    local->runtime_global = surface_state.runtime_global;
    local->binding_ptr = (u64)(uptr)binding;
    local->physical_id = worker_id;
    local->park_epoch = 1;
    local->abi_version = 1;
    local->struct_bytes = 192;
    local->default_domain = surface_state.process_domain;

    ReturnPair prepared = __tetra_memory_worker_attach_v2(worker_id,
                                                          surface_state.process_domain,
                                                          local, 0, 2);
    if (prepared.status != 0 || prepared.value == 0) {
        return 0;
    }
    worker->tls_base = prepared.value;
    binding->memrt_tls_base = prepared.value;
    binding->allocator_shard = *(u64 *)(uptr)(prepared.value + 8);
    binding->memrt_route_handle = *(u64 *)(uptr)(prepared.value + 368);
    local->allocator_shard = binding->allocator_shard;
    local->remote_publisher_route = binding->memrt_route_handle;
    store32(&binding->state, 2);

    void *mapping = (void *)0;
    void *stack = map_guarded_stack(&mapping);
    if (stack == (void *)0) {
        (void)__tetra_memory_worker_detach_v2(prepared.value, 2);
        return 0;
    }
    worker->stack_mapping = (u64)(uptr)mapping;
    worker->stack_mapping_bytes = CPU_STACK_MAPPING_BYTES;
    u64 shadow_mapping = load_u64(surface_state.runtime_global, 48);
    u64 shadow_bytes = load_u64(surface_state.runtime_global, 56);
    u64 shadow_generation = load_u64(surface_state.runtime_global, 64);
    if (shadow_mapping == 0 || shadow_bytes != 8192 || shadow_generation != 1) {
        return 0;
    }
    u32 shadow_row_index = slot;
    u64 shadow_row = shadow_mapping + (u64)shadow_row_index * 64ull;
    u64 *shadow_fields = (u64 *)(uptr)shadow_row;
    if (!bytes_are_zero(shadow_fields, 64)) {
        return 0;
    }
    shadow_fields[0] = 1;
    shadow_fields[1] = worker_id;
    shadow_fields[6] = 1;
    shadow_fields[7] = 1;
    worker->start.abi_version = 1;
    worker->start.start_bytes = 64;
    worker->start.class_id = 1;
    worker->start.shadow_row_index = shadow_row_index;
    worker->start.activation_generation = 1;
    worker->start.shadow_context_ptr = shadow_row;
    worker->start.shadow_context_generation = 1;
    worker->start.worker_local_ptr = (u64)(uptr)local;
    worker->start.normal_stack_base = (u64)(uptr)stack;
    worker->start.normal_stack_size = CPU_STACK_BYTES;
    local->shadow_context_ptr = shadow_row;
    local->shadow_context_generation = 1;

    bytes_zero(&worker->clone_args, sizeof(worker->clone_args));
    worker->clone_args.flags = CLONE_FLAGS;
    worker->clone_args.child_tid = (u64)(uptr)&worker->child_tid;
    worker->clone_args.parent_tid = (u64)(uptr)&worker->parent_tid;
    worker->clone_args.stack = (u64)(uptr)stack;
    worker->clone_args.stack_size = CPU_STACK_BYTES;
    worker->clone_args.tls = prepared.value;
    bytes_zero(worker->proof_scratch, sizeof(worker->proof_scratch));
    store32(&binding->state, 3);
    long child = clone3_launch(&worker->clone_args, &worker->start,
                               (void *)(uptr)shadow_row, worker->proof_scratch);
    if (child <= 0) {
        (void)__tetra_memory_worker_detach_v2(prepared.value, 2);
        return 0;
    }
    if (!wait_for_state(&binding->state, 4) || load32(&worker->child_tid) == 0 ||
        load32(&worker->parent_tid) == 0) {
        return 0;
    }
    return 1;
}

static void mark_first_error(u32 lane) {
    for (;;) {
        u32 current = load32(&surface_state.batch.first_error_lane);
        if (current <= lane) {
            return;
        }
        if (cas32(&surface_state.batch.first_error_lane, &current, lane)) {
            return;
        }
    }
}

static void current_worker_local(void **out) {
    void *value;
    __asm__ volatile("movq %%r15, %0" : "=r"(value));
    *out = value;
}

static void current_fs_worker_local(void **out) {
    void *value;
    __asm__ volatile("movq %%fs:32, %0" : "=r"(value));
    *out = value;
}

static void execute_lane(u32 lane, u32 worker_id) {
    void *local = (void *)0;
    void *fs_local = (void *)0;
    current_worker_local(&local);
    current_fs_worker_local(&fs_local);
    if (local == (void *)0 || local != fs_local ||
        ((WorkerLocal *)local)->self != (u64)(uptr)local ||
        ((WorkerLocal *)local)->physical_id != worker_id) {
        fatal70();
    }
    SurfaceBatch *batch = &surface_state.batch;
    SurfaceBatchJob *job = batch->job;
    if (job == (SurfaceBatchJob *)0 || lane >= job->lane_count) {
        fatal70();
    }
    SurfaceLaneView *views = (SurfaceLaneView *)(uptr)job->lane_views_ptr;
    SurfaceCompletion *completions = (SurfaceCompletion *)(uptr)job->completions_ptr;
    SurfaceLaneView *view = &views[lane];
    SurfaceCompletion *completion = &completions[lane];
    SurfaceLaneMapping *mapping = &batch->domain->lane_mappings[lane];
    if (view->required_worker_id != worker_id || view->lane_id != lane ||
        view->completion_ptr != (u64)(uptr)completion || mapping->usable_base == 0 ||
        view->scratch_ptr != mapping->usable_base ||
        view->output_ptr != mapping->usable_base + view->scratch_bytes ||
        view->scratch_bytes > mapping->usable_bytes ||
        view->output_bytes > mapping->usable_bytes - view->scratch_bytes) {
        fatal70();
    }
    u8 observed_digest[32];
    sha256((const void *)(uptr)batch->immutable_ptr, batch->immutable_bytes,
           observed_digest);
    if (!bytes_equal(observed_digest, batch->immutable_digest, 32)) {
        fatal70();
    }
    u32 expected = 0;
    if (!cas32(&completion->state, &expected, 1)) {
        fatal70();
    }
    completion->executing_worker_id = worker_id;
    u32 cancel = load32((volatile u32 *)(uptr)job->cancel_ptr);
    u64 dispatch_status = 0;
    if (cancel == 0) {
        dispatch_status = __tetra_exec_v1_dispatch(job->entry_id, view,
                                                   SURFACE_LANE_BYTES, lane, local);
    }
    if (cancel != 0 || load32((volatile u32 *)(uptr)job->cancel_ptr) != 0) {
        completion->status = 11;
        completion->written_bytes = 0;
        store32(&completion->state, 5);
    } else if (dispatch_status != 0) {
        completion->status = 9;
        completion->detail = (u32)dispatch_status;
        completion->written_bytes = 0;
        mark_first_error(lane);
        store32(&completion->state, 4);
    } else {
        completion->status = 0;
        completion->completed_nodes = view->node_count;
        completion->written_bytes = view->output_bytes;
        completion->flags = 1;
        sha256((const void *)(uptr)view->output_ptr, view->output_bytes,
               completion->output_digest);
        store32(&completion->state, 3);
    }
    add32(&batch->terminal_lanes, 1);
    futex_wake_all(&batch->terminal_lanes);
}

static __attribute__((used, noinline)) void
surface_thread_entry_c(KernelThreadStart *start, u64 *shadow_row,
                       u64 *scratch, u64 entry_ssp, i64 last_status) {
    if (start == (KernelThreadStart *)0 || shadow_row == (u64 *)0 || scratch == (u64 *)0 ||
        start->abi_version != 1 || start->start_bytes != 64 || start->class_id != 1 ||
        start->normal_stack_size != CPU_STACK_BYTES || entry_ssp < CPU_STACK_BYTES ||
        scratch[0] != 1 || last_status != -1 ||
        start->shadow_context_ptr != (u64)(uptr)shadow_row) {
        fatal70();
    }
    WorkerLocal *local = (WorkerLocal *)(uptr)start->worker_local_ptr;
    WorkerBinding *binding = (WorkerBinding *)(uptr)local->binding_ptr;
    u32 worker_id = (u32)local->physical_id;
    if (local == (WorkerLocal *)0 || binding == (WorkerBinding *)0 || worker_id < 2 ||
        worker_id > surface_state.cpu_cap || load32(&binding->state) != 3) {
        fatal70();
    }
    shadow_row[0] = 1;
    shadow_row[1] = worker_id;
    shadow_row[2] = entry_ssp - CPU_STACK_BYTES;
    shadow_row[3] = CPU_STACK_BYTES;
    shadow_row[4] = entry_ssp;
    shadow_row[5] = 0;
    shadow_row[6] = start->shadow_context_generation;
    shadow_row[7] = 3;
    ReturnPair activated = __tetra_memory_worker_attach_v2(worker_id,
                                                           surface_state.process_domain,
                                                           local,
                                                           binding->memrt_tls_base,
                                                           3);
    if (activated.status != 0 || activated.value != binding->memrt_tls_base) {
        fatal70();
    }
    u32 expected = 3;
    if (!cas32(&binding->state, &expected, 4)) {
        fatal70();
    }
    futex_wake_all(&binding->state);
    u32 observed_epoch = load32(&surface_state.epoch);
    for (;;) {
        while (!load32(&surface_state.shutdown) && load32(&surface_state.epoch) == observed_epoch) {
            if (!futex_wait(&surface_state.epoch, observed_epoch)) {
                fatal70();
            }
        }
        if (load32(&surface_state.shutdown)) {
            break;
        }
        observed_epoch = load32(&surface_state.epoch);
        SurfaceBatchJob *job = surface_state.batch.job;
        u32 lane = worker_id - 1;
        if (job != (SurfaceBatchJob *)0 && lane < job->lane_count) {
            execute_lane(lane, worker_id);
        }
    }
    local->state_flags = 4;
    expected = 4;
    if (!cas32(&binding->state, &expected, 5)) {
        fatal70();
    }
    shadow_row[7] = 4;
    if (__tetra_memory_worker_detach_v2(binding->memrt_tls_base, 1) != 0) {
        fatal70();
    }
    binding->memrt_tls_base = 0;
    binding->allocator_shard = 0;
    binding->memrt_route_handle = 0;
    local->allocator_shard = 0;
    local->remote_publisher_route = 0;
    shadow_row[7] = 5;
    store32(&binding->state, 6);
}

PUBLIC __attribute__((naked)) void __tetra_kernel_thread_entry_v1(void) {
    __asm__ volatile(
        "movq %rax, %r8\n\t"
        "movq %r12, %rdi\n\t"
        "movq %r13, %rsi\n\t"
        "movq %r14, %rdx\n\t"
        "movq %rbx, %rcx\n\t"
        "subq $8, %rsp\n\t"
        "call surface_thread_entry_c\n\t"
        "addq $8, %rsp\n\t"
        "xorl %edi, %edi\n\t"
        "movl $60, %eax\n\t"
        "syscall\n\t"
        "ud2\n\t");
}

static int shutdown_workers(void) {
    store32(&surface_state.shutdown, 1);
    add32(&surface_state.epoch, 1);
    futex_wake_all(&surface_state.epoch);
    for (u32 slot = 1; slot < surface_state.started_workers; ++slot) {
        SurfaceWorker *worker = &surface_state.workers[slot];
        while (load32(&worker->child_tid) != 0) {
            u32 tid = load32(&worker->child_tid);
            if (tid != 0 && !futex_wait_clear_tid(&worker->child_tid, tid)) {
                return 0;
            }
        }
        WorkerBinding *binding = worker_binding(slot);
        if (load32(&binding->state) != 6) {
            return 0;
        }
        store32(&binding->state, 7);
        if (worker->stack_mapping == 0 || worker->stack_mapping_bytes != CPU_STACK_MAPPING_BYTES ||
            !unmap((void *)(uptr)worker->stack_mapping, worker->stack_mapping_bytes)) {
            return 0;
        }
        worker->stack_mapping = 0;
        worker->stack_mapping_bytes = 0;
    }
    return 1;
}

static int validate_config(const ExecConfig *config, u64 bytes) {
    if (config == (const ExecConfig *)0 || bytes != 64 || config->abi_version != 1 ||
        config->struct_bytes != 64 || config->configured_cpu_cap == 0 ||
        config->configured_cpu_cap > SURFACE_MAX_WORKERS ||
        (config->enabled_domain_flags & 1u) == 0 ||
        (config->enabled_domain_flags & ~5u) != 0 || config->ticket_capacity != 8192 ||
        config->blocking_queue_capacity != 256 || config->reactor_capacity != 32768 ||
        config->actor_deque_capacity != 1024 || config->actor_injection_capacity != 4096 ||
        config->surface_lane_capacity != 4 || !bytes_are_zero(config->reserved, 24)) {
        return 0;
    }
    return 1;
}

PUBLIC u32 __tetra_exec_surface_v1_init(const ExecConfig *config, u64 config_bytes,
                                        void *runtime_global, const u8 *registry,
                                        u64 registry_bytes) {
    u32 expected = 0;
    if (!cas32(&surface_state.state, &expected, 1)) {
        return EXEC_INVALID_STATE;
    }
    if (!validate_config(config, config_bytes) || runtime_global == (void *)0 ||
        ((uptr)runtime_global & 63u) != 0) {
        fatal70();
    }
    surface_state.cpu_cap = config->configured_cpu_cap;
    surface_state.lane_cap = config->surface_lane_capacity;
    surface_state.runtime_global = (u64)(uptr)runtime_global;
    surface_state.registry_ptr = (u64)(uptr)registry;
    surface_state.registry_bytes = registry_bytes;
    if (!parse_registry(registry, registry_bytes)) {
        fatal70();
    }
    if (!bootstrap_memory_domains()) {
        fatal70();
    }
    for (u32 index = 0; index < SURFACE_OWNER_ROWS; ++index) {
        surface_state.domains[index].generation = 1;
        surface_state.domains[index].owner_row = index;
    }
    surface_state.batch.generation = 1;
    surface_state.batch.first_error_lane = 0xffffffffu;
    surface_state.started_workers = 1;
    for (u32 slot = 1; slot < surface_state.cpu_cap; ++slot) {
        if (!spawn_worker(slot)) {
            fatal70();
        }
        ++surface_state.started_workers;
    }
    store32(&surface_state.state, 2);
    return EXEC_OK;
}

static int valid_domain_handle(u64 handle, SurfaceDomain **out) {
    u32 generation = (u32)(handle >> 32);
    u32 low = (u32)handle;
    if (generation == 0 || low < 2 || low >= 2 + SURFACE_OWNER_ROWS) {
        return 0;
    }
    SurfaceDomain *domain = &surface_state.domains[low - 2];
    if (load32(&domain->state) != 1 || domain->generation != generation ||
        domain->handle != handle) {
        return 0;
    }
    *out = domain;
    return 1;
}

static int valid_user_range(u64 pointer, u64 bytes, u64 alignment) {
    const u64 maximum = 0x00007fffffffffffull;
    if (pointer == 0 || bytes == 0 || alignment == 0 ||
        (pointer & (alignment - 1ull)) != 0 || pointer > maximum ||
        bytes - 1ull > maximum - pointer) {
        return 0;
    }
    return 1;
}

static int release_domain_lane_mappings(SurfaceDomain *domain) {
    int ok = 1;
    for (u32 lane = 0; lane < SURFACE_MAX_LANES; ++lane) {
        SurfaceLaneMapping *mapping = &domain->lane_mappings[lane];
        if (mapping->mapping_base != 0) {
            if (mapping->mapping_bytes < 3ull * PAGE_BYTES ||
                !unmap((void *)(uptr)mapping->mapping_base, mapping->mapping_bytes)) {
                ok = 0;
            }
        } else if (mapping->mapping_bytes != 0 || mapping->usable_base != 0 ||
                   mapping->usable_bytes != 0) {
            ok = 0;
        }
        bytes_zero(mapping, sizeof(*mapping));
    }
    domain->retained_lanes = 0;
    return ok;
}

static int prepare_domain_lane_mappings(SurfaceDomain *domain, SurfaceBatchJob *job) {
    if (!release_domain_lane_mappings(domain)) {
        return 0;
    }
    SurfaceLaneView *views = (SurfaceLaneView *)(uptr)job->lane_views_ptr;
    for (u32 lane = 0; lane < job->lane_count; ++lane) {
        SurfaceLaneView *view = &views[lane];
        u64 usable_bytes = view->scratch_bytes + view->output_bytes;
        void *mapping = (void *)0;
        u64 mapping_bytes = 0;
        u64 rounded_bytes = 0;
        void *usable = map_guarded_lane(usable_bytes, &mapping, &mapping_bytes,
                                        &rounded_bytes);
        if (usable == (void *)0) {
            (void)release_domain_lane_mappings(domain);
            for (u32 rollback = 0; rollback < job->lane_count; ++rollback) {
                views[rollback].scratch_ptr = 0;
                views[rollback].output_ptr = 0;
            }
            return 0;
        }
        SurfaceLaneMapping *record = &domain->lane_mappings[lane];
        record->mapping_base = (u64)(uptr)mapping;
        record->mapping_bytes = mapping_bytes;
        record->usable_base = (u64)(uptr)usable;
        record->usable_bytes = rounded_bytes;
        view->scratch_ptr = record->usable_base;
        view->output_ptr = record->usable_base + view->scratch_bytes;
        domain->retained_lanes = lane + 1;
    }
    return 1;
}

PUBLIC u32 __tetra_exec_surface_v1_domain_open(u64 kind,
                                               const ExecDomainConfig *config,
                                               u64 config_bytes,
                                               u64 *out_handle) {
    if (load32(&surface_state.state) != 2) {
        return EXEC_INVALID_STATE;
    }
    if (kind != 1 || config == (const ExecDomainConfig *)0 || out_handle == (u64 *)0 ||
        ((uptr)out_handle & 7u) != 0 || config_bytes != 80 || config->abi_version != 1 ||
        config->struct_bytes != 80 || config->kind != 1 || config->flags != 7 ||
        config->max_inflight != 1 || config->lane_limit == 0 ||
        config->lane_limit > SURFACE_MAX_LANES || config->lane_limit > surface_state.cpu_cap ||
        config->resource_budget != SURFACE_SCRATCH_LIMIT || config->owner_generation != 1 ||
        !bytes_are_zero(config->reserved, 8)) {
        return EXEC_INVALID_ARGUMENT;
    }
    if (!bytes_equal(config->contract_digest, surface_state.registry[0].digest, 32)) {
        return EXEC_ABI_MISMATCH;
    }
    for (u32 index = 0; index < SURFACE_OWNER_ROWS; ++index) {
        SurfaceDomain *domain = &surface_state.domains[index];
        u32 expected = 0;
        if (!cas32(&domain->state, &expected, 1)) {
            continue;
        }
        if (domain->generation == 0) {
            domain->generation = 1;
        }
        domain->handle = ((u64)domain->generation << 32) | ((u64)index + 2ull);
        domain->lane_limit = config->lane_limit;
        domain->live_batches = 0;
        *out_handle = domain->handle;
        return EXEC_OK;
    }
    return EXEC_RESOURCE_EXHAUSTED;
}

static int validate_job(SurfaceDomain *domain, const ExecJobHeader *header,
                        SurfaceBatchJob **job_out, RegistryEntry **entry_out) {
    if (header->abi_version != 1 || header->header_bytes != 96 || header->flags != 0 ||
        header->reserved != 0 || header->domain_handle != domain->handle ||
        header->descriptor_generation == 0 || header->entry_id == 0 ||
        header->lane_count == 0 || header->lane_count > domain->lane_limit ||
        header->lane_count > SURFACE_MAX_LANES || header->payload_ptr == 0 ||
        header->payload_bytes != SURFACE_JOB_BYTES || header->result_ptr == 0 ||
        (header->result_ptr & 63ull) != 0) {
        return 0;
    }
    RegistryEntry *entry = find_surface_entry(header->entry_id);
    if (entry == (RegistryEntry *)0 || header->lane_count > entry->max_lanes ||
        !bytes_equal(header->descriptor_digest, entry->digest, 32)) {
        return 0;
    }
    SurfaceBatchJob *job = (SurfaceBatchJob *)(uptr)header->payload_ptr;
    if (((uptr)job & 63u) != 0 || job->abi_version != SURFACE_ABI ||
        job->struct_bytes != SURFACE_JOB_BYTES || job->generation != header->descriptor_generation ||
        job->domain_handle != header->domain_handle || job->entry_id != header->entry_id ||
        job->lane_count != header->lane_count || job->flags != 0 || job->reserved != 0 ||
        !bytes_equal(job->descriptor_digest, entry->digest, 32) ||
        !valid_user_range(job->plan_ptr, job->plan_bytes, 64) ||
        !valid_user_range(job->lane_views_ptr, job->lane_views_bytes, 64) ||
        job->lane_views_bytes != (u64)job->lane_count * SURFACE_LANE_BYTES ||
        !valid_user_range(job->completions_ptr, job->completions_bytes, 64) ||
        job->completions_bytes != (u64)job->lane_count * SURFACE_COMPLETION_BYTES ||
        job->cancel_ptr == 0 || (job->cancel_ptr & 3ull) != 0 ||
        job->cancel_generation == 0) {
        return 0;
    }
    SurfaceLaneView *views = (SurfaceLaneView *)(uptr)job->lane_views_ptr;
    SurfaceCompletion *completions = (SurfaceCompletion *)(uptr)job->completions_ptr;
    u64 committed_total = 0;
    for (u32 lane = 0; lane < job->lane_count; ++lane) {
        SurfaceLaneView *view = &views[lane];
        SurfaceCompletion *completion = &completions[lane];
        if (view->abi_version != SURFACE_ABI || view->struct_bytes != SURFACE_LANE_BYTES ||
            view->generation != job->generation || view->batch_id != job->batch_id ||
            view->lane_id != lane || view->node_count == 0 || view->plan_ptr != job->plan_ptr ||
            view->plan_bytes != job->plan_bytes || view->immutable_ptr != job->plan_ptr ||
            view->immutable_bytes != job->plan_bytes || view->cache_ptr != 0 ||
            view->cache_bytes != 0 || view->scratch_ptr != 0 ||
            view->scratch_bytes == 0 || (view->scratch_bytes & 3ull) != 0 ||
            view->output_ptr != 0 || view->output_bytes == 0 ||
            view->completion_ptr != (u64)(uptr)completion ||
            view->required_worker_id != lane + 1 || view->reserved != 0) {
            return 0;
        }
        if (view->output_bytes > 0x7fffffffffffffffull - view->scratch_bytes) {
            return 0;
        }
        u64 rounded = 0;
        if (!align_page(view->scratch_bytes + view->output_bytes, &rounded) ||
            rounded > SURFACE_SCRATCH_LIMIT - committed_total) {
            return 0;
        }
        committed_total += rounded;
    }
    *job_out = job;
    *entry_out = entry;
    return 1;
}

PUBLIC u32 __tetra_exec_surface_v1_prepare_batch(u64 domain_handle,
                                                 const ExecJobHeader *header,
                                                 u64 header_bytes,
                                                 u64 *out_ticket) {
    if (load32(&surface_state.state) != 2) {
        return EXEC_INVALID_STATE;
    }
    SurfaceDomain *domain = (SurfaceDomain *)0;
    if (header == (const ExecJobHeader *)0 || out_ticket == (u64 *)0 ||
        ((uptr)header & 15u) != 0 || ((uptr)out_ticket & 7u) != 0 || header_bytes != 96) {
        return EXEC_INVALID_ARGUMENT;
    }
    if (!valid_domain_handle(domain_handle, &domain)) {
        return EXEC_STALE_HANDLE;
    }
    SurfaceBatchJob *job = (SurfaceBatchJob *)0;
    RegistryEntry *entry = (RegistryEntry *)0;
    if (!validate_job(domain, header, &job, &entry)) {
        return EXEC_INVALID_ARGUMENT;
    }
    (void)entry;
    if (load32(&domain->live_batches) != 0) {
        return EXEC_BUSY;
    }
    u32 expected = 0;
    if (!cas32(&surface_state.batch.state, &expected, 5)) {
        return EXEC_BUSY;
    }
    if (!prepare_domain_lane_mappings(domain, job)) {
        store32(&surface_state.batch.state, 0);
        return EXEC_RESOURCE_EXHAUSTED;
    }
    add32(&domain->live_batches, 1);
    surface_state.batch.handle = ((u64)surface_state.batch.generation << 32) | 4097ull;
    surface_state.batch.header = *header;
    surface_state.batch.job = job;
    surface_state.batch.domain = domain;
    surface_state.batch.terminal_lanes = 0;
    surface_state.batch.first_error_lane = 0xffffffffu;
    surface_state.batch.cancel_reason = 0;
    surface_state.batch.immutable_ptr = job->plan_ptr;
    surface_state.batch.immutable_bytes = job->plan_bytes;
    sha256((const void *)(uptr)job->plan_ptr, job->plan_bytes,
           surface_state.batch.immutable_digest);
    bytes_copy(job->plan_digest, surface_state.batch.immutable_digest, 32);
    bytes_copy(job->immutable_digest, surface_state.batch.immutable_digest, 32);
    bytes_copy(job->nested_digest, surface_state.batch.immutable_digest, 32);
    SurfaceCompletion *completions = (SurfaceCompletion *)(uptr)job->completions_ptr;
    for (u32 lane = 0; lane < job->lane_count; ++lane) {
        bytes_zero(&completions[lane], sizeof(completions[lane]));
        completions[lane].abi_version = SURFACE_ABI;
        completions[lane].struct_bytes = SURFACE_COMPLETION_BYTES;
        completions[lane].generation = job->generation;
        completions[lane].batch_id = job->batch_id;
        completions[lane].lane_id = lane;
    }
    store32((volatile u32 *)(uptr)job->cancel_ptr, 0);
    ExecResult *result = (ExecResult *)(uptr)header->result_ptr;
    bytes_zero(result, sizeof(*result));
    result->abi_version = 1;
    result->struct_bytes = 64;
    *out_ticket = surface_state.batch.handle;
    store32(&surface_state.batch.state, 1);
    return EXEC_OK;
}

static int valid_batch_handle(u64 handle, u32 *state_out) {
    u32 generation = (u32)(handle >> 32);
    if (generation == 0 || (u32)handle != 4097 ||
        generation != surface_state.batch.generation || handle != surface_state.batch.handle) {
        return 0;
    }
    *state_out = load32(&surface_state.batch.state);
    return 1;
}

PUBLIC u32 __tetra_exec_surface_v1_submit(u64 ticket_handle) {
    if (load32(&surface_state.state) != 2) {
        return EXEC_INVALID_STATE;
    }
    u32 state = 0;
    if (!valid_batch_handle(ticket_handle, &state)) {
        return EXEC_STALE_HANDLE;
    }
    u32 expected = 1;
    if (!cas32(&surface_state.batch.state, &expected, 2)) {
        return EXEC_INVALID_STATE;
    }
    add32(&surface_state.epoch, 1);
    futex_wake_all(&surface_state.epoch);
    execute_lane(0, 1);
    return EXEC_OK;
}

static void complete_canceled_before_submit(void) {
    SurfaceBatchJob *job = surface_state.batch.job;
    u8 observed_digest[32];
    sha256((const void *)(uptr)surface_state.batch.immutable_ptr,
           surface_state.batch.immutable_bytes, observed_digest);
    if (!bytes_equal(observed_digest, surface_state.batch.immutable_digest, 32)) {
        fatal70();
    }
    SurfaceCompletion *completions = (SurfaceCompletion *)(uptr)job->completions_ptr;
    for (u32 lane = 0; lane < job->lane_count; ++lane) {
        completions[lane].status = 11;
        store32(&completions[lane].state, 5);
    }
    surface_state.batch.terminal_lanes = job->lane_count;
    futex_wake_all(&surface_state.batch.terminal_lanes);
}

PUBLIC u32 __tetra_exec_surface_v1_cancel(u64 ticket_handle, u64 reason) {
    if (reason < 1 || reason > 4) {
        return EXEC_INVALID_ARGUMENT;
    }
    u32 state = 0;
    if (!valid_batch_handle(ticket_handle, &state)) {
        return EXEC_STALE_HANDLE;
    }
    if (state != 1 && state != 2) {
        return EXEC_INVALID_STATE;
    }
    u32 expected = 0;
    (void)cas32(&surface_state.batch.cancel_reason, &expected, (u32)reason);
    store32((volatile u32 *)(uptr)surface_state.batch.job->cancel_ptr, (u32)reason);
    if (state == 1) {
        expected = 1;
        if (cas32(&surface_state.batch.state, &expected, 3)) {
            complete_canceled_before_submit();
        }
    }
    return EXEC_OK;
}

PUBLIC u32 __tetra_exec_surface_v1_join(u64 ticket_handle, u64 deadline,
                                        ExecResult *result) {
    (void)deadline;
    if (result == (ExecResult *)0 || ((uptr)result & 63u) != 0) {
        return EXEC_INVALID_ARGUMENT;
    }
    u32 state = 0;
    if (!valid_batch_handle(ticket_handle, &state)) {
        return EXEC_STALE_HANDLE;
    }
    if (result != (ExecResult *)(uptr)surface_state.batch.header.result_ptr ||
        (state != 2 && state != 3)) {
        return EXEC_INVALID_STATE;
    }
    SurfaceBatchJob *job = surface_state.batch.job;
    while (load32(&surface_state.batch.terminal_lanes) != job->lane_count) {
        u32 current = load32(&surface_state.batch.terminal_lanes);
        if (!futex_wait(&surface_state.batch.terminal_lanes, current)) {
            return EXEC_WORKER_FAILED;
        }
    }
    u8 observed_digest[32];
    sha256((const void *)(uptr)surface_state.batch.immutable_ptr,
           surface_state.batch.immutable_bytes, observed_digest);
    if (!bytes_equal(observed_digest, surface_state.batch.immutable_digest, 32)) {
        fatal70();
    }
    SurfaceCompletion *completions = (SurfaceCompletion *)(uptr)job->completions_ptr;
    u32 completed = 0;
    u32 canceled = 0;
    u32 first_error = 0xffffffffu;
    for (u32 lane = 0; lane < job->lane_count; ++lane) {
        u32 completion_state = load32(&completions[lane].state);
        if (completion_state == 3) {
            ++completed;
        } else if (completion_state == 5) {
            ++canceled;
            if (first_error == 0xffffffffu) {
                first_error = lane;
            }
        } else {
            if (first_error == 0xffffffffu) {
                first_error = lane;
            }
        }
    }
    bytes_zero(result, sizeof(*result));
    result->abi_version = 1;
    result->struct_bytes = 64;
    result->submitted_lanes = job->lane_count;
    result->completed_lanes = completed;
    result->canceled_lanes = canceled;
    result->ticket_handle = ticket_handle;
    result->descriptor_generation = surface_state.batch.header.descriptor_generation;
    if (canceled != 0 || load32(&surface_state.batch.cancel_reason) != 0) {
        result->status = EXEC_CANCELED;
        result->first_error_lane = first_error == 0xffffffffu ? 0 : first_error;
    } else if (completed != job->lane_count ||
               load32(&surface_state.batch.first_error_lane) != 0xffffffffu) {
        result->status = EXEC_WORKER_FAILED;
        result->first_error_lane = load32(&surface_state.batch.first_error_lane);
        if (result->first_error_lane == 0xffffffffu) {
            result->first_error_lane = first_error;
        }
    } else {
        result->status = EXEC_OK;
        result->first_error_lane = 0xffffffffu;
    }
    SurfaceDomain *domain = surface_state.batch.domain;
    if (load32(&domain->live_batches) != 1) {
        fatal70();
    }
    store32(&domain->live_batches, 0);
    surface_state.batch.job = (SurfaceBatchJob *)0;
    surface_state.batch.domain = (SurfaceDomain *)0;
    surface_state.batch.handle = 0;
    surface_state.batch.immutable_ptr = 0;
    surface_state.batch.immutable_bytes = 0;
    bytes_zero(surface_state.batch.immutable_digest,
               sizeof(surface_state.batch.immutable_digest));
    if (surface_state.batch.generation == 0xffffffffu) {
        store32(&surface_state.batch.state, 4);
    } else {
        ++surface_state.batch.generation;
        store32(&surface_state.batch.state, 0);
    }
    return EXEC_OK;
}

PUBLIC u32 __tetra_exec_surface_v1_domain_close(u64 domain_handle) {
    SurfaceDomain *domain = (SurfaceDomain *)0;
    if (!valid_domain_handle(domain_handle, &domain)) {
        return EXEC_STALE_HANDLE;
    }
    if (load32(&domain->live_batches) != 0) {
        return EXEC_BUSY;
    }
    if (!release_domain_lane_mappings(domain)) {
        return EXEC_CORRUPT;
    }
    u32 expected = 1;
    if (!cas32(&domain->state, &expected, 2)) {
        return EXEC_INVALID_STATE;
    }
    domain->handle = 0;
    domain->lane_limit = 0;
    if (domain->generation == 0xffffffffu) {
        store32(&domain->state, 3);
    } else {
        ++domain->generation;
        store32(&domain->state, 0);
    }
    return EXEC_OK;
}

PUBLIC u32 __tetra_exec_surface_v1_shutdown(void) {
    if (load32(&surface_state.state) != 2) {
        fatal70();
    }
    if (load32(&surface_state.batch.state) != 0) {
        fatal70();
    }
    for (u32 index = 0; index < SURFACE_OWNER_ROWS; ++index) {
        if (load32(&surface_state.domains[index].state) == 1 ||
            load32(&surface_state.domains[index].live_batches) != 0) {
            fatal70();
        }
    }
    u32 expected = 2;
    if (!cas32(&surface_state.state, &expected, 3)) {
        return EXEC_INVALID_STATE;
    }
    if (!shutdown_workers() || !close_memory_domains()) {
        fatal70();
    }
    store32(&surface_state.state, 5);
    return EXEC_OK;
}
