package compiler

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

func emitNativeObjectWorld(
	output string, tgt ctarget.Target, opt BuildOptions, world *World,
	checked *semantics.CheckedProgram, lowering *lower.ProgramResult,
) (*BuildStats, error) {
	if !ctarget.HasNativeCABI(tgt.Triple) {
		return nil, fmt.Errorf("native relocatable objects are not supported for %s", tgt.Triple)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		return nil, fmt.Errorf("missing native object backend for %s", tgt.Triple)
	}
	codegen := backend.codegen(nativeCodegenOptionsForTarget(tgt, opt))
	modules := make([]string, 0, len(world.ByModule))
	for name := range world.ByModule {
		modules = append(modules, name)
	}
	slices.Sort(modules)
	var objects []*Object
	stats := &BuildStats{}
	for _, name := range modules {
		funcs, err := lowering.ModuleFuncs(name)
		if err != nil {
			return nil, err
		}
		if len(funcs) == 0 {
			continue
		}
		if err := validateTargetAtomicIR(funcs, tgt); err != nil {
			return nil, err
		}
		obj, err := codegen(funcs, checked.GlobalDataByModule[name])
		if err != nil {
			return nil, err
		}
		obj.Target, obj.Module = tgt.Triple, name
		objects = append(objects, obj)
		stats.CompiledModules = append(stats.CompiledModules, name)
		stats.LoweredModules = append(stats.LoweredModules, name)
	}
	if err := verifyOrdinaryNativeObjects(objects); err != nil {
		return nil, err
	}
	if tgt.OS != ctarget.OSWindows {
		var err error
		objects, err = scalarrt.SelectProvider(tgt.Triple, objects)
		if err != nil {
			return nil, err
		}
	}
	if err := buildnative.WriteNativeArtifact(output, tgt.Triple, opt, objects); err != nil {
		return nil, err
	}
	applyBuildSourceProvenance(stats, world)
	return stats, nil
}
