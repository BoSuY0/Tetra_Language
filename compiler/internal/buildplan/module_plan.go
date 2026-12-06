package buildplan

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildlink"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/codegenvariant"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

type ModuleBuildJob struct {
	Module  string
	SrcHash [32]byte
	DepHash [32]byte
}

type ModuleBuildPlan struct {
	Modules                   []string
	PublicAPIHashes           map[string]string
	MemoryPlanDigests         map[string]string
	MemoryLoweringDigests     map[string]string
	ObjectRequirementProfiles map[string]tobj.ObjectRequirementProfileV1
	BuildTag                  string
	ObjectCacheTag            string
	TargetTriple              string
	CodegenCacheVariant       cache.CodegenCacheVariant
	ObjectsByModule           map[string]*tobj.Object
	ObjectlessModules         map[string]bool
	ToCompile                 []ModuleBuildJob
}

func SourceModules(world *module.World) []string {
	if world == nil || world.ByModule == nil {
		return nil
	}
	modules := make([]string, 0, len(world.ByModule))
	for moduleName := range world.ByModule {
		if world.InterfaceModules[moduleName] {
			continue
		}
		modules = append(modules, moduleName)
	}
	sort.Strings(modules)
	return modules
}

func BuildTagFromOptions(
	opt buildapi.BuildOptions,
	linkedObjects []buildlink.LinkedObject,
) string {
	var tags []string
	if opt.IslandsDebug {
		tags = append(tags, "islands-debug")
	}
	if opt.DebugInfo {
		tags = append(tags, "debug-info")
	}
	if opt.NativeFaultDiagnostics {
		tags = append(tags, "native-faults")
	}
	if opt.ReleaseOptimize {
		tags = append(tags, "release-opt")
	}
	level := opt.Optimization.Effective(opt.ReleaseOptimize)
	if level != "0" {
		tags = append(tags, "opt="+string(level))
	}
	if opt.SurfaceInspectorEnabled {
		tags = append(tags, "surface-inspector")
	}
	if opt.InterfaceOnly {
		tags = append(tags, "interface-only")
	}
	if opt.EmitRuntimeHeapTelemetry {
		tags = append(tags, "runtime-heap-telemetry")
	}
	if opt.OwnedAllocDropLowering {
		tags = append(tags, "owned-alloc-drop-v1")
	}
	if opt.PhysicalOwnerTokenABI {
		tags = append(tags, "linux-x64-call-abi-v3")
	}
	if opt.MemoryRuntimeV2 {
		tags = append(
			tags,
			"linux-x64-memory-runtime-v2+hidden-memory-call-abi-v3",
		)
	}
	if opt.SurfaceHostRequired {
		tags = append(
			tags,
			"surface-host="+opt.SurfaceHostDriver+":"+opt.SurfaceHostProtocol+":"+opt.SurfaceHostSocketPath,
		)
	}
	if len(linkedObjects) > 0 {
		entries := make([]string, 0, len(linkedObjects))
		for _, linked := range linkedObjects {
			moduleName := ""
			if linked.Object != nil {
				moduleName = linked.Object.Module
			}
			entries = append(
				entries,
				fmt.Sprintf("%s:%x", moduleName, linked.ContentHash),
			)
		}
		sort.Strings(entries)
		tags = append(tags, "link="+strings.Join(entries, ","))
	}
	return strings.Join(tags, "+")
}

func WithStackAllocationBuildTag(buildTag string) string {
	if buildTag == "" {
		return "alloc-stack-v1"
	}
	return buildTag + "+alloc-stack-v1"
}

func ModuleLocalFunctionSigDeps(
	moduleName string,
	sigMap map[string]semantics.FuncSig,
) []string {
	names := make([]string, 0)
	for name := range sigMap {
		if cache.ModuleOf(name) == moduleName {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func ModuleLocalTypeSigDeps(moduleName string, typeSigMap map[string]string) []string {
	names := make([]string, 0)
	for name := range typeSigMap {
		if cache.ModuleOf(name) == moduleName {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func SortStats(stats *buildapi.BuildStats) {
	if stats == nil {
		return
	}
	sort.Strings(stats.CacheHits)
	sort.Strings(stats.CompiledModules)
	sort.Strings(stats.LoweredModules)
}

func ObjectsFromModulePlan(plan ModuleBuildPlan) ([]*tobj.Object, error) {
	expectedVariant := plan.CodegenCacheVariant.Discriminator()
	if _, err := cache.NewCodegenCacheVariant(expectedVariant); err != nil {
		return nil, fmt.Errorf("module build plan: %w", err)
	}
	if plan.TargetTriple == "" {
		return nil, fmt.Errorf("module build plan: missing target triple")
	}
	tgt, err := ctarget.Parse(plan.TargetTriple)
	if err != nil {
		return nil, fmt.Errorf("module build plan target: %w", err)
	}
	if tgt.Triple != plan.TargetTriple {
		return nil, fmt.Errorf(
			"module build plan target %q is not canonical; use %q",
			plan.TargetTriple,
			tgt.Triple,
		)
	}
	if err := codegenvariant.ValidateIntelTargetBinding(
		plan.TargetTriple,
		expectedVariant,
	); err != nil {
		return nil, fmt.Errorf("module build plan: %w", err)
	}
	objects := make([]*tobj.Object, 0, len(plan.Modules))
	for _, moduleName := range plan.Modules {
		obj := plan.ObjectsByModule[moduleName]
		if obj == nil {
			if plan.ObjectlessModules[moduleName] {
				continue
			}
			return nil, fmt.Errorf("missing object for module '%s'", moduleName)
		}
		if obj.CodegenCacheVariant != expectedVariant {
			return nil, fmt.Errorf(
				("module %q codegen cache variant %q does not match " +
					"module build plan %q"),
				moduleName,
				obj.CodegenCacheVariant,
				expectedVariant,
			)
		}
		if obj.Target != plan.TargetTriple {
			return nil, fmt.Errorf(
				"module %q target %q does not match module build plan target %q",
				moduleName,
				obj.Target,
				plan.TargetTriple,
			)
		}
		if err := codegenvariant.ValidateIntelTargetBinding(
			obj.Target,
			obj.CodegenCacheVariant,
		); err != nil {
			return nil, fmt.Errorf("module %q: %w", moduleName, err)
		}
		if err := x64.ValidatePersistedEmittedISARequirement(
			obj.EmittedISARequirement,
			obj.CodegenCacheVariant,
		); err != nil {
			return nil, fmt.Errorf(
				"module %q emitted ISA requirement: %w",
				moduleName,
				err,
			)
		}
		objects = append(objects, obj)
	}
	return objects, nil
}
