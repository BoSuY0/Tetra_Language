package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// TaskOwnerObjectPlacementV3 is final-layout comparison input. It grants no
// permission to patch an image. Each extent must equal the complete object.
type TaskOwnerObjectPlacementV3 struct {
	Role         runtimeabi.TaskOwnerObjectRoleV3
	CodeAddress  uint64
	RDataAddress uint64
	DataAddress  uint64
	BSSAddress   uint64
	CodeBytes    uint64
	RDataBytes   uint64
	DataBytes    uint64
	BSSBytes     uint64
	ObjectDigest [32]byte
}

// TaskOwnerPrivatePatchV3 records one checked signed rel32 value. PatchValue
// is the two's-complement displacement to write at SourceAddress.
type TaskOwnerPrivatePatchV3 struct {
	Kind               runtimeabi.TaskOwnerPrivateBindingKindV3
	SourceRole         runtimeabi.TaskOwnerObjectRoleV3
	TargetRole         runtimeabi.TaskOwnerObjectRoleV3
	SourceOffset       uint32
	TargetOffset       uint32
	SourceAddress      uint64
	TargetAddress      uint64
	PatchValue         uint32
	SourceObjectDigest [32]byte
	TargetObjectDigest [32]byte
}

// TaskOwnerPrivateBindingPlanV3 is immutable placement evidence for the three
// locator references, the source-registry identity, the owner-return gate, and
// every successor-owner load of the provider's lifecycle NOBITS region. It is
// not a permit, selector, patch callback, or admission result.
type TaskOwnerPrivateBindingPlanV3 struct {
	patches    []TaskOwnerPrivatePatchV3
	placements [runtimeabi.TaskOwnerObjectRoleCountV3]TaskOwnerObjectPlacementV3
	seal       [32]byte
}

func BuildTaskOwnerPrivateBindingPlanV3(
	objects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
	placements [runtimeabi.TaskOwnerObjectRoleCountV3]TaskOwnerObjectPlacementV3,
	sites []runtimeabi.TaskOwnerPrivateBindingSiteV3,
) (*TaskOwnerPrivateBindingPlanV3, error) {
	if len(sites) < 5 || len(sites) > 256 {
		return nil, fmt.Errorf("Task owner binding v3: private site inventory is incomplete")
	}
	for index, object := range objects {
		role := runtimeabi.TaskOwnerObjectRoleV3(index + 1)
		placement := placements[index]
		if object == nil || placement.Role != role {
			return nil, fmt.Errorf("Task owner binding v3: role %d is absent", role)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(wire)
		if placement.ObjectDigest != digest ||
			placement.CodeBytes != uint64(len(object.Code)) ||
			placement.RDataBytes != uint64(len(object.RData)) ||
			placement.DataBytes != uint64(len(object.Data)) ||
			placement.BSSBytes != uint64(object.BSSBytes) ||
			(len(object.Code) != 0 && placement.CodeAddress == 0) ||
			(len(object.RData) != 0 && placement.RDataAddress == 0) ||
			(len(object.Data) != 0 && placement.DataAddress == 0) ||
			(object.BSSBytes != 0 && placement.BSSAddress == 0) {
			return nil, fmt.Errorf("Task owner binding v3: role %d placement differs", role)
		}
		if !taskOwnerPlacementExtentV3(placement.CodeAddress, placement.CodeBytes) ||
			!taskOwnerPlacementExtentV3(placement.RDataAddress, placement.RDataBytes) ||
			!taskOwnerPlacementExtentV3(placement.DataAddress, placement.DataBytes) ||
			!taskOwnerPlacementExtentV3(placement.BSSAddress, placement.BSSBytes) {
			return nil, fmt.Errorf("Task owner binding v3: role %d extent overflows", role)
		}
	}
	plan := &TaskOwnerPrivateBindingPlanV3{placements: placements}
	seen := make(map[[2]uint64]bool, len(sites))
	locatorCount, gateCount, providerBSSCount, sourceRegistryCount := 0, 0, 0, 0
	for _, site := range sites {
		if site.SourceRole == 0 || site.SourceRole >= runtimeabi.TaskOwnerObjectRoleLimitV3 ||
			site.TargetRole == 0 || site.TargetRole >= runtimeabi.TaskOwnerObjectRoleLimitV3 {
			return nil, fmt.Errorf("Task owner binding v3: site role is invalid")
		}
		source := objects[site.SourceRole-1]
		target := objects[site.TargetRole-1]
		sourcePlacement := placements[site.SourceRole-1]
		targetPlacement := placements[site.TargetRole-1]
		if site.TargetModule != target.Module ||
			site.SourceObjectDigest != sourcePlacement.ObjectDigest ||
			site.TargetObjectDigest != targetPlacement.ObjectDigest ||
			uint64(site.SourceOffset)+4 > uint64(len(source.Code)) ||
			!bytes.Equal(source.Code[site.SourceOffset:site.SourceOffset+4], []byte{0, 0, 0, 0}) {
			return nil, fmt.Errorf("Task owner binding v3: source identity differs")
		}
		key := [2]uint64{uint64(site.SourceRole), uint64(site.SourceOffset)}
		if seen[key] {
			return nil, fmt.Errorf("Task owner binding v3: duplicate source field")
		}
		seen[key] = true
		if site.SourceOffset < 3 || source.Code[site.SourceOffset-2] != 0x8d ||
			source.Code[site.SourceOffset-3]&0xf8 != 0x48 ||
			source.Code[site.SourceOffset-1]&0xc7 != 0x05 {
			return nil, fmt.Errorf("Task owner binding v3: source is not a virgin RIP LEA")
		}
		var targetAddress uint64
		switch site.Kind {
		case runtimeabi.TaskOwnerPrivateLocatorV3:
			locatorCount++
			if site.TargetRole != runtimeabi.TaskOwnerObjectLocatorPageV3 ||
				target.BSSBytes != actorLocatorPageBytesV3 || site.TargetOffset != 0 ||
				targetPlacement.BSSAddress%actorLocatorPageBytesV3 != 0 {
				return nil, fmt.Errorf("Task owner binding v3: locator target differs")
			}
			targetAddress = targetPlacement.BSSAddress
		case runtimeabi.TaskOwnerPrivateReturnGateV3:
			gateCount++
			if site.SourceRole != runtimeabi.TaskOwnerObjectRuntimeOwnerV3 ||
				site.TargetRole != runtimeabi.TaskOwnerObjectSchedulerV3 ||
				uint64(site.TargetOffset) >= uint64(len(target.Code)) {
				return nil, fmt.Errorf("Task owner binding v3: owner return target differs")
			}
			var ok bool
			targetAddress, ok = taskOwnerCheckedAddV3(
				targetPlacement.CodeAddress,
				uint64(site.TargetOffset),
			)
			if !ok {
				return nil, fmt.Errorf("Task owner binding v3: owner return target overflows")
			}
		case runtimeabi.TaskOwnerPrivateProviderBSSV3:
			providerBSSCount++
			if site.SourceRole != runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3 ||
				site.TargetRole != runtimeabi.TaskOwnerObjectMemoryProviderV3 ||
				source.BSSBytes != 0 || target.BSSBytes == 0 ||
				uint64(site.TargetOffset) >= uint64(target.BSSBytes) {
				return nil, fmt.Errorf("Task owner binding v3: provider lifecycle target differs")
			}
			var ok bool
			targetAddress, ok = taskOwnerCheckedAddV3(
				targetPlacement.BSSAddress,
				uint64(site.TargetOffset),
			)
			if !ok {
				return nil, fmt.Errorf("Task owner binding v3: provider lifecycle target overflows")
			}
		case runtimeabi.TaskOwnerPrivateSourceRegistryV4:
			sourceRegistryCount++
			if site.SourceRole != runtimeabi.TaskOwnerObjectSchedulerV3 ||
				site.TargetRole != runtimeabi.TaskOwnerObjectSourceLeafV3 ||
				site.TargetOffset != 0 || len(target.RData) == 0 {
				return nil, fmt.Errorf("Task owner binding v3: source registry target differs")
			}
			targetAddress = targetPlacement.RDataAddress
		default:
			return nil, fmt.Errorf("Task owner binding v3: private binding kind differs")
		}
		sourceAddress, ok := taskOwnerCheckedAddV3(
			sourcePlacement.CodeAddress,
			uint64(site.SourceOffset),
		)
		if !ok {
			return nil, fmt.Errorf("Task owner binding v3: source address overflows")
		}
		next, ok := taskOwnerCheckedAddV3(sourceAddress, 4)
		if !ok {
			return nil, fmt.Errorf("Task owner binding v3: source continuation overflows")
		}
		patchValue, ok := taskOwnerRel32V3(next, targetAddress)
		if !ok {
			return nil, fmt.Errorf("Task owner binding v3: private target exceeds rel32")
		}
		plan.patches = append(plan.patches, TaskOwnerPrivatePatchV3{
			Kind:               site.Kind,
			SourceRole:         site.SourceRole,
			TargetRole:         site.TargetRole,
			SourceOffset:       site.SourceOffset,
			TargetOffset:       site.TargetOffset,
			SourceAddress:      sourceAddress,
			TargetAddress:      targetAddress,
			PatchValue:         patchValue,
			SourceObjectDigest: site.SourceObjectDigest,
			TargetObjectDigest: site.TargetObjectDigest,
		})
	}
	if locatorCount != 3 || gateCount != 1 || providerBSSCount == 0 ||
		sourceRegistryCount != 1 {
		return nil, fmt.Errorf("Task owner binding v3: private role cardinality differs")
	}
	sort.Slice(plan.patches, func(left, right int) bool {
		if plan.patches[left].SourceRole != plan.patches[right].SourceRole {
			return plan.patches[left].SourceRole < plan.patches[right].SourceRole
		}
		return plan.patches[left].SourceOffset < plan.patches[right].SourceOffset
	})
	plan.seal = taskOwnerBindingSealV3(plan)
	return plan, nil
}

const actorLocatorPageBytesV3 = 4096

func (plan *TaskOwnerPrivateBindingPlanV3) PatchesV3() []TaskOwnerPrivatePatchV3 {
	if plan == nil {
		return nil
	}
	return append([]TaskOwnerPrivatePatchV3(nil), plan.patches...)
}

func (plan *TaskOwnerPrivateBindingPlanV3) DigestV3() [32]byte {
	if plan == nil {
		return [32]byte{}
	}
	return plan.seal
}

func (plan *TaskOwnerPrivateBindingPlanV3) VerifyReplayV3(
	objects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
	sites []runtimeabi.TaskOwnerPrivateBindingSiteV3,
) error {
	if plan == nil {
		return fmt.Errorf("Task owner binding v3: plan is absent")
	}
	want, err := BuildTaskOwnerPrivateBindingPlanV3(objects, plan.placements, sites)
	if err != nil {
		return err
	}
	if plan.seal != taskOwnerBindingSealV3(plan) || plan.seal != want.seal ||
		!reflect.DeepEqual(plan.patches, want.patches) {
		return fmt.Errorf("Task owner binding v3: replay differs")
	}
	return nil
}

func taskOwnerBindingSealV3(plan *TaskOwnerPrivateBindingPlanV3) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.private-binding-plan.v3\x00"))
	var scalar [80]byte
	for _, placement := range plan.placements {
		clear(scalar[:])
		binary.LittleEndian.PutUint32(scalar[0:4], uint32(placement.Role))
		binary.LittleEndian.PutUint64(scalar[8:16], placement.CodeAddress)
		binary.LittleEndian.PutUint64(scalar[16:24], placement.RDataAddress)
		binary.LittleEndian.PutUint64(scalar[24:32], placement.DataAddress)
		binary.LittleEndian.PutUint64(scalar[32:40], placement.BSSAddress)
		binary.LittleEndian.PutUint64(scalar[40:48], placement.CodeBytes)
		binary.LittleEndian.PutUint64(scalar[48:56], placement.RDataBytes)
		binary.LittleEndian.PutUint64(scalar[56:64], placement.DataBytes)
		binary.LittleEndian.PutUint64(scalar[64:72], placement.BSSBytes)
		h.Write(scalar[:])
		h.Write(placement.ObjectDigest[:])
	}
	for _, patch := range plan.patches {
		clear(scalar[:])
		scalar[0] = byte(patch.Kind)
		binary.LittleEndian.PutUint32(scalar[4:8], uint32(patch.SourceRole))
		binary.LittleEndian.PutUint32(scalar[8:12], uint32(patch.TargetRole))
		binary.LittleEndian.PutUint32(scalar[12:16], patch.SourceOffset)
		binary.LittleEndian.PutUint32(scalar[16:20], patch.TargetOffset)
		binary.LittleEndian.PutUint64(scalar[24:32], patch.SourceAddress)
		binary.LittleEndian.PutUint64(scalar[32:40], patch.TargetAddress)
		binary.LittleEndian.PutUint32(scalar[40:44], patch.PatchValue)
		h.Write(scalar[:])
		h.Write(patch.SourceObjectDigest[:])
		h.Write(patch.TargetObjectDigest[:])
	}
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskOwnerPlacementExtentV3(base, bytes uint64) bool {
	if bytes == 0 {
		return true
	}
	_, ok := taskOwnerCheckedAddV3(base, bytes)
	return base != 0 && ok
}

func taskOwnerRel32V3(next, target uint64) (uint32, bool) {
	if target >= next {
		delta := target - next
		if delta > math.MaxInt32 {
			return 0, false
		}
		return uint32(delta), true
	}
	delta := next - target
	if delta > uint64(-int64(math.MinInt32)) {
		return 0, false
	}
	return uint32(int32(-int64(delta))), true
}

func taskOwnerCheckedAddV3(left, right uint64) (uint64, bool) {
	if right > math.MaxUint64-left {
		return 0, false
	}
	return left + right, true
}
