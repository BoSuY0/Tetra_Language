// Package asyncauthorityabi holds the closed Package B terminal-join
// construction values. It is a leaf below execkernel and linkcore, so the
// linker can replay the join object without importing the execution kernel.
package asyncauthorityabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	TaskTerminalJoinV3Symbol        = runtimeabi.TaskTerminalJoinV3Symbol
	TaskTerminalFrozenGetV3Symbol   = runtimeabi.TaskTerminalFrozenGetV3Symbol
	TaskTerminalFrozenRecordBytesV3 = runtimeabi.TaskTerminalFrozenRecordBytesV3
	taskTerminalJoinStateBytesV3    = 2_624
	taskTerminalJoinRecordOffsetV3  = 64
	taskTerminalJoinCensusOffsetV3  = taskTerminalJoinRecordOffsetV3 +
		runtimeabi.TaskTerminalFrozenCensusOffsetV3
	taskTerminalJoinConstructOffsetV3 = taskTerminalJoinRecordOffsetV3 +
		runtimeabi.TaskTerminalFrozenConstructV3
	taskTerminalJoinProducerOffsetV3 = taskTerminalJoinRecordOffsetV3 +
		runtimeabi.TaskTerminalFrozenProducerOffsetV3
)

// These names are the operation-bound native ABI published by package A's
// immutable interface receipt. This package does not import A's Go source or
// accept an object, callback, copied record, digest, or ready flag as authority.
const (
	taskOwnerFinalizeV3       = "__tetra_task_owner_retained_finalize_v3"
	taskOwnerLeaseClaimV3     = "__tetra_task_owner_lease_claim_v3"
	taskOwnerScopeDrainV3     = "__tetra_task_owner_scope_drain_v3"
	taskOwnerWorkerJoinV3     = "__tetra_task_owner_worker_join_v3"
	taskOwnerDomainCloseV3    = "__tetra_task_owner_domain_close_v3"
	taskOwnerCensusGetV3      = "__tetra_task_owner_census_get_v3"
	taskOwnerConstructionV3   = "__tetra_task_owner_construction_get_v3"
	taskOwnerLeaseReleaseV3   = "__tetra_task_owner_lease_release_v3"
	taskTerminalProducerV4    = runtimeabi.TaskTerminalProducerV4Symbol
	taskTerminalProducerGetV4 = runtimeabi.TaskTerminalProducerFrozenGetV4Symbol
	taskTerminalRecordABIV3   = 3
	taskTerminalOperationMask = runtimeabi.TaskTerminalNativeOperationMaskV3
)

const (
	taskTerminalClaimOffsetV3 = 0
	taskTerminalPhaseOffsetV3 = 8
	taskTerminalTokenLowV3    = 16
	taskTerminalTokenHighV3   = 24
	taskTerminalEpochV3       = 32
	taskTerminalLastStatusV3  = 40
	taskTerminalPoisonedV3    = 48
	taskTerminalOperationV3   = 56
)

const (
	taskTerminalPhaseVirginV3 = iota
	taskTerminalPhaseFinalizedV3
	taskTerminalPhaseDrainedV3
	taskTerminalPhaseChildrenTerminalV3
	taskTerminalPhaseWorkerJoinedV3
	taskTerminalPhaseDomainClosedV3
	taskTerminalPhaseCensusFrozenV3
	taskTerminalPhaseFrozenV3
)

type taskTerminalLeaseStepV3 struct {
	operation    uint32
	target       string
	outputOffset int32
	nextPhase    uint64
}

// BuildTaskTerminalJoinObjectV3 emits a retained, no-argument native join.
// Its only positive authority is A's private operation-bound lease sequence.
// A failed operation releases its lease and can resume from the last completed
// phase. A failed lease release poisons the transaction and forbids a retry.
// The object is unselected and grants no final-image or source admission.
func BuildTaskTerminalJoinObjectV3() (*tobj.Object, error) {
	if taskTerminalJoinProducerOffsetV3+
		runtimeabi.TaskTerminalProducerRecordBytesV4+16 !=
		taskTerminalJoinStateBytesV3 ||
		taskTerminalJoinRecordOffsetV3+TaskTerminalFrozenRecordBytesV3 !=
			taskTerminalJoinStateBytesV3 ||
		taskTerminalPhaseFrozenV3 != runtimeabi.TaskTerminalNativeFrozenPhaseV3 {
		return nil, fmt.Errorf("Task terminal join v3: private layout changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_task_terminal_join_v3",
		CompilerVersion:    "tetra-task-terminal-join-v3",
		RequirementProfile: &profile,
		Data:               make([]byte, taskTerminalJoinStateBytesV3),
	}
	emitter := &taskTerminalJoinEmitterV3{
		e:      &x64.Emitter{},
		object: object,
		labels: make(map[string]int),
	}
	object.Symbols = append(object.Symbols, taskTerminalSymbolV3(
		TaskTerminalJoinV3Symbol,
		uint32(len(emitter.e.Buf)),
		0,
	))
	emitter.emitJoinV3()
	object.Symbols = append(object.Symbols, taskTerminalSymbolV3(
		TaskTerminalFrozenGetV3Symbol,
		uint32(len(emitter.e.Buf)),
		1,
	))
	emitter.emitGetterV3()
	if err := emitter.patchV3(); err != nil {
		return nil, err
	}
	object.Code = emitter.e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Task terminal join v3: %w", err)
	}
	return object, nil
}

func taskTerminalSymbolV3(name string, offset uint32, params int) tobj.Symbol {
	logical := fmt.Sprintf(
		"schema=tetra.task-terminal-join.endpoint.v3\n"+
			"target=linux-x64\nname=%s\nparams=%d\nreturns=1\n",
		name,
		params,
	)
	physical := logical + "abi=sysv-amd64\n"
	return tobj.Symbol{
		Name: name, Section: tobj.SymbolSectionCodeV1, Offset: offset,
		HasSignature: true, ParamSlots: params, ReturnSlots: 1,
		HasContractDigest: true, ContractDigest: sha256.Sum256([]byte(logical)),
		HasCallABIDigest: true, CallABIDigest: sha256.Sum256([]byte(physical)),
	}
}

// ValidateTaskTerminalJoinObjectV3 replays the complete source construction.
// Final placement, target bytes, and A's provider object remain C's proof.
func ValidateTaskTerminalJoinObjectV3(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Task terminal join v3: object is absent")
	}
	want, err := BuildTaskTerminalJoinObjectV3()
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
		return fmt.Errorf("Task terminal join v3: closed construction differs")
	}
	return nil
}

const (
	ttRAXV3 = 0
	ttRCXV3 = 1
	ttRDXV3 = 2
	ttRBXV3 = 3
	ttRSIV3 = 6
	ttRDIV3 = 7
	ttR8V3  = 8
	ttR9V3  = 9
)

type taskTerminalJoinBranchV3 struct {
	at    int
	label string
}

type taskTerminalJoinEmitterV3 struct {
	e        *x64.Emitter
	object   *tobj.Object
	labels   map[string]int
	branches []taskTerminalJoinBranchV3
}

func (a *taskTerminalJoinEmitterV3) u32V3(value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	a.e.Emit(raw[:]...)
}

func (a *taskTerminalJoinEmitterV3) memV3(
	op byte,
	reg int,
	base int,
	disp int32,
	wide bool,
) {
	rex := byte(0x40)
	if wide {
		rex |= 8
	}
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	if rex != 0x40 {
		a.e.Emit(rex)
	}
	a.e.Emit(op, byte(0x80|((reg&7)<<3)|(base&7)))
	if base&7 == 4 {
		a.e.Emit(0x24)
	}
	a.u32V3(uint32(disp))
}

func (a *taskTerminalJoinEmitterV3) loadV3(reg, base int, disp int32) {
	a.memV3(0x8b, reg, base, disp, true)
}

func (a *taskTerminalJoinEmitterV3) storeV3(base int, disp int32, reg int) {
	a.memV3(0x89, reg, base, disp, true)
}

func (a *taskTerminalJoinEmitterV3) leaV3(reg, base int, disp int32) {
	a.memV3(0x8d, reg, base, disp, true)
}

func (a *taskTerminalJoinEmitterV3) rrV3(op byte, dst, src int) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 4
	}
	if dst >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, op, byte(0xc0|((src&7)<<3)|(dst&7)))
}

func (a *taskTerminalJoinEmitterV3) movV3(dst, src int) {
	a.rrV3(0x89, dst, src)
}

func (a *taskTerminalJoinEmitterV3) testV3(reg int) {
	a.rrV3(0x85, reg, reg)
}

func (a *taskTerminalJoinEmitterV3) cmpV3(lhs, rhs int) {
	a.rrV3(0x39, lhs, rhs)
}

func (a *taskTerminalJoinEmitterV3) cmpImm8V3(reg int, value byte) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, 0x83, byte(0xf8|(reg&7)), value)
}

func (a *taskTerminalJoinEmitterV3) testImm32V3(reg int, value uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, 0xf7, byte(0xc0|(reg&7)))
	a.u32V3(value)
}

func (a *taskTerminalJoinEmitterV3) addImm32V3(reg int, value uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, 0x81, byte(0xc0|(reg&7)))
	a.u32V3(value)
}

func (a *taskTerminalJoinEmitterV3) immV3(reg int, value uint64) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, byte(0xb8|(reg&7)))
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	a.e.Emit(raw[:]...)
}

func (a *taskTerminalJoinEmitterV3) storeImmV3(offset int32, value uint64) {
	a.immV3(ttRAXV3, value)
	a.storeV3(ttRBXV3, offset, ttRAXV3)
}

func (a *taskTerminalJoinEmitterV3) dataV3(reg int) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(rex, 0x8d, byte(0x05|((reg&7)<<3)), 0, 0, 0, 0)
	a.object.Relocs = append(a.object.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(a.e.Buf) - 4),
	})
}

func (a *taskTerminalJoinEmitterV3) callV3(name string) {
	at := a.e.CallRel32()
	a.object.Relocs = append(a.object.Relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: name,
	})
}

func (a *taskTerminalJoinEmitterV3) labelV3(name string) {
	if _, duplicate := a.labels[name]; duplicate {
		panic("duplicate Task terminal join label: " + name)
	}
	a.labels[name] = len(a.e.Buf)
}

func (a *taskTerminalJoinEmitterV3) branchV3(kind, label string) {
	var at int
	switch kind {
	case "jmp":
		at = a.e.JmpRel32()
	case "je":
		at = a.e.JzRel32()
	case "jne":
		at = a.e.JnzRel32()
	case "jb":
		at = a.e.JbRel32()
	case "jbe":
		a.e.Emit(0x0f, 0x86, 0, 0, 0, 0)
		at = len(a.e.Buf) - 4
	case "jae":
		at = a.e.JaeRel32()
	default:
		panic("unknown Task terminal branch: " + kind)
	}
	a.branches = append(a.branches, taskTerminalJoinBranchV3{at: at, label: label})
}

func (a *taskTerminalJoinEmitterV3) patchV3() error {
	for _, branch := range a.branches {
		target, ok := a.labels[branch.label]
		if !ok {
			return fmt.Errorf("Task terminal join v3: label %q is absent", branch.label)
		}
		if err := x64.PatchRel32(a.e.Buf, branch.at, target); err != nil {
			return fmt.Errorf("Task terminal join v3: branch %q: %w", branch.label, err)
		}
	}
	return nil
}

func (a *taskTerminalJoinEmitterV3) releaseClaimV3() {
	// An aligned x86 store is release-ordered. No authority byte is published
	// before the phase and frozen record writes that precede this instruction.
	a.e.Emit(0x48, 0xc7, 0x83)
	a.u32V3(taskTerminalClaimOffsetV3)
	a.u32V3(0)
}

func (a *taskTerminalJoinEmitterV3) emitJoinV3() {
	e := a.e
	e.Emit(0x53) // push rbx; align the stack and retain private Data across calls
	a.dataV3(ttRBXV3)
	e.Emit(0x31, 0xc0) // expected claim = 0
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b)
	a.u32V3(taskTerminalClaimOffsetV3)
	a.branchV3("jne", "join_busy")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPoisonedV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_return_last")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPhaseOffsetV3)
	a.cmpImm8V3(ttRAXV3, taskTerminalPhaseFrozenV3)
	a.branchV3("jae", "join_stale_owned")
	a.cmpImm8V3(ttRAXV3, taskTerminalPhaseFinalizedV3)
	a.branchV3("jae", "join_after_finalize")
	a.callV3(taskOwnerFinalizeV3)
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_return_last")
	a.storeImmV3(taskTerminalPhaseOffsetV3, taskTerminalPhaseFinalizedV3)
	a.labelV3("join_after_finalize")

	steps := []taskTerminalLeaseStepV3{
		{1, taskOwnerScopeDrainV3, -1, taskTerminalPhaseDrainedV3},
	}
	for index, step := range steps {
		skip := fmt.Sprintf("join_after_step_%d", index+1)
		a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPhaseOffsetV3)
		a.cmpImm8V3(ttRAXV3, byte(step.nextPhase))
		a.branchV3("jae", skip)
		a.emitLeaseStepV3(step)
		a.labelV3(skip)
	}
	a.emitChildrenTerminalV3()
	steps = []taskTerminalLeaseStepV3{
		{2, taskOwnerWorkerJoinV3, -1, taskTerminalPhaseWorkerJoinedV3},
		{3, taskOwnerDomainCloseV3, -1, taskTerminalPhaseDomainClosedV3},
		{4, taskOwnerCensusGetV3, taskTerminalJoinCensusOffsetV3,
			taskTerminalPhaseCensusFrozenV3},
		{5, taskOwnerConstructionV3, taskTerminalJoinConstructOffsetV3,
			taskTerminalPhaseFrozenV3},
	}
	for index, step := range steps {
		skip := fmt.Sprintf("join_after_step_%d", index+2)
		a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPhaseOffsetV3)
		a.cmpImm8V3(ttRAXV3, byte(step.nextPhase))
		a.branchV3("jae", skip)
		a.emitLeaseStepV3(step)
		a.labelV3(skip)
	}
	a.requireNonzeroOutputV3(
		"join_census_nonzero",
		taskTerminalJoinCensusOffsetV3,
		runtimeabi.TaskTerminalOwnerCensusBytesV3,
	)
	a.requireNonzeroOutputV3(
		"join_construction_nonzero",
		taskTerminalJoinConstructOffsetV3,
		runtimeabi.TaskTerminalOwnerConstructBytesV3,
	)
	a.requireNonzeroOutputV3(
		"join_producer_nonzero",
		taskTerminalJoinProducerOffsetV3,
		runtimeabi.TaskTerminalProducerRecordBytesV4,
	)
	a.storeImmV3(
		taskTerminalJoinRecordOffsetV3,
		uint64(TaskTerminalFrozenRecordBytesV3)<<32|taskTerminalRecordABIV3,
	)
	a.storeImmV3(taskTerminalJoinRecordOffsetV3+8, taskTerminalPhaseFrozenV3)
	a.storeImmV3(taskTerminalJoinRecordOffsetV3+16, taskTerminalOperationMask)
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalEpochV3)
	a.storeV3(ttRBXV3, taskTerminalJoinRecordOffsetV3+24, ttRAXV3)
	a.storeImmV3(taskTerminalJoinStateBytesV3-16, 0)
	a.storeImmV3(taskTerminalJoinStateBytesV3-8, 0)
	a.storeImmV3(taskTerminalPhaseOffsetV3, taskTerminalPhaseFrozenV3)
	a.storeImmV3(taskTerminalLastStatusV3, 0)
	a.releaseClaimV3()
	e.Emit(0x31, 0xc0, 0x5b, 0xc3)

	a.labelV3("join_release_failed")
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.storeImmV3(taskTerminalPoisonedV3, 1)
	a.branchV3("jmp", "join_return_last")
	a.labelV3("join_return_last")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalLastStatusV3)
	a.releaseClaimV3()
	e.Emit(0x5b, 0xc3)
	a.labelV3("join_stale_owned")
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	a.releaseClaimV3()
	e.Emit(0x5b, 0xc3)
	a.labelV3("join_busy")
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	e.Emit(0x5b, 0xc3)
}

func (a *taskTerminalJoinEmitterV3) requireNonzeroOutputV3(
	label string,
	offset int32,
	bytes int,
) {
	a.leaV3(ttRDIV3, ttRBXV3, offset)
	a.e.Emit(0x31, 0xc0)
	a.e.MovEcxImm32(uint32(bytes / 8))
	a.e.Emit(0xfc, 0xf3, 0x48, 0xaf)
	a.branchV3("jne", label)
	a.e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.storeImmV3(taskTerminalPoisonedV3, 1)
	a.branchV3("jmp", "join_return_last")
	a.labelV3(label)
}

func (a *taskTerminalJoinEmitterV3) emitLeaseStepV3(step taskTerminalLeaseStepV3) {
	e := a.e
	e.MovEdiImm32(step.operation)
	a.callV3(taskOwnerLeaseClaimV3)
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_return_last")
	a.storeV3(ttRBXV3, taskTerminalTokenLowV3, ttRDXV3)
	a.storeV3(ttRBXV3, taskTerminalTokenHighV3, ttR8V3)
	a.storeV3(ttRBXV3, taskTerminalEpochV3, ttR9V3)
	a.storeImmV3(taskTerminalOperationV3, uint64(step.operation))
	a.loadV3(ttRDIV3, ttRBXV3, taskTerminalTokenLowV3)
	a.loadV3(ttRSIV3, ttRBXV3, taskTerminalTokenHighV3)
	a.loadV3(ttRDXV3, ttRBXV3, taskTerminalEpochV3)
	if step.outputOffset >= 0 {
		a.leaV3(ttRCXV3, ttRBXV3, step.outputOffset)
	}
	a.callV3(step.target)
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.loadV3(ttRDIV3, ttRBXV3, taskTerminalTokenLowV3)
	a.loadV3(ttRSIV3, ttRBXV3, taskTerminalTokenHighV3)
	a.loadV3(ttRDXV3, ttRBXV3, taskTerminalEpochV3)
	a.callV3(taskOwnerLeaseReleaseV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_release_failed")
	a.storeImmV3(taskTerminalTokenLowV3, 0)
	a.storeImmV3(taskTerminalTokenHighV3, 0)
	a.storeImmV3(taskTerminalOperationV3, 0)
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalLastStatusV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_return_last")
	a.storeImmV3(taskTerminalPhaseOffsetV3, step.nextPhase)
}

func (a *taskTerminalJoinEmitterV3) emitChildrenTerminalV3() {
	e := a.e
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPhaseOffsetV3)
	a.cmpImm8V3(ttRAXV3, taskTerminalPhaseChildrenTerminalV3)
	a.branchV3("jae", "join_after_children_terminal")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalOperationV3)
	a.testV3(ttRAXV3)
	a.branchV3("je", "join_children_claim")
	a.cmpImm8V3(ttRAXV3,
		byte(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	a.branchV3("je", "join_children_resume")
	e.MovEaxImm32(uint32(runtimeabi.TaskOwnerStatusCorruptV3))
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.storeImmV3(taskTerminalPoisonedV3, 1)
	a.branchV3("jmp", "join_return_last")

	a.labelV3("join_children_claim")
	e.MovEdiImm32(uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	a.callV3(taskOwnerLeaseClaimV3)
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_return_last")
	a.storeV3(ttRBXV3, taskTerminalTokenLowV3, ttRDXV3)
	a.storeV3(ttRBXV3, taskTerminalTokenHighV3, ttR8V3)
	a.storeV3(ttRBXV3, taskTerminalEpochV3, ttR9V3)
	a.storeImmV3(
		taskTerminalOperationV3,
		uint64(runtimeabi.TaskOwnerLeaseChildrenTerminalV3),
	)

	a.labelV3("join_children_resume")
	a.loadV3(ttRDIV3, ttRBXV3, taskTerminalTokenLowV3)
	a.loadV3(ttRSIV3, ttRBXV3, taskTerminalTokenHighV3)
	a.loadV3(ttRDXV3, ttRBXV3, taskTerminalEpochV3)
	a.callV3(taskTerminalProducerV4)
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.testV3(ttRAXV3)
	a.branchV3("je", "join_children_get")
	e.Emit(0x3d)
	a.u32V3(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	a.branchV3("je", "join_return_last")
	a.branchV3("jmp", "join_children_release")

	a.labelV3("join_children_get")
	a.leaV3(ttRDIV3, ttRBXV3, taskTerminalJoinProducerOffsetV3)
	a.callV3(taskTerminalProducerGetV4)
	a.storeV3(ttRBXV3, taskTerminalLastStatusV3, ttRAXV3)
	a.testV3(ttRAXV3)
	a.branchV3("je", "join_children_release")
	a.storeImmV3(taskTerminalPoisonedV3, 1)

	a.labelV3("join_children_release")
	a.loadV3(ttRDIV3, ttRBXV3, taskTerminalTokenLowV3)
	a.loadV3(ttRSIV3, ttRBXV3, taskTerminalTokenHighV3)
	a.loadV3(ttRDXV3, ttRBXV3, taskTerminalEpochV3)
	a.callV3(taskOwnerLeaseReleaseV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_release_failed")
	a.storeImmV3(taskTerminalTokenLowV3, 0)
	a.storeImmV3(taskTerminalTokenHighV3, 0)
	a.storeImmV3(taskTerminalOperationV3, 0)
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalLastStatusV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "join_return_last")

	a.storeImmV3(
		taskTerminalPhaseOffsetV3,
		taskTerminalPhaseChildrenTerminalV3,
	)

	a.labelV3("join_after_children_terminal")
}

func (a *taskTerminalJoinEmitterV3) emitGetterV3() {
	e := a.e
	e.Emit(0x53) // push rbx
	a.testV3(ttRDIV3)
	a.branchV3("je", "getter_stale")
	a.testImm32V3(ttRDIV3, 7)
	a.branchV3("jne", "getter_stale")
	a.movV3(ttRAXV3, ttRDIV3)
	a.addImm32V3(ttRAXV3, TaskTerminalFrozenRecordBytesV3)
	a.branchV3("jb", "getter_stale")
	a.dataV3(ttRBXV3)
	// Reject an output span that aliases any private transaction byte.
	a.leaV3(ttRDXV3, ttRBXV3, taskTerminalJoinStateBytesV3)
	a.cmpV3(ttRDIV3, ttRDXV3)
	a.branchV3("jae", "getter_disjoint")
	a.cmpV3(ttRAXV3, ttRBXV3)
	a.branchV3("jbe", "getter_disjoint")
	a.branchV3("jmp", "getter_stale")
	a.labelV3("getter_disjoint")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalClaimOffsetV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "getter_busy")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPoisonedV3)
	a.testV3(ttRAXV3)
	a.branchV3("jne", "getter_stale")
	a.loadV3(ttRAXV3, ttRBXV3, taskTerminalPhaseOffsetV3)
	a.cmpImm8V3(ttRAXV3, taskTerminalPhaseFrozenV3)
	a.branchV3("jne", "getter_stale")
	a.leaV3(ttRSIV3, ttRBXV3, taskTerminalJoinRecordOffsetV3)
	e.MovEcxImm32(TaskTerminalFrozenRecordBytesV3 / 8)
	e.Emit(0xfc, 0xf3, 0x48, 0xa5)
	e.Emit(0x31, 0xc0, 0x5b, 0xc3)
	a.labelV3("getter_busy")
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	e.Emit(0x5b, 0xc3)
	a.labelV3("getter_stale")
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	e.Emit(0x5b, 0xc3)
}
