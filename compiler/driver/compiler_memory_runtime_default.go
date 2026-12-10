package driver

import (
	"errors"
	"fmt"

	"tetra_language/compiler/driver/buildapi"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/driver/ramcontract"
	"tetra_language/compiler/ir/allocplan"
	ctarget "tetra_language/compiler/target"
)

type MemoryRuntimeSelectionV8 = buildapi.MemoryRuntimeSelectionV8

// The single-route builder retains every existing admission and trust check.
// Auto completes one private V2 candidate and publishes only its success.
// A refusal permits another code generation route only if it needs no legacy heap.
func buildFileWithStatsOptAndCodegenSelection(
	inputPath, outputPath, target string,
	opt BuildOptions,
	explicitSelection *buildnative.CodegenSelection,
) (stats *BuildStats, err error) {
	op, err := beginCompilerOperation("compiler.build")
	if err != nil {
		return nil, err
	}
	defer op.Finish(&err)
	return op.buildFile(inputPath, outputPath, target, opt, explicitSelection)
}

func (op compilerOperation) buildFile(
	inputPath, outputPath, target string,
	opt BuildOptions,
	explicitSelection *buildnative.CodegenSelection,
) (stats *BuildStats, err error) {
	if err := opt.ResolveOptimization(); err != nil {
		return nil, err
	}
	if err := validateProfileBuildOptions(target, outputPath, opt); err != nil {
		return nil, err
	}
	if opt.CPU != "" && opt.CPU != "baseline" {
		if explicitSelection != nil {
			return nil, fmt.Errorf("CPU tier conflicts with the sealed codegen selection")
		}
		tgt, err := ctarget.Parse(target)
		if err != nil {
			return nil, err
		}
		bound, err := buildnative.CPUSelectionForCurrentHost(tgt, opt)
		if err != nil {
			return nil, err
		}
		// The sealed selection carries the tier through all allocator routes and caches.
		opt.CPU = ""
		return op.buildFileWithBoundIntelSelection(inputPath, outputPath, target, opt, bound)
	}
	opt.CPU = ""
	observation := entryledger.BeginBuild(inputPath, outputPath, target, opt, explicitSelection != nil)
	if observation != nil {
		defer func() { observation.Finish(stats, err) }()
	}
	if err := resolveMemoryRuntimePolicyForBuild(&opt); err != nil {
		return nil, err
	}
	choice := MemoryRuntimeSelectionV8{
		RequestedPolicy: memoryRuntimePolicyNameV8(opt.MemoryRuntimePolicy),
		SelectedRoute:   "unchanged-target",
	}
	tgt, targetErr := ctarget.Parse(target)
	freestanding := opt.Freestanding || targetErr == nil && tgt.OS == ctarget.OSFreestanding
	configuresActors := opt.ActorMailboxBytes != 0 || opt.ActorMailboxDepth != 0 ||
		opt.ActorLimit != 0 || opt.ActorWorkers != 0
	if configuresActors && targetErr == nil &&
		(tgt.Triple != "linux-x64" || freestanding || opt.Emit != EmitExe ||
			opt.RuntimeObjectPath != "") {
		return nil, fmt.Errorf("actor limits require the Linux x64 builtin scheduler")
	}
	if opt.MemoryRuntimePolicy == MemoryRuntimeNone && !freestanding && targetErr == nil {
		return nil, fmt.Errorf("allocator none requires a freestanding build")
	}
	if opt.MemoryRuntimePolicy == MemoryRuntimeNone {
		opt.FailIfHeap = true
	}
	if freestanding {
		if opt.MemoryRuntimePolicy == MemoryRuntimeV2 {
			return nil, fmt.Errorf("the global allocator is unavailable in a freestanding build")
		}
		choice.SelectedRoute = "none"
	}
	var candidateError error
	checkImplicitHeap := !opt.FailIfHeap
	if targetErr == nil && tgt.Triple == "linux-x64" && opt.Emit == EmitExe &&
		!opt.InterfaceOnly && !freestanding {
		switch opt.MemoryRuntimePolicy {
		case MemoryRuntimeV2:
			choice.SelectedRoute = "v2"
		case MemoryRuntimeLegacy:
			choice.SelectedRoute = "legacy"
		case MemoryRuntimeAuto:
			choice.SelectedRoute = "v2"
			v2 := opt
			v2.MemoryRuntimePolicy = MemoryRuntimeV2
			v2.MemoryRuntimeV2 = true
			stats, err := buildDefaultMemoryRuntimeV2V10(
				inputPath, outputPath, target, v2, explicitSelection, &choice,
			)
			if err == nil {
				if stats != nil {
					stats.MemoryRuntimeSelection = &choice
				}
				return stats, nil
			}
			if errors.Is(err, allocplan.ErrCollectionFieldCleanupV1) ||
				errors.Is(err, allocplan.ErrFlatOptionalCaptureV4) {
				return nil, err
			}
			choice.SelectedRoute = "previous-default"
			choice.V2Refusal = err.Error()
			candidateError = err
			opt.FailIfHeap = true
		}
	}
	if candidateError != nil {
		stats, err = buildAutoMemoryRuntimeTransaction(
			inputPath, outputPath, target, opt, explicitSelection, &choice,
		)
	} else {
		stats, err = buildFileWithStatsOptAndSingleMemoryRouteV8(
			inputPath, outputPath, target, opt, explicitSelection,
		)
	}
	if err != nil {
		var refusal ramcontract.EnforcementError
		if candidateError != nil && checkImplicitHeap && errors.As(err, &refusal) &&
			refusal.Rule == "RAM_CONTRACT_HEAP" {
			return stats, fmt.Errorf("global allocator unavailable for %s; "+
				"select --allocator=arena for process-lifetime storage: %w",
				refusal.Function, candidateError)
		}
		return stats, err
	}
	if stats != nil {
		stats.MemoryRuntimeSelection = &choice
	}
	if candidateError == nil && (opt.Explain || opt.EmitMemoryReport) {
		if err := writeReport(outputPath+".memory-runtime.json", choice); err != nil {
			return stats, err
		}
	}
	return stats, nil
}

func memoryRuntimePolicyNameV8(policy MemoryRuntimePolicy) string {
	switch policy {
	case MemoryRuntimeV2:
		return "v2"
	case MemoryRuntimeLegacy:
		return "legacy"
	case MemoryRuntimeNone:
		return "none"
	default:
		return "auto"
	}
}
