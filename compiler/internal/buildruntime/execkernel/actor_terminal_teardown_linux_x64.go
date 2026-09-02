package execkernel

import (
	"errors"
)

type ActorTerminalTeardownStepV1 uint8

const (
	ActorTerminalStepStopRemoteAdmissionV1 ActorTerminalTeardownStepV1 = iota + 1
	ActorTerminalStepCloseLocalAdmissionV1
	ActorTerminalStepJoinWorkersAndDrainV1
	ActorTerminalStepDetachHelpersV1
	ActorTerminalStepFreezeSidecarV1
	ActorTerminalStepSidecarMunmapV1
	ActorTerminalStepStructuredUnmapV1
	ActorTerminalStepRelationsUnmapV1
	ActorTerminalStepKernelScopeUnmapV1
	ActorTerminalStepHashFactoryImageV1
	ActorTerminalStepCloseMemoryDomainsV1
	ActorTerminalStepFinalMemoryTrimV1
	ActorTerminalStepAuthorityQuiescingV1
	ActorTerminalStepFreezeMemoryPlanV1
	ActorTerminalStepFreezeActorTaskV1
	ActorTerminalStepFreezeGovernorV1
	ActorTerminalStepPublishGroupsV1
	ActorTerminalStepPublishActorProofV1
	ActorTerminalStepPublishRuntimeHandlesV1
	ActorTerminalStepPublishRuntimeProofV1
	ActorTerminalStepComposeFreezeSetV1
	ActorTerminalStepSealEvidenceAndShutdownV1
	ActorTerminalStepMemoryRootTeardownV1

	// ActorTerminalStepTaskJoinIdleV1 is a forbidden direct-transition marker.
	// It is not a member of the canonical coordinator sequence.
	ActorTerminalStepTaskJoinIdleV1 ActorTerminalTeardownStepV1 = 0xfe
)

type ActorTerminalCoordinatorLinuxX64V1 struct {
	Scratch               [16_384]byte
	Steps                 [23]ActorTerminalTeardownStepV1
	GroupRanks            [6]uint32
	PhysicalID            uint64
	ScratchPoolCount      uint32
	ScratchAlignment      uint32
	RawSidecarOwnerCount  uint32
	CleanupAttempts       uint32
	ActualHandleMask      uint32
	SyntheticBoundaryMask uint32
	DevelopmentVerdict    string
	PromotionVerdict      bool
	initialized           bool
}

var errActorTerminalCoordinatorLinuxX64V1 = errors.New(
	"Actor terminal Linux x64 coordinator plan is invalid",
)

var actorTerminalCoordinatorStepsLinuxX64V1 = [23]ActorTerminalTeardownStepV1{
	ActorTerminalStepStopRemoteAdmissionV1,
	ActorTerminalStepCloseLocalAdmissionV1,
	ActorTerminalStepJoinWorkersAndDrainV1,
	ActorTerminalStepDetachHelpersV1,
	ActorTerminalStepFreezeSidecarV1,
	ActorTerminalStepSidecarMunmapV1,
	ActorTerminalStepStructuredUnmapV1,
	ActorTerminalStepRelationsUnmapV1,
	ActorTerminalStepKernelScopeUnmapV1,
	ActorTerminalStepHashFactoryImageV1,
	ActorTerminalStepCloseMemoryDomainsV1,
	ActorTerminalStepFinalMemoryTrimV1,
	ActorTerminalStepAuthorityQuiescingV1,
	ActorTerminalStepFreezeMemoryPlanV1,
	ActorTerminalStepFreezeActorTaskV1,
	ActorTerminalStepFreezeGovernorV1,
	ActorTerminalStepPublishGroupsV1,
	ActorTerminalStepPublishActorProofV1,
	ActorTerminalStepPublishRuntimeHandlesV1,
	ActorTerminalStepPublishRuntimeProofV1,
	ActorTerminalStepComposeFreezeSetV1,
	ActorTerminalStepSealEvidenceAndShutdownV1,
	ActorTerminalStepMemoryRootTeardownV1,
}

func InitializeActorTerminalCoordinatorLinuxX64V1(
	coordinator *ActorTerminalCoordinatorLinuxX64V1,
) error {
	if coordinator == nil || coordinator.initialized || coordinator.PhysicalID != 0 ||
		!actorTerminalCoordinatorControlZeroLinuxX64V1(coordinator) ||
		!actorTerminalCoordinatorTailZeroLinuxX64V1(coordinator) {
		return errActorTerminalCoordinatorLinuxX64V1
	}
	coordinator.Steps = actorTerminalCoordinatorStepsLinuxX64V1
	coordinator.GroupRanks = [6]uint32{1, 2, 3, 4, 5, 6}
	coordinator.PhysicalID = 1
	coordinator.ScratchPoolCount = 1
	coordinator.ScratchAlignment = 64
	coordinator.RawSidecarOwnerCount = 1
	coordinator.CleanupAttempts = 3
	coordinator.ActualHandleMask = 0x15
	coordinator.SyntheticBoundaryMask = 0x1f
	coordinator.DevelopmentVerdict = "DEVELOPMENT_NONPROMOTABLE"
	coordinator.PromotionVerdict = false
	coordinator.initialized = true
	return ValidateActorTerminalCoordinatorLinuxX64V1(coordinator)
}

func ValidateActorTerminalCoordinatorLinuxX64V1(
	coordinator *ActorTerminalCoordinatorLinuxX64V1,
) error {
	if coordinator == nil || !coordinator.initialized || coordinator.PhysicalID != 1 ||
		coordinator.ScratchPoolCount != 1 || coordinator.ScratchAlignment != 64 ||
		coordinator.RawSidecarOwnerCount != 1 ||
		coordinator.CleanupAttempts != 3 || coordinator.ActualHandleMask != 0x15 ||
		coordinator.SyntheticBoundaryMask != 0x1f ||
		coordinator.DevelopmentVerdict != "DEVELOPMENT_NONPROMOTABLE" ||
		coordinator.PromotionVerdict ||
		coordinator.GroupRanks != [6]uint32{1, 2, 3, 4, 5, 6} ||
		coordinator.Steps != actorTerminalCoordinatorStepsLinuxX64V1 ||
		!actorTerminalCoordinatorTailZeroLinuxX64V1(coordinator) {
		return errActorTerminalCoordinatorLinuxX64V1
	}
	return nil
}

func actorTerminalCoordinatorTailZeroLinuxX64V1(
	coordinator *ActorTerminalCoordinatorLinuxX64V1,
) bool {
	for _, value := range coordinator.Scratch[13_568:] {
		if value != 0 {
			return false
		}
	}
	return true
}

func actorTerminalCoordinatorControlZeroLinuxX64V1(
	coordinator *ActorTerminalCoordinatorLinuxX64V1,
) bool {
	for _, value := range coordinator.Scratch[13_504:13_568] {
		if value != 0 {
			return false
		}
	}
	return true
}
