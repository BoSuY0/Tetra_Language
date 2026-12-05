package slot

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// gitFixture writes a small test repository as data. Git commands only read it.
func gitFixture(t *testing.T, root string) string {
	t.Helper()
	for _, name := range []string{".git/objects", ".git/refs/heads"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, data []byte, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, mode); err != nil {
			t.Fatal(err)
		}
	}
	object := func(kind string, data []byte) []byte {
		t.Helper()
		digest := objectDigest(sha1.New, kind, data)
		hexID := hex.EncodeToString(digest)
		if err := os.MkdirAll(filepath.Join(root, ".git/objects", hexID[:2]), 0o700); err != nil {
			t.Fatal(err)
		}
		var compressed bytes.Buffer
		z := zlib.NewWriter(&compressed)
		_, _ = fmt.Fprintf(z, "%s %d\x00", kind, len(data))
		_, _ = z.Write(data)
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		write(".git/objects/"+hexID[:2]+"/"+hexID[2:], compressed.Bytes(), 0o600)
		return digest
	}
	data := []byte("first")
	write("tracked.txt", data, 0o644)
	if err := os.Chmod(filepath.Join(root, "tracked.txt"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(root, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	blob := object("blob", data)
	tree := object("tree", append([]byte("100644 tracked.txt\x00"), blob...))
	treeID := hex.EncodeToString(tree)
	commit := object("commit", []byte("tree "+treeID+"\nauthor A <a@example.invalid> 0 +0000\n"+
		"committer A <a@example.invalid> 0 +0000\n\nfixture\n"))
	write(".git/HEAD", []byte("ref: refs/heads/main\n"), 0o600)
	write(".git/refs/heads/main", []byte(hex.EncodeToString(commit)+"\n"), 0o600)
	write(".git/config", []byte("[core]\nrepositoryformatversion = 0\nfilemode = true\n"+
		"bare = false\n"), 0o600)
	var index bytes.Buffer
	index.WriteString("DIRC")
	for _, value := range []uint32{2, 1, uint32(stat.Ctim.Sec), uint32(stat.Ctim.Nsec),
		uint32(stat.Mtim.Sec), uint32(stat.Mtim.Nsec), uint32(stat.Dev), uint32(stat.Ino),
		0o100644, stat.Uid, stat.Gid, uint32(stat.Size)} {
		if err := binary.Write(&index, binary.BigEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	index.Write(blob)
	if err := binary.Write(&index, binary.BigEndian, uint16(len("tracked.txt"))); err != nil {
		t.Fatal(err)
	}
	index.WriteString("tracked.txt\x00")
	for (index.Len()-12)%8 != 0 {
		index.WriteByte(0)
	}
	sum := sha1.Sum(index.Bytes())
	index.Write(sum[:])
	write(".git/index", index.Bytes(), 0o600)
	return treeID
}

func TestQuickIdentityWithRealGit(t *testing.T) {
	root := t.TempDir()
	gitFixture(t, root)
	first, err := CaptureLive(context.Background(), root, Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := CaptureLive(context.Background(), root, Manifest{})
	if err != nil || first.Digest != unchanged.Digest {
		t.Fatalf("unchanged identity: %v", err)
	}
	path := filepath.Join(root, "tracked.txt")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	changed, err := CaptureLive(context.Background(), root, Manifest{})
	if err != nil || first.Digest == changed.Digest {
		t.Fatalf("same-size edit with restored mtime did not change identity: %v", err)
	}
}

func TestSealedQuickIdentityReusesCapturedCandidates(t *testing.T) {
	root := t.TempDir()
	gitFixture(t, root)
	path := filepath.Join(root, "tracked.txt")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	candidates := []string{"tracked.txt"}
	first, err := IdentifySealedQuick(context.Background(), root, Manifest{}, candidates)
	if err != nil {
		t.Fatal(err)
	}
	again, err := IdentifySealedQuick(context.Background(), root, Manifest{}, first.QuickCandidates)
	if err != nil || again.Digest != first.Digest {
		t.Fatalf("same candidate identity: %+v, %v", again, err)
	}
	if err := os.WriteFile(path, []byte("third"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	changed, err := IdentifySealedQuick(context.Background(), root, Manifest{}, candidates)
	if err != nil || changed.Digest == first.Digest {
		t.Fatalf("candidate bytes not checked: %+v, %v", changed, err)
	}
}

func btrfsCaptureFixture(t *testing.T) (area, root, tree string) {
	t.Helper()
	base := os.Getenv("TETRA_VERIFY_SLOT_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_VERIFY_SLOT_TEST_DIR to an isolated Btrfs test directory")
	}
	checkout, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	cache, err := filepath.EvalSymlinks(filepath.Join(checkout, ".cache"))
	if err != nil {
		t.Fatal(err)
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(cache, base)
	if err != nil || !safe(rel) {
		t.Fatal("Btrfs test directory must be inside the checkout cache")
	}
	area, err = os.MkdirTemp(base, "slot-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(area); err != nil {
			t.Errorf("remove fixture: %v", err)
		}
	})
	root = filepath.Join(area, "source")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	return area, root, gitFixture(t, root)
}

func TestBtrfsCaptureLevels(t *testing.T) {
	area, root, wantTree := btrfsCaptureFixture(t)
	for _, level := range []Level{Quick, Full} {
		t.Run(string(level), func(t *testing.T) {
			dest := filepath.Join(area, string(level))
			m := Manifest{Scratch: []string{".cache"}}
			image, err := Capture(context.Background(), root, dest, m, nil, level)
			if image.Created {
				defer func() {
					if e := Cleanup(context.Background(), dest, m.Scratch); e != nil {
						t.Errorf("cleanup: %v", e)
					}
				}()
			}
			if err != nil {
				t.Fatal(err)
			}
			if !image.Sealed || image.Level != level || len(image.Phases) != 10 {
				t.Fatalf("capture = %+v", image)
			}
			if level == Quick && (image.GitTree != "" || image.RequireFull() == nil) {
				t.Fatalf("quick image was eligible: %+v", image)
			}
			if level == Full && (image.GitTree != wantTree || image.RequireFull() != nil) {
				t.Fatalf("full image does not bind the Git tree: %+v", image)
			}
			err = os.WriteFile(filepath.Join(dest, "tracked.txt"), []byte("write"), 0o644)
			if !errors.Is(err, syscall.EROFS) {
				t.Fatalf("slot accepted a write: %v", err)
			}
		})
	}
}

func TestQuickSourceBaseReusesOnlyUnchangedRawFiles(t *testing.T) {
	area, root, _ := btrfsCaptureFixture(t)
	ctx := WithQuickSourceBase(t.Context())
	write := func(path, value string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/info/exclude", ".cache/\n")
	write(".cache/.ignore", "scratch input")
	if err := os.Mkdir(filepath.Join(root, ".cache/verify"), 0o700); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Scratch: []string{".cache"}, WritableInputExceptions: []string{".cache/.ignore"},
		IgnoredInputs: []string{".cache/.ignore"},
		Seeds:         []Seed{{Path: "seed.txt", Contents: "seed inputs", Mode: 0o600}}}
	verifyCapture := func(name string, copies int, want map[string]string) {
		t.Helper()
		dest := filepath.Join(area, name)
		img, err := Capture(ctx, root, dest, m, nil, Quick)
		if img.Created {
			t.Cleanup(func() {
				if err := Cleanup(context.Background(), dest, m.Scratch); err != nil {
					t.Error(err)
				}
			})
		}
		if err != nil || !img.Sealed {
			t.Fatalf("capture %s: %v", name, err)
		}
		count := -1
		for _, p := range img.Phases {
			if p.Name == "clone" {
				count = p.Count
			}
		}
		if count != copies {
			t.Fatalf("%s copied %d files; want %d", name, count, copies)
		}
		for path, value := range want {
			if raw, err := os.ReadFile(filepath.Join(dest, path)); err != nil || string(raw) != value {
				t.Fatalf("%s/%s has %q, %v; want %q", name, path, raw, err, value)
			}
		}
	}
	base := filepath.Join(root, ".cache/verify/quick-source-base/image")
	t.Cleanup(func() {
		if _, err := os.Lstat(base); os.IsNotExist(err) {
			return
		}
		if err := Cleanup(context.Background(), base, nil); err != nil {
			t.Error(err)
		}
	})
	verifyCapture("first", 2, map[string]string{"tracked.txt": "first", "seed.txt": "seed inputs"})
	for _, path := range []string{".git", "seed.txt", ".cache/.ignore"} {
		if _, err := os.Lstat(filepath.Join(base, path)); !os.IsNotExist(err) {
			t.Fatalf("raw source snapshot has %s: %v", path, err)
		}
	}
	verifyCapture("repeated", 1, map[string]string{"tracked.txt": "first"})
	write("tracked.txt", "after")
	write("untracked.txt", "new")
	write(".cache/.ignore", "new scratch input")
	want := map[string]string{"tracked.txt": "after", "untracked.txt": "new",
		".cache/.ignore": "new scratch input"}
	verifyCapture("overlay", 3, want)
	if err := btrfs(ctx, "property", "set", "-ts", base, "ro", "false"); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(base, "unlisted")
	if err := os.WriteFile(extra, []byte("changed base"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := btrfs(ctx, "property", "set", "-ts", base, "ro", "true"); err != nil {
		t.Fatal(err)
	}
	verifyCapture("fallback", 0, want)
	if _, err := os.Lstat(filepath.Join(area, "fallback", "unlisted")); !os.IsNotExist(err) {
		t.Fatalf("fell back to a modified snapshot: %v", err)
	}
}
