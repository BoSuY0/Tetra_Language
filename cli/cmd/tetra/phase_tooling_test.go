package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/cli/internal/cmd/ecopm"
	"tetra_language/compiler"
)

func TestPackageRunnerBuildsOnceAndFiltersFiftyCases(t *testing.T) {
	root := t.TempDir()
	writeCLIProjectFile(t, root, "Capsule.t4", `capsule Runner:
    id "tetra://runner"
    version "0.1.0"
    entry "src/main.t4"
    source "src"
    source "tests"
    target linux-x64
`)
	writeCLIProjectFile(t, root, "src/main.t4", "func main() -> Int:\n    return 0\n")
	for file := 0; file < 2; file++ {
		var source strings.Builder
		for i := 0; i < 25; i++ {
			fmt.Fprintf(&source, "test \"parse case %d\":\n    expect %d == %d\n\n", file*25+i, i, i)
		}
		source.WriteString("test \"ignored failure\":\n    expect false\n")
		writeCLIProjectFile(t, root, fmt.Sprintf("tests/file%d.t4", file), source.String())
	}
	builds := 0
	deps := cliDeps{buildFile: func(src, dst, target string, opt compiler.BuildOptions) (
		*compiler.BuildStats, error,
	) {
		builds++
		if !strings.Contains(src, "/.tetra_cache/test/") ||
			!strings.Contains(dst, "/.tetra_cache/test/") {
			t.Fatalf("runner escaped cache: %s %s", src, dst)
		}
		return compiler.BuildFileWithStatsOpt(src, dst, target, opt)
	}}
	var stdout, stderr bytes.Buffer
	args := []string{"test", "-run", "parse", "--jobs", "4"}
	code := runCLIWithDeps(args, root, deps, &stdout, &stderr)
	if code != 0 || builds != 1 || stderr.Len() != 0 ||
		!strings.Contains(stdout.String(), "50/50 passed") {
		t.Fatalf("exit %d builds %d\nstdout: %s\nstderr: %s", code, builds, &stdout, &stderr)
	}
	writeCLIProjectFile(t, root, "tests/capture.t4", `test "capture":
    print("captured test output")
    expect false

bench "measure":
    expect 40 + 2 == 42
`)
	stdout.Reset()
	stderr.Reset()
	code = runCLIWithDeps([]string{"test", "-run", "capture"}, root, deps, &stdout, &stderr)
	if code != 1 || builds != 2 || !strings.Contains(stdout.String(), "captured test output") ||
		!strings.Contains(stdout.String(), "stacktrace:") ||
		!strings.Contains(stdout.String(), "capture.t4:3") {
		t.Fatalf("exit %d builds %d\nstdout: %s\nstderr: %s", code, builds, &stdout, &stderr)
	}
	stdout.Reset()
	stderr.Reset()
	code = runCLIWithDeps([]string{"bench", "--iterations", "5"}, root, deps, &stdout, &stderr)
	if code != 0 || builds != 3 || !strings.Contains(stdout.String(), "BENCH measure: 5 iterations") {
		t.Fatalf("exit %d builds %d\nstdout: %s\nstderr: %s", code, builds, &stdout, &stderr)
	}
}

func TestPackageManagerSignedDiamondBuild(t *testing.T) {
	root := t.TempDir()
	packages := []string{"toolkit", "left", "right", "common"}
	keys := map[string]string{}
	seeds := map[string]string{}
	for _, name := range packages {
		key, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		keys["tetra://"+name] = base64.StdEncoding.EncodeToString(key)
		seed := filepath.Join(root, name+".key")
		encoded := base64.StdEncoding.EncodeToString(private.Seed())
		if err := os.WriteFile(seed, []byte(encoded), 0o600); err != nil {
			t.Fatal(err)
		}
		seeds[name] = seed
	}
	server := httptest.NewServer(ecopm.NewHub(filepath.Join(root, "hub"), "test-token", keys))
	defer server.Close()
	t.Setenv("TETRA_REGISTRY", server.URL)
	t.Setenv("TETRA_REGISTRY_TOKEN", "test-token")
	app := filepath.Join(root, "app")
	writeCLIProjectFile(t, app, "Capsule.t4", `capsule App:
    id "tetra://app"
    version "0.1.0"
    entry "src/main.t4"
    source "src"
    target linux-x64
`)
	writeCLIProjectFile(t, app, "src/main.t4", `module main
import toolkit
func main() -> Int:
    return toolkit.answer() - 42
`)
	phaseCommand(t, app, "eco", "login")
	t.Setenv("TETRA_REGISTRY_TOKEN", "")
	for _, info := range []struct{ name, version, deps, body string }{
		{"common", "1.0.0", "", "pub func answer() -> Int:\n    return 21\n"},
		{"common", "1.1.0", "", "pub func answer() -> Int:\n    return 0\n"},
		{"left", "1.0.0", "    deps:\n        common ^1.0.0\n",
			"import common\npub func answer() -> Int:\n    return common.answer()\n"},
		{"right", "1.0.0", "    deps:\n        common ~1.0.0\n",
			"import common\npub func answer() -> Int:\n    return common.answer()\n"},
		{"toolkit", "1.0.0", "    deps:\n        left 1.0.0\n        right >=1.0.0\n",
			"import left\nimport right\npub func answer() -> Int:\n" +
				"    return left.answer() + right.answer()\n"},
	} {
		packageRoot := filepath.Join(root, info.name+"-"+info.version)
		manifest := fmt.Sprintf("capsule %s:\n    id %q\n    version %q\n    source src\n%s",
			info.name, "tetra://"+info.name, info.version, info.deps)
		writeCLIProjectFile(t, packageRoot, "Capsule.t4", manifest)
		writeCLIProjectFile(t, packageRoot, "src/"+info.name+".t4", "module "+info.name+"\n"+info.body)
		archive := filepath.Join(root, info.name+"-"+info.version+".tdx")
		if err := packCapsuleProject(filepath.Join(packageRoot, "Capsule.t4"), archive); err != nil {
			t.Fatal(err)
		}
		phaseCommand(t, app, "eco", "publish", "--key", seeds[info.name], "--package", archive)
	}
	phaseCommand(t, app, "add", "toolkit@^1.0.0")
	lockPath := filepath.Join(app, "Tetra.lock")
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock, found, err := ecopm.DecodeLock(raw)
	if err != nil || !found || len(lock.Pins) != 4 || lock.Pins[0].Version != "1.0.0" {
		t.Fatalf("wrong resolved diamond: %s (%v)", raw, err)
	}
	phaseCommand(t, app, "update")
	next, err := os.ReadFile(lockPath)
	if err != nil || !bytes.Equal(raw, next) {
		t.Fatalf("lock changed without input changes: %v\n%s", err, next)
	}
	server.Close()
	t.Setenv("TETRA_REGISTRY", "")
	phaseCommand(t, app, "check")
	phaseCommand(t, app, "build", "-o", filepath.Join(app, "out"))
	phaseCommand(t, app, "run", "--release", "--", "alpha", "two words")
	phaseCommand(t, app, "eco", "trust", "snapshot", "--lock", lockPath,
		"-o", filepath.Join(app, "trust.json"))
	phaseCommand(t, app, "remove", "toolkit")
	remaining, err := os.ReadFile(lockPath)
	if err != nil || bytes.Contains(remaining, []byte("tetra://common")) {
		t.Fatalf("remove did not prune transitive dependencies: %v\n%s", err, remaining)
	}
}

func TestPackageManagerPinsLocalGitCommit(t *testing.T) {
	root := t.TempDir()
	dep, app := filepath.Join(root, "dep"), filepath.Join(root, "app")
	writeCLIProjectFile(t, dep, "Capsule.t4", `capsule GitPackage:
    id "tetra://git-package"
    version "1.0.0"
    source "src"
`)
	const gitlib = "module gitlib\nfunc answer() -> Int:\n    return %d\n"
	writeCLIProjectFile(t, dep, "src/gitlib.t4", fmt.Sprintf(gitlib, 42))
	git := func(args ...string) {
		t.Helper()
		config := []string{"-C", dep, "-c", "user.name=Tetra Test", "-c", "user.email=test@localhost",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
		cmd := exec.Command("git", append(config, args...)...)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, raw)
		}
	}
	git("init", "-q", "-b", "main", "--template=")
	git("add", "--", "Capsule.t4", "src/gitlib.t4")
	git("commit", "-qm", "Add package source")
	writeCLIProjectFile(t, app, "Capsule.t4", `capsule App:
    id "tetra://app"
    version "1.0.0"
    source "src"
    entry "src/main.t4"
    target "linux-x64"
`)
	writeCLIProjectFile(t, app, "src/main.t4", `module main
import gitlib
func main() -> Int:
    return gitlib.answer() - 42
`)
	url := &url.URL{Scheme: "file", Path: dep, Fragment: "main"}
	phaseCommand(t, app, "add", "--git", "git+"+url.String(), "git-package@1.0.0")
	lockPath := filepath.Join(app, "Tetra.lock")
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock, signed, err := ecopm.DecodeLock(raw)
	if err != nil || !signed || len(lock.Pins) != 1 || len(lock.Pins[0].Commit) != 40 {
		t.Fatalf("invalid Git pin: %v\n%s", err, raw)
	}
	writeCLIProjectFile(t, dep, "src/gitlib.t4", fmt.Sprintf(gitlib, 11))
	git("commit", "-qam", "Change package source")
	phaseCommand(t, app, "run")
	phaseCommand(t, app, "update")
	if next, err := os.ReadFile(lockPath); err != nil || bytes.Equal(raw, next) {
		t.Fatalf("tetra update did not refresh the Git pin: %v\n%s", err, next)
	}
}

func TestDocRunsExamplesAndWritesSafeSearchHTML(t *testing.T) {
	root := t.TempDir()
	writeCLIProjectFile(t, root, "sample.t4", `/// Return 42. <script>alert(1)</script>
/// `+"```tetra"+`
/// expect answer() == 42
/// `+"```"+`
func answer() -> Int:
    return 42

/// Run a complete program.
/// `+"```tetra"+`
/// func main() -> Int:
///     return 0
/// `+"```"+`
func example() -> Int:
    return answer()
`)
	out := phaseCommand(t, root, "doc", "--html", "doc.html", "sample.t4")
	if !strings.Contains(out, "Return 42") {
		t.Fatal(out)
	}
	raw, err := os.ReadFile(filepath.Join(root, "doc.html"))
	if err != nil || bytes.Contains(raw, []byte("<script>alert(1)</script>")) ||
		!bytes.Contains(raw, []byte("Search modules and symbols")) {
		t.Fatalf("unexpected generated HTML: %v\n%s", err, raw)
	}
	writeCLIProjectFile(t, root, "failure.t4", "/// ```tetra\n/// expect false\n/// ```\n"+
		"func wrong() -> Int:\n    return 1\n")
	var stdout, stderr bytes.Buffer
	code := runCLIWithDeps([]string{"doc", "failure.t4"}, root, cliDeps{}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "doctest failed") ||
		!strings.Contains(stderr.String(), "expect failed") {
		t.Fatalf("exit %d\n%s\n%s", code, &stdout, &stderr)
	}
}

func TestNativeCapsuleCompilesCSources(t *testing.T) {
	root := t.TempDir()
	writeCLIProjectFile(t, root, "Capsule.t4", `capsule Native:
    id "tetra://native"
    version "1.0.0"
    entry "main.t4"
    target "linux-x64"
[native]
libs = ["m"]
include_dirs = ["include"]
c_sources = ["native.c"]
`)
	writeCLIProjectFile(t, root, "include/constants.h", "#define OFFSET 1\n")
	writeCLIProjectFile(t, root, "native.c", "#include <constants.h>\n"+
		"int native_add(int value) { return value + OFFSET; }\n")
	writeCLIProjectFile(t, root, "main.t4", `extern "C":
    func native_add(value: i32) -> i32

func main() -> Int
uses io, link:
    unsafe:
        return native_add(41) - 42
`)
	phaseCommand(t, root, "run")
}

func TestDeveloperTemplatesBuildAndWorkspaceFilters(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "lib")
	phaseCommand(t, root, "new", "lib", lib)
	phaseCommand(t, lib, "check", "--interface-only")
	phaseCommand(t, lib, "test")
	driver := filepath.Join(root, "driver")
	phaseCommand(t, root, "new", "driver-linux", driver)
	phaseCommand(t, driver, "run")
	free := filepath.Join(root, "freestanding")
	phaseCommand(t, root, "new", "driver-freestanding", free)
	phaseCommand(t, free, "build", "--freestanding", "--emit=obj", "-o", "driver.o")

	workspace := filepath.Join(root, "workspace")
	phaseCommand(t, root, "new", "workspace", workspace)
	writeCLIProjectFile(t, workspace, "app/src/filters.t4", `test "selection passes":
    expect true

test "ignored by filter":
    expect false
`)
	phaseCommand(t, workspace, "workspace", "build", "--release")
	phaseCommand(t, workspace, "workspace", "test", "-run", "selection")
}

func TestRunFlagsForwardLiteralProgramArguments(t *testing.T) {
	root := t.TempDir()
	writeCLIProjectFile(t, root, "main.t4", "func main() -> Int:\n    return 0\n")
	deps := cliDeps{buildFile: func(src, dst, triple string, opt compiler.BuildOptions) (
		*compiler.BuildStats, error,
	) {
		if opt.Optimization != compiler.OptimizeRelease || !opt.DebugInfo {
			t.Fatalf("run lost build flags: optimization %q debug %t", opt.Optimization, opt.DebugInfo)
		}
		return nil, os.WriteFile(dst, []byte("#!/bin/sh\nprintf '<%s>\\n' \"$@\"\n"), 0o700)
	}}
	var stdout, stderr bytes.Buffer
	args := []string{"run", "--release", "-g", "--", "alpha", "--literal", "two words"}
	code := runCLIWithDeps(args, root, deps, &stdout, &stderr)
	if code != 0 || stdout.String() != "<alpha>\n<--literal>\n<two words>\n" {
		t.Fatalf("exit %d\n%s\n%s", code, &stdout, &stderr)
	}
}

func phaseCommand(t *testing.T, root string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if code := runCLIWithDeps(args, root, cliDeps{}, &out, &stderr); code != 0 {
		t.Fatalf("tetra %v: exit %d\n%s\n%s", args, code, &out, &stderr)
	}
	return out.String()
}
