package compose

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/verify/slot"
)

// ChangedFiles compares two caller-verified sealed images. It excludes scratch
// and private Git metadata. The result is context, not evidence of cause.
func ChangedFiles(ctx context.Context, green, current string, m slot.Manifest) ([]string, error) {
	old, err := inventory(green, m.Scratch)
	if err != nil {
		return nil, err
	}
	now, err := inventory(current, m.Scratch)
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for path := range old {
		paths[path] = true
	}
	for path := range now {
		paths[path] = true
	}
	var changed []string
	for path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if path == ".git" || strings.HasPrefix(path, ".git/") {
			continue
		}
		a, aErr := os.Lstat(filepath.Join(green, path))
		b, bErr := os.Lstat(filepath.Join(current, path))
		if errors.Is(aErr, os.ErrNotExist) && bErr == nil {
			if !b.IsDir() {
				changed = append(changed, path)
			}
			continue
		}
		if errors.Is(bErr, os.ErrNotExist) && aErr == nil {
			if !a.IsDir() {
				changed = append(changed, path)
			}
			continue
		}
		if aErr != nil || bErr != nil {
			return nil, errors.Join(aErr, bErr)
		}
		if a.IsDir() && b.IsDir() {
			continue
		}
		if a.Mode() != b.Mode() || a.Size() != b.Size() {
			changed = append(changed, path)
			continue
		}
		if a.Mode()&os.ModeSymlink != 0 {
			left, err := os.Readlink(filepath.Join(green, path))
			if err != nil {
				return nil, err
			}
			right, err := os.Readlink(filepath.Join(current, path))
			if err != nil {
				return nil, err
			}
			if left != right {
				changed = append(changed, path)
			}
			continue
		}
		if !a.Mode().IsRegular() {
			return nil, errors.New("an image input is not a regular file or symlink")
		}
		left, err := fileHash(filepath.Join(green, path))
		if err != nil {
			return nil, err
		}
		right, err := fileHash(filepath.Join(current, path))
		if err != nil {
			return nil, err
		}
		if left != right {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	if changed == nil {
		changed = []string{}
	}
	return changed, nil
}
