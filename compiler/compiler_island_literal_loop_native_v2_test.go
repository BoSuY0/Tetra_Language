package compiler

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func requireIslandAutoNativeV2(
	t *testing.T, source string, options BuildOptions, wantExit int, wantStderr string,
) {
	t.Helper()
	output := buildIslandAutoForTestV2(t, source, options)
	testkit.RequireIslandNativeReleaseV2(t, output, wantExit, wantStderr)
}

func requireIslandAutoFatalV2(t *testing.T, source string, options BuildOptions) {
	t.Helper()
	output := buildIslandAutoForTestV2(t, source, options)
	testkit.RequireIslandNativeFatalV2(t, output)
}

func buildIslandAutoForTestV2(t *testing.T, source string, options BuildOptions) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	world, err := LoadWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	classification := options
	classification.Emit = EmitExe
	closed := autoIslandClosedSourceProductEligibleV2(world, classification, true, "linux-x64")
	stats, err := BuildFileWithStatsOpt(input, output, "linux-x64", options)
	if err != nil {
		t.Fatalf("Auto Island build: %v", err)
	}
	if stats == nil || stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.RequestedPolicy != "auto" {
		t.Fatalf("Auto Island selection = %#v", stats)
	}
	switch stats.MemoryRuntimeSelection.SelectedRoute {
	case "previous-default":
		if !closed {
			t.Fatal("previous-default fixture left the authorized closed Island product")
		}
	case "v2":
		if !closed {
			// Wave 8 also admits the fully proved explicit product on Auto.
			// Authenticate this boundary against a forced V2 build of the same source.
			forced := options
			forced.MemoryRuntimePolicy = MemoryRuntimeV2
			forced.MemoryRuntimeV2 = true
			forcedOutput := output + ".forced-v2"
			if _, err := BuildFileWithStatsOpt(input, forcedOutput, "linux-x64", forced); err != nil {
				t.Fatalf("forced V2 control for new Auto fixture: %v", err)
			}
			autoBytes, autoErr := os.ReadFile(output)
			forcedBytes, forcedErr := os.ReadFile(forcedOutput)
			if autoErr != nil || forcedErr != nil || !bytes.Equal(autoBytes, forcedBytes) {
				t.Fatalf("Auto differs from forced V2: auto=%v forced=%v", autoErr, forcedErr)
			}
		}
	default:
		t.Fatalf("Auto Island selected unsupported route: %#v", stats.MemoryRuntimeSelection)
	}
	return output
}

func requireIslandAutoRefusalV2(
	t *testing.T, source string, options BuildOptions, want string,
) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	want = strings.ReplaceAll(want, "{source}", input)
	_, err := BuildFileWithStatsOpt(input, output, "linux-x64", options)
	if err == nil || err.Error() != want {
		t.Fatalf("Auto Island refusal=%v, want exactly %q", err, want)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("refused Auto Island build wrote output: %v", err)
	}
}

func literalIslandLoopNativeSourceForTestV2(bare bool, sites int) string {
	typeName, value := "Inner?", "Inner.held(core.island_new(64))"
	if bare {
		typeName, value = "island", "core.island_new(64)"
	}
	return ("enum Inner:\n    case empty\n    case held(island)\nfunc" +
		" step() -> Int\nuses alloc, islands, mem:\n    unsafe:\n") +
		"        var owner: " +
		typeName + " = " + value + "\n        var index: Int = 0\n        while index < 3:\n" +
		strings.Repeat(
			"            owner = "+value+"\n", sites) + "            index = index + 1\n        return 0\n" +
		"func main() -> Int\nuses alloc, islands, mem:\n    return step()\n"
}

func literalIslandLoopNativePermitForTestV2(
	t *testing.T, bare bool, sites int) *loopCurrentOwnerNativeSourceIRPermitV1 {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.tetra")
	if err := os.
		WriteFile(path, []byte(literalIslandLoopNativeSourceForTestV2(bare, sites)), 0o600); err != nil {
		t.Fatal(err)
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(path, BuildOptions{
		MemoryRuntimePolicy: MemoryRuntimeV2, Runtime: RuntimeAuto, Emit: EmitExe, Jobs: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return permit
}

func TestLiteralIslandLoopNativePermitV2(t *testing.T) {
	t.Parallel()
	for _, bare := range []bool{false, true} {
		for _, sites := range []int{1, 2} {
			t.Run(fmt.Sprintf("bare_%t/sites_%d", bare, sites), func(t *testing.T) {
				permit := literalIslandLoopNativePermitForTestV2(t, bare, sites)
				if err := permit.verifySourceIRV1(); err != nil {
					t.Fatal(err)
				}
				if permit.state.Plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2 == nil ||
					permit.state.Plan.LoopCurrentOwnerPhysicalV1[0].LiteralV2 == nil {
					t.Fatal("genuine literal source lost its logical or physical extension")
				}
				if err :=
					refuseLoopCurrentOwnerSelectedOutputV1(permit.build.checked, permit.state); err == nil {
					t.Fatal("a source/IR permit opened the ordinary selected-output guard")
				}
			})
		}
	}
}

func TestLiteralIslandLoopNativePermitPolicyAndOriginV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		edit func(*loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1
	}{
		{"nil", func(
			*loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
			return nil
		}},
		{"zero", func(*loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
			return &loopCurrentOwnerNativeSourceIRPermitV1{}
		}},
		{"copied",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
				copy := *p
				return &copy
			}},
		{"default-policy",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
				p.options.MemoryRuntimePolicy = MemoryRuntimeAuto
				p.options.MemoryRuntimeV2 = false
				return p
			}},
		{"auto-v2-flag",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
				p.options.MemoryRuntimePolicy = MemoryRuntimeAuto
				return p
			}},
		{"origin-policy",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
				p.origin.options.MemoryRuntimePolicy = MemoryRuntimeAuto
				return p
			}},
		{"checked-policy",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
				p.build.checked.Funcs[0].ExplicitMemoryRuntimeV2 = false
				return p
			}},
		{"literal-limit",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) *loopCurrentOwnerNativeSourceIRPermitV1 {
				p.state.Plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2.Limit++
				return p
			}},
	} {
		t.Run(test.name, func(t *testing.T) {
			permit := test.edit(literalIslandLoopNativePermitForTestV2(t, true, 2))
			if err := permit.verifySourceIRV1(); err == nil {
				t.Fatal("forged or non-explicit permit passed source replay")
			}
			if objects,
				err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit); objects != nil || err == nil {
				t.Fatal("forged or non-explicit permit emitted authenticated objects")
			}
		})
	}
	for _, test := range []struct {
		name string
		opt  BuildOptions
	}{
		{"default", BuildOptions{}},
		{"auto", BuildOptions{Runtime: RuntimeAuto, Emit: EmitExe}},
		{"auto-v2-flag", BuildOptions{MemoryRuntimeV2: true, Runtime: RuntimeAuto, Emit: EmitExe}},
		{"legacy",
			BuildOptions{MemoryRuntimePolicy: MemoryRuntimeLegacy, Runtime: RuntimeAuto, Emit: EmitExe}},
	} {
		t.Run("request-"+test.name, func(t *testing.T) {
			if permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(
				"must-not-load.tetra", test.opt); permit != nil || err == nil {
				t.Fatal("non-explicit request acquired an explicit source permit")
			}
		})
	}
}

func TestLiteralIslandLoopNativeAuthenticatedConstructionV2(t *testing.T) {
	t.Parallel()
	permit := literalIslandLoopNativePermitForTestV2(t, true, 2)
	objects, err := prepareLoopCurrentOwnerNativeSourceObjectsV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := prepareLoopCurrentOwnerNativeProvidersV1(objects)
	if err != nil {
		t.Fatal(err)
	}
	image, err := freezeLoopCurrentOwnerNativeExecutableV1(providers)
	if err != nil {
		t.Fatal(err)
	}
	if err := image.verifyExecutableV1(); err != nil {
		t.Fatal(err)
	}
}

func TestLiteralIslandLoopNativeSelectorMutationsV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		edit     func(*loopCurrentOwnerNativeSourceIRPermitV1)
		selected bool
	}{
		{"genuine", func(*loopCurrentOwnerNativeSourceIRPermitV1) {}, true},
		{"default-policy", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.options.MemoryRuntimePolicy = MemoryRuntimeAuto
			p.options.MemoryRuntimeV2 = false
		}, false},
		{"auto-v2-flag", func(
			p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.options.MemoryRuntimePolicy = MemoryRuntimeAuto
		}, false},
		{"other-target",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) { p.target = "linux-arm64" }, false},
		{"checked-policy", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.build.checked.Funcs[0].ExplicitMemoryRuntimeV2 = false
		}, false},
		{"missing-logical", func(
			p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.state.Plan.LoopCurrentOwnerPhisV1 = nil
		}, false},
		{"missing-physical", func(
			p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.state.Plan.LoopCurrentOwnerPhysicalV1 = nil
		}, false},
		{"missing-evidence", func(
			p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.lowering.Evidence.LoopCurrentOwnerPhysicalV1 = nil
		}, false},
		{"old-logical", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.state.Plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2 = nil
		}, false},
		{"old-physical", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.state.Plan.LoopCurrentOwnerPhysicalV1[0].LiteralV2 = nil
		}, false},
		{"other-function", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.state.Plan.LoopCurrentOwnerPhysicalV1[0].Function = "not-step"
		}, false},
		{"unsupported-options",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) { p.options.EmitProof = true }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			permit := literalIslandLoopNativePermitForTestV2(t, true, 2)
			test.edit(permit)
			got := checkedLiteralIslandLoopSelectedShapeV2(permit.build.checked, permit.state,
				permit.lowering, permit.target, permit.options)
			if got != test.selected {
				t.Fatalf("literal selection = %t, want %t", got, test.selected)
			}
		})
	}
	old := loopCurrentOwnerNativePermitForTestV1(t)
	if checkedLiteralIslandLoopSelectedShapeV2(old.build.checked, old.state,
		old.lowering, old.target, old.options) {
		t.Fatal("literal selector opened the old one-parameter grammar")
	}
	for _, test := range []struct {
		name string
		edit func(*loopCurrentOwnerNativeSourceIRPermitV1)
	}{
		{"changed-final-program", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.lowering.Program.Funcs[0].ExplicitMemoryRuntimeV2 = false
		}},
		{"changed-logical-limit", func(p *loopCurrentOwnerNativeSourceIRPermitV1) {
			p.state.Plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2.Limit++
		}},
		{"changed-source-bytes",
			func(p *loopCurrentOwnerNativeSourceIRPermitV1) { p.build.world.Files[0].Src[0] ^= 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			permit := literalIslandLoopNativePermitForTestV2(t, true, 2)
			test.edit(permit)
			output := filepath.Join(t.TempDir(), "must-not-write")
			stats, selected, err := buildLiteralIslandLoopSelectedOutputV2(permit.build.world.EntryPath,
				output, permit.target, permit.options, permit.build, permit.state,
				permit.lowering, permit.selection, nil)
			if !selected || err == nil || stats != nil {
				t.Fatalf("partial proof result: selected=%t stats=%v error=%v", selected, stats, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("partial proof wrote output: %v", err)
			}
		})
	}
}

func TestLiteralIslandLoopNativeUnsupportedSelectionV2(t *testing.T) {
	t.Parallel()
	permit := literalIslandLoopNativePermitForTestV2(t, true, 2)
	output := filepath.Join(t.TempDir(), "must-not-write")
	stats, err := buildFileWithStatsOptAndCodegenSelection(permit.build.world.EntryPath,
		output, permit.target, permit.options, &permit.selection)
	if err ==
		nil || stats != nil || !strings.Contains(err.Error(), "selected output remains unavailable") {
		t.Fatalf("explicit codegen selection left the closed path: stats=%v error=%v", stats, err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unsupported selection wrote output: %v", err)
	}
}

func TestLiteralIslandLoopNativeThrowingRefusalV2(t *testing.T) {
	t.Parallel()
	for _, bare := range []bool{false, true} {
		t.Run(fmt.Sprintf("bare_%t", bare), func(t *testing.T) {
			typeName, value := "Inner?", "Inner.held(core.island_new(64))"
			if bare {
				typeName, value = "island", "core.island_new(64)"
			}
			source := "enum Failure:\n    case bad\nenum Inner:\n    case empty\n    case held(island)\n" +
				"func make(index: Int) -> " + typeName + " throws Failure\nuses alloc, islands, mem:\n" +
				("    if index % 3 == 2:\n        throw Failure.bad\n    u" +
					"nsafe:\n        return ") + value + "\n" +
				("func main() -> Int\nuses alloc, islands, mem:\n    unsaf" +
					"e:\n        var owner: ") + typeName + " = " + value +
				"\n        var index: Int = 0\n        while index < 1000:\n            owner = " + value +
				("\n            owner = catch make(index):\n              " +
					"  case Failure.bad:\n                    ") + value +
				"\n            index = index + 1\n        return 0\n"
			input := filepath.Join(t.TempDir(), "main.tetra")
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			opt :=
				BuildOptions{MemoryRuntimePolicy: MemoryRuntimeV2, Runtime: RuntimeAuto, Emit: EmitExe, Jobs: 1}
			permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(input, opt)
			if permit !=
				nil || err == nil || !strings.Contains(err.Error(), "flow fixed point did not converge") {
				t.Fatalf("unproved exceptional predecessor acquired authority: permit=%v error=%v", permit, err)
			}
			output := filepath.Join(t.TempDir(), "must-not-write")
			stats, err := BuildFileWithStatsOpt(input, output, "linux-x64", opt)
			if stats !=
				nil || err == nil || !strings.Contains(err.Error(), "flow fixed point did not converge") {
				t.Fatalf("unproved throwing loop left the refusal path: stats=%v error=%v", stats, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("unproved throwing loop wrote output: %v", err)
			}
		})
	}
}
