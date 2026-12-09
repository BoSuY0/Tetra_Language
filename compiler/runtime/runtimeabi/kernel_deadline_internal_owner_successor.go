package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

// This private successor is unselected. A token or a structural snapshot check
// cannot issue native authority, authenticate a caller, or authorize reclamation.
type KernelDeadlineInternalOwnerTokenV2 uint64

const (
	KernelDeadlineInternalOwnerTokenValueV2 KernelDeadlineInternalOwnerTokenV2 = 0x444c4e3200000000
	KernelDeadlineInternalOwnerBytesV2                                         = 192
	KernelDeadlineInternalOwnerAlignmentV2                                     = 64
	KernelDeadlineInternalOwnerKindV2                                          = 1
	KernelDeadlineInternalOwnerInstanceV2                                      = uint64(1)

	KernelDeadlineInternalOwnerControlGenerationV2 = uint32(1)
	KernelDeadlineInternalOwnerContractSHA256V2    = "6830979" +
		"93cecda31e25f757122f0be34b30f0df99a7a03552fbbe6737f61a27f"
	KernelDeadlineInternalOwnerContractPreimageBytesV2 = 2018
)

type KernelDeadlineInternalOwnerPhaseV2 uint8

const (
	KernelDeadlineInternalOwnerVirginV2 KernelDeadlineInternalOwnerPhaseV2 = iota
	KernelDeadlineInternalOwnerCreatingV2
	KernelDeadlineInternalOwnerOpenV2
	KernelDeadlineInternalOwnerQuiescingV2
	KernelDeadlineInternalOwnerClosedV2
	KernelDeadlineInternalOwnerRetiredV2
)

const kernelDeadlineInternalOwnerPreimageV2 = `KernelDeadlineInternalOwnerSuccessorV2|private_` +
	`kind=DEADLINE_FD_INTERNAL1|one_native_row192_align64|unselected_no_hookup
KernelDeadlinePrivateTokenV2|444c4e3200000000|low32_zero|never_public_Kernel_handle|token_alone_` +
	`no_authority
KernelDeadlinePrivateControlV2|virgin0|generation32_fixed1_phase8_reserved24zero|CREATING1_OPEN2_` +
	`QUIESCING3_CLOSED4_RETIRED5
KernelDeadlinePrivateInstanceV2|full64_native_counter_zero_to_one|same_constructor_control_` +
	`binding|no_truncation_reissue_wrap
KernelDeadlinePrivateRowV2|control0_token8_kind16_zero20_instance24_capture32_Global40_` +
	`lifecycle48_rootGen56_RuntimeArena64_RuntimeGen72_PIDTID80_issuer88_activation96_context104_` +
	`row64ptr112_sequence120_controlcap128_controlreg136_timercap144_timerreg152_digest160
KernelDeadlinePrivateOriginV2|actual_saved_E8_offsets0_48_96|retained_frame_RSP104|live_class3_` +
	`getter_frame184|actual_main_PID_TID_FS_r15_COLD_Runtime_reactor_issuer
KernelDeadlinePrivateAdmissionsV2|control_source6_site1_sequence1_EVENTFD8_access3_flag1|timer_` +
	`source2_site2_sequence2_TIMERFD6_access1_flag2|real_native_results_only
KernelDeadlinePrivateIdentityV2|112_little_endian|source0_site4_capGen8_class12_token16_access24_` +
	`sysflags28_sequence32_instance40_contract48_params80|no_rawFD_or_caller_bytes
KernelDeadlinePrivateControlParamsV2|eventfd2_init0_flags00080800_internal1_READ40000019_public_` +
	`descriptor0
KernelDeadlinePrivateTimerParamsV2|timerfd_create_CLOCK_MONOTONIC1_flags00080800_internal2_` +
	`READ40000019_public_descriptor0
KernelDeadlinePrivatePublicationV2|real_type_flags_registration_SHA_before_OPEN|claiming_source_` +
	`verification_allowed|owned_source_required_parent_finalize|RW_not_sealed
KernelDeadlinePrivateLifetimeV2|close_admission_disarm_DEL_one_close|release_exit_CHILD_CLEARTID_` +
	`futex_acquire_join|no_reader_before_completed_getter|uncertainty_BUSY_owned
KernelDeadlinePrivateLimitsV2|two_Deadline_FDs_only|public_V1_unchanged|no_six_mapping_precommit_` +
	`borrow|no_terminal_receipt_or_Memory_reclaim_authority|no_credit_role_field_syscall_expansion
`

const kernelDeadlineControlParameterPreimageV2 = "KernelDeadlinePrivateControlParamsV2|" +
	"eventfd2_init0_flags00080800_internal1_READ40000019_public_descriptor0\n"
const kernelDeadlineTimerParameterPreimageV2 = "KernelDeadlinePrivateTimerParamsV2|" +
	"timerfd_create_CLOCK_MONOTONIC1_flags00080800_internal2_READ40000019_public_descriptor0\n"

func KernelDeadlineInternalOwnerContractPreimageV2() string {
	return kernelDeadlineInternalOwnerPreimageV2
}
func KernelDeadlineInternalOwnerContractDigestV2() [32]byte {
	return sha256.Sum256([]byte(kernelDeadlineInternalOwnerPreimageV2))
}
func KernelDeadlineControlParameterDigestV2() [32]byte {
	return sha256.Sum256([]byte(kernelDeadlineControlParameterPreimageV2))
}
func KernelDeadlineTimerParameterDigestV2() [32]byte {
	return sha256.Sum256([]byte(kernelDeadlineTimerParameterPreimageV2))
}

func IsKernelDeadlineInternalOwnerTokenV2(value KernelDeadlineInternalOwnerTokenV2) bool {
	return value == KernelDeadlineInternalOwnerTokenValueV2
}

// The full64 instance is separate from the fixed control generation. There is
// no width conversion, arithmetic reuse, or counter supplied by a caller.
func KernelDeadlineInternalOwnerControlV2(phase KernelDeadlineInternalOwnerPhaseV2) (uint64, bool) {
	if phase > KernelDeadlineInternalOwnerRetiredV2 {
		return 0, false
	}
	if phase == KernelDeadlineInternalOwnerVirginV2 {
		return 0, true
	}
	return uint64(KernelDeadlineInternalOwnerControlGenerationV2)<<32 | uint64(phase), true
}

// KernelDeadlinePrivateFDIdentityTemplateV2 supplies only frozen constructor
// bytes. Native Code must read and check the real capability generation, issued
// instance and immutable per-admission sequence before hashing actual input.
// Hashing this template on a host cannot create or install FD authority.
func KernelDeadlinePrivateFDIdentityTemplateV2(timer bool) [112]byte {
	var raw [112]byte
	source, site, class, access, sequence := uint32(
		FdAdmissionKernelEventfdV1,
	), uint32(
		1,
	), uint32(
		FdCapabilityClassEventfdV1,
	), uint32(
		FdCapabilityAccessReadWriteV1,
	), uint64(
		1,
	)
	params := KernelDeadlineControlParameterDigestV2()
	if timer {
		source = uint32(FdAdmissionKernelTimerfdV1)
		site = 2
		class = uint32(FdCapabilityClassTimerfdV1)
		access = uint32(FdCapabilityAccessReadV1)
		sequence = 2
		params = KernelDeadlineTimerParameterDigestV2()
	}
	binary.LittleEndian.PutUint32(raw[0:4], source)
	binary.LittleEndian.PutUint32(raw[4:8], site)
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], class)
	binary.LittleEndian.PutUint64(raw[16:24], uint64(KernelDeadlineInternalOwnerTokenValueV2))
	binary.LittleEndian.PutUint32(raw[24:28], access)
	binary.LittleEndian.PutUint32(raw[28:32], 0x80800)
	binary.LittleEndian.PutUint64(raw[32:40], sequence)
	binary.LittleEndian.PutUint64(raw[40:48], KernelDeadlineInternalOwnerInstanceV2)
	digest := KernelDeadlineInternalOwnerContractDigestV2()
	copy(raw[48:80], digest[:])
	copy(raw[80:112], params[:])
	return raw
}

// ValidateKernelDeadlineInternalOwnerSnapshotV2 checks serialized geometry and
// complete scalar values only. It neither issues nor verifies a native origin.
func ValidateKernelDeadlineInternalOwnerSnapshotV2(
	raw []byte,
	phase KernelDeadlineInternalOwnerPhaseV2,
) error {
	if len(raw) != KernelDeadlineInternalOwnerBytesV2 {
		return fmt.Errorf("private Deadline owner: extent differs")
	}
	word := func(off int) uint64 { return binary.LittleEndian.Uint64(raw[off : off+8]) }
	control, ok := KernelDeadlineInternalOwnerControlV2(phase)
	if !ok || phase < KernelDeadlineInternalOwnerOpenV2 || word(0) != control ||
		!IsKernelDeadlineInternalOwnerTokenV2(KernelDeadlineInternalOwnerTokenV2(word(8))) ||
		binary.LittleEndian.Uint32(raw[16:20]) != KernelDeadlineInternalOwnerKindV2 || word(16) != 1 ||
		word(24) != KernelDeadlineInternalOwnerInstanceV2 {
		return fmt.Errorf("private Deadline owner: type, full instance or control differs")
	}
	for _, off := range []int{32, 40, 64, 88, 112} {
		if word(off) == 0 || word(off)&63 != 0 {
			return fmt.Errorf("private Deadline owner: native source address differs")
		}
	}
	if word(64)&4095 != 0 || word(48)&0xffff != 3 || word(48)>>16 == 0 || word(56) == 0 ||
		word(72) == 0 ||
		word(96) == 0 ||
		word(104) == 0 {
		return fmt.Errorf("private Deadline owner: full native generation differs")
	}
	pid, tid := uint32(word(80)), uint32(word(80)>>32)
	if pid == 0 || tid != pid || word(120) > 2 {
		return fmt.Errorf("private Deadline owner: native identity or sequence differs")
	}
	digest := KernelDeadlineInternalOwnerContractDigestV2()
	for i, value := range digest {
		if raw[160+i] != value {
			return fmt.Errorf("private Deadline owner: private contract differs")
		}
	}
	if phase == KernelDeadlineInternalOwnerRetiredV2 {
		if word(120) != 2 || word(128) != 0 || word(136) != 0 || word(144) != 0 || word(152) != 0 {
			return fmt.Errorf("private Deadline owner: completed handles or sequence differ")
		}
	}
	return nil
}
