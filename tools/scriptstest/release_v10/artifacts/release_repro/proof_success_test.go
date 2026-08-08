package release_repro

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseV10ReproProofDoesNotChurnWallClockTimestamp(t *testing.T) {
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
    printf 'artifact:%s\n' "$target" >"$out"
    case "$target" in
      wasm32-wasi)
        base="${out%.wasm}"
        printf 'ui:%s\n' "$target" >"$base.ui.json"
        ;;
      wasm32-web)
        base="${out%.wasm}"
        printf 'loader:%s:%s\n' "$target" "$(basename "$out")" >"$base.mjs"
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

	first := filepath.Join(root, "first.json")
	second := filepath.Join(root, "second.json")
	for _, report := range []string{first, second} {
		cmd := exec.Command(
			"bash",
			"scripts/release/v1_0/reproducible-build.sh",
			"--report",
			report,
		)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("repro proof failed: %v\n%s", err, out)
		}
	}
	firstRaw, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(firstRaw), "generated_at") {
		t.Fatalf("proof should not include wall-clock generated_at:\n%s", string(firstRaw))
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatalf(
			"proof should be byte-stable across identical runs\nfirst:\n%s\nsecond:\n%s",
			string(firstRaw),
			string(secondRaw),
		)
	}

	var proof struct {
		CompilerVersion string   `json:"compiler_version"`
		Source          string   `json:"source"`
		SourceSHA256    string   `json:"source_sha256"`
		TargetCount     int      `json:"target_count"`
		MatchedCount    int      `json:"matched_count"`
		MismatchedCount int      `json:"mismatched_count"`
		Targets         []string `json:"targets"`
		NativeTargets   []struct {
			Target string `json:"target"`
			Match  bool   `json:"match"`
		} `json:"native_targets"`
		Artifacts []struct {
			Target    string `json:"target"`
			Extension string `json:"extension"`
			Match     bool   `json:"match"`
		} `json:"artifacts"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(firstRaw, &proof); err != nil {
		t.Fatalf("unmarshal proof: %v", err)
	}
	if proof.Status != "pass" {
		t.Fatalf("proof status = %q", proof.Status)
	}
	if proof.CompilerVersion != "v0.2.0" {
		t.Fatalf("compiler_version = %q", proof.CompilerVersion)
	}
	if proof.Source != "examples/ui/ui_web_smoke.tetra" {
		t.Fatalf("source = %q", proof.Source)
	}
	if !strings.HasPrefix(proof.SourceSHA256, "sha256:") {
		t.Fatalf("source_sha256 missing sha256 prefix: %q", proof.SourceSHA256)
	}
	if proof.TargetCount != 5 || proof.MatchedCount != 10 || proof.MismatchedCount != 0 {
		t.Fatalf("unexpected match counts: %+v", proof)
	}
	if len(proof.NativeTargets) != 3 {
		t.Fatalf(
			"native_targets = %#v, want linux/macos/windows target-aware entries",
			proof.NativeTargets,
		)
	}
	seenNative := map[string]bool{}
	for _, artifact := range proof.NativeTargets {
		if !artifact.Match {
			t.Fatalf("native target %s did not match", artifact.Target)
		}
		seenNative[artifact.Target] = true
	}
	for _, target := range []string{"linux-x64", "macos-x64", "windows-x64"} {
		if !seenNative[target] {
			t.Fatalf(
				"repro proof missing native target %s in native_targets: %#v",
				target,
				proof.NativeTargets,
			)
		}
	}
	seen := map[string]bool{}
	seenExtensions := map[string]bool{}
	for _, artifact := range proof.Artifacts {
		if !artifact.Match {
			t.Fatalf("artifact %s did not match", artifact.Target)
		}
		seen[artifact.Target] = true
		seenExtensions[artifact.Target+" "+artifact.Extension] = true
	}
	for _, target := range []string{
		"linux-x64",
		"macos-x64",
		"windows-x64",
		"wasm32-wasi",
		"wasm32-web",
	} {
		if !seen[target] {
			t.Fatalf("repro proof missing target %s in artifacts: %#v", target, proof.Artifacts)
		}
	}
	for _, want := range []string{
		"wasm32-wasi .wasm",
		"wasm32-wasi .ui.json",
		"wasm32-web .wasm",
		"wasm32-web .mjs",
		"wasm32-web .ui.json",
		"wasm32-web .ui.web.mjs",
		"wasm32-web .ui.html",
	} {
		if !seenExtensions[want] {
			t.Fatalf(
				"repro proof missing sidecar coverage %s in artifacts: %#v",
				want,
				proof.Artifacts,
			)
		}
	}
}
