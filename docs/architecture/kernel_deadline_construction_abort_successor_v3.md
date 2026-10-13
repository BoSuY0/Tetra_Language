# Kernel Deadline construction-abort successor V3

This approved successor is unselected. It defines a separate native partial
construction lifetime for the two private Deadline FDs and the genuinely owned
raw reactor epoll FD. It does not enable execution or public admission.

KernelDeadlineInternalOwnerSuccessorV2 remains unchanged. Its source192, full
instance1, OPEN2 control, admission prefix, complete getter and complete
retirement proof keep their exact meaning. Public V1 domains, FD classes,
descriptors, completion references and capability references are unchanged.
Epoll remains a raw reactor control FD under its existing manifested issuer;
it is not a third Deadline capability or a new private grant.

## Separate native sources

The abort companion is 256 bytes aligned64. Its symbol is
`__tetra_kernel_deadline_construction_abort_source_candidate_v3`.
All bytes start at zero. Its control has fixed generation32=1, an eight-bit
phase, and zero reserved bits8..31. Its phases are VIRGIN0, ABORTING6 and
ABORTED7. These phases do not enter the V2 owner control.

The genuine constructor claims the complete control and the independent full64
instance from zero to one once. It does not truncate the instance into the
control generation. Partial claims stay owned. No failure permits another
issuance, wrap, token substitution or static success flag.

| Offset | Companion field |
| ---: | --- |
| 0 | complete abort control |
| 8 | full one-use abort instance |
| 16 | exact V2 owner source192 |
| 24 | actual complete V2 instance1 |
| 32 | actual complete V2 OPEN2 control |
| 40 | true native admission prefix0/1/2 |
| 48,56 | Runtime arena and full Runtime generation |
| 64,72 | full lifecycle control and full root generation |
| 80 | actual retained main PID:u32/TID:u32 |
| 88,96 | full issued reactor activation/context generations |
| 104 | actual entry-owned WorkerShadow row64 |
| 112,120 | exact capture896 and Kernel RuntimeGlobal |
| 128 | exact appended rollback ledger512 |
| 136,144 | exact native clone512 and reader64 |
| 152,160 | exact capability and registration table bases |
| 168 | actual full charged normal-stack lease generation |
| 176 | typed native cleanup class |
| 184 | actual native join128, or zero for no-child classes |
| 192 | actual closed raw-FD mask:u32 |
| 196,200,204 | actual retired cap/reg and released admission masks:u32 |
| 208 | signed original native failure result:i64 |
| 216 | native termination class, from the actual classified proof |
| 224 | this contract digest:bytes32 |

The reactor V4 appends its distinct ledger512 at Data+2112. Old Data0..2111,
all old source symbols and the 8,425,472-byte page-aligned BSS stay in place.
Total Data is2624. The ledger symbol is
`__tetra_actor_reactor_construction_rollback_source_candidate_v4`.
Its exact source relationships are issuer=FDsource+128,
clone=FDsource+192, reader=FDsource+1984, and join=clone+256.
Registration storage starts at capability base+4194304.
Placement and process-image accounting remain separate proof inputs.

## Actual construction ledger

Ledger control is a full u64 phase:
EMPTY0, CONSTRUCTING1, INSTALL_COMPLETE2, ROLLBACK_ENTERED3,
SUBSET_CLOSED4, PARTIAL_TERMINATED5, RECLAIM_ADMITTED6 and POISONED7.
PARTIAL_TERMINATED does not mean a child was created or joined.

| Offset | Ledger field |
| ---: | --- |
| 0 | native ledger control |
| 8,16,24,32 | full Runtime/root/activation/context generations |
| 40,48,56,64 | exact capture/issuer/clone/reader sources |
| 72,80,88,96 | exact FD source/cap table/reg table/V2 owner |
| 104,112 | full V2 instance and actual main PID/TID |
| 120 | signed original native failure result |
| 128..135 | reserved zero |
| 136 | actual owner-admitted mask:u32 |
| 140,144,148 | create-attempt/result/created masks:u32 |
| 152,156,160 | actual admission/cap/reg reservation masks:u32 |
| 164,168 | actual reg-bound and identity-hash masks:u32 |
| 172,176,180 | ADD-attempt/result/registered masks:u32 |
| 184,188 | actual cap-OPEN and admission-CONSUMED masks:u32 |
| 192,196,200 | DEL-attempt/result/success masks:u32 |
| 204,208,212 | close-attempt/result/closed masks:u32 |
| 216,220 | actual timer-disarm attempt/result:u32 |
| 224,228,232 | owned pre-close raw FD:i32; uncreated=-1 |
| 236 | reserved zero |
| 240,248,256 | signed create returns:i64 |
| 264,272 | signed ADD returns:i64 |
| 280,288 | signed DEL returns:i64 |
| 296,304,312 | signed close returns:i64 |
| 320 | signed timer-disarm return:i64 |
| 328,336,344 | actual control/timer sequences and frozen true prefix |
| 352,360,368,376 | actual reserved capability/registration handles |
| 384,392 | actual terminal admission controls |
| 400,408,416,424 | actual terminal capability/registration controls |
| 432 | native tables phase0 or2 |
| 440 | actual classified preclone Memory result |
| 448,452 | native cleanup class:u32 and actual result-recorded:u32 |
| 456 | actual full charged lease generation |
| 464,472 | actual abort begin/finish returns:i64 |
| 480 | exact abort companion256 |
| 488 | actual partial Memory return:i64 |
| 496,504 | reserved zero |

Private masks use only control/timer bits0/1. Raw create/close masks also use
epoll bit2. A bit records the actual native attempt or successful ownership
transition. An attempt is recorded at its exact CALL/syscall. Its result is
recorded only after return. A nonnegative create result, including FD0, creates
ownership. A negative result never creates ownership. The ledger's uncreated
raw fields start at-1. The prechild FD source may still contain its genuine
virgin zero raw words; those words cannot authorize a close.

The genuinely created raw FDs are pairwise distinct. An attempted ADD has a
nonpositive signed result; only zero registers ownership. An unknown positive
ADD result refuses progress. Whole cold tables reach phase2 before any owner
admission or create attempt. Phase0 therefore has every construction/cleanup
mask and all admission-prefix/sequence fields zero. Its untouched rows remain
virgin. Phase2 untouched cap, reg and admission rows remain FREE generation1.

The actual owner admission CAS issues prefix1 and then2 at its two fixed
sites. Partial failure retains the observed prefix0/1/2. It never fabricates
prefix2, an unattempted result, a registration, a capability or a joined child.

## Subset cleanup and complete-install boundary

Only genuinely reserved rows can retire. The native cleanup first disarms a
genuinely created timer, performs one DEL for each genuine registered subset,
and performs one close for each genuinely created control/timer/epoll FD.
Every operation has its exact owned argument and signed result. Close is never
retried. Unknown results, stale handles, duplicate ownership or a failed full
CAS retain resources and poison/refuse progress. Raw closure alone does not
grant a partial retirement or Memory receipt.

Issued registrations move through their actual state-specific UNBINDING3 to
RETIRED4 generation1 with directions0. Issued capabilities move through their
actual CLOSING3 and REVOKED4 to RETIRED5 generation1 with refs0. Actual admission
reservations move through their actual CONSUMED5 to RETIRED6 generation1.
Only issued payloads are scrubbed and only their raw fields become-1.
Unissued FREE generation1 or virgin BSS rows remain byte-identical.
The exact terminal controls are0x100000004,0x100000005 and0x100000006.
There is no reuse or speculative recycling of an unissued slot.

The distinct V4 holds actual CONSUMED generation1 admissions through every
ordinary fallible create, type/flag check, identity hash and ADD. It publishes
INSTALL_COMPLETE2 before the first success-only CONSUMED1-to-FREE2 recycle.
Only after both success-only recycles does it use the unchanged V2 verifier,
whose complete census requires FREE2, and publish the complete V2 FD source.
A mixed/recycled subset, failed recycle, or any post-boundary verifier/CAS
failure cannot reenter ROLLBACK_ENTERED or obtain a generation1 partial receipt.
That authority/invariant failure retains and fences. It may record genuine
one-attempt raw closes without claiming complete cleanup.

ProcessImage-only V4 and complete predecessors retain their exact old Code
and lifetime. The staging change belongs only to the distinct abortV4 variant.

## Three authentic termination classes

1. UNARMED: a genuinely successful charged normal-stack create is followed by
   the actual Memory abort0 and protected RETIRED7, with authenticated native
   no-clone provenance. EMPTY/no-create is not accepted.
2. NEGATIVE_CLONE: the actual negative clone result is classified by the real
   Memory result0 into protected RETIRED7. Entry WorkerShadow stays PREPARING1
   with its full issued activation and zero payload/context. It is not reset to
   EMPTY or falsely advanced to CLOSED. The signed cause is the actual negative
   clone result in both sources; zero or a positive cause is refused.
3. JOINED_CLONE: the actual positive child is drained and acquire-joined through
   release-exit, kernel CHILD_CLEARTID and the exact futex observation. Main
   closes the actual WorkerShadow to CLOSED5. The real join record is clone+256.

All classes bind the full issued lease generation. Classes1/2 have join pointer
zero and manufacture no exit or join receipt. Clear-TID alone, PID/TID alone,
worker_count1, shutdown status and caller booleans are never termination proof.
A positive child that may still access resources remains charged and BUSY.

## Fixed native ABI and live proof

All entries are no-argument. Status entries return0 on actual success and
nonzero on refusal. The getter returns only its own exact companion or0.

- `__tetra_kernel_deadline_construction_abort_begin_candidate_v3` consumes only
  the exact parent or child V4 begin continuation and claims ABORTING6.
- `__tetra_kernel_deadline_construction_abort_finish_candidate_v3` consumes only
  the exact retained-parent V4 finish continuation after actual subset retirement
  and the classified termination proof, then conditionally publishes ABORTED7.
- `__tetra_kernel_deadline_construction_abort_get_candidate_v3` accepts only
  the exact V4 getter or Memory getter continuation and rechecks the complete
  native sources, current protected lifecycle and actual terminated subset.

Fixed incoming begin returns are
`__tetra_actor_reactor_construction_abort_parent_begin_return_candidate_v4`
and `__tetra_actor_reactor_construction_abort_child_begin_return_candidate_v4`.
Finish/get returns are
`__tetra_actor_reactor_construction_abort_finish_return_candidate_v4` and
`__tetra_actor_reactor_construction_abort_get_return_candidate_v4`.
Memory's actual getter E8 returns at
`__memrt_kernel_deadline_construction_abort_get_return_candidate_v3`.

Zero-default source-owned Code/E8 gates refuse before any Data access.
Caller pointers, supplied site tables, patch markers or named Data metadata do
not issue an origin. Actual closed native construction must bind each finite
edge to the placed Code. A separate no-argument Coordinator accessor rechecks
the same four existing protected fields and the actual parent/child identity;
it does not widen the cold13 or coordinator4 accessor's callers or phases.
Cold startup uses ACTIVE3/COLD0/CAPTURED2 only. Creation184 stays the real
creation frame gate. Post-create operations do not trust a retained RW frame.

The parent proves real installed FS/TLS/canonical attached-main rows and PID/TID.
The child proves its real native non-main TID, source-owned clone/ThreadStart,
zero FS and r15, and full issued reactor generations. The child reads only
Kernel constructor Data/BSS, its charged stack and entry-owned WorkerShadow.
It does not dereference a retained frame, Runtime arena or any six-child mapping.
The reader64 and six copied mapping sources remain virgin for this cold route.

## Distinct Memory admission and remaining proof

The new Memory operation is
`__memrt_kernel_partial_startup_reclaim_candidate_v3`, called at the genuine
`__tetra_actor_reactor_partial_startup_reclaim_return_candidate_v4`.
It requires its separate protected partial admission, all actual six mapping
tuples/full generations and exact separately authenticated dynamic charges.
Complete StartupJoined176 and the V2 child-abort receiver remain unchanged.
Neither the companion nor a host snapshot helper can authorize an unmap/debit.
Old static source storage remains until image exit and is never reclaimed by
this partial dynamic protocol.

Retained static rows do not exclude resumed V2 admits/verifies or stale dynamic
pointers. Final native Code/CFG/address-flow, no-reentry, handler and alias proof
must exclude every such writer/reader after abort. Known child join excludes
that child only. RW snapshots, RegistryLock, restored masks and copied phases
do not prove parent/transitive exclusion. Without this proof the separate
Memory mutation fence stays BUSY. Process-image lifetime/accounting grants no
writer exclusion or execution permission.

## Canonical successor preimage

The following bytes use LF and include their trailing LF.

```text
KernelDeadlineConstructionAbortSuccessorV3|companion256_align64_ledger512_align64|distinct_private_abort_only|unselected_no_hookup
KernelDeadlineAbortControlV3|virgin0_fullcontrol_gen32_fixed1_phase8_reserved24zero|ABORTING6_ABORTED7|full64_instance_zero_to_one_no_truncation_reissue_wrap
KernelDeadlineAbortV2BindingV3|actual_source192_fullinstance1_fullOPEN2_true_admission_prefix0_1_2|old_V2_control_getter_complete_retirement_unchanged|two_Deadline_FDs_only_epoll_raw_separate
KernelDeadlineAbortCompanionV3|control0_instance8_V2source16_V2instance24_V2control32_prefix40_RuntimeArena48_RuntimeGen56_lifecycle64_rootGen72_PIDTID80_activation88_context96_ShadowRow104_capture112_Global120_ledger128_clone136_reader144_capbase152_regbase160_leaseGen168_cleanupKind176_join184_closedMask192_retiredCapMask196_retiredRegMask200_releasedAdmissionMask204_signedCause208_terminationClass216_digest224
KernelDeadlineAbortLedgerV3|control0_RuntimeGen8_rootGen16_activation24_context32_capture40_issuer48_clone56_reader64_FDsource72_capbase80_regbase88_V2source96_V2instance104_PIDTID112_signedCause120_reservedzero128_135
KernelDeadlineAbortMasksV3|ownerAdmitted136_createAttempt140_createResult144_created148_admissionReserved152_capReserved156_regReserved160_regBound164_hashInstalled168_ADDattempt172_ADDresult176_registered180_capOPEN184_admissionConsumed188_DELattempt192_DELresult196_DELsuccess200_closeAttempt204_closeResult208_closed212
KernelDeadlineAbortResultsV3|disarmAttempt216_disarmResult220_preRawFD224_228_232_zero236_createResults240_248_256_ADDresults264_272_DELresults280_288_closeResults296_304_312_disarmResult320_controlSequence328_timerSequence336_prefix344_capHandles352_360_regHandles368_376
KernelDeadlineAbortCensusV3|actual_admissionControls384_392_capControls400_408_regControls416_424_tablePhase432_precloneMemoryResult440_cleanupKind448_resultRecorded452_leaseGen456_beginResult464_finishResult472_companion480_partialMemoryResult488_zero496_504
KernelDeadlineAbortLedgerPhasesV3|EMPTY0_CONSTRUCTING1_INSTALL_COMPLETE2_ROLLBACK_ENTERED3_SUBSET_CLOSED4_PARTIAL_TERMINATED5_RECLAIM_ADMITTED6_POISONED7|phase2_before_first_success_only_recycle
KernelDeadlineAbortGeometryV3|old_Data2112_and_BSS8425472_align4096_unchanged|appended_ledger_at2112_total2624|issuer_FDsource_plus128_clone_plus192_reader_plus1984_join_clone_plus256|registrationbase_capbase_plus4194304
KernelDeadlineAbortAttemptV3|attempt_at_exact_native_CALL_or_syscall_result_after_return|FD_zero_valid_signed_nonnegative_created|prefix_never_synthetic2|failed_negative_result_not_created|masks_width2_private_width3_raw
KernelDeadlineAbortRetirementV3|DEL_exact_registered_subset_one_attempt|disarm_created_timer_one_attempt|close_exact_created_control_timer_epoll_one_attempt|actual_reserved_cap_RETIRED_gen1_refs0_reg_RETIRED_gen1_directions0_admission_RETIRED_gen1|scrub_only_issued_payload_raw_minus1|unissued_FREEgen1_or_virgin_unchanged
KernelDeadlineAbortCommitV3|hold_actual_admission_CONSUMED_gen1_through_ordinary_create_class_hash_ADD|INSTALL_COMPLETE2_before_either_FREE2_recycle|unchanged_V2_verifier_requires_FREE2_after_fence|mixed_recycled_or_post_fence_failure_no_partial_receipt
KernelDeadlineAbortTerminationV3|class1_real_charged_create_then_Memory_abort0_protected_RETIRED7_no_clone|class2_real_negative_clone_Memory_result0_RETIRED7_Shadow_PREPARING1_issued_activation_payload_context_zero|class3_real_release_exit_CHILD_CLEARTID_futex_acquire_join_Shadow_CLOSED5|class1_2_join_pointer_zero_no_fake_join
KernelDeadlineAbortOriginsV3|fixed_native_parent_child_begin_and_parent_finish_get_E8|fresh_protected_four_field_live_getter|actual_main_FS_rows_or_actual_child_TID_zeroFS_r15zero|full_root_Runtime_reactor_lease_generations|no_retained_snapshot_as_fresh_authority
KernelDeadlineAbortNoBorrowV3|child_reads_only_Kernel_constructor_Data_BSS_charged_stack_entry_WorkerShadow_precommit|reader64_and_six_copies_virgin|no_frame_Runtime_arena_or_six_child_mapping_dereference_on_child_path
KernelDeadlineAbortMemoryV3|distinct_authenticated_partial_admission_not_complete176|exact_protected_six_mapping_tuples_and_dynamic_charges|no_static_source_release|no_V2_child_abort_widening|unknown_subset_join_or_debit_retained_BUSY
KernelDeadlineAbortWriterV3|final_Code_CFG_address_flow_no_reentry_alias_handler_proof_excludes_resumed_V2_admit_verify_stale_dynamic_pointer|retained_static_rows_or_RW_snapshots_not_exclusion|absent_proof_Memory_fence_BUSY
KernelDeadlineAbortLimitsV3|complete_V2_and_public_domains_descriptors_refs_unchanged|no_new_private_epoll_grant|no_credit_role_field_syscall_expansion|no_runtime_selection_or_execution
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=d3fddfd8ead58d4dcad816cf6c27d594f5cb0b664c0734048ba93eaf423009e0
payload_sha256=0fc9f44e4b1336b79f53fc84aa036ef7db9ae831a8df476ba63f8dbff6bc4f69
-->

## Proof status

The runtimeabi functions check serialized geometry and complete scalar linkage
only. Their pure fixtures are not native proof. The native abort/partial reactor
constructors and final source/role/placement/CFG validation remain separate
unfinished work. No tests or execution ran in this lane. No runtime selection,
syscall right, protected field, trusted role, public domain or credit is added.
