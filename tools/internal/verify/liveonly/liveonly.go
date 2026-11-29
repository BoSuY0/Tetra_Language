// Package liveonly identifies tests that cannot execute inside a sealed slot.
package liveonly

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

// Entry names a top-level test and every repository input needed by its live run.
type Entry struct {
	Package string   `json:"package"`
	Test    string   `json:"test"`
	Reason  string   `json:"reason"`
	Inputs  []string `json:"inputs"`
}

var testName = regexp.MustCompile(`^Test[A-Za-z0-9_]+$`)
var packageName = regexp.MustCompile(`^\./[A-Za-z0-9_./-]+$`)

// Load reads the shared tier inventory. It rejects an incomplete or unsafe entry.
func Load(path string) ([]Entry, error) {
	var inventory struct {
		Entries []Entry `json:"live_only"`
	}
	if err := strictjson.DecodeExtensibleFile(path, &inventory,
		strictjson.UnlimitedLimits()); err != nil {
		return nil, err
	}
	if len(inventory.Entries) == 0 {
		return nil, errors.New("live-only inventory is empty or missing")
	}
	if err := Validate(inventory.Entries); err != nil {
		return nil, err
	}
	return inventory.Entries, nil
}

// Validate rejects incomplete, duplicated, or unsafe declarations.
func Validate(entries []Entry) error {
	seen := map[string]bool{}
	for _, entry := range entries {
		key := entry.Package + "/" + entry.Test
		if !packageName.MatchString(entry.Package) ||
			!safePath(strings.TrimPrefix(entry.Package, "./")) ||
			!testName.MatchString(entry.Test) || strings.TrimSpace(entry.Reason) == "" ||
			strings.ContainsAny(entry.Reason, "\r\n") || len(entry.Inputs) == 0 || seen[key] {
			return fmt.Errorf("invalid live-only entry %q", key)
		}
		seen[key] = true
		inputs := map[string]bool{}
		for _, input := range entry.Inputs {
			if !safePath(input) || inputs[input] {
				return fmt.Errorf("invalid live-only input %q", input)
			}
			inputs[input] = true
		}
	}
	return nil
}

func safePath(path string) bool {
	return path != "" && path != "." && !filepath.IsAbs(path) &&
		filepath.ToSlash(filepath.Clean(path)) == path && path != ".." &&
		!strings.HasPrefix(path, "../") && !strings.ContainsRune(path, '\\')
}

// Match returns the exact test entry. A subtest or a test in another package does not match.
func Match(entries []Entry, pkg, test string) (Entry, bool) {
	for _, entry := range entries {
		if entry.Package == pkg && entry.Test == test {
			return entry, true
		}
	}
	return Entry{}, false
}

// Snapshot stores content digests, paths, entry kinds, and permission bits.
type Snapshot map[string]string

// Capture hashes the named inputs. A caller must first authenticate the image and
// keep it sealed; an image snapshot alone does not establish image authority.
func Capture(ctx context.Context, root string, entries []Entry) (Snapshot, error) {
	if !filepath.IsAbs(root) || len(entries) == 0 {
		return nil, errors.New("live-only capture requires an absolute root and entries")
	}
	inputs := map[string]bool{}
	for _, entry := range entries {
		for _, path := range entry.Inputs {
			if !safePath(path) {
				return nil, fmt.Errorf("unsafe live-only input %q", path)
			}
			inputs[path] = true
		}
	}
	if len(inputs) == 0 {
		return nil, errors.New("live-only capture has no inputs")
	}
	paths := make([]string, 0, len(inputs))
	for path := range inputs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	result := Snapshot{}
	directories := map[string]os.FileInfo{}
	for _, path := range paths {
		if err := noSymlinkAncestors(root, path); err != nil {
			return nil, err
		}
		base := filepath.Join(root, path)
		err := filepath.WalkDir(base, func(current string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(root, current)
			if err != nil || !safePath(filepath.ToSlash(rel)) {
				return fmt.Errorf("invalid captured path %q", current)
			}
			info, err := os.Lstat(current)
			if err != nil {
				return err
			}
			if info.IsDir() {
				result[filepath.ToSlash(rel)] = fmt.Sprintf("dir:%o", info.Mode().Perm())
				directories[current] = info
				return nil
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("live-only input is not a regular file: %s", rel)
			}
			file, err := os.Open(current)
			if err != nil {
				return err
			}
			hash := sha256.New()
			opened, statErr := file.Stat()
			_, readErr := io.Copy(hash, file)
			after, afterErr := file.Stat()
			closeErr := file.Close()
			currentInfo, pathErr := os.Lstat(current)
			if statErr != nil || readErr != nil || afterErr != nil || closeErr != nil ||
				pathErr != nil || !sameFile(info, opened) || !sameFile(info, after) ||
				!sameFile(info, currentInfo) {
				return fmt.Errorf("live-only input changed while read: %s", rel)
			}
			result[filepath.ToSlash(rel)] = fmt.Sprintf("file:%o:%s", info.Mode().Perm(),
				hex.EncodeToString(hash.Sum(nil)))
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("capture %s: %w", path, err)
		}
	}
	for path, before := range directories {
		after, err := os.Lstat(path)
		if err != nil || !sameFile(before, after) {
			return nil, fmt.Errorf("live-only directory changed while read: %s", path)
		}
	}
	dropEmptyDirectories(result, inputs)
	return result, nil
}

// dropEmptyDirectories removes every directory that holds no file at any depth,
// except a named input. A sealed image carries files only, so such a directory
// exists in the live tree alone and says nothing about a test's inputs.
func dropEmptyDirectories(result Snapshot, inputs map[string]bool) {
	holdsFile := map[string]bool{}
	for path, value := range result {
		if !strings.HasPrefix(value, "file:") {
			continue
		}
		for dir := filepath.ToSlash(filepath.Dir(path)); dir != "." && !holdsFile[dir]; {
			holdsFile[dir] = true
			dir = filepath.ToSlash(filepath.Dir(dir))
		}
	}
	for path, value := range result {
		if strings.HasPrefix(value, "dir:") && !holdsFile[path] && !inputs[path] {
			delete(result, path)
		}
	}
}

func sameFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Mode() == b.Mode() &&
		a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func noSymlinkAncestors(root, path string) error {
	current := root
	for _, part := range strings.Split(filepath.FromSlash(path), string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("live-only input uses a symlink: %s", path)
		}
	}
	return nil
}

// Differences returns every path that differs from the image before or after the run.
func Differences(image, before, after Snapshot) ([]string, error) {
	if len(image) == 0 || len(before) == 0 || len(after) == 0 {
		return nil, errors.New("live-only comparison requires three nonempty snapshots")
	}
	paths := map[string]bool{}
	for _, snapshot := range []Snapshot{image, before, after} {
		for path := range snapshot {
			paths[path] = true
		}
	}
	var different []string
	for path := range paths {
		img, okImage := image[path]
		pre, okBefore := before[path]
		post, okAfter := after[path]
		if !okImage || !okBefore || !okAfter || img != pre || img != post {
			different = append(different, path)
		}
	}
	sort.Strings(different)
	return different, nil
}
