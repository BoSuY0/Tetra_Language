//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// fullModuleCache pins the module subvolume for identification and hashing.
// Jobs run as ordinary processes; the lease checks the path again after the run.
type fullModuleCache struct {
	image, module string
	// live is the checkout the image was taken from; only the live-only leg runs there.
	live     string
	moduleFD *os.File
}

const liveOnlyLeg = "cold.live-only"

func newFullModuleCache(lease *fullLease, scratch []string) (*fullModuleCache, error) {
	if lease == nil || lease.reserved == nil || !lease.moduleCreated || lease.moduleID == "" {
		return nil, errors.New("full run requires a sealed module cache")
	}
	image := lease.Path()
	if !filepath.IsAbs(image) || filepath.Clean(image) != image {
		return nil, errors.New("invalid full image")
	}
	module := filepath.Join(image, ".cache", "gomodcache")
	result := &fullModuleCache{image: image, module: module}
	if lease.provider != nil && filepath.IsAbs(lease.provider.root) {
		result.live = filepath.Clean(lease.provider.root)
	}
	moduleCovered := false
	for _, rel := range scratch {
		if rel == "" || rel == "." || filepath.IsAbs(rel) || filepath.Clean(rel) != rel ||
			rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, errors.New("invalid full scratch path")
		}
		path := filepath.Join(image, rel)
		resolved, err := filepath.EvalSymlinks(path)
		info, statErr := os.Lstat(path)
		if err != nil || statErr != nil || resolved != path || !info.IsDir() {
			return nil, errors.New("full scratch path is not a real directory")
		}
		if path == filepath.Dir(module) {
			moduleCovered = true
		}
	}
	if !moduleCovered {
		return nil, errors.New("full scratch does not cover the module cache")
	}
	before, err := os.Lstat(module)
	if err != nil || !before.IsDir() || before.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("full module cache is not a real directory")
	}
	result.moduleFD, err = os.Open(module)
	if err != nil {
		return nil, err
	}
	opened, openErr := result.moduleFD.Stat()
	after, statErr := os.Lstat(module)
	if openErr != nil || statErr != nil || !os.SameFile(before, opened) ||
		!os.SameFile(before, after) {
		_ = result.moduleFD.Close()
		return nil, errors.New("full module cache changed while opening")
	}
	return result, nil
}

func (i *fullModuleCache) validate(job verifyexec.Job) error {
	rel, err := filepath.Rel(i.image, job.Dir)
	inside := err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	// The live-only leg tests the checkout itself, with the same sealed Go inputs.
	if !inside && job.Name == liveOnlyLeg && i.live != "" && job.Dir == i.live {
		inside = true
	}
	if !inside || len(job.Argv) == 0 || job.CompilerWeight < 0 || job.CompilerWeight > 4 ||
		len(job.InheritedFiles) != 0 {
		return errors.New("invalid full job or job is outside the image")
	}
	module, goRoot, path := "", "", ""
	seen := map[string]bool{}
	for _, item := range job.Env {
		name, value, ok := strings.Cut(item, "=")
		if !ok {
			return errors.New("invalid full job environment")
		}
		switch name {
		case "GOMODCACHE":
			if seen[name] {
				return errors.New("duplicate module cache environment")
			}
			module = value
		case "GOROOT":
			if seen[name] {
				return errors.New("duplicate Go root environment")
			}
			goRoot = value
		case "PATH":
			if seen[name] {
				return errors.New("duplicate PATH environment")
			}
			path = value
		}
		seen[name] = true
	}
	if module != i.module || goRoot != filepath.Join(module, ".verify-toolchain") ||
		!strings.HasPrefix(path, filepath.Join(goRoot, "bin")+string(os.PathListSeparator)) {
		return errors.New("full job does not use the sealed Go inputs")
	}
	return nil
}
