# Kernel Deadline internal owner successor V2

This approved successor is unselected. It defines one private native Kernel
owner for the Deadline control eventfd and monotonic timerfd. It does not
enable execution, public domain admission, or Actor/Task terminal reclamation.

The V1 public domain kinds and sixteen domain slots remain unchanged. Memory
handles, physical IDs, and Actor generations remain invalid Kernel identities.
The thirteen Actor/Task identity successors do not grant this authority. Their
Kernel contract is a parent-only V1 witness.

## Private identity

`KernelDeadlineInternalOwnerTokenV2` is a distinct private type. Its only token
is `0x444c4e3200000000`. Its low 32 bits are zero. Thus the existing public
`DecodeKernelHandleV1`, public FD admission, and `BindAuthorityV1` reject it as a
Kernel handle. Public descriptor validators reject it in `DomainHandle` and
`FDCapabilityHandle`. Their nonzero-only `OwnerWorkerHandle` template check does
not prove this refusal. That field cannot grant private owner authority. The
token alone grants no authority. Only the exact native row, full instance,
source origin, and current state can authorize either private admission. These
two admissions do not create a public descriptor path for the token.

Only these two admissions interpret the unchanged 64-byte capability record's
owner field as this private token. They preserve the eight FD classes, internal
flags 1/2, exact capability and registration capacities, and same-slot indexing.
They do not call the public V1 authority or admission constructors.

## Native row

The source symbol is `__tetra_kernel_deadline_internal_owner_source_candidate_v2`.
The row is 192 bytes aligned to 64. All bytes start at zero.

| Offset | Field |
| ---: | --- |
| 0 | full control: generation32 fixed1, phase8, other24 bits zero |
| 8 | private token |
| 16 | private kind:u32 DEADLINE_FD_INTERNAL=1 |
| 20 | reserved:u32 zero |
| 24 | full owner-instance:u64 |
| 32 | exact retained-main capture source |
| 40 | actual Kernel RuntimeGlobal |
| 48 | full issued lifecycle control |
| 56 | full lifecycle root generation |
| 64 | actual Runtime owner arena |
| 72 | full Runtime generation |
| 80 | actual main PID:u32 and TID:u32 |
| 88 | exact reactor generation issuer source |
| 96 | full reactor activation generation |
| 104 | full reactor context generation |
| 112 | actual entry-owned WorkerShadow row64 |
| 120 | native creation sequence:u64 |
| 128 | control capability handle |
| 136 | control registration handle |
| 144 | timer capability handle |
| 152 | timer registration handle |
| 160 | this contract digest:bytes32 |

Phases are VIRGIN0, CREATING1, OPEN2, QUIESCING3, CLOSED4, RETIRED5. Virgin
control and instance are zero. One native full-control claim issues generation32
1. The same constructor claims the full64 instance counter from zero to one.
It never converts or truncates that counter into the control generation.
Every receiver checks both complete words and their exact one-use binding.
Any repeat, nonvirgin counter, high-bit mutation, or reserved bit rejects.
Closed and retired rows cannot be reused. There is no wrapping arithmetic or
second issuance, even if a raw FD number is reused.

## Origin and lifetime

The no-argument issuer derives the real retained frame from its actual incoming
RSP+104. It verifies all three saved E8 edges: reactor-to-issuer at offset0,
coordinator-to-reactor at48, and retained-entry-to-coordinator at96. These values
come from closed constructor replay and the issued native-origin permit.
Zero default gates reject before Data or frame access. A gate value alone is
not an issued origin.

The issuer's five saved registers and 32 scratch bytes give its current witness
getter the exact frame delta184. That private Coordinator getter preserves the
old delta88 getter and rechecks the same protected lifecycle fields. The issuer
also checks actual main PID/TID, raw FS, r15, Kernel COLD0, the live full Runtime
tuple, and the genuine reactor's pre-READY generation source and virgin row64.
Named RW Data is not an immutable seal.

The child may access only constructor-owned Kernel bytes, its charged stack,
and entry-owned WorkerShadow before the six-child commit. It cannot read,
acquire, or borrow any of the six Actor/Task child mappings. Parent initialization
marks kind6, commits all six, and then proves mapping-reader binding separately.

The control and timer admissions have fixed source kinds 6/2, callsite IDs 1/2,
and creation sequences 1/2. Native full-word CAS issues each sequence immediately
before its exact manifested syscall. The eventfd syscall is
`eventfd2(0,0x00080800)`. The timer syscall is
`timerfd_create(CLOCK_MONOTONIC=1,0x00080800)`. Each real result must pass its
native type/flag checks, exact internal READ registration, and owned SHA-256
verification before capability OPEN or source publication.

The owner verifier may validate source CLAIMING1 after both actual registrations
exist. Table getters must prove their own initialized source-owned range without
calling the owner verifier. Final parent initialization additionally requires
FD source OWNED2. This order has no circular publication dependency.

Shutdown closes private admission before disarm, unregister, and one-attempt
close. Ambiguous DEL, close, exit, clone, or join retains the owner and all
affected resources. The native retained main must acquire-observe release exit,
kernel CHILD_CLEARTID, and the exact futex join. A cold no-bind cleanup remains
distinct from full Actor shutdown. CLOSED/RETIRED cannot authorize six-child
Memory reclamation by themselves. The private completed-source getter returns
zero until exact native termination and no outstanding mapping reader are proved.

Static table placement and process-image accounting are separate proof inputs.
This contract does not add dynamic Memory credit, a budget, a syscall permission,
a protected field, or a trusted role.

## Canonical private identity preimage

The 112-byte FD identity uses little-endian integers. It contains source kind:u32
at0, static callsite:u32 at4, capability generation:u32 at8, class:u32 at12,
private token:u64 at16, access:u32 at24, exact syscall flags:u32 at28, native
creation sequence:u64 at32, full owner instance:u64 at40, private contract
digest:bytes32 at48, and frozen class-parameter digest:bytes32 at80. No raw FD is
identity. No caller provides any byte of this native preimage.

The class-parameter preimages are the exact final-LF strings declared below.
The control profile is EVENTFD class8/access3/internalflag1. The timer profile is
TIMERFD class6/access1/internalflag2. Both use READ mask `0x40000019` and no public
descriptor handle.

```text
KernelDeadlineInternalOwnerSuccessorV2|private_kind=DEADLINE_FD_INTERNAL1|one_native_row192_align64|unselected_no_hookup
KernelDeadlinePrivateTokenV2|444c4e3200000000|low32_zero|never_public_Kernel_handle|token_alone_no_authority
KernelDeadlinePrivateControlV2|virgin0|generation32_fixed1_phase8_reserved24zero|CREATING1_OPEN2_QUIESCING3_CLOSED4_RETIRED5
KernelDeadlinePrivateInstanceV2|full64_native_counter_zero_to_one|same_constructor_control_binding|no_truncation_reissue_wrap
KernelDeadlinePrivateRowV2|control0_token8_kind16_zero20_instance24_capture32_Global40_lifecycle48_rootGen56_RuntimeArena64_RuntimeGen72_PIDTID80_issuer88_activation96_context104_row64ptr112_sequence120_controlcap128_controlreg136_timercap144_timerreg152_digest160
KernelDeadlinePrivateOriginV2|actual_saved_E8_offsets0_48_96|retained_frame_RSP104|live_class3_getter_frame184|actual_main_PID_TID_FS_r15_COLD_Runtime_reactor_issuer
KernelDeadlinePrivateAdmissionsV2|control_source6_site1_sequence1_EVENTFD8_access3_flag1|timer_source2_site2_sequence2_TIMERFD6_access1_flag2|real_native_results_only
KernelDeadlinePrivateIdentityV2|112_little_endian|source0_site4_capGen8_class12_token16_access24_sysflags28_sequence32_instance40_contract48_params80|no_rawFD_or_caller_bytes
KernelDeadlinePrivateControlParamsV2|eventfd2_init0_flags00080800_internal1_READ40000019_public_descriptor0
KernelDeadlinePrivateTimerParamsV2|timerfd_create_CLOCK_MONOTONIC1_flags00080800_internal2_READ40000019_public_descriptor0
KernelDeadlinePrivatePublicationV2|real_type_flags_registration_SHA_before_OPEN|claiming_source_verification_allowed|owned_source_required_parent_finalize|RW_not_sealed
KernelDeadlinePrivateLifetimeV2|close_admission_disarm_DEL_one_close|release_exit_CHILD_CLEARTID_futex_acquire_join|no_reader_before_completed_getter|uncertainty_BUSY_owned
KernelDeadlinePrivateLimitsV2|two_Deadline_FDs_only|public_V1_unchanged|no_six_mapping_precommit_borrow|no_terminal_receipt_or_Memory_reclaim_authority|no_credit_role_field_syscall_expansion
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=cd97f724303630e937574fc13c5177d52053c321c65bb8ed825ba64c3ab87583
payload_sha256=683097993cecda31e25f757122f0be34b30f0df99a7a03552fbbe6737f61a27f
-->

## Proof status

The implementation is an unapplied source candidate. Positive origin acceptance
requires the actual native entry, issued Coordinator, protected role permit,
and replayed final Code/Data placement. No tests or native proof ran in this lane.
