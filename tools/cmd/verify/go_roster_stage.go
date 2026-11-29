//go:build linux

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	verifyfull "tetra_language/tools/internal/verify/full"
)

func stageGoEnumerationTree(
	ctx context.Context, root, tree, image string, entries map[string]verifyfull.TreeEntry,
) error {
	if err := os.Mkdir(image, 0o700); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "-c", "tar.umask=0022", "archive", "--format=tar", tree)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_REPLACE_OBJECTS=1",
		"GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stream.Close()
		return err
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = stream.Close()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	target, err := os.OpenRoot(image)
	if err != nil {
		return err
	}
	defer target.Close()
	newHash := sha1.New
	if len(tree) == 64 {
		newHash = sha256.New
	}
	seen := make(map[string]bool, len(entries))
	files := tar.NewReader(stream)
	for {
		hdr, err := files.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(hdr.Name, "/")
		if !rosterPath(name) || name == "." || strings.Contains("/"+name+"/", "/.git/") {
			return fmt.Errorf("unsafe archived Git path %q", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		entry, ok := entries[name]
		executable := hdr.Mode&0o111 != 0
		if hdr.Typeflag != tar.TypeReg || !ok || seen[name] ||
			(entry.Mode != "100644" && entry.Mode != "100755") ||
			executable != (entry.Mode == "100755") {
			return fmt.Errorf("archive entry does not match exact Git mode or path: %q", name)
		}
		if err := target.MkdirAll(path.Dir(name), 0o700); err != nil {
			return err
		}
		mode := os.FileMode(0o400)
		if executable {
			mode = 0o500
		}
		f, err := target.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		h := newHash()
		fmt.Fprintf(h, "blob %d\x00", hdr.Size)
		size, copyErr := io.Copy(io.MultiWriter(f, h), files)
		closeErr := f.Close()
		if copyErr != nil || closeErr != nil || size != hdr.Size ||
			fmt.Sprintf("%x", h.Sum(nil)) != entry.OID {
			return fmt.Errorf("archive entry differs from exact Git blob %q", name)
		}
		seen[name] = true
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return err
	}
	if err := cmd.Wait(); err != nil || stderr.Len() != 0 {
		return fmt.Errorf("git archive failed (%v): %s", err, strings.TrimSpace(stderr.String()))
	}
	if len(seen) != len(entries) {
		return fmt.Errorf("Git archive omitted tracked inputs; export filters are unsupported")
	}
	return nil
}

func setEnumerationTreePermissions(root string, mode fs.FileMode) error {
	return filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.Chmod(name, mode)
		}
		return nil
	})
}
