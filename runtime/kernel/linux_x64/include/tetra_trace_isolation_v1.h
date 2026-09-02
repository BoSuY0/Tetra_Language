/* SPDX-License-Identifier: Apache-2.0 */
#ifndef TETRA_TRACE_ISOLATION_V1_H
#define TETRA_TRACE_ISOLATION_V1_H

#include <stddef.h>
#include <stdint.h>

#define TETRA_TRACE_ELF_NOTE_BYTES 84
#define TETRA_TRACE_ELF_NOTE_DESCRIPTOR_BYTES 64
#define TETRA_TRACE_ELF_NOTE_TYPE UINT32_C(0x54545201)
#define TETRA_TRACE_ELF_NOTE_FLAGS UINT64_C(7)
#define TETRA_TRACE_KERNEL_ABI UINT32_C(1)

#define TETRA_TRACE_HELLO_BYTES 64
#define TETRA_TRACE_ISOLATION_RECEIPT_BYTES 512
#define TETRA_TRACE_RECEIPT_FLAGS UINT32_C(31)
#define TETRA_TRACE_RECEIPT_SELF_DIGEST_OFFSET 352
#define TETRA_TRACE_EXEC_GENERATION_OFFSET 392
#define TETRA_TRACE_RECEIPT_RESERVED_OFFSET 416

enum TetraTraceImageRoleV1 {
    TETRA_TRACE_ROLE_KERNEL_ROOT = 1,
    TETRA_TRACE_ROLE_ACTOR_BROKER = 2,
    TETRA_TRACE_ROLE_SURFACE_HOST = 3,
    TETRA_TRACE_ROLE_EVIDENCE_CONTROLLER = 4,
    TETRA_TRACE_ROLE_CONTROL_SEAL_CANDIDATE = 5,
    TETRA_TRACE_ROLE_CAPTURE_WORKER = 6,
};

#if defined(_MSC_VER)
#pragma pack(push, 1)
#define TETRA_TRACE_PACKED
#else
#define TETRA_TRACE_PACKED __attribute__((packed))
#endif

typedef struct TETRA_TRACE_PACKED TetraTraceElfDescriptorV1 {
    uint32_t abi;
    uint32_t descriptor_bytes;
    uint64_t flags;
    uint8_t semantic_projection_sha256[32];
    uint32_t image_role;
    uint32_t required_kernel_abi;
    uint8_t required_zero[8];
} TetraTraceElfDescriptorV1;

typedef struct TETRA_TRACE_PACKED TetraTraceElfPropertyV1 {
    uint32_t namesz;
    uint32_t descsz;
    uint32_t type;
    uint8_t name_and_padding[8];
    TetraTraceElfDescriptorV1 descriptor;
} TetraTraceElfPropertyV1;

typedef struct TETRA_TRACE_PACKED TetraTraceHelloV1 {
    uint8_t magic[16];
    uint32_t bytes;
    uint32_t abi;
    uint32_t image_role;
    uint32_t flags;
    uint8_t authenticated_launch_attempt[32];
} TetraTraceHelloV1;

typedef struct TETRA_TRACE_PACKED TetraTraceIsolationReceiptV1 {
    uint8_t magic[16];
    uint32_t bytes;
    uint32_t abi;
    uint32_t image_role;
    uint32_t flags;
    uint8_t authenticated_launch_attempt[32];
    uint8_t build_input_digest[32];
    uint8_t executable_closure_digest[32];
    uint8_t elf_property_digest[32];
    uint8_t process_identity_digest[32];
    uint8_t kernel_transcript_digest[32];
    uint8_t boot_negative_set_digest[32];
    uint8_t parent_receipt_digest[32];
    uint8_t child_launch_plan_digest[32];
    uint8_t resolved_seccomp_lineage_digest[32];
    uint8_t self_digest[32];
    uint64_t starttime_ticks;
    uint64_t protected_exec_generation;
    uint32_t task_count;
    uint32_t tracer_pid;
    uint32_t dumpable;
    uint32_t kernel_state;
    uint8_t required_zero[96];
} TetraTraceIsolationReceiptV1;

#if defined(_MSC_VER)
#pragma pack(pop)
#endif

#if defined(__cplusplus)
#define TETRA_TRACE_STATIC_ASSERT(condition, message) static_assert(condition, message)
#else
#define TETRA_TRACE_STATIC_ASSERT(condition, message) _Static_assert(condition, message)
#endif

TETRA_TRACE_STATIC_ASSERT(sizeof(TetraTraceElfDescriptorV1) == 64,
                          "Tetra trace ELF descriptor ABI");
TETRA_TRACE_STATIC_ASSERT(sizeof(TetraTraceElfPropertyV1) == 84,
                          "Tetra trace ELF property ABI");
TETRA_TRACE_STATIC_ASSERT(sizeof(TetraTraceHelloV1) == 64,
                          "Tetra trace hello ABI");
TETRA_TRACE_STATIC_ASSERT(sizeof(TetraTraceIsolationReceiptV1) == 512,
                          "Tetra trace isolation receipt ABI");
TETRA_TRACE_STATIC_ASSERT(offsetof(TetraTraceIsolationReceiptV1, self_digest) == 352,
                          "Tetra trace receipt self digest offset");
TETRA_TRACE_STATIC_ASSERT(offsetof(TetraTraceIsolationReceiptV1,
                                   protected_exec_generation) == 392,
                          "Tetra trace receipt generation offset");
TETRA_TRACE_STATIC_ASSERT(offsetof(TetraTraceIsolationReceiptV1, required_zero) == 416,
                          "Tetra trace receipt reserved offset");

#undef TETRA_TRACE_STATIC_ASSERT
#undef TETRA_TRACE_PACKED

#endif /* TETRA_TRACE_ISOLATION_V1_H */
