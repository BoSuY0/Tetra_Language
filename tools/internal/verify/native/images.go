package native

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type sources map[string][]byte

func readSources(root string) (sources, error) {
	files := sources{}
	for _, base := range roots {
		tree := filepath.Join(root, base)
		err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if d.Type()&os.ModeSymlink != 0 {
				// This alias is already covered by the tetra-surface tree.
				dest, err := os.Readlink(path)
				if err == nil && rel == "packages/tetra-ui/surface-engine/lib/engine" &&
					dest == "../../../tetra-surface/lib/engine" {
					return nil
				}
				return fmt.Errorf("unexpected source link: %s", rel)
			}
			if !validSource(rel) {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("invalid source input: %s", rel)
			}
			files[rel], err = os.ReadFile(path)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func (files sources) digest() string {
	h := sha256.New()
	paths := make([]string, 0, len(files))
	for name := range files {
		paths = append(paths, name)
	}
	slices.Sort(paths)
	for _, name := range paths {
		fmt.Fprintf(h, "%d:%s%d:", len(name), name, len(files[name]))
		h.Write(files[name])
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (files sources) write(dir string) error {
	for _, root := range roots {
		if err := os.MkdirAll(filepath.Join(dir, root), 0700); err != nil {
			return err
		}
	}
	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func binaryDigest(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func (v engine) verifyImage(dir, hash string) error {
	files, err := readSources(dir)
	if err != nil {
		return err
	}
	compiler, err := binaryDigest(v.binary)
	if err != nil {
		return err
	}
	if files.digest() != hash || compiler != v.compiler {
		return fmt.Errorf("native image or compiler changed: %s", dir)
	}
	return nil
}

func (v engine) snapshot(root string) (string, string, error) {
	files, err := readSources(root)
	if err != nil {
		return "", "", err
	}
	hash := files.digest()
	dir := filepath.Join(v.home, hash)
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		tmp, err := os.MkdirTemp(v.home, "image-")
		if err != nil {
			return "", "", err
		}
		defer os.RemoveAll(tmp)
		if err = files.write(tmp); err != nil {
			return "", "", err
		}
		if err = os.Rename(tmp, dir); err != nil {
			return "", "", err
		}
	}
	return dir, hash, v.verifyImage(dir, hash)
}
