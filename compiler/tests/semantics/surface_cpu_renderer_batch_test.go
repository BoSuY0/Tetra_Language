package compiler_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Fixtures share a link only within their family. The test still executes its
// complete program in a new process and checks its original output and status.
type surfaceFixture struct {
	family *surfaceFixtureFamily
	index  int
}

type surfaceFixtureSource struct {
	id   int
	text string
}

const surfaceBatchSize = 12

type surfaceFixtureBuild struct {
	path string
	err  error
}

type surfaceFixtureFamily struct {
	needsSurface bool
	sources      []surfaceFixtureSource
	mu           sync.Mutex
	started      bool
	groups       map[int]surfaceFixtureBuild
}

var (
	cpuRendererFixtures  surfaceFixtureFamily
	displayListFixtures  surfaceFixtureFamily
	sceneLayoutFixtures  surfaceFixtureFamily
	vulkanFixtures       = surfaceFixtureFamily{needsSurface: true}
	nextSurfaceFixtureID int // Assigned only by package-level fixture registration.
)

func (family *surfaceFixtureFamily) register(source string) surfaceFixture {
	fixture := surfaceFixture{family: family, index: len(family.sources)}
	family.sources = append(family.sources,
		surfaceFixtureSource{id: nextSurfaceFixtureID, text: source})
	nextSurfaceFixtureID++
	return fixture
}

func registerRendererFixture(source string) surfaceFixture {
	return cpuRendererFixtures.register(source)
}

func (fixture surfaceFixture) run(t *testing.T) (string, int) {
	t.Helper()
	source := fixture.family.sources[fixture.index]
	path := fixture.batchExecutable(t)
	if path == "" {
		return buildAndRunSurfaceSceneIsolated(t, source.text)
	}
	return runSurfaceSelection(t, path, []byte{byte(fixture.index % surfaceBatchSize)}, source.id)
}

func (fixture surfaceFixture) batchExecutable(t *testing.T) string {
	t.Helper()
	family := fixture.family
	family.mu.Lock()
	defer family.mu.Unlock()
	if !family.started {
		// A single selected test pays only for its own standalone program.
		family.started = true
		return ""
	}
	first := fixture.index / surfaceBatchSize * surfaceBatchSize
	build, exists := family.groups[first]
	if !exists {
		root, err := os.MkdirTemp(surfaceSceneRoot, "surface-fixtures-")
		if err != nil {
			t.Fatal(err)
		}
		group := family.sources[first:min(first+surfaceBatchSize, len(family.sources))]
		build.path, build.err = buildSurfaceFixtureBatch(t, root, group, family.needsSurface)
		if family.groups == nil {
			family.groups = make(map[int]surfaceFixtureBuild)
		}
		family.groups[first] = build
	}
	if build.err != nil {
		t.Fatal(build.err)
	}
	return build.path
}

func buildSurfaceFixtureBatch(
	t *testing.T, root string, sources []surfaceFixtureSource, needsSurface bool,
) (string, error) {
	t.Helper()
	if len(sources) == 0 || len(sources) > surfaceBatchSize {
		return "", fmt.Errorf("invalid Surface fixture count: %d", len(sources))
	}
	extraEffect := ""
	if needsSurface {
		extraEffect = ", surface"
	}
	var imports, dispatch strings.Builder
	files := make(map[string]string)
	for slot, source := range sources {
		if source.id < 0 || source.id > 65535 {
			return "", fmt.Errorf("invalid Surface fixture ID: %d", source.id)
		}
		body, ok := strings.CutPrefix(source.text, "module app.main")
		const main = "\nfunc main() -> Int"
		if !ok || !strings.HasPrefix(body, "\n") || strings.Count(body, main) != 1 {
			return "", fmt.Errorf("Surface fixture %d needs one standalone main", source.id)
		}
		module := fmt.Sprintf("fixture_%d", source.id)
		modulePath := "app/" + module + ".t4"
		if _, exists := files[modulePath]; exists {
			return "", fmt.Errorf("duplicate Surface fixture ID: %d", source.id)
		}
		fmt.Fprintf(&imports, "import app.%s as %s\n", module, module)
		fmt.Fprintf(&dispatch,
			"    if selector[0] == %d:\n        return %s.run_checked()\n", slot, module)
		body = strings.Replace(body, main, "\nfunc run_fixture() -> Int", 1)
		files[modulePath] = "module app." + module + body + fmt.Sprintf(`
func run_checked() -> Int
uses alloc, io, mem%s:
    let result: Int = run_fixture()
    if result == 42:
        var receipt: []u8 = core.make_u8(2)
        receipt[0] = %d
        receipt[1] = %d
        print(receipt)
    return result
`, extraEffect, source.id>>8, source.id&255)
	}
	files["app/main.t4"] = "module app.main\nimport lib.core.io as io\n" + imports.String() + `
func main() -> Int
uses alloc, capability, io, mem` + extraEffect + `:
    let io_cap: cap.io = io.capability_io()
    var selector: []u8 = core.make_u8(1)
    var count: Int = -4
    while count == -4:
        count = core.net_read(0, selector, 0, 1, io_cap)
    if count != 1:
        return 125
` + dispatch.String() + "    return 125\n"
	testkit.WriteFiles(t, root, files)
	out := filepath.Join(root, "surface-fixtures")
	entry := filepath.Join(root, "app", "main.t4")
	opts := compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}}, Jobs: 1,
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, out, "linux-x64", opts); err != nil {
		return "", fmt.Errorf("build Surface batch starting at fixture %d: %w", sources[0].id, err)
	}
	t.Logf("linked Surface fixtures: %d", len(sources))
	return out, nil
}

func runSurfaceSelection(t *testing.T, path string, input []byte, id int) (string, int) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), path)
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	exit := 0
	if err := testkit.RunCommandContinuingEvidenceStops(cmd); err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) {
			t.Fatal(err)
		}
		exit = status.ExitCode()
	}
	output := stdout.Bytes()
	if exit == 42 {
		// Only the selected fixture may report success. Keep any application
		// output before its receipt so the original stdout assertion sees it.
		var ok bool
		output, ok = bytes.CutSuffix(output, []byte{byte(id >> 8), byte(id)})
		if !ok {
			t.Fatalf("missing Surface fixture %d receipt: stdout %q stderr %q",
				id, stdout.Bytes(), stderr.Bytes())
		}
	}
	return string(output) + stderr.String(), exit
}

func TestSurfaceRendererBatchDispatch(t *testing.T) {
	const first = 257
	path, err := buildSurfaceFixtureBatch(t, t.TempDir(), []surfaceFixtureSource{
		{id: first, text: `module app.main
func main() -> Int
uses alloc, io, mem:
    var message: []u8 = core.make_u8(1)
    message[0] = 65
    print(message)
    return 42
`},
		{id: first + 37, text: "module app.main\nfunc main() -> Int:\n    return 19\n"},
		{id: 1025, text: "module app.main\nfunc main() -> Int:\n    return 42\n"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		input []byte
		id    int
		want  string
		exit  int
	}{
		{"success-keeps-output", []byte{0}, first, "A", 42},
		{"failure-keeps-code", []byte{1}, first + 37, "", 19},
		{"nonconsecutive-success-id", []byte{2}, 1025, "", 42},
		{"unknown", []byte{3}, first + 2, "", 125},
		{"empty", nil, first, "", 125},
	} {
		t.Run(c.name, func(t *testing.T) {
			if output, exit := runSurfaceSelection(t, path, c.input, c.id); output != c.want ||
				exit != c.exit {
				t.Fatalf("output %q exit %d; want %q exit %d", output, exit, c.want, c.exit)
			}
		})
	}
	t.Run("rejects-duplicate-id", func(t *testing.T) {
		source := surfaceFixtureSource{
			id: first, text: "module app.main\nfunc main() -> Int:\n    return 42\n",
		}
		if _, err := buildSurfaceFixtureBatch(
			t, t.TempDir(), []surfaceFixtureSource{source, source}, false,
		); err == nil ||
			!strings.Contains(err.Error(), "duplicate Surface fixture ID") {
			t.Fatalf("expected duplicate fixture ID error, got %v", err)
		}
	})
}
