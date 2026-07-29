package surface2electron

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const maxRuntimeArchiveBytes = 512 << 20
const maxRuntimeFiles = 256
const maxAppBytes = 64 << 20
const maxAppFiles = 4096
const maxFontBytes = 8 << 20

type PackageSpec struct {
	Archive   string
	AppRoot   string
	Font      string
	OutputDir string
}

type PackageResult struct {
	Executable string
	AppRoot    string
	FileCount  int
	Bytes      uint64
}

func BuildPackage(spec PackageSpec) (PackageResult, error) {
	if strings.TrimSpace(spec.Archive) == "" || strings.TrimSpace(spec.AppRoot) == "" || strings.TrimSpace(spec.Font) == "" || strings.TrimSpace(spec.OutputDir) == "" {
		return PackageResult{}, errors.New("incomplete Electron package specification")
	}
	output, err := filepath.Abs(spec.OutputDir)
	if err != nil {
		return PackageResult{}, err
	}
	if _, err := os.Lstat(output); err == nil || !os.IsNotExist(err) {
		return PackageResult{}, errors.New("Electron package output already exists")
	}
	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return PackageResult{}, err
	}
	temp, err := os.MkdirTemp(parent, ".surface2-electron-package-*")
	if err != nil {
		return PackageResult{}, err
	}
	defer os.RemoveAll(temp)
	if err := extractRuntime(spec.Archive, temp); err != nil {
		return PackageResult{}, err
	}
	appOutput := filepath.Join(temp, "resources", "app")
	if err := copyAppTree(spec.AppRoot, appOutput); err != nil {
		return PackageResult{}, err
	}
	if err := copyRegularFile(spec.Font, filepath.Join(appOutput, "NotoSans-UI.ttf"), maxFontBytes, 0o644); err != nil {
		return PackageResult{}, fmt.Errorf("copy pinned Electron font: %w", err)
	}
	fileCount, bytes, err := treeIdentity(temp)
	if err != nil {
		return PackageResult{}, err
	}
	if err := os.Rename(temp, output); err != nil {
		return PackageResult{}, err
	}
	return PackageResult{Executable: filepath.Join(output, "electron"), AppRoot: filepath.Join(output, "resources", "app"), FileCount: fileCount, Bytes: bytes}, nil
}

func extractRuntime(path, output string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > maxRuntimeArchiveBytes {
		return errors.New("Electron runtime archive is not a bounded regular file")
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) == 0 || len(archive.File) > maxRuntimeFiles {
		return errors.New("Electron runtime archive file count exceeds bounds")
	}
	var total uint64
	seen := make(map[string]struct{}, len(archive.File))
	for _, entry := range archive.File {
		relative, err := safeRelative(entry.Name)
		if err != nil {
			return err
		}
		if _, duplicate := seen[relative]; duplicate {
			return errors.New("Electron runtime archive contains duplicate path")
		}
		seen[relative] = struct{}{}
		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !mode.IsDir()) {
			return errors.New("Electron runtime archive contains unsupported entry")
		}
		if mode.IsDir() {
			if err := os.MkdirAll(filepath.Join(output, relative), 0o755); err != nil {
				return err
			}
			continue
		}
		if entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > maxRuntimeArchiveBytes-total {
			return errors.New("Electron runtime archive expanded bytes exceed bounds")
		}
		total += entry.UncompressedSize64
		if err := extractEntry(entry, filepath.Join(output, relative)); err != nil {
			return err
		}
	}
	for _, required := range []string{"electron", "LICENSE", "version", "icudtl.dat", "resources/default_app.asar"} {
		if _, ok := seen[required]; !ok {
			return fmt.Errorf("Electron runtime archive lacks %s", required)
		}
	}
	return nil
}

func extractEntry(entry *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	mode := os.FileMode(0o644)
	if entry.Mode()&0o111 != 0 {
		mode = 0o755
	}
	destination, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(destination, io.LimitReader(source, int64(entry.UncompressedSize64)+1))
	closeErr := destination.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != int64(entry.UncompressedSize64) {
		return errors.New("Electron runtime entry size mismatch")
	}
	return nil
}

func copyAppTree(root, output string) error {
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("Electron app source is not a regular directory")
	}
	count := 0
	var total int64
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("Electron app source contains symlink")
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(output, relative), 0o755)
		}
		entryInfo, err := entry.Info()
		if err != nil || !entryInfo.Mode().IsRegular() || entryInfo.Size() <= 0 {
			return errors.New("Electron app source contains invalid file")
		}
		if count >= maxAppFiles || entryInfo.Size() > maxAppBytes-total {
			return errors.New("Electron app source exceeds bounded limits")
		}
		if filepath.ToSlash(relative) == "NotoSans-UI.ttf" {
			return errors.New("Electron app source shadows the pinned font")
		}
		count++
		total += entryInfo.Size()
		return copyRegularFile(path, filepath.Join(output, relative), maxAppBytes, 0o644)
	})
	if err != nil {
		return err
	}
	for _, required := range []string{"main.js", "index.html", "styles.css", "package.json"} {
		info, err := os.Lstat(filepath.Join(output, required))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("Electron app source lacks %s", required)
		}
	}
	return nil
}

func copyRegularFile(sourcePath, target string, limit int64, mode os.FileMode) error {
	info, err := os.Lstat(sourcePath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > limit {
		return errors.New("source is not a bounded regular file")
	}
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, raw, mode)
}

func safeRelative(value string) (string, error) {
	if value == "" || strings.ContainsRune(value, 0) || strings.Contains(value, "\\") || strings.HasPrefix(value, "/") {
		return "", errors.New("Electron archive path is unsafe")
	}
	clean := filepath.Clean(filepath.FromSlash(value))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("Electron archive path escapes output")
	}
	return clean, nil
}

func treeIdentity(root string) (int, uint64, error) {
	count := 0
	var bytes uint64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("Electron package contains invalid output")
		}
		count++
		bytes += uint64(info.Size())
		return nil
	})
	return count, bytes, err
}
