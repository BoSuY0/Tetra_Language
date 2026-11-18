package compose

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

// Capture creates a new sealed image from base and invokes hook before sealing.
// It must preserve unowned files, including the green image's private Git view.
// The caller owns the destination and its cleanup.
type Capture func(ctx context.Context, base, dest string, hook verify.PreSeal) (slot.Image, error)

type Request struct {
	GreenPath, GreenRun string
	OwnPath, OwnRun     string
	Destination         string
	Paths               []string
	Manifest            slot.Manifest
}

// Compose requires the caller to identify the last green run. Both source
// images must still exist and match their complete receipts. Quick identities
// retain the limitations of the core runner. A composed image is not a pass.
func Compose(ctx context.Context, req Request, capture Capture) (slot.Image, error) {
	var empty slot.Image
	if req.Destination == "" || len(req.Paths) == 0 {
		return empty, fmt.Errorf("destination and owned paths are required")
	}
	if capture == nil {
		capture = SnapshotCapture(req.Manifest)
	}
	releaseGreen, err := Pin(req.GreenPath)
	if err != nil {
		return empty, err
	}
	defer releaseGreen()
	releaseOwn, err := Pin(req.OwnPath)
	if err != nil {
		return empty, err
	}
	defer releaseOwn()
	if _, err := os.Lstat(req.Destination); err == nil {
		return empty, fmt.Errorf("destination already exists")
	} else if !os.IsNotExist(err) {
		return empty, err
	}
	green, err := ledger.ReadReceipt(req.GreenRun)
	if err != nil {
		return empty, fmt.Errorf("green receipt: %w", err)
	}
	if green.Status != "passed" {
		return empty, fmt.Errorf("green receipt did not pass")
	}
	own, err := ledger.ReadReceipt(req.OwnRun)
	if err != nil {
		return empty, fmt.Errorf("owned image receipt: %w", err)
	}
	paths, err := validatePaths(req.Paths, req.Manifest.Scratch)
	if err != nil {
		return empty, err
	}
	if err := VerifyImage(ctx, req.GreenPath, green, req.Manifest); err != nil {
		return empty, fmt.Errorf("green image: %w", err)
	}
	if err := VerifyImage(ctx, req.OwnPath, own, req.Manifest); err != nil {
		return empty, fmt.Errorf("owned image: %w", err)
	}
	image, err := capture(ctx, req.GreenPath, req.Destination,
		overlay{source: req.OwnPath, paths: paths})
	if err != nil {
		return empty, fmt.Errorf("composed capture incomplete: %w", err)
	}
	// Detect omitted or added inputs in the core capture, independently of Git.
	if err := compareImages(ctx, req.GreenPath, req.OwnPath, req.Destination,
		paths, req.Manifest.Scratch); err != nil {
		return empty, fmt.Errorf("composed capture incomplete: %w", err)
	}
	for key, state := range green.Exceptions {
		if image.Exceptions[key] != state {
			return empty, fmt.Errorf("composed capture changed writable input %s", key)
		}
	}
	composed := ledger.Receipt{Image: image.Digest, GitTree: image.GitTree,
		Exceptions: image.Exceptions}
	if image.QuickCandidates != nil {
		candidates := append([]string{}, image.QuickCandidates...)
		composed.QuickCandidates = &candidates
	}
	if err := VerifyImage(ctx, req.Destination, composed, req.Manifest); err != nil {
		return empty, fmt.Errorf("composed image: %w", err)
	}
	if err := slot.CheckExceptions(req.GreenPath, green.Exceptions); err != nil {
		return empty, err
	}
	if err := slot.CheckExceptions(req.OwnPath, own.Exceptions); err != nil {
		return empty, err
	}
	return image, nil
}

func validatePaths(input, scratch []string) ([]string, error) {
	paths := append([]string(nil), input...)
	sort.Strings(paths)
	for i, path := range paths {
		if path == "" || path == "." || path == ".." || filepath.IsAbs(path) ||
			filepath.Clean(path) != path || strings.HasPrefix(path, "../") {
			return nil, fmt.Errorf("invalid owned path %q", path)
		}
		for _, part := range strings.Split(filepath.ToSlash(path), "/") {
			if part == ".git" {
				return nil, fmt.Errorf("owned path enters Git metadata: %s", path)
			}
		}
		for _, name := range scratch {
			if path == name || strings.HasPrefix(path, name+"/") {
				return nil, fmt.Errorf("owned path enters writable scratch: %s", path)
			}
		}
		if i > 0 && (path == paths[i-1] || strings.HasPrefix(path, paths[i-1]+"/")) {
			return nil, fmt.Errorf("duplicate or nested owned path: %s", path)
		}
	}
	return paths, nil
}

type overlay struct {
	source string
	paths  []string
}

func (o overlay) Prepare(ctx context.Context, dest string) error {
	for _, path := range o.paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := copyOwned(o.source, dest, path); err != nil {
			return fmt.Errorf("owned path %s: %w", path, err)
		}
	}
	return nil
}

// parent checks every ancestor without following symlinks. A missing source
// parent denotes a deletion; a missing destination parent can be created.
func parent(root, path string, create bool) (bool, error) {
	parts := strings.Split(filepath.Dir(path), string(filepath.Separator))
	current := root
	for _, part := range parts {
		if part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			if !create {
				return false, nil
			}
			if err := os.Mkdir(current, 0o755); err != nil {
				return false, err
			}
			continue
		}
		if err != nil {
			return false, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("unsafe parent %s", current)
		}
	}
	return true, nil
}

func copyOwned(source, dest, path string) error {
	exists, err := parent(source, path, false)
	if err != nil {
		return err
	}
	var info fs.FileInfo
	if exists {
		info, err = os.Lstat(filepath.Join(source, path))
		if os.IsNotExist(err) {
			info, err = nil, nil
		}
		if err != nil {
			return err
		}
	}
	if info != nil && !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("only files, symlinks and deletions are supported")
	}
	hasParent, err := parent(dest, path, info != nil)
	if err != nil {
		return err
	}
	if !hasParent {
		return nil
	}
	target := filepath.Join(dest, path)
	if existing, err := os.Lstat(target); err == nil && existing.IsDir() {
		return fmt.Errorf("refusing to replace a directory")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if info == nil {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(filepath.Join(source, path))
		if err != nil {
			return err
		}
		resolved := filepath.Clean(filepath.Join(filepath.Dir(path), link))
		if filepath.IsAbs(link) || resolved == ".." || strings.HasPrefix(resolved, "../") {
			return fmt.Errorf("symlink escapes the image")
		}
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
		return os.Symlink(link, target)
	}
	in, err := os.Open(filepath.Join(source, path))
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(target), ".verify-own-*")
	if err != nil {
		return err
	}
	tmp := out.Name()
	defer os.Remove(tmp)
	if _, err = io.Copy(out, in); err == nil {
		err = out.Chmod(info.Mode())
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chtimes(tmp, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
