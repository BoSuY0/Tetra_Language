package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	taskTerminalProducerClaimV4      = 0
	taskTerminalProducerPhaseV4      = 8
	taskTerminalProducerTokenLowV4   = 16
	taskTerminalProducerTokenHighV4  = 24
	taskTerminalProducerEpochV4      = 32
	taskTerminalProducerKindV4       = 40
	taskTerminalProducerStepV4       = 48
	taskTerminalProducerLastStatusV4 = 56

	taskTerminalProducerRecordOffsetV4 = 64
	taskTerminalProducerWorkingRowV4   = taskTerminalProducerRecordOffsetV4 +
		runtimeabi.TaskTerminalProducerRecordBytesV4
	taskTerminalProducerDigestV4 = taskTerminalProducerWorkingRowV4 +
		runtimeabi.TaskOwnerChildIdentityBytesV3
	taskTerminalProducerReceiptHashV4 = taskTerminalProducerDigestV4 + 32
	taskTerminalProducerStateBytesV4  = taskTerminalProducerReceiptHashV4 + 32
)

const (
	taskTerminalProducerPhaseVirginV4 = iota
	taskTerminalProducerPhaseActiveV4
	taskTerminalProducerPhaseFrozenV4
	taskTerminalProducerPhasePoisonedV4
)

const (
	taskTerminalProducerStepIdentityV4 = iota
	taskTerminalProducerStepPrepareV4
	taskTerminalProducerStepDigestV4
	taskTerminalProducerStepPreparedIdentityV4
	taskTerminalProducerStepUnmapV4
	taskTerminalProducerStepReleaseV4
	taskTerminalProducerStepFinalIdentityV4
)

type taskTerminalProducerCodeV4 struct {
	g      *runtimeTrustedGateEmitterV1
	relocs []tobj.Reloc
}

func (code *taskTerminalProducerCodeV4) x64V4() runtimeTrustedSHA256X64EmitterV1 {
	return runtimeTrustedSHA256X64EmitterV1{gate: code.g}
}

// BuildTaskTerminalProducerObjectV4 emits the production operation-6 owner.
// The entry accepts only A's lease token halves and epoch. It obtains every
// mapping tuple from A, and it owns receipt construction, unmap order, and the
// final immutable evidence copy. It is not selected by a runtime route here.
func BuildTaskTerminalProducerObjectV4() (*tobj.Object, error) {
	if taskTerminalProducerStateBytesV4%64 != 0 ||
		taskTerminalProducerRecordOffsetV4+
			runtimeabi.TaskTerminalProducerRecordBytesV4 !=
			taskTerminalProducerWorkingRowV4 ||
		runtimeabi.TaskTerminalProducerRecordDigestOffsetV4+32 !=
			runtimeabi.TaskTerminalProducerRecordBytesV4 {
		return nil, fmt.Errorf("Task terminal producer v4: private layout changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, err
	}
	code := &taskTerminalProducerCodeV4{
		g: &runtimeTrustedGateEmitterV1{labels: make(map[string]int)},
	}
	producerOffset := len(code.g.code)
	code.emitProducerV4()
	getterOffset := len(code.g.code)
	code.emitGetterV4()
	shaCode, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		return nil, err
	}
	code.g.label("task_terminal_producer_sha_v4")
	code.g.code = append(code.g.code, shaCode...)
	if err := code.g.patch(); err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_task_terminal_producer_v4",
		CompilerVersion:    "tetra-task-terminal-producer-v4",
		RequirementProfile: &profile,
		Code:               code.g.code,
		Data:               make([]byte, taskTerminalProducerStateBytesV4),
		Symbols: []tobj.Symbol{
			taskTerminalProducerSymbolV4(
				runtimeabi.TaskTerminalProducerV4Symbol,
				uint32(producerOffset),
				3,
			),
			taskTerminalProducerSymbolV4(
				runtimeabi.TaskTerminalProducerFrozenGetV4Symbol,
				uint32(getterOffset),
				1,
			),
			{
				Name:    runtimeabi.TaskTerminalProducerStateV4Symbol,
				Section: tobj.SymbolSectionDataV1,
			},
		},
		Relocs: code.relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Task terminal producer v4: %w", err)
	}
	return object, nil
}

func taskTerminalProducerSymbolV4(name string, offset uint32, params int) tobj.Symbol {
	logical := fmt.Sprintf(
		"schema=tetra.task-terminal-producer.endpoint.v4\n"+
			"target=linux-x64\nname=%s\nparams=%d\nreturns=1\n",
		name,
		params,
	)
	physical := logical + "abi=sysv-amd64\n"
	return tobj.Symbol{
		Name:              name,
		Section:           tobj.SymbolSectionCodeV1,
		Offset:            offset,
		HasSignature:      true,
		ParamSlots:        params,
		ReturnSlots:       1,
		HasContractDigest: true,
		ContractDigest:    sha256.Sum256([]byte(logical)),
		HasCallABIDigest:  true,
		CallABIDigest:     sha256.Sum256([]byte(physical)),
	}
}

// ValidateTaskTerminalProducerObjectV4 replays every byte and relocation.
func ValidateTaskTerminalProducerObjectV4(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Task terminal producer v4: object is absent")
	}
	want, err := BuildTaskTerminalProducerObjectV4()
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
		return fmt.Errorf("Task terminal producer v4: closed construction differs")
	}
	return nil
}

func (code *taskTerminalProducerCodeV4) dataV4(register int) {
	x := code.x64V4()
	x.rex(true, register, 0, 5)
	code.g.code = append(code.g.code, 0x8d)
	x.modRM(0, register, 5)
	code.g.code = append(code.g.code, 0, 0, 0, 0)
	code.relocs = append(code.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32,
		At:   uint32(len(code.g.code) - 4),
		Name: runtimeabi.TaskTerminalProducerStateV4Symbol,
	})
}

func (code *taskTerminalProducerCodeV4) externalCallV4(name string) {
	code.g.code = append(code.g.code, 0xe8, 0, 0, 0, 0)
	code.relocs = append(code.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32,
		At:   uint32(len(code.g.code) - 4),
		Name: name,
	})
}

func taskTerminalProducerSaveV4(x runtimeTrustedSHA256X64EmitterV1) {
	for _, register := range []int{
		runtimeTrustedX64RBPV1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64R12V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R15V1,
	} {
		x.push(register)
	}
	x.sub64Imm32(runtimeTrustedX64RSPV1, 8)
}

func taskTerminalProducerReturnV4(x runtimeTrustedSHA256X64EmitterV1) {
	x.add64Imm32(runtimeTrustedX64RSPV1, 8)
	for _, register := range []int{
		runtimeTrustedX64R15V1,
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64RBPV1,
	} {
		x.pop(register)
	}
	x.gate.code = append(x.gate.code, 0xc3)
}

func (code *taskTerminalProducerCodeV4) storeImmediateV4(offset int, value uint64) {
	x := code.x64V4()
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, value)
	x.store64(runtimeTrustedX64RBXV1, offset, runtimeTrustedX64RAXV1)
}

func (code *taskTerminalProducerCodeV4) zeroV4(base, offset, size int) {
	x := code.x64V4()
	x.lea64(runtimeTrustedX64RDIV1, base, offset)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64RCXV1, uint32(size/8))
	code.g.code = append(code.g.code, 0xfc, 0xf3, 0x48, 0xab)
}

func (code *taskTerminalProducerCodeV4) copyV4(
	destinationBase, destinationOffset, sourceBase, sourceOffset, size int,
) {
	x := code.x64V4()
	x.lea64(runtimeTrustedX64RDIV1, destinationBase, destinationOffset)
	x.lea64(runtimeTrustedX64RSIV1, sourceBase, sourceOffset)
	x.mov32Imm(runtimeTrustedX64RCXV1, uint32(size/8))
	code.g.code = append(code.g.code, 0xfc, 0xf3, 0x48, 0xa5)
}

func (code *taskTerminalProducerCodeV4) compareImmediateV4(
	base, offset int,
	value uint64,
	failure string,
) {
	x := code.x64V4()
	x.load64(runtimeTrustedX64RAXV1, base, offset)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R10V1, value)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	code.g.jne(failure)
}

func (code *taskTerminalProducerCodeV4) compareImmediate32V4(
	base, offset int,
	value uint32,
	failure string,
) {
	x := code.x64V4()
	x.load32(runtimeTrustedX64RAXV1, base, offset)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R10V1, uint64(value))
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	code.g.jne(failure)
}

func (code *taskTerminalProducerCodeV4) compareMemoryV4(
	leftBase, leftOffset, rightBase, rightOffset int,
	failure string,
) {
	x := code.x64V4()
	x.load64(runtimeTrustedX64RAXV1, leftBase, leftOffset)
	x.load64(runtimeTrustedX64R10V1, rightBase, rightOffset)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	code.g.jne(failure)
}

func (code *taskTerminalProducerCodeV4) compareDigestLiteralV4(
	base, offset int,
	digest [32]byte,
	failure string,
) {
	for word := 0; word < 4; word++ {
		code.compareImmediateV4(
			base,
			offset+word*8,
			binary.LittleEndian.Uint64(digest[word*8:]),
			failure,
		)
	}
}

func (code *taskTerminalProducerCodeV4) requireZeroV4(
	base, first, end int,
	failure string,
) {
	for offset := first; offset < end; offset += 8 {
		code.compareImmediateV4(base, offset, 0, failure)
	}
}

func (code *taskTerminalProducerCodeV4) callOwnerV4(
	name string,
	kind uint32,
	outputOffset int,
	initial bool,
	success string,
) {
	x := code.x64V4()
	x.load64(runtimeTrustedX64RDIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerTokenLowV4)
	x.load64(runtimeTrustedX64RSIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerTokenHighV4)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerEpochV4)
	if kind != 0 {
		x.mov32Imm(runtimeTrustedX64RCXV1, kind)
	}
	if outputOffset >= 0 {
		x.lea64(runtimeTrustedX64R8V1, runtimeTrustedX64RBXV1, outputOffset)
	}
	code.externalCallV4(name)
	code.g.code = append(code.g.code, 0x48, 0x85, 0xc0)
	code.g.je(success)
	x.store64(runtimeTrustedX64RBXV1, taskTerminalProducerLastStatusV4,
		runtimeTrustedX64RAXV1)
	x.mov32(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x.cmp64Imm8(runtimeTrustedX64R10V1,
		byte(runtimeabi.MemoryRuntimeV2StatusBusy))
	if initial {
		code.g.jmp("producer_initial_refusal_v4")
	}
	code.g.je("producer_retry_v4")
	code.g.jmp("producer_poison_v4")
	code.g.label(success)
}

func (code *taskTerminalProducerCodeV4) validateInitialRowV4(
	base, rowOffset int,
	kind uint32,
) {
	code.validateCommonRowV4(
		base,
		rowOffset,
		kind,
		runtimeabi.MemoryActorChildRowInitializedV1,
	)
	code.requireZeroV4(
		base,
		rowOffset+runtimeabi.MemoryActorChildRowContentDigestOffsetV1,
		rowOffset+runtimeabi.MemoryActorChildRowContentDigestOffsetV1+32,
		"producer_corrupt_v4",
	)
	code.compareImmediateV4(
		base,
		rowOffset+runtimeabi.MemoryActorChildRowLifecycleGenerationV1,
		0,
		"producer_corrupt_v4",
	)
	code.requireZeroV4(
		base,
		rowOffset+runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1,
		rowOffset+runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1+32,
		"producer_corrupt_v4",
	)
}

func (code *taskTerminalProducerCodeV4) validatePreparedRowV4(
	base, rowOffset int,
	kind uint32,
) {
	code.validateCommonRowV4(
		base,
		rowOffset,
		kind,
		runtimeabi.MemoryActorChildRowPreparedV1,
	)
	x := code.x64V4()
	x.load64(
		runtimeTrustedX64RAXV1,
		base,
		rowOffset+runtimeabi.MemoryActorChildRowContentDigestOffsetV1,
	)
	for word := 1; word < 4; word++ {
		x.load64(
			runtimeTrustedX64R10V1,
			base,
			rowOffset+runtimeabi.MemoryActorChildRowContentDigestOffsetV1+word*8,
		)
		appendRuntimeTrustedOr64V1(x, runtimeTrustedX64RAXV1,
			runtimeTrustedX64R10V1)
	}
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	code.g.je("producer_corrupt_v4")
	code.compareImmediateV4(
		base,
		rowOffset+runtimeabi.MemoryActorChildRowLifecycleGenerationV1,
		1,
		"producer_corrupt_v4",
	)
	code.requireZeroV4(
		base,
		rowOffset+runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1,
		rowOffset+runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1+32,
		"producer_corrupt_v4",
	)
}

func (code *taskTerminalProducerCodeV4) validateRowTransitionV4(
	previousOffset, currentOffset int,
) {
	for offset := 8; offset < runtimeabi.MemoryActorChildRowContentDigestOffsetV1; offset += 8 {
		code.compareMemoryV4(
			runtimeTrustedX64RBXV1,
			currentOffset+offset,
			runtimeTrustedX64RBXV1,
			previousOffset+offset,
			"producer_corrupt_v4",
		)
	}
}

func (code *taskTerminalProducerCodeV4) validateCommonRowV4(
	base, rowOffset int,
	kind uint32,
	state runtimeabi.MemoryActorChildRowStateV1,
) {
	descriptor, ok := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKindV1(kind),
	)
	if !ok {
		panic("Task terminal producer child descriptor is absent")
	}
	expectedGeneration := uint64(1<<32) + uint64(kind)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{runtimeabi.MemoryActorChildRowStateOffsetV1, uint64(state)},
		{runtimeabi.MemoryActorChildRowOwnerGenerationV1, 1},
		{runtimeabi.MemoryActorChildRowMappingGenerationV1, expectedGeneration},
		{runtimeabi.MemoryActorChildRowExtentOffsetV1, descriptor.Extent},
		{runtimeabi.MemoryActorChildRowTokenOffsetV1,
			expectedGeneration<<3 | uint64(kind)},
	} {
		code.compareImmediateV4(
			base,
			rowOffset+field.offset,
			field.value,
			"producer_corrupt_v4",
		)
	}
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{runtimeabi.MemoryActorChildRowKindOffsetV1, kind},
		{runtimeabi.MemoryActorChildRowRankOffsetV1, descriptor.GroupRank},
		{runtimeabi.MemoryActorChildRowEntryKindOffsetV1,
			descriptor.EntryKind},
	} {
		code.compareImmediate32V4(
			base,
			rowOffset+field.offset,
			field.value,
			"producer_corrupt_v4",
		)
	}
	x := code.x64V4()
	for _, offset := range []int{
		runtimeabi.MemoryActorChildRowDomainOffsetV1,
		runtimeabi.MemoryActorChildRowAuthorityOffsetV1,
	} {
		x.load64(runtimeTrustedX64RAXV1, base, rowOffset+offset)
		appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
		code.g.je("producer_corrupt_v4")
	}
	x.load64(
		runtimeTrustedX64RAXV1,
		base,
		rowOffset+runtimeabi.MemoryActorChildRowBaseOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	code.g.je("producer_corrupt_v4")
	x.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x.groupImm32(true, 4, runtimeTrustedX64R10V1, 4_095)
	x.cmp64Imm8(runtimeTrustedX64R10V1, 0)
	code.g.jne("producer_corrupt_v4")
	code.validateRangeV4(rowOffset, kind)
	code.compareImmediate32V4(base, rowOffset+76, 0, "producer_corrupt_v4")
	code.requireZeroV4(base, rowOffset+184, rowOffset+192, "producer_corrupt_v4")
	code.compareDigestLiteralV4(
		base,
		rowOffset+runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
		descriptor.LayoutDigest,
		"producer_corrupt_v4",
	)
}

func (code *taskTerminalProducerCodeV4) validateRangeV4(
	rowOffset int,
	kind uint32,
) {
	x := code.x64V4()
	x.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBXV1,
		rowOffset+runtimeabi.MemoryActorChildRowBaseOffsetV1,
	)
	x.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RBXV1,
		rowOffset+runtimeabi.MemoryActorChildRowExtentOffsetV1,
	)
	appendRuntimeTrustedAdd64V1(
		x,
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RAXV1,
	)
	code.g.jb("producer_corrupt_v4")
	for prior := uint32(1); prior < kind; prior++ {
		priorOffset := taskTerminalProducerRecordOffsetV4 +
			runtimeabi.TaskTerminalProducerRowsOffsetV4 +
			int(prior-1)*runtimeabi.TaskOwnerChildIdentityBytesV3
		x.load64(
			runtimeTrustedX64R8V1,
			runtimeTrustedX64RBXV1,
			priorOffset+runtimeabi.MemoryActorChildRowBaseOffsetV1,
		)
		x.load64(
			runtimeTrustedX64R9V1,
			runtimeTrustedX64RBXV1,
			priorOffset+runtimeabi.MemoryActorChildRowExtentOffsetV1,
		)
		appendRuntimeTrustedAdd64V1(
			x,
			runtimeTrustedX64R9V1,
			runtimeTrustedX64R8V1,
		)
		code.g.jb("producer_corrupt_v4")
		disjoint := fmt.Sprintf(
			"producer_range_%d_disjoint_v4",
			len(code.g.code),
		)
		appendRuntimeTrustedCmp64V1(
			x,
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64R9V1,
		)
		code.branchV4(0x83, disjoint)
		appendRuntimeTrustedCmp64V1(
			x,
			runtimeTrustedX64R8V1,
			runtimeTrustedX64R10V1,
		)
		code.branchV4(0x83, disjoint)
		code.g.jmp("producer_corrupt_v4")
		code.g.label(disjoint)
	}
}

func (code *taskTerminalProducerCodeV4) bindLedgerV4(rowOffset int, first bool) {
	if first {
		code.copyV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerRecordOffsetV4+40,
			runtimeTrustedX64RBXV1,
			rowOffset+runtimeabi.MemoryActorChildRowDomainOffsetV1,
			16,
		)
		return
	}
	for _, field := range []struct{ row, header int }{
		{runtimeabi.MemoryActorChildRowDomainOffsetV1, 40},
		{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, 48},
	} {
		code.compareMemoryV4(
			runtimeTrustedX64RBXV1,
			rowOffset+field.row,
			runtimeTrustedX64RBXV1,
			taskTerminalProducerRecordOffsetV4+field.header,
			"producer_corrupt_v4",
		)
	}
}

func (code *taskTerminalProducerCodeV4) buildReceiptV4(
	rowOffset, receiptOffset int,
) {
	code.zeroV4(runtimeTrustedX64RBXV1, receiptOffset,
		runtimeabi.MemoryActorChildReceiptBytesV1)
	code.storeImmediateAtBaseV4(
		runtimeTrustedX64RBXV1,
		receiptOffset,
		uint64(runtimeabi.MemoryActorChildReceiptBytesV1)<<32|1,
	)
	for _, field := range []struct{ receipt, row, size int }{
		{8, runtimeabi.MemoryActorChildRowRankOffsetV1, 8},
		{16, runtimeabi.MemoryActorChildRowLifecycleGenerationV1, 8},
		{24, runtimeabi.MemoryActorChildRowMappingGenerationV1, 8},
		{32, runtimeabi.MemoryActorChildRowBaseOffsetV1, 8},
		{40, runtimeabi.MemoryActorChildRowExtentOffsetV1, 8},
		{48, runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1, 32},
		{80, runtimeabi.MemoryActorChildRowContentDigestOffsetV1, 32},
	} {
		code.copyV4(
			runtimeTrustedX64RBXV1,
			receiptOffset+field.receipt,
			runtimeTrustedX64RBXV1,
			rowOffset+field.row,
			field.size,
		)
	}
	code.storeImmediateAtBaseV4(
		runtimeTrustedX64RBXV1,
		receiptOffset+120,
		uint64(2)<<32,
	)
}

func (code *taskTerminalProducerCodeV4) storeImmediateAtBaseV4(
	base, offset int,
	value uint64,
) {
	x := code.x64V4()
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, value)
	x.store64(base, offset, runtimeTrustedX64RAXV1)
}

func (code *taskTerminalProducerCodeV4) validateFinalRowV4(
	preparedOffset int,
	kind uint32,
) {
	code.validateCommonRowV4(
		runtimeTrustedX64RBXV1,
		taskTerminalProducerWorkingRowV4,
		kind,
		runtimeabi.MemoryActorChildRowChargeReleasedV1,
	)
	for offset := 8; offset < runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1; offset += 8 {
		code.compareMemoryV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerWorkingRowV4+offset,
			runtimeTrustedX64RBXV1,
			preparedOffset+offset,
			"producer_corrupt_v4",
		)
	}
	for offset := 0; offset < 32; offset += 8 {
		code.compareMemoryV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerWorkingRowV4+
				runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1+offset,
			runtimeTrustedX64RBXV1,
			taskTerminalProducerReceiptHashV4+offset,
			"producer_corrupt_v4",
		)
	}
}

func (code *taskTerminalProducerCodeV4) emitProducerV4() {
	x, g := code.x64V4(), code.g
	taskTerminalProducerSaveV4(x)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RDIV1)
	x.mov64(runtimeTrustedX64R13V1, runtimeTrustedX64RSIV1)
	x.mov64(runtimeTrustedX64R14V1, runtimeTrustedX64RDXV1)
	code.dataV4(runtimeTrustedX64RBXV1)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64RCXV1, 1)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x,
		true,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64RCXV1,
		taskTerminalProducerClaimV4,
	)
	g.jne("producer_busy_unowned_v4")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerPhaseV4)
	x.cmp64Imm8(runtimeTrustedX64RAXV1, taskTerminalProducerPhaseVirginV4)
	g.je("producer_begin_v4")
	x.cmp64Imm8(runtimeTrustedX64RAXV1, taskTerminalProducerPhaseActiveV4)
	g.je("producer_resume_v4")
	x.cmp64Imm8(runtimeTrustedX64RAXV1, taskTerminalProducerPhaseFrozenV4)
	g.je("producer_stale_v4")
	x.cmp64Imm8(runtimeTrustedX64RAXV1, taskTerminalProducerPhasePoisonedV4)
	g.je("producer_return_v4")
	g.jmp("producer_corrupt_v4")

	g.label("producer_begin_v4")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	appendRuntimeTrustedOr64V1(x, runtimeTrustedX64RAXV1,
		runtimeTrustedX64R13V1)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	g.je("producer_invalid_argument_v4")
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R14V1)
	g.je("producer_invalid_argument_v4")
	code.zeroV4(runtimeTrustedX64RBXV1, taskTerminalProducerRecordOffsetV4,
		runtimeabi.TaskTerminalProducerRecordBytesV4)
	x.store64(runtimeTrustedX64RBXV1, taskTerminalProducerTokenLowV4,
		runtimeTrustedX64R12V1)
	x.store64(runtimeTrustedX64RBXV1, taskTerminalProducerTokenHighV4,
		runtimeTrustedX64R13V1)
	x.store64(runtimeTrustedX64RBXV1, taskTerminalProducerEpochV4,
		runtimeTrustedX64R14V1)
	code.storeImmediateV4(taskTerminalProducerKindV4, 1)
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepIdentityV4)
	code.storeImmediateV4(taskTerminalProducerPhaseV4,
		taskTerminalProducerPhaseActiveV4)
	g.jmp("producer_dispatch_v4")

	g.label("producer_resume_v4")
	for _, field := range []struct {
		register int
		offset   int
	}{
		{runtimeTrustedX64R12V1, taskTerminalProducerTokenLowV4},
		{runtimeTrustedX64R13V1, taskTerminalProducerTokenHighV4},
		{runtimeTrustedX64R14V1, taskTerminalProducerEpochV4},
	} {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, field.offset)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, field.register)
		g.jne("producer_stale_v4")
	}
	g.jmp("producer_dispatch_v4")

	g.label("producer_dispatch_v4")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerKindV4)
	for kind := uint32(1); kind <= runtimeabi.TaskOwnerChildCountV3; kind++ {
		x.cmp64Imm8(runtimeTrustedX64RAXV1, byte(kind))
		g.je(fmt.Sprintf("producer_kind_%d_dispatch_v4", kind))
	}
	x.cmp64Imm8(runtimeTrustedX64RAXV1,
		byte(runtimeabi.TaskOwnerChildCountV3+1))
	g.je("producer_freeze_v4")
	g.jmp("producer_corrupt_v4")

	for kind := uint32(1); kind <= runtimeabi.TaskOwnerChildCountV3; kind++ {
		code.emitKindV4(kind)
	}

	g.label("producer_freeze_v4")
	code.compareImmediateV4(
		runtimeTrustedX64RBXV1,
		taskTerminalProducerStepV4,
		0,
		"producer_corrupt_v4",
	)
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildrenFreezeV3Symbol,
		0,
		-1,
		false,
		"producer_freeze_ok_v4",
	)
	code.storeImmediateAtBaseV4(
		runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4+8,
		runtimeabi.TaskTerminalProducerFrozenPhaseV4,
	)
	x.lea64(runtimeTrustedX64RDIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4+
			runtimeabi.TaskTerminalProducerReceiptsOffsetV4)
	x.mov32Imm(runtimeTrustedX64RSIV1,
		runtimeabi.TaskTerminalProducerReceiptsEndV4-
			runtimeabi.TaskTerminalProducerReceiptsOffsetV4)
	x.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4+
			runtimeabi.TaskTerminalProducerChainDigestOffsetV4)
	g.call("task_terminal_producer_sha_v4")
	x.lea64(runtimeTrustedX64RDIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4)
	x.mov32Imm(runtimeTrustedX64RSIV1,
		runtimeabi.TaskTerminalProducerRecordDigestOffsetV4)
	x.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4+
			runtimeabi.TaskTerminalProducerRecordDigestOffsetV4)
	g.call("task_terminal_producer_sha_v4")
	code.storeImmediateV4(taskTerminalProducerPhaseV4,
		taskTerminalProducerPhaseFrozenV4)
	code.storeImmediateV4(taskTerminalProducerLastStatusV4, 0)
	g.jmp("producer_return_v4")

	g.label("producer_invalid_argument_v4")
	code.storeImmediateV4(
		taskTerminalProducerLastStatusV4,
		uint64(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	g.jmp("producer_initial_refusal_v4")
	g.label("producer_stale_v4")
	code.storeImmediateV4(
		taskTerminalProducerLastStatusV4,
		uint64(runtimeabi.TaskOwnerStatusStaleLeaseV3),
	)
	g.jmp("producer_return_v4")
	g.label("producer_corrupt_v4")
	code.storeImmediateV4(
		taskTerminalProducerLastStatusV4,
		uint64(runtimeabi.TaskOwnerStatusCorruptV3),
	)
	g.label("producer_poison_v4")
	code.storeImmediateV4(taskTerminalProducerPhaseV4,
		taskTerminalProducerPhasePoisonedV4)
	g.jmp("producer_return_v4")
	g.label("producer_initial_refusal_v4")
	code.zeroV4(runtimeTrustedX64RBXV1, taskTerminalProducerRecordOffsetV4,
		runtimeabi.TaskTerminalProducerRecordBytesV4)
	for _, offset := range []int{
		taskTerminalProducerTokenLowV4,
		taskTerminalProducerTokenHighV4,
		taskTerminalProducerEpochV4,
		taskTerminalProducerKindV4,
		taskTerminalProducerStepV4,
		taskTerminalProducerPhaseV4,
	} {
		code.storeImmediateV4(offset, 0)
	}
	g.jmp("producer_return_v4")
	g.label("producer_retry_v4")
	g.label("producer_return_v4")
	code.storeImmediateV4(taskTerminalProducerClaimV4, 0)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerLastStatusV4)
	taskTerminalProducerReturnV4(x)
	g.label("producer_busy_unowned_v4")
	x.mov32Imm(runtimeTrustedX64RAXV1,
		uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	taskTerminalProducerReturnV4(x)
}

func (code *taskTerminalProducerCodeV4) emitKindV4(kind uint32) {
	x, g := code.x64V4(), code.g
	prefix := fmt.Sprintf("producer_kind_%d", kind)
	rowOffset := taskTerminalProducerRecordOffsetV4 +
		runtimeabi.TaskTerminalProducerRowsOffsetV4 +
		int(kind-1)*runtimeabi.TaskOwnerChildIdentityBytesV3
	receiptOffset := taskTerminalProducerRecordOffsetV4 +
		runtimeabi.TaskTerminalProducerReceiptsOffsetV4 +
		int(kind-1)*runtimeabi.MemoryActorChildReceiptBytesV1
	g.label(prefix + "_dispatch_v4")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerStepV4)
	for step := 0; step <= taskTerminalProducerStepFinalIdentityV4; step++ {
		x.cmp64Imm8(runtimeTrustedX64RAXV1, byte(step))
		g.je(fmt.Sprintf("%s_step_%d_v4", prefix, step))
	}
	g.jmp("producer_corrupt_v4")

	g.label(prefix + "_step_0_v4")
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildIdentityGetV3Symbol,
		kind,
		rowOffset,
		kind == 1,
		prefix+"_identity_ok_v4",
	)
	code.validateInitialRowV4(runtimeTrustedX64RBXV1, rowOffset, kind)
	code.bindLedgerV4(rowOffset, kind == 1)
	if kind == 1 {
		code.storeImmediateAtBaseV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerRecordOffsetV4,
			uint64(runtimeabi.TaskTerminalProducerRecordBytesV4)<<32|4,
		)
		code.storeImmediateAtBaseV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerRecordOffsetV4+16,
			uint64(runtimeabi.TaskOwnerLeaseChildrenTerminalV3),
		)
		code.copyV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerRecordOffsetV4+24,
			runtimeTrustedX64RBXV1,
			taskTerminalProducerEpochV4,
			8,
		)
		code.storeImmediateAtBaseV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerRecordOffsetV4+56,
			1,
		)
	}
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepPrepareV4)

	g.label(prefix + "_step_1_v4")
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildPrepareV3Symbol,
		kind,
		-1,
		false,
		prefix+"_prepare_ok_v4",
	)
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepDigestV4)

	g.label(prefix + "_step_2_v4")
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildDigestGetV3Symbol,
		kind,
		taskTerminalProducerDigestV4,
		false,
		prefix+"_digest_ok_v4",
	)
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepPreparedIdentityV4)

	g.label(prefix + "_step_3_v4")
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildIdentityGetV3Symbol,
		kind,
		taskTerminalProducerWorkingRowV4,
		false,
		prefix+"_prepared_identity_ok_v4",
	)
	code.validatePreparedRowV4(
		runtimeTrustedX64RBXV1,
		taskTerminalProducerWorkingRowV4,
		kind,
	)
	code.validateRowTransitionV4(rowOffset, taskTerminalProducerWorkingRowV4)
	for offset := 0; offset < 32; offset += 8 {
		code.compareMemoryV4(
			runtimeTrustedX64RBXV1,
			taskTerminalProducerWorkingRowV4+
				runtimeabi.MemoryActorChildRowContentDigestOffsetV1+offset,
			runtimeTrustedX64RBXV1,
			taskTerminalProducerDigestV4+offset,
			"producer_corrupt_v4",
		)
	}
	code.buildReceiptV4(taskTerminalProducerWorkingRowV4, receiptOffset)
	code.copyV4(
		runtimeTrustedX64RBXV1,
		rowOffset,
		runtimeTrustedX64RBXV1,
		taskTerminalProducerWorkingRowV4,
		runtimeabi.TaskOwnerChildIdentityBytesV3,
	)
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepUnmapV4)

	g.label(prefix + "_step_4_v4")
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildUnmapOnceV3Symbol,
		kind,
		-1,
		false,
		prefix+"_unmap_ok_v4",
	)
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepReleaseV4)

	g.label(prefix + "_step_5_v4")
	x.lea64(runtimeTrustedX64RDIV1, runtimeTrustedX64RBXV1, receiptOffset)
	x.mov32Imm(runtimeTrustedX64RSIV1,
		runtimeabi.MemoryActorChildReceiptBytesV1)
	x.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerReceiptHashV4)
	g.call("task_terminal_producer_sha_v4")
	code.callOwnerReleaseV4(kind, receiptOffset, prefix+"_release_ok_v4")
	code.storeImmediateV4(taskTerminalProducerStepV4,
		taskTerminalProducerStepFinalIdentityV4)

	g.label(prefix + "_step_6_v4")
	code.callOwnerV4(
		runtimeabi.TaskOwnerChildIdentityGetV3Symbol,
		kind,
		taskTerminalProducerWorkingRowV4,
		false,
		prefix+"_final_identity_ok_v4",
	)
	code.validateFinalRowV4(rowOffset, kind)
	code.copyV4(
		runtimeTrustedX64RBXV1,
		rowOffset,
		runtimeTrustedX64RBXV1,
		taskTerminalProducerWorkingRowV4,
		runtimeabi.TaskOwnerChildIdentityBytesV3,
	)
	code.storeImmediateAtBaseV4(
		runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4+32,
		uint64(1<<kind)-1,
	)
	code.storeImmediateV4(taskTerminalProducerKindV4, uint64(kind+1))
	code.storeImmediateV4(taskTerminalProducerStepV4, 0)
	g.jmp("producer_dispatch_v4")
}

func (code *taskTerminalProducerCodeV4) callOwnerReleaseV4(
	kind uint32,
	receiptOffset int,
	success string,
) {
	x, g := code.x64V4(), code.g
	x.load64(runtimeTrustedX64RDIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerTokenLowV4)
	x.load64(runtimeTrustedX64RSIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerTokenHighV4)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerEpochV4)
	x.mov32Imm(runtimeTrustedX64RCXV1, kind)
	x.lea64(runtimeTrustedX64R8V1, runtimeTrustedX64RBXV1, receiptOffset)
	x.lea64(runtimeTrustedX64R9V1, runtimeTrustedX64RBXV1,
		taskTerminalProducerReceiptHashV4)
	code.externalCallV4(runtimeabi.TaskOwnerChildReleaseV3Symbol)
	g.code = append(g.code, 0x48, 0x85, 0xc0)
	g.je(success)
	x.store64(runtimeTrustedX64RBXV1, taskTerminalProducerLastStatusV4,
		runtimeTrustedX64RAXV1)
	x.mov32(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x.cmp64Imm8(runtimeTrustedX64R10V1,
		byte(runtimeabi.MemoryRuntimeV2StatusBusy))
	g.je("producer_retry_v4")
	g.jmp("producer_poison_v4")
	g.label(success)
}

func (code *taskTerminalProducerCodeV4) emitGetterV4() {
	x, g := code.x64V4(), code.g
	x.push(runtimeTrustedX64RBXV1)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RDIV1)
	g.je("producer_getter_invalid_v4")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64RDIV1)
	x.groupImm32(true, 4, runtimeTrustedX64RAXV1, 7)
	x.cmp64Imm8(runtimeTrustedX64RAXV1, 0)
	g.jne("producer_getter_invalid_v4")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64RDIV1)
	x.add64Imm32(runtimeTrustedX64RAXV1,
		runtimeabi.TaskTerminalProducerRecordBytesV4)
	g.jb("producer_getter_invalid_v4")
	code.dataV4(runtimeTrustedX64RBXV1)
	x.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1)
	x.add64Imm32(runtimeTrustedX64RDXV1, taskTerminalProducerStateBytesV4)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RDIV1,
		runtimeTrustedX64RDXV1)
	code.branchV4(0x83, "producer_getter_disjoint_v4")
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBXV1)
	code.branchV4(0x86, "producer_getter_disjoint_v4")
	g.jmp("producer_getter_invalid_v4")
	g.label("producer_getter_disjoint_v4")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerClaimV4)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	g.jne("producer_getter_busy_v4")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerPhaseV4)
	x.cmp64Imm8(runtimeTrustedX64RAXV1, taskTerminalProducerPhaseFrozenV4)
	g.jne("producer_getter_state_v4")
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RBXV1,
		taskTerminalProducerRecordOffsetV4)
	x.mov32Imm(runtimeTrustedX64RCXV1,
		runtimeabi.TaskTerminalProducerRecordBytesV4/8)
	g.code = append(g.code, 0xfc, 0xf3, 0x48, 0xa5)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x.pop(runtimeTrustedX64RBXV1)
	g.code = append(g.code, 0xc3)
	g.label("producer_getter_busy_v4")
	x.mov32Imm(runtimeTrustedX64RAXV1,
		uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	x.pop(runtimeTrustedX64RBXV1)
	g.code = append(g.code, 0xc3)
	g.label("producer_getter_state_v4")
	x.mov32Imm(runtimeTrustedX64RAXV1,
		uint32(runtimeabi.TaskOwnerStatusInvalidStateV3))
	x.pop(runtimeTrustedX64RBXV1)
	g.code = append(g.code, 0xc3)
	g.label("producer_getter_invalid_v4")
	x.mov32Imm(runtimeTrustedX64RAXV1,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3))
	x.pop(runtimeTrustedX64RBXV1)
	g.code = append(g.code, 0xc3)
}

func (code *taskTerminalProducerCodeV4) branchV4(opcode byte, label string) {
	code.g.code = append(code.g.code, 0x0f, opcode, 0, 0, 0, 0)
	code.g.patches = append(code.g.patches, runtimeTrustedGatePatchV1{
		at:    len(code.g.code) - 4,
		label: label,
	})
}
