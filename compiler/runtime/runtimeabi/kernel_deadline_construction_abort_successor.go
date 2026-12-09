package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

// This successor is unselected. Serialized checks cannot authenticate native
// Code, issue an instance, prove a join, or authorize a Memory debit or unmap.
const (
	KernelDeadlineConstructionAbortBytesV3             = 256
	KernelDeadlineConstructionAbortAlignmentV3         = 64
	KernelDeadlineConstructionRollbackBytesV3          = 512
	KernelDeadlineConstructionRollbackAlignmentV3      = 64
	KernelDeadlineConstructionReactorDataPrefixBytesV3 = 2112
	KernelDeadlineConstructionReactorDataBytesV3       = 2624
	KernelDeadlineConstructionReactorBSSBytesV3        = 8425472
	KernelDeadlineConstructionAbortInstanceV3          = uint64(1)
	KernelDeadlineConstructionAbortControlGenerationV3 = uint32(1)
	KernelDeadlineConstructionAbortContractSHA256V3    = "0fc9f44e4b1336b79f53fc84aa036ef7db9ae8" +
		"31a8df476ba63f8dbff6bc4f69"
	KernelDeadlineConstructionAbortContractPreimageBytesV3 = 4644
	KernelDeadlineConstructionAbortSourceSymbolV3          = "__tetra_kernel_deadline_construction_" +
		"abort_source_candidate_v3"
	KernelDeadlineConstructionAbortBeginSymbolV3 = "__tetra_kernel_deadline_construction_abort_" +
		"begin_candidate_v3"
	KernelDeadlineConstructionAbortFinishSymbolV3 = "__tetra_kernel_deadline_construction_abort_" +
		"finish_candidate_v3"
	KernelDeadlineConstructionAbortGetSymbolV3 = "__tetra_kernel_deadline_construction_abort_" +
		"get_candidate_v3"
	KernelDeadlineConstructionRollbackSourceSymbolV3 = "__tetra_actor_reactor_construction_rollback_" +
		"source_candidate_v4"
)

type KernelDeadlineConstructionAbortPhaseV3 uint8

const (
	KernelDeadlineConstructionAbortVirginV3 KernelDeadlineConstructionAbortPhaseV3 = 0
	KernelDeadlineConstructionAbortingV3    KernelDeadlineConstructionAbortPhaseV3 = 6
	KernelDeadlineConstructionAbortedV3     KernelDeadlineConstructionAbortPhaseV3 = 7
)

type KernelDeadlineConstructionRollbackPhaseV3 uint64

const (
	KernelDeadlineConstructionRollbackEmptyV3 KernelDeadlineConstructionRollbackPhaseV3 = iota
	KernelDeadlineConstructionRollbackConstructingV3
	KernelDeadlineConstructionRollbackInstallCompleteV3
	KernelDeadlineConstructionRollbackEnteredV3
	KernelDeadlineConstructionRollbackSubsetClosedV3
	KernelDeadlineConstructionRollbackPartialTerminatedV3
	KernelDeadlineConstructionRollbackReclaimAdmittedV3
	KernelDeadlineConstructionRollbackPoisonedV3
)

type KernelDeadlineConstructionCleanupKindV3 uint64

const (
	KernelDeadlineConstructionCleanupUnarmedV3       KernelDeadlineConstructionCleanupKindV3 = 1
	KernelDeadlineConstructionCleanupNegativeCloneV3 KernelDeadlineConstructionCleanupKindV3 = 2
	KernelDeadlineConstructionCleanupJoinedCloneV3   KernelDeadlineConstructionCleanupKindV3 = 3
)

const (
	KernelDeadlineAbortControlOffsetV3                 = 0
	KernelDeadlineAbortInstanceOffsetV3                = 8
	KernelDeadlineAbortV2SourceOffsetV3                = 16
	KernelDeadlineAbortV2InstanceOffsetV3              = 24
	KernelDeadlineAbortV2ControlOffsetV3               = 32
	KernelDeadlineAbortPrefixOffsetV3                  = 40
	KernelDeadlineAbortRuntimeArenaOffsetV3            = 48
	KernelDeadlineAbortRuntimeGenerationOffsetV3       = 56
	KernelDeadlineAbortLifecycleControlOffsetV3        = 64
	KernelDeadlineAbortRootGenerationOffsetV3          = 72
	KernelDeadlineAbortMainPIDTIDOffsetV3              = 80
	KernelDeadlineAbortActivationOffsetV3              = 88
	KernelDeadlineAbortContextOffsetV3                 = 96
	KernelDeadlineAbortShadowRowOffsetV3               = 104
	KernelDeadlineAbortCaptureOffsetV3                 = 112
	KernelDeadlineAbortGlobalOffsetV3                  = 120
	KernelDeadlineAbortLedgerOffsetV3                  = 128
	KernelDeadlineAbortCloneOffsetV3                   = 136
	KernelDeadlineAbortReaderOffsetV3                  = 144
	KernelDeadlineAbortCapabilityBaseOffsetV3          = 152
	KernelDeadlineAbortRegistrationBaseOffsetV3        = 160
	KernelDeadlineAbortLeaseGenerationOffsetV3         = 168
	KernelDeadlineAbortCleanupKindOffsetV3             = 176
	KernelDeadlineAbortJoinOffsetV3                    = 184
	KernelDeadlineAbortClosedMaskOffsetV3              = 192
	KernelDeadlineAbortRetiredCapabilityMaskOffsetV3   = 196
	KernelDeadlineAbortRetiredRegistrationMaskOffsetV3 = 200
	KernelDeadlineAbortReleasedAdmissionMaskOffsetV3   = 204
	KernelDeadlineAbortSignedCauseOffsetV3             = 208
	KernelDeadlineAbortTerminationClassOffsetV3        = 216
	KernelDeadlineAbortDigestOffsetV3                  = 224
)
const (
	KernelDeadlineRollbackControlOffsetV3              = 0
	KernelDeadlineRollbackRuntimeGenerationOffsetV3    = 8
	KernelDeadlineRollbackRootGenerationOffsetV3       = 16
	KernelDeadlineRollbackActivationOffsetV3           = 24
	KernelDeadlineRollbackContextOffsetV3              = 32
	KernelDeadlineRollbackCaptureOffsetV3              = 40
	KernelDeadlineRollbackIssuerOffsetV3               = 48
	KernelDeadlineRollbackCloneOffsetV3                = 56
	KernelDeadlineRollbackReaderOffsetV3               = 64
	KernelDeadlineRollbackFDSourceOffsetV3             = 72
	KernelDeadlineRollbackCapabilityBaseOffsetV3       = 80
	KernelDeadlineRollbackRegistrationBaseOffsetV3     = 88
	KernelDeadlineRollbackV2SourceOffsetV3             = 96
	KernelDeadlineRollbackV2InstanceOffsetV3           = 104
	KernelDeadlineRollbackMainPIDTIDOffsetV3           = 112
	KernelDeadlineRollbackSignedCauseOffsetV3          = 120
	KernelDeadlineRollbackReservedOffsetV3             = 128
	KernelDeadlineRollbackOwnerAdmittedOffsetV3        = 136
	KernelDeadlineRollbackCreateAttemptOffsetV3        = 140
	KernelDeadlineRollbackCreateResultOffsetV3         = 144
	KernelDeadlineRollbackCreatedOffsetV3              = 148
	KernelDeadlineRollbackAdmissionReservedOffsetV3    = 152
	KernelDeadlineRollbackCapabilityReservedOffsetV3   = 156
	KernelDeadlineRollbackRegistrationReservedOffsetV3 = 160
	KernelDeadlineRollbackRegistrationBoundOffsetV3    = 164
	KernelDeadlineRollbackHashInstalledOffsetV3        = 168
	KernelDeadlineRollbackAddAttemptOffsetV3           = 172
	KernelDeadlineRollbackAddResultOffsetV3            = 176
	KernelDeadlineRollbackRegisteredOffsetV3           = 180
	KernelDeadlineRollbackCapabilityOpenOffsetV3       = 184
	KernelDeadlineRollbackAdmissionConsumedOffsetV3    = 188
	KernelDeadlineRollbackDelAttemptOffsetV3           = 192
	KernelDeadlineRollbackDelResultOffsetV3            = 196
	KernelDeadlineRollbackDelSuccessOffsetV3           = 200
	KernelDeadlineRollbackCloseAttemptOffsetV3         = 204
	KernelDeadlineRollbackCloseResultOffsetV3          = 208
	KernelDeadlineRollbackClosedOffsetV3               = 212
	KernelDeadlineRollbackDisarmAttemptOffsetV3        = 216
	KernelDeadlineRollbackDisarmResultOffsetV3         = 220
	KernelDeadlineRollbackRawFDOffsetV3                = 224
	KernelDeadlineRollbackRawFDReservedOffsetV3        = 236
	KernelDeadlineRollbackCreateReturnsOffsetV3        = 240
	KernelDeadlineRollbackAddReturnsOffsetV3           = 264
	KernelDeadlineRollbackDelReturnsOffsetV3           = 280
	KernelDeadlineRollbackCloseReturnsOffsetV3         = 296
	KernelDeadlineRollbackDisarmReturnOffsetV3         = 320
	KernelDeadlineRollbackControlSequenceOffsetV3      = 328
	KernelDeadlineRollbackTimerSequenceOffsetV3        = 336
	KernelDeadlineRollbackPrefixOffsetV3               = 344
	KernelDeadlineRollbackCapabilityHandlesOffsetV3    = 352
	KernelDeadlineRollbackRegistrationHandlesOffsetV3  = 368
	KernelDeadlineRollbackAdmissionControlsOffsetV3    = 384
	KernelDeadlineRollbackCapabilityControlsOffsetV3   = 400
	KernelDeadlineRollbackRegistrationControlsOffsetV3 = 416
	KernelDeadlineRollbackTablesPhaseOffsetV3          = 432
	KernelDeadlineRollbackPrecloneMemoryReturnOffsetV3 = 440
	KernelDeadlineRollbackCleanupKindOffsetV3          = 448
	KernelDeadlineRollbackMemoryResultRecordedOffsetV3 = 452
	KernelDeadlineRollbackLeaseGenerationOffsetV3      = 456
	KernelDeadlineRollbackBeginReturnOffsetV3          = 464
	KernelDeadlineRollbackFinishReturnOffsetV3         = 472
	KernelDeadlineRollbackCompanionOffsetV3            = 480
	KernelDeadlineRollbackPartialMemoryReturnOffsetV3  = 488
	KernelDeadlineRollbackTailReservedOffsetV3         = 496
)

const kernelDeadlineConstructionAbortPreimageV3 = `KernelDeadlineConstructionAbortSuccessorV3|com` +
	`panion256_align64_ledger512_align64|distinct_private_abort_only|unselected_no_hookup
KernelDeadlineAbortControlV3|virgin0_fullcontrol_gen32_fixed1_phase8_reserved24zero|ABORTING6_` +
	`ABORTED7|full64_instance_zero_to_one_no_truncation_reissue_wrap
KernelDeadlineAbortV2BindingV3|actual_source192_fullinstance1_fullOPEN2_true_admission_prefix0_1_` +
	`2|old_V2_control_getter_complete_retirement_unchanged|two_Deadline_FDs_only_epoll_raw_separate
KernelDeadlineAbortCompanionV3|control0_instance8_V2source16_V2instance24_V2control32_prefix40_` +
	`RuntimeArena48_RuntimeGen56_lifecycle64_rootGen72_PIDTID80_activation88_context96_ShadowRow104_` +
	`capture112_Global120_ledger128_clone136_reader144_capbase152_regbase160_leaseGen168_` +
	`cleanupKind176_join184_closedMask192_retiredCapMask196_retiredRegMask200_` +
	`releasedAdmissionMask204_signedCause208_terminationClass216_digest224
KernelDeadlineAbortLedgerV3|control0_RuntimeGen8_rootGen16_activation24_context32_capture40_` +
	`issuer48_clone56_reader64_FDsource72_capbase80_regbase88_V2source96_V2instance104_PIDTID112_` +
	`signedCause120_reservedzero128_135
KernelDeadlineAbortMasksV3|ownerAdmitted136_createAttempt140_createResult144_created148_` +
	`admissionReserved152_capReserved156_regReserved160_regBound164_hashInstalled168_ADDattempt172_` +
	`ADDresult176_registered180_capOPEN184_admissionConsumed188_DELattempt192_DELresult196_` +
	`DELsuccess200_closeAttempt204_closeResult208_closed212
KernelDeadlineAbortResultsV3|disarmAttempt216_disarmResult220_preRawFD224_228_232_zero236_` +
	`createResults240_248_256_ADDresults264_272_DELresults280_288_closeResults296_304_312_` +
	`disarmResult320_controlSequence328_timerSequence336_prefix344_capHandles352_360_regHandles368_376
KernelDeadlineAbortCensusV3|actual_admissionControls384_392_capControls400_408_regControls416_` +
	`424_tablePhase432_precloneMemoryResult440_cleanupKind448_resultRecorded452_leaseGen456_` +
	`beginResult464_finishResult472_companion480_partialMemoryResult488_zero496_504
KernelDeadlineAbortLedgerPhasesV3|EMPTY0_CONSTRUCTING1_INSTALL_COMPLETE2_ROLLBACK_ENTERED3_` +
	`SUBSET_CLOSED4_PARTIAL_TERMINATED5_RECLAIM_ADMITTED6_POISONED7|phase2_before_first_success_` +
	`only_recycle
KernelDeadlineAbortGeometryV3|old_Data2112_and_BSS8425472_align4096_unchanged|appended_ledger_` +
	`at2112_total2624|issuer_FDsource_plus128_clone_plus192_reader_plus1984_join_clone_` +
	`plus256|registrationbase_capbase_plus4194304
KernelDeadlineAbortAttemptV3|attempt_at_exact_native_CALL_or_syscall_result_after_return|FD_zero_` +
	`valid_signed_nonnegative_created|prefix_never_synthetic2|failed_negative_result_not_` +
	`created|masks_width2_private_width3_raw
KernelDeadlineAbortRetirementV3|DEL_exact_registered_subset_one_attempt|disarm_created_timer_one_` +
	`attempt|close_exact_created_control_timer_epoll_one_attempt|actual_reserved_cap_RETIRED_gen1_` +
	`refs0_reg_RETIRED_gen1_directions0_admission_RETIRED_gen1|scrub_only_issued_payload_raw_` +
	`minus1|unissued_FREEgen1_or_virgin_unchanged
KernelDeadlineAbortCommitV3|hold_actual_admission_CONSUMED_gen1_through_ordinary_create_class_` +
	`hash_ADD|INSTALL_COMPLETE2_before_either_FREE2_recycle|unchanged_V2_verifier_requires_FREE2_` +
	`after_fence|mixed_recycled_or_post_fence_failure_no_partial_receipt
KernelDeadlineAbortTerminationV3|class1_real_charged_create_then_Memory_abort0_protected_` +
	`RETIRED7_no_clone|class2_real_negative_clone_Memory_result0_RETIRED7_Shadow_PREPARING1_issued_` +
	`activation_payload_context_zero|class3_real_release_exit_CHILD_CLEARTID_futex_acquire_join_` +
	`Shadow_CLOSED5|class1_2_join_pointer_zero_no_fake_join
KernelDeadlineAbortOriginsV3|fixed_native_parent_child_begin_and_parent_finish_get_E8|fresh_` +
	`protected_four_field_live_getter|actual_main_FS_rows_or_actual_child_TID_zeroFS_r15zero|full_` +
	`root_Runtime_reactor_lease_generations|no_retained_snapshot_as_fresh_authority
KernelDeadlineAbortNoBorrowV3|child_reads_only_Kernel_constructor_Data_BSS_charged_stack_entry_` +
	`WorkerShadow_precommit|reader64_and_six_copies_virgin|no_frame_Runtime_arena_or_six_child_` +
	`mapping_dereference_on_child_path
KernelDeadlineAbortMemoryV3|distinct_authenticated_partial_admission_not_complete176|exact_` +
	`protected_six_mapping_tuples_and_dynamic_charges|no_static_source_release|no_V2_child_abort_` +
	`widening|unknown_subset_join_or_debit_retained_BUSY
KernelDeadlineAbortWriterV3|final_Code_CFG_address_flow_no_reentry_alias_handler_proof_excludes_` +
	`resumed_V2_admit_verify_stale_dynamic_pointer|retained_static_rows_or_RW_snapshots_not_` +
	`exclusion|absent_proof_Memory_fence_BUSY
KernelDeadlineAbortLimitsV3|complete_V2_and_public_domains_descriptors_refs_unchanged|no_new_` +
	`private_epoll_grant|no_credit_role_field_syscall_expansion|no_runtime_selection_or_execution
`

func KernelDeadlineConstructionAbortContractPreimageV3() string {
	return kernelDeadlineConstructionAbortPreimageV3
}
func KernelDeadlineConstructionAbortContractDigestV3() [32]byte {
	return sha256.Sum256([]byte(kernelDeadlineConstructionAbortPreimageV3))
}

func KernelDeadlineConstructionAbortControlV3(
	phase KernelDeadlineConstructionAbortPhaseV3,
) (uint64, bool) {
	switch phase {
	case KernelDeadlineConstructionAbortVirginV3:
		return 0, true
	case KernelDeadlineConstructionAbortingV3, KernelDeadlineConstructionAbortedV3:
		return uint64(KernelDeadlineConstructionAbortControlGenerationV3)<<32 | uint64(phase), true
	default:
		return 0, false
	}
}
func kernelDeadlineAbortWordV3(raw []byte, off int) uint64 {
	return binary.LittleEndian.Uint64(raw[off : off+8])
}
func kernelDeadlineAbortMaskV3(raw []byte, off int) uint32 {
	return binary.LittleEndian.Uint32(raw[off : off+4])
}
func kernelDeadlineAbortAddressV3(word uint64, alignment uint64) bool {
	return word != 0 && word&(alignment-1) == 0
}

// ValidateKernelDeadlineConstructionAbortSnapshotV3 checks only serialized
// extent, full words and fields. Phase7 has no authority without actual source
// origins, a protected live recheck and the independently checked native ledger.
func ValidateKernelDeadlineConstructionAbortSnapshotV3(
	raw []byte,
	phase KernelDeadlineConstructionAbortPhaseV3,
) error {
	if len(raw) != KernelDeadlineConstructionAbortBytesV3 {
		return fmt.Errorf("Deadline construction abort: companion extent differs")
	}
	word := func(off int) uint64 { return kernelDeadlineAbortWordV3(raw, off) }
	control, ok := KernelDeadlineConstructionAbortControlV3(phase)
	if !ok ||
		phase != KernelDeadlineConstructionAbortingV3 &&
			phase != KernelDeadlineConstructionAbortedV3 ||
		word(0) != control || word(8) != 1 || word(24) != KernelDeadlineInternalOwnerInstanceV2 ||
		word(32) != 0x100000002 ||
		word(40) > 2 {
		return fmt.Errorf("Deadline construction abort: complete instance, phase or V2 prefix differs")
	}
	for _, off := range []int{16, 48, 104, 112, 120, 128, 136, 144, 152, 160} {
		if !kernelDeadlineAbortAddressV3(word(off), 64) {
			return fmt.Errorf("Deadline construction abort: native source geometry differs")
		}
	}
	if word(48)&4095 != 0 ||
		word(64)&0xffff != 3 ||
		word(64)>>16 == 0 ||
		word(56) == 0 ||
		word(72) == 0 ||
		word(88) == 0 || word(96) == 0 || word(168) != word(88) {
		return fmt.Errorf("Deadline construction abort: full native generations differ")
	}
	pid, tid := uint32(word(80)), uint32(word(80)>>32)
	if pid == 0 || pid != tid {
		return fmt.Errorf("Deadline construction abort: main identity differs")
	}
	kind := KernelDeadlineConstructionCleanupKindV3(word(176))
	if kind < 1 || kind > 3 || word(216) != uint64(kind) {
		return fmt.Errorf("Deadline construction abort: typed termination class differs")
	}
	if kind == KernelDeadlineConstructionCleanupNegativeCloneV3 && int64(word(208)) >= 0 {
		return fmt.Errorf("Deadline construction abort: classified clone result is not negative")
	}
	if kind == KernelDeadlineConstructionCleanupJoinedCloneV3 {
		if word(184) != word(136)+256 || word(184) < word(136) {
			return fmt.Errorf("Deadline construction abort: actual join record differs")
		}
	} else if word(184) != 0 {
		return fmt.Errorf("Deadline construction abort: no-child class fabricated a join")
	}
	if kernelDeadlineAbortMaskV3(raw, 192)&^uint32(7) != 0 {
		return fmt.Errorf("Deadline construction abort: raw close subset differs")
	}
	for _, off := range []int{196, 200, 204} {
		if kernelDeadlineAbortMaskV3(raw, off)&^uint32(3) != 0 {
			return fmt.Errorf("Deadline construction abort: private retired subset differs")
		}
	}
	digest := KernelDeadlineConstructionAbortContractDigestV3()
	for i, value := range digest {
		if raw[224+i] != value {
			return fmt.Errorf("Deadline construction abort: authored contract differs")
		}
	}
	return nil
}

// This finite serialized census does not prove that any attempt, result,
// retirement, no-reader condition or native termination actually occurred.
func ValidateKernelDeadlineConstructionRollbackSnapshotV3(
	raw []byte,
	phase KernelDeadlineConstructionRollbackPhaseV3,
) error {
	if len(raw) != KernelDeadlineConstructionRollbackBytesV3 {
		return fmt.Errorf("Deadline construction abort: ledger extent differs")
	}
	word := func(off int) uint64 { return kernelDeadlineAbortWordV3(raw, off) }
	mask := func(off int) uint32 { return kernelDeadlineAbortMaskV3(raw, off) }
	if phase != KernelDeadlineConstructionRollbackPartialTerminatedV3 &&
		phase != KernelDeadlineConstructionRollbackReclaimAdmittedV3 ||
		word(0) != uint64(phase) || word(104) != 1 || word(128) != 0 || mask(236) != 0 ||
		word(496) != 0 ||
		word(504) != 0 {
		return fmt.Errorf("Deadline construction abort: ledger phase or reserved fields differ")
	}
	for _, off := range []int{8, 16, 24, 32, 456} {
		if word(off) == 0 {
			return fmt.Errorf("Deadline construction abort: full ledger generation differs")
		}
	}
	if word(456) != word(24) {
		return fmt.Errorf("Deadline construction abort: actual lease generation differs")
	}
	for _, off := range []int{40, 48, 56, 64, 72, 80, 88, 96, 480} {
		if !kernelDeadlineAbortAddressV3(word(off), 64) {
			return fmt.Errorf("Deadline construction abort: ledger source geometry differs")
		}
	}
	pid, tid := uint32(word(112)), uint32(word(112)>>32)
	if pid == 0 || pid != tid {
		return fmt.Errorf("Deadline construction abort: ledger main identity differs")
	}
	kind := KernelDeadlineConstructionCleanupKindV3(mask(448))
	if kind < 1 || kind > 3 || mask(452) != 1 || word(440) != 0 || word(464) != 0 || word(472) != 0 ||
		word(488) != 0 {
		return fmt.Errorf(
			"Deadline construction abort: actual Memory/begin/finish classification differs",
		)
	}
	if kind == KernelDeadlineConstructionCleanupNegativeCloneV3 && int64(word(120)) >= 0 {
		return fmt.Errorf("Deadline construction abort: classified clone result is not negative")
	}
	prefix := word(344)
	if prefix > 2 {
		return fmt.Errorf("Deadline construction abort: true admission prefix differs")
	}
	wantAdmitted := uint32((uint64(1) << prefix) - 1)
	if mask(136) != wantAdmitted || word(328) != func() uint64 {
		if prefix == 0 {
			return 0
		}
		return 1
	}() ||
		word(336) != func() uint64 {
			if prefix < 2 {
				return 0
			}
			return 2
		}() {
		return fmt.Errorf("Deadline construction abort: issued prefix was manufactured")
	}
	for _, off := range []int{136, 152, 156, 160, 164, 168, 172, 176, 180, 184, 188, 192, 196, 200} {
		if mask(off)&^uint32(3) != 0 {
			return fmt.Errorf("Deadline construction abort: private mask width differs")
		}
	}
	for _, off := range []int{140, 144, 148, 204, 208, 212} {
		if mask(off)&^uint32(7) != 0 {
			return fmt.Errorf("Deadline construction abort: raw mask width differs")
		}
	}
	subset := func(child, parent int) bool { return mask(child)&^mask(parent) == 0 }
	if mask(144) != mask(140) ||
		mask(208) != mask(204) ||
		mask(212) != mask(148) ||
		mask(204) != mask(148) ||
		mask(176) != mask(172) ||
		mask(196) != mask(192) ||
		mask(200) != mask(180) ||
		mask(192) != mask(180) ||
		!subset(148, 140) || mask(140)&3&^mask(136) != 0 || !subset(152, 148) || !subset(156, 152) ||
		!subset(160, 156) || !subset(164, 160) || !subset(168, 164) || !subset(172, 168) ||
		!subset(180, 172) || !subset(184, 180) || !subset(188, 184) {
		return fmt.Errorf("Deadline construction abort: attempted/created/reserved/closed subset differs")
	}
	for slot := 0; slot < 3; slot++ {
		bit := uint32(1) << slot
		returned := int64(word(240 + slot*8))
		rawFD := int32(mask(224 + slot*4))
		attempted := mask(140)&bit != 0
		created := mask(148)&bit != 0
		if created != (attempted && returned >= 0) || attempted && returned > 0x7fffffff ||
			created && int64(rawFD) != returned || !created && rawFD != -1 ||
			!attempted && returned != 0 || word(296+slot*8) != 0 {
			return fmt.Errorf("Deadline construction abort: signed create/close result differs")
		}
	}
	for slot := 0; slot < 3; slot++ {
		for other := slot + 1; other < 3; other++ {
			if mask(148)&(uint32(1)<<slot) != 0 && mask(148)&(uint32(1)<<other) != 0 &&
				mask(224+slot*4) == mask(224+other*4) {
				return fmt.Errorf("Deadline construction abort: duplicate created raw FD ownership")
			}
		}
	}
	for slot := 0; slot < 2; slot++ {
		bit := uint32(1) << slot
		add := int64(word(264 + slot*8))
		if mask(180)&bit != 0 != (mask(172)&bit != 0 && add == 0) || mask(172)&bit == 0 && add != 0 ||
			mask(172)&bit != 0 && add > 0 || word(280+slot*8) != 0 {
			return fmt.Errorf("Deadline construction abort: actual ADD/DEL result differs")
		}
	}
	createdTimer := mask(148)&2 != 0
	if mask(216) > 1 || mask(220) > 1 || (mask(216) == 1) != createdTimer || mask(220) != mask(216) ||
		word(320) != 0 {
		return fmt.Errorf("Deadline construction abort: actual timer disarm differs")
	}
	if word(432) != 0 && word(432) != 2 {
		return fmt.Errorf("Deadline construction abort: tables phase differs")
	}
	fdSource := word(72)
	capBase := word(80)
	if fdSource > ^uint64(0)-2624 ||
		capBase > ^uint64(0)-KernelDeadlineConstructionReactorBSSBytesV3 ||
		capBase&4095 != 0 ||
		word(48) != fdSource+128 || word(56) != fdSource+192 ||
		word(64) != fdSource+1984 ||
		word(88) != capBase+4194304 {
		return fmt.Errorf("Deadline construction abort: unchanged reactor Data/BSS geometry differs")
	}
	if word(432) == 0 {
		for off := 136; off <= 220; off += 4 {
			if mask(off) != 0 {
				return fmt.Errorf("Deadline construction abort: virgin tables contain native construction")
			}
		}
		if prefix != 0 || word(328) != 0 || word(336) != 0 {
			return fmt.Errorf("Deadline construction abort: admission preceded actual cold tables")
		}
	}
	if kind != KernelDeadlineConstructionCleanupJoinedCloneV3 &&
		(prefix != 0 || mask(140) != 0 || word(432) != 0) {
		return fmt.Errorf("Deadline construction abort: no-child class contains child FD construction")
	}
	for slot := 0; slot < 2; slot++ {
		bit := uint32(1) << slot
		free := uint64(0)
		if word(432) == 2 {
			free = uint64(1) << 32
		}
		capWant, regWant, admitWant := free, free, free
		capHandle, regHandle := uint64(0), uint64(0)
		if mask(156)&bit != 0 {
			capWant = 0x100000005
			capHandle = 0x100000001 + uint64(slot)
		}
		if mask(160)&bit != 0 {
			regWant = 0x100000004
			regHandle = 0x100000001 + uint64(slot)
		}
		if mask(152)&bit != 0 {
			admitWant = 0x100000006
		}
		if word(384+slot*8) != admitWant || word(400+slot*8) != capWant || word(416+slot*8) != regWant ||
			word(352+slot*8) != capHandle || word(368+slot*8) != regHandle {
			return fmt.Errorf("Deadline construction abort: actual issued or unchanged row census differs")
		}
	}
	return nil
}

// Crosschecks serialized complete words only. No slice address stands in for
// the exact placed Data source, and no host linkage grants native authority.
func ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(
	companion, ledger, owner []byte,
	phase KernelDeadlineConstructionRollbackPhaseV3,
) error {
	if err := ValidateKernelDeadlineConstructionAbortSnapshotV3(
		companion,
		KernelDeadlineConstructionAbortedV3,
	); err != nil {
		return err
	}
	if err := ValidateKernelDeadlineConstructionRollbackSnapshotV3(ledger, phase); err != nil {
		return err
	}
	if err := ValidateKernelDeadlineInternalOwnerSnapshotV2(
		owner,
		KernelDeadlineInternalOwnerOpenV2,
	); err != nil {
		return err
	}
	c := func(off int) uint64 { return kernelDeadlineAbortWordV3(companion, off) }
	l := func(off int) uint64 { return kernelDeadlineAbortWordV3(ledger, off) }
	o := func(off int) uint64 { return kernelDeadlineAbortWordV3(owner, off) }
	for _, pair := range [][2]int{
		{24, 24},
		{32, 0},
		{40, 120},
		{48, 64},
		{56, 72},
		{64, 48},
		{72, 56},
		{80, 80},
		{88, 96},
		{96, 104},
		{104, 112},
		{112, 32},
		{120, 40},
	} {
		if c(pair[0]) != o(pair[1]) {
			return fmt.Errorf("Deadline construction abort: actual V2 full binding differs")
		}
	}
	for _, pair := range [][2]int{
		{16, 96},
		{24, 104},
		{40, 344},
		{56, 8},
		{72, 16},
		{80, 112},
		{88, 24},
		{96, 32},
		{112, 40},
		{136, 56},
		{144, 64},
		{152, 80},
		{160, 88},
		{168, 456},
		{176, 448},
		{208, 120},
	} {
		value := l(pair[1])
		if pair[1] == 448 {
			value = uint64(kernelDeadlineAbortMaskV3(ledger, 448))
		}
		if c(pair[0]) != value {
			return fmt.Errorf("Deadline construction abort: actual ledger full binding differs")
		}
	}
	if o(88) != l(48) ||
		kernelDeadlineAbortMaskV3(companion, 192) != kernelDeadlineAbortMaskV3(ledger, 212) ||
		kernelDeadlineAbortMaskV3(companion, 196) != kernelDeadlineAbortMaskV3(ledger, 156) ||
		kernelDeadlineAbortMaskV3(companion, 200) != kernelDeadlineAbortMaskV3(ledger, 160) ||
		kernelDeadlineAbortMaskV3(companion, 204) != kernelDeadlineAbortMaskV3(ledger, 152) {
		return fmt.Errorf("Deadline construction abort: actual terminal subset differs")
	}
	if c(128) != l(72)+KernelDeadlineConstructionReactorDataPrefixBytesV3 {
		return fmt.Errorf("Deadline construction abort: appended actual ledger origin differs")
	}
	return nil
}
