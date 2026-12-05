package memory_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
	"tetra_language/compiler/internal/validation"
)

type finiteActiveOverwriteOrderV4 struct {
	name  string
	cases string
}

func finiteActiveOverwriteOrdersV4() []finiteActiveOverwriteOrderV4 {
	return []finiteActiveOverwriteOrderV4{
		{name: "empty-first", cases: "    case empty\n    case held(island)\n"},
		{name: "held-first", cases: "    case held(island)\n    case empty\n"},
	}
}

func finiteActiveOverwriteThreeCapacitiesV4() []string {
	return []string{"64", "128", "256", "512"}
}

func finiteActiveOverwriteSixCapacitiesV4() []string {
	return []string{"64", "128", "256", "512", "768", "1024", "1536"}
}

func TestIslandNestedFiniteActiveOverwriteV4CheckedSource(t *testing.T) {
	t.Parallel()
	for _, chain := range []struct {
		name       string
		capacities []string
		viewBytes  int
		lastIndex  int
	}{
		{
			name:       "three",
			capacities: finiteActiveOverwriteThreeCapacitiesV4(),
			viewBytes:  384,
			lastIndex:  383,
		},
		{
			name:       "six",
			capacities: finiteActiveOverwriteSixCapacitiesV4(),
			viewBytes:  1280,
			lastIndex:  1279,
		},
	} {
		t.Run(chain.name, func(t *testing.T) {
			for _, order := range finiteActiveOverwriteOrdersV4() {
				t.Run(order.name, func(t *testing.T) {
					source := finiteActiveOverwriteSourceV4(
						order.cases, chain.capacities, chain.viewBytes, chain.lastIndex, 1,
					)
					file, err := frontend.ParseFile([]byte(source), "finite-active-overwrite-v4.tetra")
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
		})
	}
}

func TestIslandNestedFiniteActiveOverwriteV4NativeThree(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, order := range finiteActiveOverwriteOrdersV4() {
		t.Run(order.name, func(t *testing.T) {
			source := finiteActiveOverwriteSourceV4(
				order.cases, finiteActiveOverwriteThreeCapacitiesV4(), 384, 383, 256,
			)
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
								runFiniteActiveOverwriteNativeV4(t, source, debug, optimize, policy.value)
							})
					}
				}
			}
		})
	}
}

// These four six-overwrite modes are representative. The three-overwrite test
// covers the complete debug, optimizer, policy, and enum-order product.
func TestIslandNestedFiniteActiveOverwriteV4NativeSixRepresentative(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	orders := finiteActiveOverwriteOrdersV4()
	for _, mode := range []struct {
		order      finiteActiveOverwriteOrderV4
		debug      bool
		optimize   bool
		policyName string
		policy     compiler.MemoryRuntimePolicy
	}{
		{
			order:      orders[0],
			debug:      false,
			optimize:   true,
			policyName: "Auto",
			policy:     compiler.MemoryRuntimeAuto,
		},
		{
			order:      orders[0],
			debug:      true,
			optimize:   false,
			policyName: "explicit_V2",
			policy:     compiler.MemoryRuntimeV2,
		},
		{
			order:      orders[1],
			debug:      true,
			optimize:   false,
			policyName: "Auto",
			policy:     compiler.MemoryRuntimeAuto,
		},
		{
			order:      orders[1],
			debug:      false,
			optimize:   true,
			policyName: "explicit_V2",
			policy:     compiler.MemoryRuntimeV2,
		},
	} {
		t.Run(
			fmt.Sprintf(
				"%s/debug_%t/optimize_%t/%s",
				mode.order.name,
				mode.debug,
				mode.optimize,
				mode.policyName,
			),
			func(t *testing.T) {
				source := finiteActiveOverwriteSourceV4(
					mode.order.cases, finiteActiveOverwriteSixCapacitiesV4(), 1280, 1279, 256,
				)
				runFiniteActiveOverwriteNativeV4(t, source, mode.debug, mode.optimize, mode.policy)
			})
	}
}

// With correct release, only the old and staged new Island are charged at
// once: about 3 GB, below Memory's 4 GiB live-charge limit. A retained middle
// generation makes a later create exceed the limit. A retained final
// generation makes the next step exceed it. This checks logical charge debit,
// not physical unmapping. The source touches only a 192-byte view.
func TestIslandNestedFiniteActiveOverwriteV4LiveBudgetNativeSix(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	capacities := []string{
		"1500000000", "1500000001", "1500000002", "1500000003",
		"1500000004", "1500000005", "1500000006",
	}
	for _, order := range finiteActiveOverwriteOrdersV4() {
		t.Run(order.name, func(t *testing.T) {
			source := finiteActiveOverwriteSourceV4(order.cases, capacities, 192, 191, 6)
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("optimize_%t", optimize), func(t *testing.T) {
					runFiniteActiveOverwriteNativeV4(
						t, source, false, optimize, compiler.MemoryRuntimeV2,
					)
				})
			}
		})
	}
}

func finiteActiveOverwriteSourceV4(
	cases string, capacities []string, viewBytes, lastIndex, iterations int,
) string {
	var rebinds strings.Builder
	for _, capacity := range capacities[1:] {
		fmt.Fprintf(&rebinds, "        value = Inner.held(core.island_new(%s))\n", capacity)
	}
	const source = `enum Inner:
__CASES__func step() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(__FIRST__))
__REBINDS__        if let inner = value:
            match inner:
            case Inner.held(owner):
                var bytes: []u8 = core.island_make_u8(owner, __VIEW_BYTES__)
                bytes[__LAST_INDEX__] = 7
                let result: Int = bytes[__LAST_INDEX__]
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
		"__FIRST__", capacities[0],
		"__REBINDS__", rebinds.String(),
		"__VIEW_BYTES__", fmt.Sprint(viewBytes),
		"__LAST_INDEX__", fmt.Sprint(lastIndex),
		"__ITERATIONS__", fmt.Sprint(iterations),
	).Replace(source)
}

func runFiniteActiveOverwriteNativeV4(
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
	command := exec.CommandContext(ctx, output)
	command.Env = []string{"PATH=/usr/bin:/bin"}
	got, err := command.CombinedOutput()
	if ctx.Err() != nil || err != nil || len(got) != 0 {
		t.Fatalf("native finite active overwrite: context=%v process=%v output=%s", ctx.Err(), err, got)
	}
}
