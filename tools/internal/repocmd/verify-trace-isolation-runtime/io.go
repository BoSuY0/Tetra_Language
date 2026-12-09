package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const runtimeMaximumJSONBytes = 16 << 20

func findRuntimeRepository(start string) (string, error) {
	if start == "" {
		var err error
		start, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	absolute, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		moduleInfo, moduleErr := os.Lstat(filepath.Join(current, "go.mod"))
		manifestInfo, manifestErr := os.Lstat(filepath.Join(current, runtimeAuthorityManifestPath))
		if moduleErr == nil && moduleInfo.Mode().IsRegular() && manifestErr == nil &&
			manifestInfo.Mode().IsRegular() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", failRuntime("REPOSITORY_ROOT_NOT_FOUND", absolute)
		}
	}
}

func openRuntimeRegular(path string, executable bool) (*os.File, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		info, statErr := os.Lstat(current)
		if statErr != nil {
			return nil, statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, failRuntime("SYMLINK_PATH_REJECTED", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, failRuntime("REGULAR_FILE_REQUIRED", absolute)
	}
	if executable && info.Mode().Perm()&0o111 == 0 {
		return nil, failRuntime("EXECUTABLE_REQUIRED", absolute)
	}
	file, err := os.Open(absolute)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !os.SameFile(info, opened) {
		file.Close()
		return nil, failRuntime("OPENED_FILE_IDENTITY_CHANGED", absolute)
	}
	return file, nil
}

func readRuntimeRegular(path string, maximum int64) ([]byte, error) {
	file, err := openRuntimeRegular(path, false)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maximum {
		return nil, failRuntime("FILE_SIZE_LIMIT_EXCEEDED", path)
	}
	return raw, nil
}

func artifactForPath(label, path string, maximum int64) (artifactIdentity, error) {
	file, err := openRuntimeRegular(path, false)
	if err != nil {
		return artifactIdentity{}, err
	}
	defer file.Close()
	h := sha256.New()
	bytesRead, err := io.Copy(h, io.LimitReader(file, maximum+1))
	if err != nil {
		return artifactIdentity{}, err
	}
	if bytesRead > maximum {
		return artifactIdentity{}, failRuntime("FILE_SIZE_LIMIT_EXCEEDED", path)
	}
	return artifactIdentity{
		Path:   label,
		Bytes:  uint64(bytesRead),
		SHA256: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func digestOpenedExecutable(path string) (artifactIdentity, error) {
	if !filepath.IsAbs(path) {
		return artifactIdentity{}, failRuntime("QEMU_ABSOLUTE_PATH_REQUIRED", path)
	}
	file, err := openRuntimeRegular(path, true)
	if err != nil {
		return artifactIdentity{}, err
	}
	defer file.Close()
	h := sha256.New()
	bytesRead, err := io.Copy(h, io.LimitReader(file, (1<<30)+1))
	if err != nil {
		return artifactIdentity{}, err
	}
	if bytesRead > 1<<30 {
		return artifactIdentity{}, failRuntime("QEMU_EXECUTABLE_SIZE_LIMIT", path)
	}
	return artifactIdentity{
		Path:   path,
		Bytes:  uint64(bytesRead),
		SHA256: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func digestOpenedRuntimeDescriptor(path string) (artifactIdentity, error) {
	parts := strings.Split(path, "/")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "proc" || parts[3] != "fd" {
		return artifactIdentity{}, failRuntime("OPENED_QEMU_DESCRIPTOR_INVALID", path)
	}
	if _, err := strconv.ParseUint(parts[2], 10, 31); err != nil {
		return artifactIdentity{}, failRuntime("OPENED_QEMU_DESCRIPTOR_INVALID", path)
	}
	if _, err := strconv.ParseUint(parts[4], 10, 31); err != nil {
		return artifactIdentity{}, failRuntime("OPENED_QEMU_DESCRIPTOR_INVALID", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return artifactIdentity{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return artifactIdentity{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return artifactIdentity{}, failRuntime("EXECUTABLE_REQUIRED", path)
	}
	h := sha256.New()
	bytesRead, err := io.Copy(h, io.LimitReader(file, (1<<30)+1))
	if err != nil {
		return artifactIdentity{}, err
	}
	if bytesRead > 1<<30 {
		return artifactIdentity{}, failRuntime("QEMU_EXECUTABLE_SIZE_LIMIT", path)
	}
	return artifactIdentity{
		Path:   path,
		Bytes:  uint64(bytesRead),
		SHA256: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func decodeStrictJSON(raw []byte, destination any) error {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = runtimeMaximumJSONBytes
	if err := strictjson.Decode(raw, destination, limits); err != nil {
		return failRuntime("STRICT_JSON_INVALID", err.Error())
	}
	return nil
}

func decodeExtensibleJSON(raw []byte, destination any) error {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = runtimeMaximumJSONBytes
	if err := strictjson.DecodeExtensible(raw, destination, limits); err != nil {
		return failRuntime("STRICT_JSON_INVALID", err.Error())
	}
	return nil
}

func canonicalBytes(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(raw)
}

func readCanonicalRuntimeJSON(path string, destination any) ([]byte, error) {
	raw, err := readRuntimeRegular(path, runtimeMaximumJSONBytes)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' || bytes.Contains(raw[:len(raw)-1], []byte{'\n'}) {
		return nil, failRuntime("CANONICAL_JSON_FRAMING_INVALID", path)
	}
	canonicalRaw, err := canonical.Canonicalize(raw[:len(raw)-1])
	if err != nil {
		return nil, failRuntime("CANONICAL_JSON_INVALID", err.Error())
	}
	if !bytes.Equal(canonicalRaw, raw[:len(raw)-1]) {
		return nil, failRuntime("CANONICAL_JSON_MISMATCH", path)
	}
	if err := decodeStrictJSON(canonicalRaw, destination); err != nil {
		return nil, err
	}
	return canonicalRaw, nil
}

func writeRuntimeNoReplace(path string, payload []byte, mode fs.FileMode) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parent := filepath.Dir(absolute)
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return failRuntime("OUTPUT_DIRECTORY_INVALID", parent)
	}
	if _, err := os.Lstat(absolute); err == nil {
		return failRuntime("OUTPUT_ALREADY_EXISTS", absolute)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	temporary, err := os.CreateTemp(parent, ".trace-runtime-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(payload); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Link(temporaryPath, absolute); err != nil {
		return failRuntime("OUTPUT_NO_REPLACE_FAILED", err.Error())
	}
	directory, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func writeCanonicalRuntimeJSON(path string, value any) error {
	raw, err := canonicalBytes(value)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeRuntimeNoReplace(path, raw, 0o600)
}

func publishRuntimeDirectory(stagePath, outputPath string) error {
	stage, err := filepath.Abs(stagePath)
	if err != nil {
		return err
	}
	output, err := filepath.Abs(outputPath)
	if err != nil {
		return err
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return failRuntime("ATOMIC_PUBLISH_UNSUPPORTED", runtime.GOOS+"/"+runtime.GOARCH)
	}
	parent := filepath.Dir(stage)
	if filepath.Dir(output) != parent || stage == output {
		return failRuntime("ATOMIC_PUBLISH_PARENT_MISMATCH", output)
	}
	stageInfo, err := os.Lstat(stage)
	if err != nil || !stageInfo.IsDir() || stageInfo.Mode()&os.ModeSymlink != 0 {
		return failRuntime("RAW_ROOT_INVALID", stage)
	}
	if stageInfo.Mode().Perm() != 0o500 {
		return failRuntime("RAW_ROOT_MODE_MISMATCH", stage)
	}
	if _, err := os.Lstat(output); err == nil {
		return failRuntime("OUTPUT_ALREADY_EXISTS", output)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return failRuntime("RAW_ROOT_FILE_SET_MISMATCH", entry.Name())
		}
		entryInfo, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		expectedMode := os.FileMode(0o400)
		if entry.Name() == "verify-trace-isolation-runtime" {
			expectedMode = 0o500
		}
		if entryInfo.Mode().Perm() != expectedMode {
			return failRuntime("RAW_ROOT_MODE_MISMATCH", entry.Name())
		}
		file, openErr := openRuntimeRegular(filepath.Join(stage, entry.Name()), false)
		if openErr != nil {
			return openErr
		}
		if syncErr := file.Sync(); syncErr != nil {
			file.Close()
			return syncErr
		}
		if closeErr := file.Close(); closeErr != nil {
			return closeErr
		}
	}
	stageDirectory, err := os.Open(stage)
	if err != nil {
		return err
	}
	if err := stageDirectory.Sync(); err != nil {
		stageDirectory.Close()
		return err
	}
	if err := stageDirectory.Close(); err != nil {
		return err
	}
	parentDirectory, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer parentDirectory.Close()
	oldName := append([]byte(filepath.Base(stage)), 0)
	newName := append([]byte(filepath.Base(output)), 0)
	const (
		sysRenameat2    = uintptr(316)
		renameNoReplace = uintptr(1)
	)
	_, _, errno := syscall.Syscall6(
		sysRenameat2,
		parentDirectory.Fd(),
		uintptr(unsafe.Pointer(&oldName[0])),
		parentDirectory.Fd(),
		uintptr(unsafe.Pointer(&newName[0])),
		renameNoReplace,
		0,
	)
	runtime.KeepAlive(oldName)
	runtime.KeepAlive(newName)
	if errno != 0 {
		return failRuntime("OUTPUT_NO_REPLACE_FAILED", errno.Error())
	}
	return parentDirectory.Sync()
}

func decodeHexExact(value string, bytes int, label string) ([]byte, error) {
	if len(value) != bytes*2 || strings.ToLower(value) != value {
		return nil, failRuntime("HEX_FIELD_INVALID", label)
	}
	raw, err := hex.DecodeString(value)
	if err != nil {
		return nil, failRuntime("HEX_FIELD_INVALID", label)
	}
	return raw, nil
}

func parseFixedHex(value string, bytes int, label string) (uint64, error) {
	if bytes < 1 || bytes > 8 || len(value) != bytes*2 || strings.ToLower(value) != value {
		return 0, failRuntime("FIXED_HEX_INVALID", label)
	}
	parsed, err := strconv.ParseUint(value, 16, bytes*8)
	if err != nil {
		return 0, failRuntime("FIXED_HEX_INVALID", label)
	}
	return parsed, nil
}

func equalStringSet(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := make(map[string]bool, len(actual))
	for _, item := range actual {
		if seen[item] {
			return false
		}
		seen[item] = true
	}
	for _, item := range expected {
		if !seen[item] {
			return false
		}
	}
	return true
}

func requireArtifact(actual artifactIdentity, expectedPath string) error {
	if actual.Path != expectedPath || actual.Bytes == 0 {
		return failRuntime("ARTIFACT_IDENTITY_INVALID", expectedPath)
	}
	if _, err := decodeHexExact(actual.SHA256, 32, expectedPath+" sha256"); err != nil {
		return err
	}
	return nil
}

func compareArtifact(actual, expected artifactIdentity, label string) error {
	if actual != expected {
		return failRuntime(
			"ARTIFACT_DIGEST_MISMATCH",
			fmt.Sprintf("%s: got %+v want %+v", label, actual, expected),
		)
	}
	return nil
}
