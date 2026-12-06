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

// Fixtures share a link within their family. Each test runs its own program in
// a fresh process and checks its original output and status.
type surfaceFixture struct {
	family *surfaceFixtureFamily
	index  int
}

type surfaceFixtureSource struct {
	id   int
	text string
}

const surfaceBatchSize = 24

type surfaceFixtureExecutable struct {
	path string
	slot byte
	err  error
}

type surfaceFixtureFamily struct {
	needsSurface bool
	sources      []surfaceFixtureSource
}

type surfaceFixtureProject struct {
	root      string
	session   *compiler.IncrementalBuildSession
	nextBuild int
}

var surfaceFixtureBuilds struct {
	sync.Mutex
	project *surfaceFixtureProject
	first   surfaceFixture
	links   map[int]surfaceFixtureExecutable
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
	link := fixture.executable(t)
	if link.err != nil {
		t.Fatal(link.err)
	}
	return runSurfaceSelection(t, link.path, []byte{link.slot}, source.id)
}

func (fixture surfaceFixture) executable(t *testing.T) surfaceFixtureExecutable {
	t.Helper()
	surfaceFixtureBuilds.Lock()
	defer surfaceFixtureBuilds.Unlock()

	family := fixture.family
	source := family.sources[fixture.index]
	if link, ok := surfaceFixtureBuilds.links[source.id]; ok {
		return link
	}

	var group []surfaceFixtureSource
	if surfaceFixtureBuilds.project == nil {
		root, err := os.MkdirTemp(surfaceBatchRoot, "surface-fixtures-")
		if err != nil {
			return surfaceFixtureExecutable{err: err}
		}
		surfaceFixtureBuilds.project = &surfaceFixtureProject{root: root,
			session: compiler.NewIncrementalBuildSession()}
		surfaceFixtureBuilds.links = make(map[int]surfaceFixtureExecutable)
		// A single selected test builds only its fixture. Keep that link and
		// omit the fixture from any later batch.
		surfaceFixtureBuilds.first = fixture
		group = []surfaceFixtureSource{source}
	} else {
		sources := family.sources
		index := fixture.index
		if first := surfaceFixtureBuilds.first; first.family == family {
			sources = make([]surfaceFixtureSource, 0, len(family.sources)-1)
			sources = append(sources, family.sources[:first.index]...)
			sources = append(sources, family.sources[first.index+1:]...)
			if first.index < index {
				index--
			}
		}
		start := index / surfaceBatchSize * surfaceBatchSize
		// Fold a tail of at most two fixtures into the preceding group.
		if tail := len(sources) - start; start != 0 && tail <= 2 {
			start -= surfaceBatchSize
		}
		end := min(start+surfaceBatchSize, len(sources))
		if len(sources)-end <= 2 {
			end = len(sources)
		}
		group = sources[start:end]
	}
	path, err := surfaceFixtureBuilds.project.build(t, group, family.needsSurface)
	for slot, member := range group {
		surfaceFixtureBuilds.links[member.id] = surfaceFixtureExecutable{path: path, slot: byte(slot),
			err: err}
	}
	return surfaceFixtureBuilds.links[source.id]
}

func (project *surfaceFixtureProject) build(
	t *testing.T, sources []surfaceFixtureSource, needsSurface bool,
) (string, error) {
	t.Helper()
	if len(sources) == 0 || len(sources) > surfaceBatchSize+2 {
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
	testkit.WriteFiles(t, project.root, files)
	out := filepath.Join(project.root, fmt.Sprintf("surface-fixtures-%d", project.nextBuild))
	project.nextBuild++
	entry := filepath.Join(project.root, "app", "main.t4")
	opts := compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}}, Jobs: 1,
		MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
	}
	if _, err := project.session.BuildFileWithStatsOpt(entry, out, "linux-x64", opts); err != nil {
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
	t.Parallel()
	const first = 257
	project := surfaceFixtureProject{root: t.TempDir(), session: compiler.NewIncrementalBuildSession()}
	path, err := project.build(t, []surfaceFixtureSource{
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
	t.Run("keeps-prior-link", func(t *testing.T) {
		next, err := project.build(t, []surfaceFixtureSource{
			{id: first, text: "module app.main\nfunc main() -> Int:\n    return 27\n"},
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		if next == path {
			t.Fatalf("second link overwrote %s", path)
		}
		if output, exit := runSurfaceSelection(t, next, []byte{0}, first); output != "" || exit != 27 {
			t.Fatalf("second link output %q exit %d; want empty output and exit 27", output, exit)
		}
	})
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
		if _, err := project.build(t, []surfaceFixtureSource{source, source}, false); err == nil ||
			!strings.Contains(err.Error(), "duplicate Surface fixture ID") {
			t.Fatalf("expected duplicate fixture ID error, got %v", err)
		}
	})
}
