package cmd

import (
	"fmt"
	"slices"

	todex "tetra_language/cli/internal/cmd/materialize"
	"tetra_language/cli/internal/econet"
	materializer "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/ir/tsir"
)

func (cli cliInvocation) resolveTodexInput(
	input string,
) (todex.Source, error) {
	return cli.resolveBundleInput(input, nil)
}

func (cli cliInvocation) resolveBundleInput(
	input string, envelope *capsuleManifest,
) (todex.Source, error) {
	entry, world, project, err := cli.resolveCLIInput(input)
	source := todex.Source{Entry: entry, Options: materializer.SourceOptions{
		World: world, ImplicitAllow: project == nil || !project.Found,
	}}
	if entry != "" {
		source.Inputs = []string{entry}
	}
	if err != nil {
		return source, err
	}
	if source.Options.ImplicitAllow {
		if envelope != nil {
			return source, fmt.Errorf("EcoNet: expected a Capsule project")
		}
		return source, nil
	}
	if envelope != nil {
		*envelope = project.Manifest
	}
	source.Inputs = append(source.Inputs, project.CapsulePath)
	if project.LockPath != "" {
		source.Inputs = append(source.Inputs, project.LockPath)
	}
	if err := validateDiscoveredProjectLock(project, ""); err != nil {
		return source, err
	}
	for _, manifest := range project.Manifests {
		if !manifest.Native.Empty() {
			return source, fmt.Errorf("Todex: native inputs are not portable")
		}
	}
	for _, permission := range project.Manifest.Permissions {
		switch permission {
		case "io":
			source.Options.Allow |= tsir.IO
		case "surface":
			source.Options.Allow |= tsir.Surface
		case "ffi.deny":
			continue
		case `ffi.allow("tetra://packages/tetra-ui")`,
			`ffi.allow("tetra://packages/tetra-surface")`:
			if !slices.Contains(project.Manifest.Permissions, "surface") {
				return source, fmt.Errorf("Todex: provider delegation requires surface")
			}
		case "link":
			if !slices.Contains(project.Manifest.Permissions, "surface") {
				return source, fmt.Errorf("Todex: arbitrary native linking is unavailable")
			}
			source.Options.Allow |= tsir.SurfaceLibrary
		default:
			if envelope != nil && econet.ServiceScope(permission) {
				// The signed revision binds this scope. It grants no TSIR host operation.
				continue
			}
			return source, fmt.Errorf("Todex: unsupported Capsule permission %q", permission)
		}
	}
	return source, nil
}
