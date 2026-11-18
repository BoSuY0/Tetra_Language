package execkernel

import (
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestTaskOwnerPrivateBindingPlanV3ClosedInventory(t *testing.T) {
	objects, placements, sites := taskOwnerPrivateBindingFixtureV3(t)
	plan, err := BuildTaskOwnerPrivateBindingPlanV3(objects, placements, sites)
	if err != nil {
		t.Fatal(err)
	}
	if plan.DigestV3() == ([32]byte{}) || len(plan.PatchesV3()) != 6 {
		t.Fatal("Task owner private binding plan is incomplete")
	}
	if err := plan.VerifyReplayV3(objects, sites); err != nil {
		t.Fatal(err)
	}

	patches := plan.PatchesV3()
	patches[0].PatchValue++
	if plan.PatchesV3()[0].PatchValue == patches[0].PatchValue {
		t.Fatal("private patch getter aliases retained state")
	}

	changedSites := append([]runtimeabi.TaskOwnerPrivateBindingSiteV3(nil), sites...)
	changedSites[0].TargetModule = "foreign-locator"
	if _, err := BuildTaskOwnerPrivateBindingPlanV3(objects, placements, changedSites); err == nil {
		t.Fatal("foreign private target module was accepted")
	}

	changedPlacements := placements
	changedPlacements[runtimeabi.TaskOwnerObjectLocatorPageV3-1].BSSAddress = 0x9000_0000
	if _, err := BuildTaskOwnerPrivateBindingPlanV3(objects, changedPlacements, sites); err == nil {
		t.Fatal("private target outside rel32 was accepted")
	}
}

func TestTaskOwnerPrivateBindingPlanV3RefusesMutation(t *testing.T) {
	objects, placements, sites := taskOwnerPrivateBindingFixtureV3(t)
	plan, err := BuildTaskOwnerPrivateBindingPlanV3(objects, placements, sites)
	if err != nil {
		t.Fatal(err)
	}

	plan.placements[0].RDataBytes = 1
	plan.placements[0].DataBytes = 1
	if err := plan.VerifyReplayV3(objects, sites); err == nil {
		t.Fatal("mutated retained placement replayed")
	}

	objects, placements, sites = taskOwnerPrivateBindingFixtureV3(t)
	objects[runtimeabi.TaskOwnerObjectSourceLeafV3-1].Code[0] = 0x90
	if _, err := BuildTaskOwnerPrivateBindingPlanV3(objects, placements, sites); err == nil {
		t.Fatal("changed source object was accepted")
	}

	objects, placements, sites = taskOwnerPrivateBindingFixtureV3(t)
	sites = sites[:3]
	if _, err := BuildTaskOwnerPrivateBindingPlanV3(objects, placements, sites); err == nil {
		t.Fatal("incomplete private binding inventory was accepted")
	}
}

func TestTaskOwnerPrivateBindingSealV3KeepsSectionSizesSeparate(t *testing.T) {
	left := &TaskOwnerPrivateBindingPlanV3{}
	right := &TaskOwnerPrivateBindingPlanV3{}
	left.placements[0].RDataBytes = 1
	left.placements[0].DataBytes = 2
	right.placements[0].RDataBytes = 2
	right.placements[0].DataBytes = 1
	if taskOwnerBindingSealV3(left) == taskOwnerBindingSealV3(right) {
		t.Fatal("private binding seal aliases RData and Data sizes")
	}

	for _, test := range []struct {
		next   uint64
		target uint64
		ok     bool
	}{
		{next: 0x1000, target: 0x1001, ok: true},
		{next: 0x1001, target: 0x1000, ok: true},
		{next: 0, target: 1 << 31, ok: false},
		{next: 1 << 31, target: 0, ok: true},
		{next: ^uint64(0), target: 0, ok: false},
	} {
		if _, ok := taskOwnerRel32V3(test.next, test.target); ok != test.ok {
			t.Fatalf("rel32(%#x, %#x) validity = %t", test.next, test.target, ok)
		}
	}
}

func taskOwnerPrivateBindingFixtureV3(t *testing.T) (
	[runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
	[runtimeabi.TaskOwnerObjectRoleCountV3]TaskOwnerObjectPlacementV3,
	[]runtimeabi.TaskOwnerPrivateBindingSiteV3,
) {
	t.Helper()
	var objects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object
	var placements [runtimeabi.TaskOwnerObjectRoleCountV3]TaskOwnerObjectPlacementV3
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	for index := range objects {
		role := runtimeabi.TaskOwnerObjectRoleV3(index + 1)
		code := []byte{0xc3}
		if role == runtimeabi.TaskOwnerObjectProtectedCallerV3 ||
			role == runtimeabi.TaskOwnerObjectSourceLeafV3 ||
			role == runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3 ||
			role == runtimeabi.TaskOwnerObjectRuntimeOwnerV3 ||
			role == runtimeabi.TaskOwnerObjectSchedulerV3 {
			code = []byte{0x48, 0x8d, 0x05, 0, 0, 0, 0, 0xc3, 0xc3}
		}
		if role == runtimeabi.TaskOwnerObjectSchedulerV3 {
			code = []byte{
				0x48, 0x8d, 0x05, 0, 0, 0, 0,
				0x48, 0x8d, 0x05, 0, 0, 0, 0,
				0xc3, 0xc3,
			}
		}
		object := &tobj.Object{
			Target:             "linux-x64",
			Module:             "task-owner-binding-fixture-" + string(rune('a'+index)),
			CompilerVersion:    "task-owner-binding-fixture-v3",
			RequirementProfile: &profile,
			Code:               code,
		}
		if role == runtimeabi.TaskOwnerObjectLocatorPageV3 {
			object.Code = nil
			object.BSSBytes = actorLocatorPageBytesV3
			object.BSSAlign = actorLocatorPageBytesV3
		}
		if role == runtimeabi.TaskOwnerObjectMemoryProviderV3 {
			object.BSSBytes = 4096
			object.BSSAlign = 4096
		}
		if role == runtimeabi.TaskOwnerObjectSourceLeafV3 {
			object.RData = []byte{1}
			object.RDataAlign = 64
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			t.Fatal(err)
		}
		objects[index] = object
		placements[index] = TaskOwnerObjectPlacementV3{
			Role:         role,
			CodeAddress:  0x10_0000 + uint64(index)*0x1000,
			CodeBytes:    uint64(len(object.Code)),
			RDataBytes:   uint64(len(object.RData)),
			BSSBytes:     uint64(object.BSSBytes),
			ObjectDigest: sha256.Sum256(wire),
		}
		if len(object.Code) == 0 {
			placements[index].CodeAddress = 0
		}
		if len(object.RData) != 0 {
			placements[index].RDataAddress = 0x18_0000 + uint64(index)*0x1000
		}
		if object.BSSBytes != 0 {
			placements[index].BSSAddress = 0x20_0000 + uint64(index)*0x2000
		}
	}

	locator := objects[runtimeabi.TaskOwnerObjectLocatorPageV3-1]
	scheduler := objects[runtimeabi.TaskOwnerObjectSchedulerV3-1]
	sites := make([]runtimeabi.TaskOwnerPrivateBindingSiteV3, 0, 6)
	for _, role := range []runtimeabi.TaskOwnerObjectRoleV3{
		runtimeabi.TaskOwnerObjectProtectedCallerV3,
		runtimeabi.TaskOwnerObjectSourceLeafV3,
		runtimeabi.TaskOwnerObjectSchedulerV3,
	} {
		sites = append(sites, runtimeabi.TaskOwnerPrivateBindingSiteV3{
			Kind:               runtimeabi.TaskOwnerPrivateLocatorV3,
			SourceRole:         role,
			SourceOffset:       3,
			TargetRole:         runtimeabi.TaskOwnerObjectLocatorPageV3,
			TargetModule:       locator.Module,
			SourceObjectDigest: placements[role-1].ObjectDigest,
			TargetObjectDigest: placements[runtimeabi.TaskOwnerObjectLocatorPageV3-1].ObjectDigest,
		})
	}
	sites = append(sites, runtimeabi.TaskOwnerPrivateBindingSiteV3{
		Kind:               runtimeabi.TaskOwnerPrivateReturnGateV3,
		SourceRole:         runtimeabi.TaskOwnerObjectRuntimeOwnerV3,
		SourceOffset:       3,
		TargetRole:         runtimeabi.TaskOwnerObjectSchedulerV3,
		TargetOffset:       15,
		TargetModule:       scheduler.Module,
		SourceObjectDigest: placements[runtimeabi.TaskOwnerObjectRuntimeOwnerV3-1].ObjectDigest,
		TargetObjectDigest: placements[runtimeabi.TaskOwnerObjectSchedulerV3-1].ObjectDigest,
	})
	provider := objects[runtimeabi.TaskOwnerObjectMemoryProviderV3-1]
	sites = append(sites, runtimeabi.TaskOwnerPrivateBindingSiteV3{
		Kind:               runtimeabi.TaskOwnerPrivateProviderBSSV3,
		SourceRole:         runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3,
		SourceOffset:       3,
		TargetRole:         runtimeabi.TaskOwnerObjectMemoryProviderV3,
		TargetOffset:       64,
		TargetModule:       provider.Module,
		SourceObjectDigest: placements[runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3-1].ObjectDigest,
		TargetObjectDigest: placements[runtimeabi.TaskOwnerObjectMemoryProviderV3-1].ObjectDigest,
	})
	source := objects[runtimeabi.TaskOwnerObjectSourceLeafV3-1]
	sites = append(sites, runtimeabi.TaskOwnerPrivateBindingSiteV3{
		Kind:               runtimeabi.TaskOwnerPrivateSourceRegistryV4,
		SourceRole:         runtimeabi.TaskOwnerObjectSchedulerV3,
		SourceOffset:       10,
		TargetRole:         runtimeabi.TaskOwnerObjectSourceLeafV3,
		TargetModule:       source.Module,
		SourceObjectDigest: placements[runtimeabi.TaskOwnerObjectSchedulerV3-1].ObjectDigest,
		TargetObjectDigest: placements[runtimeabi.TaskOwnerObjectSourceLeafV3-1].ObjectDigest,
	})
	return objects, placements, sites
}
