package gitcapture

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCaptureBundleImportAndDeterministicBaselineWithoutSourceWrites(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	gitPath, err = filepath.Abs(gitPath)
	if err != nil {
		t.Fatal(err)
	}
	source := initializeRepository(t, gitPath)
	before, err := SnapshotTree(source)
	if err != nil {
		t.Fatal(err)
	}
	owned := t.TempDir()
	bundle := filepath.Join(owned, "source.bundle")
	bare := filepath.Join(owned, "integration.git")
	capture := Capture{GitPath: gitPath, SourceRoot: source, SchedulerRoot: owned}
	result, err := capture.BundleAndImport(context.Background(), "HEAD", bundle, bare)
	if err != nil {
		t.Fatal(err)
	}
	after, err := SnapshotTree(source)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("source drifted: before=%x after=%x", before, after)
	}
	if result.CapturedHead == "" || result.BundleSHA256 == "" {
		t.Fatalf("incomplete result: %+v", result)
	}
	overlay := []OverlayEntry{{Path: "tracked.txt", Mode: "100644", Bytes: []byte("overlay\n")}, {Path: "new.txt", Mode: "100644", Bytes: []byte("new\n")}}
	first, err := capture.CreateBaselineCommit(context.Background(), bare, result.CapturedHead, "plan-authority", overlay)
	if err != nil {
		t.Fatal(err)
	}
	second, err := capture.CreateBaselineCommit(context.Background(), bare, result.CapturedHead, "plan-authority", overlay)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("baseline commit is nondeterministic: %s != %s", first, second)
	}
	command := exec.Command(gitPath, "--git-dir", bare, "show", first+":new.txt")
	command.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
	if output, err := command.CombinedOutput(); err != nil || string(output) != "new\n" {
		t.Fatalf("baseline overlay replay = (%q, %v)", output, err)
	}
}

func TestCaptureRejectsSchedulerRootInsideSource(t *testing.T) {
	t.Parallel()
	capture := Capture{GitPath: "/usr/bin/git", SourceRoot: "/repo", SchedulerRoot: "/repo/.scheduler"}
	if err := capture.Validate(); ErrorCode(err) != "SOURCE_ROOT_WRITE" {
		t.Fatalf("nested scheduler error = %v", err)
	}
}

func initializeRepository(t *testing.T, gitPath string) string {
	t.Helper()
	root := t.TempDir()
	commands := [][]string{
		{"init", "-q", root},
		{"-C", root, "config", "user.name", "Fixture"},
		{"-C", root, "config", "user.email", "fixture@example.invalid"},
	}
	for _, argv := range commands {
		if output, err := exec.Command(gitPath, argv...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", argv, err, output)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("tracked\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Fixture setup must not leave maintenance writing .git after the
	// first source snapshot. Keep the capture itself under test unchanged.
	commands = [][]string{
		{"-C", root, "add", "tracked.txt"},
		{"-C", root, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-qm", "fixture"},
	}
	for _, argv := range commands {
		if output, err := exec.Command(gitPath, argv...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", argv, err, output)
		}
	}
	return root
}
