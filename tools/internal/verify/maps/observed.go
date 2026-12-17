package maps

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
)

// captureObservedInputs is a fingerprint operation, not an attestation that
// the path list is complete or that the underlying files are immutable.
func captureObservedInputs(items map[string]string, root string, env map[string]string,
	observation Observation) error {
	if !filepath.IsAbs(observation.RecordedRoot) {
		return fmt.Errorf("observed inputs require an absolute recorded root")
	}
	excluded := append([]string(nil), observation.ExcludedRoots...)
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOROOT"} {
		excluded = append(excluded, env[name])
	}
	for _, input := range observation.ObservedInputs {
		if !filepath.IsAbs(input.Path) || filepath.Clean(input.Path) != input.Path {
			return fmt.Errorf("invalid observed path %q", input.Path)
		}
		if ExcludedPath(observation.RecordedRoot, input.Path, excluded) {
			continue
		}
		if input.Ignored {
			if !ignoredObservedPath(input.Path) {
				return fmt.Errorf("ignored input is not a system path or character device: %s", input.Path)
			}
			continue
		}
		switch input.Operation {
		case "lookup", "open", "read", "listing", "execute", "symlink":
		case "write", "open-write":
			continue
		default:
			return fmt.Errorf("unknown observed operation %q", input.Operation)
		}
		if input.Errno != 0 && input.Errno != int(syscall.ENOENT) && input.Errno != int(syscall.ENOTDIR) {
			return fmt.Errorf("cannot recheck observed errno %d for %s", input.Errno, input.Path)
		}
		path := input.Path
		keyPath := "external:" + path
		rel, err := filepath.Rel(observation.RecordedRoot, path)
		if err == nil && (rel == "." || safeRelative(rel)) {
			path = filepath.Join(root, rel)
			keyPath = "image:" + rel
		}
		if input.Operation == "symlink" {
			info, err := os.Lstat(path)
			if err != nil || input.Errno != 0 || info.Mode()&os.ModeSymlink == 0 {
				return fmt.Errorf("observed symlink changed: %s", path)
			}
			value, err := SnapshotObserved(path, input.Operation, input.Errno)
			if err != nil {
				return err
			}
			items["syscall:symlink:0:"+keyPath] = hash([]byte(value))
			continue
		}
		resolved, links, state, err := resolveObservedPath(root, path, excluded)
		if err != nil {
			return err
		}
		value := state
		if state == "present" {
			value, err = observedValue(resolved, input.Operation)
			if err != nil {
				return err
			}
		}
		key := fmt.Sprintf("syscall:%s:%d:%s", input.Operation, input.Errno, keyPath)
		items[key] = hash([]byte(links + "\n" + value))
	}
	return nil
}

func ignoredObservedPath(path string) bool {
	if ExcludedPath("", path, nil) {
		return true
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// EnvironmentExcludedRoots resolves the Go cache and toolchain roots for a job.
func EnvironmentExcludedRoots(env map[string]string, toolchainRoot string) []string {
	home := env["HOME"]
	goCache := env["GOCACHE"]
	if goCache == "" {
		cacheHome := env["XDG_CACHE_HOME"]
		if cacheHome == "" && filepath.IsAbs(home) {
			cacheHome = filepath.Join(home, ".cache")
		}
		if filepath.IsAbs(cacheHome) {
			goCache = filepath.Join(cacheHome, "go-build")
		}
	}
	moduleCache := env["GOMODCACHE"]
	if moduleCache == "" {
		goPath := env["GOPATH"]
		if goPath == "" && filepath.IsAbs(home) {
			goPath = filepath.Join(home, "go")
		}
		paths := filepath.SplitList(goPath)
		if len(paths) != 0 && filepath.IsAbs(paths[0]) {
			moduleCache = filepath.Join(paths[0], "pkg", "mod")
		}
	}
	goRoot := env["GOROOT"]
	if goRoot == "" {
		goRoot = toolchainRoot
	}
	var roots []string
	seen := make(map[string]bool)
	for _, path := range []string{goCache, moduleCache, goRoot} {
		if filepath.IsAbs(path) && filepath.Clean(path) == path && path != "/" && !seen[path] {
			seen[path] = true
			roots = append(roots, path)
		}
	}
	return roots
}

// ExcludedPath identifies paths whose content is not an input to a recorded test.
func ExcludedPath(root, path string, extra []string) bool {
	// /dev/shm is a normal writable filesystem, not a device or process view.
	if (path == "/dev" || strings.HasPrefix(path, "/dev/")) &&
		path != "/dev/shm" && !strings.HasPrefix(path, "/dev/shm/") {
		return true
	}
	prefixes := []string{"/proc", "/sys"}
	if filepath.IsAbs(root) {
		prefixes = append(prefixes, filepath.Join(root, ".cache"), filepath.Join(root, ".tetra_cache"))
	}
	prefixes = append(prefixes, extra...)
	for _, prefix := range prefixes {
		if !filepath.IsAbs(prefix) || filepath.Clean(prefix) != prefix || prefix == "/" {
			continue
		}
		if path == prefix || strings.HasPrefix(path, prefix+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func resolveObservedPath(root, path string, excluded []string) (string, string, string, error) {
	queue := strings.Split(path, string(filepath.Separator))
	current := string(filepath.Separator)
	var links strings.Builder
	linkCount := 0
	for len(queue) > 0 {
		part := queue[0]
		queue = queue[1:]
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			current = filepath.Dir(current)
			continue
		}
		current = filepath.Join(current, part)
		// /dev itself is excluded, but it is also the parent of ordinary
		// shared-memory files. Check the next component before pruning it.
		if current == "/dev" && len(queue) > 0 && queue[0] == "shm" {
			continue
		}
		if ExcludedPath(root, current, excluded) {
			return "", links.String(), "excluded", nil
		}
		within, err := filepath.Rel(root, current)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return "", links.String(), "missing", nil
		}
		if errors.Is(err, syscall.ENOTDIR) {
			return "", links.String(), "not-directory", nil
		}
		if err != nil {
			return "", "", "", fmt.Errorf("inspect observed path %s: %w", path, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if len(queue) != 0 && !info.IsDir() {
				return "", links.String(), "not-directory", nil
			}
			continue
		}
		linkCount++
		if linkCount > 40 {
			return "", "", "", fmt.Errorf("too many symlinks in observed path %s", path)
		}
		target, err := os.Readlink(current)
		if err != nil {
			return "", "", "", err
		}
		linkName := current
		if err == nil && safeRelative(within) {
			linkName = "image:" + within
		}
		fmt.Fprintf(&links, "%q:%q\n", linkName, target)
		if filepath.IsAbs(target) {
			current = string(filepath.Separator)
		} else {
			current = filepath.Dir(current)
		}
		queue = append(strings.Split(target, string(filepath.Separator)), queue...)
	}
	return current, links.String(), "present", nil
}

func observedValue(path, operation string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	switch operation {
	case "lookup":
		return observedMetadata(info), nil
	case "listing":
		if !info.IsDir() {
			return "not-directory:" + observedMetadata(info), nil
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return "", err
		}
		var content strings.Builder
		for _, entry := range entries {
			child, err := entry.Info()
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&content, "%q:%d\n", entry.Name(), child.Mode().Type())
		}
		return "directory:" + hash([]byte(content.String())), nil
	default:
		if info.IsDir() {
			return fmt.Sprintf("directory:%d", info.Mode()), nil
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("observed input is not a regular file: %s", path)
		}
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer file.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, file); err != nil {
			return "", err
		}
		return fmt.Sprintf("file:%d:%x", info.Mode(), digest.Sum(nil)), nil
	}
}

// SnapshotObserved captures a syscall input while the tracee is stopped.
type pathSnapshot struct {
	Lookup       string `json:"lookup"`
	Open         string `json:"open"`
	Listing      string `json:"listing"`
	ListingError string `json:"listing_error,omitempty"`
}

func SnapshotObserved(path, operation string, errno int) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", fmt.Errorf("invalid observed path %q", path)
	}
	if errno != 0 && errno != int(syscall.ENOENT) && errno != int(syscall.ENOTDIR) {
		return "", fmt.Errorf("cannot snapshot errno %d for %s", errno, path)
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		if errno == 0 {
			return "", fmt.Errorf("observed path disappeared: %s", path)
		}
		return "missing", nil
	}
	if errors.Is(err, syscall.ENOTDIR) {
		if errno == 0 {
			return "", fmt.Errorf("observed path is not a directory: %s", path)
		}
		return "not-directory", nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect observed input %s: %w", path, err)
	}
	if errno != 0 {
		return "", fmt.Errorf("observed path changed after errno %d: %s", errno, path)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return "", fmt.Errorf("read observed symlink %s: %w", path, err)
		}
		return "symlink:" + observedMetadata(info) + ":" + target, nil
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return observedMetadata(info), nil
	}
	snapshot := pathSnapshot{Lookup: observedMetadata(info)}
	snapshot.Open, err = observedValue(path, "open")
	if err != nil {
		return "", fmt.Errorf("snapshot observed input %s: %w", path, err)
	}
	if info.IsDir() {
		snapshot.Listing, err = observedValue(path, "listing")
		if err != nil {
			if operation == "listing" {
				return "", fmt.Errorf("snapshot observed input %s: %w", path, err)
			}
			// A lookup or open does not observe the directory's entries. Keep
			// the error in case a later operation does list this same path.
			snapshot.ListingError = err.Error()
		}
	}
	raw, err := json.Marshal(snapshot)
	return string(raw), err
}

// SnapshotExecutable reuses a digest read from the executing inode.
func SnapshotExecutable(path string, executable os.FileInfo, digest string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || executable == nil || !info.Mode().IsRegular() ||
		!os.SameFile(info, executable) || info.Mode() != executable.Mode() ||
		info.Size() != executable.Size() {
		return "", fmt.Errorf("executing file differs from its path: %s", path)
	}
	if len(digest) != 64 || strings.ToLower(digest) != digest {
		return "", errors.New("invalid executable snapshot digest")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", errors.New("invalid executable snapshot digest")
	}
	value := pathSnapshot{Lookup: observedMetadata(info),
		Open: fmt.Sprintf("file:%d:%s", info.Mode(), digest)}
	raw, err := json.Marshal(value)
	return string(raw), err
}

func snapshotValue(snapshot, operation string) string {
	var value pathSnapshot
	if strictjson.DecodeExtensible([]byte(snapshot), &value, strictjson.UnlimitedLimits()) != nil {
		return snapshot
	}
	switch operation {
	case "lookup":
		return value.Lookup
	case "listing":
		return value.Listing
	default:
		return value.Open
	}
}

// CheckMutableInputs verifies snapshots outside the sealed image and excluded roots.
func CheckMutableInputs(root string, inputs []ObservedInput, excluded ...string) error {
	checked := make(map[string]string)
	errorsByPath := make(map[string]int)
	for _, input := range inputs {
		if input.Ignored || ExcludedPath(root, input.Path, excluded) ||
			input.Operation == "write" || input.Operation == "open-write" {
			continue
		}
		rel, err := filepath.Rel(root, input.Path)
		if err == nil && (rel == "." || safeRelative(rel)) {
			continue
		}
		if input.Snapshot == "" {
			return fmt.Errorf("mutable input has no snapshot: %s", input.Path)
		}
		if input.Operation == "listing" {
			var initial pathSnapshot
			if strictjson.DecodeExtensible([]byte(input.Snapshot), &initial,
				strictjson.UnlimitedLimits()) == nil &&
				initial.ListingError != "" {
				return fmt.Errorf("cannot snapshot directory listing %s: %s",
					input.Path, initial.ListingError)
			}
		}
		current, ok := checked[input.Path]
		if ok {
			if errorsByPath[input.Path] != input.Errno {
				return fmt.Errorf("mutable input has inconsistent snapshots: %s", input.Path)
			}
		} else {
			current, err = SnapshotObserved(input.Path, input.Operation, input.Errno)
			if err != nil {
				return err
			}
			checked[input.Path] = current
			errorsByPath[input.Path] = input.Errno
		}
		if snapshotValue(current, input.Operation) != snapshotValue(input.Snapshot, input.Operation) {
			return fmt.Errorf("mutable input changed during the test: %s", input.Path)
		}
	}
	return nil
}

func observedMetadata(info os.FileInfo) string {
	if info.IsDir() {
		return fmt.Sprintf("mode:%d", info.Mode())
	}
	return fmt.Sprintf("mode:%d:size:%d", info.Mode(), info.Size())
}
