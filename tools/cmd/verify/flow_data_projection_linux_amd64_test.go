package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	verifyfull "tetra_language/tools/internal/verify/full"
)

func TestFlowDataMaterializesExactGitBlobs(t *testing.T) {
	repo, scratch := t.TempDir(), t.TempDir()
	if err := os.Chmod(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
		cmd.Dir, cmd.Stdin = repo, strings.NewReader(input)
		cmd.Env = []string{"LANG=C", "TZ=UTC", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0"}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("ordinary fixture Git metadata operation failed: %v", err)
		}
		return strings.TrimSuffix(string(out), "\n")
	}
	git("", "init", "-q", "--bare", "--template=", "--object-format=sha1")
	fixture := []struct{ name, file, mode, text string }{
		{"__rt", "rt.t4", "100644", ""},
		{"compiler/selfhostrt", "host.tetra", "100644", "host fixture\n"},
		{"examples", "example.T4", "100755", "example fixture\n"},
		{"lib", "lib.t4", "100644", "library fixture\n"},
	}
	var entries []verifyfull.TreeEntry
	var top strings.Builder
	var total int64
	for _, item := range fixture {
		oid := git(item.text, "hash-object", "-w", "--stdin")
		directory := git(item.mode+" blob "+oid+"\t"+item.file+"\n", "mktree")
		name := item.name
		if name == "compiler/selfhostrt" {
			directory = git("040000 tree "+directory+"\tselfhostrt\n", "mktree")
			name = "compiler"
		}
		fmt.Fprintf(&top, "040000 tree %s\t%s\n", directory, name)
		entries = append(entries, verifyfull.TreeEntry{
			Path: []byte(item.name + "/" + item.file), Mode: item.mode, OID: oid,
		})
		total += int64(len(item.text))
	}
	tree := git(top.String(), "mktree")
	stamp := "fixture <fixture@example.test> 1700000000 +0000\n"
	commit := git("tree "+tree+"\nauthor "+stamp+"committer "+stamp+"\nFlow data fixture\n",
		"hash-object", "-w", "-t", "commit", "--stdin")
	raw, err := json.Marshal(flowDataManifest{
		Schema: flowDataManifestSchema, Candidate: commit, Tree: tree, Entries: entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	pin := fmt.Sprintf("%x", sha256.Sum256(raw))
	parent, err := os.OpenRoot(scratch)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	got, err := materializeFlowData(t.Context(), repo, parent, commit, tree, pin, raw)
	if want := (flowDataProjection{Candidate: commit, Tree: tree, ManifestSHA256: pin,
		Files: len(fixture), Bytes: total}); err != nil || got != want {
		t.Fatalf("data-only completion: got %+v, want %+v, error %v", got, want, err)
	}
	projection, err := parent.OpenRoot(flowDataProjectionDir)
	if err != nil {
		t.Fatal(err)
	}
	defer projection.Close()
	var names []string
	err = fs.WalkDir(projection.FS(), ".", func(name string, _ fs.DirEntry, err error) error {
		names = append(names, name)
		return err
	})
	want := []string{".", "__rt", "__rt/rt.t4", "compiler", "compiler/selfhostrt",
		"compiler/selfhostrt/host.tetra",
		"examples", "examples/example.T4", "lib", "lib/lib.t4"}
	if err != nil || !slices.Equal(names, want) {
		t.Fatalf("unexpected projection inventory: %v, %v", names, err)
	}
	for _, item := range fixture {
		name := item.name + "/" + item.file
		info, statErr := projection.Lstat(name)
		got, readErr := projection.ReadFile(name)
		if statErr != nil || readErr != nil || info.Mode() != 0o400 || !bytes.Equal(got, []byte(
			item.text)) {
			t.Fatalf("fixture projection did not retain exact data-only bytes and mode for %s", name)
		}
	}
}
