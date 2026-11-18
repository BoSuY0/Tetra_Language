package full

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type gitReadExecutor struct{}

func (gitReadExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	job.CPUBudgetSeconds = 0
	return (verifyexec.Direct{}).Run(ctx, job)
}

func TestAnchorCommitAgeWithRealGitHistory(t *testing.T) {
	root := t.TempDir()
	objects := filepath.Join(root, ".git", "objects")
	if err := os.MkdirAll(filepath.Join(root, ".git", "refs", "heads"), 0o700); err != nil {
		t.Fatal(err)
	}
	object := func(kind, body string) string {
		t.Helper()
		data := []byte(fmt.Sprintf("%s %d\x00%s", kind, len(body), body))
		sum := sha1.Sum(data)
		id := hex.EncodeToString(sum[:])
		var compressed bytes.Buffer
		z := zlib.NewWriter(&compressed)
		if _, err := z.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(objects, id[:2])
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id[2:]), compressed.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return id
	}
	tree := object("tree", "")
	commit := func(parent string) string {
		body := "tree " + tree + "\n"
		if parent != "" {
			body += "parent " + parent + "\n"
		}
		body += "author A <a@example.invalid> 1 +0000\n" +
			"committer A <a@example.invalid> 1 +0000\n\nfixture\n"
		return object("commit", body)
	}
	old := commit("")
	middle := commit(old)
	newest := commit(middle)
	for path, value := range map[string]string{
		".git/HEAD":            "ref: refs/heads/main\n",
		".git/refs/heads/main": newest + "\n",
		".git/config":          "[core]\nrepositoryformatversion = 0\nbare = false\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	age, err := anchorCommitAge(context.Background(), gitReadExecutor{}, "fixture", root, env,
		old, newest)
	if err != nil || age != "2" {
		t.Fatalf("Git commit age=%q err=%v", age, err)
	}
	age, err = anchorCommitAge(context.Background(), gitReadExecutor{}, "fixture", root, env,
		newest, old)
	if err != nil || age != "unknown" {
		t.Fatalf("non-ancestor age=%q err=%v", age, err)
	}
}
