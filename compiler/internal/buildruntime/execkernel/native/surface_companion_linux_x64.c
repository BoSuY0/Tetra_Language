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

#define PRIVACY_RESOLVE_OK 0u
#define PRIVACY_RESOLVE_INVALID_ARGUMENT 1u
#define PRIVACY_RESOLVE_NOT_ACTIVE 2u
#define PRIVACY_RESOLVE_STALE_IDENTITY 3u
#define PRIVACY_RESOLVE_DENIED 4u
#define PRIVACY_RESOLVE_ABI_MISMATCH 5u
#define PRIVACY_RESOLVE_CORRUPT 6u

#define TEXT_STATUS_OK 0u
#define TEXT_STATUS_INVALID 1u
#define TEXT_STATUS_INVALID_STATE 2u
#define TEXT_STATUS_STALE_GENERATION 3u
#define TEXT_STATUS_PROCESS_LIMIT 4u
#define TEXT_STATUS_EVENT_OVERFLOW 5u
#define TEXT_STATUS_CANCELED 6u
#define TEXT_STATUS_DEADLINE 7u
#define TEXT_STATUS_PRIVACY_DENIED 8u
#define TEXT_STATUS_HOST_DEAD 9u
#define TEXT_STATUS_OS_ERROR 10u
#define TEXT_STATUS_ABI_MISMATCH 11u
#define TEXT_STATUS_CORRUPT 12u
#define TEXT_STATUS_UNSUPPORTED 13u
#define TEXT_STATUS_BUSY 14u

#define TEXT_DIAGNOSTIC_INVALID_UTF8 0x54580001u
#define TEXT_DIAGNOSTIC_INVALID_BOUNDARY 0x54580003u
#define TEXT_DIAGNOSTIC_UNSUPPORTED_SCRIPT 0x54580004u
#define TEXT_DIAGNOSTIC_DOCUMENT_LIMIT 0x54580006u
#define TEXT_DIAGNOSTIC_STALE_INPUT 0x5458000cu
#define TEXT_DIAGNOSTIC_IME_STATE 0x5458000du
#define TEXT_DIAGNOSTIC_PRIVACY 0x5458000eu
#define TEXT_DIAGNOSTIC_DIGEST 0x54580010u
#define TEXT_DIAGNOSTIC_INTERNAL_INVARIANT 0x54580011u
#define TEXT_DIAGNOSTIC_GENERATION_LIMIT 0x54580013u

#define TEXT_OUTCOME_OPENED 1u
#define TEXT_OUTCOME_CLOSED 2u
#define TEXT_OUTCOME_CLOSED_WITH_FAILURE 3u
#define TEXT_OUTCOME_VALUE 4u
#define TEXT_OUTCOME_COMMITTED 5u
#define TEXT_OUTCOME_STATE_CHANGED 6u
#define TEXT_OUTCOME_UNCHANGED 7u
#define TEXT_OUTCOME_SCHEDULED 11u
#define TEXT_OUTCOME_PENDING 12u
#define TEXT_OUTCOME_READY 13u
#define TEXT_OUTCOME_COPIED 14u
#define TEXT_OUTCOME_FAILED 15u

#define TEXT_RESULT_HAS_OWNER 1u
#define TEXT_RESULT_HAS_TEXT_STATE 2u
#define TEXT_RESULT_HAS_LAYOUT_STATE 4u
#define TEXT_RESULT_HAS_PAYLOAD 8u
#define TEXT_RESULT_HAS_COUNT 16u

#define TEXT_CALL_OPEN 1u
#define TEXT_CALL_CLOSE 2u
#define TEXT_CALL_STATE 3u
#define TEXT_CALL_FOCUS 4u
#define TEXT_CALL_SELECTION 5u
#define TEXT_CALL_MOVE 6u
#define TEXT_CALL_INSERT 7u
#define TEXT_CALL_REPLACE 8u
#define TEXT_CALL_DELETE_BACKWARD 9u
#define TEXT_CALL_DELETE_FORWARD 10u
#define TEXT_CALL_UNDO 11u
#define TEXT_CALL_REDO 12u
#define TEXT_CALL_COPY_UTF8 13u
#define TEXT_CALL_LAYOUT_START 14u
#define TEXT_CALL_LAYOUT_POLL 15u
#define TEXT_CALL_LAYOUT_CANCEL 16u
#define TEXT_CALL_INPUT_APPLY 17u
#define TEXT_CALL_CLIPBOARD_COPY 18u
#define TEXT_CALL_CLIPBOARD_CUT 19u
#define TEXT_CALL_CLIPBOARD_PASTE 20u

#define SURFACE_ABI 1u
#define SURFACE_JOB_BYTES 256u
#define SURFACE_LANE_BYTES 128u
#define SURFACE_COMPLETION_BYTES 128u
#define SURFACE_MAX_LANES 4u
#define SURFACE_MAX_WORKERS 64u
#define SURFACE_OWNER_ROWS 14u
#define SURFACE_SCRATCH_LIMIT 8388608ull

#define SURFACE_PRIVACY_TEMPLATE_BYTES_MAX 1024u
#define SURFACE_PRIVACY_DESCRIPTOR_BYTES 128u
#define SURFACE_PRIVACY_CONTEXT_SLOTS 8u
#define SURFACE_TEXT_CALL_HEADER_BYTES 384u
#define SURFACE_TEXT_RESULT_HEADER_BYTES 256u
#define SURFACE_TEXT_RESULT_STATE_BYTES 192u
#define SURFACE_TEXT_RESULT_PAYLOAD_OFFSET 512u
#define SURFACE_TEXT_OPEN_MAX_BYTES 1004480u
#define SURFACE_TEXT_CALL_MAX_BYTES 1048832u
#define SURFACE_TEXT_RESULT_MAX_BYTES 1048832u
#define SURFACE_TEXT_EDITOR_LIMIT 64u
#define SURFACE_TEXT_LIVE_TEXT_LIMIT 16777216ull

#define RUNTIME_GLOBAL_BINDING_OFFSET 12681408ull
#define RUNTIME_GLOBAL_LOCAL_OFFSET 12693696ull
#define RUNTIME_GLOBAL_OWNER_MAPPING_OFFSET 96ull
#define RUNTIME_OWNER_ROW_BYTES 64ull
#define PROCESS_ROOT_DOMAIN_HANDLE 0x0000000100000001ull
#define PROCESS_ROOT_AUTHORITY_HANDLE 0x0000000100000001ull

#define SYS_MMAP 9
#define SYS_MPROTECT 10
#define SYS_MUNMAP 11
#define SYS_GETRANDOM 318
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

typedef struct ALIGN64 {
    u64 payload;
    u64 token;
    u64 usable_bytes;
    u64 domain;
    u64 authority;
    u8 reserved[24];
} SurfaceTextAllocation;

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

typedef struct ALIGN64 {
    u32 preimage_bytes;
    u32 ordinal;
    u8 template_digest[32];
    u8 preimage[SURFACE_PRIVACY_TEMPLATE_BYTES_MAX];
} SurfacePrivacyTemplate;

typedef struct ALIGN64 {
    u64 descriptor_handle;
    u8 descriptor[128];
    u8 descriptor_digest[32];
} SurfacePrivacyEntry;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 reserved;
    u64 surface_handle;
    u64 descriptor_handle;
    u8 descriptor_digest[32];
} SurfacePrivacyBinding;

typedef struct ALIGN64 {
    volatile u32 state;
    u32 generation;
    u64 handle;
    u64 surface_handle;
    u64 payload;
    u64 token;
    u64 usable_bytes;
    u64 text_bytes;
    u64 document_generation;
    u64 snapshot_generation;
    u64 anchor_grapheme;
    u64 focus_grapheme;
    u32 anchor_affinity;
    u32 focus_affinity;
    u32 flags;
    u32 reserved;
    u8 descriptor_digest[32];
} SurfaceTextEditor;

typedef struct ALIGN64 {
    u32 abi_version;
    u32 bytes;
    u64 descriptor_handle;
    u64 registry_handle;
    u64 registry_generation;
    u32 ordinal;
    u32 reserved0;
    u64 owner_handle;
    u64 owner_generation;
    u64 root_generation;
    u64 text_domain;
    u64 text_authority;
    u8 descriptor_digest[32];
    u8 reserved1[16];
} SurfacePrivacyResolveOutput;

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
    u32 privacy_count;
    u32 privacy_generation;
    u8 privacy_subject[16];
    SurfacePrivacyTemplate privacy_templates[SURFACE_OWNER_ROWS];
    SurfacePrivacyEntry privacy_entries[SURFACE_OWNER_ROWS];
    SurfacePrivacyBinding privacy_bindings[SURFACE_OWNER_ROWS];
    SurfaceTextEditor text_editors[SURFACE_TEXT_EDITOR_LIMIT];
    volatile u32 text_lock;
    u32 text_reserved;
    u64 text_call_sequence;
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
_Static_assert(sizeof(SurfaceTextAllocation) == 64,
               "SurfaceTextAllocation size");
_Static_assert(sizeof(SurfacePrivacyResolveOutput) == 128,
               "SurfacePrivacyResolveOutput size");

extern ReturnPair __tetra_memory_worker_attach_v2(u64, u64, void *, u64, u64);
extern u64 __tetra_memory_worker_detach_v2(u64, u64);
extern u64 __tetra_memory_domain_open_v2(u64, u64, u64, u64, u64, u64, u64, void *);
extern u64 __tetra_memory_domain_close_v2(u64, u64, u64, u64, u64);
extern u64 __tetra_memory_allocate_v2(u64, u64, u64, u64, void *);
extern u64 __tetra_memory_drop_begin_v2(u64, u64, u64, u64);
extern u64 __tetra_memory_drop_finish_v2(u64, u64, u64, u64);
extern u64 __tetra_memrt_typed_owner_bind_v1(void *, u64);
extern u64 __tetra_exec_v1_dispatch(u64, void *, u64, u64, void *);
extern void __tetra_exec_surface_first_child_v1(void);

static SurfaceState surface_state;
/* Both Surface Text staging buffers are mapped on the first text call and
 * unmapped at shutdown, so they never become 2 MiB of embedded object data. */
static u8 *surface_text_call_buffer;
static u8 *surface_text_result_buffer;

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

static const u8 privacy_sink_policy_digest[32] = {
    0x99, 0xe4, 0x9d, 0xaf, 0x23, 0xf8, 0x92, 0x15,
    0x2e, 0xa1, 0xe7, 0x76, 0xa3, 0x4c, 0xd1, 0xc9,
    0x38, 0x0d, 0xbc, 0x25, 0x66, 0xa8, 0x74, 0xcd,
    0xfa, 0x98, 0xa2, 0xe1, 0x71, 0xae, 0x9d, 0xb3,
};

static const u8 surface_text_source_api_digest[32] = {
    0x39, 0x02, 0xd4, 0xa2, 0x7e, 0xbf, 0xbe, 0x40,
    0x34, 0x31, 0xcc, 0x38, 0x5c, 0x5d, 0xca, 0x11,
    0x04, 0x35, 0x8e, 0x47, 0xb5, 0xe9, 0x03, 0xb8,
    0x83, 0x34, 0xb9, 0x21, 0x3d, 0x3b, 0xdc, 0xda,
};

static const u8 surface_text_source_abi_digest[32] = {
    0xb4, 0x12, 0xff, 0x10, 0x66, 0xc0, 0x28, 0x1d,
    0x72, 0xb1, 0xec, 0xee, 0x3c, 0x59, 0x3d, 0x31,
    0x39, 0xcf, 0xc1, 0xd7, 0x84, 0xf8, 0xce, 0x10,
    0x7c, 0x93, 0x27, 0xf1, 0x80, 0x42, 0x9a, 0x34,
};

static const u8 surface_text_profile_digest[32] = {
    0xe8, 0xf4, 0xb5, 0xe4, 0xa0, 0x1b, 0x47, 0x4e,
    0x1c, 0xdc, 0x6a, 0x7c, 0x26, 0x4a, 0x3d, 0xd5,
    0xbc, 0x0b, 0xd7, 0xaf, 0x54, 0xe0, 0xcc, 0xf2,
    0x5e, 0xa5, 0xe4, 0x85, 0x1b, 0x29, 0xfb, 0xda,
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

static void bytes_move(void *destination, const void *source, u64 bytes) {
    u8 *out = (u8 *)destination;
    const u8 *in = (const u8 *)source;
    if (out == in || bytes == 0) {
        return;
    }
    if (out < in) {
        for (u64 index = 0; index < bytes; ++index) {
            out[index] = in[index];
        }
    } else {
        for (u64 index = bytes; index != 0; --index) {
            out[index - 1] = in[index - 1];
        }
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

static int bytes_compare(const void *first, const void *second, u64 bytes) {
    const u8 *a = (const u8 *)first;
    const u8 *b = (const u8 *)second;
    for (u64 index = 0; index < bytes; ++index) {
        if (a[index] < b[index]) return -1;
        if (a[index] > b[index]) return 1;
    }
    return 0;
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

static u16 read_be16(const u8 *value) {
    return (u16)(((u16)value[0] << 8) | (u16)value[1]);
}

static u32 read_le32(const u8 *value) {
    return (u32)value[0] | ((u32)value[1] << 8) |
           ((u32)value[2] << 16) | ((u32)value[3] << 24);
}

static u64 read_le64(const u8 *value) {
    u64 out = 0;
    for (u32 index = 0; index < 8; ++index) {
        out |= (u64)value[index] << (index * 8u);
    }
    return out;
}

static void write_be32(u8 *out, u32 value) {
    out[0] = (u8)(value >> 24);
    out[1] = (u8)(value >> 16);
    out[2] = (u8)(value >> 8);
    out[3] = (u8)value;
}

static void write_be16(u8 *out, u16 value) {
    out[0] = (u8)(value >> 8);
    out[1] = (u8)value;
}

static void write_le16(u8 *out, u16 value) {
    out[0] = (u8)value;
    out[1] = (u8)(value >> 8);
}

static void write_le32(u8 *out, u32 value) {
    out[0] = (u8)value;
    out[1] = (u8)(value >> 8);
    out[2] = (u8)(value >> 16);
    out[3] = (u8)(value >> 24);
}

static void write_le64(u8 *out, u64 value) {
    for (u32 index = 0; index < 8; ++index) {
        out[index] = (u8)(value >> (index * 8u));
    }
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

typedef struct {
    u32 state[8];
    u64 total_bytes;
    u32 block_bytes;
    u8 block[64];
} SHA256Context;

static void sha256_start(SHA256Context *context) {
    static const u32 initial[8] = {
        0x6a09e667u, 0xbb67ae85u, 0x3c6ef372u, 0xa54ff53au,
        0x510e527fu, 0x9b05688cu, 0x1f83d9abu, 0x5be0cd19u,
    };
    bytes_zero(context, sizeof(*context));
    for (u32 index = 0; index < 8; ++index) {
        context->state[index] = initial[index];
    }
}

static void sha256_update(SHA256Context *context, const void *pointer,
                          u64 bytes) {
    const u8 *input = (const u8 *)pointer;
    context->total_bytes += bytes;
    while (bytes != 0) {
        u32 available = 64u - context->block_bytes;
        u32 take = bytes < available ? (u32)bytes : available;
        bytes_copy(context->block + context->block_bytes, input, take);
        context->block_bytes += take;
        input += take;
        bytes -= take;
        if (context->block_bytes == 64u) {
            sha256_block(context->state, context->block);
            context->block_bytes = 0;
        }
    }
}

static void sha256_finish(SHA256Context *context, u8 out[32]) {
    u64 total_bits = context->total_bytes * 8ull;
    context->block[context->block_bytes++] = 0x80;
    if (context->block_bytes > 56u) {
        bytes_zero(context->block + context->block_bytes,
                   64u - context->block_bytes);
        sha256_block(context->state, context->block);
        context->block_bytes = 0;
    }
    bytes_zero(context->block + context->block_bytes,
               56u - context->block_bytes);
    for (u32 index = 0; index < 8; ++index) {
        context->block[63u - index] = (u8)(total_bits >> (index * 8u));
    }
    sha256_block(context->state, context->block);
    for (u32 index = 0; index < 8; ++index) {
        write_be32(out + index * 4u, context->state[index]);
    }
    bytes_zero(context, sizeof(*context));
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

static int parse_decimal_u32(const u8 *raw, u64 bytes, u64 *at, u32 *out) {
    u32 value = 0;
    u32 digits = 0;
    while (*at < bytes && raw[*at] >= '0' && raw[*at] <= '9') {
        if (value > 429496729u) {
            return 0;
        }
        value = value * 10u + (u32)(raw[(*at)++] - '0');
        ++digits;
    }
    if (digits == 0 || (digits > 1 && raw[*at - digits] == '0')) {
        return 0;
    }
    *out = value;
    return 1;
}

static int parse_privacy_template_row(const u8 *raw, u64 bytes, u64 *at,
                                      u32 ordinal) {
    if (!consume_literal(raw, bytes, at, "privacy|")) {
        return 0;
    }
    u8 first = 0, second = 0;
    if (*at + 2 >= bytes || !hex_value(raw[(*at)++], &first) ||
        !hex_value(raw[(*at)++], &second) || raw[(*at)++] != '|' ||
        ((u32)first << 4 | second) != ordinal) {
        return 0;
    }
    SurfacePrivacyTemplate *row = &surface_state.privacy_templates[ordinal];
    bytes_zero(row, sizeof(*row));
    row->ordinal = ordinal;
    while (*at < bytes && raw[*at] != '|') {
        u8 high = 0, low = 0;
        if (row->preimage_bytes >= SURFACE_PRIVACY_TEMPLATE_BYTES_MAX ||
            *at + 1 >= bytes || !hex_value(raw[(*at)++], &high) ||
            !hex_value(raw[(*at)++], &low)) {
            return 0;
        }
        row->preimage[row->preimage_bytes++] = (u8)((high << 4) | low);
    }
    if (row->preimage_bytes == 0 || *at >= bytes || raw[(*at)++] != '|') {
        return 0;
    }
    for (u32 index = 0; index < 32; ++index) {
        u8 high = 0, low = 0;
        if (*at + 1 >= bytes || !hex_value(raw[(*at)++], &high) ||
            !hex_value(raw[(*at)++], &low)) {
            return 0;
        }
        row->template_digest[index] = (u8)((high << 4) | low);
    }
    if (*at >= bytes || raw[(*at)++] != '\n') {
        return 0;
    }
    u8 digest[32];
    sha256(row->preimage, row->preimage_bytes, digest);
    return bytes_equal(digest, row->template_digest, 32);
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
    if (surface_count != 3) {
        return 0;
    }
    surface_state.registry_count = count;
    surface_state.surface_entry_count = surface_count;

    if (at == bytes) {
        surface_state.privacy_count = 0;
        return 1;
    }
    if (!consume_literal(raw, bytes, &at, "privacy_count|")) {
        return 0;
    }
    u32 privacy_count = 0;
    if (!parse_decimal_u32(raw, bytes, &at, &privacy_count) ||
        privacy_count == 0 || privacy_count > SURFACE_OWNER_ROWS ||
        at >= bytes || raw[at++] != '\n') {
        return 0;
    }
    for (u32 ordinal = 0; ordinal < privacy_count; ++ordinal) {
        if (!parse_privacy_template_row(raw, bytes, &at, ordinal)) {
            return 0;
        }
    }
    if (at != bytes) {
        return 0;
    }
    surface_state.privacy_count = privacy_count;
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

static int fill_privacy_subject(void) {
    u32 filled = 0;
    while (filled < sizeof(surface_state.privacy_subject)) {
        long result = syscall6(SYS_GETRANDOM,
                               (long)(surface_state.privacy_subject + filled),
                               (long)(sizeof(surface_state.privacy_subject) - filled),
                               0, 0, 0, 0);
        if (result == -4) {
            continue;
        }
        if (result <= 0 || result >
            (long)(sizeof(surface_state.privacy_subject) - filled)) {
            return 0;
        }
        filled += (u32)result;
    }
    return !bytes_are_zero(surface_state.privacy_subject,
                           sizeof(surface_state.privacy_subject));
}

static int materialize_privacy_entry(u32 ordinal) {
    static const u8 template_prefix[] =
        "tetra.surface-text.privacy-template.v1";
    static const u8 provenance_prefix[] = "tetra.privacy.provenance.v1";
    static const u8 descriptor_prefix[] = "tetra.privacy.descriptor.v1";
    SurfacePrivacyTemplate *template = &surface_state.privacy_templates[ordinal];
    const u8 *raw = template->preimage;
    u32 bytes = template->preimage_bytes;
    if (bytes < 183 || !bytes_equal(raw, template_prefix, 39)) {
        return 0;
    }
    u8 class_value = raw[39];
    u8 flags = raw[40];
    u16 kind = read_be16(raw + 75);
    u16 depth = read_be16(raw + 77);
    u32 operation = read_be32(raw + 111);
    u16 parent_count = read_be16(raw + 115);
    u32 parent_bytes = (u32)parent_count * 32u;
    if (class_value > 4 || (flags & ~7u) != 0 || (flags & 1u) != 0 ||
        depth == 0 || depth > 64 || parent_count > 16 ||
        bytes != 183u + parent_bytes || raw[41] != 0 || raw[42] != 0 ||
        raw[117] != 0 || raw[118] != 0 ||
        !bytes_equal(raw + 151u + parent_bytes,
                     privacy_sink_policy_digest, 32)) {
        return 0;
    }
    switch (kind) {
    case 1:
        if (parent_count != 0 || operation != 0) return 0;
        break;
    case 2:
        if (parent_count != 1 || operation != 0) return 0;
        break;
    case 3:
        if (parent_count < 2 || operation != 0) return 0;
        break;
    case 5:
        if (parent_count != 1 || operation == 0) return 0;
        break;
    default:
        return 0;
    }
    for (u32 index = 0; index < parent_count; ++index) {
        const u8 *parent = raw + 119u + index * 32u;
        if (bytes_are_zero(parent, 32) ||
            (index != 0 && bytes_compare(parent - 32, parent, 32) >= 0)) {
            return 0;
        }
    }

    u8 provenance[120u + 16u * 32u];
    u32 at = 0;
    bytes_copy(provenance + at, provenance_prefix, 28);
    at += 28;
    write_be16(provenance + at, kind);
    at += 2;
    provenance[at++] = class_value;
    provenance[at++] = flags & 3u;
    bytes_copy(provenance + at, raw + 43, 32);
    at += 32;
    bytes_copy(provenance + at, surface_state.privacy_subject, 16);
    at += 16;
    write_be32(provenance + at, operation);
    at += 4;
    bytes_copy(provenance + at, raw + 79, 32);
    at += 32;
    write_be16(provenance + at, parent_count);
    at += 2;
    provenance[at++] = 0;
    provenance[at++] = 0;
    bytes_copy(provenance + at, raw + 119, parent_bytes);
    at += parent_bytes;
    u8 provenance_digest[32];
    sha256(provenance, at, provenance_digest);
    if (bytes_are_zero(provenance_digest, 32)) {
        return 0;
    }

    SurfacePrivacyEntry *entry = &surface_state.privacy_entries[ordinal];
    bytes_zero(entry, sizeof(*entry));
    entry->descriptor_handle =
        ((u64)surface_state.privacy_generation << 32) | ((u64)ordinal + 1ull);
    u8 *descriptor = entry->descriptor;
    write_le16(descriptor + 0, 1);
    descriptor[2] = class_value;
    descriptor[3] = flags;
    write_le32(descriptor + 4, 1);
    for (u32 word = 0; word < 4; ++word) {
        u64 purpose = ((u64)read_be32(raw + 43 + word * 8) << 32) |
                      (u64)read_be32(raw + 47 + word * 8);
        write_le64(descriptor + 8 + word * 8, purpose);
    }
    bytes_copy(descriptor + 40, surface_state.privacy_subject, 16);
    bytes_copy(descriptor + 56, provenance_digest, 32);
    bytes_copy(descriptor + 88, privacy_sink_policy_digest, 32);
    u8 digest_input[28 + SURFACE_PRIVACY_DESCRIPTOR_BYTES];
    bytes_copy(digest_input, descriptor_prefix, 28);
    bytes_copy(digest_input + 28, descriptor, SURFACE_PRIVACY_DESCRIPTOR_BYTES);
    sha256(digest_input, sizeof(digest_input), entry->descriptor_digest);
    return !bytes_are_zero(entry->descriptor_digest, 32);
}

static int materialize_privacy_registry(void) {
    if (surface_state.privacy_count == 0) {
        surface_state.privacy_generation = 0;
        return 1;
    }
    surface_state.privacy_generation = 1;
    if (!fill_privacy_subject()) {
        return 0;
    }
    for (u32 ordinal = 0; ordinal < surface_state.privacy_count; ++ordinal) {
        if (!materialize_privacy_entry(ordinal)) {
            return 0;
        }
        for (u32 prior = 0; prior < ordinal; ++prior) {
            if (bytes_equal(surface_state.privacy_entries[prior].descriptor_digest,
                            surface_state.privacy_entries[ordinal].descriptor_digest,
                            32)) {
                return 0;
            }
        }
    }
    return 1;
}

static SurfacePrivacyEntry *privacy_entry_for_digest(const u8 digest[32],
                                                      u32 *ordinal_out) {
    for (u32 ordinal = 0; ordinal < surface_state.privacy_count; ++ordinal) {
        SurfacePrivacyEntry *entry = &surface_state.privacy_entries[ordinal];
        if (bytes_equal(entry->descriptor_digest, digest, 32)) {
            if (ordinal_out != (u32 *)0) {
                *ordinal_out = ordinal;
            }
            return entry;
        }
    }
    return (SurfacePrivacyEntry *)0;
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
        row->registry_handle = 1ull;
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

static u32 bind_surface_privacy(u64 surface_handle,
                                SurfacePrivacyEntry *entry) {
    SurfacePrivacyBinding *free_binding = (SurfacePrivacyBinding *)0;
    for (u32 index = 0; index < SURFACE_OWNER_ROWS; ++index) {
        SurfacePrivacyBinding *binding = &surface_state.privacy_bindings[index];
        u32 state = load32(&binding->state);
        if (state == 0 && free_binding == (SurfacePrivacyBinding *)0) {
            free_binding = binding;
            continue;
        }
        if (state == 1 && binding->surface_handle == surface_handle) {
            if (binding->descriptor_handle != entry->descriptor_handle ||
                !bytes_equal(binding->descriptor_digest,
                             entry->descriptor_digest, 32)) {
                return PRIVACY_RESOLVE_DENIED;
            }
            return PRIVACY_RESOLVE_OK;
        }
    }
    if (free_binding == (SurfacePrivacyBinding *)0) {
        return PRIVACY_RESOLVE_NOT_ACTIVE;
    }
    u32 expected = 0;
    if (!cas32(&free_binding->state, &expected, 2)) {
        return PRIVACY_RESOLVE_NOT_ACTIVE;
    }
    free_binding->surface_handle = surface_handle;
    free_binding->descriptor_handle = entry->descriptor_handle;
    bytes_copy(free_binding->descriptor_digest, entry->descriptor_digest, 32);
    store32(&free_binding->state, 1);
    return PRIVACY_RESOLVE_OK;
}

PUBLIC u32 __tetra_surface_text_privacy_resolve_v1(
    const u8 *descriptor_digest, u32 digest_bytes, u64 surface_handle,
    u32 resolve_kind, SurfacePrivacyResolveOutput *out, u32 out_bytes) {
    if (out == (SurfacePrivacyResolveOutput *)0 ||
        ((uptr)out & 63u) != 0 || out_bytes != 128) {
        return PRIVACY_RESOLVE_INVALID_ARGUMENT;
    }
    bytes_zero(out, sizeof(*out));
    if (descriptor_digest == (const u8 *)0 || digest_bytes != 32 ||
        bytes_are_zero(descriptor_digest, 32) || resolve_kind < 1 ||
        resolve_kind > 3 || (resolve_kind == 1) != (surface_handle != 0)) {
        return PRIVACY_RESOLVE_INVALID_ARGUMENT;
    }
    u32 root_state = load32(&surface_state.state);
    if (root_state != 2 && !(root_state == 3 && resolve_kind == 3)) {
        return PRIVACY_RESOLVE_NOT_ACTIVE;
    }
    if (surface_state.privacy_generation != 1 ||
        surface_state.privacy_count == 0 ||
        surface_state.privacy_count > SURFACE_OWNER_ROWS) {
        return PRIVACY_RESOLVE_ABI_MISMATCH;
    }
    u32 ordinal = 0;
    SurfacePrivacyEntry *entry =
        privacy_entry_for_digest(descriptor_digest, &ordinal);
    if (entry == (SurfacePrivacyEntry *)0) {
        return PRIVACY_RESOLVE_DENIED;
    }
    if (entry->descriptor_handle !=
        (((u64)surface_state.privacy_generation << 32) |
         ((u64)ordinal + 1ull))) {
        return PRIVACY_RESOLVE_ABI_MISMATCH;
    }
    SurfaceOwnerRow *rows = (SurfaceOwnerRow *)(uptr)surface_state.surface_arena;
    if (rows == (SurfaceOwnerRow *)0) {
        return PRIVACY_RESOLVE_CORRUPT;
    }
    SurfaceOwnerRow *row = &rows[ordinal];
    u32 row_state = load32(&row->state);
    if ((resolve_kind != 3 && row_state != 2) ||
        (resolve_kind == 3 && row_state != 2 && row_state != 3)) {
        return PRIVACY_RESOLVE_NOT_ACTIVE;
    }
    if (row->ordinal != ordinal || row->generation != 1 ||
        row->registry_handle != 1 || row->registry_generation != 1 ||
        row->text_domain == 0 || row->text_authority == 0) {
        return PRIVACY_RESOLVE_CORRUPT;
    }
    if (resolve_kind == 1) {
        u32 bind_status = bind_surface_privacy(surface_handle, entry);
        if (bind_status != PRIVACY_RESOLVE_OK) {
            return bind_status;
        }
    }
    out->abi_version = 1;
    out->bytes = 128;
    out->descriptor_handle = entry->descriptor_handle;
    out->registry_handle = 1;
    out->registry_generation = surface_state.privacy_generation;
    out->ordinal = ordinal;
    out->owner_handle = (u64)ordinal + 1ull;
    out->owner_generation = row->generation;
    out->root_generation = surface_state.privacy_generation;
    out->text_domain = row->text_domain;
    out->text_authority = row->text_authority;
    bytes_copy(out->descriptor_digest, entry->descriptor_digest, 32);
    return PRIVACY_RESOLVE_OK;
}

PUBLIC u32 __tetra_surface_text_privacy_context_v1(u64 ordinal,
                                                    u64 *out,
                                                    u64 out_bytes) {
    if (out == (u64 *)0 || ((uptr)out & 63u) != 0 || out_bytes != 64 ||
        load32(&surface_state.state) != 2 ||
        ordinal >= surface_state.privacy_count ||
        surface_state.privacy_generation != 1) {
        return PRIVACY_RESOLVE_INVALID_ARGUMENT;
    }
    SurfacePrivacyEntry *entry = &surface_state.privacy_entries[ordinal];
    if (entry->descriptor_handle != ((1ull << 32) | (ordinal + 1ull)) ||
        bytes_are_zero(entry->descriptor_digest, 32)) {
        return PRIVACY_RESOLVE_CORRUPT;
    }
    out[0] = entry->descriptor_handle;
    out[1] = 1;
    out[2] = 1;
    out[3] = ordinal;
    for (u32 index = 0; index < 4; ++index) {
        out[4 + index] = read_le64(entry->descriptor_digest + index * 8u);
    }
    return PRIVACY_RESOLVE_OK;
}

static int valid_user_range(u64 pointer, u64 bytes, u64 alignment);

static void surface_text_lock(void) {
    for (;;) {
        u32 expected = 0;
        if (cas32(&surface_state.text_lock, &expected, 1)) {
            return;
        }
        if (expected != 1 || !futex_wait(&surface_state.text_lock, 1)) {
            fatal70();
        }
    }
}

static void surface_text_unlock(void) {
    store32(&surface_state.text_lock, 0);
    futex_wake_all(&surface_state.text_lock);
}

static void surface_text_buffers_map_locked(void) {
    if (surface_text_call_buffer != (u8 *)0 &&
        surface_text_result_buffer != (u8 *)0) {
        return;
    }
    if (surface_text_call_buffer != (u8 *)0 ||
        surface_text_result_buffer != (u8 *)0) {
        fatal70();
    }
    u8 *call = (u8 *)map_read_write(SURFACE_TEXT_CALL_MAX_BYTES);
    if (call == (u8 *)0) {
        fatal70();
    }
    u8 *result = (u8 *)map_read_write(SURFACE_TEXT_RESULT_MAX_BYTES);
    if (result == (u8 *)0) {
        (void)unmap(call, SURFACE_TEXT_CALL_MAX_BYTES);
        fatal70();
    }
    surface_text_call_buffer = call;
    surface_text_result_buffer = result;
}

static void surface_text_buffers_zero_locked(void) {
    if (surface_text_call_buffer != (u8 *)0) {
        bytes_zero(surface_text_call_buffer, SURFACE_TEXT_CALL_MAX_BYTES);
    }
    if (surface_text_result_buffer != (u8 *)0) {
        bytes_zero(surface_text_result_buffer, SURFACE_TEXT_RESULT_MAX_BYTES);
    }
}

static void surface_text_buffers_unmap_locked(void) {
    surface_text_buffers_zero_locked();
    if (surface_text_call_buffer != (u8 *)0 &&
        !unmap(surface_text_call_buffer, SURFACE_TEXT_CALL_MAX_BYTES)) {
        fatal70();
    }
    if (surface_text_result_buffer != (u8 *)0 &&
        !unmap(surface_text_result_buffer, SURFACE_TEXT_RESULT_MAX_BYTES)) {
        fatal70();
    }
    surface_text_call_buffer = (u8 *)0;
    surface_text_result_buffer = (u8 *)0;
}

static u32 text_u32(const u8 *bytes, u32 offset) {
    return read_le32(bytes + offset);
}

static u64 text_u64(const u8 *bytes, u32 offset) {
    return read_le64(bytes + offset);
}

static int text_optional_user_range(u64 pointer, u64 bytes) {
    if (bytes == 0) {
        return pointer == 0 || pointer <= 0x00007fffffffffffull;
    }
    return valid_user_range(pointer, bytes, 1);
}

static int text_ranges_overlap(u64 first, u64 first_bytes,
                               u64 second, u64 second_bytes) {
    if (first_bytes == 0 || second_bytes == 0) {
        return 0;
    }
    return first < second + second_bytes && second < first + first_bytes;
}

static int text_align64(u64 bytes, u32 *out) {
    if (bytes > SURFACE_TEXT_CALL_MAX_BYTES - 63u) {
        return 0;
    }
    u64 aligned = (bytes + 63u) & ~63ull;
    if (aligned > SURFACE_TEXT_CALL_MAX_BYTES) {
        return 0;
    }
    *out = (u32)aligned;
    return 1;
}

static int text_analyze_utf8(const u8 *bytes, u64 count,
                             u64 *scalars_out, u64 *lines_out) {
    u64 scalars = 0;
    u64 lines = 0;
    u64 at = 0;
    while (at < count) {
        u8 first = bytes[at++];
        u32 scalar = first;
        u32 more = 0;
        u32 minimum = 0;
        if (first < 0x80u) {
            if (first == '\n') {
                ++lines;
            }
        } else if (first >= 0xc2u && first <= 0xdfu) {
            scalar = first & 0x1fu;
            more = 1;
            minimum = 0x80u;
        } else if (first >= 0xe0u && first <= 0xefu) {
            scalar = first & 0x0fu;
            more = 2;
            minimum = 0x800u;
        } else if (first >= 0xf0u && first <= 0xf4u) {
            scalar = first & 0x07u;
            more = 3;
            minimum = 0x10000u;
        } else {
            return 0;
        }
        if (more > count - at) {
            return 0;
        }
        for (u32 index = 0; index < more; ++index) {
            u8 continuation = bytes[at++];
            if ((continuation & 0xc0u) != 0x80u) {
                return 0;
            }
            scalar = (scalar << 6) | (continuation & 0x3fu);
        }
        if ((more != 0 && scalar < minimum) || scalar > 0x10ffffu ||
            (scalar >= 0xd800u && scalar <= 0xdfffu)) {
            return 0;
        }
        ++scalars;
    }
    *scalars_out = scalars;
    *lines_out = lines;
    return 1;
}

static int text_grapheme_byte_offset(const u8 *bytes, u64 count,
                                     u64 ordinal, u64 *offset_out) {
    u64 scalar = 0;
    u64 at = 0;
    if (ordinal == 0) {
        *offset_out = 0;
        return 1;
    }
    while (at < count) {
        u8 first = bytes[at++];
        u32 more = 0;
        if (first < 0x80u) {
            more = 0;
        } else if (first <= 0xdfu) {
            more = 1;
        } else if (first <= 0xefu) {
            more = 2;
        } else {
            more = 3;
        }
        at += more;
        ++scalar;
        if (scalar == ordinal) {
            *offset_out = at;
            return 1;
        }
    }
    return 0;
}

static int text_expected_shape(u32 kind, u32 *args, u32 *returns) {
    switch (kind) {
    case TEXT_CALL_OPEN: *args = 13; *returns = 19; return 1;
    case TEXT_CALL_CLOSE: *args = 1; *returns = 3; return 1;
    case TEXT_CALL_STATE: *args = 1; *returns = 18; return 1;
    case TEXT_CALL_FOCUS: *args = 2; *returns = 19; return 1;
    case TEXT_CALL_SELECTION: *args = 8; *returns = 19; return 1;
    case TEXT_CALL_MOVE: *args = 3; *returns = 19; return 1;
    case TEXT_CALL_INSERT: *args = 3; *returns = 19; return 1;
    case TEXT_CALL_REPLACE: *args = 10; *returns = 19; return 1;
    case TEXT_CALL_DELETE_BACKWARD:
    case TEXT_CALL_DELETE_FORWARD:
    case TEXT_CALL_UNDO:
    case TEXT_CALL_REDO:
        *args = 1; *returns = 19; return 1;
    case TEXT_CALL_COPY_UTF8: *args = 10; *returns = 5; return 1;
    case TEXT_CALL_LAYOUT_START: *args = 11; *returns = 4; return 1;
    case TEXT_CALL_LAYOUT_POLL: *args = 2; *returns = 10; return 1;
    case TEXT_CALL_LAYOUT_CANCEL:
    case TEXT_CALL_INPUT_APPLY:
    case TEXT_CALL_CLIPBOARD_COPY:
    case TEXT_CALL_CLIPBOARD_CUT:
    case TEXT_CALL_CLIPBOARD_PASTE:
        *args = 2; *returns = 19; return 1;
    default:
        return 0;
    }
}

static int text_validate_call_tail(const u8 *call, u32 total,
                                   u32 used_end) {
    return used_end <= total &&
           bytes_are_zero(call + used_end, (u64)total - used_end);
}

static int text_validate_call_block(const u8 *call, u32 call_bytes) {
    if (call == (const u8 *)0 || ((uptr)call & 63u) != 0 ||
        call_bytes < SURFACE_TEXT_CALL_HEADER_BYTES ||
        call_bytes > SURFACE_TEXT_CALL_MAX_BYTES ||
        (call_bytes & 63u) != 0 || text_u32(call, 0) != 1 ||
        text_u32(call, 4) != SURFACE_TEXT_CALL_HEADER_BYTES ||
        text_u32(call, 8) != call_bytes || text_u64(call, 16) == 0 ||
        text_u32(call, 164) != 0 ||
        !bytes_equal(call + 200, surface_text_source_api_digest, 32) ||
        !bytes_equal(call + 232, surface_text_source_abi_digest, 32) ||
        !bytes_equal(call + 264, surface_text_profile_digest, 32) ||
        !bytes_are_zero(call + 328, 56)) {
        return 0;
    }
    u32 kind = text_u32(call, 12);
    u32 ignored_args = 0;
    u32 ignored_returns = 0;
    if (!text_expected_shape(kind, &ignored_args, &ignored_returns) ||
        bytes_are_zero(call + 168, 32)) {
        return 0;
    }
    bytes_copy(surface_text_result_buffer, call, call_bytes);
    bytes_zero(surface_text_result_buffer + 296, 32);
    u8 digest[32];
    sha256(surface_text_result_buffer, call_bytes, digest);
    if (!bytes_equal(digest, call + 296, 32)) {
        return 0;
    }

    u64 editor = text_u64(call, 24);
    u64 auxiliary = text_u64(call, 32);
    u64 window = text_u64(call, 40);
    u64 document = text_u64(call, 48);
    u64 selection = text_u64(call, 56);
    u64 anchor = text_u64(call, 64);
    u64 focus = text_u64(call, 72);
    u32 anchor_affinity = text_u32(call, 80);
    u32 focus_affinity = text_u32(call, 84);
    u32 motion = text_u32(call, 88);
    u32 flags = text_u32(call, 92);
    u32 output_capacity = text_u32(call, 136);
    u32 initial_offset = text_u32(call, 140);
    u32 initial_bytes = text_u32(call, 144);
    u32 name_offset = text_u32(call, 148);
    u32 name_bytes = text_u32(call, 152);
    u32 payload_offset = text_u32(call, 156);
    u32 payload_bytes = text_u32(call, 160);

    if (kind == TEXT_CALL_OPEN) {
        u64 used = (u64)SURFACE_TEXT_CALL_HEADER_BYTES + initial_bytes + name_bytes;
        u32 aligned = 0;
        if (call_bytes > SURFACE_TEXT_OPEN_MAX_BYTES || editor != 0 ||
            auxiliary != 0 || window == 0 || document != 0 || selection != 0 ||
            anchor != 0 || focus != 0 || anchor_affinity != 0 ||
            focus_affinity != 0 || motion != 0 || flags != 0 ||
            !bytes_are_zero(call + 96, 28) || text_u32(call, 120) != 0 ||
            text_u32(call, 124) > 2 || text_u32(call, 128) > 7 ||
            (text_u32(call, 132) & ~15u) != 0 ||
            ((text_u32(call, 132) & 8u) != 0 &&
             (text_u32(call, 132) & 1u) == 0) || output_capacity != 0 ||
            initial_offset != SURFACE_TEXT_CALL_HEADER_BYTES ||
            name_offset != SURFACE_TEXT_CALL_HEADER_BYTES + initial_bytes ||
            name_bytes > 4096u || payload_offset != 0 || payload_bytes != 0 ||
            !text_align64(used, &aligned) || aligned != call_bytes ||
            !text_validate_call_tail(call, call_bytes, (u32)used)) {
            return 0;
        }
        return 1;
    }

    if (editor == 0 || document == 0 || document > 0x7fffffffffffffffull ||
        window != 0 || initial_offset != 0 || initial_bytes != 0 ||
        name_offset != 0 || name_bytes != 0) {
        return 0;
    }
    int carries_selection = kind == TEXT_CALL_SELECTION ||
                            kind == TEXT_CALL_REPLACE ||
                            kind == TEXT_CALL_COPY_UTF8;
    if (carries_selection) {
        if (selection != document || anchor_affinity < 1 ||
            anchor_affinity > 2 || focus_affinity < 1 ||
            focus_affinity > 2) {
            return 0;
        }
    } else if (selection != 0 || anchor != 0 || focus != 0 ||
               anchor_affinity != 0 || focus_affinity != 0) {
        return 0;
    }
    if (kind == TEXT_CALL_FOCUS) {
        if (flags > 1 || motion != 0) return 0;
    } else if (kind == TEXT_CALL_MOVE) {
        if (motion < 1 || motion > 10 || (flags & ~2u) != 0) return 0;
    } else if (flags != 0 || motion != 0) {
        return 0;
    }
    int carries_auxiliary = kind == TEXT_CALL_LAYOUT_POLL ||
                            kind == TEXT_CALL_LAYOUT_CANCEL ||
                            kind == TEXT_CALL_INPUT_APPLY ||
                            kind == TEXT_CALL_CLIPBOARD_COPY ||
                            kind == TEXT_CALL_CLIPBOARD_CUT ||
                            kind == TEXT_CALL_CLIPBOARD_PASTE;
    if ((carries_auxiliary && auxiliary == 0) ||
        (!carries_auxiliary && auxiliary != 0)) {
        return 0;
    }
    if (kind == TEXT_CALL_COPY_UTF8) {
        if (payload_offset != 0 || payload_bytes != 0 ||
            !bytes_are_zero(call + 96, 40) ||
            !bytes_are_zero(call + 140, 24) || call_bytes != 384) {
            return 0;
        }
        return 1;
    }
    if (output_capacity != 0) {
        return 0;
    }
    if (kind == TEXT_CALL_INSERT || kind == TEXT_CALL_REPLACE) {
        u64 used = (u64)SURFACE_TEXT_CALL_HEADER_BYTES + payload_bytes;
        u32 aligned = 0;
        if (payload_offset != SURFACE_TEXT_CALL_HEADER_BYTES ||
            !bytes_are_zero(call + 96, 40) ||
            !bytes_are_zero(call + 140, 16) ||
            !text_align64(used, &aligned) || aligned != call_bytes ||
            !text_validate_call_tail(call, call_bytes, (u32)used)) {
            return 0;
        }
        return 1;
    }
    if (payload_offset != 0 || payload_bytes != 0 || call_bytes != 384) {
        return 0;
    }
    if (kind == TEXT_CALL_LAYOUT_START) {
        if (text_u32(call, 120) == 0 || text_u32(call, 124) > 2 ||
            text_u32(call, 128) > 7 ||
            (text_u32(call, 132) & ~8u) != 0) {
            return 0;
        }
    } else if (!bytes_are_zero(call + 96, 40)) {
        return 0;
    }
    return 1;
}

static u32 text_status_for_privacy_resolve(u32 status, u32 *diagnostic) {
    *diagnostic = 0;
    switch (status) {
    case PRIVACY_RESOLVE_NOT_ACTIVE:
        return TEXT_STATUS_HOST_DEAD;
    case PRIVACY_RESOLVE_STALE_IDENTITY:
        *diagnostic = TEXT_DIAGNOSTIC_STALE_INPUT;
        return TEXT_STATUS_STALE_GENERATION;
    case PRIVACY_RESOLVE_DENIED:
        *diagnostic = TEXT_DIAGNOSTIC_PRIVACY;
        return TEXT_STATUS_PRIVACY_DENIED;
    case PRIVACY_RESOLVE_INVALID_ARGUMENT:
    case PRIVACY_RESOLVE_ABI_MISMATCH:
        *diagnostic = TEXT_DIAGNOSTIC_DIGEST;
        return TEXT_STATUS_ABI_MISMATCH;
    case PRIVACY_RESOLVE_CORRUPT:
        fatal70();
    default:
        *diagnostic = TEXT_DIAGNOSTIC_INTERNAL_INVARIANT;
        return TEXT_STATUS_CORRUPT;
    }
}

static int text_resolve_pair(const u8 digest[32], u64 surface_handle,
                             u32 resolve_kind,
                             SurfacePrivacyResolveOutput *resolved,
                             u32 *status_out, u32 *diagnostic_out) {
    bytes_zero(resolved, sizeof(*resolved));
    u32 status = __tetra_surface_text_privacy_resolve_v1(
        digest, 32, surface_handle, resolve_kind, resolved, 128);
    if (status != PRIVACY_RESOLVE_OK) {
        if (!bytes_are_zero(resolved, sizeof(*resolved))) {
            fatal70();
        }
        *status_out = text_status_for_privacy_resolve(status, diagnostic_out);
        return 0;
    }
    if (resolved->abi_version != 1 || resolved->bytes != 128 ||
        resolved->registry_handle != 1 || resolved->registry_generation != 1 ||
        resolved->root_generation != 1 || resolved->ordinal >= SURFACE_OWNER_ROWS ||
        resolved->owner_handle != (u64)resolved->ordinal + 1ull ||
        resolved->owner_generation != 1 || resolved->text_domain == 0 ||
        resolved->text_authority == 0 ||
        !bytes_equal(resolved->descriptor_digest, digest, 32) ||
        !bytes_are_zero(resolved->reserved1, sizeof(resolved->reserved1))) {
        fatal70();
    }
    return 1;
}

static int text_allocate(const u8 digest[32], u64 surface_handle,
                         u32 resolve_kind, u64 requested,
                         SurfaceTextAllocation *allocation,
                         u32 *status_out, u32 *diagnostic_out) {
    SurfacePrivacyResolveOutput resolved ALIGN64;
    bytes_zero(allocation, sizeof(*allocation));
    if (!text_resolve_pair(digest, surface_handle, resolve_kind, &resolved,
                           status_out, diagnostic_out)) {
        return 0;
    }
    u64 memory_status = __tetra_memory_allocate_v2(
        requested, 16, resolved.text_domain, resolved.text_authority,
        allocation);
    u64 domain = resolved.text_domain;
    u64 authority = resolved.text_authority;
    bytes_zero(&resolved, sizeof(resolved));
    if (memory_status != 0) {
        if ((u32)memory_status == 4u || (u32)memory_status == 5u) {
            if (!bytes_are_zero(allocation, 40)) {
                fatal70();
            }
            *status_out = TEXT_STATUS_PROCESS_LIMIT;
            *diagnostic_out = TEXT_DIAGNOSTIC_DOCUMENT_LIMIT;
            return 0;
        }
        fatal70();
    }
    if (allocation->payload == 0 || allocation->token == 0 ||
        allocation->usable_bytes < requested || allocation->domain != domain ||
        allocation->authority != authority ||
        !bytes_are_zero(allocation->reserved, sizeof(allocation->reserved))) {
        fatal70();
    }
    return 1;
}

static void text_drop(const u8 digest[32], u64 payload, u64 token,
                      u64 usable_bytes, u32 resolve_kind) {
    if (payload == 0 || token == 0 || usable_bytes == 0) {
        fatal70();
    }
    u32 status = 0;
    u32 diagnostic = 0;
    SurfacePrivacyResolveOutput resolved ALIGN64;
    if (!text_resolve_pair(digest, 0, resolve_kind, &resolved,
                           &status, &diagnostic)) {
        fatal70();
    }
    if (__tetra_memory_drop_begin_v2(payload, token, resolved.text_domain,
                                     resolved.text_authority) != 0) {
        fatal70();
    }
    bytes_zero(&resolved, sizeof(resolved));
    bytes_zero((void *)(uptr)payload, usable_bytes);
    if (!text_resolve_pair(digest, 0, resolve_kind, &resolved,
                           &status, &diagnostic)) {
        fatal70();
    }
    if (__tetra_memory_drop_finish_v2(payload, token, resolved.text_domain,
                                      resolved.text_authority) != 0) {
        fatal70();
    }
    bytes_zero(&resolved, sizeof(resolved));
}

static SurfaceTextEditor *text_editor_for_handle(u64 handle) {
    u32 low = (u32)handle;
    u32 generation = (u32)(handle >> 32);
    if (low == 0 || low > SURFACE_TEXT_EDITOR_LIMIT || generation == 0) {
        return (SurfaceTextEditor *)0;
    }
    SurfaceTextEditor *editor = &surface_state.text_editors[low - 1u];
    if (load32(&editor->state) != 1 || editor->generation != generation ||
        editor->handle != handle || editor->payload == 0 || editor->token == 0 ||
        editor->usable_bytes == 0 || editor->text_bytes > editor->usable_bytes ||
        editor->document_generation == 0 || editor->snapshot_generation == 0 ||
        bytes_are_zero(editor->descriptor_digest, 32)) {
        return (SurfaceTextEditor *)0;
    }
    return editor;
}

static SurfaceTextEditor *text_free_editor(void) {
    for (u32 index = 0; index < SURFACE_TEXT_EDITOR_LIMIT; ++index) {
        SurfaceTextEditor *editor = &surface_state.text_editors[index];
        if (load32(&editor->state) == 0) {
            if (editor->generation == 0) {
                editor->generation = 1;
            }
            return editor;
        }
    }
    return (SurfaceTextEditor *)0;
}

static void text_document_digest(SurfaceTextEditor *editor, u8 out[32]) {
    static const u8 prefix[] = "tetra.text.document-content.v1";
    u8 flags[4];
    u8 text_bytes[8];
    write_le32(flags, editor->flags & 15u);
    write_le64(text_bytes, editor->text_bytes);
    SHA256Context context;
    sha256_start(&context);
    sha256_update(&context, prefix, sizeof(prefix));
    sha256_update(&context, flags, sizeof(flags));
    sha256_update(&context, surface_text_profile_digest, 32);
    sha256_update(&context, editor->descriptor_digest, 32);
    sha256_update(&context, text_bytes, sizeof(text_bytes));
    sha256_update(&context, (const void *)(uptr)editor->payload,
                  editor->text_bytes);
    sha256_finish(&context, out);
}

static int text_fill_state(SurfaceTextEditor *editor, u8 *state) {
    u64 scalars = 0;
    u64 lines = 0;
    if (!text_analyze_utf8((const u8 *)(uptr)editor->payload,
                           editor->text_bytes, &scalars, &lines) ||
        editor->anchor_grapheme > scalars || editor->focus_grapheme > scalars ||
        editor->anchor_affinity < 1 || editor->anchor_affinity > 2 ||
        editor->focus_affinity < 1 || editor->focus_affinity > 2) {
        return 0;
    }
    bytes_zero(state, SURFACE_TEXT_RESULT_STATE_BYTES);
    write_le64(state + 0, editor->document_generation);
    write_le64(state + 8, editor->snapshot_generation);
    write_le64(state + 16, editor->text_bytes);
    write_le64(state + 24, scalars);
    write_le64(state + 32, scalars);
    write_le64(state + 40, lines);
    write_le64(state + 48, lines + 1ull);
    write_le64(state + 56, editor->document_generation);
    write_le64(state + 64, editor->anchor_grapheme);
    write_le64(state + 72, editor->focus_grapheme);
    write_le32(state + 80, editor->anchor_affinity);
    write_le32(state + 84, editor->focus_affinity);
    u32 state_flags = 0;
    if ((editor->flags & 0x100u) != 0) state_flags |= 2u;
    if ((editor->flags & 0x200u) != 0) state_flags |= 4u;
    write_le32(state + 88, state_flags);
    text_document_digest(editor, state + 96);
    bytes_copy(state + 128, surface_text_profile_digest, 32);
    return !bytes_are_zero(state + 96, 32);
}

static int text_begin_result(const u8 *call, u8 *result, u32 capacity,
                             u32 total, u32 outcome, u32 status,
                             u32 diagnostic, u32 flags) {
    if (result == (u8 *)0 || ((uptr)result & 63u) != 0 ||
        total < SURFACE_TEXT_RESULT_PAYLOAD_OFFSET ||
        total > capacity || total > SURFACE_TEXT_RESULT_MAX_BYTES) {
        return 0;
    }
    bytes_zero(result, total);
    write_le32(result + 0, 1);
    write_le32(result + 4, SURFACE_TEXT_RESULT_HEADER_BYTES);
    write_le32(result + 8, total);
    write_le32(result + 12, text_u32(call, 12));
    write_le64(result + 16, text_u64(call, 16));
    write_le32(result + 24, outcome);
    write_le32(result + 28, status);
    write_le32(result + 32, diagnostic);
    write_le32(result + 36, flags);
    bytes_copy(result + 96, call + 168, 32);
    bytes_copy(result + 128, surface_text_source_api_digest, 32);
    bytes_copy(result + 160, surface_text_source_abi_digest, 32);
    bytes_copy(result + 192, surface_text_profile_digest, 32);
    return 1;
}

static u32 text_finish_result(u8 *result) {
    u32 total = text_u32(result, 8);
    bytes_zero(result + 224, 32);
    sha256(result, total, result + 224);
    return total;
}

static u32 text_failure_result(const u8 *call, u8 *result, u32 capacity,
                               u32 status, u32 diagnostic) {
    u32 outcome = text_u32(call, 12) == TEXT_CALL_CLOSE ?
                  TEXT_OUTCOME_CLOSED_WITH_FAILURE : TEXT_OUTCOME_FAILED;
    if (!text_begin_result(call, result, capacity, 512, outcome,
                           status, diagnostic, 0)) {
        return 0;
    }
    return text_finish_result(result);
}

static u32 text_state_result(const u8 *call, u8 *result, u32 capacity,
                             SurfaceTextEditor *editor, u32 outcome,
                             int include_owner) {
    u32 flags = TEXT_RESULT_HAS_TEXT_STATE;
    if (include_owner) flags |= TEXT_RESULT_HAS_OWNER;
    if (!text_begin_result(call, result, capacity, 512, outcome,
                           TEXT_STATUS_OK, 0, flags)) {
        return 0;
    }
    if (include_owner) {
        write_le64(result + 40, editor->handle);
    }
    write_le64(result + 48, editor->handle);
    write_le64(result + 64, editor->document_generation);
    write_le64(result + 72, editor->snapshot_generation);
    write_le32(result + 80, 256);
    write_le32(result + 84, 192);
    if (!text_fill_state(editor, result + 256)) {
        fatal70();
    }
    return text_finish_result(result);
}

static SurfaceTextEditor *text_editor_for_call(const u8 *call,
                                               u32 *status,
                                               u32 *diagnostic) {
    SurfaceTextEditor *editor = text_editor_for_handle(text_u64(call, 24));
    if (editor == (SurfaceTextEditor *)0 ||
        text_u64(call, 48) != editor->document_generation) {
        *status = TEXT_STATUS_STALE_GENERATION;
        *diagnostic = TEXT_DIAGNOSTIC_STALE_INPUT;
        return (SurfaceTextEditor *)0;
    }
    if (!bytes_equal(editor->descriptor_digest, call + 168, 32)) {
        *status = TEXT_STATUS_PRIVACY_DENIED;
        *diagnostic = TEXT_DIAGNOSTIC_PRIVACY;
        return (SurfaceTextEditor *)0;
    }
    return editor;
}

static u32 text_provider_open(const u8 *call, u8 *result, u32 capacity) {
    u32 initial_bytes = text_u32(call, 144);
    u32 name_bytes = text_u32(call, 152);
    const u8 *initial = call + text_u32(call, 140);
    const u8 *name = call + text_u32(call, 148);
    u64 scalars = 0;
    u64 lines = 0;
    u64 name_scalars = 0;
    u64 name_lines = 0;
    if (!text_analyze_utf8(initial, initial_bytes, &scalars, &lines) ||
        !text_analyze_utf8(name, name_bytes, &name_scalars, &name_lines)) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_INVALID,
                                   TEXT_DIAGNOSTIC_INVALID_UTF8);
    }
    (void)lines;
    (void)name_scalars;
    (void)name_lines;
    SurfaceTextEditor *editor = text_free_editor();
    if (editor == (SurfaceTextEditor *)0) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_PROCESS_LIMIT,
                                   TEXT_DIAGNOSTIC_DOCUMENT_LIMIT);
    }
    u64 requested = initial_bytes < 16u ? 16u : initial_bytes;
    if (requested > SURFACE_TEXT_LIVE_TEXT_LIMIT) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_PROCESS_LIMIT,
                                   TEXT_DIAGNOSTIC_DOCUMENT_LIMIT);
    }
    SurfaceTextAllocation allocation ALIGN64;
    u32 status = 0;
    u32 diagnostic = 0;
    if (!text_allocate(call + 168, text_u64(call, 40),
                       1, requested, &allocation, &status, &diagnostic)) {
        return text_failure_result(call, result, capacity, status, diagnostic);
    }
    bytes_copy((void *)(uptr)allocation.payload, initial, initial_bytes);
    u32 index = (u32)(editor - surface_state.text_editors);
    editor->handle = ((u64)editor->generation << 32) | ((u64)index + 1ull);
    editor->surface_handle = text_u64(call, 40);
    editor->payload = allocation.payload;
    editor->token = allocation.token;
    editor->usable_bytes = allocation.usable_bytes;
    editor->text_bytes = initial_bytes;
    editor->document_generation = 1;
    editor->snapshot_generation = 1;
    editor->anchor_grapheme = scalars;
    editor->focus_grapheme = scalars;
    editor->anchor_affinity = 2;
    editor->focus_affinity = 2;
    editor->flags = text_u32(call, 132);
    bytes_copy(editor->descriptor_digest, call + 168, 32);
    store32(&editor->state, 1);
    return text_state_result(call, result, capacity, editor,
                             TEXT_OUTCOME_OPENED, 1);
}

static u32 text_provider_close(const u8 *call, u8 *result, u32 capacity,
                               SurfaceTextEditor *editor) {
    text_drop(editor->descriptor_digest, editor->payload, editor->token,
              editor->usable_bytes, 2);
    if (!text_begin_result(call, result, capacity, 512,
                           TEXT_OUTCOME_CLOSED, TEXT_STATUS_OK, 0, 0)) {
        fatal70();
    }
    u32 generation = editor->generation;
    bytes_zero(editor, sizeof(*editor));
    if (generation == 0xffffffffu) {
        editor->generation = generation;
        store32(&editor->state, 3);
    } else {
        editor->generation = generation + 1u;
    }
    return text_finish_result(result);
}

static u32 text_provider_focus(const u8 *call, u8 *result, u32 capacity,
                               SurfaceTextEditor *editor) {
    u32 wanted = text_u32(call, 92) & 1u;
    u32 current = (editor->flags >> 10) & 1u;
    u32 outcome = TEXT_OUTCOME_UNCHANGED;
    if (wanted != current) {
        if (editor->snapshot_generation == 0x7fffffffffffffffull) {
            return text_failure_result(call, result, capacity,
                                       TEXT_STATUS_PROCESS_LIMIT,
                                       TEXT_DIAGNOSTIC_GENERATION_LIMIT);
        }
        editor->flags = (editor->flags & ~(1u << 10)) | (wanted << 10);
        ++editor->snapshot_generation;
        outcome = TEXT_OUTCOME_STATE_CHANGED;
    }
    return text_state_result(call, result, capacity, editor, outcome, 0);
}

static u32 text_provider_selection(const u8 *call, u8 *result, u32 capacity,
                                   SurfaceTextEditor *editor) {
    u64 scalars = 0;
    u64 lines = 0;
    if (text_u64(call, 56) != editor->document_generation ||
        !text_analyze_utf8((const u8 *)(uptr)editor->payload,
                           editor->text_bytes, &scalars, &lines) ||
        text_u64(call, 64) > scalars || text_u64(call, 72) > scalars) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_STALE_GENERATION,
                                   TEXT_DIAGNOSTIC_STALE_INPUT);
    }
    (void)lines;
    u64 anchor = text_u64(call, 64);
    u64 focus = text_u64(call, 72);
    u32 anchor_affinity = text_u32(call, 80);
    u32 focus_affinity = text_u32(call, 84);
    u32 outcome = TEXT_OUTCOME_UNCHANGED;
    if (anchor != editor->anchor_grapheme || focus != editor->focus_grapheme ||
        anchor_affinity != editor->anchor_affinity ||
        focus_affinity != editor->focus_affinity) {
        if (editor->snapshot_generation == 0x7fffffffffffffffull) {
            return text_failure_result(call, result, capacity,
                                       TEXT_STATUS_PROCESS_LIMIT,
                                       TEXT_DIAGNOSTIC_GENERATION_LIMIT);
        }
        editor->anchor_grapheme = anchor;
        editor->focus_grapheme = focus;
        editor->anchor_affinity = anchor_affinity;
        editor->focus_affinity = focus_affinity;
        ++editor->snapshot_generation;
        outcome = TEXT_OUTCOME_STATE_CHANGED;
    }
    return text_state_result(call, result, capacity, editor, outcome, 0);
}

static u64 text_growth_capacity(u64 current, u64 required) {
    u64 capacity = current < 16u ? 16u : current;
    while (capacity < required) {
        if (capacity > SURFACE_TEXT_LIVE_TEXT_LIMIT / 2u) {
            capacity = SURFACE_TEXT_LIVE_TEXT_LIMIT;
            break;
        }
        capacity *= 2u;
    }
    return capacity;
}

static u32 text_provider_mutate(const u8 *call, u8 *result, u32 capacity,
                                SurfaceTextEditor *editor) {
    if ((editor->flags & 2u) != 0) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_INVALID_STATE,
                                   TEXT_DIAGNOSTIC_IME_STATE);
    }
    u32 kind = text_u32(call, 12);
    const u8 *inserted = call + text_u32(call, 156);
    u64 inserted_bytes = text_u32(call, 160);
    u64 inserted_scalars = 0;
    u64 inserted_lines = 0;
    if (!text_analyze_utf8(inserted, inserted_bytes,
                           &inserted_scalars, &inserted_lines)) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_INVALID,
                                   TEXT_DIAGNOSTIC_INVALID_UTF8);
    }
    (void)inserted_lines;
    u64 anchor = editor->anchor_grapheme;
    u64 focus = editor->focus_grapheme;
    if (kind == TEXT_CALL_REPLACE) {
        if (text_u64(call, 56) != editor->document_generation) {
            return text_failure_result(call, result, capacity,
                                       TEXT_STATUS_STALE_GENERATION,
                                       TEXT_DIAGNOSTIC_STALE_INPUT);
        }
        anchor = text_u64(call, 64);
        focus = text_u64(call, 72);
    }
    u64 first_ordinal = anchor < focus ? anchor : focus;
    u64 last_ordinal = anchor < focus ? focus : anchor;
    u64 first_byte = 0;
    u64 last_byte = 0;
    const u8 *old_payload = (const u8 *)(uptr)editor->payload;
    if (!text_grapheme_byte_offset(old_payload, editor->text_bytes,
                                   first_ordinal, &first_byte) ||
        !text_grapheme_byte_offset(old_payload, editor->text_bytes,
                                   last_ordinal, &last_byte)) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_INVALID,
                                   TEXT_DIAGNOSTIC_INVALID_BOUNDARY);
    }
    if (first_byte > last_byte || last_byte > editor->text_bytes ||
        inserted_bytes > SURFACE_TEXT_LIVE_TEXT_LIMIT - first_byte ||
        editor->text_bytes - last_byte >
            SURFACE_TEXT_LIVE_TEXT_LIMIT - first_byte - inserted_bytes) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_PROCESS_LIMIT,
                                   TEXT_DIAGNOSTIC_DOCUMENT_LIMIT);
    }
    u64 suffix_bytes = editor->text_bytes - last_byte;
    u64 new_bytes = first_byte + inserted_bytes + suffix_bytes;
    if (new_bytes == editor->text_bytes && first_byte == last_byte &&
        inserted_bytes == 0) {
        return text_state_result(call, result, capacity, editor,
                                 TEXT_OUTCOME_UNCHANGED, 0);
    }
    if (editor->document_generation == 0x7fffffffffffffffull ||
        editor->snapshot_generation == 0x7fffffffffffffffull) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_PROCESS_LIMIT,
                                   TEXT_DIAGNOSTIC_GENERATION_LIMIT);
    }
    if (new_bytes > editor->usable_bytes) {
        u64 requested = text_growth_capacity(editor->usable_bytes, new_bytes);
        if (requested < new_bytes || requested > SURFACE_TEXT_LIVE_TEXT_LIMIT) {
            return text_failure_result(call, result, capacity,
                                       TEXT_STATUS_PROCESS_LIMIT,
                                       TEXT_DIAGNOSTIC_DOCUMENT_LIMIT);
        }
        SurfaceTextAllocation allocation ALIGN64;
        u32 status = 0;
        u32 diagnostic = 0;
        if (!text_allocate(editor->descriptor_digest, 0, 2, requested,
                           &allocation, &status, &diagnostic)) {
            return text_failure_result(call, result, capacity,
                                       status, diagnostic);
        }
        u8 *fresh = (u8 *)(uptr)allocation.payload;
        bytes_copy(fresh, old_payload, first_byte);
        bytes_copy(fresh + first_byte, inserted, inserted_bytes);
        bytes_copy(fresh + first_byte + inserted_bytes,
                   old_payload + last_byte, suffix_bytes);
        u64 old_address = editor->payload;
        u64 old_token = editor->token;
        u64 old_usable = editor->usable_bytes;
        editor->payload = allocation.payload;
        editor->token = allocation.token;
        editor->usable_bytes = allocation.usable_bytes;
        text_drop(editor->descriptor_digest, old_address, old_token,
                  old_usable, 2);
    } else {
        u8 *payload = (u8 *)(uptr)editor->payload;
        bytes_move(payload + first_byte + inserted_bytes,
                   payload + last_byte, suffix_bytes);
        bytes_copy(payload + first_byte, inserted, inserted_bytes);
        if (editor->text_bytes > new_bytes) {
            bytes_zero(payload + new_bytes, editor->text_bytes - new_bytes);
        }
    }
    editor->text_bytes = new_bytes;
    ++editor->document_generation;
    ++editor->snapshot_generation;
    editor->anchor_grapheme = first_ordinal + inserted_scalars;
    editor->focus_grapheme = editor->anchor_grapheme;
    editor->anchor_affinity = 2;
    editor->focus_affinity = 2;
    editor->flags |= 0x100u;
    return text_state_result(call, result, capacity, editor,
                             TEXT_OUTCOME_COMMITTED, 0);
}

static u32 text_provider_copy(const u8 *call, u8 *result, u32 capacity,
                              SurfaceTextEditor *editor) {
    if (text_u64(call, 56) != editor->document_generation) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_STALE_GENERATION,
                                   TEXT_DIAGNOSTIC_STALE_INPUT);
    }
    u64 first_ordinal = text_u64(call, 64);
    u64 last_ordinal = text_u64(call, 72);
    if (first_ordinal > last_ordinal) {
        u64 swap = first_ordinal;
        first_ordinal = last_ordinal;
        last_ordinal = swap;
    }
    u64 first_byte = 0;
    u64 last_byte = 0;
    const u8 *payload = (const u8 *)(uptr)editor->payload;
    if (!text_grapheme_byte_offset(payload, editor->text_bytes,
                                   first_ordinal, &first_byte) ||
        !text_grapheme_byte_offset(payload, editor->text_bytes,
                                   last_ordinal, &last_byte) ||
        last_byte < first_byte) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_INVALID,
                                   TEXT_DIAGNOSTIC_INVALID_BOUNDARY);
    }
    u64 copied = last_byte - first_byte;
    if (copied > text_u32(call, 136)) {
        return text_failure_result(call, result, capacity,
                                   TEXT_STATUS_PROCESS_LIMIT,
                                   TEXT_DIAGNOSTIC_DOCUMENT_LIMIT);
    }
    u32 total = 0;
    if (!text_align64(SURFACE_TEXT_RESULT_PAYLOAD_OFFSET + copied, &total) ||
        !text_begin_result(call, result, capacity, total,
                           TEXT_OUTCOME_COPIED, TEXT_STATUS_OK, 0,
                           TEXT_RESULT_HAS_PAYLOAD | TEXT_RESULT_HAS_COUNT)) {
        return 0;
    }
    write_le64(result + 48, editor->handle);
    write_le64(result + 56, copied);
    write_le64(result + 64, editor->document_generation);
    write_le64(result + 72, editor->snapshot_generation);
    write_le32(result + 88, SURFACE_TEXT_RESULT_PAYLOAD_OFFSET);
    write_le32(result + 92, (u32)copied);
    bytes_copy(result + SURFACE_TEXT_RESULT_PAYLOAD_OFFSET,
               payload + first_byte, copied);
    return text_finish_result(result);
}

static u32 surface_text_call_locked(const u8 *call, u32 call_bytes,
                                    u8 *result, u32 result_capacity) {
    if (load32(&surface_state.state) != 2 ||
        !text_validate_call_block(call, call_bytes)) {
        return 0;
    }
    u32 kind = text_u32(call, 12);
    if (kind == TEXT_CALL_OPEN) {
        return text_provider_open(call, result, result_capacity);
    }
    u32 status = 0;
    u32 diagnostic = 0;
    SurfaceTextEditor *editor = text_editor_for_call(call, &status, &diagnostic);
    if (editor == (SurfaceTextEditor *)0) {
        return text_failure_result(call, result, result_capacity,
                                   status, diagnostic);
    }
    switch (kind) {
    case TEXT_CALL_CLOSE:
        return text_provider_close(call, result, result_capacity, editor);
    case TEXT_CALL_STATE:
        return text_state_result(call, result, result_capacity, editor,
                                 TEXT_OUTCOME_VALUE, 0);
    case TEXT_CALL_FOCUS:
        return text_provider_focus(call, result, result_capacity, editor);
    case TEXT_CALL_SELECTION:
        return text_provider_selection(call, result, result_capacity, editor);
    case TEXT_CALL_INSERT:
    case TEXT_CALL_REPLACE:
        return text_provider_mutate(call, result, result_capacity, editor);
    case TEXT_CALL_COPY_UTF8:
        return text_provider_copy(call, result, result_capacity, editor);
    default:
        return text_failure_result(call, result, result_capacity,
                                   TEXT_STATUS_UNSUPPORTED,
                                   TEXT_DIAGNOSTIC_UNSUPPORTED_SCRIPT);
    }
}

PUBLIC u32 __tetra_surface_text_call_v1(const u8 *call, u32 call_bytes,
                                        u8 *result, u32 result_capacity) {
    if (call == (const u8 *)0 || result == (u8 *)0 ||
        ((uptr)call & 63u) != 0 || ((uptr)result & 63u) != 0 ||
        !valid_user_range((u64)(uptr)call, call_bytes, 64) ||
        !valid_user_range((u64)(uptr)result, result_capacity, 64) ||
        result_capacity < SURFACE_TEXT_RESULT_PAYLOAD_OFFSET ||
        result_capacity > SURFACE_TEXT_RESULT_MAX_BYTES ||
        text_ranges_overlap((u64)(uptr)call, call_bytes,
                            (u64)(uptr)result, result_capacity)) {
        return 0;
    }
    surface_text_lock();
    if (load32(&surface_state.state) == 2) {
        surface_text_buffers_map_locked();
    }
    u32 written = surface_text_call_locked(call, call_bytes,
                                           result, result_capacity);
    surface_text_unlock();
    return written;
}

PUBLIC u32 __tetra_surface_text_result_abort_v1(const u8 *result,
                                                u32 result_bytes) {
    if (result == (const u8 *)0 || result_bytes == 0 ||
        result_bytes > SURFACE_TEXT_RESULT_MAX_BYTES ||
        !valid_user_range((u64)(uptr)result, result_bytes, 1)) {
        return 1;
    }
    surface_text_lock();
    surface_text_buffers_zero_locked();
    surface_text_unlock();
    return 0;
}

static u64 text_source_arg(const u64 *reversed, u32 count, u32 index) {
    return reversed[count - 1u - index];
}

static void text_source_store(u64 *reversed, const u64 *logical, u32 count) {
    for (u32 index = 0; index < count; ++index) {
        reversed[count - 1u - index] = logical[index];
    }
}

static u32 text_source_diagnostic(u32 diagnostic, int *ok) {
    *ok = 1;
    if (diagnostic >= 0x54580001u && diagnostic <= 0x5458000bu) {
        return diagnostic - 0x54580001u;
    }
    if (diagnostic == 0x54580013u) return 11;
    if (diagnostic >= 0x5458000cu && diagnostic <= 0x54580012u) {
        return diagnostic - 0x54580000u;
    }
    *ok = 0;
    return 0;
}

static int text_failure_source(u32 status, u32 diagnostic,
                               u64 *tag_out, u64 *diagnostic_out) {
    int diagnostic_ok = 0;
    u32 source_diagnostic = 0;
    switch (status) {
    case TEXT_STATUS_PROCESS_LIMIT:
        source_diagnostic = text_source_diagnostic(diagnostic, &diagnostic_ok);
        if (!diagnostic_ok ||
            !((diagnostic >= 0x54580006u && diagnostic <= 0x5458000bu) ||
              diagnostic == TEXT_DIAGNOSTIC_GENERATION_LIMIT)) return 0;
        *tag_out = 0;
        break;
    case TEXT_STATUS_HOST_DEAD:
    case TEXT_STATUS_OS_ERROR:
        if ((status == TEXT_STATUS_HOST_DEAD && diagnostic != 0) ||
            (status == TEXT_STATUS_OS_ERROR &&
             diagnostic != 0x5458000fu)) return 0;
        *tag_out = 1;
        break;
    case TEXT_STATUS_EVENT_OVERFLOW:
        if (diagnostic != 0) return 0;
        *tag_out = 2;
        break;
    case TEXT_STATUS_PRIVACY_DENIED:
        if (diagnostic != TEXT_DIAGNOSTIC_PRIVACY) return 0;
        *tag_out = 3;
        break;
    case TEXT_STATUS_ABI_MISMATCH:
        if (diagnostic != TEXT_DIAGNOSTIC_DIGEST) return 0;
        *tag_out = 4;
        break;
    case TEXT_STATUS_STALE_GENERATION:
        if (diagnostic != TEXT_DIAGNOSTIC_STALE_INPUT) return 0;
        *tag_out = 5;
        break;
    case TEXT_STATUS_CANCELED:
        if (diagnostic != 0x54580012u) return 0;
        *tag_out = 6;
        break;
    case TEXT_STATUS_DEADLINE:
        if (diagnostic != 0) return 0;
        *tag_out = 7;
        break;
    case TEXT_STATUS_BUSY:
        if (diagnostic != 0) return 0;
        *tag_out = 8;
        break;
    case TEXT_STATUS_UNSUPPORTED:
        source_diagnostic = text_source_diagnostic(diagnostic, &diagnostic_ok);
        if (!diagnostic_ok ||
            (diagnostic != 0x54580004u && diagnostic != 0x54580005u &&
             diagnostic != 0x5458000fu)) return 0;
        *tag_out = 9;
        break;
    case TEXT_STATUS_CORRUPT:
        source_diagnostic = text_source_diagnostic(diagnostic, &diagnostic_ok);
        if (!diagnostic_ok ||
            (diagnostic != TEXT_DIAGNOSTIC_DIGEST &&
             diagnostic != TEXT_DIAGNOSTIC_INTERNAL_INVARIANT)) return 0;
        *tag_out = 10;
        break;
    case TEXT_STATUS_INVALID_STATE:
        if (diagnostic != TEXT_DIAGNOSTIC_IME_STATE) return 0;
        source_diagnostic = 13;
        *tag_out = 11;
        break;
    case TEXT_STATUS_INVALID:
        source_diagnostic = text_source_diagnostic(diagnostic, &diagnostic_ok);
        if (!diagnostic_ok || diagnostic < 0x54580001u ||
            diagnostic > 0x54580003u) return 0;
        *tag_out = 11;
        break;
    default:
        return 0;
    }
    *diagnostic_out = source_diagnostic;
    return 1;
}

static u32 text_source_failure_case(u32 kind) {
    switch (kind) {
    case TEXT_CALL_OPEN:
    case TEXT_CALL_CLOSE:
    case TEXT_CALL_STATE:
    case TEXT_CALL_LAYOUT_START:
    case TEXT_CALL_COPY_UTF8:
        return 1;
    case TEXT_CALL_LAYOUT_POLL:
        return 2;
    case TEXT_CALL_INPUT_APPLY:
        return 4;
    default:
        return 3;
    }
}

static void text_source_writeback(u32 kind, const u64 *args, u32 arg_count,
                                  u64 *logical, u32 return_count) {
    switch (kind) {
    case TEXT_CALL_FOCUS:
    case TEXT_CALL_SELECTION:
    case TEXT_CALL_MOVE:
    case TEXT_CALL_INSERT:
    case TEXT_CALL_REPLACE:
    case TEXT_CALL_DELETE_BACKWARD:
    case TEXT_CALL_DELETE_FORWARD:
    case TEXT_CALL_UNDO:
    case TEXT_CALL_REDO:
    case TEXT_CALL_LAYOUT_CANCEL:
    case TEXT_CALL_INPUT_APPLY:
    case TEXT_CALL_CLIPBOARD_COPY:
    case TEXT_CALL_CLIPBOARD_CUT:
    case TEXT_CALL_CLIPBOARD_PASTE:
        logical[return_count - 1u] = text_source_arg(args, arg_count, 0);
        break;
    case TEXT_CALL_LAYOUT_START:
    case TEXT_CALL_LAYOUT_POLL:
        logical[return_count - 1u] = text_source_arg(args, arg_count, 0);
        break;
    case TEXT_CALL_COPY_UTF8:
        logical[3] = text_source_arg(args, arg_count, 8);
        logical[4] = text_source_arg(args, arg_count, 9);
        break;
    default:
        break;
    }
}

static u32 text_adapter_failure(u32 kind, const u64 *args, u32 arg_count,
                                u64 *out, u32 return_count,
                                u32 status, u32 diagnostic) {
    u64 logical[19];
    bytes_zero(logical, sizeof(logical));
    u64 failure_tag = 0;
    u64 source_diagnostic = 0;
    if (!text_failure_source(status, diagnostic,
                             &failure_tag, &source_diagnostic)) {
        fatal70();
    }
    logical[0] = text_source_failure_case(kind);
    logical[1] = failure_tag;
    logical[2] = source_diagnostic;
    text_source_writeback(kind, args, arg_count, logical, return_count);
    text_source_store(out, logical, return_count);
    return 0;
}

static int text_validate_failure_result(const u8 *result) {
    if (text_u32(result, 36) != 0 || text_u64(result, 40) != 0 ||
        text_u64(result, 48) != 0 || text_u64(result, 56) != 0 ||
        text_u64(result, 64) != 0 || text_u64(result, 72) != 0 ||
        !bytes_are_zero(result + 80, 16) ||
        !bytes_are_zero(result + 256, 256)) {
        return 0;
    }
    u64 failure_tag = 0;
    u64 diagnostic = 0;
    return text_failure_source(text_u32(result, 28), text_u32(result, 32),
                               &failure_tag, &diagnostic);
}

static int text_validate_state_result(const u8 *result, u32 kind) {
    u32 outcome = text_u32(result, 24);
    u32 flags = text_u32(result, 36);
    if (text_u32(result, 28) != TEXT_STATUS_OK ||
        text_u32(result, 32) != 0 ||
        (flags != TEXT_RESULT_HAS_TEXT_STATE &&
         flags != (TEXT_RESULT_HAS_OWNER | TEXT_RESULT_HAS_TEXT_STATE)) ||
        text_u64(result, 48) == 0 || text_u64(result, 64) == 0 ||
        text_u64(result, 72) == 0 || text_u32(result, 80) != 256 ||
        text_u32(result, 84) != 192 ||
        !bytes_are_zero(result + 88, 8) ||
        text_u64(result, 64) != text_u64(result + 256, 0) ||
        text_u64(result, 72) != text_u64(result + 256, 8) ||
        text_u64(result, 64) != text_u64(result + 256, 56) ||
        text_u32(result + 256, 80) < 1 ||
        text_u32(result + 256, 80) > 2 ||
        text_u32(result + 256, 84) < 1 ||
        text_u32(result + 256, 84) > 2 ||
        (text_u32(result + 256, 88) & ~7u) != 0 ||
        text_u32(result + 256, 92) != 0 ||
        bytes_are_zero(result + 352, 32) ||
        !bytes_equal(result + 384, surface_text_profile_digest, 32) ||
        !bytes_are_zero(result + 416, 96)) {
        return 0;
    }
    if (kind == TEXT_CALL_OPEN) {
        return outcome == TEXT_OUTCOME_OPENED &&
               flags == (TEXT_RESULT_HAS_OWNER | TEXT_RESULT_HAS_TEXT_STATE) &&
               text_u64(result, 40) != 0 &&
               text_u64(result, 40) == text_u64(result, 48);
    }
    if (text_u64(result, 40) != 0) {
        return 0;
    }
    if (kind == TEXT_CALL_STATE) return outcome == TEXT_OUTCOME_VALUE;
    return outcome == TEXT_OUTCOME_COMMITTED ||
           outcome == TEXT_OUTCOME_STATE_CHANGED ||
           outcome == TEXT_OUTCOME_UNCHANGED;
}

static int text_validate_result_block(const u8 *call, const u8 *result,
                                      u32 result_bytes, u32 capacity) {
    if (result == (const u8 *)0 || ((uptr)result & 63u) != 0 ||
        result_bytes < 512 || result_bytes > capacity ||
        result_bytes > SURFACE_TEXT_RESULT_MAX_BYTES ||
        (result_bytes & 63u) != 0 || text_u32(result, 0) != 1 ||
        text_u32(result, 4) != 256 || text_u32(result, 8) != result_bytes ||
        text_u32(result, 12) != text_u32(call, 12) ||
        text_u64(result, 16) != text_u64(call, 16) ||
        !bytes_equal(result + 96, call + 168, 32) ||
        !bytes_equal(result + 128, surface_text_source_api_digest, 32) ||
        !bytes_equal(result + 160, surface_text_source_abi_digest, 32) ||
        !bytes_equal(result + 192, surface_text_profile_digest, 32)) {
        return 0;
    }
    bytes_copy(surface_text_call_buffer, result, result_bytes);
    bytes_zero(surface_text_call_buffer + 224, 32);
    u8 digest[32];
    sha256(surface_text_call_buffer, result_bytes, digest);
    if (!bytes_equal(digest, result + 224, 32)) {
        return 0;
    }
    u32 kind = text_u32(result, 12);
    u32 outcome = text_u32(result, 24);
    if (outcome == TEXT_OUTCOME_FAILED ||
        outcome == TEXT_OUTCOME_CLOSED_WITH_FAILURE) {
        if (result_bytes != 512 ||
            (kind == TEXT_CALL_CLOSE) !=
                (outcome == TEXT_OUTCOME_CLOSED_WITH_FAILURE)) {
            return 0;
        }
        return text_validate_failure_result(result);
    }
    if (kind == TEXT_CALL_CLOSE) {
        return outcome == TEXT_OUTCOME_CLOSED && result_bytes == 512 &&
               text_u32(result, 28) == 0 && text_u32(result, 32) == 0 &&
               bytes_are_zero(result + 36, 60) &&
               bytes_are_zero(result + 256, 256);
    }
    if (kind == TEXT_CALL_COPY_UTF8) {
        u32 payload_offset = text_u32(result, 88);
        u32 payload_bytes = text_u32(result, 92);
        u32 aligned = 0;
        return outcome == TEXT_OUTCOME_COPIED &&
               text_u32(result, 28) == 0 && text_u32(result, 32) == 0 &&
               text_u32(result, 36) ==
                   (TEXT_RESULT_HAS_PAYLOAD | TEXT_RESULT_HAS_COUNT) &&
               text_u64(result, 40) == 0 && text_u64(result, 48) != 0 &&
               text_u64(result, 56) == payload_bytes &&
               text_u64(result, 64) != 0 && text_u64(result, 72) != 0 &&
               text_u32(result, 80) == 0 && text_u32(result, 84) == 0 &&
               payload_offset == 512 &&
               text_align64((u64)payload_offset + payload_bytes, &aligned) &&
               aligned == result_bytes &&
               bytes_are_zero(result + 256, 256) &&
               text_validate_call_tail(result, result_bytes,
                                       payload_offset + payload_bytes);
    }
    return result_bytes == 512 && text_validate_state_result(result, kind);
}

static int text_source_selection(const u64 *args, u32 arg_count,
                                 u32 base, u64 *generation,
                                 u64 *anchor, u32 *anchor_affinity,
                                 u64 *focus, u32 *focus_affinity) {
    u64 selection_generation = text_source_arg(args, arg_count, base);
    u64 anchor_generation = text_source_arg(args, arg_count, base + 1u);
    u64 focus_generation = text_source_arg(args, arg_count, base + 4u);
    u64 source_anchor_affinity = text_source_arg(args, arg_count, base + 3u);
    u64 source_focus_affinity = text_source_arg(args, arg_count, base + 6u);
    if (selection_generation == 0 ||
        selection_generation > 0x7fffffffffffffffull ||
        anchor_generation != selection_generation ||
        focus_generation != selection_generation ||
        source_anchor_affinity > 1 || source_focus_affinity > 1) {
        return 0;
    }
    *generation = selection_generation;
    *anchor = text_source_arg(args, arg_count, base + 2u);
    *anchor_affinity = (u32)source_anchor_affinity + 1u;
    *focus = text_source_arg(args, arg_count, base + 5u);
    *focus_affinity = (u32)source_focus_affinity + 1u;
    return 1;
}

static int text_q26_6(u64 value, i32 *out) {
    i64 signed_value = (i64)value;
    if (signed_value > 33554431ll || signed_value < -33554432ll) {
        return 0;
    }
    *out = (i32)(signed_value * 64ll);
    return 1;
}

static int text_build_adapter_call(const u64 *args, u32 arg_count,
                                   const u8 privacy_digest[32], u32 kind) {
    bytes_zero(surface_text_call_buffer, SURFACE_TEXT_CALL_MAX_BYTES);
    u8 *call = surface_text_call_buffer;
    write_le32(call + 0, 1);
    write_le32(call + 4, 384);
    write_le32(call + 12, kind);
    if (surface_state.text_call_sequence == 0xffffffffffffffffull) {
        fatal70();
    }
    ++surface_state.text_call_sequence;
    if (surface_state.text_call_sequence == 0) fatal70();
    write_le64(call + 16, surface_state.text_call_sequence);
    bytes_copy(call + 168, privacy_digest, 32);
    bytes_copy(call + 200, surface_text_source_api_digest, 32);
    bytes_copy(call + 232, surface_text_source_abi_digest, 32);
    bytes_copy(call + 264, surface_text_profile_digest, 32);
    u32 total = 384;
    if (kind == TEXT_CALL_OPEN) {
        u64 initial_pointer = text_source_arg(args, arg_count, 3);
        u64 initial_bytes = text_source_arg(args, arg_count, 4);
        u64 name_pointer = text_source_arg(args, arg_count, 11);
        u64 name_bytes = text_source_arg(args, arg_count, 12);
        if (text_source_arg(args, arg_count, 0) == 0 ||
            initial_bytes > 0xffffffffu || name_bytes > 4096u ||
            !text_optional_user_range(initial_pointer, initial_bytes) ||
            !text_optional_user_range(name_pointer, name_bytes) ||
            text_source_arg(args, arg_count, 5) > 1 ||
            text_source_arg(args, arg_count, 6) > 1 ||
            text_source_arg(args, arg_count, 7) > 1 ||
            text_source_arg(args, arg_count, 8) > 1 ||
            text_source_arg(args, arg_count, 9) > 2 ||
            text_source_arg(args, arg_count, 10) > 7 ||
            initial_bytes > SURFACE_TEXT_OPEN_MAX_BYTES - 384u - name_bytes ||
            !text_align64(384u + initial_bytes + name_bytes, &total)) {
            return 0;
        }
        write_le64(call + 40, text_source_arg(args, arg_count, 0));
        write_le32(call + 124, (u32)text_source_arg(args, arg_count, 9));
        write_le32(call + 128, (u32)text_source_arg(args, arg_count, 10));
        u32 config = (u32)text_source_arg(args, arg_count, 5) |
                     ((u32)text_source_arg(args, arg_count, 6) << 1) |
                     ((u32)text_source_arg(args, arg_count, 7) << 2) |
                     ((u32)text_source_arg(args, arg_count, 8) << 3);
        if ((config & 8u) != 0 && (config & 1u) == 0) return 0;
        write_le32(call + 132, config);
        write_le32(call + 140, 384);
        write_le32(call + 144, (u32)initial_bytes);
        write_le32(call + 148, 384u + (u32)initial_bytes);
        write_le32(call + 152, (u32)name_bytes);
        bytes_copy(call + 384, (const void *)(uptr)initial_pointer,
                   initial_bytes);
        bytes_copy(call + 384 + initial_bytes,
                   (const void *)(uptr)name_pointer, name_bytes);
    } else {
        u64 editor_handle = text_source_arg(args, arg_count, 0);
        SurfaceTextEditor *editor = text_editor_for_handle(editor_handle);
        u64 document_generation = editor == (SurfaceTextEditor *)0 ?
                                  1 : editor->document_generation;
        write_le64(call + 24, editor_handle);
        write_le64(call + 48, document_generation);
        if (kind == TEXT_CALL_SELECTION || kind == TEXT_CALL_REPLACE ||
            kind == TEXT_CALL_COPY_UTF8) {
            u64 selection = 0;
            u64 anchor = 0;
            u64 focus = 0;
            u32 anchor_affinity = 0;
            u32 focus_affinity = 0;
            if (!text_source_selection(args, arg_count, 1, &selection,
                                       &anchor, &anchor_affinity,
                                       &focus, &focus_affinity)) {
                return 0;
            }
            write_le64(call + 48, selection);
            write_le64(call + 56, selection);
            write_le64(call + 64, anchor);
            write_le64(call + 72, focus);
            write_le32(call + 80, anchor_affinity);
            write_le32(call + 84, focus_affinity);
        }
        if (kind == TEXT_CALL_FOCUS) {
            if (text_source_arg(args, arg_count, 1) > 1) return 0;
            write_le32(call + 92,
                       (u32)text_source_arg(args, arg_count, 1));
        } else if (kind == TEXT_CALL_MOVE) {
            if (text_source_arg(args, arg_count, 1) > 9 ||
                text_source_arg(args, arg_count, 2) > 1) return 0;
            write_le32(call + 88,
                       (u32)text_source_arg(args, arg_count, 1) + 1u);
            write_le32(call + 92,
                       (u32)text_source_arg(args, arg_count, 2) << 1);
        } else if (kind == TEXT_CALL_INSERT || kind == TEXT_CALL_REPLACE) {
            u32 pointer_index = kind == TEXT_CALL_INSERT ? 1u : 8u;
            u64 pointer = text_source_arg(args, arg_count, pointer_index);
            u64 bytes = text_source_arg(args, arg_count, pointer_index + 1u);
            if (bytes > 0xffffffffu ||
                !text_optional_user_range(pointer, bytes) ||
                !text_align64(384u + bytes, &total)) return 0;
            write_le32(call + 156, 384);
            write_le32(call + 160, (u32)bytes);
            bytes_copy(call + 384, (const void *)(uptr)pointer, bytes);
        } else if (kind == TEXT_CALL_COPY_UTF8) {
            u64 pointer = text_source_arg(args, arg_count, 8);
            u64 bytes = text_source_arg(args, arg_count, 9);
            if (bytes > 0xffffffffu ||
                !text_optional_user_range(pointer, bytes)) return 0;
            write_le32(call + 136, (u32)bytes);
        } else if (kind == TEXT_CALL_LAYOUT_START) {
            i32 values[6];
            for (u32 index = 0; index < 6; ++index) {
                if (!text_q26_6(text_source_arg(args, arg_count, index + 1u),
                                &values[index])) return 0;
                write_le32(call + 96 + index * 4u, (u32)values[index]);
            }
            if (text_source_arg(args, arg_count, 7) == 0 ||
                text_source_arg(args, arg_count, 7) > 0xffffffffu ||
                text_source_arg(args, arg_count, 8) > 2 ||
                text_source_arg(args, arg_count, 9) > 7 ||
                text_source_arg(args, arg_count, 10) > 1) return 0;
            write_le32(call + 120,
                       (u32)text_source_arg(args, arg_count, 7));
            write_le32(call + 124,
                       (u32)text_source_arg(args, arg_count, 8));
            write_le32(call + 128,
                       (u32)text_source_arg(args, arg_count, 9));
            write_le32(call + 132,
                       (u32)text_source_arg(args, arg_count, 10) << 3);
        } else if (kind >= TEXT_CALL_LAYOUT_POLL) {
            write_le64(call + 32, text_source_arg(args, arg_count, 1));
        }
    }
    write_le32(call + 8, total);
    sha256(call, total, call + 296);
    return text_validate_call_block(call, total);
}

static void text_source_state_slots(const u8 *state, u64 *logical) {
    logical[0] = text_u64(state, 0);
    logical[1] = text_u64(state, 8);
    logical[2] = text_u64(state, 16);
    logical[3] = text_u64(state, 24);
    logical[4] = text_u64(state, 32);
    logical[5] = text_u64(state, 40);
    logical[6] = text_u64(state, 48);
    logical[7] = text_u64(state, 56);
    logical[8] = text_u64(state, 56);
    logical[9] = text_u64(state, 64);
    logical[10] = text_u32(state, 80) - 1u;
    logical[11] = text_u64(state, 56);
    logical[12] = text_u64(state, 72);
    logical[13] = text_u32(state, 84) - 1u;
    u32 flags = text_u32(state, 88);
    logical[14] = flags & 1u;
    logical[15] = (flags >> 1) & 1u;
    logical[16] = (flags >> 2) & 1u;
}

static u32 text_adapter_result(u32 kind, const u64 *args, u32 arg_count,
                               u64 *out, u32 return_count,
                               const u8 *result) {
    u64 logical[19];
    bytes_zero(logical, sizeof(logical));
    u32 outcome = text_u32(result, 24);
    if (outcome == TEXT_OUTCOME_FAILED ||
        outcome == TEXT_OUTCOME_CLOSED_WITH_FAILURE) {
        return text_adapter_failure(kind, args, arg_count, out, return_count,
                                    text_u32(result, 28),
                                    text_u32(result, 32));
    }
    switch (kind) {
    case TEXT_CALL_OPEN:
        logical[0] = 0;
        logical[1] = text_u64(result, 40);
        text_source_state_slots(result + 256, logical + 2);
        break;
    case TEXT_CALL_CLOSE:
        logical[0] = 0;
        break;
    case TEXT_CALL_STATE:
        logical[0] = 0;
        text_source_state_slots(result + 256, logical + 1);
        break;
    case TEXT_CALL_FOCUS:
    case TEXT_CALL_SELECTION:
    case TEXT_CALL_MOVE:
    case TEXT_CALL_INSERT:
    case TEXT_CALL_REPLACE:
    case TEXT_CALL_DELETE_BACKWARD:
    case TEXT_CALL_DELETE_FORWARD:
    case TEXT_CALL_UNDO:
    case TEXT_CALL_REDO:
    case TEXT_CALL_LAYOUT_CANCEL:
    case TEXT_CALL_CLIPBOARD_COPY:
    case TEXT_CALL_CLIPBOARD_CUT:
    case TEXT_CALL_CLIPBOARD_PASTE:
        logical[0] = outcome == TEXT_OUTCOME_COMMITTED ? 0 :
                     (outcome == TEXT_OUTCOME_STATE_CHANGED ? 1 : 2);
        text_source_state_slots(result + 256, logical + 1);
        break;
    case TEXT_CALL_COPY_UTF8: {
        u64 destination = text_source_arg(args, arg_count, 8);
        u64 destination_bytes = text_source_arg(args, arg_count, 9);
        u32 copied = text_u32(result, 92);
        if (copied > destination_bytes ||
            !text_optional_user_range(destination, destination_bytes)) {
            fatal70();
        }
        bytes_copy((void *)(uptr)destination, result + 512, copied);
        logical[0] = 0;
        logical[1] = copied;
        break;
    }
    default:
        fatal70();
    }
    text_source_writeback(kind, args, arg_count, logical, return_count);
    text_source_store(out, logical, return_count);
    return 0;
}

PUBLIC u32 __tetra_surface_text_adapter_v1(const u64 *reversed_args,
                                           u32 arg_count,
                                           u64 *reversed_result,
                                           u32 return_count,
                                           const u64 *privacy_context,
                                           u64 call_identity) {
    u32 kind = (u32)call_identity;
    u32 ordinal = (u32)(call_identity >> 32);
    u32 expected_args = 0;
    u32 expected_returns = 0;
    if (!text_expected_shape(kind, &expected_args, &expected_returns) ||
        arg_count != expected_args || return_count != expected_returns ||
        reversed_args == (const u64 *)0 || reversed_result == (u64 *)0 ||
        privacy_context == (const u64 *)0 ||
        !valid_user_range((u64)(uptr)reversed_args,
                          (u64)arg_count * 8u, 8) ||
        !valid_user_range((u64)(uptr)reversed_result,
                          (u64)return_count * 8u, 8) ||
        !valid_user_range((u64)(uptr)privacy_context, 64, 8)) {
        fatal70();
    }
    surface_text_lock();
    bytes_zero(reversed_result, (u64)return_count * 8u);
    u8 privacy_digest[32];
    for (u32 index = 0; index < 4; ++index) {
        write_le64(privacy_digest + index * 8u, privacy_context[4 + index]);
    }
    if (ordinal >= surface_state.privacy_count ||
        privacy_context[0] != ((1ull << 32) | ((u64)ordinal + 1ull)) ||
        privacy_context[1] != 1 || privacy_context[2] != 1 ||
        privacy_context[3] != ordinal ||
        !bytes_equal(privacy_digest,
                     surface_state.privacy_entries[ordinal].descriptor_digest,
                     32)) {
        u32 result = text_adapter_failure(
            kind, reversed_args, arg_count, reversed_result, return_count,
            TEXT_STATUS_ABI_MISMATCH, TEXT_DIAGNOSTIC_DIGEST);
        surface_text_unlock();
        return result;
    }
    SurfacePrivacyResolveOutput resolved ALIGN64;
    u64 surface_handle = kind == TEXT_CALL_OPEN ?
                         text_source_arg(reversed_args, arg_count, 0) : 0;
    u32 resolve_kind = kind == TEXT_CALL_OPEN ? 1 : 2;
    u32 resolve_status = __tetra_surface_text_privacy_resolve_v1(
        privacy_digest, 32, surface_handle, resolve_kind, &resolved, 128);
    if (resolve_status != PRIVACY_RESOLVE_OK) {
        u32 diagnostic = 0;
        u32 status = text_status_for_privacy_resolve(resolve_status,
                                                     &diagnostic);
        bytes_zero(&resolved, sizeof(resolved));
        u32 result = text_adapter_failure(
            kind, reversed_args, arg_count, reversed_result, return_count,
            status, diagnostic);
        surface_text_unlock();
        return result;
    }
    if (resolved.descriptor_handle != privacy_context[0] ||
        resolved.registry_handle != privacy_context[1] ||
        resolved.registry_generation != privacy_context[2] ||
        resolved.ordinal != ordinal || resolved.root_generation != 1 ||
        !bytes_equal(resolved.descriptor_digest, privacy_digest, 32)) {
        fatal70();
    }
    bytes_zero(&resolved, sizeof(resolved));
    surface_text_buffers_map_locked();
    if (!text_build_adapter_call(reversed_args, arg_count,
                                 privacy_digest, kind)) {
        u32 result = text_adapter_failure(
            kind, reversed_args, arg_count, reversed_result, return_count,
            TEXT_STATUS_INVALID, TEXT_DIAGNOSTIC_INVALID_BOUNDARY);
        surface_text_unlock();
        return result;
    }
    u32 call_bytes = text_u32(surface_text_call_buffer, 8);
    u32 result_bytes = surface_text_call_locked(
        surface_text_call_buffer, call_bytes, surface_text_result_buffer,
        SURFACE_TEXT_RESULT_MAX_BYTES);
    if (!text_validate_result_block(surface_text_call_buffer,
                                    surface_text_result_buffer,
                                    result_bytes,
                                    SURFACE_TEXT_RESULT_MAX_BYTES)) {
        bytes_zero(surface_text_call_buffer,
                   SURFACE_TEXT_CALL_MAX_BYTES);
        bytes_zero(surface_text_result_buffer,
                   SURFACE_TEXT_RESULT_MAX_BYTES);
        fatal70();
    }
    u32 status = text_adapter_result(kind, reversed_args, arg_count,
                                     reversed_result, return_count,
                                     surface_text_result_buffer);
    bytes_zero(surface_text_call_buffer, call_bytes);
    bytes_zero(surface_text_result_buffer, result_bytes);
    bytes_zero(privacy_digest, sizeof(privacy_digest));
    surface_text_unlock();
    return status;
}

static void surface_text_shutdown_drain(void) {
    surface_text_lock();
    for (u32 index = 0; index < SURFACE_TEXT_EDITOR_LIMIT; ++index) {
        SurfaceTextEditor *editor = &surface_state.text_editors[index];
        u32 state = load32(&editor->state);
        if (state == 1) {
            text_drop(editor->descriptor_digest, editor->payload, editor->token,
                      editor->usable_bytes, 3);
            u32 generation = editor->generation;
            bytes_zero(editor, sizeof(*editor));
            editor->generation = generation == 0xffffffffu ?
                                 generation : generation + 1u;
            if (generation == 0xffffffffu) {
                store32(&editor->state, 3);
            }
        } else if (state != 0 && state != 3) {
            fatal70();
        }
    }
    bytes_zero(surface_state.privacy_bindings,
               sizeof(surface_state.privacy_bindings));
    surface_text_buffers_zero_locked();
    surface_text_unlock();
}

static void surface_text_shutdown_scrub(void) {
    bytes_zero(surface_state.privacy_templates,
               sizeof(surface_state.privacy_templates));
    bytes_zero(surface_state.privacy_entries,
               sizeof(surface_state.privacy_entries));
    bytes_zero(surface_state.privacy_subject,
               sizeof(surface_state.privacy_subject));
    bytes_zero(surface_state.privacy_bindings,
               sizeof(surface_state.privacy_bindings));
    bytes_zero(surface_state.text_editors,
               sizeof(surface_state.text_editors));
    surface_state.privacy_count = 0;
    surface_state.privacy_generation = 0;
    surface_state.text_call_sequence = 0;
    surface_text_buffers_unmap_locked();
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
    if (!materialize_privacy_registry()) {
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
    if (!shutdown_workers()) {
        fatal70();
    }
    surface_text_shutdown_drain();
    if (!close_memory_domains()) {
        fatal70();
    }
    surface_text_shutdown_scrub();
    store32(&surface_state.state, 5);
    return EXEC_OK;
}
