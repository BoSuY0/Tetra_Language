package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"

	"tetra_language/compiler/runtimeobjecttrustgen"
)

// Only the two generated V1 repository inputs may use the successor kind.
// The caller retains its exact digest, byte-count, path and repeated checks.
func readSourceSHAFileV3(record sourceInputV2, path string) ([32]byte, int64, error) {
	selected := record.Path == "repo/compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go" ||
		record.Path == "repo/compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
	if selected != (record.Kind == runtimeobjecttrustgen.RTMV1ProjectionKindV3) {
		return [32]byte{}, 0, fmt.Errorf("projection source path/kind changed: %s", record.Path)
	}
	if !selected {
		return readSHAFileV2(path)
	}
	rawDigest, count, err := readSHAFileV2(path)
	if err != nil {
		return [32]byte{}, 0, err
	}
	if uint64(count) != record.Bytes {
		return [32]byte{}, 0, fmt.Errorf("projection source extent changed: %s", record.Path)
	}
	file, err := os.Open(path)
	if err != nil {
		return [32]byte{}, 0, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, count+1))
	closeErr := file.Close()
	info, statErr := os.Lstat(path)
	if readErr != nil || closeErr != nil || statErr != nil ||
		!info.Mode().IsRegular() || info.Size() != count || int64(len(raw)) != count ||
		sha256.Sum256(raw) != rawDigest {
		return [32]byte{}, 0, fmt.Errorf("projection source changed during read: %s", record.Path)
	}
	projected, err := runtimeobjecttrustgen.ProjectRTMV1GeneratedSourceV3(record.Path, raw)
	if err != nil {
		return [32]byte{}, 0, err
	}
	return sha256.Sum256(projected), int64(len(raw)), nil
}
