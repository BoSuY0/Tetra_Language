package compiler_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/tests/testkit"
)

func TestCoreSurface2SmokeRequiresExplicitArenaAndRunsV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	entry := testkit.RepoPath(
		t,
		"examples",
		"cli",
		"core",
		"surface",
		"core_surface2_smoke.tetra",
	)
	output := filepath.Join(t.TempDir(), "core-surface2-smoke")
	if err := compiler.BuildFile(entry, output, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "select --allocator=arena") {
		t.Fatalf("default build = %v; want an explicit allocator diagnostic", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
	}); err != nil {
		t.Fatalf("explicit arena build: %v", err)
	}
	if combined, exitCode := testkit.RunBinaryCombined(t, output); exitCode != 42 || combined != "" {
		t.Fatalf("native result = exit %d/output %q, want exit 42/empty", exitCode, combined)
	}
}

func TestSurfaceTextIntrinsicDeclarationsHaveNoPhysicalBodyV1(t *testing.T) {
	entry := testkit.RepoPath(
		t,
		"examples",
		"cli",
		"core",
		"surface",
		"core_surface2_smoke.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(
		world,
		compiler.CheckOptions{RequireMain: true},
	)
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}

	declarations := make(map[string]bool)
	omittedBeforeMain := 0
	for index, fn := range checked.Funcs {
		if fn.Decl == nil || fn.Decl.SurfaceTextIntrinsic == "" {
			continue
		}
		declarations[fn.Name] = true
		if index < checked.MainIndex {
			omittedBeforeMain++
		}
	}
	if got := len(declarations); got != 20 {
		t.Fatalf("sealed declaration count = %d, want 20", got)
	}

	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		t.Fatalf("memorypipeline.Build: %v", err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{})
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	wantMainIndex := checked.MainIndex - omittedBeforeMain
	if result.Program.MainIndex != wantMainIndex ||
		result.Program.Funcs[result.Program.MainIndex].Name != checked.MainName {
		t.Fatalf(
			"physical main = %d/%q, want %d/%q",
			result.Program.MainIndex,
			result.Program.Funcs[result.Program.MainIndex].Name,
			wantMainIndex,
			checked.MainName,
		)
	}
	for _, fn := range result.Program.Funcs {
		if declarations[fn.Name] {
			t.Fatalf("sealed declaration %q became a physical function", fn.Name)
		}
	}
}
