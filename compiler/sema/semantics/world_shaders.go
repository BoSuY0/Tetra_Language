package semantics

import (
	"maps"
	"slices"

	"tetra_language/compiler/frontend/module"
	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/sema/shader"
)

// Keep shader declarations out of the executable's host function graph.
func partitionShaders(
	world *module.World, opt CheckOptions,
) (*module.World, *renderir.Module, error) {
	var host *module.World
	var render renderir.Module
	for i, file := range world.Files {
		if !slices.ContainsFunc(file.Funcs, func(fn *frontend.FuncDecl) bool {
			return fn.Shader.Stage != ""
		}) {
			continue
		}
		if err := opt.cancellation(); err != nil {
			return nil, nil, err
		}
		checked, err := shader.CheckFile(file, opt.RenderCaps)
		if err != nil {
			return nil, nil, err
		}
		for _, kernel := range checked.Kernels {
			kernel.Name = qualifyName(file.Module, kernel.Name)
			render.Kernels = append(render.Kernels, kernel)
		}
		if host == nil {
			copyWorld := *world
			copyWorld.Files = slices.Clone(world.Files)
			copyWorld.ByModule = maps.Clone(world.ByModule)
			host = &copyWorld
		}
		copyFile := *file
		copyFile.Funcs = make([]*frontend.FuncDecl, 0, len(file.Funcs)-len(checked.Kernels))
		for _, f := range file.Funcs {
			if f.Shader.Stage == "" {
				copyFile.Funcs = append(copyFile.Funcs, f)
			}
		}
		host.Files[i] = &copyFile
		for name, source := range host.ByModule {
			if source == file {
				host.ByModule[name] = &copyFile
			}
		}
	}
	if host == nil {
		return world, nil, nil
	}
	if err := renderir.Validate(render); err != nil {
		return nil, nil, err
	}
	return host, &render, nil
}
