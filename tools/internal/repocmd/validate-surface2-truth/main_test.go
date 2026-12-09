package command

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surface2truth"
)

func TestRunAuditWritesMarkerFreeNonPromotableCandidate(t *testing.T) {
	root := currentRepositoryRoot(t)
	outPath := filepath.Join(t.TempDir(), "truth-reset.json")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run(
		[]string{"--root", root, "--out", outPath},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("run audit code = %d, stderr = %s", code, stderr.String())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile report: %v", err)
	}
	var report surface2truth.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("Unmarshal report: %v", err)
	}
	if err := surface2truth.Validate(report); err != nil {
		t.Fatalf("Validate report: %v", err)
	}
	if report.Status != surface2truth.StatusPromotionCandidate || report.PromotionEligible ||
		len(report.Blockers) != 0 || len(report.TrustedSurface2Producers) != 1 || report.CandidateProducer != "" {
		t.Fatalf("marker-free report must remain non-promotable without an explicitly selected approved bundle: %#v", report)
	}
}

func TestRunAuditPrintsJSONWithoutOut(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run(
		[]string{"--root", currentRepositoryRoot(t)},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("run audit code = %d, stderr = %s", code, stderr.String())
	}
	var report surface2truth.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("stdout is not report JSON: %v\n%s", err, stdout.String())
	}
}

func TestRunAuditOutputIsByteDeterministic(t *testing.T) {
	root := currentRepositoryRoot(t)
	var first bytes.Buffer
	var second bytes.Buffer
	var firstErr bytes.Buffer
	var secondErr bytes.Buffer
	if code := run([]string{"--root", root}, &first, &firstErr); code != 0 {
		t.Fatalf("first audit code = %d, stderr = %s", code, firstErr.String())
	}
	if code := run([]string{"--root", root}, &second, &secondErr); code != 0 {
		t.Fatalf("second audit code = %d, stderr = %s", code, secondErr.String())
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatalf(
			"audit output is not byte deterministic:\nfirst=%s\nsecond=%s",
			first.Bytes(),
			second.Bytes(),
		)
	}
}

func TestRunAuditRejectsApprovedBundleBeforeOutputOnDirtyWorktree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "fixture")
	for _, args := range [][]string{
		{"clone", "-q", "--shared", "--no-checkout", "--no-tags", "--single-branch",
			"--", currentRepositoryRoot(t), root},
		{"-C", root, "sparse-checkout", "set",
			"packages/tetra-surface/lib/core/morph", "scripts/release/surface",
			"tools/internal/repocmd/surface-perf-smoke", "tools/cmd/surface-runtime-smoke",
			"tools/internal/surfacerender", "tools/validators/surfaceinspector"},
		{"-C", root, "checkout", "-q", "--detach", "HEAD"},
	} {
		args = append([]string{"-c", "core.hooksPath=" + os.DevNull}, args...)
		if output, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "dirty.txt"), []byte("untracked\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run([]string{
		"--root", root,
		"--approved-bundle", "reports/surface2/approved",
	}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "rejects a dirty worktree") || stdout.Len() != 0 {
		t.Fatalf("selected dirty audit code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunRequirePromotableFailsCurrentRepository(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run(
		[]string{"--root", currentRepositoryRoot(t), "--require-promotable"},
		&stdout,
		&stderr,
	)
	if code == 0 {
		t.Fatal("--require-promotable accepted current repository")
	}
	if stderr.Len() == 0 {
		t.Fatal("--require-promotable failed without a fail-closed diagnostic")
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want no report before failed gate", stdout.String())
	}
}

func TestRunRequirePromotableFailsBeforeWritingOutput(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "truth-reset.json")
	sentinel := []byte("keep-this-report-byte-identical\n")
	if err := os.WriteFile(outPath, sentinel, 0o644); err != nil {
		t.Fatalf("write sentinel report: %v", err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run(
		[]string{
			"--root",
			currentRepositoryRoot(t),
			"--out",
			outPath,
			"--require-promotable",
		},
		&stdout,
		&stderr,
	)
	if code == 0 {
		t.Fatal("--require-promotable accepted current repository")
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want no bytes before failed gate", stdout.String())
	}
	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read sentinel report after failed gate: %v", err)
	}
	if !bytes.Equal(got, sentinel) {
		t.Fatalf("failed gate changed output: got %q, want %q", got, sentinel)
	}
}

func currentRepositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve current repository root: %v", err)
	}
	return root
}
