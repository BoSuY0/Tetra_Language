package compose

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/slot"
)

// SnapshotCapture preserves the entire base, including its Git view, and
// produces a quick identity after applying the hook. It does not make a full
// check or release identity. On failure it leaves the destination for review.
func SnapshotCapture(m slot.Manifest, checks ...slot.MetadataHeadroomCheck) Capture {
	return snapshotCapture(m, nil, false, checks)
}

// SnapshotCaptureWithCandidates binds the known green and overlay candidates.
// The caller must supply every path changed by its pre-seal hook.
func SnapshotCaptureWithCandidates(m slot.Manifest, candidates []string,
	checks ...slot.MetadataHeadroomCheck) Capture {
	return snapshotCapture(m, append([]string{}, candidates...), true, checks)
}

func snapshotCapture(m slot.Manifest, candidates []string, useCandidates bool,
	checks []slot.MetadataHeadroomCheck) Capture {
	return func(ctx context.Context, base, dest string, hook verify.PreSeal) (slot.Image, error) {
		var image slot.Image
		check, err := metadataCheck(checks)
		if err != nil {
			return image, err
		}
		scratch, err := validateScratch(m)
		if err != nil {
			return image, err
		}
		cmd := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", base, "ro")
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != "ro=true" {
			return image, fmt.Errorf("base is not a read-only Btrfs subvolume")
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return image, err
		}
		if err := slot.CheckMetadataHeadroom(ctx, filepath.Dir(dest), check); err != nil {
			return image, err
		}
		if err := btrfs(ctx, "subvolume", "snapshot", base, dest); err != nil {
			return image, err
		}
		image.Created = true
		err = recreateScratch(ctx, base, dest, scratch, m.WritableInputExceptions, check)
		if err != nil {
			return image, err
		}
		if hook != nil {
			if err := hook.Prepare(ctx, dest); err != nil {
				return image, err
			}
		}
		if err := btrfs(ctx, "property", "set", "-ts", dest, "ro", "true"); err != nil {
			return image, err
		}
		if useCandidates {
			image, err = slot.IdentifySealedQuick(ctx, dest, m, candidates)
		} else {
			image, err = slot.CaptureLive(ctx, dest, m)
		}
		image.Created, image.Sealed = true, true
		return image, err
	}
}

func validateScratch(m slot.Manifest) ([]string, error) {
	scratch := append([]string(nil), m.Scratch...)
	sort.Strings(scratch)
	for i, path := range scratch {
		if path == "" || path == "." || filepath.IsAbs(path) || filepath.Clean(path) != path ||
			path == ".." || strings.HasPrefix(path, "../") ||
			(i > 0 && (path == scratch[i-1] || strings.HasPrefix(path, scratch[i-1]+"/"))) {
			return nil, fmt.Errorf("invalid or nested scratch path: %s", path)
		}
	}
	for _, path := range m.WritableInputExceptions {
		inside := false
		for _, sub := range scratch {
			inside = inside || strings.HasPrefix(path, sub+"/")
		}
		if !inside || filepath.Clean(path) != path || filepath.IsAbs(path) {
			return nil, fmt.Errorf("invalid writable input exception: %s", path)
		}
	}
	return scratch, nil
}

func metadataCheck(checks []slot.MetadataHeadroomCheck) (slot.MetadataHeadroomCheck, error) {
	if len(checks) > 1 {
		return nil, fmt.Errorf("only one metadata headroom check is allowed")
	}
	if len(checks) == 1 {
		return checks[0], nil
	}
	return nil, nil
}

func recreateScratch(ctx context.Context, source, dest string, scratch, exceptions []string,
	check slot.MetadataHeadroomCheck) error {
	for _, path := range scratch {
		if _, err := parent(dest, path, true); err != nil {
			return err
		}
		if err := slot.CheckMetadataHeadroom(ctx, dest, check); err != nil {
			return err
		}
		stub := filepath.Join(dest, path)
		if info, err := os.Lstat(stub); err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("scratch placeholder is not a directory: %s", path)
			}
			if err := os.Remove(stub); err != nil {
				return fmt.Errorf("scratch placeholder is not empty: %w", err)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := btrfs(ctx, "subvolume", "create", stub); err != nil {
			return err
		}
	}
	for _, path := range exceptions {
		if err := copyOwned(source, dest, path); err != nil {
			return err
		}
	}
	return nil
}
