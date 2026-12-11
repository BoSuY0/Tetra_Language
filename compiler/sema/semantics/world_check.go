package semantics

import (
	"context"
	"fmt"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/renderir"
)

func Check(prog *frontend.Program) (*CheckedProgram, error) {
	if prog == nil {
		return nil, fmt.Errorf("no program provided")
	}
	file := &frontend.FileAST{
		Module:       "",
		Capsules:     prog.Capsules,
		Enums:        prog.Enums,
		Structs:      prog.Structs,
		States:       prog.States,
		Views:        prog.Views,
		Actors:       prog.Actors,
		Protocols:    prog.Protocols,
		TypeAliases:  prog.TypeAliases,
		TargetGuards: prog.TargetGuards,
		Extensions:   prog.Extensions,
		Impls:        prog.Impls,
		Funcs:        prog.Funcs,
		Tests:        prog.Tests,
	}
	world := &module.World{
		EntryModule: "",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"": file},
	}
	return CheckWorldOpt(world, CheckOptions{RequireMain: true})
}

type CheckOptions struct {
	Context                     context.Context `json:"-"`
	RequireMain                 bool
	EnableILP32NativeScalars    bool
	TargetTriple                string
	CanonicalAggregateReleaseV1 bool
	StackfulAwait               bool
	RenderCaps                  renderir.TargetCaps `json:",omitzero"`
	// ExplicitMemoryRuntimeV2 is true only when the build explicitly selected
	// the V2 memory runtime, never for the auto memory-runtime route. It is
	// copied into every CheckedFunc and admits the PLIR conditional consume
	// join release. Together with CanonicalAggregateReleaseV1 it also enables
	// the aggregate collection rules (aggregate_collection_field_v1.go) and
	// the collection defer replay; every other canonical rule keys off
	// CanonicalAggregateReleaseV1 alone.
	ExplicitMemoryRuntimeV2      bool
	PlanCollectionFieldResultsV1 bool

	// Source construction records these frames for the final check-time guard.
	fixedArrayFramesV8 map[string]bool

	globalOwnedFramesV10 map[*frontend.FuncDecl]*globalOwnedFrameV10

	// String array source proof must have a checked record release contract.
	ownedStringArrayFramesV10 map[string]bool

	// Eager String expression staging still needs a checked frame release contract.
	ownedStringExpressionFramesV10 map[string]bool

	// A staged throwing sum must retain the ordinary frame release contract.
	throwingHeapSumFramesV12 map[string]bool

	// CachedFunctions are accepted only from a caller that has verified the
	// exact function AST and every public dependency contract unchanged. They
	// skip body analysis while declarations, whole-world topology and final app
	// conventions are still checked from the current source world.
	CachedFunctions map[string]CheckedFunc
	CachedFuncSigs  map[string]FuncSig
}

func CheckWorld(world *module.World) (*CheckedProgram, error) {
	return CheckWorldOpt(world, CheckOptions{RequireMain: true})
}
