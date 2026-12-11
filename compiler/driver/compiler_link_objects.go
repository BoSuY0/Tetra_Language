package driver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	buildapi "tetra_language/compiler/driver/buildapi"
	"tetra_language/compiler/driver/buildlink"
	"tetra_language/compiler/driver/buildplan"
	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/sema/semantics"
)

func loadWorldForBuild(inputPath string, opt BuildOptions) (*World, error) {
	if opt.BoundUnits != nil {
		w, err := opt.BoundUnits.BindUnits(opt.ProjectRoot)
		if err != nil {
			return nil, err
		}
		if w.EntryPath != inputPath || w.Root != opt.ProjectRoot {
			return nil, fmt.Errorf("portable entry point differs from the bound world")
		}
		return w, nil
	}
	if opt.ProjectRoot == "" && len(opt.SourceRoots) == 0 &&
		len(opt.DependencyRoots) == 0 && opt.Capsule == nil {
		return module.LoadWorld(inputPath)
	}
	return module.LoadWorldOpt(inputPath, module.LoadOptions{
		Capsule:         opt.Capsule,
		Root:            opt.ProjectRoot,
		SourceRoots:     opt.SourceRoots,
		DependencyRoots: opt.DependencyRoots,
		PrimaryWins:     opt.PrimaryModuleOverrides,
	})
}

func rejectInterfaceModulesForCodegen(world *World) error {
	modules := sortedInterfaceModules(world)
	if len(modules) == 0 {
		return nil
	}
	return fmt.Errorf(
		("interface-only module '%s' cannot be linked; use --interface-" +
			"only or provide source/object implementation"),
		modules[0],
	)
}

func readLinkObjects(paths []string, target string) ([]linkedObject, error) {
	linked, err := buildlink.ReadLinkObjects(paths, target)
	if err != nil {
		return nil, err
	}
	return rootLinkedObjects(linked), nil
}

func validateLinkedObjectSymbols(current linkedObject, seen map[string]linkedObject) error {
	buildSeen := make(map[string]buildlink.LinkedObject, len(seen))
	for name, linked := range seen {
		buildSeen[name] = buildLinkedObject(linked)
	}
	if err := buildlink.ValidateLinkedObjectSymbols(
		buildLinkedObject(current),
		buildSeen,
	); err != nil {
		return err
	}
	for name, linked := range buildSeen {
		if _, exists := seen[name]; !exists {
			seen[name] = rootLinkedObject(linked)
		}
	}
	return nil
}

func validateInterfaceImplementationProviders(
	world *World,
	checked *semantics.CheckedProgram,
	linked []linkedObject,
) error {
	return buildlink.ValidateInterfaceImplementationProviders(
		world,
		checked,
		buildLinkedObjects(linked),
	)
}

func validateInterfaceImplementationSymbols(
	world *World,
	checked *semantics.CheckedProgram,
	module string,
	obj *Object,
	path string,
) error {
	return buildlink.ValidateInterfaceImplementationSymbols(world, checked, module, obj, path)
}

func unsupportedInterfaceModuleGenericSymbols(world *World, module string) []string {
	return buildlink.UnsupportedInterfaceModuleGenericSymbols(world, module)
}

func expectedInterfaceModuleSymbols(world *World, module string) []string {
	return buildlink.ExpectedInterfaceModuleSymbols(world, module)
}

func qualifyObjectSymbol(module, name string) string {
	return buildlink.QualifyObjectSymbol(module, name)
}

func interfaceOnlyBuildStats(world *World) *BuildStats {
	stats := &BuildStats{InterfaceModules: sortedInterfaceModules(world)}
	applyBuildSourceProvenance(stats, world)
	return stats
}

func applyBuildSourceProvenance(stats *BuildStats, world *World) {
	if stats == nil || world == nil {
		return
	}
	units := make([]buildapi.BuildSourceUnit, 0, len(world.Files))
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		module := file.Module
		if module == "" {
			module = "__entry"
		}
		digest := sha256.Sum256(file.Src)
		if file.Src == nil && file.UnitDigest != ([32]byte{}) {
			digest = file.UnitDigest
		}
		units = append(units, buildapi.BuildSourceUnit{
			Module: module,
			SHA256: fmt.Sprintf("%x", digest[:]),
		})
	}
	sort.Slice(units, func(i, j int) bool {
		if units[i].Module != units[j].Module {
			return units[i].Module < units[j].Module
		}
		return units[i].SHA256 < units[j].SHA256
	})
	raw, err := json.Marshal(units)
	if err != nil {
		panic("compiler: source provenance JSON marshal failed: " + err.Error())
	}
	closure := sha256.Sum256(raw)
	stats.CompilerVersion = version.CompilerVersion
	stats.SourceClosureSHA256 = fmt.Sprintf("%x", closure[:])
	stats.SourceUnits = units
}

func sortedInterfaceModules(world *World) []string {
	return buildlink.SortedInterfaceModules(world)
}

func buildLinkedObject(linked linkedObject) buildlink.LinkedObject {
	return buildlink.LinkedObject{
		Path:        linked.path,
		Object:      linked.obj,
		ContentHash: linked.contentHash,
	}
}

func rootLinkedObject(linked buildlink.LinkedObject) linkedObject {
	return linkedObject{
		path:        linked.Path,
		obj:         linked.Object,
		contentHash: linked.ContentHash,
	}
}

func buildLinkedObjects(linked []linkedObject) []buildlink.LinkedObject {
	if len(linked) == 0 {
		return nil
	}
	out := make([]buildlink.LinkedObject, 0, len(linked))
	for _, item := range linked {
		out = append(out, buildLinkedObject(item))
	}
	return out
}

func rootLinkedObjects(linked []buildlink.LinkedObject) []linkedObject {
	if len(linked) == 0 {
		return nil
	}
	out := make([]linkedObject, 0, len(linked))
	for _, item := range linked {
		out = append(out, rootLinkedObject(item))
	}
	return out
}

func linkedObjectObjects(linked []linkedObject) []*Object {
	if len(linked) == 0 {
		return nil
	}
	out := make([]*Object, 0, len(linked))
	for _, item := range linked {
		out = append(out, item.obj)
	}
	return out
}

func buildTagFromOptions(opt BuildOptions, linkedObjects []linkedObject) string {
	return buildplan.BuildTagFromOptions(opt, buildLinkedObjects(linkedObjects))
}
