package slot

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitTreeDigestMatchesGit(t *testing.T) {
	blob := objectDigest(sha1.New, "blob", []byte("hello\n"))
	tree := &treeNode{dirs: map[string]*treeNode{}, entries: []treeEntry{
		{name: "hello.txt", mode: "100644", digest: blob},
	}}
	body := append([]byte("100644 hello.txt\x00"), blob...)
	cmd := exec.Command("git", "hash-object", "-t", "tree", "--stdin")
	cmd.Stdin = bytes.NewReader(body)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	got, want := hex.EncodeToString(tree.digest(sha1.New)), strings.TrimSpace(string(out))
	if got != want {
		t.Fatalf("tree digest = %s, git reports %s", got, want)
	}
}

func TestLiveTreeRejectsChangeBetweenInventories(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change bool
	}{
		{"unchanged", false},
		{"changed", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			if err := os.Mkdir(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			script := "#!/bin/sh\nif [ \"$1\" = rev-parse ]; then echo sha1; exit; fi\n" +
				"if [ \"$CHANGE_TREE\" = 1 ] && [ -e .listed ]; then echo changed > hello.txt; fi\n" +
				": > .listed\nprintf 'hello.txt\\0'\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			if tc.change {
				t.Setenv("CHANGE_TREE", "1")
			}
			_, err := LiveTree(context.Background(), root)
			if (err != nil) != tc.change {
				t.Fatalf("changed=%t err=%v", tc.change, err)
			}
		})
	}
}
