package lib

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// CoreMathPath is a required source file in a standard library root.
const CoreMathPath = "lib/core/base/math.tetra"

//go:embed core sys
var coreSources embed.FS

// BundledSources exposes the immutable library to in-memory module loaders.
func BundledSources() fs.FS { return coreSources }

var bundledCoreDigest = sync.OnceValues(func() ([sha256.Size]byte, error) {
	return coreDigest(coreSources)
})

// CoreRoot returns a filesystem root for the bundled standard library.
func CoreRoot() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return coreRoot(cache)
}

func coreRoot(cache string) (string, error) {
	if !filepath.IsAbs(cache) {
		return "", fmt.Errorf("standard library cache path must be absolute: %q", cache)
	}
	digest, err := bundledCoreDigest()
	if err != nil {
		return "", err
	}
	base := filepath.Join(cache, "tetra-stdlib")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	if err := checkCacheDirectory(base); err != nil {
		return "", err
	}
	root := filepath.Join(base, fmt.Sprintf("%x", digest))
	if err := checkCoreCache(root, digest); err == nil {
		return root, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	stage, err := os.MkdirTemp(base, ".extract-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err := os.CopyFS(filepath.Join(stage, "lib"), coreSources); err != nil {
		return "", err
	}
	if err := os.Rename(stage, root); err != nil {
		// Another process can publish the same complete tree first.
		if cacheErr := checkCoreCache(root, digest); cacheErr != nil {
			return "", fmt.Errorf("publish standard library: %w", err)
		}
	}
	return root, nil
}

func checkCacheDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o022 != 0) {
		return fmt.Errorf("unsafe standard library cache directory: %s", path)
	}
	return nil
}

func checkCoreCache(root string, want [sha256.Size]byte) error {
	if err := checkCacheDirectory(root); err != nil {
		return err
	}
	library := filepath.Join(root, "lib")
	if checkCacheDirectory(library) == nil &&
		checkCacheDirectory(filepath.Join(library, "core")) == nil &&
		checkCacheDirectory(filepath.Join(library, "sys")) == nil {
		if got, err := coreDigest(os.DirFS(library)); err == nil && got == want {
			return nil
		}
	}
	return fmt.Errorf("invalid standard library cache; remove %s and retry", root)
}

func coreDigest(sources fs.FS) ([sha256.Size]byte, error) {
	h := sha256.New()
	hashFile := func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("invalid standard library cache entry: %s", path)
		}
		data, err := fs.ReadFile(sources, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(data))
		h.Write(data)
		return nil
	}
	for _, root := range []string{"core", "sys"} {
		if err := fs.WalkDir(sources, root, hashFile); err != nil {
			return [sha256.Size]byte{}, err
		}
	}
	return [sha256.Size]byte(h.Sum(nil)), nil
}
