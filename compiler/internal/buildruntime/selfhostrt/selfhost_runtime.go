package selfhostrt

import (
	"crypto/sha256"
	"sync"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

type preparedRuntimeKey struct {
	target       string
	filename     string
	sourceSHA256 [sha256.Size]byte
}

type preparedRuntime struct {
	funcs      []ir.IRFunc
	dataPrefix [][]byte
	err        error
}

type preparedRuntimeEntry struct {
	once   sync.Once
	result preparedRuntime
}

// Production callers use a fixed set of compiler-embedded sources. The source
// digest keeps each prepared lowering bound to its exact input bytes.
var preparedRuntimeCache sync.Map

func BuildEmbeddedSelfHostRuntimeObject(
	target string,
	src []byte,
	filename string,
	codegen func([]ir.IRFunc, [][]byte) (*tobj.Object, error),
) (*tobj.Object, error) {
	prepared := loadPreparedRuntime(target, src, filename)
	if prepared.err != nil {
		return nil, prepared.err
	}
	obj, err := codegen(
		cloneRuntimeFuncs(prepared.funcs),
		cloneRuntimeDataPrefix(prepared.dataPrefix),
	)
	if err != nil {
		return nil, err
	}
	obj.Target = target
	obj.Module = "__selfhostrt"
	return obj, nil
}

func loadPreparedRuntime(target string, src []byte, filename string) preparedRuntime {
	key := preparedRuntimeKey{
		target:       target,
		filename:     filename,
		sourceSHA256: sha256.Sum256(src),
	}
	value, _ := preparedRuntimeCache.LoadOrStore(key, &preparedRuntimeEntry{})
	entry := value.(*preparedRuntimeEntry)
	entry.once.Do(func() {
		entry.result = prepareRuntime(target, src, filename)
	})
	return entry.result
}

func prepareRuntime(target string, src []byte, filename string) preparedRuntime {
	file, err := frontend.ParseFile(src, filename)
	if err != nil {
		return preparedRuntime{err: err}
	}
	file.Path = filename

	world := &module.World{
		EntryPath:   filename,
		EntryModule: file.Module,
		Root:        "<embedded>",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}

	checked, err := semantics.CheckWorldOpt(
		world,
		semantics.CheckOptions{RequireMain: false},
	)
	if err != nil {
		return preparedRuntime{err: err}
	}

	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target:    target,
		AllocPlan: selfHostAllocPlanOptions(target),
	})
	if err != nil {
		return preparedRuntime{err: err}
	}
	lowering, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		selfHostLowerOptions(target),
	)
	if err != nil {
		return preparedRuntime{err: err}
	}
	if err := state.ApplyLowering(lowering.Program, lowering.Evidence); err != nil {
		return preparedRuntime{err: err}
	}
	if err := validation.ValidateAllocationLowering(state.Plan, lowering.Program); err != nil {
		return preparedRuntime{err: err}
	}
	funcs, err := lowering.ModuleFuncs(world.EntryModule)
	if err != nil {
		return preparedRuntime{err: err}
	}

	dataPrefix := checked.GlobalDataByModule[world.EntryModule]
	return preparedRuntime{
		funcs:      cloneRuntimeFuncs(funcs),
		dataPrefix: cloneRuntimeDataPrefix(dataPrefix),
	}
}

func cloneRuntimeFuncs(funcs []ir.IRFunc) []ir.IRFunc {
	cloned := append([]ir.IRFunc(nil), funcs...)
	for index := range cloned {
		fn := &cloned[index]
		fn.ParamScalarKinds = append([]ir.IRScalarKindV1(nil), fn.ParamScalarKinds...)
		fn.LocalScalarKinds = append([]ir.IRScalarKindV1(nil), fn.LocalScalarKinds...)
		fn.ReturnScalarKinds = append([]ir.IRScalarKindV1(nil), fn.ReturnScalarKinds...)
		fn.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
		fn.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
		for instrIndex := range fn.Instrs {
			instr := &fn.Instrs[instrIndex]
			instr.Str = append([]byte(nil), instr.Str...)
		}
	}
	return cloned
}

func cloneRuntimeDataPrefix(dataPrefix [][]byte) [][]byte {
	cloned := make([][]byte, len(dataPrefix))
	for index, blob := range dataPrefix {
		cloned[index] = append([]byte(nil), blob...)
	}
	return cloned
}

func selfHostAllocPlanOptions(target string) allocplan.Options {
	return allocplan.Options{
		EnableStackLowering:    selfHostTargetSupportsStackAllocationLowering(target),
		EnableSmallHeapRuntime: target == "linux-x64",
		EnableRegionPlanning:   target == "linux-x64",
		EnableRegionLowering:   target == "linux-x64",
	}
}

func selfHostLowerOptions(target string) lower.Options {
	return lower.Options{
		StackAllocationLowering: selfHostTargetSupportsStackAllocationLowering(
			target,
		),
		FunctionTempRegionLowering: target == "linux-x64",
	}
}

func selfHostTargetSupportsStackAllocationLowering(target string) bool {
	switch target {
	case "linux-x64", "macos-x64", "windows-x64":
		return true
	default:
		return false
	}
}
