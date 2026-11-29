//go:build linux

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const fullToolchainArchive = "cache/download/golang.org/toolchain/@v/" +
	"v0.0.1-go1.26.5.linux-amd64.zip"
const fullToolchainPrefix = "golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64/"
const fullToolchainArchiveSHA256 = "fa1f92e41b70c6649bd78b1ab98b940f" +
	"19adf3e71aeb0bcb5a177bcc25699df5"

// verifyFullToolchain binds every copied toolchain file to the pinned archive.
// Go's module unpacker also creates go.mod copies of archive _go.mod files.
func verifyFullToolchain(ctx context.Context, root, archive, expected string) error {
	resolved, err := filepath.EvalSymlinks(archive)
	if err != nil || resolved != archive {
		return errors.New("toolchain archive has a symlink or is unavailable")
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 512<<20 {
		return errors.New("toolchain archive is not a bounded regular file")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, fullContextReader{ctx, file}); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return errors.New("toolchain archive digest differs from the pinned version")
	}
	reader, err := zip.NewReader(file, info.Size())
	if err != nil || len(reader.File) > 100000 {
		return errors.Join(errors.New("invalid toolchain archive"), err)
	}
	actual := make(map[string]fs.FileInfo)
	actualDirs := make(map[string]bool)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if info.Mode().Perm()&0o555 != 0o555 ||
				info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
				return fmt.Errorf("copied toolchain directory is inaccessible: %s", path)
			}
			if rel != "." {
				actualDirs[filepath.ToSlash(rel)] = true
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular copied toolchain input: %s", path)
		}
		actual[filepath.ToSlash(rel)] = info
		return nil
	})
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	wantDirs := make(map[string]bool)
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !strings.HasPrefix(entry.Name, fullToolchainPrefix) {
			return errors.New("toolchain archive has an unexpected prefix")
		}
		rel := strings.TrimPrefix(entry.Name, fullToolchainPrefix)
		if entry.FileInfo().IsDir() {
			continue
		}
		if rel == "" || filepath.IsAbs(rel) || filepath.Clean(rel) != rel ||
			strings.Contains(rel, "\\") || rel == ".." || strings.HasPrefix(rel, "../") ||
			!entry.Mode().IsRegular() || seen[rel] {
			return errors.New("invalid toolchain archive path")
		}
		for dir := filepath.Dir(rel); dir != "."; dir = filepath.Dir(dir) {
			wantDirs[filepath.ToSlash(dir)] = true
		}
		if err := compareToolchainFile(ctx, root, rel, entry, actual); err != nil {
			return err
		}
		seen[rel] = true
		if filepath.Base(rel) == "_go.mod" {
			copyName := filepath.ToSlash(filepath.Join(filepath.Dir(rel), "go.mod"))
			if err := compareToolchainFile(ctx, root, copyName, entry, actual); err != nil {
				return err
			}
			seen[copyName] = true
		}
	}
	if !seen["bin/go"] || len(actual) != len(seen) || len(actualDirs) != len(wantDirs) {
		return errors.New("copied toolchain file inventory differs from the pinned archive")
	}
	for dir := range actualDirs {
		if !wantDirs[dir] {
			return fmt.Errorf("copied toolchain has an unexpected directory: %s", dir)
		}
	}
	return nil
}

func compareToolchainFile(ctx context.Context, root, rel string, entry *zip.File,
	actual map[string]fs.FileInfo,
) error {
	info, ok := actual[rel]
	if !ok || info.Size() < 0 || uint64(info.Size()) != entry.UncompressedSize64 ||
		info.Mode().Perm()&0o444 != 0o444 ||
		info.Mode().Perm()&0o111 != fullToolchainExecBits(rel) ||
		info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return fmt.Errorf("copied toolchain metadata differs: %s", rel)
	}
	archiveFile, err := entry.Open()
	if err != nil {
		return err
	}
	defer archiveFile.Close()
	copiedFile, err := os.Open(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return err
	}
	defer copiedFile.Close()
	want, got := sha256.New(), sha256.New()
	if _, err := io.Copy(want, fullContextReader{ctx, archiveFile}); err != nil {
		return err
	}
	if _, err := io.Copy(got, fullContextReader{ctx, copiedFile}); err != nil {
		return err
	}
	if !bytes.Equal(want.Sum(nil), got.Sum(nil)) {
		return fmt.Errorf("copied toolchain bytes differ: %s", rel)
	}
	return nil
}

// Go's toolchain installer restores execute bits only for these paths.
func fullToolchainExecBits(rel string) fs.FileMode {
	if strings.HasPrefix(rel, "bin/") || strings.HasPrefix(rel, "pkg/tool/") {
		return 0o111
	}
	if strings.HasPrefix(rel, "lib/") {
		if match, _ := filepath.Match("go_?*_?*_exec", filepath.Base(rel)); match {
			return 0o111
		}
	}
	return 0
}

type fullContextReader struct {
	ctx context.Context
	io.Reader
}

func (r fullContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(buffer)
}
