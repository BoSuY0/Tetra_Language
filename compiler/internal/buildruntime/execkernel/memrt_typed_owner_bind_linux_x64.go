package execkernel

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func selectMemrtMaintenanceProviderV1(
	objects []*tobj.Object,
	surface bool,
) ([]*tobj.Object, error) {
	var provider *tobj.Object
	actors := false
	for _, object := range objects {
		if !isMemrtMaintenanceObjectV1(object) {
			if object != nil && object.RequirementProfile != nil &&
				object.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerActorTaskV1) {
				actors = true
			}
			continue
		}
		if provider != nil {
			return nil, fmt.Errorf("MEMRT3011 maintenance provider spans multiple objects")
		}
		provider = object
	}
	if provider != nil {
		if err := memrt.ValidateMaintenanceObject(provider); err != nil {
			return nil, err
		}
		providerSurface := provider.RequirementProfile.HasRequirement(
			tobj.ObjectRequirementOwnerSurfaceRenderV1,
		)
		if providerSurface != surface {
			return nil, fmt.Errorf(
				"MEMRT3012 maintenance Surface owner closure does not match the program registry",
			)
		}
		if provider.RequirementProfile.HasRequirement(
			tobj.ObjectRequirementOwnerActorTaskV1,
		) != actors {
			return nil, fmt.Errorf(
				"MEMRT3012 maintenance Actor owner closure does not match the program requirements",
			)
		}
		return append([]*tobj.Object(nil), objects...), nil
	}
	var built *tobj.Object
	var err error
	if actors {
		built, err = memrt.BuildLinuxX64ActorMaintenanceObject(surface)
	} else if surface {
		built, err = memrt.BuildLinuxX64SurfaceMaintenanceObject()
	} else {
		built, err = memrt.BuildLinuxX64MaintenanceObject()
	}
	if err != nil {
		return nil, err
	}
	selected := append([]*tobj.Object(nil), objects...)
	return append(selected, built), nil
}

func isMemrtMaintenanceObjectV1(object *tobj.Object) bool {
	if object == nil {
		return false
	}
	for _, symbol := range object.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol ||
			symbol.Name == runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol {
			return true
		}
	}
	return false
}

func validateMemrtProviderSeparationV1(full, maintenance *tobj.Object) error {
	profile, err := memrt.ValidateProviderObject(full)
	if err != nil {
		return err
	}
	// The frozen provider set is selected by the __tetra_memory_ prefix. The
	// full object also carries hidden lifecycle symbols (the freeze
	// transaction, the exit coordinator, the private sha256 helper); they are
	// not part of the eighteen and must not be counted here.
	providerSymbols := 0
	for _, symbol := range full.Symbols {
		if strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
			providerSymbols++
		}
	}
	if profile != memrt.MemoryRuntimeProviderProfileV2Full || providerSymbols != 18 {
		return fmt.Errorf("MEMRT3009 maintenance requires the exact 18-symbol Memory provider")
	}
	if err := memrt.ValidateMaintenanceObject(maintenance); err != nil {
		return err
	}
	fullSymbols := make(map[string]struct{}, len(full.Symbols))
	for _, symbol := range full.Symbols {
		fullSymbols[symbol.Name] = struct{}{}
	}
	for _, symbol := range maintenance.Symbols {
		if _, duplicate := fullSymbols[symbol.Name]; duplicate {
			return fmt.Errorf(
				"MEMRT3010 maintenance symbol %q entered the full provider",
				symbol.Name,
			)
		}
	}
	return nil
}

func validateNoPrivilegedMemrtRelocationsV1(objects []*tobj.Object) error {
	for _, object := range objects {
		if object == nil {
			continue
		}
		// The full provider owns the lifecycle: it defines the freeze, seal and
		// teardown entries and calls them from its own code. A relocation the
		// same object resolves exposes nothing, so only references that leave
		// an object are privileged.
		defined := make(map[string]struct{}, len(object.Symbols))
		for _, symbol := range object.Symbols {
			defined[symbol.Name] = struct{}{}
		}
		for _, relocation := range object.Relocs {
			if _, internal := defined[relocation.Name]; internal {
				continue
			}
			if strings.HasPrefix(relocation.Name, "__tetra_memrt_lifecycle_") ||
				relocation.Name == "__tetra_memrt_teardown_configuration_v3" ||
				relocation.Name == "__tetra_memrt_teardown_plan_v5" ||
				relocation.Name == "__tetra_memrt_freeze_teardown_plan_v5" {
				return fmt.Errorf(
					"ordinary TOBJ relocation exposes privileged memrt target %q",
					relocation.Name,
				)
			}
		}
	}
	return nil
}
