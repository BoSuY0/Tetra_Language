package memory_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

func islandConditionalConsumeSourceV2(kind, capacity string, iterations int) string {
	take := "func take(owner: consume island) -> Int:\n    return 0\n"
	if kind == "I24" {
		take = `func take(owner: consume island) -> Int
uses alloc, islands, mem:
    unsafe:
        drop(owner)
    return 0
`
	}
	step := "func step(flag: Bool) -> Int"
	body := "if flag:\n            return take(owner)\n        return 0"
	call := "step(index % 2 == 0)"
	if kind == "I25" {
		step, body, call = "func step() -> Int", "return take(owner)", "step()"
	}
	return take + step + `
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(` + capacity + `)
        ` + body + `
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < ` + fmt.Sprint(iterations) + `:
        if ` + call + ` != 0:
            return 1
        index = index + 1
    return 0
`
}

func runIslandConditionalConsumeSourceV2(
	t *testing.T, source string, explicit, debug, optimize bool,
) {
	t.Helper()
	runIslandConditionalConsumeResultV2(t, source, explicit, debug, optimize, 0, "", "")
}

func runIslandConditionalConsumeResultV2(
	t *testing.T, source string, explicit, debug, optimize bool,
	wantExit int, wantOutput, wantBuildDiagnostic string,
) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, MemoryRuntimeV2: explicit, IslandsDebug: debug, ReleaseOptimize: optimize,
	})
	if wantBuildDiagnostic != "" {
		if err == nil || err.Error() != wantBuildDiagnostic {
			t.Fatalf("build refusal = %v; want %q", err, wantBuildDiagnostic)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// A second live 1.5 GB owner cannot fit. Small debug cases also exercise
	// retained-backing cleanup without requiring several large debug mappings.
	got, err := exec.CommandContext(ctx, "sh", "-c",
		`ulimit -v 1600000; exec "$1"`, "island-consume", output).CombinedOutput()
	exit := 0
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			exit = failure.ExitCode()
		} else {
			t.Fatalf("native Island consume: %v\n%s", err, got)
		}
	}
	if exit != wantExit || string(got) != wantOutput {
		t.Fatalf("native Island result = %d, %q; want %d, %q",
			exit, got, wantExit, wantOutput)
	}
}

func TestIslandConditionalConsumeV2Native(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"I20", "I24", "I25"} {
		for _, explicit := range []bool{false, true} {
			lane := "Auto"
			if explicit {
				lane = "V2"
			}
			wantBuildDiagnostic := ""
			if !explicit && kind != "I25" {
				wantBuildDiagnostic = "closed Island source has a foreign private CALL"
			}
			for _, mode := range []struct {
				name            string
				debug, optimize bool
			}{
				{"normal", false, false},
				{"debug", true, false},
				{"optimized", false, true},
				{"debug-optimized", true, true},
			} {
				t.Run(kind+"/"+lane+"/"+mode.name, func(t *testing.T) {
					runIslandConditionalConsumeResultV2(t,
						islandConditionalConsumeSourceV2(kind, "64", 256),
						explicit, mode.debug, mode.optimize, 0, "", wantBuildDiagnostic)
				})
			}
			t.Run(kind+"/"+lane+"/large-owner-detector", func(t *testing.T) {
				runIslandConditionalConsumeResultV2(t,
					islandConditionalConsumeSourceV2(kind, "1500000000", 6),
					explicit, false, false, 0, "", wantBuildDiagnostic)
			})
		}
	}
}

func TestIslandConstantRemainderV2Native(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct {
		name, typ, divisor string
		values             []string
		want               []string
	}{
		{"signed-two", "Int", "2",
			[]string{"-2147483648", "-9", "-1", "0", "9", "2147483647"},
			[]string{"0", "-1", "-1", "0", "1", "1"}},
		{"signed-three", "Int", "3",
			[]string{"-2147483648", "-10", "0", "10", "2147483647"},
			[]string{"-2", "-1", "0", "1", "1"}},
		{"signed-seven", "Int", "7",
			[]string{"-2147483648", "-15", "0", "15", "2147483647"},
			[]string{"-2", "-1", "0", "1", "1"}},
		{"signed-one", "Int", "1",
			[]string{"-2147483648", "-1", "0", "2147483647"},
			[]string{"0", "0", "0", "0"}},
	} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized_%t", tc.name, optimize), func(t *testing.T) {
				var checks strings.Builder
				for i, value := range tc.values {
					fmt.Fprintf(&checks, "    if remainder(%s) != %s:\n        return %d\n",
						value, tc.want[i], i+1)
				}
				source := "func remainder(value: " + tc.typ + ") -> " + tc.typ + ":\n" +
					"    return value % " + tc.divisor + `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        drop(owner)
` + checks.String() + "    return 0\n"
				runIslandConditionalConsumeSourceV2(t, source, true, false, optimize)
			})
		}
	}
}

func TestIslandCheckedExplicitSelectionV2Incremental(t *testing.T) {
	for _, tc := range []struct {
		name              string
		previous, current bool
	}{
		{"Auto-to-V2", false, true},
		{"V2-to-Auto", true, false},
		{"Auto-to-Auto", false, false},
		{"V2-to-V2", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous, module := islandCheckedSelectionResultV2(t, tc.previous, nil)
			fresh, _ := islandCheckedSelectionResultV2(t, tc.current, nil)
			cached, _ := islandCheckedSelectionResultV2(t, tc.current, previous)
			if !reflect.DeepEqual(fresh.Program, cached.Program) {
				t.Fatal("incremental lowering retained a different explicit selection")
			}
			freshDigest, err := fresh.ModuleLoweringDigest(module)
			if err != nil {
				t.Fatal(err)
			}
			funcs, err := fresh.ModuleFuncs(module)
			if err != nil {
				t.Fatal(err)
			}
			wire, err := json.Marshal(struct {
				Schema   string                             `json:"schema"`
				Module   string                             `json:"module"`
				Funcs    []ir.IRFunc                        `json:"funcs"`
				Evidence []lower.AllocationLoweringEvidence `json:"evidence"`
			}{"tetra.lowering.module.v1", module, funcs, fresh.Evidence.Allocations})
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf("lowering:sha256:%x", sha256.Sum256(wire)); freshDigest != want {
				t.Fatalf("checked selection digest = %q; canonical wire = %q", freshDigest, want)
			}
			cachedDigest, err := cached.ModuleLoweringDigest(module)
			if err != nil || cachedDigest != freshDigest {
				t.Fatalf("incremental digest = %q, %v; want %q", cachedDigest, err, freshDigest)
			}
			previousDigest, err := previous.ModuleLoweringDigest(module)
			if err != nil || (previousDigest == freshDigest) != (tc.previous == tc.current) {
				t.Fatalf("selection digest binding = %q -> %q, %v", previousDigest, freshDigest, err)
			}
			for _, fn := range cached.Program.Funcs {
				if !fn.NativeIslandCapabilityV2 || fn.ExplicitMemoryRuntimeV2 != tc.current {
					t.Fatalf("function %s lost its independent checked selection", fn.Name)
				}
			}
		})
	}
}

func TestIslandCheckedExplicitSelectionV2Translation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after bool
	}{
		{"Auto-to-V2-refuses", false, true},
		{"V2-to-Auto-refuses", true, false},
		{"Auto-unchanged", false, false},
		{"V2-unchanged", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := ir.IRFunc{Name: "main", ReturnSlots: 1, NativeIslandCapabilityV2: true,
				ExplicitMemoryRuntimeV2: tc.before,
				Instrs:                  []ir.IRInstr{{Kind: ir.IRConstI32}, {Kind: ir.IRReturn}}}
			before := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{fn}}
			fn.ExplicitMemoryRuntimeV2 = tc.after
			after := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{fn}}
			_, err := validation.ValidateTranslation(before, after)
			if tc.before == tc.after {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(),
				"checked explicit memory runtime selection changed") {
				t.Fatalf("changed checked selector = %v; want refusal", err)
			}
		})
	}
}

func islandCheckedSelectionResultV2(
	t *testing.T, explicit bool, previous *lower.ProgramResult,
) (*lower.ProgramResult, string) {
	t.Helper()
	source := `func remainder(value: Int) -> Int:
    return value % 2
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        drop(owner)
    return remainder(7)
`
	file, err := frontend.ParseFile([]byte(source), "selection.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicit})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgramIncremental(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true, AllowIsolatedLegacyIslandLowering: true,
	}, previous, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	return result, file.Module
}

func TestIslandTerminalBudgetV2Native(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, shape := range []struct {
		name, declaration, main string
	}{
		{"ordinary", "func work() -> Int", "    return work()\n"},
		{"throwing", "enum Failure:\n    case failed\nfunc work() -> Int throws Failure",
			"    let result: Int = catch work():\n    case Failure.failed:\n" +
				"        39\n    return result\n"},
	} {
		for _, budget := range []int{0, 8, 65536} {
			for _, explicit := range []bool{false, true} {
				for _, debug := range []bool{false, true} {
					for _, optimize := range []bool{false, true} {
						name := fmt.Sprintf("%s/budget_%d/v2_%t/debug_%t/optimize_%t",
							shape.name, budget, explicit, debug, optimize)
						t.Run(name, func(t *testing.T) {
							source := shape.declaration + fmt.Sprintf(`
uses alloc, islands, mem, budget
budget(%d):
    unsafe:
        let owner: island = core.island_new(64)
        var bytes: []u8 = core.island_make_u8(owner, 1)
        var index: Int = 0
        while index < 64:
            bytes[0] = 1
            index = index + 1
    return 37
func main() -> Int
uses alloc, islands, mem, budget
budget(1048576):
`, budget) + shape.main
							wantExit, wantOutput := 70, "tetra: fatal scalar ABI_MISMATCH\n"
							if budget == 65536 {
								wantExit, wantOutput = 37, ""
							}
							wantBuildDiagnostic := ""
							if !explicit {
								wantBuildDiagnostic = "closed Island source has a foreign private CALL"
								if budget == 0 {
									wantBuildDiagnostic = islandDefaultZeroBudgetRefusalV2
								}
							}
							runIslandConditionalConsumeResultV2(t, source, explicit, debug,
								optimize, wantExit, wantOutput, wantBuildDiagnostic)
						})
					}
				}
			}
		}
	}
}

// Exact base/tetra refusal. The undecided Auto route is not an explicit V2
// selection, including when its effective build options later enable V2.
const islandDefaultZeroBudgetRefusalV2 = `ISLANDV2001 target "linux-x64" ` +
	`cannot lower island_new in function "work": islands are unimplemented for this lowering` +
	"\n  required provider unit: tetra.memrt.island-backing.v1 (TD-004-I); " +
	`legacy source lowering is disabled
  contract: docs/architecture/island_runtime_v1.md
  this target: V1-042 owner activation works on Kernel-combined and standalone paths;
    native backing transactions and sealed selection are implemented;
    the physical capability adapter is implemented;
    native source admission requires canonical release lowering and the physical CallABI;
    legacy pointer-shaped Island IR remains disabled
  flags: use --memory-runtime-v2 for the canonical capability ABI`
