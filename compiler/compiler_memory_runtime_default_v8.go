package compiler

import (
	"errors"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/entryledger"
	ctarget "tetra_language/compiler/target"
)

type MemoryRuntimeSelectionV8 = buildapi.MemoryRuntimeSelectionV8

// The single-route builder retains every existing admission and trust check.
// Auto completes one private V2 candidate and publishes only its success.
// A refusal starts a fresh previous-default transaction.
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

func (compilerOperation) buildFile(
	inputPath, outputPath, target string,
	opt BuildOptions,
	explicitSelection *buildnative.CodegenSelection,
) (stats *BuildStats, err error) {
	if err := opt.ResolveOptimization(); err != nil {
		return nil, err
	}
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
	if targetErr == nil && tgt.Triple == "linux-x64" && opt.Emit == EmitExe &&
		!opt.InterfaceOnly {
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
		}
	}
	stats, err = buildFileWithStatsOptAndSingleMemoryRouteV8(
		inputPath, outputPath, target, opt, explicitSelection,
	)
	if err != nil {
		return stats, err
	}
	if stats != nil {
		stats.MemoryRuntimeSelection = &choice
	}
	if opt.Explain || opt.EmitMemoryReport {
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
	default:
		return "auto"
	}
}
