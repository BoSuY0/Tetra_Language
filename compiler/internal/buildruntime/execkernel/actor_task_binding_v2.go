package execkernel

import (
	"fmt"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

// BuildLinuxX64ObjectsActorTaskV2 is an explicit successor constructor for
// the ordinary Kernel providers plus the fixed linked ticket arena. It never
// changes BuildLinuxX64ObjectsV1 or the default selection. The ticket arena
// requires a versioned linker that places and patches its exact BSS extent.
func BuildLinuxX64ObjectsActorTaskV2(programRegistry []byte) ([]*tobj.Object, error) {
	legacy, err := BuildLinuxX64ObjectsV1(programRegistry)
	if err != nil {
		return nil, err
	}
	ticket, err := BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		return nil, err
	}
	selected := append(append([]*tobj.Object(nil), legacy...), ticket)
	if err := ValidateLinuxX64ObjectsActorTaskV2(selected); err != nil {
		return nil, err
	}
	return selected, nil
}

// ValidateLinuxX64ObjectsActorTaskV2 requires the complete old provider set
// and one exact successor ticket object. It does not authenticate final-image
// BSS placement or the privileged P68 Code-LEA to that placement.
func ValidateLinuxX64ObjectsActorTaskV2(objects []*tobj.Object) error {
	if len(objects) != 3 && len(objects) != 4 {
		return fmt.Errorf("Actor/Task Kernel object set has %d objects", len(objects))
	}
	if err := ValidateLinuxX64ObjectsV1(objects[:len(objects)-1]); err != nil {
		return err
	}
	return ValidateLinuxX64KernelTicketArenaObjectV2(objects[len(objects)-1])
}

// SelectKernelMemrtBindingActorTaskV2 is deliberately separate from V1. It
// can only add the closed Runtime-handle-3 stage, Actor mapper and fixed ticket
// arena to a program that already declares Actor/Task ownership. Even this
// exact ordinary object set does not grant RTM-v2 selection, private-root
// access, final ticket relocation, terminal teardown or Actor admission.
func SelectKernelMemrtBindingActorTaskV2(
	target string,
	objects []*tobj.Object,
	programDispatchRegistry []byte,
) ([]*tobj.Object, error) {
	if target != "linux-x64" {
		return nil, fmt.Errorf("Actor/Task successor requires linux-x64")
	}
	actorRequired := false
	for _, object := range objects {
		if object == nil {
			continue
		}
		if object.RequirementProfile != nil && object.RequirementProfile.HasRequirement(
			tobj.ObjectRequirementOwnerActorTaskV1,
		) {
			actorRequired = true
		}
		for _, symbol := range object.Symbols {
			if symbol.Name == trustedunits.ActorRuntimeRootBootstrapSymbolV2 ||
				symbol.Name == trustedunits.ActorTaskOwnerBootstrapSymbolV2 ||
				symbol.Name == KernelTicketArenaBootstrapSymbolV2 {
				return nil, fmt.Errorf("Actor/Task successor object is already supplied")
			}
		}
	}
	if !actorRequired {
		return nil, fmt.Errorf("Actor/Task successor lacks an ordinary Actor owner requirement")
	}
	selected, err := SelectKernelMemrtBindingV1(target, objects, programDispatchRegistry)
	if err != nil {
		return nil, err
	}
	stage, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		return nil, err
	}
	actor, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		return nil, err
	}
	ticket, err := BuildLinuxX64KernelTicketArenaObjectV2()
	if err != nil {
		return nil, err
	}
	selected = append(selected, stage, actor, ticket)
	if err := ValidateKernelMemrtBindingActorTaskV2(selected); err != nil {
		return nil, err
	}
	return selected, nil
}

// ValidateKernelMemrtBindingActorTaskV2 preserves the complete V1 Memory and
// Kernel closure and rejects substitutions of all three successor producers.
// It is an ordinary-object check only. RTM-v1 must continue to reject these
// objects until the separate terminal proof and final-image joins are ready.
func ValidateKernelMemrtBindingActorTaskV2(objects []*tobj.Object) error {
	if err := ValidateKernelMemrtBindingV1(objects); err != nil {
		return err
	}
	var stage, actor, ticket *tobj.Object
	stageCount, actorCount, ticketCount := 0, 0, 0
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, symbol := range object.Symbols {
			switch symbol.Name {
			case trustedunits.ActorRuntimeRootBootstrapSymbolV2:
				stage, stageCount = object, stageCount+1
			case trustedunits.ActorTaskOwnerBootstrapSymbolV2:
				actor, actorCount = object, actorCount+1
			case KernelTicketArenaBootstrapSymbolV2:
				ticket, ticketCount = object, ticketCount+1
			}
		}
	}
	if stageCount != 1 || actorCount != 1 || ticketCount != 1 ||
		stage == actor || stage == ticket || actor == ticket {
		return fmt.Errorf("Actor/Task successor requires three distinct exact producers")
	}
	if err := trustedunits.ValidateActorRuntimeRootBootstrapObjectV2(stage); err != nil {
		return err
	}
	if err := trustedunits.ValidateActorTaskOwnerBootstrapObjectV2(actor); err != nil {
		return err
	}
	return ValidateLinuxX64KernelTicketArenaObjectV2(ticket)
}
