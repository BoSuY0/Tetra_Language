package trustedunits

import (
	"encoding/binary"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (emitter *runtimeTrustedCoordinatorEmitterV1) buildStandaloneExternalEvidenceV1(
	profile uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.sub64Imm32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEvidenceStackBytesV1,
	)

	// Recompute the sealed full-capacity Plan digest. Keep the exact Plan
	// identity fields needed to replay the private freeze receipt.
	emitter.privilegedLEAV1(6, 0, 9, runtimeTrustedPlanLogicalBytesV1)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 5, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanLogicalBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 16, 1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 24, 1, e)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
		runtimeTrustedX64R11V1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 8)
	e.code = append(e.code, 0x83, 0xf8, 0x02) // cmp eax,2
	e.jb("fatal")
	e.code = append(e.code, 0x3d)
	e.code = binary.LittleEndian.AppendUint32(
		e.code,
		runtimeTrustedCoordinatorPlanEntryCapacityV1,
	)
	e.ja("fatal")
	x64.store32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEntryCountStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.mov32(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift32Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.add32Imm32(runtimeTrustedX64RDXV1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 12)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RCXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.store32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorSerializedBytesStackOffsetV1,
		runtimeTrustedX64RCXV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		runtimeTrustedX64R11V1,
		32,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedPlanLogicalBytesV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
	)

	// Bind the Plan to the exact immutable configuration, not to copied root
	// state or a caller-supplied union.
	emitter.privilegedLEAV1(2, 0, 2, 512)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		512,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)

	// The receipt is the only Memory-to-coordinator freeze handoff. Replay all
	// of its identity fields, and prove the still-unwritten evidence region and
	// its unaddressable page tail are zero before publication.
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidencePageBytesV1,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 8, 1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 16, 1, e)
	emitter.requireMemoryDwordEqualStackV1(
		24,
		runtimeTrustedCoordinatorEntryCountStackOffsetV1,
	)
	emitter.requireMemoryDwordEqualStackV1(
		28,
		runtimeTrustedCoordinatorSerializedBytesStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		32,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
		e,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)
	emitter.requireMemoryQwordEqualStackV1(
		96,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R11V1,
		104,
		runtimeTrustedPlanLogicalBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R11V1,
		112,
		runtimeTrustedPlanPageExtentV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 120, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 124, 0, e)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		(runtimeTrustedCoordinatorEvidencePageBytesV1-
			runtimeTrustedCoordinatorFreezeReceiptBytesV1)/8,
	)

	// The standalone profile has no external owner mappings. Its exact freeze
	// set therefore contains only the authenticated header and five zero slots.
	emitter.privilegedLEAV1(
		5,
		runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1,
		7,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
	)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.zeroQwordsV1(
		runtimeTrustedX64R8V1,
		runtimeTrustedCoordinatorFreezeSetBytesV1/8,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		8,
		runtimeTrustedCoordinatorFreezeSetHeaderBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 32, 1)
	emitter.copyZeroConfigurationMaskV1(
		runtimeTrustedConfigurationBoundMaskOffsetV1,
		runtimeTrustedX64R8V1,
		40,
	)
	emitter.copyZeroConfigurationMaskV1(
		runtimeTrustedConfigurationPresentMaskOffsetV1,
		runtimeTrustedX64R8V1,
		48,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 56, 0)
	emitter.copyConfigurationProfileV1(profile, runtimeTrustedX64R8V1, 60)
	emitter.copyConfigurationDigestV1(400, runtimeTrustedX64R8V1, 64)
	emitter.copyConfigurationDigestV1(208, runtimeTrustedX64R8V1, 96)
	emitter.copyConfigurationDigestV1(368, runtimeTrustedX64R8V1, 128)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		160,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)

	// Zero entries is the only valid standalone external plan. Its digest binds
	// the exact freeze set and remains immutable through process exit.
	emitter.privilegedLEAV1(
		5,
		runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1,
		7,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
	)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.zeroQwordsV1(
		runtimeTrustedX64R8V1,
		runtimeTrustedCoordinatorExternalPlanBytesV1/8,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 8, 0)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		runtimeTrustedCoordinatorExternalPlanEntryBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		32,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)

	emitter.publishAuthorityDigestV1(
		80,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.publishAuthorityDigestV1(
		112,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) verifyStandaloneExternalEvidenceV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
		e,
	)
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
		e,
	)

	// The logical evidence payload is sealed, and its page tail must still be
	// exact zero. Revalidate both authority bindings before FROZEN publication.
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidencePageBytesV1,
	)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
		(runtimeTrustedCoordinatorEvidencePageBytesV1-
			runtimeTrustedCoordinatorEvidenceLogicalBytesV1)/8,
	)
	emitter.requireAuthorityDigestV1(
		80,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.requireAuthorityDigestV1(
		112,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)

	// Scrub all pointer and digest temporaries before restoring the caller stack.
	emitter.zeroQwordsV1(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEvidenceStackBytesV1/8,
	)
	x64.add64Imm32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEvidenceStackBytesV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) sha256ToStackV1(
	base int,
	offset int,
	bytes uint32,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(runtimeTrustedX64RDIV1, base, offset)
	x64.mov32Imm(runtimeTrustedX64RSIV1, bytes)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, stackOffset)
	e.call("coordinator_sha256")
	e.code = append(e.code, 0x85, 0xc0) // test eax,eax
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) zeroQwordsV1(base, count int) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	x64.mov64(runtimeTrustedX64RDIV1, base)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, uint32(count))
	emitter.gate.code = append(emitter.gate.code, 0xf3, 0x48, 0xab) // rep stosq
	x64.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireZeroQwordsV1(
	base int,
	offset int,
	count int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(runtimeTrustedX64RDIV1, base, offset)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, uint32(count))
	e.code = append(e.code, 0xf3, 0x48, 0xaf) // repe scasq
	e.jne("fatal")
	x64.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireMemoryDwordEqualStackV1(
	memoryOffset int,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, memoryOffset)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, stackOffset)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireMemoryQwordEqualStackV1(
	memoryOffset int,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, memoryOffset)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, stackOffset)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) copyZeroConfigurationMaskV1(
	configurationOffset uint64,
	destinationBase int,
	destinationOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(2, configurationOffset, 1, 8)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	x64.store64(destinationBase, destinationOffset, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) copyConfigurationProfileV1(
	profile uint32,
	destinationBase int,
	destinationOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(2, 432, 1, 4)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, profile, e)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x64.store32(destinationBase, destinationOffset, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) copyConfigurationDigestV1(
	configurationOffset uint64,
	destinationBase int,
	destinationOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(2, configurationOffset, 1, 32)
	appendRuntimeTrustedRequireDigestNonzeroV1(x64, runtimeTrustedX64R11V1, 0, e)
	appendRuntimeTrustedCopy32V1(
		x64,
		destinationBase,
		destinationOffset,
		runtimeTrustedX64R11V1,
		0,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) publishAuthorityDigestV1(
	authorityOffset uint64,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, authorityOffset, 3, 32)
	for index := 0; index < 4; index++ {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, index*8)
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	}
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		stackOffset,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDigestV1(
	authorityOffset uint64,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, authorityOffset, 3, 32)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		stackOffset,
		e,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) replaceAuthorityDigestV1(
	authorityOffset uint64,
	expectedStackOffset int,
	desiredStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, authorityOffset, 3, 32)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		expectedStackOffset,
		e,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		desiredStackOffset,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityQwordV1(
	offset uint64,
	want uint64,
) {
	emitter.privilegedLEAV1(3, offset, 3, 8)
	appendRuntimeTrustedRequireQwordV1(
		runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate},
		runtimeTrustedX64R11V1,
		0,
		want,
		&emitter.gate,
	)
	runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}.xor32(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDwordV1(
	offset uint64,
	want uint32,
) {
	emitter.privilegedLEAV1(3, offset, 3, 4)
	appendRuntimeTrustedRequireDwordV1(
		runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate},
		runtimeTrustedX64R11V1,
		0,
		want,
		&emitter.gate,
	)
	runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}.xor32(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDigestPointerV1(
	pointerStackOffset int,
	digestStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		0,
		runtimeTrustedX64RSPV1,
		digestStackOffset,
		e,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityQwordPointerV1(
	pointerStackOffset int,
	want uint64,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 0, want, e)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDwordPointerV1(
	pointerStackOffset int,
	want uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 0, want, e)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) replaceAuthorityDigestPointerV1(
	pointerStackOffset int,
	expectedStackOffset int,
	desiredStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		0,
		runtimeTrustedX64RSPV1,
		expectedStackOffset,
		e,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R10V1,
		0,
		runtimeTrustedX64RSPV1,
		desiredStackOffset,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) authorityQwordCASPointerStackV1(
	pointerStackOffset int,
	expectedStackOffset int,
	desiredStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R11V1, e)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		expectedStackOffset,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		desiredStackOffset,
	)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		true,
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R10V1,
		0,
	)
	e.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityDwordPointerImm32V1(
	pointerStackOffset int,
	value uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R10V1, 0, value)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityDwordPointerStackV1(
	pointerStackOffset int,
	valueStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		valueStackOffset,
	)
	x64.store32(runtimeTrustedX64R10V1, 0, runtimeTrustedX64RAXV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) privilegedLEAV1(
	targetKind uint32,
	targetOffset uint64,
	accessClass uint32,
	accessBytes uint32,
) {
	instructionOffset := uint64(len(emitter.gate.code))
	emitter.gate.code = append(emitter.gate.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	emitter.sites = append(emitter.sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(emitter.sites)), PatchKind: RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 3,
		PatchWidth: 4, TargetKind: targetKind, TargetOffset: targetOffset,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	})
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireProfileFieldV1(
	offset uint64,
	want uint32,
) {
	emitter.privilegedLEAV1(1, offset, 1, 4)
	emitter.gate.code = append(emitter.gate.code, 0x41, 0x81, 0x3b)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, want)
	emitter.gate.jne("fatal")
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb) // xor r11,r11
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) authorityCASV1(expected, desired uint64) {
	if expected > uint64(^uint32(0)) || desired > uint64(^uint32(0)) {
		panic("runtime trusted coordinator lifecycle word exceeds imm32")
	}
	emitter.privilegedLEAV1(3, 0, 3, 8)
	emitter.gate.code = append(emitter.gate.code, 0xb8)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, uint32(expected))
	emitter.gate.code = append(emitter.gate.code, 0x41, 0xba)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, uint32(desired))
	emitter.gate.code = append(emitter.gate.code, 0xf0, 0x4d, 0x0f, 0xb1, 0x13)
	emitter.gate.jne("fatal")
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb) // xor r11,r11
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) authorityQwordCASV1(
	offset uint64,
	expected uint64,
	desired uint64,
) {
	emitter.privilegedLEAV1(3, offset, 3, 8)
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64RAXV1, expected)
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64R10V1, desired)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		true,
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R10V1,
		0,
	)
	emitter.gate.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeLastStatusV1() {
	emitter.privilegedLEAV1(3, 240, 3, 4)
	emitter.gate.code = append(emitter.gate.code, 0x45, 0x89, 0x23) // mov [r11],r12d
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) publishBootstrapIdentityV1(profile uint32) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	// The entry thread must be the process main thread in both v1 profiles.
	emitter.gate.code = append(emitter.gate.code, 0xb8, 39, 0, 0, 0) // SYS_getpid
	emitter.gate.code = append(emitter.gate.code, 0x0f, 0x05)
	emitter.gate.code = append(emitter.gate.code, 0x85, 0xc0) // test eax,eax
	emitter.gate.js("fatal")
	x64.mov32(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	emitter.gate.code = append(emitter.gate.code, 0xb8, 186, 0, 0, 0) // SYS_gettid
	emitter.gate.code = append(emitter.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	emitter.gate.jne("fatal")
	x64.mov32(runtimeTrustedX64R9V1, runtimeTrustedX64RAXV1)

	emitter.privilegedLEAV1(4, 0, 4, 192)
	emitter.requireZeroQwordsV1(runtimeTrustedX64R11V1, 0, 24)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 8, 3, 8)
	x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64R8V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.storeAuthorityQwordImm32V1(16, 192)
	emitter.storeAuthorityDwordImm32V1(24, profile)
	emitter.privilegedLEAV1(3, 28, 3, 4)
	x64.store32(runtimeTrustedX64R11V1, 0, runtimeTrustedX64R9V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	kernelMainHandle := uint32(0)
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		kernelMainHandle = 1
	}
	emitter.storeAuthorityQwordImm32V1(32, kernelMainHandle)
	emitter.storeAuthorityQwordImm32V1(40, 1)

	if profile == RuntimeTrustedProfileStandaloneV1 {
		return
	}

	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 4, 128)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 8, 1)
	x64.store32(runtimeTrustedX64R8V1, 16, runtimeTrustedX64R9V1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		20,
		RuntimeTrustedProfileKernelCombinedV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	for index, destination := range []int{32, 40, 48} {
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64R12V1,
			128+index*8,
		)
		x64.store64(runtimeTrustedX64R8V1, destination, runtimeTrustedX64RAXV1)
	}
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 56, 1)

	// Bind the identity to the exact immutable profile image.
	emitter.privilegedLEAV1(1, 0, 2, 256)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 256)
	emitter.privilegedLEAV1(4, 0, 4, 192)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 64)
	emitter.gate.call("coordinator_sha256")
	emitter.gate.code = append(emitter.gate.code, 0x85, 0xc0)
	emitter.gate.jne("fatal")

	emitter.privilegedLEAV1(4, 0, 4, 192)
	appendRuntimeTrustedStoreDigestValueV1(
		x64,
		runtimeTrustedX64R11V1,
		96,
		runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 128)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 128)
	emitter.gate.call("coordinator_sha256")
	emitter.gate.code = append(emitter.gate.code, 0x85, 0xc0)
	emitter.gate.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) verifyBootstrapHandoffV1() {
	emitter.privilegedLEAV1(4, 0, 4, 192)
	emitter.requireZeroQwordsV1(runtimeTrustedX64R11V1, 0, 24)
	runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}.xor32(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityQwordImm32V1(
	offset uint64,
	value uint32,
) {
	emitter.privilegedLEAV1(3, offset, 3, 8)
	emitter.gate.code = append(emitter.gate.code, 0x49, 0xc7, 0x03)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, value)
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityDwordImm32V1(
	offset uint64,
	value uint32,
) {
	emitter.privilegedLEAV1(3, offset, 3, 4)
	emitter.gate.code = append(emitter.gate.code, 0x41, 0xc7, 0x03)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, value)
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func appendRuntimeTrustedNeg64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
) {
	x64.rex(true, 0, 0, register)
	x64.gate.code = append(x64.gate.code, 0xf7)
	x64.modRM(3, 3, register)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) freezeCallV1() {
	instructionOffset := uint64(len(emitter.gate.code))
	emitter.gate.code = append(emitter.gate.code, 0xe8, 0, 0, 0, 0)
	emitter.sites = append(emitter.sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(emitter.sites)), PatchKind: RuntimeTrustedPatchCallV1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 1,
		PatchWidth: 4, TargetKind: 7,
		InstructionBytes: 5, DisplacementOffset: 1,
		AccessClass: 11,
	})
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) wholeVMASealV1(
	targetKind uint32,
	extent uint32,
) {
	emitter.privilegedLEAV1(targetKind, 0, 10, extent)
	emitter.gate.code = append(emitter.gate.code, 0x4c, 0x89, 0xdf) // mov rdi,r11
	emitter.gate.code = append(emitter.gate.code, 0xbe)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, extent)
	emitter.gate.code = append(emitter.gate.code, 0xba, 1, 0, 0, 0)
	emitter.gate.code = append(emitter.gate.code, 0xb8, 10, 0, 0, 0)
	emitter.gate.code = append(emitter.gate.code, 0x0f, 0x05)
	emitter.gate.code = append(emitter.gate.code, 0x48, 0x85, 0xc0)
	emitter.gate.jne("fatal")
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) providerCallV1(operation uint32) uint32 {
	emitter.gate.code = append(emitter.gate.code, 0xbf)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, operation)
	if operation == 2 {
		emitter.gate.code = append(emitter.gate.code, 0x31, 0xf6) // xor esi,esi
	}
	emitter.gate.code = append(emitter.gate.code, 0xe8)
	patchAt := uint32(len(emitter.gate.code))
	emitter.gate.code = append(emitter.gate.code, 0, 0, 0, 0)
	return patchAt
}
