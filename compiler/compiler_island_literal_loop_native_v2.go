package compiler

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

// This selector grants no object or output authority. The State-final proof
// and the existing fresh source/object/provider/link factories remain required.
func checkedLiteralIslandLoopSelectedShapeV2(
	checked *semantics.CheckedProgram, state *memorypipeline.State,
	result *lower.ProgramResult, target string, opt BuildOptions,
) bool {
	if target != "linux-x64" || opt.MemoryRuntimePolicy != MemoryRuntimeV2 || !opt.MemoryRuntimeV2 ||
		validateLoopCurrentOwnerNativeOptionsV1(opt) != nil || checked == nil || state == nil ||
		state.Plan == nil || result == nil || result.Program == nil ||
		len(state.Plan.LoopCurrentOwnerPhisV1) != 1 || len(state.Plan.LoopCurrentOwnerPhysicalV1) != 1 ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 ||
		state.Plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2 == nil ||
		state.Plan.LoopCurrentOwnerPhysicalV1[0].LiteralV2 == nil {
		return false
	}
	function := state.Plan.LoopCurrentOwnerPhisV1[0].Source.FunctionID
	if function == "" || state.Plan.LoopCurrentOwnerPhysicalV1[0].Function != function {
		return false
	}
	matches := 0
	for _, fn := range checked.Funcs {
		candidate, selected := semantics.CheckedLoopCurrentOwnerCandidateV1(fn, checked.Types)
		if selected {
			if fn.Name != function || candidate.LiteralV2 == nil || !fn.ExplicitMemoryRuntimeV2 {
				return false
			}
			matches++
		}
	}
	return matches == 1
}

func buildLiteralIslandLoopSelectedOutputV2(
	inputPath, outputPath, target string, opt BuildOptions, build checkedBuildWorld,
	state *memorypipeline.State, result *lower.ProgramResult,
	selection buildnative.CodegenSelection, linkedObjects []linkedObject,
) (*BuildStats, bool, error) {
	if len(linkedObjects) !=
		0 || build.world == nil || build.autoMemoryRuntimeRoute != autoMemoryRuntimeNone ||
		build.explicitIslandStaticSourceSnapshot == nil ||
		!checkedLiteralIslandLoopSelectedShapeV2(build.checked, state, result, target, opt) {
		return nil, false, nil
	}
	// Repeat the complete proof on the initially selected transaction before
	// asking a fresh file-backed factory to authenticate any emitted object.
	final, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
	if err != nil {
		return nil, true, err
	}
	if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
		final, state.Plan, result.Program, result.Program,
	); err != nil {
		return nil, true, err
	}
	if _, err := validation.CheckBoundsProofsWithPLIR(result.Program, state.PLIR); err != nil {
		return nil, true, err
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(inputPath, opt)
	if err != nil {
		return nil, true, err
	}
	if !checkedLiteralIslandLoopSelectedShapeV2(permit.build.checked, permit.state,
		permit.lowering, permit.target, permit.options) {
		return nil, true, fmt.Errorf("compiler: literal Island loop fresh selection changed")
	}
	if err := permit.verifySelectionV1(selection); err != nil {
		return nil, true, err
	}
	wire, err := p68WorldMetadataWireV3(build.world)
	if err != nil || !bytes.Equal(wire, permit.origin.worldWire) ||
		len(build.world.Files) != len(permit.origin.files) {
		return nil, true, fmt.Errorf("compiler: literal Island loop initial source identity changed")
	}
	for index, file := range build.world.Files {
		retained := permit.origin.files[index]
		if file.Module != retained.module || file.Path != retained.path ||
			file.InterfaceHash != retained.interfaceHash || !bytes.Equal(file.Src, retained.src) {
			return nil, true, fmt.Errorf("compiler: literal Island loop initial source bytes changed")
		}
		initialAST, initialErr := checkedSourceASTWithoutPositionsV2(file)
		freshAST, freshErr := checkedSourceASTWithoutPositionsV2(permit.build.world.Files[index])
		if initialErr != nil || freshErr != nil || !bytes.Equal(initialAST, freshAST) {
			return nil, true, fmt.Errorf("compiler: literal Island loop initial source AST changed")
		}
	}
	objects, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		return nil, true, err
	}
	providers, err := prepareLoopCurrentOwnerNativeProvidersV1(objects)
	if err != nil {
		return nil, true, err
	}
	image, err := freezeLoopCurrentOwnerNativeExecutableV1(providers)
	if err != nil {
		return nil, true, err
	}
	if err := writeLoopCurrentOwnerNativeExecutableV1(image, outputPath); err != nil {
		return nil, true, err
	}
	// The object origin retains its own immutable stats. Publish a separate
	// caller-facing copy only after the authenticated writer consumes authority.
	stats := *objects.stats
	stats.CodegenCacheVariant = permit.selection.CacheDiscriminator()
	return &stats, true, nil
}
