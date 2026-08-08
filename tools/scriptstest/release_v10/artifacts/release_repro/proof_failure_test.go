package release_repro

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReleaseV10ReproProofFailsForNonDeterministicBuildOutput(t *testing.T) {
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
    counter="${REPRO_COUNTER_FILE:-counter.txt}"
    n=0
    if [[ -f "$counter" ]]; then
      n="$(cat "$counter")"
    fi
    n=$((n + 1))
    printf '%s' "$n" >"$counter"
    printf 'artifact:%s:%s\n' "$target" "$n" >"$out"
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

	report := filepath.Join(root, "repro.json")
	counterPath := filepath.Join(root, "counter.txt")
	cmd := exec.Command("bash", "scripts/release/v1_0/reproducible-build.sh", "--report", report)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "REPRO_COUNTER_FILE="+counterPath)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected reproducibility proof to fail for non-deterministic build\n%s", out)
	}

	raw, readErr := os.ReadFile(report)
	if readErr != nil {
		t.Fatalf("read report: %v", readErr)
	}
	var proof struct {
		Status          string `json:"status"`
		MismatchedCount int    `json:"mismatched_count"`
	}
	if unmarshalErr := json.Unmarshal(raw, &proof); unmarshalErr != nil {
		t.Fatalf("unmarshal report: %v\n%s", unmarshalErr, string(raw))
	}
	if proof.Status != "fail" || proof.MismatchedCount == 0 {
		t.Fatalf("unexpected failure report: %+v\n%s", proof, string(raw))
	}
}

func TestReleaseV10ReproProofFailsForNonDeterministicSidecar(t *testing.T) {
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
    if [[ "$target" == "wasm32-web" ]]; then
      counter="${REPRO_COUNTER_FILE:-counter.txt}"
      n=0
      if [[ -f "$counter" ]]; then
        n="$(cat "$counter")"
      fi
      n=$((n + 1))
      printf '%s' "$n" >"$counter"
      base="${out%.wasm}"
      printf 'loader:%s:%s\n' "$target" "$n" >"$base.mjs"
    fi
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

	report := filepath.Join(root, "repro.json")
	counterPath := filepath.Join(root, "counter.txt")
	cmd := exec.Command("bash", "scripts/release/v1_0/reproducible-build.sh", "--report", report)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "REPRO_COUNTER_FILE="+counterPath)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected reproducibility proof to fail for non-deterministic sidecar\n%s", out)
	}

	raw, readErr := os.ReadFile(report)
	if readErr != nil {
		t.Fatalf("read report: %v", readErr)
	}
	var proof struct {
		Status          string `json:"status"`
		MismatchedCount int    `json:"mismatched_count"`
		Artifacts       []struct {
			Target    string `json:"target"`
			Extension string `json:"extension"`
			Sidecar   bool   `json:"sidecar"`
			Match     bool   `json:"match"`
		} `json:"artifacts"`
	}
	if unmarshalErr := json.Unmarshal(raw, &proof); unmarshalErr != nil {
		t.Fatalf("unmarshal report: %v\n%s", unmarshalErr, string(raw))
	}
	if proof.Status != "fail" || proof.MismatchedCount == 0 {
		t.Fatalf("unexpected failure report: %+v\n%s", proof, string(raw))
	}
	for _, artifact := range proof.Artifacts {
		if artifact.Target == "wasm32-web" && artifact.Extension == ".mjs" && artifact.Sidecar &&
			!artifact.Match {
			return
		}
	}
	t.Fatalf("missing mismatched wasm32-web .mjs sidecar in report:\n%s", string(raw))
}

func TestReleaseV10ReproProofFailsWhenExpectedUISidecarsAreMissing(t *testing.T) {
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

	report := filepath.Join(root, "repro.json")
	cmd := exec.Command("bash", "scripts/release/v1_0/reproducible-build.sh", "--report", report)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf(
			"expected reproducibility proof to fail when expected UI sidecars are missing\n%s",
			out,
		)
	}

	raw, readErr := os.ReadFile(report)
	if readErr != nil {
		t.Fatalf("read report: %v", readErr)
	}
	var proof struct {
		Status string `json:"status"`
	}
	if unmarshalErr := json.Unmarshal(raw, &proof); unmarshalErr != nil {
		t.Fatalf("unmarshal report: %v\n%s", unmarshalErr, string(raw))
	}
	if proof.Status == "pass" {
		t.Fatalf("repro proof passed despite missing expected UI sidecars:\n%s", string(raw))
	}
}
