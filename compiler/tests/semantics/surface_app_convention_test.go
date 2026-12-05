package compiler_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestSurfaceAppLargeStateInitUpdateRunsThroughNativeABI(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `module app.main
import lib.core.scene as scene

struct State:
    first: Int
    second: Int
    third: Int
    fourth: Int
    fifth: Int
    sixth: Int
    seventh: Int

enum Action:
    case apply

func init() -> State:
    return State(first: 1, second: 2, third: 3, fourth: 4, fifth: 5, sixth: 6, seventh: 7)

func update(state: inout State, action: Action) -> scene.UpdateResult:
    state.seventh = 42
    return scene.update_unchanged()

func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.seventh + scene.window_node_count(window)

func main() -> Int:
    var state: State = init()
    let _: scene.UpdateResult = update(state, Action.apply)
    return state.seventh
`
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{"app/main.t4": src})
	out := filepath.Join(tmp, "surface-app")
	stats, err := compiler.BuildFileWithStatsOpt(
		filepath.Join(tmp, "app", "main.t4"),
		out,
		"linux-x64",
		compiler.BuildOptions{
			DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
			Jobs:            1,
		},
	)
	if err != nil {
		t.Fatalf("build large Surface state: %v", err)
	}
	if stats.SurfaceActionCount != 1 || len(stats.SurfaceActionSchemaSHA256) != 64 {
		t.Fatalf("native Surface action build metadata = %#v", stats)
	}
	_, exitCode := runBinary(t, out)
	if exitCode != 42 {
		t.Fatalf("large Surface state exit code = %d, want 42", exitCode)
	}
}

func checkSurfaceAppConventionSource(t *testing.T, src string) (*compiler.CheckedProgram, error) {
	t.Helper()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{"app/main.t4": src})
	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	})
	if err != nil {
		return nil, err
	}
	return compiler.CheckWorldOpt(world, compiler.CheckOptions{RequireMain: true})
}

func TestSurfaceAppStaticConventionRecordsTypedEntrySymbols(t *testing.T) {
	t.Parallel()
	checked, err := checkSurfaceAppConventionSource(t, `module app.main
import lib.core.scene as scene

struct State:
    count: Int

enum Action:
    case increment

func init() -> State:
    return State(count: 0)

func update(state: inout State, action: Action) -> scene.UpdateResult:
    return scene.update_unchanged()

func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.count + scene.window_node_count(window)

func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatalf("check static Surface app: %v", err)
	}
	if checked.SurfaceApp == nil {
		t.Fatal("static Surface app metadata is missing")
	}
	got := checked.SurfaceApp
	if got.InitName != "app.main.init" || got.UpdateName != "app.main.update" ||
		got.ViewName != "app.main.view" || got.StateType != "app.main.State" ||
		got.ActionType != "app.main.Action" || got.StateSlots != 1 || len(got.StateSchemaSHA256) != 64 {
		t.Fatalf("static Surface app metadata = %#v", got)
	}
	if len(got.Actions) != 1 || got.Actions[0].Name != "increment" ||
		got.Actions[0].Ordinal != 0 || got.Actions[0].PayloadSlots != 0 ||
		got.Actions[0].IDHi != 1398100550 || got.Actions[0].IDLo != 1 ||
		len(got.ActionSchemaSHA256) != 64 {
		t.Fatalf("static Surface action registry = %#v", got)
	}
}

func TestSurfaceAppStateSchemaHashTracksNestedStateLayout(t *testing.T) {
	t.Parallel()
	source := func(field string) string {
		return `module app.main
import lib.core.scene as scene
struct Nested:
    ` + field + `: Int
struct State:
    nested: Nested
enum Action:
    case apply
func init() -> State:
    return State(nested: Nested(` + field + `: 0))
func update(state: inout State, action: Action) -> scene.UpdateResult:
    return scene.update_unchanged()
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return scene.window_node_count(window)
func main() -> Int:
    return 0
`
	}
	first, err := checkSurfaceAppConventionSource(t, source("value"))
	if err != nil {
		t.Fatalf("check first schema: %v", err)
	}
	second, err := checkSurfaceAppConventionSource(t, source("renamed"))
	if err != nil {
		t.Fatalf("check second schema: %v", err)
	}
	if first.SurfaceApp.StateSchemaSHA256 == second.SurfaceApp.StateSchemaSHA256 {
		t.Fatalf("nested state schema hash did not change: %s", first.SurfaceApp.StateSchemaSHA256)
	}
}

func TestSurfaceAppActionRegistryIsStableAndTracksPayloadSchema(t *testing.T) {
	t.Parallel()
	source := func(textCase string) string {
		return `module app.main
import lib.core.scene as scene
struct State:
    value: Int
enum Action:
    case open
    case ` + textCase + `(String)
func init() -> State:
    return State(value: 0)
func update(state: inout State, action: Action) -> scene.UpdateResult:
    return scene.update_unchanged()
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.value + scene.window_node_count(window)
func main() -> Int:
    return 0
`
	}
	first, err := checkSurfaceAppConventionSource(t, source("text"))
	if err != nil {
		t.Fatalf("check first action registry: %v", err)
	}
	second, err := checkSurfaceAppConventionSource(t, source("text"))
	if err != nil {
		t.Fatalf("check repeated action registry: %v", err)
	}
	renamed, err := checkSurfaceAppConventionSource(t, source("insert"))
	if err != nil {
		t.Fatalf("check renamed action registry: %v", err)
	}
	if first.SurfaceApp.ActionSchemaSHA256 != second.SurfaceApp.ActionSchemaSHA256 ||
		first.SurfaceApp.Actions[1] != second.SurfaceApp.Actions[1] {
		t.Fatalf("action registry is not deterministic: first=%#v second=%#v", first.SurfaceApp, second.SurfaceApp)
	}
	if len(first.SurfaceApp.Actions) != 2 || first.SurfaceApp.Actions[1].PayloadSlots != 2 {
		t.Fatalf("String action payload registry = %#v", first.SurfaceApp.Actions)
	}
	if first.SurfaceApp.ActionSchemaSHA256 == renamed.SurfaceApp.ActionSchemaSHA256 {
		t.Fatalf("renamed action retained schema identity: first=%#v renamed=%#v", first.SurfaceApp, renamed.SurfaceApp)
	}
	if first.SurfaceApp.Actions[1].IDHi != renamed.SurfaceApp.Actions[1].IDHi ||
		first.SurfaceApp.Actions[1].IDLo != renamed.SurfaceApp.Actions[1].IDLo {
		t.Fatalf("ordinal-stable action changed route ID: first=%#v renamed=%#v", first.SurfaceApp, renamed.SurfaceApp)
	}
}

func TestSurfaceAppStaticConventionRejectsPartialAndForgeableContracts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "missing update",
			src: `module app.main
import lib.core.scene as scene
struct State:
    count: Int
func init() -> State:
    return State(count: 0)
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.count
func main() -> Int:
    return 0
`,
			want: "missing static update",
		},
		{
			name: "state is not inout",
			src: `module app.main
import lib.core.scene as scene
struct State:
    count: Int
enum Action:
    case increment
func init() -> State:
    return State(count: 0)
func update(state: State, action: Action) -> scene.UpdateResult:
    return scene.update_unchanged()
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.count
func main() -> Int:
    return 0
`,
			want: "update parameter 1 must be inout app.main.State",
		},
		{
			name: "untyped scalar action",
			src: `module app.main
import lib.core.scene as scene
struct State:
    count: Int
func init() -> State:
    return State(count: 0)
func update(state: inout State, action: Int) -> scene.UpdateResult:
    return scene.update_unchanged()
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.count
func main() -> Int:
    return 0
`,
			want: "action must be a concrete struct or enum",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkSurfaceAppConventionSource(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestSurfaceAppStaticConventionHardFailsLegacyDeliveryModules(t *testing.T) {
	t.Parallel()
	for _, blocked := range []struct {
		module string
		want   string
	}{
		{"lib.core.block", "Block/Morph v1 authoring"},
		{"lib.core.widgets", "compatibility widgets"},
		{"lib.core.component", "ComponentTree"},
		{"lib.core.draw", "manual framebuffer drawing"},
	} {
		t.Run(blocked.module, func(t *testing.T) {
			src := `module app.main
import lib.core.scene as scene
import ` + blocked.module + ` as legacy
struct State:
    value: Int
enum Action:
    case apply
func init() -> State:
    return State(value: 0)
func update(state: inout State, action: Action) -> scene.UpdateResult:
    return scene.update_unchanged()
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return scene.window_node_count(window)
func main() -> Int:
    return 0
`
			_, err := checkSurfaceAppConventionSource(t, src)
			if err == nil || !strings.Contains(err.Error(), blocked.want) {
				t.Fatalf("legacy module error = %v, want %q", err, blocked.want)
			}
		})
	}
}

func TestSurfaceAppStaticConventionHardFailsTransitiveLegacyDeliveryModule(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.scene as scene
import app.legacy_wrapper as wrapper
struct State:
    value: Int
enum Action:
    case apply
func init() -> State:
    return State(value: wrapper.legacy_count())
func update(state: inout State, action: Action) -> scene.UpdateResult:
    return scene.update_unchanged()
func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:
    return state.value + scene.window_node_count(window)
func main() -> Int:
    return 0
`,
		"app/legacy_wrapper.t4": `module app.legacy_wrapper
import lib.core.component as component
func legacy_count() -> Int:
    let tree: component.ComponentTree = component.tree_init_api(4)
    return tree.len
`,
	})
	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	})
	if err != nil {
		t.Fatalf("load transitive legacy wrapper: %v", err)
	}
	_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{RequireMain: true})
	if err == nil || !strings.Contains(err.Error(), "lib.core.component") || !strings.Contains(err.Error(), "ComponentTree") {
		t.Fatalf("transitive legacy module error = %v, want ComponentTree closure rejection", err)
	}
}
