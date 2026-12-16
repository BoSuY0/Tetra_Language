package releasefixture

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/internal/contractpath"
)

// Copy adds current sources to a private root under their historical contract paths.
func Copy(t testing.TB, repo, root string, paths ...string) {
	t.Helper()
	for _, rel := range paths {
		if !fs.ValidPath(rel) {
			t.Fatalf("invalid fixture path: %s", rel)
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(rel, "docs/architecture/") {
			data = contractpath.Legacy(filepath.Base(rel), data)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Archive opens a frozen input set from 711bae935. Keep historical contracts
// separate from the checkout: they are not current release authority.
func fixtureDir() string {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot locate release test data")
	}
	return filepath.Join(filepath.Dir(source), "testdata")
}

func Archive(t testing.TB, name string) fs.FS {
	t.Helper()
	reader, err := zip.OpenReader(filepath.Join(fixtureDir(), name+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	return reader
}

// Root restores the original path layout for tests that open files relative
// to a directory descriptor or need to mutate their inputs.
func Root(t testing.TB, names ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range names {
		files := Archive(t, name)
		if err := os.CopyFS(root, files); err != nil {
			t.Fatal(err)
		}
		// The schema stores authenticate Unix modes, independent of the caller's umask.
		err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.Chmod(filepath.Join(root, filepath.FromSlash(path)), info.Mode().Perm())
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return root
}
