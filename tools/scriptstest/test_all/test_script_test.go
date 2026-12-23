package testall

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

const fakeGoRootQuery = `if [[ "${1-} ${2-}" == "env GOROOT" ]]; then
  printf '%s\n' "${TETRA_TEST_GOROOT:-$(dirname "$(dirname "$0")")}"
  exit 0
fi
`

func writePassingPython(t *testing.T, binDir string) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "python3"),
		shellScript("#!/usr/bin/env bash", "set -euo pipefail",
			`if [[ "${1-} ${2-}" == "-B "*/test-all/go_results.py ]]; then`,
			"  exec "+shellSingleQuote(python)+` "$@"`, "fi",
			`if [[ -n "${TETRA_TEST_PYTHON_LOG:-}" ]]; then`,
			`  printf '%s\n' "$*" >>"$TETRA_TEST_PYTHON_LOG"`, "fi"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
}

func writePassingTodiumScopeTest(t *testing.T, root string) {
	t.Helper()
	toolsDir := filepath.Join(root, "scripts", "tools")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(toolsDir, "test_todium_scope.sh"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\n"+
			"if [[ -n \"${TETRA_TEST_TODIUM_SCOPE_LOG:-}\" ]]; then\n"+
			"  printf 'todium-scope\\n' >>\"$TETRA_TEST_TODIUM_SCOPE_LOG\"\n"+
			"fi\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
}

func TestCanonicalTestScriptHasFocusedTargets(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	writePassingTodiumScopeTest(t, root)
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePassingPython(t, binDir)
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  rev-parse)
    exit 0
    ;;
  ls-files)
    exit 0
    ;;
  *)
    echo "unexpected git command: $*" >&2
    exit 9
    ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "gofmt"), []byte(`#!/usr/bin/env bash
set -euo pipefail
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	goLog := filepath.Join(root, "go.log")
	pythonLog := filepath.Join(root, "python.log")
	todiumScopeLog := filepath.Join(root, "todium-scope.log")
	if err := os.WriteFile(filepath.Join(binDir, "go"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\n"+fakeGoRootQuery+`
printf '%s\n' "$*" >>"${TETRA_TEST_GO_LOG:?}"
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := newTestAllCommand(
		t,
		root,
		root,
		"scripts/ci/test.sh",
		[]string{
			"TETRA_TEST_GO_LOG=" + goLog,
			"TETRA_TEST_PYTHON_LOG=" + pythonLog,
			"TETRA_TEST_TODIUM_SCOPE_LOG=" + todiumScopeLog,
		},
		"--frontend-focused",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("frontend-focused target failed: %v\n%s", err, out)
	}
	rawLog, err := os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("read go log: %v", err)
	}
	log := string(rawLog)
	for _, want := range []string{
		("test ./compiler/frontend/syntax ./compiler/driver -run " +
			"Lex|Parser|Flow|Diagnostic|Stabilization -count=1"),
		"test ./compiler/codegen/backend/wasm32_web -count=1",
	} {
		if !strings.Contains(log, want) {
			t.Fatalf("frontend-focused target missing %q in go calls:\n%s", want, log)
		}
	}
	for _, forbidden := range []string{
		"test ./compiler/...",
		"test ./cli/...",
		"test ./tools/...",
	} {
		if strings.Contains(log, forbidden) {
			t.Fatalf(
				"frontend-focused target should not run canonical full suite command %q; go calls:\n%s",
				forbidden,
				log,
			)
		}
	}
	rawPythonLog, err := os.ReadFile(pythonLog)
	if err != nil {
		t.Fatalf("read python log: %v", err)
	}
	pythonCalls := string(rawPythonLog)
	for _, want := range []string{
		"-m unittest scripts.tools.test_knowledge_graph",
		"tools/knowledge_graph/verify_baseline.py",
	} {
		if !strings.Contains(pythonCalls, want) {
			t.Fatalf("canonical graph gate missing %q; python calls:\n%s", want, pythonCalls)
		}
	}
	rawTodiumScopeLog, err := os.ReadFile(todiumScopeLog)
	if err != nil || !strings.Contains(string(rawTodiumScopeLog), "todium-scope") {
		t.Fatalf(
			"canonical Todium Scope Engine gate did not run: %v; log=%q",
			err,
			rawTodiumScopeLog,
		)
	}
	if !strings.Contains(string(out), "OK") {
		t.Fatalf("frontend-focused target should print OK; output:\n%s", out)
	}

	if err := os.WriteFile(goLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pythonLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(todiumScopeLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = newTestAllCommand(
		t,
		root,
		root,
		"scripts/ci/test.sh",
		[]string{
			"TETRA_TEST_GO_LOG=" + goLog,
			"TETRA_TEST_PYTHON_LOG=" + pythonLog,
			"TETRA_TEST_TODIUM_SCOPE_LOG=" + todiumScopeLog,
		},
		"--knowledge-graph-focused",
	)
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("knowledge-graph-focused target failed: %v\n%s", err, out)
	}
	rawLog, err = os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("read go log: %v", err)
	}
	log = string(rawLog)
	wantFocusedContract := "test ./tools/scriptstest/test_all -run " +
		"TestCanonicalTestScript.*FocusedTargets -count=1 -timeout=5m"
	if !strings.Contains(log, wantFocusedContract) {
		t.Fatalf(
			"knowledge-graph-focused target missing %q; go calls:\n%s",
			wantFocusedContract,
			log,
		)
	}
	for _, forbidden := range []string{
		"test ./compiler/...",
		"test ./cli/...",
		"test ./tools/...",
	} {
		if strings.Contains(log, forbidden) {
			t.Fatalf(
				"knowledge-graph-focused target ran broad %q; go calls:\n%s",
				forbidden,
				log,
			)
		}
	}
	rawPythonLog, err = os.ReadFile(pythonLog)
	if err != nil {
		t.Fatalf("read python log: %v", err)
	}
	pythonCalls = string(rawPythonLog)
	for _, want := range []string{
		"-m unittest scripts.tools.test_knowledge_graph",
		"tools/knowledge_graph/verify_baseline.py",
	} {
		if !strings.Contains(pythonCalls, want) {
			t.Fatalf(
				"knowledge-graph-focused target missing %q; python calls:\n%s",
				want,
				pythonCalls,
			)
		}
	}
	rawTodiumScopeLog, err = os.ReadFile(todiumScopeLog)
	if err != nil || !strings.Contains(string(rawTodiumScopeLog), "todium-scope") {
		t.Fatalf(
			"focused Todium Scope Engine gate did not run: %v; log=%q",
			err,
			rawTodiumScopeLog,
		)
	}
	if !strings.Contains(string(out), "OK") {
		t.Fatalf("knowledge-graph-focused target should print OK; output:\n%s", out)
	}
}

func TestTOONFormatCheckCoversExpandedStructuredSurfaces(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "scripts", "ci", "toon-format-check.sh")
	if out, err := exec.Command("bash", "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("bash -n failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(script)
	if err != nil {
		t.Fatalf("read toon format check: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"GOTMPDIR",
		"lsp --stdio-smoke",
		"lsp --stdio --format=toon",
		"smoke --list --target linux-x64 --format=toon",
		"smoke --target linux-x64 --run=false",
		"--report-format=both",
		"gen-manifest",
		"validate-test-all-summary",
		"eco verify",
		"eco seed export",
		"eco needmap",
		"compiler/runtime/webrt",
		"OK toon-format-check",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("toon format check missing %q", want)
		}
	}
}

func TestCanonicalTestScriptArtifactFollowsTetraVersion(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	writePassingTodiumScopeTest(t, root)
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePassingPython(t, binDir)
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  rev-parse)
    exit 0
    ;;
  ls-files)
    exit 0
    ;;
  *)
    echo "unexpected git command: $*" >&2
    exit 9
    ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "gofmt"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "go"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\n"+fakeGoRootQuery+"exit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "tetra"),
		[]byte(("#!/usr/bin/env bash\nset -euo pipefail\nif [[ \"${1:-}\" == ve" +
			"rsion ]]; then echo v0.4.0; exit 0; fi\nexit 9\n")),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	cmd := newTestAllCommand(
		t,
		root,
		root,
		"scripts/ci/test.sh",
		nil,
		"--frontend-focused",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("frontend-focused target failed: %v\n%s", err, out)
	}
	if !strings.Contains(
		string(out),
		"Artifact: tetra.release.v0_4_0.go-test-suite.v1",
	) {
		t.Fatalf("test.sh artifact should follow ./tetra version; output:\n%s", out)
	}
}

func TestCanonicalTestScriptSkipsDeletedTrackedGoFilesDuringFormatCheck(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	writePassingTodiumScopeTest(t, root)
	if err := os.WriteFile(
		filepath.Join(root, "existing.go"),
		[]byte("package main\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "untracked.go"),
		[]byte("package main\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePassingPython(t, binDir)
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  rev-parse)
    exit 0
    ;;
  ls-files)
    printf 'existing.go\0deleted.go\0untracked.go\0'
    exit 0
    ;;
  *)
    echo "unexpected git command: $*" >&2
    exit 9
    ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	gofmtLog := filepath.Join(root, "gofmt.log")
	if err := os.WriteFile(filepath.Join(binDir, "gofmt"), []byte(`#!/usr/bin/env bash
set -euo pipefail
for path in "$@"; do
  if [[ "$path" == -* ]]; then
    continue
  fi
  printf '%s\n' "$path" >>"${TETRA_TEST_GOFMT_LOG:?}"
  if [[ ! -e "$path" ]]; then
    echo "lstat $path: no such file or directory" >&2
    exit 123
  fi
done
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(binDir, "go"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\n"+fakeGoRootQuery+"exit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	cmd := newTestAllCommand(
		t,
		root,
		root,
		"scripts/ci/test.sh",
		[]string{"TETRA_TEST_GOFMT_LOG=" + gofmtLog},
		"--frontend-focused",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf(
			"frontend-focused target should ignore deleted tracked Go files: %v\n%s",
			err,
			out,
		)
	}
	rawLog, err := os.ReadFile(gofmtLog)
	if err != nil {
		t.Fatalf("read gofmt log: %v", err)
	}
	log := string(rawLog)
	for _, want := range []string{"existing.go", "untracked.go"} {
		if !strings.Contains(log, want) {
			t.Fatalf("format check did not inspect %s; gofmt log:\n%s", want, log)
		}
	}
	if strings.Contains(log, "deleted.go") {
		t.Fatalf(
			"format check passed deleted tracked file to gofmt; gofmt log:\n%s",
			log,
		)
	}
}

func TestCanonicalTestScriptUsageDocumentsFocusedTargets(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "ci", "test.sh"))
	if err != nil {
		t.Fatalf("read ci test script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"Usage: bash scripts/ci/test.sh [--fresh] [--frontend-focused | --knowledge-graph-focused]",
		"--frontend-focused",
		"--knowledge-graph-focused",
		"TETRA_GO_SHARDS=0 selects the unsharded Go tests",
		"--fresh runs the tests without the Go result cache",
		"go test ./compiler/frontend/syntax ./compiler/driver -run",
		"go test ./compiler/codegen/backend/wasm32_web -count=1 -timeout=45m",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("scripts/ci/test.sh missing usage/contract text %q", want)
		}
	}
	assertNoLegacyMention(t, text, "scripts/test.sh", "scripts/ci/test.sh usage")
}

// The hermetic environment carries no Go toolchain variables, so every pinned
// value the fake go records must come from test.sh itself.
func TestCanonicalTestScriptPinsRuntimeTrustGoToolchain(t *testing.T) {
	root := t.TempDir()
	goRoot := filepath.Join(root, "pinned toolchain")
	if err := os.MkdirAll(filepath.Join(goRoot, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goRoot, "bin", "gofmt"),
		[]byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "ci", "test.sh"),
		filepath.Join(root, "scripts", "ci", "test.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	writePassingTodiumScopeTest(t, root)
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePassingPython(t, binDir)
	goLog := filepath.Join(root, "go.log")
	// Record the handoff independently of the pinned reference commands.
	bootstrapScript := filepath.Join(root, "scripts/dev/bootstrap.sh")
	if err := os.MkdirAll(filepath.Dir(bootstrapScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bootstrapScript, []byte(`#!/bin/bash
set -euo pipefail
[[ $# == 3 && "$1 $2" == "--self-host -o" && ! -e $3 && -z ${TETRA_STAGE0:-} ]]
printf '%s\n' "$3" >>"$TETRA_TEST_GO_LOG.native"
printf '#!/bin/bash\nprintf "%%s\\n" "$*"\n' >"$3"
chmod +x "$3"
`), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"git": `#!/usr/bin/env bash
case "$1" in
  rev-parse | ls-files) exit 0 ;;
esac
echo "unexpected git command: $*" >&2
exit 9
`,
		"gofmt":   "#!/usr/bin/env bash\necho 'used host gofmt' >&2\nexit 41\n",
		"findmnt": "#!/usr/bin/env bash\nprintf 'btrfs rw\\n'\n",
		"fake-go-shard": `#!/usr/bin/env bash
set -euo pipefail
printf 'GOTOOLCHAIN=%s GOEXPERIMENT=%s CGO_ENABLED=%s GOAMD64=%s :: go-shard %s\n' \
  "$GOTOOLCHAIN" "$GOEXPERIMENT" "$CGO_ENABLED" "$GOAMD64" "$*" >>"$TETRA_TEST_GO_LOG"
if [[ -n "${TETRA_TEST_CACHE_LOG:-}" ]]; then
  printf '%s\n' "$GOTMPDIR" "$TMPDIR" >"$TETRA_TEST_CACHE_LOG.shard"
fi
if [[ "${TETRA_FAIL_FMT:-0}" == 1 ]]; then exit 19; fi
`,
		// Only the Go test sharder is built with Go.
		"go": "#!/usr/bin/env bash\nset -euo pipefail\n" + fakeGoRootQuery + `
printf 'GOTOOLCHAIN=%s GOEXPERIMENT=%s CGO_ENABLED=%s GOAMD64=%s :: %s\n' \
  "${GOTOOLCHAIN-}" "${GOEXPERIMENT-}" "${CGO_ENABLED-}" "${GOAMD64-}" "$*" \
  >>"${TETRA_TEST_GO_LOG:?}"
if [[ -n "${TETRA_TEST_CACHE_LOG:-}" && "$1" == run &&
      "$*" == *./tools/cmd/validate/line-length* ]]; then
  printf '%s\n' "$GOCACHE" "$GOTMPDIR" >"$TETRA_TEST_CACHE_LOG"
fi
if [[ "$1" == build ]]; then
  package="${*: -1}"
  while [[ $# -gt 1 ]]; do
    if [[ "$1" == -o ]]; then
      if [[ "$package" == ./tools/cmd/go-shard ]]; then
        cp -- "$(command -v fake-go-shard)" "$2"
      else
        echo "unexpected Go build: $package" >&2
        exit 33
      fi
      chmod +x "$2"
    fi
    shift
  done
fi
exit 0
`,
	} {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cmd := newTestAllCommand(
		t,
		root,
		root,
		"scripts/ci/test.sh",
		[]string{"TETRA_TEST_GO_LOG=" + goLog,
			"TETRA_TEST_GOROOT=" + goRoot},
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("canonical target failed: %v\n%s", err, out)
	}
	assertShardCleanup := func() {
		t.Helper()
		paths, err := filepath.Glob(filepath.Join(root, ".cache", "ci-test-*"))
		if err != nil || len(paths) != 0 {
			t.Fatalf("shard outputs were not cleaned: %v, %v", paths, err)
		}
	}
	assertShardCleanup()
	failure := newTestAllCommand(t, root, root, "scripts/ci/test.sh", []string{
		"TETRA_TEST_GO_LOG=" + filepath.Join(root, "go-failure.log"),
		"TETRA_TEST_GOROOT=" + goRoot,
		"TETRA_GO_SHARDS=1", "TETRA_FAIL_FMT=1",
	})
	if out, err := failure.CombinedOutput(); err == nil {
		t.Fatalf("failing shard runner passed:\n%s", out)
	}
	assertShardCleanup()
	rawLog, err := os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("read go log: %v", err)
	}

	pinnedEnv := func(cgo string) string {
		return "GOTOOLCHAIN=" + runtimeTrustGoToolchain(t) +
			" GOEXPERIMENT=nodwarf5 CGO_ENABLED=" + cgo + " GOAMD64=v1"
	}
	var calls, cgoCalls []string
	for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
		env, args, ok := strings.Cut(line, " :: ")
		if !ok {
			t.Fatalf("malformed go log line %q", line)
		}
		switch env {
		case pinnedEnv("0"):
			calls = append(calls, args)
		case pinnedEnv("1"):
			cgoCalls = append(cgoCalls, args)
		default:
			t.Fatalf("go %s ran with %s; want %s", args, env, pinnedEnv("0"))
		}
	}
	built, err := os.ReadFile(goLog + ".native")
	if err != nil || !strings.HasSuffix(string(built), "/tetra\n") ||
		!strings.Contains(string(built), "/ci-linux-native/run-") ||
		strings.Contains(string(rawLog), "--pending") ||
		strings.Contains(string(rawLog), " ./cli/cmd/tetra") {
		t.Fatalf("expected fresh native CLI and complete validator: %s %v\n%s", built, err, rawLog)
	}
	for _, want := range []string{
		"run -buildvcs=false ./tools/cmd/validate/line-length",
		"build -p=4 -buildvcs=false -o ",
		"go-shard --out ",
		"run -buildvcs=false ./tools/cmd/repo validate-linux-native-targets",
	} {
		found := false
		for _, call := range calls {
			found = found || strings.HasPrefix(call, want)
		}
		if !found {
			t.Fatalf("canonical target has no pinned go call %q; calls:\n%s", want, rawLog)
		}
	}
	if !strings.Contains(string(rawLog), " ./... ./compiler/... ./cli/... ./tools/...\n") {
		t.Fatalf("sharded target does not cover every workspace module:\n%s", rawLog)
	}
	if !strings.Contains(string(rawLog), "--cache-results") {
		t.Fatalf("default target did not enable result reuse:\n%s", rawLog)
	}
	if !strings.Contains(string(rawLog), "--result-cache ") {
		t.Fatalf("default target did not set the standalone result cache directory:\n%s", rawLog)
	}

	const cgoPrefix = "test ./compiler/tests/memory -run ^("
	if len(cgoCalls) != 1 || !strings.HasPrefix(cgoCalls[0], cgoPrefix) {
		t.Fatalf("want one CGO_ENABLED=1 call %q...; calls:\n%s", cgoPrefix, rawLog)
	}
	pattern, _, ok := strings.Cut(strings.TrimPrefix(cgoCalls[0], cgoPrefix), ")$ ")
	if !ok {
		t.Fatalf("cgo refusal call has no anchored -run pattern: %s", cgoCalls[0])
	}
	required := []string{
		"TestAutoIslandClosedSourceRouteV2Native",
		"TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal",
		"TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal",
	}
	if pattern != strings.Join(required, "|") {
		t.Fatalf("wrong standalone cgo refusal roster: %s", pattern)
	}
	// A renamed test would leave the -run pattern matching nothing, which go
	// test reports as a pass.
	var sources strings.Builder
	paths, err := filepath.Glob(filepath.Join(repoRoot(t), "compiler/tests/memory/*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources.Write(raw)
	}
	for _, name := range required {
		if !strings.Contains(sources.String(), "\nfunc "+name+"(t *testing.T) {") {
			t.Fatalf("cgo refusal test %s is not in ./compiler/tests/memory", name)
		}
	}
	undoLog := filepath.Join(root, "go-undo.log")
	undo := newTestAllCommand(t, root, root, "scripts/ci/test.sh", []string{
		"TETRA_TEST_GO_LOG=" + undoLog,
		"TETRA_TEST_GOROOT=" + goRoot,
		"TETRA_GO_SHARDS=0",
	}, "--fresh")
	if out, err := undo.CombinedOutput(); err != nil {
		t.Fatalf("default canonical target failed: %v\n%s", err, out)
	}
	undoRaw, err := os.ReadFile(undoLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(undoRaw),
		"test ./... ./compiler/... ./cli/... ./tools/... -p=4 -count=1 -timeout=45m") ||
		strings.Contains(string(undoRaw), " :: go-shard ") {
		t.Fatalf("unsharded fresh target ran unexpected Go commands:\n%s", undoRaw)
	}

	t.Run("standalone scratch fallback", func(t *testing.T) {
		cacheLog := filepath.Join(root, "go-cache.log")
		cmd := newTestAllCommand(t, root, root, "scripts/ci/test.sh", []string{
			"TETRA_TEST_GO_LOG=" + filepath.Join(root, "go-scratch.log"),
			"TETRA_TEST_GOROOT=" + goRoot,
			"TETRA_TEST_CACHE_LOG=" + cacheLog,
		})
		cmd.Env = slices.DeleteFunc(cmd.Env, func(entry string) bool {
			key, _, _ := strings.Cut(entry, "=")
			return key == "TMPDIR" || key == "GOTMPDIR"
		})
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("scratch fallback: %v\n%s", err, out)
		}
		dir := filepath.Join(root, ".cache", "ci-tmp", "shard-builds")
		want := dir + "\n" + dir + "\n"
		if got, err := os.ReadFile(cacheLog + ".shard"); err != nil || string(got) != want {
			t.Fatalf("standalone scratch = %q, %v; want %q", got, err, want)
		}
	})

	t.Run("bootstrap handoff", func(t *testing.T) {
		pattern := filepath.Join(root, ".cache", "ci-linux-native", "run-*")
		existing, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		bootstrap := filepath.Join(t.TempDir(), "bootstrap tetra")
		if err := os.WriteFile(bootstrap, []byte(
			"#!/usr/bin/env bash\nprintf '%s\\n' \"$*\"\n",
		), 0o755); err != nil {
			t.Fatal(err)
		}
		reuseLog := filepath.Join(root, "go-reuse.log")
		cacheLog := filepath.Join(root, "line-length-cache.log")
		cmd := newTestAllCommand(t, root, root, "scripts/ci/test.sh", []string{
			"TETRA_CI_NATIVE_CLI=" + bootstrap,
			"TETRA_TEST_GO_LOG=" + reuseLog,
			"TETRA_TEST_GOROOT=" + goRoot,
			"TETRA_TEST_CACHE_LOG=" + cacheLog,
		}, "--fresh")
		var cachePaths []string
		for _, entry := range cmd.Env {
			key, value, _ := strings.Cut(entry, "=")
			if key == "GOCACHE" || key == "GOTMPDIR" {
				cachePaths = append(cachePaths, value)
			}
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("bootstrap handoff failed: %v\n%s", err, out)
		}
		if _, err := os.Stat(reuseLog + ".native"); !os.IsNotExist(err) {
			t.Fatal("handoff rebuilt the supplied native compiler")
		}
		got, err := os.ReadFile(cacheLog)
		if err != nil || len(cachePaths) != 2 || string(got) != strings.Join(cachePaths, "\n")+"\n" {
			t.Fatalf("line-length cache = %q, %v; want %q", got, err, cachePaths)
		}
		got, err = os.ReadFile(reuseLog)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), " ./cli/cmd/tetra\n") ||
			strings.Contains(string(got), "--cache-results") ||
			!strings.Contains(string(got), " :: go-shard --out ") {
			t.Fatalf("fresh handoff must run shards without rebuilding the CLI:\n%s", got)
		}
		if !strings.Contains(string(got), "--result-cache ") {
			t.Fatalf("fresh run did not set the standalone result cache directory:\n%s", got)
		}
		reportDirs, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		fresh := slices.DeleteFunc(reportDirs, func(dir string) bool {
			return slices.Contains(existing, dir)
		})
		if len(fresh) != 1 {
			t.Fatalf("expected one new native report directory, got %q", fresh)
		}
		reportDir := fresh[0]
		wantReports := map[string]string{"targets.json": "targets --format=json\n"}
		for _, triple := range []string{"x86", "x64", "x32"} {
			for kind, flag := range map[string]string{
				"abi": "--abi", "atomic": "--atomic-stress", "fuzz": "--fuzz",
			} {
				wantReports[triple+"-"+kind+".json"] =
					"test --target " + triple + " " + flag + " --report=json\n"
			}
		}
		for name, want := range wantReports {
			got, err := os.ReadFile(filepath.Join(reportDir, name))
			if err != nil || string(got) != want {
				t.Errorf("native report %s = %q, %v; want %q", name, got, err, want)
			}
		}
		if _, err := os.Stat(filepath.Join(reportDir, "tetra")); !os.IsNotExist(err) {
			t.Errorf("unexpected native CLI in report directory: %v", err)
		}

		missing := newTestAllCommand(t, root, root, "scripts/ci/test.sh", []string{
			"TETRA_CI_NATIVE_CLI=missing tetra",
			"TETRA_TEST_GO_LOG=" + reuseLog,
			"TETRA_TEST_GOROOT=" + goRoot,
		})
		out, err := missing.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "TETRA_CI_NATIVE_CLI is not an executable") {
			t.Fatalf("invalid handoff was not rejected: %v\n%s", err, out)
		}
	})
}

// runtimeTrustGoToolchain returns the Go release that runtime object trust
// requires of the compiler's own build.
func runtimeTrustGoToolchain(t *testing.T) string {
	t.Helper()
	path := filepath.Join(
		repoRoot(t),
		"compiler",
		"runtime",
		"runtimeobjecttrust",
		"embedded_standalone_static.go",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read runtime trust build check: %v", err)
	}
	_, rest, ok := strings.Cut(string(raw), `info.GoVersion != "`)
	version, _, closed := strings.Cut(rest, `"`)
	release, nodwarf5 := strings.CutSuffix(version, "-X:nodwarf5")
	if !ok || !closed || !nodwarf5 || !strings.HasPrefix(release, "go1.") {
		t.Fatalf("%s has no go1.N.N-X:nodwarf5 GoVersion check", path)
	}
	return release
}

func Test_cheatsheet_docs_example_eco_pack_unpack(t *testing.T) {
	root := repoRoot(t)
	commands := cheatsheetShellCommandsInSection(
		t,
		filepath.Join(root, "docs", "user", "start", "cli_cheatsheet.md"),
		"## Eco And Artifacts",
	)
	snippet := cheatsheetEcoPackUnpackSnippet(t, commands)
	want := []string{
		`tmp_dir="$(mktemp -d)"`,
		`./tetra eco pack --project examples/cli/projects/hello_t4/Capsule.t4 -o "$tmp_dir/package.tdx"`,
		`./tetra eco unpack "$tmp_dir/package.tdx" -C "$tmp_dir/unpacked"`,
		`go run ./tools/cmd/repo validate-eco-unpack --dir "$tmp_dir/unpacked"`,
	}
	if strings.Join(snippet, "\n") != strings.Join(want, "\n") {
		t.Fatalf(
			"cheatsheet eco pack/unpack docs example is not the validated command form\nwant:\n%s\ngot:\n%s",
			strings.Join(want, "\n"),
			strings.Join(snippet, "\n"),
		)
	}

	script := filepath.Join(t.TempDir(), "cheatsheet-eco-pack-unpack.sh")
	if err := os.WriteFile(script, []byte(cheatsheetDocsExampleScript(snippet)), 0o755); err != nil {
		t.Fatalf("write docs example script: %v", err)
	}
	cmd := exec.Command("bash", script)
	cmd.Dir = root
	cmd.Env = repoDocsExampleEnv(t, root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cheatsheet eco pack/unpack docs example failed: %v\n%s", err, out)
	}
}

func repoDocsExampleEnv(t *testing.T, root string) []string {
	t.Helper()
	tmp := t.TempDir()
	env := map[string]string{
		"GOENV":       "off",
		"GOFLAGS":     "",
		"GOTELEMETRY": "off",
		"GOWORK":      filepath.Join(root, "go.work"),
		"LANG":        "C",
		"LC_ALL":      "C",
		"PATH":        os.Getenv("PATH"),
		"TEMP":        tmp,
		"TMP":         tmp,
		"TMPDIR":      tmp,
		"TZ":          "UTC",
	}
	if home := os.Getenv("HOME"); home != "" {
		env["HOME"] = home
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key+"="+env[key])
	}
	return out
}

func Test_stdlib_standard_library_guide_tetra_doc_examples_invariant(t *testing.T) {
	root := repoRoot(t)
	guidePath := filepath.Join(
		root,
		"docs",
		"user",
		"platform",
		"standard_library_guide.md",
	)
	raw, err := os.ReadFile(guidePath)
	if err != nil {
		t.Fatalf("read standard library guide: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"stable stdlib modules render as `lib.core.<name>`",
		"experimental stdlib modules render as `lib.experimental.<name>`",
		"`examples/cli/flow/flow_hello.tetra`",
		"- **Need:** Slice summation helpers (`sum_i32`, `weighted_sum_i32`, `sum_u8`)",
		"- **Import:** `import lib.core.slices as slices`",
		"- **Example:** `examples/cli/core/data/core_slices_smoke.tetra`",
		"- **Effects:** `mem`",
		"`slices.sum_i32(values)`",
		"`slices.weighted_sum_i32(values)`",
		"`slices.sum_u8(values)`",
		"- **Need:** ASCII length, ASCII sum, and empty checks",
		"- **Import:** `import lib.core.strings as strings`",
		"- **Example:** `examples/cli/core/data/core_strings_smoke.tetra`",
		"`strings.ascii_len(value)`",
		"`strings.ascii_sum(value)`",
		"`strings.is_empty(value)`",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(
				"standard_library_guide missing generated-docs naming invariant %q",
				want,
			)
		}
	}
	for _, forbidden := range []string{
		"Slice length and first/fallback helpers",
		"String length and prefix-style helpers",
		"prefix-style helpers",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf(
				"standard_library_guide contains outdated slices/strings wording %q",
				forbidden,
			)
		}
	}

	commands := markdownShellCommandsInSection(t, guidePath, "## Verification")
	workflow := strings.Join(commands, "\n")
	for _, want := range []string{
		`./tetra doc \`,
		`lib/core \`,
		`lib/experimental \`,
		`examples/cli/core/memory/core_capability_smoke.tetra \`,
		`examples/cli/core/data/core_math_smoke.tetra \`,
		`> reports/stdlib-api-docs.md`,
		`go run ./tools/cmd/repo validate-api-docs --docs reports/stdlib-api-docs.md`,
		`go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`,
		`./tetra doc examples > reports/examples-docs.md`,
	} {
		if !strings.Contains(workflow, want) {
			t.Fatalf(
				"standard_library_guide verification workflow missing %q in commands:\n%s",
				want,
				workflow,
			)
		}
	}
	stdlibDocs := workflow[:strings.Index(
		workflow,
		`go run ./tools/cmd/repo validate-api-docs --docs reports/stdlib-api-docs.md`,
	)]
	if strings.Contains(stdlibDocs, "./tetra doc examples") ||
		!strings.Contains(stdlibDocs, "lib/core") ||
		!strings.Contains(stdlibDocs, "lib/experimental") {
		t.Fatalf(
			("standard_library_guide stdlib docs workflow must document lib/" +
				"core and lib/experimental before examples-only docs:\n%s"),
			workflow,
		)
	}
}

func Test_core_capability_smoke_examples_index_invariant(t *testing.T) {
	root := repoRoot(t)
	examplePath := filepath.Join(
		root,
		"examples",
		"cli",
		"core",
		"memory",
		"core_capability_smoke.tetra",
	)
	rawExample, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read core capability smoke example: %v", err)
	}
	example := string(rawExample)
	for _, want := range []string{
		"module examples.cli.core.memory.core_capability_smoke",
		"import lib.core.capability as capability",
		"uses alloc, capability, io, mem, mmio:",
		"unsafe:",
		"let mem_cap: cap.mem = capability.mem()",
		"let io_cap: cap.io = capability.io()",
		"let stored: UInt8 = core.store_u8(mem_ptr, 17, mem_cap)",
		"let written: Int = core.mmio_write_i32(io_ptr, 25, io_cap)",
		"return out",
	} {
		if !strings.Contains(example, want) {
			t.Fatalf("core capability smoke example missing %q", want)
		}
	}

	rawIndex, err := os.ReadFile(
		filepath.Join(root, "docs", "user", "reference", "examples_index.md"),
	)
	if err != nil {
		t.Fatalf("read examples index: %v", err)
	}
	index := normalizedStaticText(rawIndex)
	for _, want := range []string{
		"- **Example:** `examples/cli/core/memory/core_capability_smoke.tetra`",
		"- **Purpose:** Current core capability token acquisition smoke for `cap.mem` and `cap.io`.",
		"- **Target group:** native",
		"- **Expected behavior:** exits 42 using only caller-owned heap memory",
	} {
		if !strings.Contains(index, want) {
			t.Fatalf("examples index missing capability smoke row %q", want)
		}
	}
}

func Test_examples_index_has_rows_for_every_core_smoke(t *testing.T) {
	root := repoRoot(t)
	coreSmokes, err := filepath.Glob(
		filepath.Join(root, "examples", "cli", "core", "*", "core_*_smoke.tetra"),
	)
	if err != nil {
		t.Fatalf("glob core smoke examples: %v", err)
	}
	if len(coreSmokes) == 0 {
		t.Fatal("no core smoke examples found")
	}
	rawIndex, err := os.ReadFile(
		filepath.Join(root, "docs", "user", "reference", "examples_index.md"),
	)
	if err != nil {
		t.Fatalf("read examples index: %v", err)
	}
	rows := examplesIndexRowsByPath(string(rawIndex))
	for _, examplePath := range coreSmokes {
		rel, err := filepath.Rel(root, examplePath)
		if err != nil {
			t.Fatalf("relative path for %s: %v", examplePath, err)
		}
		rel = filepath.ToSlash(rel)
		row, ok := rows[rel]
		if !ok {
			t.Fatalf("examples index missing core smoke row for %s", rel)
		}
		if row.purpose == "" {
			t.Fatalf("examples index core smoke row for %s missing purpose", rel)
		}
		if !strings.Contains(row.target, "native") &&
			!strings.Contains(row.target, "wasm") {
			t.Fatalf(
				"examples index core smoke row for %s has invalid target group %q",
				rel,
				row.target,
			)
		}
		expected := strings.ToLower(row.expected)
		if !strings.Contains(expected, "exits ") &&
			!strings.Contains(expected, "build-only") &&
			!strings.Contains(expected, "check-only") {
			t.Fatalf(
				"examples index core smoke row for %s missing expected behavior: %q",
				rel,
				row.expected,
			)
		}
	}
}

type examplesIndexRow struct {
	purpose  string
	target   string
	expected string
}

func examplesIndexRowsByPath(markdown string) map[string]examplesIndexRow {
	rows := map[string]examplesIndexRow{}
	currentPath := ""
	currentField := ""
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- **Example:**") {
			currentPath = strings.Trim(
				strings.TrimSpace(strings.TrimPrefix(trimmed, "- **Example:**")),
				"`",
			)
			if strings.HasPrefix(currentPath, "examples/") {
				rows[currentPath] = examplesIndexRow{}
			} else {
				currentPath = ""
			}
			currentField = ""
			continue
		}
		if currentPath != "" {
			row := rows[currentPath]
			switch {
			case strings.HasPrefix(trimmed, "- **Purpose:**"):
				currentField = "purpose"
				row.purpose = strings.TrimSpace(strings.TrimPrefix(trimmed, "- **Purpose:**"))
			case strings.HasPrefix(trimmed, "- **Target group:**"):
				currentField = "target"
				row.target = strings.TrimSpace(strings.TrimPrefix(trimmed, "- **Target group:**"))
			case strings.HasPrefix(trimmed, "- **Expected behavior:**"):
				currentField = "expected"
				row.expected = strings.TrimSpace(
					strings.TrimPrefix(trimmed, "- **Expected behavior:**"),
				)
			case strings.HasPrefix(line, "    ") && !strings.HasPrefix(trimmed, "-"):
				switch currentField {
				case "purpose":
					row.purpose += " " + trimmed
				case "target":
					row.target += " " + trimmed
				case "expected":
					row.expected += " " + trimmed
				}
			}
			rows[currentPath] = row
		}
		if !strings.HasPrefix(trimmed, "|") || strings.Contains(trimmed, "---") {
			continue
		}
		cols := splitMarkdownRow(trimmed)
		if len(cols) != 4 || strings.EqualFold(cols[0], "Example") {
			continue
		}
		path := strings.Trim(cols[0], "` ")
		if !strings.HasPrefix(path, "examples/") {
			continue
		}
		rows[path] = examplesIndexRow{
			purpose:  strings.TrimSpace(cols[1]),
			target:   strings.TrimSpace(cols[2]),
			expected: strings.TrimSpace(cols[3]),
		}
	}
	return rows
}

func splitMarkdownRow(line string) []string {
	line = strings.Trim(line, "|")
	parts := strings.Split(line, "|")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, strings.TrimSpace(part))
	}
	return out
}

func cheatsheetShellCommandsInSection(
	t *testing.T,
	path string,
	heading string,
) []string {
	t.Helper()
	return markdownShellCommandsInSection(t, path, heading)
}

func markdownShellCommandsInSection(
	t *testing.T,
	path string,
	heading string,
) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read markdown docs: %v", err)
	}
	var commands []string
	inSection := false
	inShellFence := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			if inSection && trimmed != heading {
				break
			}
			inSection = trimmed == heading
			inShellFence = false
			continue
		}
		if !inSection {
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			if inShellFence {
				inShellFence = false
				continue
			}
			inShellFence = trimmed == "```sh" || trimmed == "```bash" ||
				trimmed == "```shell"
			continue
		}
		if inShellFence && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			commands = append(commands, trimmed)
		}
	}
	if len(commands) == 0 {
		t.Fatalf("no shell commands found in markdown section %q", heading)
	}
	return commands
}

func cheatsheetEcoPackUnpackSnippet(t *testing.T, commands []string) []string {
	t.Helper()
	packIndex := -1
	validateIndex := -1
	for i, command := range commands {
		if packIndex < 0 && strings.Contains(command, "eco pack ") {
			packIndex = i
		}
		if packIndex >= 0 && strings.Contains(command, "validate-eco-unpack") {
			validateIndex = i
			break
		}
	}
	if packIndex < 0 {
		t.Fatal("cheatsheet missing eco pack docs example")
	}
	if validateIndex < 0 {
		t.Fatal(
			"cheatsheet eco pack/unpack docs example missing validate-eco-unpack command",
		)
	}
	start := packIndex
	if start > 0 && strings.HasPrefix(commands[start-1], "tmp_dir=") {
		start--
	}
	return commands[start : validateIndex+1]
}

func cheatsheetDocsExampleScript(commands []string) string {
	var script strings.Builder
	script.WriteString("set -euo pipefail\n")
	for _, command := range commands {
		if strings.HasPrefix(command, "./tetra ") {
			command = "go run ./cli/cmd/tetra " + strings.TrimPrefix(
				command,
				"./tetra ",
			)
		}
		script.WriteString(command)
		script.WriteByte('\n')
	}
	return script.String()
}
