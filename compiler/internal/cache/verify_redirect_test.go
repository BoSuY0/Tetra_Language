package cache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyCacheRedirect(t *testing.T) {
	base := t.TempDir()
	image := filepath.Join(base, "image")
	scratch := filepath.Join(image, ".cache", "compiler-cache")
	inside := filepath.Join(image, "examples", "demo")
	outside := filepath.Join(base, "image-other")
	temporary := filepath.Join(image, ".cache", "work", "gotmp", "TestBuild1", "001")
	for _, dir := range []string{scratch, inside, outside, temporary} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(image, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, image, scratch, root, want string
		invalid                          bool
	}{
		{"unset", "", "", inside, filepath.Join(inside, ".tetra_cache", "linux-x64"), false},
		{"image", image, scratch, image, filepath.Join(scratch, ".tetra_cache", "linux-x64"), false},
		{"nested", image, scratch, inside,
			filepath.Join(scratch, "examples", "demo", ".tetra_cache", "linux-x64"), false},
		{"outside", image, scratch, outside, filepath.Join(outside, ".tetra_cache", "linux-x64"), false},
		{"missing outside", image, scratch, filepath.Join(outside, "new"),
			filepath.Join(outside, "new", ".tetra_cache", "linux-x64"), false},
		{"outside symlink to image", image, scratch, filepath.Join(link, "examples", "demo"),
			filepath.Join(scratch, "examples", "demo", ".tetra_cache", "linux-x64"), false},
		{"image scratch", image, scratch, temporary,
			filepath.Join(temporary, ".tetra_cache", "linux-x64"), false},
		{"image scratch root", image, scratch, filepath.Join(image, ".cache"),
			filepath.Join(image, ".cache", ".tetra_cache", "linux-x64"), false},
		{"scratch root", image, scratch, scratch,
			filepath.Join(scratch, ".tetra_cache", "linux-x64"), false},
		{"partial image", image, "", inside, "", true},
		{"partial scratch", "", scratch, inside, "", true},
		{"relative image", "image", scratch, inside, "", true},
		{"outside scratch", image, outside, inside, "", true},
		{"image as scratch", image, image, inside, "", true},
		{"symlink image", link, scratch, inside, "", true},
		{"missing scratch", image, filepath.Join(scratch, "missing"), inside, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.image == "" && tc.scratch == "" {
				t.Setenv("TETRA_VERIFY_IMAGE_ROOT", "")
				t.Setenv("TETRA_VERIFY_CACHE_ROOT", "")
				if err := os.Unsetenv("TETRA_VERIFY_IMAGE_ROOT"); err != nil {
					t.Fatal(err)
				}
				if err := os.Unsetenv("TETRA_VERIFY_CACHE_ROOT"); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Setenv("TETRA_VERIFY_IMAGE_ROOT", tc.image)
				t.Setenv("TETRA_VERIFY_CACHE_ROOT", tc.scratch)
			}
			got, err := cacheDir(tc.root, "linux-x64")
			if (err != nil) != tc.invalid || (!tc.invalid && got != tc.want) {
				t.Fatalf("cacheDir = %q, %v; want %q, invalid=%t", got, err, tc.want, tc.invalid)
			}
		})
	}
}
