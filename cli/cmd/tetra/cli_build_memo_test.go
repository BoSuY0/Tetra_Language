package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler"
)

type cliMemoArtifact struct {
	data       []byte
	mode       os.FileMode
	stats      []byte
	cacheState [32]byte
}

type cliBuildMemo struct {
	t          *testing.T
	project    string
	build      func(string, string, string, compiler.BuildOptions) (*compiler.BuildStats, error)
	artifacts  map[[32]byte]cliMemoArtifact
	realBuilds int
	hits       int
	compared   int
}

// installCLIBuildMemo is for sequential tests whose project and outputs are separate.
// An unsupported input or option always uses the real compiler.
func installCLIBuildMemo(t *testing.T, project string) *cliBuildMemo {
	t.Helper()
	project, err := filepath.Abs(project)
	if err != nil {
		t.Fatal(err)
	}
	previous := cliBuildFileWithStatsOpt
	if reflect.ValueOf(previous).Pointer() !=
		reflect.ValueOf(compiler.BuildFileWithStatsOpt).Pointer() {
		t.Fatal("CLI build memo is already installed")
	}
	memo := &cliBuildMemo{
		t: t, project: project, build: previous, artifacts: make(map[[32]byte]cliMemoArtifact),
	}
	cliBuildFileWithStatsOpt = memo.compile
	t.Cleanup(func() {
		cliBuildFileWithStatsOpt = previous
		t.Logf("CLI build memo: %d real builds, %d hits, %d byte comparisons",
			memo.realBuilds, memo.hits, memo.compared)
	})
	return memo
}

func (m *cliBuildMemo) compile(
	input, output, target string, opt compiler.BuildOptions,
) (*compiler.BuildStats, error) {
	if os.Getenv("TETRA_TEST_ENTRY_LEDGER") != "" {
		m.realBuilds++
		return m.build(input, output, target, opt)
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		m.realBuilds++
		return m.build(input, output, target, opt)
	}
	key, err := m.key(input, output, target, opt)
	if err != nil {
		m.realBuilds++
		return m.build(input, output, target, opt)
	}
	cacheState, cacheAbsent, err := memoCacheState(m.project)
	if err != nil {
		m.realBuilds++
		return m.build(input, output, target, opt)
	}
	artifact, hit := m.artifacts[key]
	hit = hit && artifact.cacheState == cacheState
	verify := os.Getenv("TETRA_TEST_BUILD_MEMO_VERIFY") == "1"
	if hit && !verify {
		if err := copyMemoArtifact(output, artifact); err != nil {
			return nil, err
		}
		m.hits++
		return decodeMemoStats(artifact.stats)
	}

	m.realBuilds++
	stats, err := m.build(input, output, target, opt)
	if err != nil {
		return stats, err
	}
	current, err := readMemoArtifact(output, stats)
	if err != nil {
		m.t.Logf("CLI build memo cannot record output: %v", err)
		return stats, nil
	}
	if hit && verify {
		m.compared++
		if artifact.mode != current.mode || !bytes.Equal(artifact.data, current.data) {
			m.t.Errorf("same build input produced different bytes or mode at %s", output)
		}
	}
	// The first build must start with no compiler cache. Bind reuse to the
	// exact cache that this successful build produced and the unchanged source.
	after, err := m.key(input, output, target, opt)
	if err != nil || key != after {
		m.t.Logf("CLI build memo did not record a changed input tree")
	} else if !hit && cacheAbsent {
		current.cacheState, _, err = memoCacheState(m.project)
		if err == nil {
			m.artifacts[key] = current
		}
	}
	return stats, nil
}

func (m *cliBuildMemo) key(
	input, output, target string, opt compiler.BuildOptions,
) ([32]byte, error) {
	var none [32]byte
	// Only this target's executable output has been compared across paths.
	if target != "linux-x64" {
		return none, fmt.Errorf("unverified target")
	}
	// Only plain and release executable builds are eligible. This also
	// rejects reports, external objects and future nonzero option fields.
	safe := opt
	safe.Jobs = 0
	safe.ReleaseOptimize = false
	safe.ProjectRoot = ""
	safe.SourceRoots = nil
	safe.DependencyRoots = nil
	if len(safe.LinkObjectPaths) == 0 {
		safe.LinkObjectPaths = nil
	}
	if !reflect.DeepEqual(safe, compiler.BuildOptions{}) {
		return none, fmt.Errorf("unsupported build options")
	}
	root, err := filepath.Abs(opt.ProjectRoot)
	if err != nil || opt.ProjectRoot == "" || root != m.project {
		return none, fmt.Errorf("unknown project root")
	}
	input, err = filepath.Abs(input)
	if err != nil || !memoPathWithin(root, input) {
		return none, fmt.Errorf("input outside project")
	}
	output, err = filepath.Abs(output)
	if err != nil || memoPathWithin(root, output) {
		return none, fmt.Errorf("output inside project")
	}
	outputDir := filepath.Dir(output)
	resolvedDir, err := filepath.EvalSymlinks(outputDir)
	if err != nil || resolvedDir != outputDir {
		return none, fmt.Errorf("symlink or missing output directory")
	}
	for _, path := range []string{root, input} {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			return none, fmt.Errorf("symlink or missing path: %s", path)
		}
	}
	h := sha256.New()
	workDir, err := os.Getwd()
	if err != nil {
		return none, err
	}
	metadata, err := json.Marshal(struct {
		Input, Target, WorkDir string
		Options                compiler.BuildOptions
		Environment            []string
	}{input, target, workDir, opt, os.Environ()})
	if err != nil {
		return none, err
	}
	writeMemoBytes(h, metadata)
	if err := hashMemoTree(h, root, true); err != nil {
		return none, err
	}
	// Reloading resolves every import again, so added competing modules and
	// changed fragments cannot be hidden by the saved build's source list.
	world, err := compiler.LoadWorldOpt(input, compiler.WorldOptions{
		Root: opt.ProjectRoot, SourceRoots: opt.SourceRoots, DependencyRoots: opt.DependencyRoots,
	})
	if err != nil {
		return none, err
	}
	for _, file := range world.Files {
		if file == nil {
			return none, fmt.Errorf("missing module")
		}
		if memoPathWithin(filepath.Join(root, ".tetra_cache"), file.Path) {
			return none, fmt.Errorf("source is inside compiler cache")
		}
		if err := hashMemoFile(h, file.Path); err != nil {
			return none, err
		}
		writeMemoBytes(h, file.Src)
		ext := filepath.Ext(file.Path)
		if ext == ".t4" || ext == ".tetra" {
			stem := strings.TrimSuffix(file.Path, ext)
			fragments, err := filepath.Glob(stem + ".parts/*" + ext)
			if err != nil {
				return none, err
			}
			for _, fragment := range fragments {
				if err := hashMemoFile(h, fragment); err != nil {
					return none, err
				}
			}
		}
	}
	var key [32]byte
	copy(key[:], h.Sum(nil))
	return key, nil
}

func memoPathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func hashMemoTree(h hash.Hash, root string, skipCompilerCache bool) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skipCompilerCache && path == filepath.Join(root, ".tetra_cache") {
				return filepath.SkipDir
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			writeMemoBytes(h, []byte(path))
			writeMemoBytes(h, []byte(info.Mode().String()))
			return nil
		}
		return hashMemoFile(h, path)
	})
}

func memoCacheState(project string) ([32]byte, bool, error) {
	var state [32]byte
	path := filepath.Join(project, ".tetra_cache")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return state, true, nil
	}
	if err != nil || !info.IsDir() {
		return state, false, fmt.Errorf("compiler cache is not a directory")
	}
	h := sha256.New()
	if err := hashMemoTree(h, path, false); err != nil {
		return state, false, err
	}
	copy(state[:], h.Sum(nil))
	return state, false, nil
}

func hashMemoFile(h hash.Hash, path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return fmt.Errorf("symlink or missing input: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("non-regular input: %s", path)
	}
	writeMemoBytes(h, []byte(path))
	writeMemoBytes(h, []byte(info.Mode().String()))
	if err := binary.Write(h, binary.BigEndian, info.Size()); err != nil {
		return err
	}
	_, err = io.Copy(h, file)
	return err
}

func writeMemoBytes(h hash.Hash, value []byte) {
	_ = binary.Write(h, binary.BigEndian, uint64(len(value)))
	_, _ = h.Write(value)
}

func readMemoArtifact(path string, stats *compiler.BuildStats) (cliMemoArtifact, error) {
	var artifact cliMemoArtifact
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return artifact, fmt.Errorf("output is not a regular file")
	}
	// The helper does not replay sidecars or path-bearing statistics.
	if stats != nil && (stats.CompilerPhaseProfilePath != "" ||
		stats.NativeArtifactCodegenManifestPath != "" ||
		stats.IntelArtifactCompatibilityReceiptPath != "") {
		return artifact, fmt.Errorf("output has path-dependent statistics")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return artifact, err
	}
	name := filepath.Base(path)
	base := name
	if ext := filepath.Ext(name); strings.EqualFold(ext, ".exe") || strings.EqualFold(ext, ".wasm") {
		base = strings.TrimSuffix(name, ext)
	}
	for _, entry := range entries {
		if entry.Name() == name {
			continue
		}
		if strings.HasPrefix(entry.Name(), name+".") ||
			strings.HasPrefix(entry.Name(), base+".") {
			return artifact, fmt.Errorf("output has sidecars")
		}
	}
	artifact.data, err = os.ReadFile(path)
	if err != nil {
		return artifact, err
	}
	artifact.mode = info.Mode().Perm()
	artifact.stats, err = json.Marshal(stats)
	return artifact, err
}

func copyMemoArtifact(path string, artifact cliMemoArtifact) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, artifact.mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, bytes.NewReader(artifact.data))
	if err == nil {
		err = file.Chmod(artifact.mode)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func decodeMemoStats(raw []byte) (*compiler.BuildStats, error) {
	var stats *compiler.BuildStats
	err := json.Unmarshal(raw, &stats)
	return stats, err
}

func TestCLIBuildMemoRejectsChangedInputs(t *testing.T) {
	t.Setenv("TETRA_TEST_BUILD_MEMO_VERIFY", "")
	for _, tc := range []struct {
		name    string
		change  func(*testing.T, string, *compiler.BuildOptions)
		badArch bool
	}{
		{name: "options", change: func(_ *testing.T, _ string, opt *compiler.BuildOptions) {
			opt.Jobs = 2
		}},
		{name: "release", change: func(_ *testing.T, _ string, opt *compiler.BuildOptions) {
			opt.ReleaseOptimize = true
		}},
		{name: "empty option slice", change: func(_ *testing.T, _ string, opt *compiler.BuildOptions) {
			opt.LinkObjectPaths = []string{}
		}},
		{name: "source", change: func(t *testing.T, dir string, _ *compiler.BuildOptions) {
			writeCLIProjectFile(t, dir, "project/main.tetra", "func main() -> Int:\n    return 1\n")
		}},
		{name: "project file", change: func(t *testing.T, dir string, _ *compiler.BuildOptions) {
			writeCLIProjectFile(t, dir, "project/metadata", "changed")
		}},
		{name: "compiler cache", change: func(t *testing.T, dir string, _ *compiler.BuildOptions) {
			writeCLIProjectFile(t, dir, "project/.tetra_cache/test-marker", "changed")
		}},
		{name: "environment", change: func(t *testing.T, _ string, _ *compiler.BuildOptions) {
			t.Setenv("TETRA_TEST_MEMO_ENV", "changed")
		}},
		{name: "target", badArch: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			project := filepath.Join(dir, "project")
			input := filepath.Join(project, "main.tetra")
			writeCLIProjectFile(t, dir, "project/main.tetra", "func main() -> Int:\n    return 0\n")
			memo := installCLIBuildMemo(t, project)
			opt := compiler.BuildOptions{Jobs: 1, ProjectRoot: project}
			target := mustHostTarget(t)
			first, err := cliBuildFileWithStatsOpt(input, filepath.Join(dir, "first"), target, opt)
			if err != nil {
				t.Fatal(err)
			}
			cached, err := cliBuildFileWithStatsOpt(input, filepath.Join(dir, "cached"), target, opt)
			if err != nil {
				t.Fatal(err)
			}
			wantReal, wantHits := 1, 1
			if target != "linux-x64" || os.Getenv("TETRA_TEST_ENTRY_LEDGER") != "" {
				wantReal, wantHits = 2, 0
			}
			if memo.realBuilds != wantReal || memo.hits != wantHits ||
				(wantHits == 1 && !reflect.DeepEqual(first, cached)) {
				t.Fatalf("same input: real=%d hits=%d", memo.realBuilds, memo.hits)
			}
			if tc.change != nil {
				tc.change(t, dir, &opt)
			}
			if tc.badArch {
				target = "bad-target"
			}
			_, err = cliBuildFileWithStatsOpt(input, filepath.Join(dir, "changed"), target, opt)
			if (err != nil) != tc.badArch {
				t.Fatalf("changed build error = %v", err)
			}
			if memo.realBuilds != wantReal+1 || memo.hits != wantHits {
				t.Fatalf("changed %s: real=%d hits=%d", tc.name, memo.realBuilds, memo.hits)
			}
		})
	}
}

func TestCLIBuildMemoDetectsDependencyChanges(t *testing.T) {
	t.Setenv("TETRA_TEST_BUILD_MEMO_VERIFY", "")
	for _, tc := range []struct {
		name    string
		change  func(*testing.T, string)
		wantErr bool
	}{
		{name: "source", change: func(t *testing.T, dir string) {
			writeCLIProjectFile(t, dir, "deps/math/core.t4",
				"module math.core\nfunc add(a: Int, b: Int) -> Int:\n    return a - b\n")
		}},
		{name: "fragment", change: func(t *testing.T, dir string) {
			writeCLIProjectFile(t, dir, "deps/math/core.parts/extra.t4",
				"module math.core\nfunc extra() -> Int:\n    return 2\n")
		}},
		{name: "ambiguous import", wantErr: true, change: func(t *testing.T, dir string) {
			writeCLIProjectFile(t, dir, "project/src/math/core.t4",
				"module math.core\nfunc add(a: Int, b: Int) -> Int:\n    return a + b\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			project := filepath.Join(dir, "project")
			input := filepath.Join(project, "src", "app", "main.t4")
			writeCLIProjectFile(t, dir, "project/src/app/main.t4",
				"module app.main\nimport math.core as math\n"+
					"func main() -> Int:\n    return math.add(40, 2)\n")
			writeCLIProjectFile(t, dir, "deps/math/core.t4",
				"module math.core\nfunc add(a: Int, b: Int) -> Int:\n    return a + b\n")
			writeCLIProjectFile(t, dir, "deps/math/core.parts/extra.t4",
				"module math.core\nfunc extra() -> Int:\n    return 1\n")
			opt := compiler.BuildOptions{Jobs: 1, ProjectRoot: project,
				SourceRoots:     []string{"src"},
				DependencyRoots: []compiler.ModuleRoot{{Root: filepath.Join(dir, "deps")}}}
			memo := installCLIBuildMemo(t, project)
			target := mustHostTarget(t)
			for _, name := range []string{"first", "cached"} {
				_, err := cliBuildFileWithStatsOpt(input, filepath.Join(dir, name), target, opt)
				if err != nil {
					t.Fatal(err)
				}
			}
			wantReal, wantHits := 1, 1
			if target != "linux-x64" || os.Getenv("TETRA_TEST_ENTRY_LEDGER") != "" {
				wantReal, wantHits = 2, 0
			}
			if memo.realBuilds != wantReal || memo.hits != wantHits {
				t.Fatalf("same dependency: real=%d hits=%d", memo.realBuilds, memo.hits)
			}
			tc.change(t, dir)
			_, err := cliBuildFileWithStatsOpt(input, filepath.Join(dir, "changed"), target, opt)
			if (err != nil) != tc.wantErr {
				t.Fatalf("changed dependency error = %v", err)
			}
			if memo.realBuilds != wantReal+1 || memo.hits != wantHits {
				t.Fatalf("changed dependency: real=%d hits=%d", memo.realBuilds, memo.hits)
			}
		})
	}
}

func TestCLIBuildMemoVerifiesOutputPaths(t *testing.T) {
	t.Setenv("TETRA_TEST_BUILD_MEMO_VERIFY", "1")
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	input := filepath.Join(project, "main.tetra")
	writeCLIProjectFile(t, dir, "project/main.tetra", "func main() -> Int:\n    return 0\n")
	memo := installCLIBuildMemo(t, project)
	opt := compiler.BuildOptions{Jobs: 1, ProjectRoot: project}
	for _, name := range []string{"first", "second"} {
		_, err := cliBuildFileWithStatsOpt(input, filepath.Join(dir, name), mustHostTarget(t), opt)
		if err != nil {
			t.Fatal(err)
		}
	}
	wantComparisons := 1
	if mustHostTarget(t) != "linux-x64" || os.Getenv("TETRA_TEST_ENTRY_LEDGER") != "" {
		wantComparisons = 0
	}
	if memo.realBuilds != 2 || memo.hits != 0 || memo.compared != wantComparisons {
		t.Fatalf("verification: real=%d hits=%d comparisons=%d",
			memo.realBuilds, memo.hits, memo.compared)
	}
}

func TestCLIBuildMemoDoesNotSkipReports(t *testing.T) {
	t.Setenv("TETRA_TEST_BUILD_MEMO_VERIFY", "")
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	input := filepath.Join(project, "main.tetra")
	writeCLIProjectFile(t, dir, "project/main.tetra", "func main() -> Int:\n    return 0\n")
	memo := installCLIBuildMemo(t, project)
	opt := compiler.BuildOptions{Jobs: 1, ProjectRoot: project, Explain: true}
	for _, name := range []string{"first", "second"} {
		output := filepath.Join(dir, name)
		if _, err := cliBuildFileWithStatsOpt(input, output, mustHostTarget(t), opt); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(output + ".explain.txt"); err != nil {
			t.Fatalf("missing report: %v", err)
		}
	}
	if memo.realBuilds != 2 || memo.hits != 0 {
		t.Fatalf("report builds: real=%d hits=%d", memo.realBuilds, memo.hits)
	}
}

func TestCLIBuildMemoDoesNotAddLedgerEntries(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	input := filepath.Join(project, "main.tetra")
	writeCLIProjectFile(t, dir, "project/main.tetra", "func main() -> Int:\n    return 0\n")
	ledger := filepath.Join(dir, "ledger.jsonl")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	calls := 0
	memo := &cliBuildMemo{t: t, project: project,
		build: func(string, string, string, compiler.BuildOptions) (*compiler.BuildStats, error) {
			calls++
			return nil, nil
		}}
	_, err := memo.compile(input, filepath.Join(dir, "output"), mustHostTarget(t),
		compiler.BuildOptions{Jobs: 1, ProjectRoot: project})
	if err != nil || calls != 1 || memo.realBuilds != 1 {
		t.Fatalf("ledger bypass: calls=%d real=%d error=%v", calls, memo.realBuilds, err)
	}
	if _, err := os.Stat(ledger); !os.IsNotExist(err) {
		t.Fatalf("memo wrote an extra ledger entry: %v", err)
	}
}

func TestCLIBuildMemoRejectsSidecars(t *testing.T) {
	for _, tc := range []struct{ output, sidecar string }{
		{"app[1]", "app[1].ui.json"},
		{"app.exe", "app.ui.json"},
		{"app.wasm", "app.ui.json"},
	} {
		t.Run(tc.output, func(t *testing.T) {
			dir := t.TempDir()
			writeCLIProjectFile(t, dir, tc.output, "executable")
			if _, err := readMemoArtifact(filepath.Join(dir, tc.output), nil); err != nil {
				t.Fatalf("ordinary output was rejected: %v", err)
			}
			writeCLIProjectFile(t, dir, tc.sidecar, "sidecar")
			if _, err := readMemoArtifact(filepath.Join(dir, tc.output), nil); err == nil {
				t.Fatal("recorded an output with a sidecar")
			}
		})
	}
}
