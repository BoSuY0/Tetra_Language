package release_repro

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func copyFile(src, dst string, mode os.FileMode) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
}

func assertLegacyFileRemoved(t *testing.T, rel, mustUse string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(repoRoot(t), filepath.FromSlash(rel))); err == nil {
		t.Fatalf("%s must be removed; use %s", rel, mustUse)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", rel, err)
	}
}

func assertNoLegacyMention(t *testing.T, text, legacy, where string) {
	t.Helper()
	if strings.Contains(text, legacy) {
		t.Fatalf("%s must not advertise removed root-level wrapper %s", where, legacy)
	}
}

func assertOutputAvoidsRawPathUtilityErrors(t *testing.T, out []byte) {
	t.Helper()
	for _, forbidden := range []string{
		"unbound variable",
		"mkdir:",
		"dirname:",
		"find:",
		"cp:",
		"cat:",
		"sed:",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf(
				"output should use controlled path hygiene errors, not raw shell utility failures:\n%s",
				out,
			)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", ".."))
}

func copyReleaseV10ReproScripts(t *testing.T, root string) {
	t.Helper()
	for _, dir := range []string{
		"scripts",
		"scripts/release/v1_0",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "release", "v1_0", "reproducible-build.sh"),
		filepath.Join(root, "scripts", "release", "v1_0", "reproducible-build.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
}

func releaseV10ReproOutputPathFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyReleaseV10ReproScripts(t, root)
	if err := os.MkdirAll(filepath.Join(root, "examples", "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "ui", "ui_web_smoke.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	tetra := `#!/usr/bin/env bash
set -euo pipefail
cmd="${1:-}"
shift || true
case "$cmd" in
  version)
    echo "v0.2.0"
    ;;
  build)
    target=""
    out=""
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --target)
          target="$2"
          shift 2
          ;;
        -o)
          out="$2"
          shift 2
          ;;
        *)
          shift
          ;;
      esac
    done
    printf '%s\n' "$target" >>tetra-build.log
    printf 'artifact:%s\n' "$target" >"$out"
    case "$target" in
      wasm32-wasi)
        base="${out%.wasm}"
        printf 'ui:%s\n' "$target" >"$base.ui.json"
        ;;
      wasm32-web)
        base="${out%.wasm}"
        printf 'loader:%s\n' "$target" >"$base.mjs"
        printf 'ui:%s\n' "$target" >"$base.ui.json"
        printf 'ui-module:%s\n' "$target" >"$base.ui.web.mjs"
        printf 'ui-html:%s\n' "$target" >"$base.ui.html"
        ;;
    esac
    ;;
  *)
    echo "unexpected tetra command: $cmd $*" >&2
    exit 2
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "tetra"), []byte(tetra), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func runReleaseV10Repro(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(
		"bash",
		append([]string{"scripts/release/v1_0/reproducible-build.sh"}, args...)...)
	cmd.Dir = root
	return cmd.CombinedOutput()
}
