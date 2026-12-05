package slot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestQuickBinaryHashCacheMatchesUncachedIdentity(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "tetra")
	stamp := time.Unix(100, 0)
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	write(name, "old")
	get := func(ctx context.Context) string {
		t.Helper()
		digest, err := hashPaths(ctx, root, []string{"tetra"}, true)
		if err != nil {
			t.Fatal(err)
		}
		return digest
	}
	cache := WithBinaryHashCache(t.Context())
	before := get(t.Context())
	if get(cache) != before || get(cache) != before {
		t.Fatal("caching changed the quick identity")
	}
	replacement := name + ".new"
	write(replacement, "new")
	if err := os.Rename(replacement, name); err != nil {
		t.Fatal(err)
	}
	if current := get(cache); current == before || current != get(t.Context()) {
		t.Fatal("binary replacement with the same size and mtime did not change the identity")
	}
}

func TestParallelHashMatchesSerial(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for n := 0; n < 64; n++ {
		name := fmt.Sprintf("file-%02d", n)
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, name)
	}
	if err := os.Symlink("file-00", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(1))
	for _, size := range []int{160001, 499987, 2200003} {
		name := fmt.Sprintf("large-%d", size)
		data := make([]byte, size)
		_, _ = rng.Read(data)
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, name)
	}
	sparse, err := os.Create(filepath.Join(root, "sparse"))
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := sparse.WriteAt([]byte("after the hole"), 1<<20)
	if err := sparse.Close(); writeErr != nil || err != nil {
		t.Fatal(errors.Join(writeErr, err))
	}
	paths = append(paths, "link", "dangling", "empty", "missing", "sparse")
	sort.Strings(paths)
	serial := sha256.New()
	for _, name := range paths {
		info, err := os.Lstat(filepath.Join(root, name))
		if name == "missing" && errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(serial, "%d:%s:missing:", len(name), name)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(serial, "%d:%s:%d:", len(name), name, info.Mode())
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(serial, "%d:%s", len(target), target)
		} else {
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(data)
			_, _ = serial.Write(sum[:])
		}
	}
	want := "sha256:" + hex.EncodeToString(serial.Sum(nil))
	slices.Reverse(paths)
	got, err := hashPaths(context.Background(), root, paths, true)
	if err != nil || got != want {
		t.Fatalf("parallel hash = %s, want %s: %v", got, want, err)
	}
	if _, err := hashPaths(context.Background(), root, paths, false); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("required path: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = hashPaths(ctx, root, paths, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled hash: %v", err)
	}
	t.Run("read error", func(t *testing.T) {
		name := "unreadable"
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("cannot read"), 0); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadFile(path); err == nil {
			t.Skip("current credentials bypass file permissions")
		}
		if _, err := hashPaths(
			context.Background(), root, []string{name}, true,
		); !errors.Is(err, os.ErrPermission) {
			t.Fatalf("unreadable path: %v", err)
		}
	})
}

func TestQuickIdentityTracksInputs(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".git", "bin", "ignored", ".cache"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/index", "index one")
	write("dirty", "dirty one")
	write("untracked", "untracked one")
	write("flagged", "flagged one")
	write("ignored/input", "ignored one")
	write("seed", "seed one")
	write(".cache/exception", "exception one")
	write("bin/git", "#!/bin/sh\nwhile [ \"$1\" = -c ]; do shift 2; done\n"+
		"case \"$1 $2\" in\n"+
		"'rev-parse --verify') printf '0123456789abcdef\\n';;\n"+
		"'rev-parse --git-path') printf '.git/index\\n';;\n"+
		"'ls-files -z') printf 'dirty\\0untracked\\0missing\\0';;\n"+
		"'ls-files -v') printf 'h flagged\\0H dirty\\0';;\n"+
		"*) exit 1;;\nesac\n")
	if err := os.Chmod(filepath.Join(root, "bin/git"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	m := Manifest{IgnoredInputs: []string{"ignored", "absent"}, Scratch: []string{".cache"},
		WritableInputExceptions: []string{".cache/exception"}, Seeds: []Seed{{Path: "seed"}}}
	capture := func() Image {
		t.Helper()
		image, err := CaptureLive(context.Background(), root, m)
		if err != nil {
			t.Fatal(err)
		}
		if image.Level != Quick || image.Sealed || image.GitTree != "" || image.RequireFull() == nil {
			t.Fatalf("live image can be used as a full image: %+v", image)
		}
		return image
	}
	first := capture()
	if next := capture(); next.Digest != first.Digest {
		t.Fatal("unchanged inputs changed identity")
	}
	for _, tc := range []struct{ path, value string }{
		{"dirty", "dirty two"}, {"untracked", "untracked two"}, {"flagged", "flagged two"},
		{"ignored/input", "ignored two"}, {"seed", "seed two"},
		{".cache/exception", "exception two"}, {".git/index", "index two"},
		{"missing", "now present"}, {"absent", "now present"},
	} {
		t.Run(strings.ReplaceAll(tc.path, "/", "_"), func(t *testing.T) {
			before := capture().Digest
			write(tc.path, tc.value)
			if after := capture().Digest; after == before {
				t.Fatalf("%s did not change identity", tc.path)
			}
		})
	}
}

func TestFullImageEligibility(t *testing.T) {
	for _, tc := range []struct {
		name string
		img  Image
		ok   bool
	}{
		{"quick", Image{Level: Quick, Sealed: true, Digest: "d", GitTree: "t"}, false},
		{"live", Image{Level: Full, Digest: "d", GitTree: "t"}, false},
		{"missing tree", Image{Level: Full, Sealed: true, Digest: "d"}, false},
		{"full", Image{Level: Full, Sealed: true, Digest: "d", GitTree: "t"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if (tc.img.RequireFull() == nil) != tc.ok {
				t.Fatalf("RequireFull(%+v)", tc.img)
			}
		})
	}
}

func TestIdentifyFullSealedOnly(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "input"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git := "#!/bin/sh\ncase \"$1 $2\" in\n" +
		"'rev-parse --show-object-format') printf 'sha1\\n';;\n" +
		"'ls-files --cached') printf 'input\\0';;\n*) exit 1;;\nesac\n"
	if err := os.WriteFile(filepath.Join(root, "bin/git"), []byte(git), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	image := Image{Level: Full}
	if err := identify(context.Background(), root, Manifest{}, &image, nil); err == nil {
		t.Fatal("identified an unsealed image as full")
	}
	image.Sealed = true
	if err := identify(context.Background(), root, Manifest{}, &image, nil); err != nil {
		t.Fatal(err)
	}
	if err := image.RequireFull(); err != nil {
		t.Fatalf("full image is incomplete: %+v: %v", image, err)
	}
}
