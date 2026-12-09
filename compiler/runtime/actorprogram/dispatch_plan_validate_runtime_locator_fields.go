package actorprogram

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"tetra_language/compiler/runtime/runtimeabi"
)

func validateRuntimeLocatorFieldsV1(locator RuntimeLocatorV1) error {
	if locator.ActorMappingBase == 0 || locator.ActorMappingBase%RuntimeLocatorPageBytesV1 != 0 ||
		locator.TicketArenaBase == 0 || locator.TicketArenaBase%RuntimeLocatorPageBytesV1 != 0 ||
		locator.ProgramRegistryBase == 0 || locator.ProgramRegistryBase%64 != 0 ||
		locator.ProviderDirectoryBase == 0 || locator.ProviderDirectoryBase%64 != 0 ||
		locator.LeafDirectoryBase == 0 || locator.LeafDirectoryBase%64 != 0 ||
		locator.DispatchProofBase == 0 || locator.DispatchProofBase%64 != 0 ||
		locator.TargetNoteV2Base == 0 || locator.TargetNoteV2Base%64 != 0 {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator base alignment mismatch",
		)
	}
	actorGenerationInvalid := locator.ActorMappingGeneration == 0 ||
		locator.ActorMappingGeneration == math.MaxUint64
	directoryGenerationInvalid := locator.DirectoryControlGeneration == 0 ||
		locator.DirectoryControlGeneration == math.MaxUint64
	entryGenerationInvalid := locator.ActorEntryControlGeneration == 0 ||
		locator.ActorEntryControlGeneration == math.MaxUint64
	if actorGenerationInvalid || directoryGenerationInvalid || entryGenerationInvalid {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator generation mismatch",
		)
	}
	if locator.ProgramRegistryBytes < HeaderBytesV1 ||
		locator.ProgramRegistryBytes > MaxRegistryExtentBytesV1 ||
		(locator.ProgramRegistryBytes-HeaderBytesV1)%RowBytesV1 != 0 {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator registry extent mismatch",
		)
	}
	rowCount := (locator.ProgramRegistryBytes - HeaderBytesV1) / RowBytesV1
	wantLeafBytes := uint64(LeafDirectoryHeaderBytesV1) + rowCount*LeafDirectoryRowBytesV1
	if locator.LeafDirectoryBytes != wantLeafBytes {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator leaf-directory extent mismatch",
		)
	}
	authority, err := CurrentAuthorityV1()
	if err != nil {
		return err
	}
	compositeDigest, err := parseDigestHexV1(
		runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex,
	)
	if err != nil {
		return err
	}
	if locator.CompositeLayoutDigest != compositeDigest ||
		locator.TypedOwnerDirectoryLayoutDigest !=
			runtimeabi.MemoryRuntimeTypedOwnerDirectoryLayoutDigest() ||
		locator.ActivationDescriptorDigest !=
			runtimeabi.ActivationDescriptorDigestBytesV1() ||
		locator.ExecutionKernelCombinedDigest !=
			runtimeabi.ExecutionKernelCombinedDigestBytesV1() ||
		locator.ActorEntryABIDigest != authority.ActorEntryABIDigest ||
		locator.IntegratedRuntimeDigest != locator.ActorRuntimeIntegratedDigest {
		return fmt.Errorf(
			"Actor program dispatch v2: runtime locator authority digest mismatch",
		)
	}
	digests := []DigestV1{
		locator.CompositeLayoutDigest,
		locator.IntegratedRuntimeDigest,
		locator.TypedOwnerDirectoryLayoutDigest,
		locator.TicketLayoutDigest,
		locator.ActivationDescriptorDigest,
		locator.ExecutionKernelCombinedDigest,
		locator.ProgramRegistryDigest,
		locator.ProviderDirectoryDigest,
		locator.LeafDirectoryDigest,
		locator.DispatchProofDigest,
		locator.TargetNoteV2Digest,
		locator.ProviderBoundPlanV2Digest,
		locator.CapabilityUnionDigest,
		locator.CallShapeTableDigest,
		locator.ActorEntryABIDigest,
		locator.ActorRuntimeIntegratedDigest,
	}
	for index, digest := range digests {
		if zeroDigestV1(digest) {
			return fmt.Errorf(
				"Actor program dispatch v2: runtime locator digest %d is zero",
				index,
			)
		}
	}
	for _, extent := range []struct {
		base  uint64
		bytes uint64
	}{
		{locator.ActorMappingBase, 3_670_016},
		{locator.TicketArenaBase, 1_572_864},
		{locator.ProgramRegistryBase, locator.ProgramRegistryBytes},
		{locator.ProviderDirectoryBase, ProviderDirectoryBytesV1},
		{locator.LeafDirectoryBase, locator.LeafDirectoryBytes},
		{locator.DispatchProofBase, 64},
		{locator.TargetNoteV2Base, 224},
	} {
		if _, ok := checkedAddU64V2(extent.base, extent.bytes); !ok {
			return fmt.Errorf(
				"Actor program dispatch v2: runtime locator extent overflow",
			)
		}
	}
	return nil
}

func alignUp16V2(value int) int {
	return (value + DispatchAlignmentBytesV2 - 1) &^ (DispatchAlignmentBytesV2 - 1)
}

func checkedAddU64V2(left uint64, right uint64) (uint64, bool) {
	if right > math.MaxUint64-left {
		return 0, false
	}
	return left + right, true
}

func allByteV2(raw []byte, value byte) bool {
	for _, got := range raw {
		if got != value {
			return false
		}
	}
	return true
}

func fillByteV2(raw []byte, value byte) {
	for index := range raw {
		raw[index] = value
	}
}

const DispatchCaseContentDomainV3 = "tetra.actor-task-program-dispatch-case.v2\x00"

const DispatchPlanContentDomainV3 = "" +
	"tetra.actor-task-program-dispatch-plan.provider-bound.linux-x64.v3\x00"

// The successor retains the balanced direct-branch byte grammar. Its versioned
// directories and proof bind v3 ABIs, never predecessor role identities.
// A valid payload still cannot grant provider, source-leaf or private-root trust.
type DispatchBindingV3 DispatchBindingV2

type DispatchPlanV3 DispatchPlanV2

func (binding DispatchBindingV3) Clone() DispatchBindingV3 {
	return DispatchBindingV3(DispatchBindingV2(binding).Clone())
}

func (plan DispatchPlanV3) Clone() DispatchPlanV3 {
	return DispatchPlanV3(DispatchPlanV2(plan).Clone())
}

func BuildDispatchPlanV3(registry RegistryV1, binding DispatchBindingV3) (DispatchPlanV3, error) {
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return DispatchPlanV3{}, err
	}
	providers, err := parseProviderDirectoryV2(
		binding.ProviderDirectoryBytes, binding.ProviderSectionBytes,
	)
	if err != nil {
		return DispatchPlanV3{}, err
	}
	leaves, err := ParseLeafDirectoryV2(binding.LeafDirectoryBytes, binding.LeafSectionBytes,
		parsed, binding.LeafSectionAddress, binding.RegistryAddress)
	if err != nil {
		return DispatchPlanV3{}, err
	}
	sectionBytes := DispatchSectionBytesV2(parsed.Header.ActorRowCount, parsed.Header.TaskRowCount)
	if err := validateDispatchPlacementV3(binding, sectionBytes, len(parsed.bytes)); err != nil {
		return DispatchPlanV3{}, err
	}
	fatal, ok := providers.Row(ProviderRoleFatalV2)
	if !ok {
		return DispatchPlanV3{}, fmt.Errorf("P68 dispatch v3: missing fatal provider")
	}
	fatalAddress, ok := checkedAddU64V2(binding.ProviderSectionAddress, fatal.CodeOffset)
	if !ok {
		return DispatchPlanV3{}, fmt.Errorf("P68 dispatch v3: fatal address overflow")
	}
	actors := make([]RowV1, 0, parsed.Header.ActorRowCount)
	tasks := make([]RowV1, 0, parsed.Header.TaskRowCount)
	caseDigests := make(map[uint32]DigestV1, len(parsed.Rows))
	cases := make([]DispatchCaseV2, len(parsed.Rows))
	for i, row := range parsed.Rows {
		digest, err := dispatchCaseDigestV3(row)
		if err != nil {
			return DispatchPlanV3{}, err
		}
		caseDigests[row.EntryID] = digest
		cases[i] = DispatchCaseV2{EntryID: row.EntryID, EntryKind: row.Kind, Digest: digest}
		if row.Kind == EntryKindActorV1 {
			actors = append(actors, row)
		} else {
			tasks = append(tasks, row)
		}
	}
	// The shared byte encoder consumes only IDs and offsets through Row(). This
	// local view never invokes a predecessor parser, role ABI, digest or permit.
	offsets := LeafDirectoryV1{Rows: make([]LeafDirectoryRowV1, len(leaves.Rows))}
	for i, row := range leaves.Rows {
		offsets.Rows[i] = LeafDirectoryRowV1{EntryID: row.EntryID, LeafOffset: row.LeafOffset}
	}
	actorCode, actorSites, actorDepth, err := emitDispatchSliceV2(actors, EntryKindActorV1,
		binding.DispatchSectionAddress, fatalAddress, binding.LeafSectionAddress, offsets)
	if err != nil {
		return DispatchPlanV3{}, err
	}
	taskStart := uint32(alignUp16V2(len(actorCode)))
	taskCode, taskSites, taskDepth, err := emitDispatchSliceV2(tasks, EntryKindTaskV1,
		binding.DispatchSectionAddress+uint64(taskStart), fatalAddress,
		binding.LeafSectionAddress, offsets)
	if err != nil {
		return DispatchPlanV3{}, err
	}
	code := make([]byte, sectionBytes)
	fillByteV2(code, 0x90)
	copy(code, actorCode)
	copy(code[taskStart:], taskCode)
	for i := range taskSites {
		taskSites[i].OpcodeOffset += taskStart
		taskSites[i].DisplacementOffset += taskStart
		taskSites[i].InstructionEndOffset += taskStart
	}
	actorTree := encodeDispatchTreeV2(actors, caseDigests)
	taskTree := encodeDispatchTreeV2(tasks, caseDigests)
	preimage := append([]byte(nil), providers.Digest[:]...)
	preimage = append(preimage, leaves.Digest[:]...)
	for _, role := range []DispatchRoleV3{DispatchRoleActorDispatchV3, DispatchRoleTaskDispatchV3} {
		abi, err := DispatchRoleCallABIDigestV3(role)
		if err != nil {
			return DispatchPlanV3{}, err
		}
		preimage = append(preimage, abi[:]...)
	}
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(actors)))
	preimage = append(preimage, actorTree...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(tasks)))
	preimage = append(preimage, taskTree...)
	digest := digestWithDomainV1(sha256.Sum256, DispatchPlanContentDomainV3, preimage)
	var proof [64]byte
	copy(proof[:32], digest[:])
	copy(proof[32:], parsed.Header.RegistryDigest[:])
	depth := actorDepth
	if taskDepth > depth {
		depth = taskDepth
	}
	sites := append(actorSites, taskSites...)
	if depth > DispatchMaxComparisonsV2 || len(sites) != 3*len(parsed.Rows)+2 ||
		len(code) > DispatchMaxSectionBytesV2 {
		return DispatchPlanV3{}, fmt.Errorf("P68 dispatch v3: bounded tree invariant")
	}
	return DispatchPlanV3{
		Code: code,
		ActorSlice: DispatchSliceV2{
			EndOffset: uint32(len(actorCode)), RowCount: uint32(len(actors)),
			FailureOffset: uint32(len(actors) * DispatchNodeBytesV2),
		},
		TaskSlice: DispatchSliceV2{
			StartOffset: taskStart, EndOffset: taskStart + uint32(len(taskCode)),
			RowCount:      uint32(len(tasks)),
			FailureOffset: taskStart + uint32(len(tasks)*DispatchNodeBytesV2),
		},
		Rel32Sites: sites, Cases: cases,
		ActorTreeEncoding: actorTree, TaskTreeEncoding: taskTree,
		ProviderDigest: providers.Digest, LeafDirectoryDigest: leaves.Digest,
		PlanDigest: digest, Proof: proof, MaxComparisons: uint32(depth),
	}, nil
}

// ValidateDispatchPlanV3 checks every Code byte and all metadata against a
// canonical reconstruction from the supplied, revalidated final-image payloads.
func ValidateDispatchPlanV3(
	registry RegistryV1, plan DispatchPlanV3, binding DispatchBindingV3,
) error {
	want, err := BuildDispatchPlanV3(registry, binding)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, want) {
		return fmt.Errorf("P68 dispatch v3: plan bytes or metadata mismatch")
	}
	return nil
}

func validateDispatchPlacementV3(binding DispatchBindingV3, codeBytes, registryBytes int) error {
	leaf, ok := checkedAddU64V2(binding.DispatchSectionAddress, uint64(codeBytes))
	if !ok || binding.DispatchSectionAddress == 0 || binding.DispatchSectionAddress%16 != 0 ||
		binding.ProviderSectionAddress == 0 || binding.ProviderSectionAddress%16 != 0 ||
		binding.LeafSectionAddress != leaf {
		return fmt.Errorf("P68 dispatch v3: placement or adjacency mismatch")
	}
	extents := []struct{ base, bytes uint64 }{
		{binding.DispatchSectionAddress, uint64(codeBytes + len(binding.LeafSectionBytes))},
		{binding.ProviderSectionAddress, uint64(len(binding.ProviderSectionBytes))},
		{binding.RegistryAddress, uint64(registryBytes)},
	}
	for i, extent := range extents {
		end, ok := checkedAddU64V2(extent.base, extent.bytes)
		if !ok {
			return fmt.Errorf("P68 dispatch v3: final extent overflow")
		}
		for _, other := range extents[:i] {
			otherEnd, _ := checkedAddU64V2(other.base, other.bytes)
			if extent.base < otherEnd && other.base < end {
				return fmt.Errorf("P68 dispatch v3: overlapping final extents")
			}
		}
	}
	return nil
}

func dispatchCaseDigestV3(row RowV1) (DigestV1, error) {
	abi, err := leafCallABIDigestV3(row.Kind)
	if err != nil {
		return DigestV1{}, err
	}
	preimage := binary.LittleEndian.AppendUint32(nil, row.EntryID)
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(row.Kind))
	preimage = binary.LittleEndian.AppendUint16(preimage, row.SpawnOperation)
	preimage = append(preimage, row.EntrySymbolDigest[:]...)
	preimage = append(preimage, abi[:]...)
	preimage = append(preimage, row.RowDigest[:]...)
	return digestWithDomainV1(sha256.Sum256, DispatchCaseContentDomainV3, preimage), nil
}
