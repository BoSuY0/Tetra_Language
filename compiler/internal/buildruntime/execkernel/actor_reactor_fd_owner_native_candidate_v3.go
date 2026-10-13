package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This private candidate is not part of the selected Kernel provider. Its
// source names are fixed same-image edges, not public input or release rights.
const (
	ActorReactorFDOwnerStartSymbolV3        = "__tetra_actor_reactor_fd_owner_start_candidate_v3"
	ActorReactorFDOwnerBindChildrenSymbolV3 = "__tetra_actor_reactor_fd_owner_bind_children_" +
		"candidate_v3"
	ActorReactorFDOwnerDrainSymbolV3        = "__tetra_actor_reactor_fd_owner_drain_candidate_v3"
	ActorReactorFDOwnerJoinSymbolV3         = "__tetra_actor_reactor_fd_owner_join_candidate_v3"
	ActorReactorFDOwnerSourceSymbolV3       = "__tetra_actor_reactor_fd_owner_source_candidate_v3"
	ActorReactorFDOwnerSourceGetSymbolV3    = "__tetra_actor_reactor_fd_owner_source_get_candidate_v3"
	ActorReactorGenerationIssueSymbolV3     = "__tetra_actor_reactor_generation_issue_candidate_v3"
	ActorReactorGenerationSourceGetSymbolV3 = "__tetra_actor_reactor_generation_source_get_" +
		"candidate_v3"
	ActorReactorCloneSourceSymbolV3          = "__tetra_actor_reactor_clone_source_candidate_v3"
	ActorReactorFDCapabilityTableGetSymbolV3 = "__tetra_actor_reactor_fd_capability_table_get_" +
		"candidate_v3"
	ActorReactorFDRegistrationTableGetSymbolV3 = "__tetra_actor_reactor_fd_registration_table_get_" +
		"candidate_v3"
	ActorReactorFDOwnedVerifySymbolV3       = "__tetra_actor_reactor_fd_owned_verify_candidate_v3"
	ActorReactorFDDrainSourceSymbolV3       = "__tetra_actor_reactor_fd_drain_source_candidate_v3"
	ActorReactorMappingReaderSourceSymbolV3 = "__tetra_actor_reactor_mapping_reader_source_" +
		"candidate_v3"
	ActorReactorStartupJoinedSourceSymbolV3 = "__tetra_actor_reactor_startup_joined_source_" +
		"candidate_v3"
	ActorReactorStartupDrainSymbolV3 = "__tetra_actor_reactor_fd_owner_startup_drain_candidate_v3"
	ActorReactorStartupJoinSymbolV3  = "__tetra_actor_reactor_fd_owner_startup_join_" +
		"candidate_v3"
	ActorReactorCloneSyscallSymbolV3         = "__tetra_actor_reactor_clone_syscall_candidate_v3"
	ActorReactorJoinFutexSyscallSymbolV3     = "__tetra_actor_reactor_join_futex_syscall_candidate_v3"
	ActorReactorEventFDCreateSyscallSymbolV3 = "__tetra_actor_reactor_eventfd2_syscall_candidate_v3"
	ActorReactorTimerFDCreateSyscallSymbolV3 = "__tetra_actor_reactor_timerfd_create_syscall_" +
		"candidate_v3"
	ActorReactorFDLogicalBytesV3  = 8423424
	ActorReactorFDPhysicalBytesV3 = 8425472
	ActorReactorFDZeroTailBytesV3 = 2048
)

const (
	actorReactorRetainedMainSourceV3 = "__tetra_actor_retained_main_source_candidate_v2"
	actorReactorMainWitnessSourceV3  = "__rtm_actor_lifecycle_enter_witness_v3"
	actorReactorFDSourceBytesV3      = 128
	actorReactorGenerationOffsetV3   = 128
	actorReactorGenerationBytesV3    = 64
	actorReactorCloneOffsetV3        = 192
	actorReactorCloneBytesV3         = 512
	actorReactorChildCopiesOffsetV3  = 1024
	actorReactorFDDataBytesV3        = 2112
	actorReactorCapabilityBytesV3    = runtimeabi.FdCapabilityCapacityV1 *
		runtimeabi.FdCapabilityRecordBytesV1
	actorReactorRegistrationOffsetV3 = actorReactorCapabilityBytesV3
	actorReactorRegistrationBytesV3  = runtimeabi.ReactorRegistrationCapacityV1 *
		runtimeabi.ReactorRegistrationBytesV1
	actorReactorAdmissionOffsetV3 = actorReactorRegistrationOffsetV3 +
		actorReactorRegistrationBytesV3
	actorReactorAdmissionBytesV3 = runtimeabi.FdAdmissionCapacityV1 *
		runtimeabi.FdAdmissionRecordBytesV1
	actorReactorImportOffsetV3 = actorReactorAdmissionOffsetV3 + actorReactorAdmissionBytesV3
	actorReactorImportBytesV3  = runtimeabi.FdImportAuthorityCapacityV1 *
		runtimeabi.FdImportAuthorityBytesV1
	actorReactorFDBSSBytesV3          = actorReactorImportOffsetV3 + actorReactorImportBytesV3
	actorReactorActivationSeedV3      = uint64(0x0000010000000000)
	actorReactorContextSeedV3         = uint64(0x0000020000000000)
	actorReactorInternalReadMaskV3    = uint32(0x40000019)
	actorReactorDrainOffsetV3         = 896
	actorReactorReaderOffsetV3        = 1984
	actorReactorStartupJoinedOffsetV3 = 2048
	actorReactorCreationSequenceV3    = 704
	actorReactorTablesPhaseV3         = 712
	actorReactorMissingFDStatusV3     = 720
	actorReactorEpollEventV3          = 744
	actorReactorSignalMaskV3          = 768
	actorReactorPriorSignalMaskV3     = 776
	actorReactorSignalResultV3        = 784
	actorReactorStackResultReleaseV3  = 736
	actorReactorSignalMaskAppliedV3   = 792
	actorReactorDrainRequestV3        = 800
	actorReactorChildWakeScratchV3    = 824
	actorReactorTimerScratchV3        = 856
	actorReactorFDFlagsProofV3        = 1792
	actorReactorControlRawResultV3    = 1872
	actorReactorTimerRawResultV3      = 1880
	actorReactorControlSequenceV3     = 1888
	actorReactorTimerSequenceV3       = 1896
	actorReactorEpollRawResultV3      = 1904
	actorReactorControlAddResultV3    = 1912
	actorReactorTimerAddResultV3      = 1920
	actorReactorOwnerSourceV3         = "__tetra_kernel_deadline_internal_owner_source_candidate_v2"
	actorReactorOwnerCreateV3         = "__tetra_kernel_deadline_internal_owner_create_candidate_v2"
	actorReactorOwnerControlAdmitV3   = "__tetra_kernel_deadline_internal_owner_control_admit_" +
		"candidate_v2"
	actorReactorOwnerTimerAdmitV3   = "__tetra_kernel_deadline_internal_owner_timer_admit_candidate_v2"
	actorReactorOwnerVerifyV3       = "__tetra_kernel_deadline_internal_owner_verify_candidate_v2"
	actorReactorOwnerQuiesceV3      = "__tetra_kernel_deadline_internal_owner_quiesce_candidate_v2"
	actorReactorOwnerRetireV3       = "__tetra_kernel_deadline_internal_owner_retire_candidate_v2"
	actorReactorPrivateOwnerTokenV3 = uint64(0x444c4e3200000000)
	actorReactorStackCreateV3       = "__memrt_kernel_normal_stack_create_clone_owner_candidate_v2"
	actorReactorStackArmV3          = "__memrt_kernel_normal_stack_arm_clone_owner_candidate_v2"
	actorReactorStackResultV3       = "__memrt_kernel_normal_stack_result_clone_owner_candidate_v2"
	actorReactorStackAbortV3        = "__memrt_kernel_normal_stack_abort_clone_owner_candidate_v2"
	actorReactorStackReclaimV3      = "__memrt_kernel_normal_stack_reclaim_clone_owner_candidate_v2"
	actorReactorStackBindV3         = "__memrt_kernel_normal_stack_bind_children_clone_owner_" +
		"candidate_v2"
	actorReactorStackOutputV3 = "__memrt_kernel_normal_stack_output_clone_owner_candidate_v2"
)

// This closed selector changes constructor-authored source, not linked bytes.
// It is private and has no emitted runtime switch or caller target input.
type actorReactorNativeVariantV3 uint8

const (
	actorReactorNativeCompleteV3 actorReactorNativeVariantV3 = iota
	actorReactorNativeProcessImageV4
	actorReactorStackProcessImageReclaimV4 = "__memrt_kernel_normal_stack_reclaim_clone_owner_" +
		"process_image_candidate_v3"
	actorReactorProcessImageModuleV4 = "__tetra_actor_reactor_fd_owner_process_image_" +
		"native_candidate_v4"
	actorReactorProcessImageCompilerVersionV4 = "tetra-actor-reactor-fd-owner-process-image-native-" +
		"candidate-v4"
)

// The clone source is a private native observation record. Each field is
// written at its actual syscall, first-child, or retained-main boundary.
const (
	actorReactorCloneControlV3  = actorReactorCloneOffsetV3 + 0
	actorReactorCloneResultV3   = actorReactorCloneOffsetV3 + 8
	actorReactorParentTIDV3     = actorReactorCloneOffsetV3 + 16
	actorReactorChildTIDV3      = actorReactorCloneOffsetV3 + 20
	actorReactorBoundTIDV3      = actorReactorCloneOffsetV3 + 24
	actorReactorProofTIDV3      = actorReactorCloneOffsetV3 + 28
	actorReactorEntryRSPV3      = actorReactorCloneOffsetV3 + 32
	actorReactorEntrySSPV3      = actorReactorCloneOffsetV3 + 40
	actorReactorChildProofV3    = actorReactorCloneOffsetV3 + 48
	actorReactorChildExitV3     = actorReactorCloneOffsetV3 + 56
	actorReactorCloneArgsV3     = actorReactorCloneOffsetV3 + 64
	actorReactorThreadStartV3   = actorReactorCloneOffsetV3 + 160
	actorReactorStatusScratchV3 = actorReactorCloneOffsetV3 + 224
	actorReactorFSScratchV3     = actorReactorCloneOffsetV3 + 232
	actorReactorDisableResultV3 = actorReactorCloneOffsetV3 + 240
	actorReactorWRSSResultV3    = actorReactorCloneOffsetV3 + 248
	actorReactorJoinRecordV3    = actorReactorCloneOffsetV3 + 256
	actorReactorLeaseCopyV3     = actorReactorCloneOffsetV3 + 384
)

// Sites identify constructor-owned instructions. They are not an authority
// token. The final adapter must bind the exact current Code and its placement.
type ActorReactorFDOwnerNativeSitesV3 struct {
	StartContinuationImmediateAt                int
	BindChildrenContinuationImmediateAt         int
	StartupJoinContinuationImmediateAt          int
	StartupDrainContinuationImmediateAt         int
	MainGlobalTargetImmediateAt                 []int
	MainGlobalLEADisplacementAt                 []int
	MainWitnessTargetImmediateAt                []int
	MainWitnessLEADisplacementAt                []int
	MainFrameAddressDisplacementAt              []int
	MainFrameDeltas                             []int32
	MainFSGetSyscallAt                          []int
	MainWitnessSnapshotLoads                    []ActorReactorNativeWitnessLoadSiteV3
	OwnedBSSLEADisplacementAt                   []int
	MemoryTargetImmediateAt                     []int
	MemoryCalls                                 []ActorReactorNativeCallSiteV3
	OwnerTargetImmediateAt                      []int
	OwnerCalls                                  []ActorReactorNativeCallSiteV3
	OwnerCreateCallAt                           int
	OwnerControlAdmitCallAt                     int
	OwnerTimerAdmitCallAt                       int
	OwnerVerifyCallAt                           int
	OwnerQuiesceCallAt                          int
	OwnerRetireCallAt                           int
	ActivationPublicationImmediateAt            int
	ContextPublicationImmediateAt               int
	BindCaptureStateImmediateAt                 int
	GenerationIssueCallAt                       int
	CreateCallAt                                int
	ArmCallAt                                   int
	ResultCallAt                                int
	AbortCallAt                                 int
	BindChildrenCallAt                          int
	ReclaimCallAt                               int
	CloneSyscallAt                              int
	FirstChildAt                                int
	FirstChildProofEndAt                        int
	JoinFutexSyscallAt                          int
	EventFDCreateSyscallAt                      int
	TimerFDCreateSyscallAt                      int
	ControlEpollAddSyscallAt                    int
	TimerEpollAddSyscallAt                      int
	ControlEpollDelSyscallAt                    int
	TimerEpollDelSyscallAt                      int
	ControlCapabilityOpenPublicationImmediateAt int
	ControlCapabilityOpenPublicationCASAt       int
	TimerCapabilityOpenPublicationImmediateAt   int
	TimerCapabilityOpenPublicationCASAt         int
	ColdIdleCodeAt                              int
	ColdParkRequestReloadCodeAt                 int
	ColdParkDrainCompareImmediateAt             int
	ColdParkDrainRedispatchJumpAt               int
	WorkerShadowCloseExpectedImmediateAt        int
	WorkerShadowClosePublicationImmediateAt     int
	WorkerShadowCloseCASAt                      int
	EpollCreateSyscallAt                        int
	TimerDisarmSyscallAt                        int
	OwnedSHA256CodeAt                           int
	OwnedSHA256CodeEndAt                        int
}

type ActorReactorNativeCallSiteV3 struct {
	TargetSymbol              string
	ReturnSymbol              string
	ExpectedTargetImmediateAt int
	CallDisplacementAt        int
}

type ActorReactorNativeWitnessLoadSiteV3 struct {
	CodeAt      int
	FieldOffset int32
	Word64      bool
}

type actorReactorNativeCodeV3 struct {
	e        *x64.Emitter
	object   *tobj.Object
	variant  actorReactorNativeVariantV3
	sites    ActorReactorFDOwnerNativeSitesV3
	labels   map[string]int
	branches map[string][]int
}

func (c *actorReactorNativeCodeV3) mark(name string) { c.labels[name] = len(c.e.Buf) }
func (c *actorReactorNativeCodeV3) branch(name string, at int) {
	c.branches[name] = append(c.branches[name], at)
}
func (c *actorReactorNativeCodeV3) jump(name string)      { c.branch(name, c.e.JmpRel32()) }
func (c *actorReactorNativeCodeV3) different(name string) { c.branch(name, c.e.JnzRel32()) }
func (c *actorReactorNativeCodeV3) zero(name string)      { c.branch(name, c.e.JzRel32()) }
func (c *actorReactorNativeCodeV3) disp(value int32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(value))
	c.e.Emit(raw[:]...)
}

func (c *actorReactorNativeCodeV3) lea(
	prefix []byte,
	kind tobj.RelocKind,
	name string,
	offset uint32,
) {
	c.e.Emit(prefix...)
	c.e.Emit(0, 0, 0, 0)
	c.object.Relocs = append(c.object.Relocs, tobj.Reloc{Kind: kind,
		At: uint32(len(c.e.Buf) - 4), Name: name, Addend: offset})
}
func (c *actorReactorNativeCodeV3) own() {
	c.lea([]byte{0x48, 0x8d, 0x1d}, tobj.RelocDataDisp32, "", 0)
}
func (c *actorReactorNativeCodeV3) capture() {
	c.lea([]byte{0x4c, 0x8d, 0x25}, tobj.RelocDataDisp32, actorReactorRetainedMainSourceV3, 0)
}
func (c *actorReactorNativeCodeV3) ownWord(offset int32) {
	c.e.Emit(0x48, 0x89, 0xdf) // mov rdi,rbx
	c.e.MovRaxFromRdiDisp(offset)
}
func (c *actorReactorNativeCodeV3) captureWord(offset int32) {
	c.e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	c.e.MovRaxFromRdiDisp(offset)
}
func (c *actorReactorNativeCodeV3) store(offset int32) {
	c.e.Emit(0x48, 0x89, 0x83) // mov [rbx+disp32],rax
	c.disp(offset)
}
func (c *actorReactorNativeCodeV3) constant(offset int32, value uint64) {
	c.e.MovRaxImm64(value)
	c.store(offset)
}
func (c *actorReactorNativeCodeV3) expect(value uint64, bad string) {
	c.e.MovRdxImm64(value)
	c.e.CmpRaxRdx()
	c.different(bad)
}
func (c *actorReactorNativeCodeV3) nonzero(bad string) { c.e.TestRaxRax(); c.zero(bad) }
func (c *actorReactorNativeCodeV3) publish(offset int32, from, to uint64) {
	c.cas(3, offset, from, to, "fatal")
}

func (c *actorReactorNativeCodeV3) cas(
	base int,
	offset int32,
	from, to uint64,
	bad string,
) (int, int, int) {
	expectedAt := len(c.e.Buf) + 2
	c.e.MovRaxImm64(from)
	publicationAt := len(c.e.Buf) + 2
	c.e.Emit(0x48, 0xb9)
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], to)
	c.e.Emit(raw[:]...)
	rex := byte(0x48)
	if base >= 8 {
		rex |= 1
	}
	casAt := len(c.e.Buf)
	c.e.Emit(0xf0, rex, 0x0f, 0xb1, 0x88|byte(base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.disp(offset)
	c.different(bad)
	return expectedAt, publicationAt, casAt
}
func (c *actorReactorNativeCodeV3) constantAt(base int, offset int32, value uint64) {
	c.e.MovRaxImm64(value)
	c.put(0, base, offset)
}
func (c *actorReactorNativeCodeV3) call(name string) int {
	at := c.e.CallRel32()
	c.object.Relocs = append(c.object.Relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: name,
	})
	return at
}
func (c *actorReactorNativeCodeV3) codeSymbol(name string) {
	c.object.Symbols = append(c.object.Symbols, tobj.Symbol{Name: name,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(c.e.Buf))})
}
func (c *actorReactorNativeCodeV3) localCall(name string) int {
	at := c.e.CallRel32()
	c.branch(name, at)
	return at
}
func (c *actorReactorNativeCodeV3) load(reg, base int, offset int32) {
	c.memory(0x8b, true, reg, base, offset)
}
func (c *actorReactorNativeCodeV3) load32(reg, base int, offset int32) {
	c.memory(0x8b, false, reg, base, offset)
}
func (c *actorReactorNativeCodeV3) put(reg, base int, offset int32) {
	c.memory(0x89, true, reg, base, offset)
}
func (c *actorReactorNativeCodeV3) put32(reg, base int, offset int32) {
	c.memory(0x89, false, reg, base, offset)
}
func (c *actorReactorNativeCodeV3) memory(op byte, word bool, reg, base int, offset int32) {
	rex := byte(0x40)
	if word {
		rex |= 8
	}
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	if rex != 0x40 {
		c.e.Emit(rex)
	}
	c.e.Emit(op, 0x80|byte(reg&7)<<3|byte(base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.disp(offset)
}
func (c *actorReactorNativeCodeV3) address(reg, base int, offset int32) {
	c.memory(0x8d, true, reg, base, offset)
}
func (c *actorReactorNativeCodeV3) equal(left, right int, bad string) {
	rex := byte(0x48)
	if right >= 8 {
		rex |= 4
	}
	if left >= 8 {
		rex |= 1
	}
	c.e.Emit(rex, 0x39, 0xc0|byte(right&7)<<3|byte(left&7))
	c.different(bad)
}

func (c *actorReactorNativeCodeV3) sameWords(
	first int,
	firstOffset int32,
	second int,
	secondOffset int32,
	bad string,
) {
	c.load(0, first, firstOffset)
	c.load(2, second, secondOffset)
	c.equal(0, 2, bad)
}
func (c *actorReactorNativeCodeV3) witnessLoad(offset int32, word64 bool) {
	at := len(c.e.Buf)
	if word64 {
		c.load(0, 6, offset)
	} else {
		c.load32(0, 6, offset)
	}
	c.sites.MainWitnessSnapshotLoads = append(c.sites.MainWitnessSnapshotLoads,
		ActorReactorNativeWitnessLoadSiteV3{CodeAt: at, FieldOffset: offset, Word64: word64})
}

func (c *actorReactorNativeCodeV3) witnessSame(
	offset int32,
	second int,
	secondOffset int32,
	bad string,
) {
	c.witnessLoad(offset, true)
	c.load(2, second, secondOffset)
	c.equal(0, 2, bad)
}
func (c *actorReactorNativeCodeV3) loadFS(reg int, offset uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	c.e.Emit(0x64, rex, 0x8b, 0x04|byte(reg&7)<<3, 0x25)
	c.disp(int32(offset))
}
func (c *actorReactorNativeCodeV3) mainDataOrigin(name string, reg int, bad string) (int, int) {
	c.e.MovRdxImm64(0)
	expected := len(c.e.Buf) - 8
	c.e.Emit(0x48, 0x85, 0xd2)
	c.zero(bad)
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	c.lea([]byte{rex, 0x8d, 0x05 | byte(reg&7)<<3}, tobj.RelocDataDisp32, name, 0)
	leaAt := len(c.e.Buf) - 4
	c.equal(reg, 2, bad)
	return expected, leaAt
}
func (c *actorReactorNativeCodeV3) copy(from, to int32, words uint32) {
	c.address(6, 3, from)
	c.address(7, 3, to)
	c.e.MovEcxImm32(words)
	c.e.Emit(0xf3, 0x48, 0xa5)
}
func (c *actorReactorNativeCodeV3) rawSyscall(name string, number uint32) int {
	c.e.MovEaxImm32(number)
	if name != "" {
		c.codeSymbol(name)
	}
	at := len(c.e.Buf)
	c.e.Syscall()
	return at
}
func (c *actorReactorNativeCodeV3) zeroWords(base int, offset int32, words uint32, bad string) {
	c.address(7, base, offset)
	c.e.XorEaxEax()
	c.e.MovEcxImm32(words)
	c.e.Emit(0xf3, 0x48, 0xaf)
	c.different(bad)
}
func (c *actorReactorNativeCodeV3) belowEqual(name string) {
	c.e.Emit(0x0f, 0x86, 0, 0, 0, 0)
	c.branch(name, len(c.e.Buf)-4)
}
func (c *actorReactorNativeCodeV3) tableBases() {
	c.lea([]byte{0x4c, 0x8d, 0x2d}, tobj.RelocBSSDisp32, "", 0)
	c.sites.OwnedBSSLEADisplacementAt = append(c.sites.OwnedBSSLEADisplacementAt, len(c.e.Buf)-4)
	c.address(14, 13, actorReactorRegistrationOffsetV3)
}

// The same-image LEA and checked extent cannot issue image authority. The
// closed entry/linker adapter separately authenticates this exact allocation,
// all Code, nonalias, and the source-bound static process accounting row.
func (c *actorReactorNativeCodeV3) requireOwnedImage(bad string) {
	c.tableBases()
	c.e.Emit(0x4c, 0x89, 0xe8)
	c.nonzero(bad)
	c.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.different(bad)
	c.address(0, 13, ActorReactorFDPhysicalBytesV3)
	c.e.Emit(0x4c, 0x39, 0xe8)
	c.belowEqual(bad)
	c.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.different(bad)
}

// Bind each actual noarg Memory E8 to the replayed lower constructor. The
// zero target cannot be supplied through a parameter or a relocation alone.
func (c *actorReactorNativeCodeV3) memoryCall(name, returnName, bad string) int {
	return c.boundCall(name, returnName, bad, false)
}
func (c *actorReactorNativeCodeV3) ownerCall(name, returnName, bad string) int {
	return c.boundCall(name, returnName, bad, true)
}
func (c *actorReactorNativeCodeV3) boundCall(name, returnName, bad string, owner bool) int {
	c.e.MovRdxImm64(0)
	expected := len(c.e.Buf) - 8
	if owner {
		c.sites.OwnerTargetImmediateAt = append(c.sites.OwnerTargetImmediateAt, expected)
	} else {
		c.sites.MemoryTargetImmediateAt = append(c.sites.MemoryTargetImmediateAt, expected)
	}
	c.e.Emit(0x48, 0x85, 0xd2)
	c.zero(bad)
	c.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	leaAt := len(c.e.Buf) - 4
	c.e.Emit(0x49, 0x63, 0x42, 0xfc, 0x4c, 0x01, 0xd0)
	c.e.CmpRaxRdx()
	c.different(bad)
	at := c.call(name)
	c.codeSymbol(returnName)
	edge := ActorReactorNativeCallSiteV3{TargetSymbol: name, ReturnSymbol: returnName,
		ExpectedTargetImmediateAt: expected, CallDisplacementAt: at}
	if owner {
		c.sites.OwnerCalls = append(c.sites.OwnerCalls, edge)
	} else {
		c.sites.MemoryCalls = append(c.sites.MemoryCalls, edge)
	}
	if err := x64.PatchRel32(c.e.Buf, leaAt, at+4); err != nil {
		panic(err)
	}
	return at
}
func (c *actorReactorNativeCodeV3) function(name string, returns int) {
	c.object.Symbols = append(c.object.Symbols, tobj.Symbol{Name: name,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(c.e.Buf)),
		HasSignature: true, ParamSlots: 0, ReturnSlots: returns})
}
func (c *actorReactorNativeCodeV3) begin() {
	// Entry is 8 mod16. Five pushes align every nested SysV call.
	c.e.PushRbp()
	c.e.PushRbx()
	c.e.PushR12()
	c.e.PushR13()
	c.e.PushR14()
	c.e.Emit(0xfc)
	c.own()
	c.capture()
}
func (c *actorReactorNativeCodeV3) end() {
	c.e.PopR14()
	c.e.PopR13()
	c.e.PopR12()
	c.e.PopRbx()
	c.e.PopRbp()
	c.e.Ret()
}

// Only the actual guarded coordinator CALL chain reaches this body. Frame
// deltas belong to the replayed five-push callers; a changed caller invalidates
// them. The named Data gates precede Global or witness pointer use. Witness
// snapshots prove identity, not current protected class3 authority. The real
// owner.create184 rechecks that authority before charged stack/clone admission.
func (c *actorReactorNativeCodeV3) requireCaptured(bad string, bound bool, frameDelta int32) int {
	c.captureWord(0)
	phaseImmediateAt := len(c.e.Buf) + 2
	if bound {
		c.expect(4, bad)
	} else {
		c.expect(2, bad)
	}
	c.address(8, 4, frameDelta)
	c.sites.MainFrameAddressDisplacementAt = append(
		c.sites.MainFrameAddressDisplacementAt,
		len(c.e.Buf)-4,
	)
	c.sites.MainFrameDeltas = append(c.sites.MainFrameDeltas, frameDelta)
	c.e.Emit(0x4c, 0x89, 0xc0, 0x48, 0xa9, 63, 0, 0, 0)
	c.different(bad)
	c.captureWord(8)
	c.equal(0, 8, bad)
	c.address(0, 8, 1152)
	c.e.Emit(0x4c, 0x39, 0xc0)
	c.belowEqual(bad)
	globalAt, globalLEA := c.mainDataOrigin(executionKernelRuntimeGlobalSymbolV1, 10, bad)
	c.sites.MainGlobalTargetImmediateAt = append(c.sites.MainGlobalTargetImmediateAt, globalAt)
	c.sites.MainGlobalLEADisplacementAt = append(c.sites.MainGlobalLEADisplacementAt, globalLEA)
	c.captureWord(16)
	c.equal(0, 10, bad)
	c.load(0, 8, 568)
	c.equal(0, 10, bad)
	c.load(0, 8, 144)
	c.equal(0, 10, bad)
	c.load(0, 10, 0)
	c.expect(0, bad) // exact full Kernel COLD word
	c.address(0, 10, runtimeabi.KernelRuntimeGlobalBytesV1)
	c.e.Emit(0x4c, 0x39, 0xd0)
	c.belowEqual(bad)
	c.address(9, 10, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	c.address(14, 10, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	c.load(0, 8, 128)
	c.equal(0, 9, bad)
	c.load(0, 8, 136)
	c.equal(0, 14, bad)
	c.captureWord(24)
	c.equal(0, 9, bad)
	c.captureWord(32)
	c.equal(0, 14, bad)
	c.equal(15, 14, bad) // real attached main WorkerLocal, never zeroed
	witnessAt, witnessLEA := c.mainDataOrigin(actorReactorMainWitnessSourceV3, 6, bad)
	c.sites.MainWitnessTargetImmediateAt = append(c.sites.MainWitnessTargetImmediateAt, witnessAt)
	c.sites.MainWitnessLEADisplacementAt = append(c.sites.MainWitnessLEADisplacementAt, witnessLEA)
	c.captureWord(40)
	c.equal(0, 6, bad)
	c.witnessLoad(0, true)
	c.expect(2, bad)
	for _, pair := range [][2]int32{{8, 48}, {16, 56}, {48, 80}, {56, 88}} {
		c.witnessSame(pair[0], 12, pair[1], bad)
	}
	c.captureWord(48)
	c.e.Emit(0x48, 0x89, 0xc2, 0x48, 0x81, 0xe2, 0xff, 0xff, 0, 0)
	c.e.MovRaxImm64(3)
	c.equal(0, 2, bad)
	c.captureWord(48)
	c.e.Emit(0x48, 0xc1, 0xe8, 16)
	c.nonzero(bad)
	c.captureWord(56)
	c.nonzero(bad)
	c.witnessLoad(40, true)
	c.equal(0, 8, bad)
	c.witnessSame(48, 8, 0, bad)
	c.witnessSame(56, 8, 8, bad)
	// Witness64 is the actual lifecycle-enter RX continuation. It is not
	// retained.frame24 (prior FS) and grants no current class3 admission.
	c.witnessLoad(24, false)
	c.load32(2, 12, 120)
	c.equal(0, 2, bad)
	c.witnessLoad(28, false)
	c.expect(2, bad)
	c.witnessLoad(32, true)
	c.nonzero(bad)
	c.load(2, 9, 32)
	c.equal(0, 2, bad) // actual issued KernelHandle snapshot
	c.zeroWords(6, 72, 7, bad)
	c.sameWords(12, 80, 8, 0, bad)
	c.sameWords(12, 88, 8, 8, bad)
	// Obtain FS through a real syscall. Restore the temporary stack before
	// every refusal branch. No TLS control at FS:56 is read or decoded.
	c.load(5, 8, 40)
	c.e.Emit(0x48, 0x85, 0xed)
	c.zero(bad)
	c.e.SubRspImm32(16)
	c.e.XorEaxEax()
	c.put(0, 4, 0)
	c.e.MovEdiImm32(0x1003)
	c.address(6, 4, 0)
	c.sites.MainFSGetSyscallAt = append(c.sites.MainFSGetSyscallAt, c.rawSyscall("", 158))
	c.e.MovRdxRax()
	c.load(6, 4, 0)
	c.e.AddRspImm32(16)
	c.e.MovRaxRdx()
	c.expect(0, bad)
	c.equal(6, 5, bad)
	c.loadFS(0, 0)
	c.equal(0, 5, bad)
	c.loadFS(0, 16)
	c.expect(1, bad)
	c.loadFS(0, 24)
	c.load(2, 8, 0)
	c.equal(0, 2, bad)
	c.loadFS(0, 32)
	c.equal(0, 14, bad)
	c.equal(0, 15, bad)
	for _, field := range []struct {
		base   int
		offset int32
		value  uint64
	}{
		{9, 0, uint64(192)<<32 | 1}, {9, 8, uint64(1)<<32 | uint64(runtimeabi.WorkerBindingReadyV1)},
		{9, 16, 0}, {9, 24, 1}, {9, 72, 1}, {9, 184, 0},
		{14, 24, 1}, {14, 76, uint64(192)<<32 | 1},
	} {
		c.load(0, field.base, field.offset)
		c.expect(field.value, bad)
	}
	c.load32(0, 14, 84)
	c.expect(0, bad)
	c.load(0, 9, 40)
	c.equal(0, 5, bad)
	c.load(0, 9, 56)
	c.equal(0, 14, bad)
	c.sameWords(9, 64, 8, 0, bad)
	c.sameWords(14, 88, 8, 0, bad)
	c.load(0, 14, 0)
	c.equal(0, 14, bad)
	c.load(0, 14, 8)
	c.equal(0, 10, bad)
	c.load(0, 14, 16)
	c.equal(0, 9, bad)
	c.loadFS(0, 8)
	c.nonzero(bad)
	c.load(2, 9, 48)
	c.equal(0, 2, bad)
	c.load(2, 14, 56)
	c.equal(0, 2, bad)
	c.loadFS(0, 368)
	c.nonzero(bad)
	c.load(2, 9, 176)
	c.equal(0, 2, bad)
	c.sameWords(14, 176, 10, 48, bad)
	c.sameWords(14, 184, 12, 112, bad)
	c.captureWord(96)
	c.nonzero(bad)
	c.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.different(bad)
	c.e.Emit(0x49, 0x89, 0xc5) // r13=entry-owned WorkerShadow map
	c.load(0, 8, 552)
	c.equal(0, 13, bad)
	c.load(0, 10, 48)
	c.equal(0, 13, bad)
	c.load(0, 10, 56)
	c.expect(runtimeabi.WorkerShadowMappingBytesV1, bad)
	c.load(0, 10, 64)
	c.nonzero(bad)
	c.load(0, 13, 56)
	c.expect(uint64(runtimeabi.WorkerShadowActiveNoTokenV1), bad)
	c.load(0, 13, 8)
	c.expect(1, bad) // physical-ID1, not a generation
	c.sameWords(13, 0, 12, 104, bad)
	c.sameWords(13, 48, 12, 112, bad)
	c.sameWords(13, 32, 8, 560, bad)
	c.captureWord(72)
	c.nonzero(bad)
	c.sameWords(12, 64, 8, 600, bad)
	// Real syscalls authenticate the retained process-main PID/TID.
	c.rawSyscall("", 39)
	c.e.MovRsiRax()
	c.load32(0, 12, 120)
	c.equal(0, 6, bad)
	c.load(0, 8, 48)
	c.equal(0, 6, bad)
	c.rawSyscall("", 186)
	c.e.MovRsiRax()
	c.load32(0, 12, 124)
	c.equal(0, 6, bad)
	c.load32(0, 12, 120)
	c.equal(0, 6, bad)
	c.load(0, 8, 48)
	c.equal(0, 6, bad)
	c.load32(0, 9, 8)
	c.expect(uint64(runtimeabi.WorkerBindingReadyV1), bad)
	return phaseImmediateAt
}

func (c *actorReactorNativeCodeV3) generation() {
	c.function(ActorReactorGenerationIssueSymbolV3, 1)
	c.mark("generation_issue_internal")
	// The only issuer edge is this constructor's actual guarded start CALL.
	// A caller-created capture tuple cannot invoke the standalone issuer.
	c.lea([]byte{0x48, 0x8d, 0x15}, tobj.RelocFuncAddrDisp32,
		"__tetra_actor_reactor_generation_issue_return_candidate_v3", 0)
	c.load(0, 4, 0)
	c.e.CmpRaxRdx()
	c.different("generation_pre_refused")
	c.e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.different("generation_pre_refused")
	c.load(1, 4, 0)
	c.e.Emit(0x48, 0x63, 0x41, 0xfc, 0x48, 0x01, 0xc8)
	c.lea([]byte{0x48, 0x8d, 0x15}, tobj.RelocFuncAddrDisp32, ActorReactorGenerationIssueSymbolV3, 0)
	c.e.CmpRaxRdx()
	c.different("generation_pre_refused")
	c.begin()
	c.requireCaptured("generation_refused", false, 144)
	c.ownWord(0)
	c.expect(0, "generation_refused")
	c.ownWord(actorReactorGenerationOffsetV3)
	c.expect(0, "generation_refused")
	c.ownWord(136)
	c.expect(actorReactorActivationSeedV3, "fatal")
	c.ownWord(144)
	c.expect(actorReactorContextSeedV3, "fatal")
	for offset := int32(152); offset < 192; offset += 8 {
		c.ownWord(offset)
		c.expect(0, "fatal")
	}
	c.e.XorEaxEax()
	c.e.MovEcxImm32(1)
	c.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b)
	c.disp(actorReactorGenerationOffsetV3)
	c.different("generation_refused")
	// Both counters are distinct source-owned full64 issuers. Neither is
	// a worker count, physical ID, Runtime handle, or truncated generation.
	c.sites.ActivationPublicationImmediateAt = len(c.e.Buf) + 2
	c.constant(136, actorReactorActivationSeedV3+1)
	c.sites.ContextPublicationImmediateAt = len(c.e.Buf) + 2
	c.constant(144, actorReactorContextSeedV3+1)
	c.captureWord(72)
	c.store(152)
	c.store(8)
	c.e.Emit(0x4c, 0x89, 0xe0)
	c.store(160)
	c.captureWord(96)
	c.e.AddRaxImm32(4096)
	c.store(168)
	c.store(32)
	c.captureWord(120)
	c.store(176)
	c.ownWord(136)
	c.store(16)
	c.ownWord(144)
	c.store(24)
	c.requireCaptured("fatal", false, 144)
	c.publish(0, 0, 1) // pending FD production, never exposed through getter
	c.publish(actorReactorGenerationOffsetV3, 1, 2)
	c.e.XorEaxEax()
	c.end()
	c.mark("generation_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
	c.end()
	c.mark("generation_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
	c.e.Ret()

	c.function(ActorReactorGenerationSourceGetSymbolV3, 1)
	c.e.PushRbx()
	c.own()
	c.ownWord(actorReactorGenerationOffsetV3)
	c.expect(2, "generation_get_refused")
	c.ownWord(136)
	c.expect(actorReactorActivationSeedV3+1, "fatal")
	c.ownWord(144)
	c.expect(actorReactorContextSeedV3+1, "fatal")
	c.ownWord(184)
	c.expect(0, "fatal")
	c.e.Emit(0x48, 0x8d, 0x83)
	c.disp(actorReactorGenerationOffsetV3)
	c.e.PopRbx()
	c.e.Ret()
	c.mark("generation_get_refused")
	c.e.XorEaxEax()
	c.e.PopRbx()
	c.e.Ret()
}

func (c *actorReactorNativeCodeV3) requireIssuer(bad string) {
	c.ownWord(128)
	c.expect(2, bad)
	c.ownWord(136)
	c.expect(actorReactorActivationSeedV3+1, bad)
	c.ownWord(144)
	c.expect(actorReactorContextSeedV3+1, bad)
	c.ownWord(152)
	c.e.MovRsiRax()
	c.captureWord(72)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
	c.ownWord(160)
	c.e.Emit(0x4c, 0x39, 0xe0)
	c.different(bad)
	c.captureWord(96)
	c.e.AddRaxImm32(4096)
	c.e.MovRsiRax()
	c.ownWord(168)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
	c.captureWord(120)
	c.e.MovRsiRax()
	c.ownWord(176)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
	c.ownWord(184)
	c.expect(0, bad)
}

func (c *actorReactorNativeCodeV3) restoreParentMask(prefix string) {
	c.ownWord(actorReactorSignalMaskAppliedV3)
	c.expect(1, prefix+"_mask_not_applied")
	c.e.MovEdiImm32(2)
	c.address(6, 3, actorReactorPriorSignalMaskV3)
	c.e.XorEdxEdx()
	c.e.Emit(0x41, 0xba, 8, 0, 0, 0)
	c.rawSyscall("", 14)
	c.expect(0, "fatal")
	c.publish(actorReactorSignalMaskAppliedV3, 1, 2)
	c.jump(prefix + "_mask_restored")
	c.mark(prefix + "_mask_not_applied")
	c.ownWord(actorReactorSignalMaskAppliedV3)
	c.expect(0, prefix+"_mask_already_restored")
	c.jump(prefix + "_mask_restored")
	c.mark(prefix + "_mask_already_restored")
	c.ownWord(actorReactorSignalMaskAppliedV3)
	c.expect(2, "fatal")
	c.mark(prefix + "_mask_restored")
}

func (c *actorReactorNativeCodeV3) start() {
	c.function(ActorReactorFDOwnerStartSymbolV3, 1)
	// This gate precedes every mutation or syscall. Its final caller must be
	// the actual immutable main coordinator, with the no-borrow closure proved.
	c.e.MovRdxImm64(0)
	c.sites.StartContinuationImmediateAt = len(c.e.Buf) - 8
	c.e.Emit(0x48, 0x85, 0xd2)
	c.zero("start_pre_refused")
	c.load(0, 4, 0)
	c.e.CmpRaxRdx()
	c.different("start_pre_refused")
	c.e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.different("start_pre_refused")
	c.load(1, 4, 0)
	c.e.Emit(0x48, 0x63, 0x41, 0xfc, 0x48, 0x01, 0xc8)
	c.lea([]byte{0x48, 0x8d, 0x15}, tobj.RelocFuncAddrDisp32, ActorReactorFDOwnerStartSymbolV3, 0)
	c.e.CmpRaxRdx()
	c.different("start_pre_refused")
	c.begin()
	c.requireCaptured("start_refused", false, 96)
	c.requireOwnedImage("start_refused")
	c.ownWord(128)
	c.expect(0, "start_issuer_recheck")
	c.sites.GenerationIssueCallAt = c.localCall("generation_issue_internal")
	c.codeSymbol("__tetra_actor_reactor_generation_issue_return_candidate_v3")
	c.e.TestRaxRax()
	c.different("start_refused")
	c.mark("start_issuer_recheck")
	c.requireIssuer("start_refused")
	c.ownWord(0)
	c.expect(1, "start_refused")
	c.zeroWords(3, actorReactorCloneOffsetV3, actorReactorCloneBytesV3/8, "start_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "start_refused")
	c.zeroWords(3, actorReactorStartupJoinedOffsetV3, 8, "start_refused")
	c.ownWord(168)
	c.e.MovRdiRax()
	c.zeroWords(7, 0, 8, "start_refused") // actual virgin row64
	// This exact E8 precedes every charged stack or possible-clone mutation.
	// The private issuer derives the actual retained frame through the real
	// 0/48/96 saved CALL chain, not the RW capture.frame observation alone.
	c.sites.OwnerCreateCallAt = c.ownerCall(actorReactorOwnerCreateV3,
		"__tetra_actor_reactor_deadline_owner_create_return_candidate_v3", "start_refused")
	c.e.TestRaxRax()
	c.different("start_refused")
	c.publish(actorReactorCloneControlV3, 0, 1) // PREPARED, not launch authority
	c.sites.CreateCallAt = c.memoryCall(actorReactorStackCreateV3,
		"__tetra_actor_reactor_stack_create_return_v3", "start_refused")
	c.e.TestRaxRax()
	c.different("start_refused")
	c.lea([]byte{0x48, 0x8d, 0x35}, tobj.RelocDataDisp32, actorReactorStackOutputV3, 0)
	c.address(7, 3, actorReactorLeaseCopyV3)
	c.e.MovEcxImm32(8)
	c.e.Emit(0xf3, 0x48, 0xa5)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{actorReactorLeaseCopyV3 + 8, 270336}, {actorReactorLeaseCopyV3 + 24, 262144},
		{actorReactorLeaseCopyV3 + 40, 64}, {actorReactorLeaseCopyV3 + 56, 0},
	} {
		c.ownWord(field.offset)
		c.expect(field.value, "start_abort")
	}
	c.ownWord(actorReactorLeaseCopyV3)
	c.nonzero("start_abort")
	c.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.different("start_abort")
	c.e.AddRaxImm32(4096)
	c.e.MovRsiRax()
	c.ownWord(actorReactorLeaseCopyV3 + 16)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("start_abort")
	c.ownWord(actorReactorLeaseCopyV3 + 32)
	c.nonzero("start_abort")
	c.ownWord(actorReactorLeaseCopyV3 + 48)
	c.nonzero("start_abort")
	// Exact class ThreadStart and all eleven clone_args fields come only from
	// this genuine charged lease and this own issuer/row. TLS stays zero.
	c.constant(actorReactorThreadStartV3, uint64(64)<<32|1)
	c.constant(actorReactorThreadStartV3+8, uint64(64)<<32|2)
	c.ownWord(136)
	c.store(actorReactorThreadStartV3 + 16)
	c.ownWord(168)
	c.store(actorReactorThreadStartV3 + 24)
	c.ownWord(144)
	c.store(actorReactorThreadStartV3 + 32)
	c.ownWord(actorReactorLeaseCopyV3 + 16)
	c.store(actorReactorThreadStartV3 + 48)
	c.constant(actorReactorThreadStartV3+56, 262144)
	c.constant(actorReactorCloneArgsV3, LinuxX64CloneFlagsV1)
	c.address(0, 3, actorReactorChildTIDV3)
	c.store(actorReactorCloneArgsV3 + 16)
	c.address(0, 3, actorReactorParentTIDV3)
	c.store(actorReactorCloneArgsV3 + 24)
	c.ownWord(actorReactorLeaseCopyV3 + 16)
	c.store(actorReactorCloneArgsV3 + 40)
	c.constant(actorReactorCloneArgsV3+48, 262144)
	c.ownWord(168)
	c.e.Emit(0x49, 0x89, 0xc6) // r14 real row64
	c.ownWord(136)
	c.put(0, 14, 0)
	c.e.XorEaxEax()
	c.e.MovEcxImm32(1)
	c.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x8e)
	c.disp(56)
	c.different("fatal")
	// Raw catchable asynchronous mask, with synchronous fatal signals and
	// SIGKILL/SIGSTOP excluded. No host signal runtime or environment input.
	mask := ^uint64(0)
	for _, signal := range []uint{4, 5, 7, 8, 9, 11, 19} {
		mask &^= uint64(1) << (signal - 1)
	}
	c.constant(actorReactorSignalMaskV3, mask)
	c.e.MovEdiImm32(0)
	c.address(6, 3, actorReactorSignalMaskV3)
	c.address(2, 3, actorReactorPriorSignalMaskV3)
	c.e.Emit(0x41, 0xba, 8, 0, 0, 0)
	c.rawSyscall("", 14)
	c.store(actorReactorSignalResultV3)
	c.expect(0, "start_abort")
	c.publish(actorReactorSignalMaskAppliedV3, 0, 1)
	c.sites.ArmCallAt = c.memoryCall(actorReactorStackArmV3,
		"__tetra_actor_reactor_stack_arm_return_v3", "start_abort")
	c.e.TestRaxRax()
	c.different("start_abort")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorCloneControlV3, 1, 2) // lower Memory already owns possible clone
	c.address(7, 3, actorReactorCloneArgsV3)
	c.e.MovEsiImm32(88)
	c.sites.CloneSyscallAt = c.rawSyscall(ActorReactorCloneSyscallSymbolV3, 435)
	c.e.TestRaxRax()
	c.zero("first_child")
	c.store(actorReactorCloneResultV3)
	c.branch("clone_negative", c.e.JlRel32())
	c.put32(0, 3, actorReactorBoundTIDV3)
	c.load32(2, 3, actorReactorParentTIDV3)
	c.e.CmpRaxRdx()
	c.different("fatal")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorCloneControlV3, 2, 3)
	c.jump("native_clone_result")
	c.mark("clone_negative")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorCloneControlV3, 2, 6)
	c.mark("native_clone_result")
	c.restoreParentMask("clone_result")
	c.sites.ResultCallAt = c.memoryCall(actorReactorStackResultV3,
		"__tetra_actor_reactor_stack_result_return_v3", "fatal")
	c.e.TestRaxRax()
	c.different("fatal")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(6, "start_wait_fd")
	// Memory result0 on this branch is exact negative-syscall cleanup, not
	// evidence of a successful child. No FD source or READY is published.
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
	c.end()
	c.mark("start_wait_fd")
	c.ownWord(actorReactorStackResultReleaseV3)
	c.expect(2, "start_record_result")
	c.jump("start_poll_fd")
	c.mark("start_record_result")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorStackResultReleaseV3, 0, 2)
	c.mark("start_poll_fd")
	c.ownWord(0)
	c.expect(2, "start_wait_pending")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("fatal")
	c.requireCaptured("fatal", false, 96)
	c.e.XorEaxEax()
	c.end()
	c.mark("start_wait_pending")
	c.ownWord(0)
	c.expect(1, "fatal")
	c.ownWord(actorReactorMissingFDStatusV3)
	c.e.TestRaxRax()
	c.different("start_fd_unavailable")
	c.address(7, 3, 0)
	c.e.MovEsiImm32(128)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.TestRaxRax()
	c.zero("start_poll_fd")
	c.expect(^uint64(10), "start_wait_eintr") // -EAGAIN
	c.jump("start_poll_fd")
	c.mark("start_wait_eintr")
	c.expect(^uint64(3), "fatal")
	c.jump("start_poll_fd")
	c.mark("start_fd_unavailable")
	// The child closed only its own uninstalled raw sources. This is not
	// FD_OWNED, QUIESCED, a joined-stack release, or child-abort authority.
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("start_abort")
	// Only this pre-arm path reaches abort. No armed/failed/positive clone
	// may enter it. Memory independently enforces the distinct LIVE ledger.
	c.ownWord(actorReactorCloneControlV3)
	c.expect(1, "fatal")
	c.restoreParentMask("pre_arm_abort")
	c.sites.AbortCallAt = c.memoryCall(actorReactorStackAbortV3,
		"__tetra_actor_reactor_stack_abort_return_v3", "fatal")
	c.e.TestRaxRax()
	c.different("fatal")
	c.ownWord(168)
	c.e.MovRdiRax()
	c.e.XorEaxEax()
	c.e.MovEcxImm32(8)
	c.e.Emit(0xf3, 0x48, 0xab)
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
	c.end()
	c.mark("start_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("start_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

// The child's entire prefix is call-free. It derives hardware shadow state,
// reads the inherited lock and raw FS, and publishes row64 before its first
// local SHA call. Neither six-child mapping nor Memory/Tetra code is touched.
func (c *actorReactorNativeCodeV3) firstChild() {
	c.mark("first_child")
	c.sites.FirstChildAt = len(c.e.Buf)
	c.e.Emit(0x45, 0x31, 0xff) // xor r15d,r15d is the first child instruction
	c.own()
	c.capture()
	c.e.Emit(0x48, 0x89, 0xe0)
	c.store(actorReactorEntryRSPV3)
	c.ownWord(actorReactorThreadStartV3 + 48)
	c.e.AddRaxImm32(262144)
	c.e.MovRsiRax()
	c.ownWord(actorReactorEntryRSPV3)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("fatal")
	c.e.Emit(0x48, 0xa9, 15, 0, 0, 0)
	c.different("fatal")
	c.e.Emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // RDSSPQ RAX
	c.store(actorReactorEntrySSPV3)
	c.nonzero("fatal")
	c.e.Emit(0x48, 0xa9, 7, 0, 0, 0)
	c.different("fatal")
	c.ownWord(actorReactorEntrySSPV3)
	c.e.SubRaxImm32(1)
	c.e.Emit(0x48, 0x25, 0, 0xf0, 0xff, 0xff)
	c.e.SubRaxImm32(262144 - 4096)
	c.e.Emit(0x49, 0x89, 0xc5)
	c.e.MovRdxImm64(uint64(1) << 32)
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JbRel32())
	c.e.AddRaxImm32(262144)
	c.branch("fatal", c.e.JbRel32())
	c.e.MovRsiRax()
	c.ownWord(actorReactorEntrySSPV3)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.branch("fatal", c.e.JgRel32())
	c.e.Emit(0x4c, 0x39, 0xe8)
	c.branch("fatal", c.e.JleRel32())
	// The real charged normal mapping, including guards, cannot alias the
	// kernel-created shadow extent. All arithmetic stays in full64 words.
	c.ownWord(actorReactorLeaseCopyV3)
	c.e.MovRdxRax()
	c.e.AddRaxImm32(270336)
	c.branch("fatal", c.e.JbRel32())
	c.e.Emit(0x4c, 0x39, 0xe8)
	c.belowEqual("child_no_overlap")
	c.e.Emit(0x48, 0x39, 0xf2)
	c.branch("fatal", c.e.JbRel32())
	c.mark("child_no_overlap")
	c.e.MovEdiImm32(0x5005)
	c.address(6, 3, actorReactorStatusScratchV3)
	c.rawSyscall("", 158)
	c.expect(0, "fatal")
	c.ownWord(actorReactorStatusScratchV3)
	c.expect(1, "fatal")
	c.e.MovEdiImm32(0x5002)
	c.e.MovEsiImm32(1)
	c.rawSyscall("", 158)
	c.store(actorReactorDisableResultV3)
	c.expect(^uint64(0), "fatal")
	c.e.MovEdiImm32(0x5002)
	c.e.MovEsiImm32(2)
	c.rawSyscall("", 158)
	c.store(actorReactorWRSSResultV3)
	c.expect(^uint64(0), "fatal")
	c.e.MovEdiImm32(0x1003)
	c.address(6, 3, actorReactorFSScratchV3)
	c.rawSyscall("", 158)
	c.expect(0, "fatal")
	c.ownWord(actorReactorFSScratchV3)
	c.expect(0, "fatal")
	c.rawSyscall("", 186)
	c.put32(0, 3, actorReactorProofTIDV3)
	c.nonzero("fatal")
	c.load32(2, 3, actorReactorChildTIDV3)
	c.e.CmpRaxRdx()
	c.different("fatal")
	c.ownWord(actorReactorThreadStartV3)
	c.expect(uint64(64)<<32|1, "fatal")
	c.ownWord(actorReactorThreadStartV3 + 8)
	c.expect(uint64(64)<<32|2, "fatal")
	c.ownWord(actorReactorThreadStartV3 + 40)
	c.expect(0, "fatal")
	c.ownWord(actorReactorThreadStartV3 + 56)
	c.expect(262144, "fatal")
	c.ownWord(168)
	c.e.Emit(0x49, 0x89, 0xc6)
	c.load(0, 14, 56)
	c.expect(1, "fatal")
	c.load(0, 14, 0)
	c.e.MovRsiRax()
	c.ownWord(136)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("fatal")
	c.zeroWords(14, 8, 6, "fatal") // no pre-exposure context or physical ID
	c.e.Emit(0x4c, 0x89, 0xe8)
	c.put(0, 14, 16)
	c.e.MovRaxImm64(262144)
	c.put(0, 14, 24)
	c.ownWord(actorReactorEntrySSPV3)
	c.put(0, 14, 32)
	c.ownWord(144)
	c.put(0, 14, 48)
	c.e.MovEaxImm32(1)
	c.e.MovEcxImm32(3)
	c.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x8e)
	c.disp(56)
	c.different("fatal")
	c.publish(actorReactorChildProofV3, 0, 2)
	c.sites.FirstChildProofEndAt = len(c.e.Buf)
	// This own acquire waits for the actual Memory result E8 to record the
	// positive clone as RUNNING. It reads no six-child map and calls no code.
	c.mark("child_wait_stack_result")
	c.ownWord(actorReactorStackResultReleaseV3)
	c.expect(2, "child_stack_result_pending")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(3, "fatal")
	c.jump("child_fd_create")
	c.mark("child_stack_result_pending")
	c.e.Emit(0xf3, 0x90)
	c.jump("child_wait_stack_result")
}

// Cold backing is a genuine constructor-owned whole NOBITS span. It includes
// all four frozen tables and its own tail. No supplied table address, dynamic
// Memory credit, descriptor arena or linker-adjacent padding is used here.
func (c *actorReactorNativeCodeV3) coldTables() {
	c.tableBases()
	c.zeroWords(13, 0, ActorReactorFDPhysicalBytesV3/8, "fatal")
	c.ownWord(actorReactorTablesPhaseV3)
	c.expect(0, "fatal")
	c.e.Emit(0x4c, 0x89, 0xef)
	c.e.MovEcxImm32(65536)
	c.mark("cold_cap_rows")
	c.e.MovRaxImm64(uint64(1) << 32)
	c.put(0, 7, 0)
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 7, 8)
	c.e.Emit(0x48, 0x83, 0xc7, 64, 0x48, 0xff, 0xc9)
	c.different("cold_cap_rows")
	c.e.Emit(0x4c, 0x89, 0xf7)
	c.e.MovEcxImm32(65536)
	c.mark("cold_reg_rows")
	c.e.MovRaxImm64(uint64(1) << 32)
	c.put(0, 7, 0)
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 7, 16)
	c.e.Emit(0x48, 0x83, 0xc7, 64, 0x48, 0xff, 0xc9)
	c.different("cold_reg_rows")
	c.address(7, 13, actorReactorAdmissionOffsetV3)
	c.e.MovEcxImm32(256)
	c.mark("cold_admission_rows")
	c.e.MovRaxImm64(uint64(1) << 32)
	c.put(0, 7, 0)
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 7, 48)
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x48, 0xff, 0xc9)
	c.different("cold_admission_rows")
	c.address(7, 13, actorReactorImportOffsetV3)
	c.e.MovEcxImm32(16)
	c.mark("cold_import_rows")
	c.e.MovRaxImm64(uint64(1) << 32)
	c.put(0, 7, 0)
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x48, 0xff, 0xc9)
	c.different("cold_import_rows")
	c.publish(actorReactorTablesPhaseV3, 0, 2)
}

func (c *actorReactorNativeCodeV3) ownerSource() {
	c.lea([]byte{0x48, 0x8d, 0x2d}, tobj.RelocDataDisp32, actorReactorOwnerSourceV3, 0)
}

func (c *actorReactorNativeCodeV3) checkDigest(
	base int,
	offset int32,
	digest [32]byte,
	bad string,
) {
	for word := 0; word < 4; word++ {
		c.load(0, base, offset+int32(word*8))
		c.expect(binary.LittleEndian.Uint64(digest[word*8:word*8+8]), bad)
	}
}

// The actual issuer and clone observations authenticate the owned cold table
// range. This receiver does not call the owner verifier or read a child map.
func (c *actorReactorNativeCodeV3) requireNativeRange(bad, prefix string) {
	c.requireIssuer(bad)
	c.captureWord(0)
	c.expect(2, prefix+"_capture_bound")
	c.jump(prefix + "_capture_accepted")
	c.mark(prefix + "_capture_bound")
	c.captureWord(0)
	c.expect(4, bad)
	c.mark(prefix + "_capture_accepted")
	c.captureWord(16)
	c.nonzero(bad)
	c.e.MovRdiRax()
	c.e.MovRaxFromRdiDisp(0)
	c.expect(0, bad)
	c.ownWord(actorReactorTablesPhaseV3)
	c.expect(2, bad)
	c.ownWord(actorReactorStackResultReleaseV3)
	c.expect(2, bad)
	c.ownWord(actorReactorChildProofV3)
	c.expect(2, bad)
	c.ownWord(actorReactorCloneResultV3)
	c.e.TestRaxRax()
	c.branch(bad, c.e.JleRel32())
	c.e.MovRdxImm64(0x7fffffff)
	c.e.CmpRaxRdx()
	c.branch(bad, c.e.JaRel32())
	for _, tid := range []int32{
		actorReactorParentTIDV3,
		actorReactorBoundTIDV3,
		actorReactorProofTIDV3,
	} {
		c.e.MovRsiRax()
		c.load32(0, 3, tid)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
	}
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}, {32, 168}} {
		c.ownWord(pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
	}
	c.ownWord(84)
	c.expect(uint64(actorReactorInternalReadMaskV3)<<32|0x80800, bad)
	c.load32(0, 3, 92)
	c.expect(0, bad)
	c.zeroWords(3, 112, 2, bad)
	c.requireOwnedImage(bad)
	c.ownWord(96)
	c.e.Emit(0x4c, 0x39, 0xe8)
	c.different(bad)
	c.ownWord(104)
	c.e.Emit(0x4c, 0x39, 0xf0)
	c.different(bad)
	c.ownWord(0)
	c.expect(6, prefix+"_live")
	c.ownWord(actorReactorDrainOffsetV3)
	c.expect(2, bad)
	c.ownWord(actorReactorCloneControlV3)
	c.expect(3, prefix+"_joined_or_waiting")
	c.jump(prefix + "_closed_clone_accepted")
	c.mark(prefix + "_joined_or_waiting")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(4, prefix+"_joined")
	c.jump(prefix + "_closed_clone_accepted")
	c.mark(prefix + "_joined")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(5, bad)
	c.mark(prefix + "_closed_clone_accepted")
	c.ownWord(168)
	c.e.MovRdiRax()
	c.e.MovRaxFromRdiDisp(56)
	c.expect(3, prefix+"_closed_shadow")
	c.e.MovRaxFromRdiDisp(48)
	c.e.MovRsiRax()
	c.ownWord(144)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
	c.jump(prefix + "_shadow_accepted")
	c.mark(prefix + "_closed_shadow")
	c.ownWord(168)
	c.e.MovRdiRax()
	c.e.MovRaxFromRdiDisp(56)
	c.expect(5, bad)
	c.zeroWords(7, 8, 6, bad)
	c.mark(prefix + "_shadow_accepted")
	c.jump(prefix + "_range_accepted")
	c.mark(prefix + "_live")
	c.ownWord(0)
	c.expect(1, prefix+"_not_claiming")
	c.jump(prefix + "_live_phase_accepted")
	c.mark(prefix + "_not_claiming")
	c.ownWord(0)
	c.expect(2, prefix+"_not_owned")
	c.jump(prefix + "_live_phase_accepted")
	c.mark(prefix + "_not_owned")
	c.ownWord(0)
	c.expect(4, prefix+"_draining")
	c.jump(prefix + "_live_phase_accepted")
	c.mark(prefix + "_draining")
	c.ownWord(0)
	c.expect(5, bad)
	c.mark(prefix + "_live_phase_accepted")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(3, bad)
	c.ownWord(actorReactorChildExitV3)
	c.expect(0, bad)
	c.ownWord(168)
	c.e.MovRdiRax()
	c.e.MovRaxFromRdiDisp(56)
	c.expect(3, bad)
	c.e.MovRaxFromRdiDisp(48)
	c.e.MovRsiRax()
	c.ownWord(144)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
	c.mark(prefix + "_range_accepted")
	c.ownWord(168)
	c.e.MovRdiRax()
	c.e.MovRaxFromRdiDisp(0)
	c.e.MovRsiRax()
	c.ownWord(136)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
}

func (c *actorReactorNativeCodeV3) requirePrivateOwnerOpen(bad string) {
	c.ownerSource()
	c.load(0, 5, 0)
	c.expect(0x100000002, bad)
	c.load(0, 5, 8)
	c.expect(actorReactorPrivateOwnerTokenV3, bad)
	c.load(0, 5, 16)
	c.expect(1, bad)
	c.load(0, 5, 24)
	c.expect(1, bad)
	c.load(0, 5, 32)
	c.e.Emit(0x4c, 0x39, 0xe0)
	c.different(bad)
	for _, pair := range [][2]int32{{40, 16}, {48, 48}, {56, 56}, {64, 64}, {72, 72}, {80, 120}} {
		c.load(0, 5, pair[0])
		c.e.MovRsiRax()
		c.captureWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
	}
	c.address(0, 3, 128)
	c.e.MovRsiRax()
	c.load(0, 5, 88)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
	for _, pair := range [][2]int32{{96, 136}, {104, 144}, {112, 168}} {
		c.load(0, 5, pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
	}
	c.load(0, 5, 120)
	c.expect(2, bad)
	c.checkDigest(5, 160, runtimeabi.KernelDeadlineInternalOwnerContractDigestV2(), bad)
}

// The approved private 112-byte identity is built on the actual native stack.
// Its typed owner token/instance/contract and both native sequence snapshots
// come from the actual issuer/admit chain. No caller supplies a digest or byte.
func (c *actorReactorNativeCodeV3) hashIdentity(slot int, install bool, prefix, bad string) {
	c.e.Emit(0x48, 0x81, 0xec, 160, 0, 0, 0)
	c.address(7, 4, 0)
	c.e.XorEaxEax()
	c.e.MovEcxImm32(20)
	c.e.Emit(0xf3, 0x48, 0xab)
	source, class, access, sequence := uint32(6), uint32(8), uint32(3), uint64(1)
	params := runtimeabi.KernelDeadlineControlParameterDigestV2()
	if slot == 1 {
		source, class, access, sequence = 2, 6, 1, 2
		params = runtimeabi.KernelDeadlineTimerParameterDigestV2()
	}
	c.constantAt(4, 0, uint64(slot+1)<<32|uint64(source))
	c.load(0, 13, int32(slot*64))
	c.e.Emit(0x48, 0xc1, 0xe8, 32)
	c.put32(0, 4, 8)
	c.load32(0, 13, int32(slot*64+12))
	c.expect(uint64(class), prefix+"_hash_refused")
	c.put32(0, 4, 12)
	c.load(0, 5, 8)
	c.expect(actorReactorPrivateOwnerTokenV3, prefix+"_hash_refused")
	c.put(0, 4, 16)
	c.load32(0, 13, int32(slot*64+16))
	c.expect(uint64(access), prefix+"_hash_refused")
	c.put32(0, 4, 24)
	c.e.MovEaxImm32(0x80800)
	c.put32(0, 4, 28)
	c.ownWord(actorReactorControlSequenceV3 + int32(slot*8))
	c.expect(sequence, prefix+"_hash_refused")
	c.put(0, 4, 32)
	c.load(0, 5, 24)
	c.expect(1, prefix+"_hash_refused")
	c.put(0, 4, 40)
	c.address(6, 5, 160)
	c.address(7, 4, 48)
	c.e.MovEcxImm32(4)
	c.e.Emit(0xf3, 0x48, 0xa5)
	for word := 0; word < 4; word++ {
		c.constantAt(4, int32(80+word*8), binary.LittleEndian.Uint64(params[word*8:word*8+8]))
	}
	c.address(7, 4, 0)
	c.e.MovEsiImm32(112)
	c.address(2, 4, 128)
	c.localCall("owned_sha256")
	c.e.TestRaxRax()
	c.different(prefix + "_hash_refused")
	if install {
		c.address(6, 4, 128)
		c.address(7, 13, int32(slot*64+32))
		c.e.MovEcxImm32(4)
		c.e.Emit(0xf3, 0x48, 0xa5)
		c.address(6, 4, 128)
		c.address(7, 13, actorReactorAdmissionOffsetV3+int32(slot*128+64))
		c.e.MovEcxImm32(4)
		c.e.Emit(0xf3, 0x48, 0xa5)
	} else {
		c.address(6, 4, 128)
		c.address(7, 13, int32(slot*64+32))
		c.e.MovEcxImm32(4)
		c.e.Emit(0xf3, 0x48, 0xa7)
		c.different(prefix + "_hash_refused")
	}
	c.e.Emit(0x48, 0x81, 0xc4, 160, 0, 0, 0)
	c.jump(prefix + "_hash_complete")
	c.mark(prefix + "_hash_refused")
	c.e.Emit(0x48, 0x81, 0xc4, 160, 0, 0, 0)
	c.jump(bad)
	c.mark(prefix + "_hash_complete")
}

func (c *actorReactorNativeCodeV3) preparePrivateSlot(slot int) {
	offset, admission := int32(slot*64), actorReactorAdmissionOffsetV3+int32(slot*128)
	class, access, flag, source := uint64(8), uint64(3), uint64(1), uint64(6)
	if slot == 1 {
		class, access, flag, source = 6, 1, 2, 2
	}
	// All controls are frozen generation1, zero refs and sole-use slot0/1.
	c.cas(13, admission, 0x100000000, 0x100000001, "fatal")
	c.constantAt(13, admission+8, class<<32|source)
	c.constantAt(13, admission+16, flag<<32|access)
	c.load(0, 5, 8)
	c.put(0, 13, admission+24)
	c.load32(0, 3, 72+int32(slot*4))
	c.put32(0, 13, admission+48)
	// SourceSequence40 is zero for this Kernel-created source. The true
	// private creation sequence is distinct and comes from owner.admit.
	c.cas(13, offset, 0x100000000, 0x100000001, "fatal")
	c.load32(0, 3, 72+int32(slot*4))
	c.put32(0, 13, offset+8)
	c.e.MovRaxImm64(class)
	c.put32(0, 13, offset+12)
	c.constantAt(13, offset+16, flag<<32|access)
	c.load(0, 5, 8)
	c.put(0, 13, offset+24)
	c.cas(14, offset, 0x100000000, 0x100000001, "fatal")
	c.constantAt(14, offset+8, uint64(0x100000001)+uint64(slot))
	c.load32(0, 3, 72+int32(slot*4))
	c.put32(0, 14, offset+16)
	c.constantAt(14, offset+48, uint64(0x100000001)+uint64(slot))
	c.cas(14, offset, 0x100000001, 0x100000002, "fatal")
}

func (c *actorReactorNativeCodeV3) consumePrivateAdmission(slot int) {
	offset := actorReactorAdmissionOffsetV3 + int32(slot*128)
	c.cas(13, offset, 0x100000001, 0x100000002, "fatal")
	c.cas(13, offset, 0x100000002, 0x100000003, "fatal")
	c.constantAt(13, offset+56, 0x100000001+uint64(slot))
	c.cas(13, offset, 0x100000003, 0x100000004, "fatal")
	c.cas(13, offset, 0x100000004, 0x100000005, "fatal")
	c.address(7, 13, offset+8)
	c.e.XorEaxEax()
	c.e.MovEcxImm32(15)
	c.e.Emit(0xf3, 0x48, 0xab)
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 13, offset+48)
	c.cas(13, offset, 0x100000005, 0x200000000, "fatal")
}

func (c *actorReactorNativeCodeV3) sharedOwnerCall(label, symbol, returnSymbol string, site *int) {
	c.mark(label)
	c.e.Emit(0x48, 0x83, 0xec, 8)
	*site = c.ownerCall(symbol, returnSymbol, label+"_refused")
	c.e.Emit(0x48, 0x83, 0xc4, 8)
	c.e.Ret()
	c.mark(label + "_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Emit(0x48, 0x83, 0xc4, 8)
	c.e.Ret()
}

// The sole genuine child creates exactly these two sources, then owns every
// class check, private admission, native identity hash and internal READ ADD.
// It reads only Kernel-owned Data/BSS and entry-owned WorkerShadow precommit.
func (c *actorReactorNativeCodeV3) childFDPreparation() {
	c.mark("child_fd_create")
	c.coldTables()
	c.constant(72, ^uint64(0))
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 3, 80)
	c.constant(84, uint64(actorReactorInternalReadMaskV3)<<32|0x80800)
	c.e.Emit(0x4c, 0x89, 0xe8)
	c.store(96)
	c.e.Emit(0x4c, 0x89, 0xf0)
	c.store(104)
	c.sites.OwnerControlAdmitCallAt = c.ownerCall(actorReactorOwnerControlAdmitV3,
		"__tetra_actor_reactor_deadline_owner_control_admit_return_candidate_v3", "child_fd_failed")
	c.e.TestRaxRax()
	c.different("child_fd_failed")
	c.ownerSource()
	c.load(0, 5, 120)
	c.expect(1, "fatal")
	c.store(actorReactorControlSequenceV3)
	c.e.MovEdiImm32(0)
	c.e.MovEsiImm32(0x80800)
	c.sites.EventFDCreateSyscallAt = c.rawSyscall(ActorReactorEventFDCreateSyscallSymbolV3, 290)
	c.store(actorReactorControlRawResultV3)
	c.e.TestRaxRax()
	c.branch("child_fd_failed", c.e.JlRel32())
	c.put32(0, 3, 72)
	c.e.MovRdxImm64(uint64(^uint32(0) >> 1))
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JaRel32())
	c.sites.OwnerTimerAdmitCallAt = c.ownerCall(actorReactorOwnerTimerAdmitV3,
		"__tetra_actor_reactor_deadline_owner_timer_admit_return_candidate_v3", "child_fd_failed")
	c.e.TestRaxRax()
	c.different("child_fd_failed")
	c.ownerSource()
	c.load(0, 5, 120)
	c.expect(2, "fatal")
	c.store(actorReactorTimerSequenceV3)
	c.e.MovEdiImm32(1)
	c.e.MovEsiImm32(0x80800)
	c.sites.TimerFDCreateSyscallAt = c.rawSyscall(ActorReactorTimerFDCreateSyscallSymbolV3, 283)
	c.store(actorReactorTimerRawResultV3)
	c.e.TestRaxRax()
	c.branch("child_fd_failed", c.e.JlRel32())
	c.put32(0, 3, 76)
	c.e.MovRdxImm64(uint64(^uint32(0) >> 1))
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JaRel32())
	for slot := int32(0); slot < 2; slot++ {
		c.load32(7, 3, 72+slot*4)
		c.e.MovEsiImm32(1) // F_GETFD
		c.rawSyscall("", 72)
		c.store(actorReactorFDFlagsProofV3 + slot*16)
		c.expect(1, "child_fd_failed")
		c.load32(7, 3, 72+slot*4)
		c.e.MovEsiImm32(3) // F_GETFL
		c.rawSyscall("", 72)
		c.store(actorReactorFDFlagsProofV3 + slot*16 + 8)
		c.e.TestRaxRax()
		c.branch("child_fd_failed", c.e.JlRel32())
		c.e.Emit(0x48, 0x25, 0, 8, 0, 0)
		c.expect(0x800, "child_fd_failed")
	}
	// Exact generated type origin plus actual class-specific cold behavior.
	// An eventfd born with count0 must return -EAGAIN for an eight-byte read.
	c.load32(7, 3, 72)
	c.address(6, 3, actorReactorChildWakeScratchV3)
	c.e.MovEdxImm32(8)
	c.rawSyscall("", 0)
	c.store(actorReactorFDFlagsProofV3 + 32)
	c.expect(^uint64(10), "child_fd_failed")
	c.load32(7, 3, 76)
	c.address(6, 3, actorReactorTimerScratchV3)
	c.rawSyscall("", 287)
	c.store(actorReactorFDFlagsProofV3 + 40)
	c.expect(0, "child_fd_failed")
	c.zeroWords(3, actorReactorTimerScratchV3, 4, "child_fd_failed")
	c.requirePrivateOwnerOpen("child_fd_failed")
	c.e.MovEdiImm32(0x80000) // EPOLL_CLOEXEC only; epoll has no O_NONBLOCK flag
	c.sites.EpollCreateSyscallAt = c.rawSyscall(
		"__tetra_actor_reactor_epoll_create1_syscall_candidate_v3",
		291,
	)
	c.store(actorReactorEpollRawResultV3)
	c.e.TestRaxRax()
	c.branch("child_fd_failed", c.e.JlRel32())
	c.e.MovRdxImm64(0x7fffffff)
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JaRel32())
	c.put32(0, 3, 80)
	for slot := 0; slot < 2; slot++ {
		c.preparePrivateSlot(slot)
		c.hashIdentity(slot, true, fmt.Sprintf("create_slot_%d", slot), "child_fd_failed")
		c.e.MovEaxImm32(actorReactorInternalReadMaskV3)
		c.put32(0, 3, actorReactorEpollEventV3)
		c.constant(actorReactorEpollEventV3+4, uint64(0x100000001)+uint64(slot))
		c.load32(7, 3, 80)
		c.e.MovEsiImm32(1)
		c.load32(2, 3, 72+int32(slot*4))
		c.address(10, 3, actorReactorEpollEventV3)
		name := "__tetra_actor_reactor_control_epoll_add_syscall_candidate_v3"
		if slot == 1 {
			name = "__tetra_actor_reactor_timer_epoll_add_syscall_candidate_v3"
		}
		at := c.rawSyscall(name, 233)
		c.store(actorReactorControlAddResultV3 + int32(slot*8))
		c.expect(0, "child_fd_failed")
		if slot == 0 {
			c.sites.ControlEpollAddSyscallAt = at
		} else {
			c.sites.TimerEpollAddSyscallAt = at
		}
		c.e.MovEaxImm32(actorReactorInternalReadMaskV3)
		c.put32(0, 14, int32(slot*64+20))
		c.put32(0, 14, int32(slot*64+40))
		c.cas(14, int32(slot*64), 0x100000002, 0x100000012, "fatal")
		_, publicationAt, publicationCASAt := c.cas(13, int32(slot*64), 0x100000001, 0x100000002, "fatal")
		if slot == 0 {
			c.sites.ControlCapabilityOpenPublicationImmediateAt = publicationAt
			c.sites.ControlCapabilityOpenPublicationCASAt = publicationCASAt
		} else {
			c.sites.TimerCapabilityOpenPublicationImmediateAt = publicationAt
			c.sites.TimerCapabilityOpenPublicationCASAt = publicationCASAt
		}
		c.consumePrivateAdmission(slot)
		c.constant(40+int32(slot*16), uint64(0x100000001)+uint64(slot))
		c.constant(48+int32(slot*16), uint64(0x100000001)+uint64(slot))
	}
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("child_fd_failed")
	c.publish(0, 1, 2)
	c.address(7, 3, 0)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.jump("child_cold_idle")
	c.mark("child_fd_failed")
	// Linux close results are never retried. These unpublished raw sources
	// do not issue a complete table-drain, owner-retirement or join certificate.
	// Any partially installed private metadata remains retained and unusable.
	for slot := int32(0); slot < 3; slot++ {
		name := fmt.Sprintf("child_raw_close_skip_%d", slot)
		c.load32(0, 3, 72+slot*4)
		c.expect(^uint64(0)>>32, name+"_present")
		c.jump(name)
		c.mark(name + "_present")
		c.e.MovRdiRax()
		c.rawSyscall("", 3)
		c.store(1936 + slot*8)
		c.expect(0, "fatal")
		c.e.MovEaxImm32(^uint32(0))
		c.put32(0, 3, 72+slot*4)
		c.mark(name)
	}
	c.constant(actorReactorMissingFDStatusV3, uint64(runtimeabi.ExecStatusBusyV1))
	c.publish(actorReactorChildExitV3, 0, 2)
	c.address(7, 3, 0)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.MovEdiImm32(0)
	c.rawSyscall("", 60)
	c.e.Emit(0x0f, 0x0b)
}

func (c *actorReactorNativeCodeV3) requireOpenSlots(bad string) {
	for slot := 0; slot < 2; slot++ {
		offset := int32(slot * 64)
		class, access, flag := uint64(8), uint64(3), uint64(1)
		if slot == 1 {
			class, access, flag = 6, 1, 2
		}
		c.load(0, 13, offset)
		c.expect(0x100000002, bad)
		c.load32(0, 13, offset+12)
		c.expect(class, bad)
		c.load(0, 13, offset+16)
		c.expect(flag<<32|access, bad)
		c.load(0, 13, offset+24)
		c.expect(actorReactorPrivateOwnerTokenV3, bad)
		c.ownWord(actorReactorControlRawResultV3 + int32(slot*8))
		c.e.TestRaxRax()
		c.branch(bad, c.e.JlRel32())
		c.e.MovRdxImm64(0x7fffffff)
		c.e.CmpRaxRdx()
		c.branch(bad, c.e.JaRel32())
		c.e.MovRsiRax()
		c.load32(0, 3, 72+int32(slot*4))
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
		c.load32(0, 13, offset+8)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
		c.load32(0, 14, offset+16)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
		c.load(0, 14, offset)
		c.expect(0x100000012, bad)
		c.load(0, 14, offset+8)
		c.expect(0x100000001+uint64(slot), bad)
		c.load32(0, 14, offset+20)
		c.expect(uint64(actorReactorInternalReadMaskV3), bad)
		c.zeroWords(14, offset+24, 2, bad)
		c.load(0, 14, offset+40)
		c.expect(uint64(actorReactorInternalReadMaskV3), bad)
		c.load(0, 14, offset+48)
		c.expect(0x100000001+uint64(slot), bad)
		c.load(0, 14, offset+56)
		c.expect(0, bad)
		c.ownWord(40 + int32(slot*16))
		c.expect(0x100000001+uint64(slot), bad)
		c.ownWord(48 + int32(slot*16))
		c.expect(0x100000001+uint64(slot), bad)
		c.ownWord(actorReactorFDFlagsProofV3 + int32(slot*16))
		c.expect(1, bad)
		c.ownWord(actorReactorFDFlagsProofV3 + int32(slot*16+8))
		c.e.TestRaxRax()
		c.branch(bad, c.e.JlRel32())
		c.e.Emit(0x48, 0x25, 0, 8, 0, 0)
		c.expect(0x800, bad)
		c.ownWord(actorReactorControlAddResultV3 + int32(slot*8))
		c.expect(0, bad)
	}
	c.ownWord(actorReactorFDFlagsProofV3 + 32)
	c.expect(^uint64(10), bad)
	c.ownWord(actorReactorFDFlagsProofV3 + 40)
	c.expect(0, bad)
	c.zeroWords(3, actorReactorTimerScratchV3, 4, bad)
	c.ownWord(actorReactorEpollRawResultV3)
	c.e.TestRaxRax()
	c.branch(bad, c.e.JlRel32())
	c.e.MovRdxImm64(0x7fffffff)
	c.e.CmpRaxRdx()
	c.branch(bad, c.e.JaRel32())
	c.e.MovRsiRax()
	c.load32(0, 3, 80)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
}

// Every unused capacity row remains exact FREE1. The two consumed admission
// rows are FREE2. This is slot/resource conservation, not a dynamic credit.
func (c *actorReactorNativeCodeV3) requireUnusedTables(bad, prefix string) {
	for kind := 0; kind < 2; kind++ {
		base, rawOffset := 13, int32(8)
		if kind == 1 {
			base, rawOffset = 14, 16
		}
		c.address(7, base, 128)
		c.e.MovEcxImm32(65534)
		loop := fmt.Sprintf("%s_unused_%d", prefix, kind)
		c.mark(loop)
		c.load(0, 7, 0)
		c.expect(0x100000000, bad)
		for offset := int32(8); offset < 64; offset += 8 {
			c.load(0, 7, offset)
			if offset == rawOffset {
				c.expect(uint64(^uint32(0)), bad)
			} else {
				c.expect(0, bad)
			}
		}
		c.e.Emit(0x48, 0x83, 0xc7, 64, 0x48, 0xff, 0xc9)
		c.different(loop)
	}
	c.address(7, 13, actorReactorAdmissionOffsetV3)
	c.e.MovEcxImm32(256)
	c.e.Emit(0x45, 0x31, 0xc0)
	c.mark(prefix + "_admission_census")
	c.load(0, 7, 0)
	c.e.Emit(0x41, 0x83, 0xf8, 2)
	c.branch(prefix+"_admission_unchanged", c.e.JaeRel32())
	c.expect(0x200000000, bad)
	c.jump(prefix + "_admission_control_ok")
	c.mark(prefix + "_admission_unchanged")
	c.expect(0x100000000, bad)
	c.mark(prefix + "_admission_control_ok")
	for offset := int32(8); offset < 128; offset += 8 {
		c.load(0, 7, offset)
		if offset == 48 {
			c.expect(uint64(^uint32(0)), bad)
		} else {
			c.expect(0, bad)
		}
	}
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x41, 0xff, 0xc0, 0x48, 0xff, 0xc9)
	c.different(prefix + "_admission_census")
	c.address(7, 13, actorReactorImportOffsetV3)
	c.e.MovEcxImm32(16)
	c.mark(prefix + "_import_census")
	c.load(0, 7, 0)
	c.expect(0x100000000, bad)
	c.zeroWords(7, 8, 15, bad)
	// zeroWords consumes RCX, so the fixed sixteen import rows are unrolled.
	for slot := 1; slot < 16; slot++ {
		c.load(0, 13, actorReactorImportOffsetV3+int32(slot*128))
		c.expect(0x100000000, bad)
		c.zeroWords(13, actorReactorImportOffsetV3+int32(slot*128+8), 15, bad)
	}
	c.zeroWords(13, ActorReactorFDLogicalBytesV3, ActorReactorFDZeroTailBytesV3/8, bad)
}

func (c *actorReactorNativeCodeV3) fdInterfaces() {
	c.function(ActorReactorFDOwnedVerifySymbolV3, 1)
	c.mark("verify_owned_internal")
	c.begin()
	c.requireNativeRange("verify_owned_refused", "verify_owned")
	c.ownWord(0)
	c.expect(1, "verify_owned_not_claiming")
	c.jump("verify_owned_phase_ok")
	c.mark("verify_owned_not_claiming")
	c.ownWord(0)
	c.expect(2, "verify_owned_bound")
	c.jump("verify_owned_phase_ok")
	c.mark("verify_owned_bound")
	c.ownWord(0)
	c.expect(4, "verify_owned_refused")
	c.mark("verify_owned_phase_ok")
	c.requireOpenSlots("verify_owned_refused")
	c.requireUnusedTables("verify_owned_refused", "verify_owned")
	c.requirePrivateOwnerOpen("verify_owned_refused")
	c.hashIdentity(0, false, "verify_control", "verify_owned_refused")
	c.hashIdentity(1, false, "verify_timer", "verify_owned_refused")
	c.localCall("owner_verify_shared")
	c.e.TestRaxRax()
	c.different("verify_owned_refused")
	c.e.XorEaxEax()
	c.end()
	c.mark("verify_owned_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	for slot, name := range []string{
		ActorReactorFDCapabilityTableGetSymbolV3,
		ActorReactorFDRegistrationTableGetSymbolV3,
	} {
		prefix := fmt.Sprintf("table_get_%d", slot)
		c.function(name, 1)
		c.begin()
		c.requireNativeRange(prefix+"_refused", prefix)
		c.ownWord(0)
		c.expect(6, prefix+"_live_census")
		c.requireDrainRecord(prefix + "_refused")
		c.requireClosedTables(prefix + "_refused")
		c.jump(prefix + "_return_range")
		c.mark(prefix + "_live_census")
		c.requireOpenSlots(prefix + "_refused")
		c.requireUnusedTables(prefix+"_refused", prefix)
		c.mark(prefix + "_return_range")
		if slot == 0 {
			c.e.Emit(0x4c, 0x89, 0xe8)
		} else {
			c.e.Emit(0x4c, 0x89, 0xf0)
		}
		c.end()
		c.mark(prefix + "_refused")
		c.e.XorEaxEax()
		c.end()
	}
	c.function(ActorReactorFDOwnerSourceGetSymbolV3, 1)
	c.begin()
	c.ownWord(0)
	c.expect(2, "fd_source_get_bound")
	c.jump("fd_source_get_live")
	c.mark("fd_source_get_bound")
	c.ownWord(0)
	c.expect(4, "fd_source_get_closed")
	c.mark("fd_source_get_live")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("fd_source_get_refused")
	c.jump("fd_source_get_return")
	c.mark("fd_source_get_closed")
	c.ownWord(0)
	c.expect(6, "fd_source_get_refused")
	c.requireNativeRange("fd_source_get_refused", "fd_source_get")
	c.requireDrainRecord("fd_source_get_refused")
	c.requireClosedTables("fd_source_get_refused")
	c.mark("fd_source_get_return")
	c.e.Emit(0x48, 0x89, 0xd8)
	c.end()
	c.mark("fd_source_get_refused")
	c.e.XorEaxEax()
	c.end()
	c.sharedOwnerCall("owner_verify_shared", actorReactorOwnerVerifyV3,
		"__tetra_actor_reactor_deadline_owner_verify_return_candidate_v3", &c.sites.OwnerVerifyCallAt)
}

func (c *actorReactorNativeCodeV3) continuationGate(entry, bad string) int {
	c.e.MovRdxImm64(0)
	at := len(c.e.Buf) - 8
	c.e.Emit(0x48, 0x85, 0xd2)
	c.zero(bad)
	c.load(0, 4, 0)
	c.e.CmpRaxRdx()
	c.different(bad)
	c.e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.different(bad)
	c.load(1, 4, 0)
	c.e.Emit(0x48, 0x63, 0x41, 0xfc, 0x48, 0x01, 0xc8)
	c.lea([]byte{0x48, 0x8d, 0x15}, tobj.RelocFuncAddrDisp32, entry, 0)
	c.e.CmpRaxRdx()
	c.different(bad)
	return at
}

// Only retained main reaches this separately bound post-COMMIT handoff. The
// child prefix/FD preparation has no edge to this Code or to any child source.
// The Memory receiver independently authenticates all six protected tuples
// and actual RUNNING clone before recording its one-way readerBound bit.
func (c *actorReactorNativeCodeV3) bindChildren() {
	c.function(ActorReactorFDOwnerBindChildrenSymbolV3, 1)
	c.sites.BindChildrenContinuationImmediateAt = c.continuationGate(
		ActorReactorFDOwnerBindChildrenSymbolV3,
		"bind_pre_refused",
	)
	c.begin()
	c.sites.BindCaptureStateImmediateAt = c.requireCaptured("bind_refused", false, 96)
	c.requireIssuer("bind_refused")
	c.ownWord(0)
	c.expect(2, "bind_refused")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("bind_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "bind_refused")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "bind_refused")
	for child := 0; child < 6; child++ {
		name := fmt.Sprintf("__rtm_actor_child_source_%02d_v3", child+1)
		c.lea([]byte{0x48, 0x8d, 0x35}, tobj.RelocDataDisp32, name, 0)
		c.load(0, 6, 64)
		c.expect(3, "bind_refused")
		c.load(0, 6, 72)
		c.e.MovRdxRax()
		c.ownWord(152)
		c.e.CmpRaxRdx()
		c.different("bind_refused")
		c.address(7, 3, actorReactorChildCopiesOffsetV3+int32(child*128))
		c.e.MovEcxImm32(16)
		c.e.Emit(0xf3, 0x48, 0xa5)
	}
	c.ownWord(152)
	c.store(actorReactorReaderOffsetV3 + 8)
	c.e.Emit(0x4c, 0x89, 0xe0)
	c.store(actorReactorReaderOffsetV3 + 16)
	c.captureWord(56)
	c.store(actorReactorReaderOffsetV3 + 24)
	c.address(0, 3, actorReactorChildCopiesOffsetV3)
	c.store(actorReactorReaderOffsetV3 + 32)
	c.constant(actorReactorReaderOffsetV3+40, 768)
	c.publish(actorReactorReaderOffsetV3, 0, 1)
	c.sites.BindChildrenCallAt = c.memoryCall(actorReactorStackBindV3,
		"__tetra_actor_reactor_stack_bind_children_return_v3", "bind_refused")
	c.store(actorReactorReaderOffsetV3 + 48)
	c.e.TestRaxRax()
	c.different("bind_refused")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorReaderOffsetV3, 1, 2)
	c.publish(0, 2, 4)
	// A distinct private value2 closes the lost-wake window of cold park.
	// Value1 is reserved for startup drain. This is not a public FD control.
	c.publish(actorReactorDrainRequestV3, 0, 2)
	c.address(7, 3, actorReactorDrainRequestV3)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.XorEaxEax()
	c.end()
	c.mark("bind_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("bind_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

func (c *actorReactorNativeCodeV3) requireClosedTables(bad string) {
	prefix := fmt.Sprintf("closed_census_%d", len(c.labels))
	c.requireOwnedImage(bad)
	for kind := 0; kind < 2; kind++ {
		base, rawOffset := 13, int32(8)
		if kind == 1 {
			base, rawOffset = 14, 16
		}
		c.address(7, base, 0)
		c.e.MovEcxImm32(65536)
		c.e.Emit(0x45, 0x31, 0xc0)
		loop, unchanged, checked := fmt.Sprintf("%s_table_%d_loop", prefix, kind),
			fmt.Sprintf(
				"%s_table_%d_unchanged",
				prefix,
				kind,
			), fmt.Sprintf("%s_table_%d_checked", prefix, kind)
		c.mark(loop)
		c.load(0, 7, 0)
		c.e.Emit(0x41, 0x83, 0xf8, 2)
		c.branch(unchanged, c.e.JaeRel32())
		c.expect(uint64(2)<<32, bad)
		c.jump(checked)
		c.mark(unchanged)
		c.expect(uint64(1)<<32, bad)
		c.mark(checked)
		for offset := int32(8); offset < 64; offset += 8 {
			c.load(0, 7, offset)
			if offset == rawOffset {
				c.expect(uint64(^uint32(0)), bad)
			} else {
				c.expect(0, bad)
			}
		}
		c.e.Emit(0x48, 0x83, 0xc7, 64, 0x41, 0xff, 0xc0, 0x48, 0xff, 0xc9)
		c.different(loop)
	}
	c.address(7, 13, actorReactorAdmissionOffsetV3)
	c.e.MovEcxImm32(256)
	c.e.Emit(0x45, 0x31, 0xc0)
	c.mark(prefix + "_admission_loop")
	c.load(0, 7, 0)
	c.e.Emit(0x41, 0x83, 0xf8, 2)
	c.branch(prefix+"_admission_unchanged", c.e.JaeRel32())
	c.expect(uint64(2)<<32, bad)
	c.jump(prefix + "_admission_checked")
	c.mark(prefix + "_admission_unchanged")
	c.expect(uint64(1)<<32, bad)
	c.mark(prefix + "_admission_checked")
	for offset := int32(8); offset < 128; offset += 8 {
		c.load(0, 7, offset)
		if offset == 48 {
			c.expect(uint64(^uint32(0)), bad)
		} else {
			c.expect(0, bad)
		}
	}
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x41, 0xff, 0xc0, 0x48, 0xff, 0xc9)
	c.different(prefix + "_admission_loop")
	c.address(7, 13, actorReactorImportOffsetV3)
	c.e.MovEcxImm32(16)
	c.mark(prefix + "_import_loop")
	c.load(0, 7, 0)
	c.expect(uint64(1)<<32, bad)
	for offset := int32(8); offset < 128; offset += 8 {
		c.load(0, 7, offset)
		c.expect(0, bad)
	}
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x48, 0xff, 0xc9)
	c.different(prefix + "_import_loop")
	c.zeroWords(13, ActorReactorFDLogicalBytesV3, ActorReactorFDZeroTailBytesV3/8, bad)
}

func (c *actorReactorNativeCodeV3) requireDrainRecord(bad string) {
	c.ownWord(0)
	c.expect(6, bad)
	for offset := int32(40); offset <= 64; offset += 8 {
		c.ownWord(offset)
		c.expect(0, bad)
	}
	c.ownWord(72)
	c.expect(^uint64(0), bad)
	c.ownWord(80)
	c.expect(uint64(0x80800)<<32|uint64(^uint32(0)), bad)
	c.ownWord(88)
	c.expect(uint64(actorReactorInternalReadMaskV3), bad)
	c.zeroWords(3, 112, 2, bad)
	c.ownWord(actorReactorDrainOffsetV3)
	c.expect(2, bad)
	for offset := int32(32); offset <= 72; offset += 8 {
		c.ownWord(actorReactorDrainOffsetV3 + offset)
		c.expect(0, bad)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{80, 0x100000001}, {88, 0x100000002}, {96, 0x100000001}, {104, 0x100000002},
		{112, uint64(1)<<32 | uint64(actorReactorInternalReadMaskV3)}, {120, 2},
	} {
		c.ownWord(actorReactorDrainOffsetV3 + field.offset)
		c.expect(field.value, bad)
	}
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}} {
		c.ownWord(actorReactorDrainOffsetV3 + pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
	}
}

// Until the distinct Memory bind admits all six committed tuples, this child
// cannot touch their mappings. The cold loop uses only its own request word.
// The reader-bound/runtime reactor and general terminal drain remain separate
// refused dependencies; this candidate never claims Kernel READY.
func (c *actorReactorNativeCodeV3) childColdLoopAndDrain() {
	c.sites.ColdIdleCodeAt = len(c.e.Buf)
	c.mark("child_cold_idle")
	c.ownWord(0)
	c.expect(2, "child_reader_bound_idle")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(1, "child_cold_park")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "fatal")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "fatal")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("fatal")
	c.zeroWords(3, actorReactorDrainOffsetV3, 128/8, "fatal")
	c.ownWord(152)
	c.store(actorReactorDrainOffsetV3 + 8)
	c.ownWord(136)
	c.store(actorReactorDrainOffsetV3 + 16)
	c.ownWord(144)
	c.store(actorReactorDrainOffsetV3 + 24)
	for _, pair := range [][2]int32{{80, 40}, {88, 56}, {96, 48}, {104, 64}} {
		c.ownWord(pair[1])
		c.store(actorReactorDrainOffsetV3 + pair[0])
	}
	c.constant(actorReactorDrainOffsetV3+112, uint64(1)<<32|uint64(actorReactorInternalReadMaskV3))
	c.constant(actorReactorDrainOffsetV3+120, 2)
	c.publish(0, 2, 5)
	// The real issuer closes admission before any disarm/DEL/close syscall.
	c.localCall("owner_quiesce_shared")
	c.e.TestRaxRax()
	c.different("fatal")
	c.zeroWords(3, actorReactorTimerScratchV3, 4, "fatal")
	c.load32(7, 3, 76)
	c.e.MovEsiImm32(0)
	c.address(2, 3, actorReactorTimerScratchV3)
	c.e.Emit(0x45, 0x31, 0xd2)
	c.sites.TimerDisarmSyscallAt = c.rawSyscall(
		"__tetra_actor_reactor_timer_disarm_syscall_candidate_v3",
		286,
	)
	c.store(actorReactorDrainOffsetV3 + 56)
	c.expect(0, "fatal")
	for slot := 0; slot < 2; slot++ {
		c.load32(7, 3, 80)
		c.e.MovEsiImm32(2)
		c.load32(2, 3, 72+int32(slot*4))
		c.e.Emit(0x45, 0x31, 0xd2)
		name := "__tetra_actor_reactor_control_epoll_del_syscall_candidate_v3"
		if slot == 1 {
			name = "__tetra_actor_reactor_timer_epoll_del_syscall_candidate_v3"
		}
		at := c.rawSyscall(name, 233)
		c.store(actorReactorDrainOffsetV3 + 64 + int32(slot*8))
		c.expect(0, "fatal")
		if slot == 0 {
			c.sites.ControlEpollDelSyscallAt = at
		} else {
			c.sites.TimerEpollDelSyscallAt = at
		}
		c.e.XorEaxEax()
		c.put32(0, 14, int32(slot*64+20))
		c.put32(0, 14, int32(slot*64+40))
		c.cas(14, int32(slot*64), 0x100000012, 0x100000002, "fatal")
		c.cas(13, int32(slot*64), 0x100000002, 0x100000103, "fatal")
		c.cas(14, int32(slot*64), 0x100000002, 0x100000003, "fatal")
		c.load32(7, 3, 72+int32(slot*4))
		c.rawSyscall("", 3)
		c.store(actorReactorDrainOffsetV3 + 32 + int32(slot*8))
		c.e.MovRsiRax()
		// Every Linux close return revokes this generation. A nonzero result
		// retains the poisoned row/owner; it never retries the raw number.
		c.cas(13, int32(slot*64), 0x100000103, 0x100000104, "fatal")
		c.e.Emit(0x48, 0x89, 0xf0)
		c.expect(0, "fatal")
		c.address(7, 14, int32(slot*64+8))
		c.e.XorEaxEax()
		c.e.MovEcxImm32(7)
		c.e.Emit(0xf3, 0x48, 0xab)
		c.e.MovEaxImm32(^uint32(0))
		c.put32(0, 14, int32(slot*64+16))
		c.cas(14, int32(slot*64), 0x100000003, 0x200000000, "fatal")
		c.address(7, 13, int32(slot*64+8))
		c.e.XorEaxEax()
		c.e.MovEcxImm32(7)
		c.e.Emit(0xf3, 0x48, 0xab)
		c.e.MovEaxImm32(^uint32(0))
		c.put32(0, 13, int32(slot*64+8))
		c.cas(13, int32(slot*64), 0x100000104, 0x200000000, "fatal")
	}
	c.load32(7, 3, 80)
	c.rawSyscall("", 3)
	c.store(actorReactorDrainOffsetV3 + 48)
	c.expect(0, "fatal")
	c.constant(72, ^uint64(0))
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 3, 80)
	for offset := int32(40); offset <= 64; offset += 8 {
		c.constant(offset, 0)
	}
	c.requireClosedTables("fatal")
	c.publish(actorReactorDrainOffsetV3, 0, 2)
	c.publish(0, 5, 6)
	// This same authentic E8 now consumes only the actual completed drain
	// and publishes owner CLOSED4. It does not grant a join or reclamation.
	c.localCall("owner_quiesce_shared")
	c.e.TestRaxRax()
	c.different("fatal")
	c.publish(actorReactorChildExitV3, 0, 2)
	c.address(7, 3, 0)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.address(7, 3, actorReactorChildExitV3)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.MovEdiImm32(0)
	c.rawSyscall("__tetra_actor_reactor_child_exit_syscall_candidate_v3", 60)
	c.e.Emit(0x0f, 0x0b)
	c.mark("child_cold_park")
	c.sites.ColdParkRequestReloadCodeAt = len(c.e.Buf)
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(0, "child_cold_request_changed")
	c.address(7, 3, actorReactorDrainRequestV3)
	c.e.MovEsiImm32(128)
	c.e.MovEdxImm32(0)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.TestRaxRax()
	c.zero("child_cold_idle")
	c.expect(^uint64(10), "child_cold_eintr")
	c.jump("child_cold_idle")
	c.mark("child_cold_eintr")
	c.expect(^uint64(3), "fatal")
	c.jump("child_cold_idle")
	c.mark("child_cold_request_changed")
	c.ownWord(actorReactorDrainRequestV3)
	c.sites.ColdParkDrainCompareImmediateAt = len(c.e.Buf) + 2
	c.expect(1, "child_bind_wake_seen")
	c.sites.ColdParkDrainRedispatchJumpAt = len(c.e.Buf) + 1
	c.jump("child_cold_idle")
	c.mark("child_bind_wake_seen")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(2, "fatal")
	c.jump("child_cold_idle")
	c.mark("child_reader_bound_idle")
	c.ownWord(0)
	c.expect(4, "fatal")
	c.ownWord(actorReactorReaderOffsetV3)
	c.expect(2, "fatal")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(0, "child_bound_wake_recheck")
	c.jump("child_bound_park")
	c.mark("child_bound_wake_recheck")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(2, "fatal")
	c.mark("child_bound_park")
	// No mapping read is implemented here. The old READY/role/filter and
	// real full-runtime drain remain unavailable, so only private cold FD
	// ownership has been constructed. No service operation is fabricated.
	c.e.Emit(0xf3, 0x90)
	c.jump("child_reader_bound_idle")
	c.sharedOwnerCall("owner_quiesce_shared", actorReactorOwnerQuiesceV3,
		"__tetra_actor_reactor_deadline_owner_quiesce_return_candidate_v3", &c.sites.OwnerQuiesceCallAt)
}

func (c *actorReactorNativeCodeV3) startupDrain() {
	c.function(ActorReactorStartupDrainSymbolV3, 1)
	c.sites.StartupDrainContinuationImmediateAt = c.continuationGate(
		ActorReactorStartupDrainSymbolV3,
		"startup_drain_pre_refused",
	)
	c.begin()
	c.requireCaptured("startup_drain_refused", false, 96)
	c.requireIssuer("startup_drain_refused")
	c.ownWord(0)
	c.expect(2, "startup_drain_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "startup_drain_refused")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "startup_drain_refused")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("startup_drain_refused")
	c.requireCaptured("startup_drain_refused", false, 96)
	c.publish(actorReactorDrainRequestV3, 0, 1)
	c.address(7, 3, actorReactorDrainRequestV3)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.mark("startup_drain_poll")
	c.ownWord(0)
	c.expect(6, "startup_drain_pending")
	c.ownWord(actorReactorChildExitV3)
	c.expect(2, "startup_drain_exit_pending")
	c.requireNativeRange("startup_drain_refused", "startup_drain_range")
	c.requireDrainRecord("startup_drain_refused")
	c.requireClosedTables("startup_drain_refused")
	c.ownerSource()
	c.load(0, 5, 0)
	c.expect(0x100000004, "startup_drain_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "startup_drain_refused")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "startup_drain_refused")
	c.e.XorEaxEax()
	c.end()
	c.mark("startup_drain_pending")
	c.ownWord(0)
	c.expect(2, "startup_drain_phase5")
	c.e.MovEdxImm32(2)
	c.jump("startup_drain_wait_source")
	c.mark("startup_drain_phase5")
	c.ownWord(0)
	c.expect(5, "startup_drain_refused")
	c.e.MovEdxImm32(5)
	c.mark("startup_drain_wait_source")
	c.address(7, 3, 0)
	c.jump("startup_drain_wait")
	c.mark("startup_drain_exit_pending")
	c.ownWord(actorReactorChildExitV3)
	c.expect(0, "startup_drain_refused")
	c.address(7, 3, actorReactorChildExitV3)
	c.e.MovEdxImm32(0)
	c.mark("startup_drain_wait")
	c.e.MovEsiImm32(128)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.TestRaxRax()
	c.zero("startup_drain_poll")
	c.expect(^uint64(10), "startup_drain_wait_eintr")
	c.jump("startup_drain_poll")
	c.mark("startup_drain_wait_eintr")
	c.expect(^uint64(3), "startup_drain_refused")
	c.jump("startup_drain_poll")
	c.mark("startup_drain_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("startup_drain_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

// Retained-main startup join has a real FUTEX_WAIT0 site and actual native
// zero observations. It never reads the six child mappings. It requires the
// complete native drain and owner retirement before actual Memory reclaim;
// clearTID, a shutdown flag or stack join alone cannot grant child abort.
func (c *actorReactorNativeCodeV3) startupJoin() {
	c.function(ActorReactorStartupJoinSymbolV3, 1)
	c.sites.StartupJoinContinuationImmediateAt = c.continuationGate(
		ActorReactorStartupJoinSymbolV3,
		"join_pre_refused",
	)
	c.begin()
	c.requireCaptured("join_refused", false, 96)
	c.requireIssuer("join_refused")
	c.ownWord(0)
	c.expect(6, "join_refused")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(3, "join_refused")
	c.ownWord(actorReactorChildProofV3)
	c.expect(2, "join_refused")
	c.ownWord(actorReactorChildExitV3)
	c.expect(2, "join_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "join_refused")
	c.zeroWords(3, actorReactorStartupJoinedOffsetV3, 8, "join_refused")
	c.zeroWords(3, actorReactorJoinRecordV3, 128/8, "join_refused")
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}, {32, 168}} {
		c.ownWord(pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different("join_refused")
	}
	for offset := int32(40); offset <= 64; offset += 8 {
		c.ownWord(offset)
		c.expect(0, "join_refused")
	}
	c.ownWord(72)
	c.expect(^uint64(0), "join_refused")
	c.ownWord(80)
	c.expect(uint64(0x80800)<<32|uint64(^uint32(0)), "join_refused")
	c.ownWord(88)
	c.expect(uint64(actorReactorInternalReadMaskV3), "join_refused")
	c.zeroWords(3, 112, 2, "join_refused")
	c.ownWord(actorReactorDrainOffsetV3)
	c.expect(2, "join_refused")
	for offset := int32(32); offset <= 72; offset += 8 {
		c.ownWord(actorReactorDrainOffsetV3 + offset)
		c.expect(0, "join_refused")
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{80, 0x100000001}, {88, 0x100000002}, {96, 0x100000001}, {104, 0x100000002},
		{112, uint64(1)<<32 | uint64(actorReactorInternalReadMaskV3)}, {120, 2},
	} {
		c.ownWord(actorReactorDrainOffsetV3 + field.offset)
		c.expect(field.value, "join_refused")
	}
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}} {
		c.ownWord(actorReactorDrainOffsetV3 + pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different("join_refused")
	}
	c.ownWord(actorReactorCloneResultV3)
	c.e.TestRaxRax()
	c.branch("join_refused", c.e.JleRel32())
	for _, tid := range []int32{
		actorReactorParentTIDV3,
		actorReactorBoundTIDV3,
		actorReactorProofTIDV3,
	} {
		c.e.MovRsiRax()
		c.load32(0, 3, tid)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different("join_refused")
	}
	c.requireClosedTables("join_refused")
	c.ownWord(96)
	c.e.Emit(0x4c, 0x39, 0xe8)
	c.different("join_refused")
	c.ownWord(104)
	c.e.Emit(0x4c, 0x39, 0xf0)
	c.different("join_refused")
	c.publish(actorReactorCloneControlV3, 3, 4)
	c.address(0, 3, actorReactorChildTIDV3)
	c.store(actorReactorJoinRecordV3 + 8)
	c.load32(0, 3, actorReactorBoundTIDV3)
	c.put32(0, 3, actorReactorJoinRecordV3+16)
	c.constant(actorReactorJoinRecordV3+48, 2)
	c.constant(actorReactorJoinRecordV3+56, 4)
	c.ownWord(136)
	c.store(actorReactorJoinRecordV3 + 64)
	c.ownWord(144)
	c.store(actorReactorJoinRecordV3 + 72)
	c.ownWord(actorReactorLeaseCopyV3)
	c.store(actorReactorJoinRecordV3 + 80)
	c.constant(actorReactorJoinRecordV3+88, 270336)
	c.ownWord(actorReactorLeaseCopyV3 + 32)
	c.store(actorReactorJoinRecordV3 + 96)
	c.captureWord(56)
	c.store(actorReactorJoinRecordV3 + 104)
	c.ownWord(176)
	c.store(actorReactorJoinRecordV3 + 112)
	c.mark("native_join_wait")
	c.load32(0, 3, actorReactorChildTIDV3)
	c.store(actorReactorJoinRecordV3 + 40)
	c.e.TestRaxRax()
	c.zero("native_join_observed_zero")
	c.load32(2, 3, actorReactorBoundTIDV3)
	c.e.CmpRaxRdx()
	c.different("fatal")
	c.ownWord(actorReactorJoinRecordV3 + 32)
	c.e.AddRaxImm32(1)
	c.zero("fatal")
	c.store(actorReactorJoinRecordV3 + 32)
	c.address(7, 3, actorReactorChildTIDV3)
	c.e.MovEsiImm32(0)
	c.load32(2, 3, actorReactorBoundTIDV3)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.sites.JoinFutexSyscallAt = c.rawSyscall(ActorReactorJoinFutexSyscallSymbolV3, 202)
	c.store(actorReactorJoinRecordV3 + 24)
	c.e.TestRaxRax()
	c.zero("native_join_wait")
	c.expect(^uint64(10), "native_join_eintr")
	c.jump("native_join_wait")
	c.mark("native_join_eintr")
	c.expect(^uint64(3), "fatal")
	c.jump("native_join_wait")
	c.mark("native_join_observed_zero")
	c.ownWord(168)
	c.e.Emit(0x49, 0x89, 0xc6)
	c.load(0, 14, 0)
	c.e.MovRsiRax()
	c.ownWord(136)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("fatal")
	c.load(0, 14, 8)
	c.expect(0, "fatal")
	c.load(0, 14, 48)
	c.e.MovRsiRax()
	c.ownWord(144)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("fatal")
	c.e.MovEaxImm32(3)
	c.e.MovEcxImm32(4)
	c.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x8e)
	c.disp(56)
	c.different("fatal")
	c.e.XorEaxEax()
	for offset := int32(16); offset <= 48; offset += 8 {
		c.put(0, 14, offset)
	}
	c.sites.WorkerShadowCloseExpectedImmediateAt, c.sites.WorkerShadowClosePublicationImmediateAt,
		c.sites.WorkerShadowCloseCASAt = c.cas(14, 56, 4, 5, "fatal")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorJoinRecordV3, 0, 2)
	c.publish(actorReactorCloneControlV3, 4, 5)
	c.ownWord(152)
	c.store(actorReactorStartupJoinedOffsetV3 + 8)
	c.captureWord(56)
	c.store(actorReactorStartupJoinedOffsetV3 + 16)
	c.ownWord(136)
	c.store(actorReactorStartupJoinedOffsetV3 + 24)
	c.ownWord(144)
	c.store(actorReactorStartupJoinedOffsetV3 + 32)
	c.address(0, 3, actorReactorCloneOffsetV3)
	c.store(actorReactorStartupJoinedOffsetV3 + 40)
	c.address(0, 3, actorReactorDrainOffsetV3)
	c.store(actorReactorStartupJoinedOffsetV3 + 48)
	c.address(0, 3, actorReactorReaderOffsetV3)
	c.store(actorReactorStartupJoinedOffsetV3 + 56)
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorStartupJoinedOffsetV3, 0, 2)
	c.sites.OwnerRetireCallAt = c.ownerCall(actorReactorOwnerRetireV3,
		"__tetra_actor_reactor_deadline_owner_retire_return_candidate_v3", "join_refused")
	c.e.TestRaxRax()
	c.different("join_refused")
	reclaim := actorReactorStackReclaimV3
	if c.variant == actorReactorNativeProcessImageV4 {
		reclaim = actorReactorStackProcessImageReclaimV4
	}
	c.sites.ReclaimCallAt = c.memoryCall(reclaim,
		"__tetra_actor_reactor_stack_reclaim_return_v3", "join_refused")
	c.e.TestRaxRax()
	c.different("join_refused")
	c.e.XorEaxEax()
	c.end()
	c.mark("join_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("join_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

// BuildActorReactorFDOwnerNativeCandidateV3 is unselected. It owns the real
// issuance/charged-stack/clone3/pre-CALL/FD/hash/READ/drain/retained-join sites.
// Every external origin remains zero. Actual placement/accounting/entry and
// approved private-owner bindings must close before any positive execution.
// This constructor grants no Kernel READY or general terminal reclamation.
func BuildActorReactorFDOwnerNativeCandidateV3() (*tobj.Object, error) {
	object, _, err := buildActorReactorFDOwnerNativeCandidateV3()
	return object, err
}

func ActorReactorFDOwnerNativeCandidateSitesV3() (ActorReactorFDOwnerNativeSitesV3, error) {
	_, sites, err := buildActorReactorFDOwnerNativeCandidateV3()
	return sites, err
}

func buildActorReactorFDOwnerNativeCandidateV3() (
	*tobj.Object,
	ActorReactorFDOwnerNativeSitesV3,
	error,
) {
	return buildActorReactorFDOwnerNativeVariantV3(actorReactorNativeCompleteV3)
}

func buildActorReactorFDOwnerNativeVariantV3(
	variant actorReactorNativeVariantV3,
) (*tobj.Object, ActorReactorFDOwnerNativeSitesV3, error) {
	module := "__tetra_actor_reactor_fd_owner_native_candidate_v3"
	compilerVersion := "tetra-actor-reactor-fd-owner-native-candidate-v3"
	switch variant {
	case actorReactorNativeCompleteV3:
	case actorReactorNativeProcessImageV4:
		module = actorReactorProcessImageModuleV4
		compilerVersion = actorReactorProcessImageCompilerVersionV4
	default:
		return nil, ActorReactorFDOwnerNativeSitesV3{}, fmt.Errorf(
			"reactor native candidate: unknown closed constructor variant",
		)
	}
	if LinuxX64CloneFlagsV1 != 0x01bd0f00 || LinuxX64CloneArgsBytesV1 != 88 ||
		runtimeabi.WorkerShadowReactorRowV1 != 64 || runtimeabi.KernelAuxStackBytesV1 != 262144 ||
		runtimeabi.FdCapabilityCapacityV1 != 65536 || runtimeabi.ReactorRegistrationCapacityV1 != 65536 ||
		runtimeabi.FdCapabilityRecordBytesV1 != 64 || runtimeabi.ReactorRegistrationBytesV1 != 64 ||
		runtimeabi.FdAdmissionCapacityV1 != 256 || runtimeabi.FdAdmissionRecordBytesV1 != 128 ||
		runtimeabi.FdImportAuthorityCapacityV1 != 16 || runtimeabi.FdImportAuthorityBytesV1 != 128 ||
		actorReactorFDBSSBytesV3 != ActorReactorFDLogicalBytesV3 ||
		ActorReactorFDLogicalBytesV3+ActorReactorFDZeroTailBytesV3 != ActorReactorFDPhysicalBytesV3 {
		return nil, ActorReactorFDOwnerNativeSitesV3{}, fmt.Errorf(
			"reactor native candidate: frozen geometry changed",
		)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, ActorReactorFDOwnerNativeSitesV3{}, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             module,
		CompilerVersion:    compilerVersion,
		RequirementProfile: &profile,
		Data: make(
			[]byte,
			actorReactorFDDataBytesV3,
		),
		BSSBytes: ActorReactorFDPhysicalBytesV3,
		BSSAlign: 4096,
	}
	binary.LittleEndian.PutUint64(object.Data[136:144], actorReactorActivationSeedV3)
	binary.LittleEndian.PutUint64(object.Data[144:152], actorReactorContextSeedV3)
	c := &actorReactorNativeCodeV3{e: &x64.Emitter{}, object: object, variant: variant,
		labels: map[string]int{}, branches: map[string][]int{}}
	c.generation()
	c.start()
	c.firstChild()
	c.childFDPreparation()
	c.childColdLoopAndDrain()
	c.fdInterfaces()
	c.bindChildren()
	c.startupDrain()
	c.startupJoin()
	// Reader-bound/full-runtime shutdown is a distinct unavailable producer.
	for _, name := range []string{ActorReactorFDOwnerDrainSymbolV3, ActorReactorFDOwnerJoinSymbolV3} {
		c.function(name, 1)
		c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
		c.e.Ret()
	}
	c.mark("fatal")
	c.e.MovEdiImm32(70)
	c.e.MovEaxImm32(231)
	c.e.Syscall()
	c.e.Emit(0x0f, 0x0b)
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, c.sites, err
	}
	c.mark("owned_sha256")
	c.sites.OwnedSHA256CodeAt = len(c.e.Buf)
	c.e.Emit(sha...)
	c.sites.OwnedSHA256CodeEndAt = len(c.e.Buf)
	for name, branches := range c.branches {
		target, ok := c.labels[name]
		if !ok {
			return nil, c.sites, fmt.Errorf("reactor native candidate: missing label %s", name)
		}
		for _, at := range branches {
			if err := x64.PatchRel32(c.e.Buf, at, target); err != nil {
				return nil, c.sites, err
			}
		}
	}
	object.Code = c.e.Buf
	object.Symbols = append(
		object.Symbols,
		tobj.Symbol{Name: ActorReactorFDOwnerSourceSymbolV3, Section: tobj.SymbolSectionDataV1},
		tobj.Symbol{
			Name:    ActorReactorCloneSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorCloneOffsetV3,
		},
		tobj.Symbol{
			Name:    ActorReactorFDDrainSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorDrainOffsetV3,
		},
		tobj.Symbol{
			Name:    ActorReactorMappingReaderSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorReaderOffsetV3,
		},
		tobj.Symbol{
			Name:    ActorReactorStartupJoinedSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorStartupJoinedOffsetV3,
		},
	)
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, c.sites, err
	}
	return object, c.sites, nil
}

func ValidateActorReactorFDOwnerNativeCandidateV3(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("reactor native candidate is absent")
	}
	want, err := BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("reactor native candidate differs from closed constructor")
	}
	return nil
}
