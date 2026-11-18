package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"strings"
)

const (
	TaskTerminalJoinV3Symbol      = "__tetra_task_terminal_join_v3"
	TaskTerminalFrozenGetV3Symbol = "__tetra_task_terminal_frozen_get_v3"

	TaskTerminalProducerV4Symbol          = "__tetra_task_terminal_producer_v4"
	TaskTerminalProducerFrozenGetV4Symbol = "__tetra_task_terminal_producer_frozen_get_v4"
	TaskTerminalProducerStateV4Symbol     = "__tetra_task_terminal_producer_state_v4"

	TaskTerminalProducerRecordBytesV4 = 2_048
	TaskTerminalProducerHeaderBytesV4 = 64
	TaskTerminalProducerRowsOffsetV4  = TaskTerminalProducerHeaderBytesV4
	TaskTerminalProducerRowsEndV4     = TaskTerminalProducerRowsOffsetV4 +
		TaskOwnerChildCountV3*TaskOwnerChildIdentityBytesV3
	TaskTerminalProducerReceiptsOffsetV4 = TaskTerminalProducerRowsEndV4
	TaskTerminalProducerReceiptsEndV4    = TaskTerminalProducerReceiptsOffsetV4 +
		TaskOwnerChildCountV3*MemoryActorChildReceiptBytesV1
	TaskTerminalProducerChainDigestOffsetV4  = TaskTerminalProducerReceiptsEndV4
	TaskTerminalProducerRecordDigestOffsetV4 = TaskTerminalProducerChainDigestOffsetV4 + 32
	TaskTerminalProducerFrozenPhaseV4        = 2

	TaskTerminalFrozenRecordBytesV3   = 2_560
	TaskTerminalFrozenHeaderBytesV3   = 32
	TaskTerminalOwnerCensusBytesV3    = 128
	TaskTerminalOwnerConstructBytesV3 = 336
	TaskTerminalFrozenCensusOffsetV3  = TaskTerminalFrozenHeaderBytesV3
	TaskTerminalFrozenCensusEndV3     = TaskTerminalFrozenCensusOffsetV3 +
		TaskTerminalOwnerCensusBytesV3
	TaskTerminalFrozenConstructV3 = TaskTerminalFrozenCensusOffsetV3 +
		TaskTerminalOwnerCensusBytesV3
	TaskTerminalFrozenConstructEndV3 = TaskTerminalFrozenConstructV3 +
		TaskTerminalOwnerConstructBytesV3
	TaskTerminalFrozenProducerOffsetV3 = TaskTerminalFrozenConstructEndV3
	TaskTerminalFrozenProducerEndV3    = TaskTerminalFrozenProducerOffsetV3 +
		TaskTerminalProducerRecordBytesV4
	TaskTerminalNativeFrozenPhaseV3   = 7
	TaskTerminalNativeOperationMaskV3 = TaskOwnerRequiredOperationMaskV3
	TaskTerminalGroupCountV3          = 6
	TaskTerminalInventoryBytesV3      = 128
	TaskTerminalCensusRecordBytesV3   = 128
	TaskTerminalUnmapReceiptBytesV3   = 128
	TaskTerminalGroupReceiptBytesV3   = 128
	TaskTerminalProofBytesV3          = 192
	TaskTerminalRawReceiptBytesV3     = 128
	TaskTerminalParentMappingBytesV3  = 3_670_016
	TaskTerminalFactoryImageMaxV3     = 270_008_512
	taskTerminalWireVersionV3         = 1
	taskTerminalOwnerClassV3          = uint32(MemrtExternalOwnerActorTaskV1)
	taskTerminalStateFrozenV3         = 1
	taskTerminalStateUnmappedV3       = 2
	taskTerminalInventorySealedV3     = 1
	taskTerminalInventoryUnmappedV3   = 2
	taskTerminalInventoryLogicalV3    = 4
	taskTerminalInventoryStaticV3     = 8
	taskTerminalCensusDomainV3        = "tetra.actor.census.v1\x00"
	taskTerminalInventoryLeafDomainV3 = "tetra.actor.inventory.leaf.v1\x00"
	taskTerminalInventoryNodeDomainV3 = "tetra.actor.inventory.node.v1\x00"
)

// TaskTerminalContractSetV3 is a replayed set of stage-1 successor identities.
// Its unexported seal prevents a caller from substituting digest labels.
type TaskTerminalContractSetV3 struct {
	catalogDigest   [32]byte
	groupContracts  [TaskTerminalGroupCountV3][32]byte
	actorLayout     [32]byte
	actorIntegrated [32]byte
	factoryContract [32]byte
	child           [TaskTerminalGroupCountV3]MemoryActorChildDescriptorV1
	seal            [32]byte
}

// TaskTerminalFrozenRecordV3 is the immutable copy produced by the native
// joined/drained/frozen getter. Parsing proves only canonical comparison data.
// It does not recreate the getter's lease, join, mapping, or syscall authority.
type TaskTerminalFrozenRecordV3 struct {
	wire [TaskTerminalFrozenRecordBytesV3]byte
	seal [32]byte
}

type TaskTerminalConstructionRecordV3 = [TaskTerminalOwnerConstructBytesV3]byte
type TaskTerminalProducerRowsV4 = [TaskOwnerChildCountV3][TaskOwnerChildIdentityBytesV3]byte
type TaskTerminalProducerReceiptsV4 = [TaskOwnerChildCountV3][MemoryActorChildReceiptBytesV1]byte

// TaskTerminalProducerRecordV4 is the producer's immutable native evidence.
// It contains all six final provider rows and their exact unmap receipts.
type TaskTerminalProducerRecordV4 struct {
	wire [TaskTerminalProducerRecordBytesV4]byte
	seal [32]byte
}

// ParseTaskTerminalFrozenRecordV3 validates the complete A/B terminal join.
// The native call sequence remains the authority for the recorded operations.
func ParseTaskTerminalFrozenRecordV3(
	wire []byte,
) (TaskTerminalFrozenRecordV3, error) {
	var result TaskTerminalFrozenRecordV3
	if len(wire) != TaskTerminalFrozenRecordBytesV3 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 3 ||
		binary.LittleEndian.Uint32(wire[4:8]) != TaskTerminalFrozenRecordBytesV3 ||
		binary.LittleEndian.Uint64(wire[8:16]) != TaskTerminalNativeFrozenPhaseV3 ||
		binary.LittleEndian.Uint64(wire[16:24]) != TaskTerminalNativeOperationMaskV3 ||
		binary.LittleEndian.Uint64(wire[24:32]) == 0 ||
		!taskTerminalZeroBytesV3(wire[TaskTerminalFrozenRecordBytesV3-16:]) {
		return result, fmt.Errorf("Task terminal v3: frozen native record differs")
	}
	census, err := ParseTaskOwnerCensusRecordV3(
		wire[TaskTerminalFrozenCensusOffsetV3:TaskTerminalFrozenCensusEndV3],
	)
	if err != nil {
		return result, err
	}
	construction, err := ParseTaskOwnerConstructionRecordV3(
		wire[TaskTerminalFrozenConstructV3:TaskTerminalFrozenConstructEndV3],
	)
	if err != nil {
		return result, err
	}
	producer, err := ParseTaskTerminalProducerRecordV4(
		wire[TaskTerminalFrozenProducerOffsetV3:TaskTerminalFrozenProducerEndV3],
	)
	if err != nil {
		return result, err
	}
	children := producer.ChildRowsV4()
	if err := ValidateTaskOwnerTerminalJoinV3(
		census.BytesV3(),
		construction.BytesV3(),
		children,
	); err != nil {
		return result, err
	}
	censusIdentity := census.IdentityV3()
	constructionIdentity := construction.IdentityV3()
	producerEpoch := producer.LeaseEpochV4()
	if producerEpoch > ^uint64(0)-3 || censusIdentity.LeaseEpoch != producerEpoch+3 ||
		constructionIdentity.LeaseEpoch != censusIdentity.LeaseEpoch+1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != constructionIdentity.LeaseEpoch {
		return result, fmt.Errorf("Task terminal v3: retained lease order differs")
	}
	copy(result.wire[:], wire)
	result.seal = taskTerminalOpaqueSealV3("native-frozen", [32]byte{}, wire)
	return result, nil
}

// ParseTaskTerminalProducerRecordV4 validates the producer's complete sealed
// record. It rejects a substituted row, ledger, receipt, order, or generation.
func ParseTaskTerminalProducerRecordV4(
	wire []byte,
) (TaskTerminalProducerRecordV4, error) {
	var result TaskTerminalProducerRecordV4
	if len(wire) != TaskTerminalProducerRecordBytesV4 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 4 ||
		binary.LittleEndian.Uint32(wire[4:8]) != TaskTerminalProducerRecordBytesV4 ||
		binary.LittleEndian.Uint64(wire[8:16]) != TaskTerminalProducerFrozenPhaseV4 ||
		binary.LittleEndian.Uint64(wire[16:24]) !=
			uint64(TaskOwnerLeaseChildrenTerminalV3) ||
		binary.LittleEndian.Uint64(wire[24:32]) == 0 ||
		binary.LittleEndian.Uint64(wire[32:40]) != MemoryActorChildRequiredMaskV1 ||
		binary.LittleEndian.Uint64(wire[40:48]) == 0 ||
		binary.LittleEndian.Uint64(wire[48:56]) == 0 ||
		binary.LittleEndian.Uint64(wire[56:64]) != 1 {
		return result, fmt.Errorf("Task terminal producer v4: header differs")
	}
	domain := binary.LittleEndian.Uint64(wire[40:48])
	authority := binary.LittleEndian.Uint64(wire[48:56])
	var identities [TaskOwnerChildCountV3]TaskOwnerChildIdentityV3
	for index := range identities {
		rowStart := TaskTerminalProducerRowsOffsetV4 +
			index*TaskOwnerChildIdentityBytesV3
		rowEnd := rowStart + TaskOwnerChildIdentityBytesV3
		kind := MemoryActorChildKindV1(index + 1)
		row, err := ParseTaskOwnerChildIdentityRecordV3(kind, wire[rowStart:rowEnd])
		if err != nil {
			return result, err
		}
		identity := row.IdentityV3()
		if identity.State != MemoryActorChildRowChargeReleasedV1 ||
			identity.Domain != domain || identity.Authority != authority ||
			identity.OwnerGeneration != 1 {
			return result, fmt.Errorf(
				"Task terminal producer v4: child %d ledger differs",
				kind,
			)
		}
		for prior := 0; prior < index; prior++ {
			if taskOwnerRangesOverlapV3(
				identity.Base,
				identity.Extent,
				identities[prior].Base,
				identities[prior].Extent,
			) {
				return result, fmt.Errorf(
					"Task terminal producer v4: child mappings overlap",
				)
			}
		}
		identities[index] = identity
		receiptStart := TaskTerminalProducerReceiptsOffsetV4 +
			index*MemoryActorChildReceiptBytesV1
		receiptEnd := receiptStart + MemoryActorChildReceiptBytesV1
		wantReceipt := taskOwnerChildReceiptV3(identity)
		if !bytes.Equal(wire[receiptStart:receiptEnd], wantReceipt[:]) ||
			sha256.Sum256(wantReceipt[:]) != identity.ReceiptDigest {
			return result, fmt.Errorf(
				"Task terminal producer v4: child %d receipt differs",
				kind,
			)
		}
	}
	wantChain := sha256.Sum256(
		wire[TaskTerminalProducerReceiptsOffsetV4:TaskTerminalProducerReceiptsEndV4],
	)
	wantRecord := sha256.Sum256(wire[:TaskTerminalProducerRecordDigestOffsetV4])
	if taskTerminalDigestAtV3(wire, TaskTerminalProducerChainDigestOffsetV4) !=
		wantChain ||
		taskTerminalDigestAtV3(wire, TaskTerminalProducerRecordDigestOffsetV4) !=
			wantRecord {
		return result, fmt.Errorf("Task terminal producer v4: digest differs")
	}
	copy(result.wire[:], wire)
	result.seal = taskTerminalOpaqueSealV3("native-producer", [32]byte{}, wire)
	return result, nil
}

func (record TaskTerminalProducerRecordV4) validV4() bool {
	parsed, err := ParseTaskTerminalProducerRecordV4(record.wire[:])
	return err == nil && parsed.seal == record.seal
}

func (record TaskTerminalProducerRecordV4) BytesV4() [TaskTerminalProducerRecordBytesV4]byte {
	if !record.validV4() {
		return [TaskTerminalProducerRecordBytesV4]byte{}
	}
	return record.wire
}

func (record TaskTerminalProducerRecordV4) LeaseEpochV4() uint64 {
	if !record.validV4() {
		return 0
	}
	return binary.LittleEndian.Uint64(record.wire[24:32])
}

func (record TaskTerminalProducerRecordV4) ChildRowsV4() TaskTerminalProducerRowsV4 {
	var result TaskTerminalProducerRowsV4
	if !record.validV4() {
		return result
	}
	for index := range result {
		start := TaskTerminalProducerRowsOffsetV4 + index*TaskOwnerChildIdentityBytesV3
		copy(result[index][:], record.wire[start:start+TaskOwnerChildIdentityBytesV3])
	}
	return result
}

func (record TaskTerminalProducerRecordV4) UnmapReceiptBytesV4() TaskTerminalProducerReceiptsV4 {
	var result TaskTerminalProducerReceiptsV4
	if !record.validV4() {
		return result
	}
	for index := range result {
		start := TaskTerminalProducerReceiptsOffsetV4 +
			index*MemoryActorChildReceiptBytesV1
		copy(result[index][:], record.wire[start:start+MemoryActorChildReceiptBytesV1])
	}
	return result
}

func (record TaskTerminalFrozenRecordV3) validV3() bool {
	parsed, err := ParseTaskTerminalFrozenRecordV3(record.wire[:])
	return err == nil && parsed.seal == record.seal
}

func (record TaskTerminalFrozenRecordV3) BytesV3() [TaskTerminalFrozenRecordBytesV3]byte {
	return record.wire
}

func (record TaskTerminalFrozenRecordV3) CensusBytesV3() [TaskTerminalOwnerCensusBytesV3]byte {
	var result [TaskTerminalOwnerCensusBytesV3]byte
	if record.validV3() {
		copy(
			result[:],
			record.wire[TaskTerminalFrozenCensusOffsetV3:TaskTerminalFrozenCensusEndV3],
		)
	}
	return result
}

func (record TaskTerminalFrozenRecordV3) ConstructionBytesV3() TaskTerminalConstructionRecordV3 {
	var result TaskTerminalConstructionRecordV3
	if record.validV3() {
		copy(
			result[:],
			record.wire[TaskTerminalFrozenConstructV3:TaskTerminalFrozenConstructEndV3],
		)
	}
	return result
}

func (record TaskTerminalFrozenRecordV3) CensusRecordV3() TaskOwnerCensusRecordV3 {
	if !record.validV3() {
		return TaskOwnerCensusRecordV3{}
	}
	parsed, _ := ParseTaskOwnerCensusRecordV3(
		record.wire[TaskTerminalFrozenCensusOffsetV3:TaskTerminalFrozenCensusEndV3],
	)
	return parsed
}

func (record TaskTerminalFrozenRecordV3) OwnerConstructionRecordV3() TaskOwnerConstructionRecordV3 {
	if !record.validV3() {
		return TaskOwnerConstructionRecordV3{}
	}
	parsed, _ := ParseTaskOwnerConstructionRecordV3(
		record.wire[TaskTerminalFrozenConstructV3:TaskTerminalFrozenConstructEndV3],
	)
	return parsed
}

func (record TaskTerminalFrozenRecordV3) ProducerRecordV4() TaskTerminalProducerRecordV4 {
	if !record.validV3() {
		return TaskTerminalProducerRecordV4{}
	}
	parsed, _ := ParseTaskTerminalProducerRecordV4(
		record.wire[TaskTerminalFrozenProducerOffsetV3:TaskTerminalFrozenProducerEndV3],
	)
	return parsed
}

func (record TaskTerminalFrozenRecordV3) DigestV3() [32]byte {
	if !record.validV3() {
		return [32]byte{}
	}
	return sha256.Sum256(record.wire[:])
}

// TaskTerminalInventoryEntryV3 is a canonical 128-byte inventory encoding.
// It is comparison data. It does not carry native mapping authority.
type TaskTerminalInventoryEntryV3 struct {
	wire [TaskTerminalInventoryBytesV3]byte
	seal [32]byte
}

// TaskTerminalCensusV3 is a completed canonical census-frame digest.
// The native producer must validate each terminal predicate before it hashes
// the matching record. This encoder alone is not terminal authority.
type TaskTerminalCensusV3 struct {
	rank              uint32
	entryKind         uint32
	recordCount       uint64
	sourceRecordBytes uint32
	mappingGeneration uint64
	layoutDigest      [32]byte
	digest            [32]byte
	seal              [32]byte
}

// TaskTerminalCensusBuilderV3 streams exact source records without retaining
// their potentially large or address-bearing bytes.
type TaskTerminalCensusBuilderV3 struct {
	contracts TaskTerminalContractSetV3
	census    TaskTerminalCensusV3
	hash      hash.Hash
	next      uint64
	finished  bool
}

// TaskTerminalUnmapReceiptV3 is the canonical receipt encoding written after
// one successful native unmap. The encoding does not prove that the syscall ran.
type TaskTerminalUnmapReceiptV3 struct {
	wire [TaskTerminalUnmapReceiptBytesV3]byte
	seal [32]byte
}

// TaskTerminalGroupReceiptV3 binds one exact inventory tree and group contract.
type TaskTerminalGroupReceiptV3 struct {
	receipt       MemrtTerminalChildReceiptV1
	inventoryRoot [32]byte
	seal          [32]byte
}

// TaskTerminalProofInputV3 names the frozen parent ACTOR_TASK mapping.
type TaskTerminalProofInputV3 struct {
	LifecycleGeneration  uint64
	MappingGeneration    uint64
	MappingBase          uint64
	MappingBytes         uint64
	MappingContentDigest [32]byte
}

// TaskTerminalReceiptChainV3 is the exact six-group Actor proof chain.
// Native ownership and the retained shutdown lease remain separate authority.
type TaskTerminalReceiptChainV3 struct {
	groups      [TaskTerminalGroupCountV3]TaskTerminalGroupReceiptV3
	proof       [TaskTerminalProofBytesV3]byte
	rawReceipt  [TaskTerminalRawReceiptBytesV3]byte
	proofDigest [32]byte
	seal        [32]byte
}

type TaskTerminalGroupReceiptsV3 = [TaskTerminalGroupCountV3]MemrtTerminalChildReceiptV1

type taskTerminalInventoryModeV3 uint32

const (
	taskTerminalModeSealedV3 taskTerminalInventoryModeV3 = iota + 1
	taskTerminalModeUnmapV3
	taskTerminalModeLogicalV3
	taskTerminalModeStaticV3
)

type taskTerminalEntrySpecV3 struct {
	mode              taskTerminalInventoryModeV3
	extent            uint64
	recordCount       uint64
	sourceRecordBytes uint32
}

var taskTerminalEntrySpecsV3 = [TaskTerminalGroupCountV3][]taskTerminalEntrySpecV3{
	{
		{mode: taskTerminalModeSealedV3, extent: TaskTerminalParentMappingBytesV3},
		{mode: taskTerminalModeUnmapV3, extent: 262_144},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 64},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 896},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 896},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 896},
		{mode: taskTerminalModeLogicalV3, recordCount: 1, sourceRecordBytes: 128},
	},
	{
		{mode: taskTerminalModeUnmapV3, extent: 46_153_728},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_097, sourceRecordBytes: 256},
		{mode: taskTerminalModeLogicalV3, recordCount: 131_104, sourceRecordBytes: 320},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 192},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_097, sourceRecordBytes: 576},
	},
	{
		{mode: taskTerminalModeUnmapV3, extent: 67_108_864},
		{mode: taskTerminalModeUnmapV3, extent: 16_777_216},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 128},
		{mode: taskTerminalModeLogicalV3, recordCount: 32_768, sourceRecordBytes: 128},
		{mode: taskTerminalModeLogicalV3, recordCount: 131_072, sourceRecordBytes: 128},
		{mode: taskTerminalModeLogicalV3, recordCount: 32_768, sourceRecordBytes: 128},
		{mode: taskTerminalModeLogicalV3, recordCount: 262_144, sourceRecordBytes: 32},
		{mode: taskTerminalModeLogicalV3, recordCount: 65_536, sourceRecordBytes: 64},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 192},
		{mode: taskTerminalModeLogicalV3, recordCount: 262_144, sourceRecordBytes: 64},
	},
	{
		{mode: taskTerminalModeLogicalV3, recordCount: 1, sourceRecordBytes: 128},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 192},
		{mode: taskTerminalModeLogicalV3, recordCount: 64, sourceRecordBytes: 192},
		{mode: taskTerminalModeLogicalV3, recordCount: 65_536, sourceRecordBytes: 8},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 16},
		{mode: taskTerminalModeLogicalV3, recordCount: 64, sourceRecordBytes: 192},
	},
	{
		{mode: taskTerminalModeUnmapV3, extent: 2_113_536},
		{mode: taskTerminalModeUnmapV3, extent: 548_864},
		{mode: taskTerminalModeLogicalV3, recordCount: 33_024, sourceRecordBytes: 64},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_097, sourceRecordBytes: 128},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_112, sourceRecordBytes: 4},
		{mode: taskTerminalModeLogicalV3, recordCount: 1, sourceRecordBytes: 4_096},
	},
	{
		{mode: taskTerminalModeStaticV3},
		{mode: taskTerminalModeLogicalV3, recordCount: 1_024, sourceRecordBytes: 256},
		{mode: taskTerminalModeLogicalV3, recordCount: 4_096, sourceRecordBytes: 256},
	},
}

// BuildTaskTerminalContractSetV3 derives every receipt digest from a verified
// stage-1 identity catalog. It does not accept caller-provided digest labels.
func BuildTaskTerminalContractSetV3(
	catalog *ActorTaskMemoryIdentityCatalogV2,
) (TaskTerminalContractSetV3, error) {
	var result TaskTerminalContractSetV3
	if err := catalog.VerifyV2(); err != nil {
		return result, err
	}
	for index, id := range [...]ActorTaskMemoryIdentityIDV2{
		ActorTaskMemoryTerminalCoreV2,
		ActorTaskMemoryTerminalScopeV2,
		ActorTaskMemoryTerminalRelationsV2,
		0,
		ActorTaskMemoryTerminalKernelScopeV2,
		ActorTaskMemoryTerminalFactoryV2,
	} {
		if id == 0 {
			continue
		}
		leaf, ok := catalog.LeafV2(id)
		if !ok || digestZeroTaskTerminalV3(leaf.SuccessorDigest) {
			return result, fmt.Errorf("Task terminal v3: group %d identity absent", index+1)
		}
		result.groupContracts[index] = leaf.SuccessorDigest
	}
	integrated, ok := catalog.LeafV2(ActorTaskMemoryIntegratedV2)
	if !ok || digestZeroTaskTerminalV3(integrated.SuccessorDigest) {
		return result, fmt.Errorf("Task terminal v3: integrated identity absent")
	}
	rank4, err := taskTerminalDigestLineV3(
		integrated.SuccessorPreimage,
		"terminal_group_kernel_actor_sha256=",
	)
	if err != nil {
		return result, err
	}
	result.groupContracts[3] = rank4
	factory, ok := catalog.LeafV2(ActorTaskMemoryFactoryV2)
	if !ok || digestZeroTaskTerminalV3(factory.SuccessorDigest) {
		return result, fmt.Errorf("Task terminal v3: factory identity absent")
	}
	shape, ok := MemoryTypedOwnerArenaDescriptorForClassV2(
		MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	if !ok || shape.ArenaBytes != TaskTerminalParentMappingBytesV3 ||
		shape.RowBytes != 896 || shape.RowCount != 4_096 ||
		digestZeroTaskTerminalV3(shape.LayoutDigest) {
		return result, fmt.Errorf("Task terminal v3: parent mapping identity differs")
	}
	for kind := 1; kind <= TaskTerminalGroupCountV3; kind++ {
		descriptor, present := MemoryActorChildDescriptorForKindV1(
			MemoryActorChildKindV1(kind),
		)
		if !present || descriptor.Extent == 0 ||
			digestZeroTaskTerminalV3(descriptor.LayoutDigest) {
			return result, fmt.Errorf("Task terminal v3: child %d identity absent", kind)
		}
		result.child[kind-1] = descriptor
	}
	result.catalogDigest = catalog.DigestV2()
	result.actorLayout = shape.LayoutDigest
	result.actorIntegrated = integrated.SuccessorDigest
	result.factoryContract = factory.SuccessorDigest
	result.seal = taskTerminalContractSealV3(result)
	if !result.validV3() {
		return TaskTerminalContractSetV3{}, fmt.Errorf("Task terminal v3: contract seal differs")
	}
	return result, nil
}

func taskTerminalDigestLineV3(preimage, prefix string) ([32]byte, error) {
	var result [32]byte
	var value string
	for _, line := range strings.Split(preimage, "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		if value != "" {
			return result, fmt.Errorf("Task terminal v3: repeated digest line %q", prefix)
		}
		value = strings.TrimPrefix(line, prefix)
	}
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != len(result) {
		return result, fmt.Errorf("Task terminal v3: digest line %q absent", prefix)
	}
	copy(result[:], raw)
	if digestZeroTaskTerminalV3(result) {
		return [32]byte{}, fmt.Errorf("Task terminal v3: digest line %q is zero", prefix)
	}
	return result, nil
}

func (contracts TaskTerminalContractSetV3) validV3() bool {
	if digestZeroTaskTerminalV3(contracts.catalogDigest) ||
		digestZeroTaskTerminalV3(contracts.actorLayout) ||
		digestZeroTaskTerminalV3(contracts.actorIntegrated) ||
		digestZeroTaskTerminalV3(contracts.factoryContract) {
		return false
	}
	for index, digest := range contracts.groupContracts {
		if digestZeroTaskTerminalV3(digest) || contracts.child[index].Kind == 0 ||
			contracts.child[index].Extent == 0 {
			return false
		}
	}
	return contracts.seal == taskTerminalContractSealV3(contracts)
}

func taskTerminalContractSealV3(contracts TaskTerminalContractSetV3) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-terminal.contract-set.v3\x00"))
	h.Write(contracts.catalogDigest[:])
	for _, digest := range contracts.groupContracts {
		h.Write(digest[:])
	}
	h.Write(contracts.actorLayout[:])
	h.Write(contracts.actorIntegrated[:])
	h.Write(contracts.factoryContract[:])
	for _, descriptor := range contracts.child {
		var scalar [24]byte
		binary.LittleEndian.PutUint32(scalar[0:4], uint32(descriptor.Kind))
		binary.LittleEndian.PutUint32(scalar[4:8], descriptor.GroupRank)
		binary.LittleEndian.PutUint32(scalar[8:12], descriptor.EntryKind)
		binary.LittleEndian.PutUint64(scalar[16:24], descriptor.Extent)
		h.Write(scalar[:])
		h.Write(descriptor.LayoutDigest[:])
	}
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskTerminalLookupEntrySpecV3(
	rank uint32,
	entryKind uint32,
) (taskTerminalEntrySpecV3, bool) {
	if rank == 0 || rank > TaskTerminalGroupCountV3 {
		return taskTerminalEntrySpecV3{}, false
	}
	entries := taskTerminalEntrySpecsV3[rank-1]
	if entryKind == 0 || int(entryKind) > len(entries) {
		return taskTerminalEntrySpecV3{}, false
	}
	return entries[entryKind-1], true
}

func taskTerminalExpectedLayoutV3(
	contracts TaskTerminalContractSetV3,
	rank uint32,
	entryKind uint32,
	mode taskTerminalInventoryModeV3,
) ([32]byte, bool) {
	if !contracts.validV3() {
		return [32]byte{}, false
	}
	switch mode {
	case taskTerminalModeLogicalV3:
		if rank >= 1 && rank <= TaskTerminalGroupCountV3 {
			return contracts.groupContracts[rank-1], true
		}
	case taskTerminalModeSealedV3:
		if rank == 1 && entryKind == 1 {
			return contracts.actorLayout, true
		}
	case taskTerminalModeStaticV3:
		if rank == 6 && entryKind == 1 {
			return contracts.factoryContract, true
		}
	case taskTerminalModeUnmapV3:
		kind, ok := taskTerminalUnmapChildKindV3(rank, entryKind)
		if ok {
			return contracts.child[kind-1].LayoutDigest, true
		}
	}
	return [32]byte{}, false
}

func taskTerminalUnmapChildKindV3(rank, entryKind uint32) (int, bool) {
	switch {
	case rank == 1 && entryKind == 2:
		return 1, true
	case rank == 2 && entryKind == 1:
		return 2, true
	case rank == 3 && entryKind == 1:
		return 3, true
	case rank == 3 && entryKind == 2:
		return 4, true
	case rank == 5 && entryKind == 1:
		return 5, true
	case rank == 5 && entryKind == 2:
		return 6, true
	default:
		return 0, false
	}
}

// BuildTaskTerminalUnmapReceiptV3 encodes one exact successful-unmap receipt.
// Only the retained native transaction may call this after its one raw syscall.
func BuildTaskTerminalUnmapReceiptV3(
	contracts TaskTerminalContractSetV3,
	rank uint32,
	entryKind uint32,
	lifecycleGeneration uint64,
	mappingGeneration uint64,
	originalBase uint64,
	originalExtent uint64,
	terminalContentDigest [32]byte,
) (TaskTerminalUnmapReceiptV3, error) {
	var result TaskTerminalUnmapReceiptV3
	spec, ok := taskTerminalLookupEntrySpecV3(rank, entryKind)
	layout, layoutOK := taskTerminalExpectedLayoutV3(
		contracts,
		rank,
		entryKind,
		taskTerminalModeUnmapV3,
	)
	if !ok || !layoutOK || spec.mode != taskTerminalModeUnmapV3 ||
		lifecycleGeneration != 1 || mappingGeneration == 0 ||
		originalBase == 0 || originalBase%4_096 != 0 ||
		originalExtent != spec.extent || originalExtent%4_096 != 0 ||
		digestZeroTaskTerminalV3(terminalContentDigest) {
		return result, fmt.Errorf("Task terminal v3: unmap receipt identity is invalid")
	}
	binary.LittleEndian.PutUint32(result.wire[0:4], taskTerminalWireVersionV3)
	binary.LittleEndian.PutUint32(result.wire[4:8], TaskTerminalUnmapReceiptBytesV3)
	binary.LittleEndian.PutUint32(result.wire[8:12], rank)
	binary.LittleEndian.PutUint32(result.wire[12:16], entryKind)
	binary.LittleEndian.PutUint64(result.wire[16:24], lifecycleGeneration)
	binary.LittleEndian.PutUint64(result.wire[24:32], mappingGeneration)
	binary.LittleEndian.PutUint64(result.wire[32:40], originalBase)
	binary.LittleEndian.PutUint64(result.wire[40:48], originalExtent)
	copy(result.wire[48:80], layout[:])
	copy(result.wire[80:112], terminalContentDigest[:])
	// Counts remain zero. Native code publishes UNMAPPED last.
	binary.LittleEndian.PutUint32(result.wire[124:128], taskTerminalStateUnmappedV3)
	result.seal = taskTerminalOpaqueSealV3("unmap", contracts.seal, result.wire[:])
	return result, nil
}

func (receipt TaskTerminalUnmapReceiptV3) validV3(
	contracts TaskTerminalContractSetV3,
) bool {
	if !contracts.validV3() ||
		receipt.seal != taskTerminalOpaqueSealV3("unmap", contracts.seal, receipt.wire[:]) {
		return false
	}
	rank := binary.LittleEndian.Uint32(receipt.wire[8:12])
	kind := binary.LittleEndian.Uint32(receipt.wire[12:16])
	want, err := BuildTaskTerminalUnmapReceiptV3(
		contracts,
		rank,
		kind,
		binary.LittleEndian.Uint64(receipt.wire[16:24]),
		binary.LittleEndian.Uint64(receipt.wire[24:32]),
		binary.LittleEndian.Uint64(receipt.wire[32:40]),
		binary.LittleEndian.Uint64(receipt.wire[40:48]),
		taskTerminalDigestAtV3(receipt.wire[:], 80),
	)
	return err == nil && want.wire == receipt.wire
}

func (receipt TaskTerminalUnmapReceiptV3) BytesV3() [TaskTerminalUnmapReceiptBytesV3]byte {
	return receipt.wire
}

// BuildTaskTerminalNativeUnmapEntriesV3 binds the pure inventory encoders to
// the six receipts emitted by the authenticated native producer.
func BuildTaskTerminalNativeUnmapEntriesV3(
	contracts TaskTerminalContractSetV3,
	producer TaskTerminalProducerRecordV4,
) ([TaskTerminalGroupCountV3]TaskTerminalInventoryEntryV3, error) {
	var result [TaskTerminalGroupCountV3]TaskTerminalInventoryEntryV3
	if !contracts.validV3() || !producer.validV4() {
		return result, fmt.Errorf("Task terminal v3: native producer evidence is invalid")
	}
	rows := producer.ChildRowsV4()
	rawReceipts := producer.UnmapReceiptBytesV4()
	for index := range rows {
		kind := MemoryActorChildKindV1(index + 1)
		parsed, err := ParseTaskOwnerChildIdentityRecordV3(kind, rows[index][:])
		if err != nil {
			return result, err
		}
		identity := parsed.IdentityV3()
		receipt, err := BuildTaskTerminalUnmapReceiptV3(
			contracts,
			identity.Rank,
			identity.EntryKind,
			identity.LifecycleGeneration,
			identity.MappingGeneration,
			identity.Base,
			identity.Extent,
			identity.ContentDigest,
		)
		if err != nil {
			return result, err
		}
		if receipt.wire != rawReceipts[index] {
			return result, fmt.Errorf(
				"Task terminal v3: native child %d receipt differs",
				kind,
			)
		}
		result[index], err = BuildTaskTerminalUnmapEntryV3(contracts, receipt)
		if err != nil {
			return [TaskTerminalGroupCountV3]TaskTerminalInventoryEntryV3{}, err
		}
	}
	return result, nil
}

// BuildTaskTerminalNativeReceiptChainV3 binds every unmap inventory slot to
// the authenticated producer in the exact A/B frozen transaction. The other
// inventory slots must already carry their closed census or mapping evidence.
func BuildTaskTerminalNativeReceiptChainV3(
	contracts TaskTerminalContractSetV3,
	terminal TaskTerminalFrozenRecordV3,
	input TaskTerminalProofInputV3,
	inventories [TaskTerminalGroupCountV3][]TaskTerminalInventoryEntryV3,
) (TaskTerminalReceiptChainV3, error) {
	var result TaskTerminalReceiptChainV3
	if !contracts.validV3() || !terminal.validV3() {
		return result, fmt.Errorf("Task terminal v3: native terminal evidence is invalid")
	}
	construction := terminal.OwnerConstructionRecordV3().IdentityV3()
	if input.MappingGeneration != construction.MappingGeneration ||
		input.MappingBase != construction.MappingBase ||
		input.MappingBytes != construction.MappingBytes {
		return result, fmt.Errorf("Task terminal v3: parent construction differs")
	}
	if len(inventories[0]) == 0 {
		return result, fmt.Errorf("Task terminal v3: parent mapping inventory is absent")
	}
	parent := inventories[0][0]
	if !parent.validV3(contracts) ||
		binary.LittleEndian.Uint32(parent.wire[20:24]) !=
			taskTerminalInventorySealedV3 ||
		binary.LittleEndian.Uint64(parent.wire[24:32]) != input.MappingGeneration ||
		binary.LittleEndian.Uint64(parent.wire[32:40]) != input.MappingBase ||
		binary.LittleEndian.Uint64(parent.wire[40:48]) != input.MappingBytes ||
		taskTerminalDigestAtV3(parent.wire[:], 80) != input.MappingContentDigest {
		return result, fmt.Errorf("Task terminal v3: parent mapping inventory differs")
	}
	native, err := BuildTaskTerminalNativeUnmapEntriesV3(
		contracts,
		terminal.ProducerRecordV4(),
	)
	if err != nil {
		return result, err
	}
	var groups [TaskTerminalGroupCountV3]TaskTerminalGroupReceiptV3
	for rankIndex := range inventories {
		rank := uint32(rankIndex + 1)
		for entryIndex := range inventories[rankIndex] {
			kind, unmap := taskTerminalUnmapChildKindV3(
				rank,
				uint32(entryIndex+1),
			)
			if unmap && inventories[rankIndex][entryIndex].wire !=
				native[kind-1].wire {
				return result, fmt.Errorf(
					"Task terminal v3: native unmap inventory %d/%d differs",
					rank,
					entryIndex+1,
				)
			}
		}
		groups[rankIndex], err = BuildTaskTerminalGroupReceiptV3(
			contracts,
			rank,
			1,
			construction.MappingGeneration,
			inventories[rankIndex],
		)
		if err != nil {
			return TaskTerminalReceiptChainV3{}, err
		}
	}
	return BuildTaskTerminalReceiptChainV3(contracts, input, groups)
}

// ValidateTaskTerminalNativeReceiptChainV3 replays the native unmap join and
// the six inventory roots before it accepts the external proof DAG.
func ValidateTaskTerminalNativeReceiptChainV3(
	contracts TaskTerminalContractSetV3,
	terminal TaskTerminalFrozenRecordV3,
	inventories [TaskTerminalGroupCountV3][]TaskTerminalInventoryEntryV3,
	chain TaskTerminalReceiptChainV3,
) error {
	if err := ValidateTaskTerminalReceiptChainV3(contracts, chain); err != nil {
		return err
	}
	proof, err := taskTerminalProofFromWireV3(chain.proof[:])
	if err != nil {
		return err
	}
	input := TaskTerminalProofInputV3{
		LifecycleGeneration:  proof.LifecycleGeneration,
		MappingGeneration:    proof.MappingGeneration,
		MappingBase:          proof.MappingBase,
		MappingBytes:         proof.MappingBytes,
		MappingContentDigest: proof.MappingContentDigest,
	}
	want, err := BuildTaskTerminalNativeReceiptChainV3(
		contracts,
		terminal,
		input,
		inventories,
	)
	if err != nil {
		return err
	}
	if want.seal != chain.seal {
		return fmt.Errorf("Task terminal v3: native receipt chain differs")
	}
	return nil
}

// BeginTaskTerminalCensusV3 starts the canonical frame for one logical row.
func BeginTaskTerminalCensusV3(
	contracts TaskTerminalContractSetV3,
	rank uint32,
	entryKind uint32,
	mappingGeneration uint64,
) (*TaskTerminalCensusBuilderV3, error) {
	spec, ok := taskTerminalLookupEntrySpecV3(rank, entryKind)
	layout, layoutOK := taskTerminalExpectedLayoutV3(
		contracts,
		rank,
		entryKind,
		taskTerminalModeLogicalV3,
	)
	if !ok || !layoutOK || spec.mode != taskTerminalModeLogicalV3 ||
		mappingGeneration == 0 {
		return nil, fmt.Errorf("Task terminal v3: logical census identity is invalid")
	}
	builder := &TaskTerminalCensusBuilderV3{
		contracts: contracts,
		hash:      sha256.New(),
		census: TaskTerminalCensusV3{
			rank:              rank,
			entryKind:         entryKind,
			recordCount:       spec.recordCount,
			sourceRecordBytes: spec.sourceRecordBytes,
			mappingGeneration: mappingGeneration,
			layoutDigest:      layout,
		},
	}
	builder.hash.Write([]byte(taskTerminalCensusDomainV3))
	var scalar [16]byte
	binary.LittleEndian.PutUint32(scalar[0:4], rank)
	binary.LittleEndian.PutUint32(scalar[4:8], entryKind)
	binary.LittleEndian.PutUint64(scalar[8:16], spec.recordCount)
	builder.hash.Write(scalar[:])
	return builder, nil
}

// AppendRecordV3 appends one stable source record in physical ordinal order.
// The production caller must first validate the rank-specific terminal row.
func (builder *TaskTerminalCensusBuilderV3) AppendRecordV3(record []byte) error {
	if builder == nil || builder.finished || !builder.contracts.validV3() ||
		builder.next >= builder.census.recordCount ||
		len(record) != int(builder.census.sourceRecordBytes) {
		return fmt.Errorf("Task terminal v3: census record is invalid or out of order")
	}
	var wire [TaskTerminalCensusRecordBytesV3]byte
	binary.LittleEndian.PutUint32(wire[0:4], taskTerminalWireVersionV3)
	binary.LittleEndian.PutUint32(wire[4:8], TaskTerminalCensusRecordBytesV3)
	binary.LittleEndian.PutUint32(wire[8:12], builder.census.rank)
	binary.LittleEndian.PutUint32(wire[12:16], builder.census.entryKind)
	binary.LittleEndian.PutUint64(wire[16:24], builder.next)
	binary.LittleEndian.PutUint32(wire[24:28], builder.census.sourceRecordBytes)
	binary.LittleEndian.PutUint32(wire[28:32], builder.census.entryKind)
	copy(wire[32:64], builder.census.layoutDigest[:])
	recordDigest := sha256.Sum256(record)
	copy(wire[64:96], recordDigest[:])
	binary.LittleEndian.PutUint64(wire[96:104], builder.census.mappingGeneration)
	// All three terminal counters remain zero.
	builder.hash.Write(wire[:])
	builder.next++
	return nil
}

func (builder *TaskTerminalCensusBuilderV3) FinishV3() (TaskTerminalCensusV3, error) {
	if builder == nil || builder.finished || builder.next != builder.census.recordCount {
		return TaskTerminalCensusV3{}, fmt.Errorf("Task terminal v3: census is incomplete")
	}
	builder.finished = true
	copy(builder.census.digest[:], builder.hash.Sum(nil))
	builder.census.seal = taskTerminalCensusSealV3(builder.contracts, builder.census)
	return builder.census, nil
}

func taskTerminalCensusSealV3(
	contracts TaskTerminalContractSetV3,
	census TaskTerminalCensusV3,
) [32]byte {
	var scalar [32]byte
	binary.LittleEndian.PutUint32(scalar[0:4], census.rank)
	binary.LittleEndian.PutUint32(scalar[4:8], census.entryKind)
	binary.LittleEndian.PutUint64(scalar[8:16], census.recordCount)
	binary.LittleEndian.PutUint32(scalar[16:20], census.sourceRecordBytes)
	binary.LittleEndian.PutUint64(scalar[24:32], census.mappingGeneration)
	h := sha256.New()
	h.Write([]byte("tetra.task-terminal.census-seal.v3\x00"))
	h.Write(contracts.seal[:])
	h.Write(scalar[:])
	h.Write(census.layoutDigest[:])
	h.Write(census.digest[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func (census TaskTerminalCensusV3) validV3(
	contracts TaskTerminalContractSetV3,
) bool {
	spec, ok := taskTerminalLookupEntrySpecV3(census.rank, census.entryKind)
	layout, layoutOK := taskTerminalExpectedLayoutV3(
		contracts,
		census.rank,
		census.entryKind,
		taskTerminalModeLogicalV3,
	)
	return ok && layoutOK && spec.mode == taskTerminalModeLogicalV3 &&
		census.recordCount == spec.recordCount &&
		census.sourceRecordBytes == spec.sourceRecordBytes &&
		census.mappingGeneration != 0 && census.layoutDigest == layout &&
		!digestZeroTaskTerminalV3(census.digest) &&
		census.seal == taskTerminalCensusSealV3(contracts, census)
}

func (census TaskTerminalCensusV3) DigestV3() [32]byte {
	return census.digest
}

// BuildTaskTerminalSealedMappingEntryV3 builds rank 1's frozen parent entry.
func BuildTaskTerminalSealedMappingEntryV3(
	contracts TaskTerminalContractSetV3,
	mappingGeneration uint64,
	base uint64,
	extent uint64,
	contentDigest [32]byte,
) (TaskTerminalInventoryEntryV3, error) {
	return buildTaskTerminalInventoryEntryV3(
		contracts,
		1,
		1,
		taskTerminalModeSealedV3,
		mappingGeneration,
		base,
		extent,
		contentDigest,
	)
}

// BuildTaskTerminalUnmapEntryV3 binds an already finalized child receipt.
func BuildTaskTerminalUnmapEntryV3(
	contracts TaskTerminalContractSetV3,
	receipt TaskTerminalUnmapReceiptV3,
) (TaskTerminalInventoryEntryV3, error) {
	if !receipt.validV3(contracts) {
		return TaskTerminalInventoryEntryV3{},
			fmt.Errorf("Task terminal v3: unmap receipt is not canonical")
	}
	rank := binary.LittleEndian.Uint32(receipt.wire[8:12])
	kind := binary.LittleEndian.Uint32(receipt.wire[12:16])
	return buildTaskTerminalInventoryEntryV3(
		contracts,
		rank,
		kind,
		taskTerminalModeUnmapV3,
		binary.LittleEndian.Uint64(receipt.wire[24:32]),
		binary.LittleEndian.Uint64(receipt.wire[32:40]),
		binary.LittleEndian.Uint64(receipt.wire[40:48]),
		taskTerminalDigestAtV3(receipt.wire[:], 80),
	)
}

// BuildTaskTerminalLogicalEntryV3 binds a completed canonical census frame.
func BuildTaskTerminalLogicalEntryV3(
	contracts TaskTerminalContractSetV3,
	census TaskTerminalCensusV3,
) (TaskTerminalInventoryEntryV3, error) {
	if !census.validV3(contracts) {
		return TaskTerminalInventoryEntryV3{},
			fmt.Errorf("Task terminal v3: logical census is not canonical")
	}
	return buildTaskTerminalInventoryEntryV3(
		contracts,
		census.rank,
		census.entryKind,
		taskTerminalModeLogicalV3,
		census.mappingGeneration,
		0,
		census.recordCount,
		census.digest,
	)
}

// BuildTaskTerminalStaticImageEntryV3 builds rank 6's immutable RData entry.
func BuildTaskTerminalStaticImageEntryV3(
	contracts TaskTerminalContractSetV3,
	base uint64,
	extent uint64,
	contentDigest [32]byte,
) (TaskTerminalInventoryEntryV3, error) {
	return buildTaskTerminalInventoryEntryV3(
		contracts,
		6,
		1,
		taskTerminalModeStaticV3,
		0,
		base,
		extent,
		contentDigest,
	)
}

func buildTaskTerminalInventoryEntryV3(
	contracts TaskTerminalContractSetV3,
	rank uint32,
	entryKind uint32,
	mode taskTerminalInventoryModeV3,
	generation uint64,
	base uint64,
	extent uint64,
	contentDigest [32]byte,
) (TaskTerminalInventoryEntryV3, error) {
	var result TaskTerminalInventoryEntryV3
	spec, ok := taskTerminalLookupEntrySpecV3(rank, entryKind)
	layout, layoutOK := taskTerminalExpectedLayoutV3(
		contracts,
		rank,
		entryKind,
		mode,
	)
	if !ok || !layoutOK || spec.mode != mode || digestZeroTaskTerminalV3(contentDigest) {
		return result, fmt.Errorf("Task terminal v3: inventory identity is invalid")
	}
	var flags uint32
	switch mode {
	case taskTerminalModeSealedV3:
		flags = taskTerminalInventorySealedV3
		if generation == 0 || base == 0 || base%4_096 != 0 || extent != spec.extent {
			return result, fmt.Errorf("Task terminal v3: sealed mapping tuple is invalid")
		}
	case taskTerminalModeUnmapV3:
		flags = taskTerminalInventoryUnmappedV3
		if generation == 0 || base == 0 || base%4_096 != 0 || extent != spec.extent {
			return result, fmt.Errorf("Task terminal v3: unmapped tuple is invalid")
		}
	case taskTerminalModeLogicalV3:
		flags = taskTerminalInventoryLogicalV3
		if generation == 0 || base != 0 || extent != spec.recordCount {
			return result, fmt.Errorf("Task terminal v3: logical tuple is invalid")
		}
	case taskTerminalModeStaticV3:
		flags = taskTerminalInventoryStaticV3
		if generation != 0 || base == 0 || extent == 0 ||
			extent > TaskTerminalFactoryImageMaxV3 || base > ^uint64(0)-extent {
			return result, fmt.Errorf("Task terminal v3: static image tuple is invalid")
		}
	default:
		return result, fmt.Errorf("Task terminal v3: inventory mode is invalid")
	}
	binary.LittleEndian.PutUint32(result.wire[0:4], taskTerminalWireVersionV3)
	binary.LittleEndian.PutUint32(result.wire[4:8], TaskTerminalInventoryBytesV3)
	binary.LittleEndian.PutUint32(result.wire[8:12], rank)
	binary.LittleEndian.PutUint32(result.wire[12:16], entryKind)
	// Every current exact group has one entry for each numeric kind.
	binary.LittleEndian.PutUint32(result.wire[20:24], flags)
	binary.LittleEndian.PutUint64(result.wire[24:32], generation)
	binary.LittleEndian.PutUint64(result.wire[32:40], base)
	binary.LittleEndian.PutUint64(result.wire[40:48], extent)
	copy(result.wire[48:80], layout[:])
	copy(result.wire[80:112], contentDigest[:])
	binary.LittleEndian.PutUint32(result.wire[124:128], taskTerminalStateFrozenV3)
	result.seal = taskTerminalOpaqueSealV3("inventory", contracts.seal, result.wire[:])
	return result, nil
}

func (entry TaskTerminalInventoryEntryV3) validV3(
	contracts TaskTerminalContractSetV3,
) bool {
	if !contracts.validV3() ||
		entry.seal != taskTerminalOpaqueSealV3("inventory", contracts.seal, entry.wire[:]) {
		return false
	}
	rank := binary.LittleEndian.Uint32(entry.wire[8:12])
	kind := binary.LittleEndian.Uint32(entry.wire[12:16])
	flags := binary.LittleEndian.Uint32(entry.wire[20:24])
	var mode taskTerminalInventoryModeV3
	switch flags {
	case taskTerminalInventorySealedV3:
		mode = taskTerminalModeSealedV3
	case taskTerminalInventoryUnmappedV3:
		mode = taskTerminalModeUnmapV3
	case taskTerminalInventoryLogicalV3:
		mode = taskTerminalModeLogicalV3
	case taskTerminalInventoryStaticV3:
		mode = taskTerminalModeStaticV3
	default:
		return false
	}
	want, err := buildTaskTerminalInventoryEntryV3(
		contracts,
		rank,
		kind,
		mode,
		binary.LittleEndian.Uint64(entry.wire[24:32]),
		binary.LittleEndian.Uint64(entry.wire[32:40]),
		binary.LittleEndian.Uint64(entry.wire[40:48]),
		taskTerminalDigestAtV3(entry.wire[:], 80),
	)
	return err == nil && want.wire == entry.wire
}

func (entry TaskTerminalInventoryEntryV3) BytesV3() [TaskTerminalInventoryBytesV3]byte {
	return entry.wire
}

// BuildTaskTerminalGroupReceiptV3 closes one rank's exact ordered inventory.
func BuildTaskTerminalGroupReceiptV3(
	contracts TaskTerminalContractSetV3,
	rank uint32,
	lifecycleGeneration uint64,
	parentMappingGeneration uint64,
	entries []TaskTerminalInventoryEntryV3,
) (TaskTerminalGroupReceiptV3, error) {
	var result TaskTerminalGroupReceiptV3
	if !contracts.validV3() || rank == 0 || rank > TaskTerminalGroupCountV3 ||
		lifecycleGeneration != 1 || parentMappingGeneration == 0 ||
		len(entries) != len(taskTerminalEntrySpecsV3[rank-1]) {
		return result, fmt.Errorf("Task terminal v3: group identity is invalid")
	}
	scanned := uint64(0)
	for index, entry := range entries {
		if !entry.validV3(contracts) ||
			binary.LittleEndian.Uint32(entry.wire[8:12]) != rank ||
			binary.LittleEndian.Uint32(entry.wire[12:16]) != uint32(index+1) {
			return result, fmt.Errorf("Task terminal v3: inventory order differs")
		}
		spec := taskTerminalEntrySpecsV3[rank-1][index]
		if spec.mode == taskTerminalModeLogicalV3 {
			if binary.LittleEndian.Uint64(entry.wire[24:32]) != parentMappingGeneration {
				return result, fmt.Errorf("Task terminal v3: census generation differs")
			}
			if scanned > ^uint64(0)-spec.recordCount {
				return result, fmt.Errorf("Task terminal v3: scanned count overflows")
			}
			scanned += spec.recordCount
		}
	}
	if scanned > uint64(^uint32(0)) {
		return result, fmt.Errorf("Task terminal v3: scanned count exceeds the wire")
	}
	root := taskTerminalInventoryRootV3(rank, entries)
	result.receipt.Rank = rank
	wire := result.receipt.Bytes[:]
	binary.LittleEndian.PutUint32(wire[0:4], taskTerminalWireVersionV3)
	binary.LittleEndian.PutUint32(wire[4:8], TaskTerminalGroupReceiptBytesV3)
	binary.LittleEndian.PutUint32(wire[8:12], taskTerminalOwnerClassV3)
	binary.LittleEndian.PutUint32(wire[12:16], rank)
	binary.LittleEndian.PutUint64(wire[16:24], lifecycleGeneration)
	binary.LittleEndian.PutUint64(wire[24:32], parentMappingGeneration)
	binary.LittleEndian.PutUint32(wire[32:36], uint32(scanned))
	binary.LittleEndian.PutUint32(wire[36:40], taskTerminalStateFrozenV3)
	copy(wire[64:96], root[:])
	copy(wire[96:128], contracts.groupContracts[rank-1][:])
	result.inventoryRoot = root
	result.seal = taskTerminalOpaqueSealV3("group", contracts.seal, wire)
	return result, nil
}

func taskTerminalInventoryRootV3(
	rank uint32,
	entries []TaskTerminalInventoryEntryV3,
) [32]byte {
	level := make([][32]byte, len(entries))
	for index, entry := range entries {
		preimage := make([]byte, 0, len(taskTerminalInventoryLeafDomainV3)+8+len(entry.wire))
		preimage = append(preimage, taskTerminalInventoryLeafDomainV3...)
		var scalar [8]byte
		binary.LittleEndian.PutUint32(scalar[0:4], rank)
		binary.LittleEndian.PutUint32(scalar[4:8], uint32(index))
		preimage = append(preimage, scalar[:]...)
		preimage = append(preimage, entry.wire[:]...)
		level[index] = sha256.Sum256(preimage)
	}
	for len(level) > 1 {
		next := make([][32]byte, 0, (len(level)+1)/2)
		for index := 0; index < len(level); index += 2 {
			if index+1 == len(level) {
				next = append(next, level[index])
				continue
			}
			preimage := make([]byte, 0, len(taskTerminalInventoryNodeDomainV3)+64)
			preimage = append(preimage, taskTerminalInventoryNodeDomainV3...)
			preimage = append(preimage, level[index][:]...)
			preimage = append(preimage, level[index+1][:]...)
			next = append(next, sha256.Sum256(preimage))
		}
		level = next
	}
	return level[0]
}

func (group TaskTerminalGroupReceiptV3) validV3(
	contracts TaskTerminalContractSetV3,
) bool {
	if !contracts.validV3() || group.receipt.Rank == 0 ||
		group.receipt.Rank > TaskTerminalGroupCountV3 ||
		group.seal != taskTerminalOpaqueSealV3(
			"group",
			contracts.seal,
			group.receipt.Bytes[:],
		) {
		return false
	}
	wire := group.receipt.Bytes[:]
	rank := group.receipt.Rank
	return binary.LittleEndian.Uint32(wire[0:4]) == taskTerminalWireVersionV3 &&
		binary.LittleEndian.Uint32(wire[4:8]) == TaskTerminalGroupReceiptBytesV3 &&
		binary.LittleEndian.Uint32(wire[8:12]) == taskTerminalOwnerClassV3 &&
		binary.LittleEndian.Uint32(wire[12:16]) == rank &&
		binary.LittleEndian.Uint64(wire[16:24]) == 1 &&
		binary.LittleEndian.Uint64(wire[24:32]) != 0 &&
		binary.LittleEndian.Uint32(wire[32:36]) == taskTerminalScannedCountV3(rank) &&
		binary.LittleEndian.Uint32(wire[36:40]) == taskTerminalStateFrozenV3 &&
		taskTerminalZeroBytesV3(wire[40:64]) &&
		taskTerminalDigestAtV3(wire, 64) == group.inventoryRoot &&
		taskTerminalDigestAtV3(wire, 96) == contracts.groupContracts[rank-1]
}

func taskTerminalScannedCountV3(rank uint32) uint32 {
	if rank == 0 || rank > TaskTerminalGroupCountV3 {
		return 0
	}
	var result uint64
	for _, spec := range taskTerminalEntrySpecsV3[rank-1] {
		if spec.mode == taskTerminalModeLogicalV3 {
			result += spec.recordCount
		}
	}
	return uint32(result)
}

func (group TaskTerminalGroupReceiptV3) ReceiptV3() MemrtTerminalChildReceiptV1 {
	return group.receipt
}

func (group TaskTerminalGroupReceiptV3) InventoryRootV3() [32]byte {
	return group.inventoryRoot
}

// BuildTaskTerminalReceiptChainV3 builds the Actor proof and raw receipt from
// six already closed groups. It does not create the retained native lease.
func BuildTaskTerminalReceiptChainV3(
	contracts TaskTerminalContractSetV3,
	input TaskTerminalProofInputV3,
	groups [TaskTerminalGroupCountV3]TaskTerminalGroupReceiptV3,
) (TaskTerminalReceiptChainV3, error) {
	var result TaskTerminalReceiptChainV3
	if !contracts.validV3() || input.LifecycleGeneration != 1 ||
		input.MappingGeneration == 0 || input.MappingBase == 0 ||
		input.MappingBase%4_096 != 0 ||
		input.MappingBytes != TaskTerminalParentMappingBytesV3 ||
		digestZeroTaskTerminalV3(input.MappingContentDigest) {
		return result, fmt.Errorf("Task terminal v3: proof mapping identity is invalid")
	}
	receipts := make([]MemrtTerminalChildReceiptV1, TaskTerminalGroupCountV3)
	for index, group := range groups {
		if !group.validV3(contracts) || group.receipt.Rank != uint32(index+1) ||
			binary.LittleEndian.Uint64(group.receipt.Bytes[24:32]) != input.MappingGeneration {
			return result, fmt.Errorf("Task terminal v3: group order or generation differs")
		}
		receipts[index] = group.receipt
	}
	root, err := MemrtTerminalChildMerkleRootV1(
		MemrtExternalOwnerActorTaskV1,
		receipts,
	)
	if err != nil {
		return result, err
	}
	proof := MemrtExternalOwnerTerminalProofV1{
		Class:                  MemrtExternalOwnerActorTaskV1,
		Flags:                  MemrtTerminalProofReadOnlySealedV1,
		LifecycleGeneration:    input.LifecycleGeneration,
		MappingGeneration:      input.MappingGeneration,
		MappingBase:            input.MappingBase,
		MappingBytes:           input.MappingBytes,
		LayoutDigest:           contracts.actorLayout,
		MappingContentDigest:   input.MappingContentDigest,
		ChildReceiptMerkleRoot: root,
		SemanticContractDigest: contracts.actorIntegrated,
		ChildReceiptCount:      TaskTerminalGroupCountV3,
	}
	proofBytes, err := proof.MarshalBinary()
	if err != nil {
		return result, err
	}
	if err := ValidateMemrtExternalOwnerTerminalProofV1(
		proofBytes,
		proof,
		receipts,
	); err != nil {
		return result, err
	}
	copy(result.proof[:], proofBytes)
	result.proofDigest = sha256.Sum256(proofBytes)
	result.groups = groups
	buildTaskTerminalRawReceiptV3(&result.rawReceipt, contracts, input, result.proofDigest)
	result.seal = taskTerminalChainSealV3(contracts, result)
	return result, nil
}

func buildTaskTerminalRawReceiptV3(
	result *[TaskTerminalRawReceiptBytesV3]byte,
	contracts TaskTerminalContractSetV3,
	input TaskTerminalProofInputV3,
	proofDigest [32]byte,
) {
	binary.LittleEndian.PutUint32(result[0:4], taskTerminalWireVersionV3)
	binary.LittleEndian.PutUint32(result[4:8], TaskTerminalRawReceiptBytesV3)
	binary.LittleEndian.PutUint32(result[8:12], taskTerminalOwnerClassV3)
	binary.LittleEndian.PutUint32(result[12:16], taskTerminalStateFrozenV3)
	binary.LittleEndian.PutUint64(result[16:24], input.LifecycleGeneration)
	binary.LittleEndian.PutUint64(result[24:32], input.MappingGeneration)
	binary.LittleEndian.PutUint64(result[32:40], input.MappingBase)
	binary.LittleEndian.PutUint64(result[40:48], input.MappingBytes)
	copy(result[48:80], contracts.actorLayout[:])
	copy(result[80:112], proofDigest[:])
	binary.LittleEndian.PutUint32(result[124:128], MemrtTerminalProofReadOnlySealedV1)
}

func taskTerminalChainSealV3(
	contracts TaskTerminalContractSetV3,
	chain TaskTerminalReceiptChainV3,
) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-terminal.receipt-chain.v3\x00"))
	h.Write(contracts.seal[:])
	for _, group := range chain.groups {
		h.Write(group.receipt.Bytes[:])
	}
	h.Write(chain.proof[:])
	h.Write(chain.rawReceipt[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

// ValidateTaskTerminalReceiptChainV3 rejects any altered or detached chain.
func ValidateTaskTerminalReceiptChainV3(
	contracts TaskTerminalContractSetV3,
	chain TaskTerminalReceiptChainV3,
) error {
	if !contracts.validV3() ||
		chain.seal != taskTerminalChainSealV3(contracts, chain) ||
		chain.proofDigest != sha256.Sum256(chain.proof[:]) {
		return fmt.Errorf("Task terminal v3: receipt chain seal differs")
	}
	receipts := make([]MemrtTerminalChildReceiptV1, TaskTerminalGroupCountV3)
	for index, group := range chain.groups {
		if !group.validV3(contracts) || group.receipt.Rank != uint32(index+1) {
			return fmt.Errorf("Task terminal v3: receipt chain group differs")
		}
		receipts[index] = group.receipt
	}
	proof, err := taskTerminalProofFromWireV3(chain.proof[:])
	if err != nil {
		return err
	}
	if proof.LayoutDigest != contracts.actorLayout ||
		proof.SemanticContractDigest != contracts.actorIntegrated {
		return fmt.Errorf("Task terminal v3: proof contract differs")
	}
	if err := ValidateMemrtExternalOwnerTerminalProofV1(
		chain.proof[:],
		proof,
		receipts,
	); err != nil {
		return err
	}
	input := TaskTerminalProofInputV3{
		LifecycleGeneration:  proof.LifecycleGeneration,
		MappingGeneration:    proof.MappingGeneration,
		MappingBase:          proof.MappingBase,
		MappingBytes:         proof.MappingBytes,
		MappingContentDigest: proof.MappingContentDigest,
	}
	var raw [TaskTerminalRawReceiptBytesV3]byte
	buildTaskTerminalRawReceiptV3(&raw, contracts, input, chain.proofDigest)
	if raw != chain.rawReceipt {
		return fmt.Errorf("Task terminal v3: raw receipt differs")
	}
	return nil
}

func taskTerminalProofFromWireV3(
	wire []byte,
) (MemrtExternalOwnerTerminalProofV1, error) {
	var result MemrtExternalOwnerTerminalProofV1
	if len(wire) != TaskTerminalProofBytesV3 ||
		binary.LittleEndian.Uint32(wire[0:4]) != taskTerminalWireVersionV3 ||
		binary.LittleEndian.Uint32(wire[4:8]) != TaskTerminalProofBytesV3 {
		return result, fmt.Errorf("Task terminal v3: proof header differs")
	}
	result.Class = MemrtExternalOwnerClassV1(binary.LittleEndian.Uint32(wire[8:12]))
	result.Flags = binary.LittleEndian.Uint32(wire[12:16])
	result.LifecycleGeneration = binary.LittleEndian.Uint64(wire[16:24])
	result.MappingGeneration = binary.LittleEndian.Uint64(wire[24:32])
	result.MappingBase = binary.LittleEndian.Uint64(wire[32:40])
	result.MappingBytes = binary.LittleEndian.Uint64(wire[40:48])
	copy(result.LayoutDigest[:], wire[48:80])
	copy(result.MappingContentDigest[:], wire[80:112])
	copy(result.ChildReceiptMerkleRoot[:], wire[112:144])
	copy(result.SemanticContractDigest[:], wire[144:176])
	result.LiveCount = binary.LittleEndian.Uint32(wire[176:180])
	result.PendingCount = binary.LittleEndian.Uint32(wire[180:184])
	result.NonzeroPairCount = binary.LittleEndian.Uint32(wire[184:188])
	result.ChildReceiptCount = binary.LittleEndian.Uint32(wire[188:192])
	return result, nil
}

func (chain TaskTerminalReceiptChainV3) GroupReceiptsV3() TaskTerminalGroupReceiptsV3 {
	var result TaskTerminalGroupReceiptsV3
	for index, group := range chain.groups {
		result[index] = group.receipt
	}
	return result
}

func (chain TaskTerminalReceiptChainV3) ProofBytesV3() [TaskTerminalProofBytesV3]byte {
	return chain.proof
}

func (chain TaskTerminalReceiptChainV3) RawReceiptBytesV3() [TaskTerminalRawReceiptBytesV3]byte {
	return chain.rawReceipt
}

func (chain TaskTerminalReceiptChainV3) ProofDigestV3() [32]byte {
	return chain.proofDigest
}

func taskTerminalOpaqueSealV3(label string, contract [32]byte, wire []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-terminal." + label + ".v3\x00"))
	h.Write(contract[:])
	h.Write(wire)
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskTerminalDigestAtV3(wire []byte, offset int) [32]byte {
	var result [32]byte
	copy(result[:], wire[offset:offset+len(result)])
	return result
}

func digestZeroTaskTerminalV3(digest [32]byte) bool {
	return digest == ([32]byte{})
}

func taskTerminalZeroBytesV3(values []byte) bool {
	for _, value := range values {
		if value != 0 {
			return false
		}
	}
	return true
}

func taskTerminalNonzeroBytesV3(values []byte) bool {
	return !taskTerminalZeroBytesV3(values)
}
