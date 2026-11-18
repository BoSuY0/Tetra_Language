package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// recordScratchFiles records the final contents without following symbolic links.
func recordScratchFiles(image, runDir string, scratch []string) (string, error) {
	file, err := os.OpenFile(filepath.Join(runDir, "scratch-files.jsonl"),
		os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	encoder := json.NewEncoder(io.MultiWriter(file, hash))
	for _, name := range scratch {
		if !filepath.IsLocal(name) || filepath.Clean(name) != name {
			return "", fmt.Errorf("invalid scratch path %q", name)
		}
		if err := filepath.WalkDir(filepath.Join(image, name),
			func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if entry.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(image, path)
				if err != nil || !filepath.IsLocal(rel) {
					return fmt.Errorf("scratch entry escapes image: %s", path)
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				return encoder.Encode(struct {
					Path  string `json:"path"`
					Mode  string `json:"mode"`
					Bytes int64  `json:"bytes"`
				}{filepath.ToSlash(rel), info.Mode().String(), info.Size()})
			}); err != nil {
			return "", err
		}
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}
