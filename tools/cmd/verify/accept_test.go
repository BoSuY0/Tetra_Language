//go:build linux

package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

const acceptRun = "20261109T010203-0123456789abcdef"

type acceptFixture struct {
	root, run, tree string
	files           map[string]string
}

func acceptSetup(t *testing.T) acceptFixture {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{".git/objects", ".git/refs/tags", ".cache/verify/runs/" + acceptRun} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeAcceptFile(t, root, ".git/HEAD", "ref: refs/heads/main\n")
	writeAcceptFile(t, root, ".git/config", "[core]\nrepositoryformatversion = 0\nbare = false\n")
	writeAcceptFile(t, root, ".gitignore", "/.cache/\n")
	f := acceptFixture{root: root, run: filepath.Join(root, ".cache/verify/runs", acceptRun),
		files: map[string]string{".gitignore": "/.cache/\n", "sample.txt": "original\n"}}
	for name, body := range f.files {
		writeAcceptFile(t, root, name, body)
	}
	writeAcceptIndex(t, root, f.files)
	tree, _, err := commitTree(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	f.tree = tree
	manifest, err := verifyfull.CaptureTreeManifest(context.Background(), root, tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyfull.WriteTreeManifest(f.run, manifest); err != nil {
		t.Fatal(err)
	}
	writeAcceptTreeObject(t, root, manifest)
	writeAcceptFile(t, root, ".git/refs/tags/fixture", tree+"\n")
	writeAcceptReceipt(t, f, false, true)
	return f
}

func writeAcceptFile(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func acceptObject(kind string, body []byte) (string, []byte) {
	data := append([]byte(fmt.Sprintf("%s %d\x00", kind, len(body))), body...)
	digest := sha1.Sum(data)
	return hex.EncodeToString(digest[:]), data
}

func writeAcceptObject(t *testing.T, root, kind string, body []byte) string {
	t.Helper()
	id, data := acceptObject(kind, body)
	path := filepath.Join(root, ".git/objects", id[:2], id[2:])
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zlib.NewWriter(file)
	if _, err := z.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return id
}

func writeAcceptIndex(t *testing.T, root string, files map[string]string) {
	t.Helper()
	var index bytes.Buffer
	index.WriteString("DIRC")
	_ = binary.Write(&index, binary.BigEndian, uint32(2))
	_ = binary.Write(&index, binary.BigEndian, uint32(len(files)))
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		start := index.Len()
		id := writeAcceptObject(t, root, "blob", []byte(files[name]))
		for i := 0; i < 10; i++ {
			value := uint32(0)
			if i == 6 {
				value = 0o100644
			}
			if i == 9 {
				value = uint32(len(files[name]))
			}
			_ = binary.Write(&index, binary.BigEndian, value)
		}
		digest, _ := hex.DecodeString(id)
		index.Write(digest)
		_ = binary.Write(&index, binary.BigEndian, uint16(len(name)))
		index.WriteString(name)
		index.WriteByte(0)
		for (index.Len()-start)%8 != 0 {
			index.WriteByte(0)
		}
	}
	sum := sha1.Sum(index.Bytes())
	index.Write(sum[:])
	if err := os.WriteFile(filepath.Join(root, ".git/index"), index.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeAcceptTreeObject(t *testing.T, root string, manifest verifyfull.TreeManifest) {
	t.Helper()
	var body bytes.Buffer
	for _, entry := range manifest.Entries {
		if bytes.ContainsRune(entry.Path, '/') {
			t.Fatal("fixture supports root files only")
		}
		fmt.Fprintf(&body, "%s %s\x00", entry.Mode, entry.Path)
		id, _ := hex.DecodeString(entry.OID)
		body.Write(id)
	}
	if id := writeAcceptObject(t, root, "tree", body.Bytes()); id == "" {
		t.Fatal("missing tree object")
	}
}

func writeAcceptReceipt(t *testing.T, f acceptFixture, proof, cold bool) {
	t.Helper()
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: acceptRun, Status: "passed",
		Image: "sha256:image", GitTree: f.tree, CaptureLevel: slot.Full, Sealed: true,
		FullCheckEligible: true, Started: time.Now(), Ended: time.Now(),
		Results: []ledger.Result{{ID: "./sample/TestPass", Status: "passed"}}}
	legTests := append([]ledger.Result(nil), r.Results...)
	full := map[string]any{"schema": "tetra.verify.full-result.v1", "run": acceptRun,
		"cold": cold, "everything_ran_fresh": !proof, "complete": true}
	if proof {
		item := ledger.Result{ID: "./sample/TestProven", Status: "skipped",
			Proof: "N3 equal output since cold run 1"}
		r.Results = append(r.Results, item)
		legTests = append(legTests, item)
		audit := filepath.Join(f.root, ".cache/verify/audit")
		if err := os.MkdirAll(audit, 0o700); err != nil {
			t.Fatal(err)
		}
		writeAcceptFile(t, audit, "audit.lock", "")
		state := fmt.Sprintf(`{"schema":"tetra.verify.audit-state.v1","disabled":{},`+
			`"uses":{%q:["N3 equal output"]},"affected_receipts":{},"regressions":[]}`, acceptRun)
		writeAcceptFile(t, audit, "audit-state.json", state)
		full["anchor"], full["audit_store"], full["audit_seed"] = "1", audit, 1
		full["audit_tests"] = []map[string]string{{"TestID": item.ID, "Rule": "N3 equal output"}}
	}
	full["legs"] = []map[string]any{{"id": "merge.go", "kind": "go", "status": "passed",
		"tests": legTests}}
	data, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	writeAcceptFile(t, f.run, "full.json", string(data))
	writeAcceptFile(t, f.run, "ledger.jsonl", "{\"kind\":\"end\",\"status\":\"passed\"}\n")
	writeAcceptFile(t, f.run, "results.jsonl",
		"{\"Action\":\"pass\",\"Package\":\"tetra_language/sample\",\"Test\":\"TestPass\"}\n")
	if err := ledger.WriteReceipt(f.run, r); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.ReadReceipt(f.run); err != nil {
		t.Fatalf("fixture receipt is invalid: %v", err)
	}
}

func acceptGitState(t *testing.T, root string) string {
	t.Helper()
	var state bytes.Buffer
	err := filepath.WalkDir(filepath.Join(root, ".git"),
		func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintf(&state, "%s %s %d %d ", path, info.Mode(), info.Size(), info.ModTime().UnixNano())
			if !d.IsDir() {
				file, err := os.Open(path)
				if err != nil {
					return err
				}
				h := sha1.New()
				_, err = io.Copy(h, file)
				fmt.Fprintf(&state, "%x", h.Sum(nil))
				closeErr := file.Close()
				if err != nil {
					return err
				}
				state.WriteByte('\n')
				return closeErr
			}
			state.WriteByte('\n')
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return state.String()
}

func TestAcceptCommitFixture(t *testing.T) {
	for _, tc := range []struct {
		name, option, want string
		proof, cold        bool
		change, corrupt    bool
		code               int
	}{
		{name: "index accepted", cold: true, code: 0},
		{name: "named tree accepted", option: "--tree=refs/tags/fixture", code: 0},
		{name: "cold release accepted", option: "--release", cold: true, code: 0},
		{name: "ordinary release refused", option: "--release", want: "cold run", code: 4},
		{name: "proof accepted for commit", proof: true, code: 0},
		{name: "proof release refused", option: "--release", proof: true,
			want: "without a proof", code: 4},
		{name: "wrong tree", change: true, want: `"sample.txt"`, code: 4},
		{name: "corrupt receipt", corrupt: true, want: "invalid full receipt", code: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := acceptSetup(t)
			writeAcceptReceipt(t, f, tc.proof, tc.cold)
			if tc.change {
				f.files["sample.txt"] = "staged change\n"
				writeAcceptIndex(t, f.root, f.files)
			}
			if tc.corrupt {
				writeAcceptFile(t, f.run, "receipt.json", "{")
			}
			before := acceptGitState(t, f.root)
			var out, diagnostic bytes.Buffer
			args := []string{acceptRun}
			if tc.option != "" {
				args = append(args, tc.option)
			}
			code := acceptCommit(f.root, args, &out, &diagnostic)
			if code != tc.code || !strings.Contains(diagnostic.String(), tc.want) {
				t.Fatalf("code=%d output=%s diagnostic=%s", code, &out, &diagnostic)
			}
			if after := acceptGitState(t, f.root); before != after {
				t.Fatalf("Git state changed: before=%s after=%s", before, after)
			}
		})
	}
}

func TestAcceptCommitDifferenceLimit(t *testing.T) {
	f := acceptSetup(t)
	for i := 0; i < 25; i++ {
		f.files[fmt.Sprintf("added-%02d", i)] = "staged"
	}
	writeAcceptIndex(t, f.root, f.files)
	var out, diagnostic bytes.Buffer
	if code := acceptCommit(f.root, []string{acceptRun}, &out, &diagnostic); code != 4 ||
		!strings.Contains(diagnostic.String(), "and 5 more paths") ||
		!strings.Contains(diagnostic.String(), "TETRA_VERIFY_ROOT") {
		t.Fatalf("code=%d diagnostic=%s", code, &diagnostic)
	}
}

func TestAcceptCommitRefusesSplitIndexWithoutTouchingGit(t *testing.T) {
	f := acceptSetup(t)
	path := filepath.Join(f.root, ".git/index")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append([]byte(nil), data[:len(data)-sha1.Size]...)
	data = append(data, []byte("link")...)
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], sha1.Size)
	data = append(data, size[:]...)
	data = append(data, make([]byte, sha1.Size)...)
	sum := sha1.Sum(data)
	data = append(data, sum[:]...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	before := acceptGitState(t, f.root)
	var out, diagnostic bytes.Buffer
	if code := acceptCommit(f.root, []string{acceptRun}, &out, &diagnostic); code != 4 ||
		!strings.Contains(diagnostic.String(), "split Git index") {
		t.Fatalf("code=%d diagnostic=%s", code, &diagnostic)
	}
	if after := acceptGitState(t, f.root); before != after {
		t.Fatal("Git state changed while refusing a split index")
	}
	out.Reset()
	diagnostic.Reset()
	if code := acceptCommit(f.root, []string{acceptRun, "--tree", "refs/tags/fixture"},
		&out, &diagnostic); code != 0 {
		t.Fatalf("named tree code=%d diagnostic=%s", code, &diagnostic)
	}
}

func TestAcceptCommitWithCachedTree(t *testing.T) {
	f := acceptSetup(t)
	path := filepath.Join(f.root, ".git/index")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append([]byte(nil), data[:len(data)-sha1.Size]...)
	var tree bytes.Buffer
	fmt.Fprintf(&tree, "\x00%d 0\n", len(f.files))
	id, err := hex.DecodeString(f.tree)
	if err != nil {
		t.Fatal(err)
	}
	tree.Write(id)
	data = append(data, []byte("TREE")...)
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(tree.Len()))
	data = append(data, size[:]...)
	data = append(data, tree.Bytes()...)
	sum := sha1.Sum(data)
	data = append(data, sum[:]...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	before := acceptGitState(t, f.root)
	var out, diagnostic bytes.Buffer
	if code := acceptCommit(f.root, []string{acceptRun}, &out, &diagnostic); code != 0 {
		t.Fatalf("code=%d diagnostic=%s", code, &diagnostic)
	}
	if after := acceptGitState(t, f.root); before != after {
		t.Fatal("Git state changed while accepting a cached tree")
	}
}

func TestIndexVersionAndHashFormats(t *testing.T) {
	for _, tc := range []struct {
		name     string
		version  uint32
		sha256   bool
		extended bool
		split    bool
		invalid  bool
	}{
		{name: "v2 sha1", version: 2},
		{name: "v3 sha256 extended", version: 3, sha256: true, extended: true},
		{name: "v4 sha1", version: 4},
		{name: "v4 sha256 split", version: 4, sha256: true, split: true},
		{name: "invalid checksum", version: 2, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data bytes.Buffer
			data.WriteString("DIRC")
			_ = binary.Write(&data, binary.BigEndian, tc.version)
			_ = binary.Write(&data, binary.BigEndian, uint32(1))
			start := data.Len()
			size := sha1.Size
			if tc.sha256 {
				size = sha256.Size
			}
			data.Write(make([]byte, 40+size))
			flags := uint16(3)
			if tc.extended {
				flags |= 0x4000
			}
			_ = binary.Write(&data, binary.BigEndian, flags)
			if tc.extended {
				_ = binary.Write(&data, binary.BigEndian, uint16(0))
			}
			if tc.version == 4 {
				data.WriteByte(0)
			}
			data.WriteString("one\x00")
			if tc.version < 4 {
				for (data.Len()-start)%8 != 0 {
					data.WriteByte(0)
				}
			}
			if tc.split {
				data.WriteString("link")
				_ = binary.Write(&data, binary.BigEndian, uint32(size))
				data.Write(make([]byte, size))
			}
			if tc.sha256 {
				sum := sha256.Sum256(data.Bytes())
				data.Write(sum[:])
			} else {
				sum := sha1.Sum(data.Bytes())
				data.Write(sum[:])
			}
			if tc.invalid {
				data.Bytes()[data.Len()-1] ^= 1
			}
			got, err := indexHasSharedFile(data.Bytes())
			if (err != nil) != tc.invalid || got != tc.split {
				t.Fatalf("split=%v error=%v", got, err)
			}
		})
	}
}
