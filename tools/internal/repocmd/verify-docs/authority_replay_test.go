package command

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type replayManifestRow struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

type replayManifest struct {
	Schema            string              `json:"schema"`
	AuditParent       string              `json:"audit_parent"`
	ContentRootSHA256 string              `json:"content_root_sha256"`
	Files             []replayManifestRow `json:"files"`
}

func TestAuthorityReplayAcceptsCleanDetachedAuditParent(t *testing.T) {
	source, destination, head := newReplayRepository(t)
	runReplayGit(t, "-C", source, "worktree", "add", "--quiet", "--detach",
		destination, head)
	manifest := replayFixtureManifest(t, source, head, []string{"payload.txt"})
	output, err := runAuthorityReplay(t, source, destination, manifest)
	if err != nil {
		t.Fatalf("authority replay failed: %v\n%s", err, output)
	}
	if !strings.Contains(output, `"schema":"tetra.v1.authority-replay-result.v1"`) {
		t.Fatalf("unexpected replay output: %s", output)
	}
}

func TestAuthorityReplayRejectsUnsafeTransactionBoundaries(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup func(*testing.T, string, string, string) replayManifest
	}{
		{
			name: "attached destination",
			setup: func(t *testing.T, source, destination, head string) replayManifest {
				runReplayGit(t, "clone", "--quiet", source, destination)
				return replayFixtureManifest(t, source, head, []string{"payload.txt"})
			},
		},
		{
			name: "wrong audit parent",
			setup: func(t *testing.T, source, destination, head string) replayManifest {
				runReplayGit(t, "-C", source, "worktree", "add", "--quiet", "--detach",
					destination, head)
				manifest := replayFixtureManifest(t, source, head, []string{"payload.txt"})
				manifest.AuditParent = strings.Repeat("0", 40)
				return manifest
			},
		},
		{
			name: "overlapping paths",
			setup: func(t *testing.T, source, destination, head string) replayManifest {
				runReplayGit(t, "-C", source, "worktree", "add", "--quiet", "--detach",
					destination, head)
				manifest := replayFixtureManifest(t, source, head, []string{"payload.txt"})
				manifest.Files = append(manifest.Files, replayManifestRow{
					Path: "payload.txt/child", SHA256: strings.Repeat("1", 64), Bytes: 1,
				})
				manifest.ContentRootSHA256 = replayContentRoot(manifest.Files)
				return manifest
			},
		},
		{
			name: "destination symlink",
			setup: func(t *testing.T, source, destination, head string) replayManifest {
				runReplayGit(t, "-C", source, "worktree", "add", "--quiet", "--detach",
					destination, head)
				if err := os.Remove(filepath.Join(destination, "payload.txt")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("missing", filepath.Join(destination, "payload.txt")); err != nil {
					t.Fatal(err)
				}
				return replayFixtureManifest(t, source, head, []string{"payload.txt"})
			},
		},
		{
			name: "interrupted stale temporary",
			setup: func(t *testing.T, source, destination, head string) replayManifest {
				runReplayGit(t, "-C", source, "worktree", "add", "--quiet", "--detach",
					destination, head)
				stale := filepath.Join(destination, "payload.txt.authority-replay.tmp")
				if err := os.WriteFile(stale, []byte("stale"), 0o600); err != nil {
					t.Fatal(err)
				}
				return replayFixtureManifest(t, source, head, []string{"payload.txt"})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, destination, head := newReplayRepository(t)
			manifest := test.setup(t, source, destination, head)
			if output, err := runAuthorityReplay(t, source, destination, manifest); err == nil {
				t.Fatalf("unsafe replay unexpectedly succeeded: %s", output)
			}
		})
	}
}

func newReplayRepository(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "source")
	destination := filepath.Join(root, "destination")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	runReplayGit(t, "-C", source, "init", "--quiet")
	runReplayGit(t, "-C", source, "config", "user.email", "replay@example.invalid")
	runReplayGit(t, "-C", source, "config", "user.name", "Replay Test")
	payloadPath := filepath.Join(source, "payload.txt")
	if err := os.WriteFile(payloadPath, []byte("payload\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReplayGit(t, "-C", source, "add", "payload.txt")
	runReplayGit(t, "-C", source, "commit", "--quiet", "-m", "fixture")
	head := strings.TrimSpace(runReplayGit(t, "-C", source, "rev-parse", "HEAD"))
	return source, destination, head
}

func replayFixtureManifest(
	t *testing.T,
	source string,
	head string,
	paths []string,
) replayManifest {
	t.Helper()
	rows := make([]replayManifestRow, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		rows = append(rows, replayManifestRow{
			Path: path, SHA256: hex.EncodeToString(digest[:]), Bytes: len(data),
		})
	}
	return replayManifest{
		Schema: "tetra.v1.authority-manifest.v1", AuditParent: head,
		ContentRootSHA256: replayContentRoot(rows), Files: rows,
	}
}

func replayContentRoot(rows []replayManifestRow) string {
	ordered := append([]replayManifestRow(nil), rows...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })
	hash := sha256.New()
	for _, row := range ordered {
		fmt.Fprintf(hash, "%s\x00%s\x00%d\n", row.Path, row.SHA256, row.Bytes)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func runAuthorityReplay(
	t *testing.T,
	source string,
	destination string,
	manifest replayManifest,
) (string, error) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(t.TempDir(), "manifest.json")
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		"python3", filepath.Join(root, "tools/internal/repocmd/verify-docs/testdata",
			"replay-v1-authority.py"),
		"--manifest", manifestPath, "--source", source, "--destination", destination,
	)
	output, err := command.CombinedOutput()
	return string(output), err
}

func runReplayGit(t *testing.T, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return string(output)
}
