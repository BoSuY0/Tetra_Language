package execkernel

import (
	"fmt"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
)

const (
	memoryKernelExtensionRequiredRebuildV1 = "memory_kernel_extension_v1_required_rebuild"
	memoryKernelExtensionDigestMismatchV1  = "memory_kernel_extension_v1_digest_mismatch"
)

// SelectKernelMemrtBindingV1 selects the Memory provider, its separate
// two-symbol Kernel extension, and the two execution-kernel providers as one
// closed requirement set. Privileged lifecycle storage and relocations are
// linker-owned and never appear in an ordinary TOBJ object.
func SelectKernelMemrtBindingV1(
	target string,
	objects []*tobj.Object,
	programDispatchRegistry []byte,
) ([]*tobj.Object, error) {
	registry, err := NormalizeProgramDispatchRegistryV1(programDispatchRegistry)
	if err != nil {
		return nil, err
	}
	registryProfile, err := ParseProgramDispatchRegistryV1(registry)
	if err != nil {
		return nil, err
	}
	kernelMemrtRequired := objectsRequireKernelMemrtV1(objects)
	selected, err := memrt.SelectProvider(target, objects)
	if err != nil {
		return nil, err
	}
	if kernelMemrtRequired {
		if target != "linux-x64" {
			return nil, fmt.Errorf("kernel memrt binding requires linux-x64, got %q", target)
		}
		selected, err = ensureFullMemrtProviderV1(selected)
		if err != nil {
			return nil, err
		}
		selected, err = selectMemrtMaintenanceProviderV1(
			selected, registryProfile.HasSurfaceV1(),
		)
		if err != nil {
			return nil, err
		}
	}
	selected, err = SelectProviderV1(target, selected, registry)
	if err != nil {
		return nil, err
	}
	if kernelMemrtRequired {
		if err := ValidateKernelMemrtBindingV1(selected); err != nil {
			return nil, err
		}
	}
	return selected, nil
}

func ensureFullMemrtProviderV1(objects []*tobj.Object) ([]*tobj.Object, error) {
	var provider *tobj.Object
	for _, object := range objects {
		if !hasMemoryRuntimeProviderSymbolV1(object) {
			continue
		}
		if provider != nil {
			return nil, fmt.Errorf("kernel memrt binding has multiple Memory providers")
		}
		provider = object
	}
	if provider != nil {
		profile, err := memrt.ValidateProviderObject(provider)
		if err != nil {
			return nil, err
		}
		if profile != memrt.MemoryRuntimeProviderProfileV2Full {
			return nil, fmt.Errorf(
				"%s: Kernel capability requires the exact V2_FULL Memory provider",
				memoryKernelExtensionRequiredRebuildV1,
			)
		}
		return append([]*tobj.Object(nil), objects...), nil
	}
	built, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return nil, err
	}
	selected := append([]*tobj.Object(nil), objects...)
	return append(selected, built), nil
}

func hasMemoryRuntimeProviderSymbolV1(object *tobj.Object) bool {
	if object == nil {
		return false
	}
	for _, symbol := range object.Symbols {
		if len(symbol.Name) >= len("__tetra_memory_") &&
			symbol.Name[:len("__tetra_memory_")] == "__tetra_memory_" {
			return true
		}
	}
	return false
}

func ValidateKernelMemrtBindingV1(objects []*tobj.Object) error {
	var full *tobj.Object
	var maintenance *tobj.Object
	providers := make([]*tobj.Object, 0, 3)
	var surface *tobj.Object
	for _, object := range objects {
		if object == nil {
			continue
		}
		if profile, err := memrt.ValidateProviderObject(object); err == nil {
			if profile == memrt.MemoryRuntimeProviderProfileV2Full {
				if full != nil {
					return fmt.Errorf("kernel memrt binding has duplicate full Memory providers")
				}
				full = object
			}
		}
		if isMemrtMaintenanceObjectV1(object) {
			if maintenance != nil {
				return fmt.Errorf("kernel memrt binding has duplicate maintenance providers")
			}
			maintenance = object
		}
		if isExecutionKernelProviderObjectV1(object) {
			providers = append(providers, object)
		}
		if object.Module == ExecutionKernelSurfaceModuleV1 {
			if surface != nil {
				return fmt.Errorf("kernel memrt binding has duplicate Surface companions")
			}
			surface = object
		}
	}
	if full == nil {
		return fmt.Errorf(
			"%s: Kernel capability lacks the exact V2_FULL Memory provider",
			memoryKernelExtensionRequiredRebuildV1,
		)
	}
	if maintenance == nil {
		return fmt.Errorf(
			"%s: Kernel capability lacks the two-symbol companion provider",
			memoryKernelExtensionRequiredRebuildV1,
		)
	}
	if err := memrt.ValidateMaintenanceObject(maintenance); err != nil {
		return fmt.Errorf("%s: %w", memoryKernelExtensionDigestMismatchV1, err)
	}
	maintenanceSurface := maintenance.RequirementProfile.HasRequirement(
		tobj.ObjectRequirementOwnerSurfaceRenderV1,
	)
	if maintenanceSurface != (surface != nil) {
		return fmt.Errorf(
			"MEMRT3012 maintenance Surface owner closure disagrees with the Kernel provider set",
		)
	}
	if err := validateMemrtProviderSeparationV1(full, maintenance); err != nil {
		return err
	}
	if surface != nil {
		providers = append(providers, surface)
	}
	if err := ValidateLinuxX64ObjectsV1(providers); err != nil {
		return err
	}
	return validateNoPrivilegedMemrtRelocationsV1(objects)
}

func objectsRequireKernelMemrtV1(objects []*tobj.Object) bool {
	for _, object := range objects {
		if object != nil && object.RequirementProfile != nil &&
			object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
			return true
		}
	}
	return false
}

func isExecutionKernelProviderObjectV1(object *tobj.Object) bool {
	if object == nil {
		return false
	}
	for _, symbol := range object.Symbols {
		if isExecutionKernelProviderNameV1(symbol.Name) {
			return true
		}
	}
	return false
}
