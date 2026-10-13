package actorprogram

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
)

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
