package compiler

import (
	"os"
	"path/filepath"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildnative"
	ctarget "tetra_language/compiler/target"
)

type MemoryRuntimeSelectionV8 = buildapi.MemoryRuntimeSelectionV8

// The single-route builder retains every existing admission and trust check.
// Auto probes that complete route with the explicit V2 policy, then rebuilds
// at the requested path. A refusal starts a fresh previous-default transaction.
func buildFileWithStatsOptAndCodegenSelection(
	inputPath, outputPath, target string,
	opt BuildOptions,
	explicitSelection *buildnative.CodegenSelection,
) (*BuildStats, error) {
	if err := resolveMemoryRuntimePolicyForBuild(&opt); err != nil {
		return nil, err
	}
	previousDefault := opt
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
			choice.SelectedRoute = "previous-default"
			v2 := opt
			v2.MemoryRuntimePolicy = MemoryRuntimeV2
			v2.MemoryRuntimeV2 = true
			if err := probeDefaultMemoryRuntimeV2V8(
				inputPath, outputPath, target, v2, explicitSelection,
			); err == nil {
				opt = v2
				choice.SelectedRoute = "v2"
			} else {
				choice.V2Refusal = err.Error()
			}
		}
	}
	stats, err := buildFileWithStatsOptAndSingleMemoryRouteV8(
		inputPath, outputPath, target, opt, explicitSelection,
	)
	if err != nil && choice.RequestedPolicy == "auto" && choice.SelectedRoute == "v2" {
		// A path-bound report or final output can still refuse after the probe.
		// Recheck the previous route rather than publishing failed V2 authority.
		choice.SelectedRoute = "previous-default"
		choice.V2Refusal = err.Error()
		opt = previousDefault
		stats, err = buildFileWithStatsOptAndSingleMemoryRouteV8(
			inputPath, outputPath, target, opt, explicitSelection,
		)
	}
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

func probeDefaultMemoryRuntimeV2V8(
	inputPath, outputPath, target string,
	opt BuildOptions,
	selection *buildnative.CodegenSelection,
) error {
	// Keep private artifacts on the output filesystem. Never remove user files.
	dir, err := os.MkdirTemp(filepath.Dir(outputPath), ".tetra-v2-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Reports can contain path-bound authority. The selected build emits them
	// at the original path; the probe must not publish a custom report path.
	opt.Explain = false
	opt.EmitPLIR = false
	opt.EmitProof = false
	opt.EmitAllocReport = false
	opt.EmitBoundsReport = false
	opt.EmitMemoryReport = false
	opt.EmitRAMContractReport = false
	opt.EmitCompilerPhaseReport = false
	opt.CompilerPhaseReportPath = ""
	if opt.EmitRuntimeHeapTelemetry && opt.RuntimeHeapTelemetryProgram == "" {
		opt.RuntimeHeapTelemetryProgram = filepath.Base(outputPath)
	}
	_, err = buildFileWithStatsOptAndSingleMemoryRouteV8(
		inputPath, filepath.Join(dir, filepath.Base(outputPath)), target, opt, selection, true,
	)
	return err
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
