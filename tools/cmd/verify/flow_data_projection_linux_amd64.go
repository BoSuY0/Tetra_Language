package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/auditfacts"
)

const (
	flowDataProjectionDir = "flow-data"
	flowDataMaxBytes      = 16 << 20
)

type flowDataProjection struct {
	Candidate, Tree, ManifestSHA256 string
	Files                           int
	Bytes                           int64
}

func materializeFlowData(ctx context.Context, repo string, parent *os.Root,
	candidate, tree, pin string, raw []byte) (flowDataProjection, error) {
	var incomplete flowDataProjection
	if parent == nil || !filepath.IsAbs(repo) || filepath.Clean(repo) != repo {
		return incomplete, errors.New("Flow data requires explicit repository and private directory")
	}
	info, err := parent.Stat(".")
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return incomplete, errors.New("Flow data requires a private parent directory")
	}
	gitDirRaw, err := gitRead(ctx, repo, []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(repo)},
		"rev-parse", "--absolute-git-dir")
	gitDir := strings.TrimSuffix(string(gitDirRaw), "\n")
	if err != nil || len(gitDirRaw) == len(gitDir) || !filepath.IsAbs(gitDir) ||
		filepath.Clean(gitDir) != gitDir {
		return incomplete, errors.New("Flow data Git object directory is unavailable")
	}
	if err := verifyFlowDataManifest(ctx, repo, candidate, tree, pin, raw); err != nil {
		return incomplete, errors.New("Flow data manifest does not match the committed source inventory")
	}
	manifest, err := decodeFlowDataManifest(candidate, tree, pin, raw)
	if err != nil {
		return incomplete, errors.New("Flow data manifest bytes are unavailable")
	}
	dirs := map[string]bool{".": true}
	for _, name := range flowDataRoots {
		for dir := name; !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	for _, entry := range manifest.Entries {
		name := string(entry.Path)
		if !rosterPath(name) {
			return incomplete, errors.New("Flow data path cannot be represented in the projection")
		}
		for dir := path.Dir(name); !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	if err := parent.Mkdir(flowDataProjectionDir, 0o700); err != nil {
		return incomplete, errors.New("Flow data requires a fresh projection directory")
	}
	projection, err := parent.OpenRoot(flowDataProjectionDir)
	if err != nil {
		return incomplete, errors.New("Flow data projection directory is unavailable")
	}
	defer projection.Close()
	opened, err := projection.Stat(".")
	atParent, statErr := parent.Lstat(flowDataProjectionDir)
	if err != nil || statErr != nil || !os.SameFile(opened, atParent) ||
		opened.Mode() != os.ModeDir|0o700 {
		return incomplete, errors.New("Flow data projection directory is not private")
	}
	for _, name := range flowDataRoots {
		if err := projection.MkdirAll(name, 0o700); err != nil {
			return incomplete, errors.New("Flow data cannot create the fixed roots")
		}
	}
	type writtenBlob struct {
		oid  string
		size int64
	}
	files := make(map[string]writtenBlob, len(manifest.Entries))
	var total int64
	for _, entry := range manifest.Entries {
		blob, err := auditfacts.ReadBoundedGitBlob(ctx, gitDir, entry.OID, flowDataMaxBytes-total)
		size := int64(len(blob))
		if err != nil || !flowDataBlobMatches(bytes.NewReader(blob), size, entry.OID) {
			return incomplete, errors.New("Flow data Git blob is unavailable or does not match its object ID")
		}
		name := string(entry.Path)
		if err := projection.MkdirAll(path.Dir(name), 0o700); err != nil {
			return incomplete, errors.New("Flow data cannot create a source directory")
		}
		f, err := projection.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o400)
		if err != nil {
			return incomplete, errors.New("Flow data cannot exclusively create a source file")
		}
		n, writeErr := f.Write(blob)
		if closeErr := f.Close(); writeErr != nil || closeErr != nil || int64(n) != size {
			return incomplete, errors.New("Flow data source write is incomplete")
		}
		total += size
		files[name] = writtenBlob{oid: entry.OID, size: size}
	}
	checkedDirs, checkedFiles := 0, 0
	unavailable := errors.New("Flow data projection differs from the verified inventory")
	err = fs.WalkDir(projection.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || ctx.Err() != nil {
			return unavailable
		}
		info, err := entry.Info()
		if err != nil {
			return unavailable
		}
		if info.IsDir() {
			if !dirs[name] || info.Mode() != os.ModeDir|0o700 {
				return unavailable
			}
			checkedDirs++
			return nil
		}
		blob, ok := files[name]
		if !ok || info.Mode() != 0o400 || info.Size() != blob.size {
			return unavailable
		}
		f, err := projection.Open(name)
		if err != nil {
			return unavailable
		}
		actual, err := f.Stat()
		same := err == nil && os.SameFile(info, actual) && actual.Mode() == 0o400 &&
			flowDataBlobMatches(f, blob.size, blob.oid)
		if closeErr := f.Close(); !same || closeErr != nil {
			return unavailable
		}
		checkedFiles++
		return nil
	})
	atParent, statErr = parent.Lstat(flowDataProjectionDir)
	if err != nil || ctx.Err() != nil || checkedDirs != len(dirs) || checkedFiles != len(files) ||
		statErr != nil || !os.SameFile(opened, atParent) || atParent.Mode() != os.ModeDir|0o700 {
		return incomplete, errors.New("Flow data projection verification is incomplete")
	}
	return flowDataProjection{
		Candidate: candidate, Tree: tree, ManifestSHA256: pin, Files: len(files), Bytes: total,
	}, nil
}

func flowDataBlobMatches(r io.Reader, size int64, oid string) bool {
	var h hash.Hash = sha1.New()
	if len(oid) == 64 {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00", size)
	n, err := io.Copy(h, io.LimitReader(r, size+1))
	return err == nil && n == size && fmt.Sprintf("%x", h.Sum(nil)) == oid
}
