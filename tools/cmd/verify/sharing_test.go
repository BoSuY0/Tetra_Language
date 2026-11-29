package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/filehash"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
)

func TestPathToolsDigestBindsExecutableContentAndSearchOrder(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, dir := range []string{a, b} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(dir, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "tool"), []byte(value), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(a, "first")
	write(b, "second")
	digest := func(path string) string {
		t.Helper()
		value, err := pathToolsDigest(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	path := a + string(os.PathListSeparator) + b
	first := digest(path)
	write(b, "ignored")
	if digest(path) != first {
		t.Fatal("shadowed tool changed the identity")
	}
	write(a, "changed")
	if digest(path) == first || digest(b+string(os.PathListSeparator)+a) == digest(path) {
		t.Fatal("tool bytes or search order did not change the identity")
	}
	if _, err := pathToolsDigest(context.Background(), "."); err == nil {
		t.Fatal("relative PATH accepted")
	}
}

func TestPathToolsUnreadableExecutableUsesMetadataAndReportsPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tool")
	if err := os.WriteFile(path, []byte("first"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o111); err != nil {
		t.Fatal(err)
	}
	if syscall.Access(path, 4) == nil {
		t.Skip("current user can read executable-only files")
	}
	first, names, err := pathToolsDigestWithCache(context.Background(), dir, nil)
	if err != nil || len(names) != 1 || names[0] != path {
		t.Fatalf("metadata-only tools=%v err=%v", names, err)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o111); err != nil {
		t.Fatal(err)
	}
	second, names, err := pathToolsDigestWithCache(context.Background(), dir, nil)
	if err != nil || len(names) != 1 || second == first {
		t.Fatalf("changed metadata was not bound: names=%v err=%v", names, err)
	}
}

func TestPathToolsFileHashCacheReusesMatchingIdentity(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(bin, "tool")
	if err := os.WriteFile(path, []byte("first"), 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "hashes.json")
	cache, err := filehash.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := pathToolsDigestWithCache(context.Background(), bin, cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Flush(); err != nil {
		t.Fatal(err)
	}
	cache, err = filehash.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := pathToolsDigestWithCache(context.Background(), bin, cache)
	if err != nil || second != first {
		t.Fatalf("cached path digest changed: %v", err)
	}
	if _, hit, err := cache.Digest(context.Background(), path); err != nil || !hit {
		t.Fatalf("file digest was not cached: hit=%t err=%v", hit, err)
	}
}

func TestJoinedReceiptChecksOwnerEvidence(t *testing.T) {
	root := t.TempDir()
	ownerID := "20261108T123456-1234567890abcdef"
	ownerDir, err := runDir(root, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(ownerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(ownerDir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ledger.Event{Time: time.Now(), Kind: "end", Status: "passed"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	test := selector.Test{Package: "./p", Name: "TestOne"}
	inventory := []byte("{\"path\":\".cache/output\"}\n")
	sum := sha256.Sum256(inventory)
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: ownerID, Status: "passed",
		Image: "image", Sealed: true, EnvironmentDigest: "environment",
		ScratchInventory: "scratch-files.jsonl", ScratchInventoryDigest: "sha256:" +
			hex.EncodeToString(sum[:]), Results: []ledger.Result{{ID: test.ID(), Status: "passed"}}}
	if err := os.WriteFile(filepath.Join(ownerDir, "results.jsonl"), []byte(
		`{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ownerDir, "scratch-files.jsonl"),
		inventory, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ledger.WriteReceipt(ownerDir, r); err != nil {
		t.Fatal(err)
	}
	view := admission.ShareView{Run: ownerID, Image: "image", Status: "passed"}
	for _, tc := range []struct {
		name, image string
		envs        map[string]bool
		tests       []selector.Test
		wantError   bool
	}{
		{"matched", "image", map[string]bool{"environment": true}, []selector.Test{test}, false},
		{"different image", "other", map[string]bool{"environment": true}, []selector.Test{test}, true},
		{"different environment", "image", map[string]bool{"other": true}, []selector.Test{test}, true},
		{"different test", "image", map[string]bool{"environment": true},
			[]selector.Test{{Package: "./p", Name: "TestOther"}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			v := view
			v.Image = tc.image
			got, err := readJoinedReceipt(root, v, tc.tests, tc.envs, dir)
			if (err != nil) != tc.wantError {
				t.Fatalf("receipt=%+v error=%v", got, err)
			}
			if !tc.wantError {
				raw, err := os.ReadFile(filepath.Join(dir, "results.jsonl"))
				if err != nil || !strings.Contains(string(raw), `"Test":"TestOne"`) {
					t.Fatalf("result stream=%s error=%v", raw, err)
				}
				raw, err = os.ReadFile(filepath.Join(dir, "scratch-files.jsonl"))
				if err != nil || !strings.Contains(string(raw), `.cache/output`) {
					t.Fatalf("scratch inventory=%s error=%v", raw, err)
				}
			}
		})
	}
}
