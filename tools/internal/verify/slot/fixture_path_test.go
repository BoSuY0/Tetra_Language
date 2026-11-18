package slot

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func taskFixtureBase(t *testing.T) (string, string) {
	t.Helper()
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the task-owned Btrfs fixture directory")
	}
	rootRaw, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	root := strings.TrimSpace(string(rootRaw))
	resolved, err := fixtureBaseWithinCache(root, base)
	if err != nil {
		t.Fatal(err)
	}
	if !taskImageRemoverSupports(root, resolved) {
		t.Skip("task-image remover cannot clean fixtures at this cache path")
	}
	return root, resolved
}

// The shared remover has a narrower allow-list than the accepted cache paths.
// Do not create a sealed fixture that the required remover would leave behind.
func taskImageRemoverSupports(root, base string) bool {
	rel, err := filepath.Rel(root, base)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	const taskRoot = ".cache/smart-tests-20261108/impl/"
	if tail, ok := strings.CutPrefix(rel, taskRoot); ok {
		return tail != "" && tail != "."
	}
	for _, prefix := range []string{
		".cache/v/r3-input-", ".cache/v/r4-input-", ".cache/v/r5-input-",
		".cache/v/r6-input-", ".cache/v/r7-input-", ".cache/v/trust-r1-",
		".cache/v/matrix-live-trust-", ".cache/v/mutant-", ".cache/v/int11-",
	} {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

func fixtureBaseWithinCache(root, base string) (string, error) {
	base = filepath.Clean(base)
	info, err := os.Lstat(base)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("fixture base must be an existing non-symlink directory")
	}
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", err
	}
	cache, err := filepath.EvalSymlinks(filepath.Join(root, ".cache"))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(cache, resolved)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("fixture base must be inside the repository cache")
	}
	return resolved, nil
}

func TestFixtureBaseWithinCache(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, ".cache")
	inside := filepath.Join(cache, "another-lane")
	outside := filepath.Join(root, "outside")
	for _, dir := range []string{inside, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{"inside-link": inside, "outside-link": outside} {
		if err := os.Symlink(target, filepath.Join(cache, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(outside, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		valid      bool
	}{
		{"inside", inside, true}, {"cache root", cache, false}, {"outside", outside, false},
		{"link", filepath.Join(cache, "inside-link"), false},
		{"link with slash", filepath.Join(cache, "inside-link") + string(filepath.Separator), false},
		{"escaping parent", filepath.Join(cache, "outside-link", "child"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fixtureBaseWithinCache(root, tc.path)
			if (err == nil) != tc.valid || (tc.valid && got != tc.path) {
				t.Fatalf("resolved=%q error=%v", got, err)
			}
		})
	}
}

func TestTaskImageRemoverAllowList(t *testing.T) {
	root := "/repo"
	for _, tc := range []struct {
		base    string
		allowed bool
	}{
		{".cache/smart-tests-20261108/impl/r6/image", true},
		{".cache/smart-tests-20261108/impl/r6", true},
		{".cache/v/r6-input-fixture", true},
		{".cache/arbitrary", false},
		{".cache/v/1", false},
	} {
		if got := taskImageRemoverSupports(root, filepath.Join(root, tc.base)); got != tc.allowed {
			t.Fatalf("base=%s allowed=%t", tc.base, got)
		}
	}
}
