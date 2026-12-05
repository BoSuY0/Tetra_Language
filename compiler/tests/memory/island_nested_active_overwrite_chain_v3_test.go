package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/testkit"
	"tetra_language/compiler/internal/validation"
)

func TestIslandNestedActiveOverwriteChainV3CheckedSource(t *testing.T) {
	t.Parallel()
	for _, order := range activeOverwriteChainOrdersV3() {
		t.Run(order.name, func(t *testing.T) {
			source := activeOverwriteChainSourceV3(order.cases, "64", "128", "256", 1)
			file, err := frontend.ParseFile([]byte(source), "active-overwrite-chain-v3.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{
				EntryModule: file.Module,
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{file.Module: file},
			}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIslandNestedActiveOverwriteChainV3Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, order := range activeOverwriteChainOrdersV3() {
		t.Run(order.name, func(t *testing.T) {
			source := activeOverwriteChainSourceV3(order.cases, "64", "128", "256", 256)
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					for _, policy := range []struct {
						name  string
						value compiler.MemoryRuntimePolicy
					}{
						{name: "Auto", value: compiler.MemoryRuntimeAuto},
						{name: "explicit_V2", value: compiler.MemoryRuntimeV2},
					} {
						t.Run(fmt.Sprintf("debug_%t/optimize_%t/%s", debug, optimize, policy.name),
							func(t *testing.T) {
								runIslandNestedActiveOverwriteChainV3(t, source, debug, optimize, policy.value)
							})
					}
				}
			}
		})
	}
}

// A successful step can hold at most two staged 1.5 GB Islands. If g0 is
// retained, g2 cannot be created under Memory's 4 GiB live-charge limit. If
// g1 or g2 is retained, a later step exceeds the same limit. This proves
// logical charge release, not physical unmapping. Only a 192-byte view is read.
func TestIslandNestedActiveOverwriteChainV3LiveBudgetNative(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, order := range activeOverwriteChainOrdersV3() {
		t.Run(order.name, func(t *testing.T) {
			source := activeOverwriteChainSourceV3(
				order.cases, "1500000000", "1500000001", "1500000002", 6,
			)
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("optimize_%t", optimize), func(t *testing.T) {
					runIslandNestedActiveOverwriteChainV3(
						t, source, false, optimize, compiler.MemoryRuntimeV2,
					)
				})
			}
		})
	}
}

func activeOverwriteChainOrdersV3() []struct{ name, cases string } {
	return []struct{ name, cases string }{
		{name: "empty-first", cases: "    case empty\n    case held(island)\n"},
		{name: "held-first", cases: "    case held(island)\n    case empty\n"},
	}
}

func activeOverwriteChainSourceV3(cases, first, second, third string, iterations int) string {
	const source = `enum Inner:
__CASES__func step() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(__FIRST__))
        value = Inner.held(core.island_new(__SECOND__))
        value = Inner.held(core.island_new(__THIRD__))
        if let inner = value:
            match inner:
            case Inner.held(owner):
                var bytes: []u8 = core.island_make_u8(owner, 192)
                bytes[0] = 7
                let result: Int = bytes[0]
                return result
            case Inner.empty:
                return 1
        return 2
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < __ITERATIONS__:
        if step() != 7:
            return 3
        index = index + 1
    return 0
`
	return strings.NewReplacer(
		"__CASES__", cases,
		"__FIRST__", first,
		"__SECOND__", second,
		"__THIRD__", third,
		"__ITERATIONS__", fmt.Sprint(iterations),
	).Replace(source)
}

func runIslandNestedActiveOverwriteChainV3(
	t *testing.T, source string, debug, optimize bool, policy compiler.MemoryRuntimePolicy,
) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, Emit: compiler.EmitExe, MemoryRuntimePolicy: policy,
		IslandsDebug: debug, ReleaseOptimize: optimize,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	got, err := testkit.NativeCombinedOutputContext(ctx, output)
	if ctx.Err() != nil || err != nil || len(got) != 0 {
		t.Fatalf("native active overwrite chain: context=%v process=%v output=%s", ctx.Err(), err, got)
	}
}
