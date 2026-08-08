package surface2buildmanifest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxElectronSourceFiles = 4096
const maxElectronSourceBytes = 64 << 20

// CollectElectronSourceUnits hashes the complete application tree consumed by
// the trusted Electron producer. Runtime/package bytes are bound separately by
// the raw performance package identity.
func CollectElectronSourceUnits(root string) ([]SourceUnit, string, error) {
	root = filepath.Clean(root)
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return nil, "", fmt.Errorf("inspect Electron app root: %w", err)
	}
	if !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return nil, "", errors.New("Electron app root is not a regular directory")
	}
	units := make([]SourceUnit, 0, 16)
	var totalBytes int64
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("Electron app source contains symlink: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 {
			return fmt.Errorf("Electron app source is not a non-empty regular file: %s", path)
		}
		if len(units) >= maxElectronSourceFiles || info.Size() > maxElectronSourceBytes-totalBytes {
			return errors.New("Electron app source closure exceeds bounded limits")
		}
		relative, err := filepath.Rel(root, path)
		if err != nil || relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return errors.New("Electron app source escapes its root")
		}
		sha, err := fileSHA256(path)
		if err != nil {
			return err
		}
		units = append(units, SourceUnit{Module: "electron-app/" + filepath.ToSlash(relative), SHA256: sha})
		totalBytes += info.Size()
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if len(units) == 0 {
		return nil, "", errors.New("Electron app source closure is empty")
	}
	sort.Slice(units, func(i, j int) bool { return units[i].Module < units[j].Module })
	closureSHA, err := SourceClosureSHA256(units)
	if err != nil {
		return nil, "", err
	}
	return units, closureSHA, nil
}
