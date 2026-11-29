package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"tetra_language/internal/strictjson"
)

// This is the full-image identity in tools/internal/verify/slot. Quick image
// identities need the external candidate receipt and are not accepted here.
type imageManifest struct {
	Schema     string   `json:"schema"`
	Scratch    []string `json:"scratch"`
	Exceptions []string `json:"writable_input_exceptions"`
}

type imageException struct {
	Exists bool   `json:"exists"`
	Mode   uint32 `json:"mode,omitempty"`
	Digest string `json:"digest,omitempty"`
}

func verifyImageIdentity(root, expected string) error {
	if err := verifySealedImage(root); err != nil {
		return err
	}
	actual, err := fullImageIdentity(root)
	if err != nil {
		return fmt.Errorf("sealed image identity unavailable: %w", err)
	}
	if actual != expected {
		return fmt.Errorf("sealed image identity differs")
	}
	return nil
}

func fullImageIdentity(root string) (string, error) {
	manifestPath := filepath.Join(root, "scripts/ci/verify-slot-manifest.json")
	resolved, err := filepath.EvalSymlinks(manifestPath)
	if err != nil {
		return "", err
	}
	if _, ok := relativeWithin(root, resolved); !ok {
		return "", fmt.Errorf("slot manifest escapes image")
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", err
	}
	var manifest imageManifest
	if err := strictjson.DecodeExtensible(raw, &manifest, strictjson.UnlimitedLimits()); err != nil ||
		manifest.Schema != "tetra.verify.slot-manifest.v1" {
		return "", fmt.Errorf("invalid slot manifest")
	}
	for _, name := range append(append([]string{}, manifest.Scratch...), manifest.Exceptions...) {
		if name == "" || filepath.IsAbs(name) || filepath.Clean(name) != name ||
			name == "." || name == ".." || strings.HasPrefix(name, "../") {
			return "", fmt.Errorf("unsafe slot manifest path: %s", name)
		}
	}
	scratch := make(map[string]bool)
	for _, name := range manifest.Scratch {
		scratch[name] = true
	}
	var paths []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if scratch[rel] {
			if !d.IsDir() {
				return fmt.Errorf("scratch path is not a directory: %s", rel)
			}
			return filepath.SkipDir
		}
		if rel != "." {
			if d.IsDir() {
				info, err := d.Info()
				if err != nil {
					return err
				}
				if err := verifyNestedImage(path, info); err != nil {
					return fmt.Errorf("nested image is writable: %s", rel)
				}
			}
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	hash := sha256.New()
	records := make([]imagePathResult, len(paths))
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(8, len(paths)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				index := int(next.Add(1) - 1)
				if index >= len(paths) {
					return
				}
				records[index].data, records[index].err = imagePathRecord(root, paths[index])
			}
		}()
	}
	workers.Wait()
	for _, record := range records {
		if record.err != nil {
			return "", record.err
		}
		_, _ = hash.Write(record.data)
	}
	base := "sha256:" + hex.EncodeToString(hash.Sum(nil))
	exceptions := make(map[string]imageException, len(manifest.Exceptions))
	for _, name := range manifest.Exceptions {
		state := imageException{}
		path := filepath.Join(root, name)
		before, err := os.Lstat(path)
		if err == nil {
			if !before.Mode().IsRegular() || before.Size() > 16<<20 {
				return "", fmt.Errorf("invalid writable exception: %s", name)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			after, err := os.Lstat(path)
			if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() ||
				before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
				return "", fmt.Errorf("writable exception changed: %s", name)
			}
			sum := sha256.Sum256(data)
			state = imageException{Exists: true,
				Mode:   uint32(before.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)),
				Digest: "sha256:" + hex.EncodeToString(sum[:])}
		} else if !os.IsNotExist(err) {
			return "", err
		}
		exceptions[name] = state
	}
	data, err := json.Marshal(struct {
		Base       string                    `json:"base"`
		Exceptions map[string]imageException `json:"exceptions"`
	}{base, exceptions})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

type imagePathResult struct {
	data []byte
	err  error
}

func imagePathRecord(root, rel string) ([]byte, error) {
	path := filepath.Join(root, rel)
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	var record bytes.Buffer
	fmt.Fprintf(&record, "%d:%s:%d:", len(rel), rel, before.Mode())
	switch {
	case before.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&record, "%d:%s", len(target), target)
	case before.Mode().IsRegular():
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		content := sha256.New()
		_, err = io.Copy(content, f)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return nil, fmt.Errorf("cannot hash image file: %s", rel)
		}
		after, err := os.Lstat(path)
		if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() ||
			before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime()) {
			return nil, fmt.Errorf("image file changed: %s", rel)
		}
		record.Write(content.Sum(nil))
	case !before.IsDir():
		return nil, fmt.Errorf("unsupported image file: %s", rel)
	}
	return record.Bytes(), nil
}
