package compose

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func compareImages(ctx context.Context, green, own, dest string,
	paths, scratch []string) error {
	owned := make(map[string]bool, len(paths))
	parents := map[string]bool{}
	for _, path := range paths {
		owned[path] = true
		for p := filepath.Dir(path); p != "."; p = filepath.Dir(p) {
			parents[p] = true
		}
	}
	base, err := inventory(green, scratch)
	if err != nil {
		return err
	}
	actual, err := inventory(dest, scratch)
	if err != nil {
		return err
	}
	for name := range base {
		if err := ctx.Err(); err != nil {
			return err
		}
		if owned[name] {
			continue
		}
		if !actual[name] {
			return fmt.Errorf("unowned input is missing: %s", name)
		}
		if err := sameFile(filepath.Join(green, name), filepath.Join(dest, name)); err != nil {
			return fmt.Errorf("unowned input changed: %s: %w", name, err)
		}
	}
	for name := range actual {
		if !base[name] && !owned[name] && !parents[name] {
			return fmt.Errorf("unowned input was added: %s", name)
		}
	}
	for _, name := range paths {
		src, dst := filepath.Join(own, name), filepath.Join(dest, name)
		_, srcErr := os.Lstat(src)
		_, dstErr := os.Lstat(dst)
		if os.IsNotExist(srcErr) && os.IsNotExist(dstErr) {
			continue
		}
		if srcErr != nil || dstErr != nil {
			return fmt.Errorf("owned input mismatch: %s", name)
		}
		if err := sameFile(src, dst); err != nil {
			return fmt.Errorf("owned input mismatch: %s: %w", name, err)
		}
	}
	return nil
}

func inventory(root string, scratch []string) (map[string]bool, error) {
	paths := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		for _, excluded := range scratch {
			if rel == excluded || strings.HasPrefix(rel, excluded+"/") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		paths[rel] = true
		return nil
	})
	return paths, err
}

func sameFile(a, b string) error {
	ai, err := os.Lstat(a)
	if err != nil {
		return err
	}
	bi, err := os.Lstat(b)
	if err != nil {
		return err
	}
	if ai.Mode() != bi.Mode() {
		return fmt.Errorf("mode differs")
	}
	if ai.IsDir() {
		return nil
	}
	if ai.Mode()&os.ModeSymlink != 0 {
		al, err := os.Readlink(a)
		if err != nil {
			return err
		}
		bl, err := os.Readlink(b)
		if err != nil {
			return err
		}
		if al != bl {
			return fmt.Errorf("link differs")
		}
		return nil
	}
	if !ai.Mode().IsRegular() || ai.Size() != bi.Size() {
		return fmt.Errorf("type or size differs")
	}
	ah, err := fileHash(a)
	if err != nil {
		return err
	}
	bh, err := fileHash(b)
	if err != nil {
		return err
	}
	if ah != bh {
		return fmt.Errorf("content differs")
	}
	return nil
}

func fileHash(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}
