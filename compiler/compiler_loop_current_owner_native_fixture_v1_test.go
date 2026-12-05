package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	optimizer "tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/validation"
)

type loopCurrentOwnerNativeFixtureModeV1 struct {
	name         string
	heldFirst    bool
	debug        bool
	optimize     bool
	initialBytes int32
	bodyBytes    int32
	fatal        bool
}

func loopCurrentOwnerNativeFixtureModesV1() []loopCurrentOwnerNativeFixtureModeV1 {
	return []loopCurrentOwnerNativeFixtureModeV1{
		{name: "held-last/debug-false/optimize-false", initialBytes: 64, bodyBytes: 128},
		{
			name:         "held-last/debug-true/optimize-true",
			debug:        true,
			optimize:     true,
			initialBytes: 64,
			bodyBytes:    128,
		},
		{
			name:         "held-first/debug-false/optimize-true",
			heldFirst:    true,
			optimize:     true,
			initialBytes: 64,
			bodyBytes:    128,
		},
		{
			name:         "held-first/debug-true/optimize-false",
			heldFirst:    true,
			debug:        true,
			initialBytes: 64,
			bodyBytes:    128,
		},
		{
			name:         "normal-live-charge-reuse",
			optimize:     true,
			initialBytes: 1500000000,
			bodyBytes:    1500000000,
		},
		{
			name:         "debug-near-int32-fatal70-source",
			heldFirst:    true,
			debug:        true,
			initialBytes: 2147483631,
			bodyBytes:    2147483631,
			fatal:        true,
		},
	}
}

func loopCurrentOwnerNativeFixtureSourceV1(mode loopCurrentOwnerNativeFixtureModeV1) string {
	cases := "    case empty\n    case held(island)\n"
	if mode.heldFirst {
		cases = "    case held(island)\n    case empty\n"
	}
	main := `    if step(0) != 0:
        return 11
    if step(1) != 1:
        return 12
    if step(3) != 3:
        return 13
    if step(3) != 3:
        return 14
    return 0
`
	if mode.fatal {
		// A future native test must reject either return and separately prove
		// the fatal-70 cause. Source/IR validation cannot prove that cause.
		main = `    if step(1) == 1:
        return 91
    return 92
`
	}
	return fmt.Sprintf(`enum Inner:
%sfunc step(limit: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(%d))
        var index: Int = 0
        while index < limit:
            value = Inner.held(core.island_new(%d))
            index = index + 1
        return index
func main() -> Int
uses alloc, islands, mem:
%s`, cases, mode.initialBytes, mode.bodyBytes, main)
}

// This checks original source through the real build loader, normal lower,
// public State commit, and the independent final verifier. The main assertions
// are future native oracles. No Tetra object, native output, or loop is executed.
// Large capacities are source/IR only; no budget or physical unmap is proved.
func TestLoopCurrentOwnerNativeFixtureV1SourceIR(t *testing.T) {
	t.Parallel()
	var passNames []string
	for _, pass := range optimizer.RegisteredPasses() {
		passNames = append(passNames, pass.Name)
	}
	wantPassNames := []string{
		"basic-scalar", "sccp-constant-branch", "mem2reg-single-assignment",
		"inline-small-pure", "loop-canonicalization", "licm-pure-invariant",
	}
	if !slices.Equal(passNames, wantPassNames) {
		t.Fatalf("facade optimizer passes = %v, want %v", passNames, wantPassNames)
	}
	modes := loopCurrentOwnerNativeFixtureModesV1()
	if len(modes) != 6 {
		t.Fatalf("source/IR fixture count = %d, want 6", len(modes))
	}
	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			source := loopCurrentOwnerNativeFixtureSourceV1(mode)
			inputPath := filepath.Join(t.TempDir(), "main.tetra")
			if err := os.WriteFile(inputPath, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			opt := BuildOptions{Emit: EmitExe, Runtime: RuntimeAuto,
				MemoryRuntimePolicy: MemoryRuntimeV2, IslandsDebug: mode.debug,
				ReleaseOptimize: mode.optimize}
			permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(inputPath, opt)
			if err != nil {
				t.Fatal(err)
			}
			if permit == nil || permit.state == nil || permit.lowering == nil ||
				permit.lowering.Program == nil || permit.final == nil {
				t.Fatal("real build loader did not produce a committed source/IR permit")
			}
			if err := permit.verifySourceIRV1(); err != nil {
				t.Fatal(err)
			}
			state, result := permit.state, permit.lowering
			if permit.options.IslandsDebug != mode.debug ||
				permit.options.ReleaseOptimize != mode.optimize ||
				permit.options.MemoryRuntimePolicy != MemoryRuntimeV2 ||
				!permit.options.MemoryRuntimeV2 {
				t.Fatal("fixture options changed during the source/IR transaction")
			}
			if state.Plan == nil || state.PLIR == nil ||
				state.Phase != memorypipeline.PhaseOptimized ||
				len(state.Plan.LoopCurrentOwnerPhisV1) != 1 ||
				len(state.Plan.LoopCurrentOwnerPhysicalV1) != 1 ||
				len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
				t.Fatal("normal lower and State commit did not retain one genuine loop row")
			}
			logical := state.Plan.LoopCurrentOwnerPhisV1[0].Source
			wantOrdinal := int32(1)
			if mode.heldFirst {
				wantOrdinal = 0
			}
			if logical.HeldOrdinal != wantOrdinal ||
				logical.InitialBytes != mode.initialBytes ||
				logical.Transition.FreshBytes != mode.bodyBytes {
				t.Fatalf("checked source row ordinal/capacities = %d/%d/%d, want %d/%d/%d",
					logical.HeldOrdinal, logical.InitialBytes, logical.Transition.FreshBytes,
					wantOrdinal, mode.initialBytes, mode.bodyBytes)
			}
			if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(result.Program); err != nil {
				t.Fatal(err)
			}
			capability, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
			if err != nil || capability == nil {
				t.Fatalf("committed final capability = %v, error = %v", capability, err)
			}
			if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
				capability, state.Plan, result.Program, result.Program); err != nil {
				t.Fatal(err)
			}
			if _, err := validation.CheckBoundsProofsWithPLIR(result.Program, state.PLIR); err != nil {
				t.Fatal(err)
			}
			var births, stepFunctions, mainCalls int
			for _, fn := range result.Program.Funcs {
				if fn.Name == logical.FunctionID {
					stepFunctions++
					if len(fn.Instrs) != 65 {
						t.Fatalf("canonical step instruction count = %d, want 65", len(fn.Instrs))
					}
					for _, instr := range fn.Instrs {
						if instr.Kind == ir.IRIslandNew {
							births++
						}
					}
				}
				if fn.Name == result.Program.MainName {
					for _, instr := range fn.Instrs {
						if instr.Kind == ir.IRCall && instr.Name == logical.FunctionID {
							mainCalls++
						}
					}
				}
			}
			if stepFunctions != 1 || births != 2 {
				t.Fatalf("step functions/birth sites = %d/%d, want 1/2", stepFunctions, births)
			}
			wantMainCalls := 4
			if mode.fatal {
				wantMainCalls = 1
			}
			if mainCalls != wantMainCalls {
				t.Fatalf("main step call sites = %d, want %d", mainCalls, wantMainCalls)
			}
			if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
				t.Fatal("source/IR fixture opened selected output")
			}
			if err := refuseLoopCurrentOwnerSelectedOutputV1(permit.build.checked, state); err == nil {
				t.Fatal("source/IR fixture opened the ordinary output fence")
			}
		})
	}
}
