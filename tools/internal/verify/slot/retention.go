package slot

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// RetentionItem is one image, including images that cannot be removed.
type RetentionItem struct {
	ID        string
	Started   time.Time
	Bytes     uint64
	Protected bool
}

type RetentionLimits struct {
	Count int
	Bytes uint64
}

type RetentionPlan struct {
	Remove    []string
	Count     int
	Bytes     uint64
	OverLimit bool
}

// PlanRetention chooses the oldest unprotected images until both bounds hold.
// Protected images count against both bounds, even when they exceed them.
func PlanRetention(items []RetentionItem, limits RetentionLimits) (RetentionPlan, error) {
	var plan RetentionPlan
	if limits.Count < 1 || limits.Bytes == 0 {
		return plan, errors.New("retention count and size bounds must be positive")
	}
	ordered := append([]RetentionItem(nil), items...)
	seen := make(map[string]bool, len(ordered))
	for _, item := range ordered {
		if item.ID == "" || seen[item.ID] || item.Bytes > math.MaxUint64-plan.Bytes {
			return plan, errors.New("invalid retention inventory")
		}
		seen[item.ID] = true
		plan.Bytes += item.Bytes
	}
	plan.Count = len(ordered)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Started.Equal(ordered[j].Started) {
			return ordered[i].ID < ordered[j].ID
		}
		return ordered[i].Started.Before(ordered[j].Started)
	})
	for _, item := range ordered {
		if plan.Count <= limits.Count && plan.Bytes <= limits.Bytes {
			break
		}
		if item.Protected {
			continue
		}
		plan.Remove = append(plan.Remove, item.ID)
		plan.Count--
		plan.Bytes -= item.Bytes
	}
	plan.OverLimit = plan.Count > limits.Count || plan.Bytes > limits.Bytes
	return plan, nil
}

// AllocatedBytes sums the blocks reported for each entry. Shared Btrfs extents
// count for each image; filesystem metadata is not included in the byte bound.
func AllocatedBytes(ctx context.Context, root string) (uint64, error) {
	return allocatedBytes(ctx, root, nil)
}

// AllocatedBytesExcept excludes the named scratch roots and their contents.
// The caller must account for those roots separately.
func AllocatedBytesExcept(ctx context.Context, root string, scratch []string) (uint64, error) {
	excluded := make(map[string]bool, len(scratch))
	for _, name := range scratch {
		if !safe(name) || excluded[name] {
			return 0, fmt.Errorf("invalid excluded scratch path %q", name)
		}
		excluded[name] = true
	}
	return allocatedBytes(ctx, root, excluded)
}

func allocatedBytes(ctx context.Context, root string, excluded map[string]bool) (uint64, error) {
	var total uint64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if excluded[rel] {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Blocks < 0 || uint64(stat.Blocks) > (math.MaxUint64-total)/512 {
			return errors.New("image size cannot be measured safely")
		}
		total += uint64(stat.Blocks) * 512
		return nil
	})
	return total, err
}

// RetainedIdentity requires the path itself to be a Btrfs subvolume root.
func RetainedIdentity(ctx context.Context, path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", errors.New("retained image path must be absolute and clean")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return "", errors.Join(errors.New("retained image path is not canonical"), err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || stat.Ino != 256 {
		return "", errors.New("retained image is not a subvolume root")
	}
	if isBtrfs, err := IsBtrfs(path); err != nil || !isBtrfs {
		return "", errors.Join(errors.New("retained image is not on Btrfs"), err)
	}
	return Identity(ctx, path)
}

// ValidateRetainedCleanup checks the recorded root and every scratch path.
func ValidateRetainedCleanup(ctx context.Context, path, identity string, scratch []string) error {
	actual, err := RetainedIdentity(ctx, path)
	if err != nil || identity == "" || actual != identity {
		return errors.Join(errors.New("retained image identity changed"), err)
	}
	seen := map[string]bool{}
	for _, name := range scratch {
		if !safe(name) || seen[name] {
			return fmt.Errorf("unsafe retained scratch path %q", name)
		}
		for existing := range seen {
			if strings.HasPrefix(name, existing+string(filepath.Separator)) ||
				strings.HasPrefix(existing, name+string(filepath.Separator)) {
				return fmt.Errorf("nested retained scratch path %q", name)
			}
		}
		seen[name] = true
		current := path
		parts := strings.Split(name, string(filepath.Separator))
		for i, part := range parts {
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if errors.Is(err, os.ErrNotExist) {
				break // A previous interrupted cleanup may have removed it.
			}
			if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return errors.Join(fmt.Errorf("unsafe retained scratch path %q", name), err)
			}
			if i == len(parts)-1 {
				if _, err := RetainedIdentity(ctx, current); err != nil {
					return fmt.Errorf("invalid scratch subvolume %q: %w", name, err)
				}
			}
		}
	}
	return nil
}

// CleanupRetained uses the normal Btrfs cleanup only for the recorded root.
// Scratch paths must remain nested subvolume roots and cannot traverse links.
func CleanupRetained(ctx context.Context, path, identity string, scratch []string) error {
	return cleanupRetained(ctx, path, identity, scratch, os.RemoveAll)
}

func cleanupRetained(ctx context.Context, path, identity string, scratch []string,
	removeAll func(string) error) error {
	if err := ValidateRetainedCleanup(ctx, path, identity, scratch); err != nil {
		return err
	}
	if err := makeRetainedTreeWritable(ctx, path, true); err != nil {
		return err
	}
	manifest := filepath.Join(path, manifestPath)
	current := path
	parts := strings.Split(manifestPath, string(filepath.Separator))
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return Cleanup(ctx, path, scratch)
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 ||
			(i < len(parts)-1 && !info.IsDir()) ||
			(i == len(parts)-1 && !info.Mode().IsRegular()) {
			return errors.Join(errors.New("retained manifest path is unsafe"), err)
		}
	}
	for _, sub := range scratch {
		p := filepath.Join(path, sub)
		if strings.HasPrefix(manifest, p+string(filepath.Separator)) {
			continue
		}
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if err := emptyPreserving(ctx, p, "", removeAll); err != nil {
			return err
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	if err := emptyPreserving(ctx, path, manifestPath, removeAll); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Remove(manifest); err != nil {
		return err
	}
	for dir := filepath.Dir(manifest); dir != path; dir = filepath.Dir(dir) {
		if err := os.Remove(dir); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

// emptyPreserving leaves the named file and its ancestors until every other entry is gone.
func emptyPreserving(ctx context.Context, root, keep string, removeAll func(string) error) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		path := filepath.Join(root, name)
		if keep == name {
			continue
		}
		if strings.HasPrefix(keep, name+string(filepath.Separator)) {
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				return errors.New("retained manifest parent is unsafe")
			}
			if err := emptyPreserving(ctx, path, strings.TrimPrefix(keep,
				name+string(filepath.Separator)), removeAll); err != nil {
				return err
			}
		} else if err := removeAll(path); err != nil {
			return err
		}
	}
	return nil
}

// CleanupRetainedDirectory removes a recorded work directory without following
// links. Any unexpected subvolume protects the whole directory.
func CleanupRetainedDirectory(ctx context.Context, parent, path string,
	device, inode uint64) error {
	if !filepath.IsAbs(parent) || filepath.Clean(parent) != parent || filepath.Dir(path) != parent {
		return errors.New("retained directory has an unsafe parent")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return errors.Join(errors.New("retained directory path is not canonical"), err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.Join(errors.New("retained work path is not a directory"), err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || uint64(stat.Dev) != device || stat.Ino != inode || stat.Ino == 256 {
		return errors.New("retained directory identity changed")
	}
	if err := makeRetainedTreeWritable(ctx, path, false); err != nil {
		return err
	}
	return os.RemoveAll(path)
}

func makeRetainedTreeWritable(ctx context.Context, path string, allowSubvolumes bool) error {
	// Scratch may itself contain read-only subvolumes, such as a copied module
	// cache. Make each subvolume writable before entering it. WalkDir does not
	// follow symlinks and visits a directory before reading its children.
	return filepath.WalkDir(path, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return errors.New("retained directory identity is unavailable")
		}
		if stat.Ino == 256 {
			if !allowSubvolumes {
				return fmt.Errorf("unrecorded subvolume protects %s", current)
			}
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil || resolved != current {
				return errors.Join(errors.New("retained subvolume path is not canonical"), err)
			}
			if err := btrfs(ctx, "property", "set", "-ts", current, "ro", "false"); err != nil {
				return err
			}
		}
		return os.Chmod(current, info.Mode().Perm()|0o700)
	})
}
