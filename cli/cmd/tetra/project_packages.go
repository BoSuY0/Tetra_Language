package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/cli/internal/cmd/ecopm"
	"tetra_language/compiler"
)

type projectPackage struct {
	root     string
	manifest capsuleManifest
	pin      ecopm.Pin
}

type packageResolution struct {
	root, lockPath   string
	ctx              context.Context
	refresh, offline bool
	locked           bool
	previous         map[string]ecopm.Pin
	local            map[string]projectPackage
	git              map[string]string
	candidates       map[[2]string]projectPackage
}

func resolveProjectPackages(
	ctx context.Context, root string, manifest capsuleManifest, refresh, offline bool,
) (map[string]projectPackage, ecopm.Lock, bool, error) {
	r := &packageResolution{
		root: root, lockPath: filepath.Join(root, compiler.SemanticLockFileName), ctx: ctx,
		refresh: refresh, offline: offline, previous: map[string]ecopm.Pin{},
		local: map[string]projectPackage{}, git: map[string]string{},
		candidates: map[[2]string]projectPackage{},
	}
	if err := r.collectLocal(root, manifest); err != nil {
		return nil, ecopm.Lock{}, false, err
	}
	external := len(r.git) != 0
	for _, pkg := range r.local {
		for _, dep := range pkg.manifest.Dependencies {
			external = external || dep.Path == ""
		}
	}
	if !external {
		return r.local, ecopm.Lock{}, false, nil
	}
	if err := r.readPins(); err != nil {
		return nil, ecopm.Lock{}, true, err
	}
	selected, err := ecopm.Solve(ctx, packageRequirements(manifest), r.list)
	if err != nil {
		if r.locked && !r.refresh {
			err = fmt.Errorf("%w; repair the locked graph with tetra update", err)
		}
		return nil, ecopm.Lock{}, true, err
	}
	lock := ecopm.Lock{}
	for id, candidate := range selected {
		pkg := r.candidates[[2]string{id, candidate.Version}]
		r.local[id] = pkg
		if pkg.pin.ID != "" {
			lock.Pins = append(lock.Pins, pkg.pin)
		}
	}
	if r.locked && !refresh && len(r.previous) != len(lock.Pins) {
		return nil, ecopm.Lock{}, true, fmt.Errorf("stale Tetra.lock; run tetra update")
	}
	return r.local, lock, true, nil
}

func (r *packageResolution) collectLocal(root string, m capsuleManifest) error {
	if pkg, ok := r.local[m.ID]; ok {
		if pkg.root != root {
			return fmt.Errorf("capsule %s has multiple local paths", m.ID)
		}
		return nil
	}
	r.local[m.ID] = projectPackage{root: root, manifest: m}
	for _, dep := range m.Dependencies {
		switch {
		case strings.HasPrefix(dep.Path, "git+"):
			if previous := r.git[dep.ID]; previous != "" && previous != dep.Path {
				return fmt.Errorf("capsule %s has multiple Git sources", dep.ID)
			}
			r.git[dep.ID] = dep.Path
		case dep.Path != "":
			dir, err := resolveDependencyProjectRoot(root, dep.Path)
			if err != nil {
				return fmt.Errorf("%s: dependency %s: %w", m.Path, dep.ID, err)
			}
			child, err := readProjectPackage(dir)
			if err != nil {
				return err
			}
			// Older projects may use an alias for a local capsule ID. The legacy graph
			// validator still reports the mismatch where a lock is present.
			if err := r.collectLocal(dir, child); err != nil {
				return err
			}
			if _, ok := r.local[dep.ID]; !ok {
				r.local[dep.ID] = projectPackage{root: dir, manifest: child}
			}
		}
	}
	return nil
}

func readProjectPackage(root string) (capsuleManifest, error) {
	manifest, err := findCapsulePath(root)
	if err != nil {
		return capsuleManifest{}, err
	}
	return parseCapsule(manifest)
}

func packageRequirements(manifest capsuleManifest) []ecopm.Requirement {
	reqs := make([]ecopm.Requirement, 0, len(manifest.Dependencies))
	for _, dep := range manifest.Dependencies {
		reqs = append(reqs, ecopm.Requirement{ID: dep.ID, Constraint: dep.Version})
	}
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].ID < reqs[j].ID })
	return reqs
}

func (r *packageResolution) readPins() error {
	raw, err := os.ReadFile(r.lockPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	lock, present, err := ecopm.DecodeLock(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", r.lockPath, err)
	}
	r.locked = present
	for _, pin := range lock.Pins {
		r.previous[pin.ID] = pin
	}
	return nil
}

func (r *packageResolution) candidate(pkg projectPackage) ecopm.Candidate {
	id, version := pkg.manifest.ID, pkg.manifest.Version
	r.candidates[[2]string{id, version}] = pkg
	return ecopm.Candidate{ID: id, Version: version, Load: func() ([]ecopm.Requirement, error) {
		return packageRequirements(pkg.manifest), nil
	}}
}

func (r *packageResolution) list(id string) ([]ecopm.Candidate, error) {
	pin := r.previous[id]
	if pkg, ok := r.local[id]; ok {
		if r.git[id] != "" || pkg.manifest.ID != id {
			return nil, fmt.Errorf("conflicting sources or capsule ID mismatch for %s", id)
		}
		return []ecopm.Candidate{r.candidate(pkg)}, nil
	}
	if r.locked && !r.refresh && pin.ID == "" {
		return nil, fmt.Errorf("no lock entry for %s", id)
	}
	if origin := r.git[id]; origin != "" {
		if pin.ID != "" && (pin.Release != nil || pin.Origin != origin) && !r.refresh {
			return nil, fmt.Errorf("Git source changed for %s", id)
		}
		pkg, err := r.gitPackage(id, origin, pin)
		if err != nil {
			return nil, err
		}
		return []ecopm.Candidate{r.candidate(pkg)}, nil
	}
	if pin.ID != "" && pin.Release == nil && !r.refresh {
		return nil, fmt.Errorf("registry source changed for %s", id)
	}
	if !r.refresh && pin.Release != nil {
		return []ecopm.Candidate{r.registryCandidate(pin)}, nil
	}
	if r.offline {
		return nil, fmt.Errorf("dependency %s needs tetra add or tetra update", id)
	}
	origin := os.Getenv("TETRA_REGISTRY")
	if origin == "" && pin.Release != nil {
		origin = pin.Origin
	}
	if origin == "" {
		return nil, fmt.Errorf("missing dependency %s: set TETRA_REGISTRY or restore its lock", id)
	}
	registry, err := ecopm.OpenRegistry(origin)
	if err != nil {
		return nil, err
	}
	releases, err := registry.List(r.ctx, id)
	if err != nil {
		return nil, err
	}
	var candidates []ecopm.Candidate
	for _, release := range releases {
		release := release
		if pin.Release != nil && (pin.Release.PublicKey != release.PublicKey ||
			(pin.Version == release.Version && *pin.Release != release)) {
			return nil, fmt.Errorf("publisher or immutable version changed for %s", id)
		}
		next := ecopm.Pin{ID: id, Version: release.Version, SHA256: release.SHA256,
			Origin: registry.Origin, Release: &release}
		candidates = append(candidates, r.registryCandidate(next))
	}
	return candidates, nil
}

func (r *packageResolution) registryCandidate(pin ecopm.Pin) ecopm.Candidate {
	load := func() ([]ecopm.Requirement, error) {
		pkg, err := r.materialize(pin, func() ([]byte, error) {
			registry, err := ecopm.OpenRegistry(pin.Origin)
			if err != nil {
				return nil, err
			}
			return registry.Fetch(r.ctx, *pin.Release)
		})
		if err != nil {
			return nil, err
		}
		r.candidates[[2]string{pin.ID, pin.Version}] = pkg
		return packageRequirements(pkg.manifest), nil
	}
	return ecopm.Candidate{ID: pin.ID, Version: pin.Version, Load: load}
}

func (r *packageResolution) cache() string {
	return filepath.Join(r.root, ".tetra_cache", "eco", "packages")
}

func (r *packageResolution) gitPackage(id, origin string, pin ecopm.Pin) (projectPackage, error) {
	if pin.Commit != "" && pin.Origin == origin && !r.refresh {
		return r.materialize(pin, func() ([]byte, error) {
			raw, _, _, err := r.packGit(id, origin, pin.Commit)
			return raw, err
		})
	}
	if r.offline {
		return projectPackage{}, fmt.Errorf("Git dependency %s needs tetra update", id)
	}
	raw, version, commit, err := r.packGit(id, origin, "")
	if err != nil {
		return projectPackage{}, err
	}
	next := ecopm.Pin{ID: id, Version: version, Commit: commit,
		Origin: origin, SHA256: ecopm.Digest(raw)}
	return r.materialize(next, func() ([]byte, error) { return raw, nil })
}

func (r *packageResolution) packGit(id, origin, pin string) ([]byte, string, string, error) {
	if err := os.MkdirAll(r.cache(), 0o700); err != nil {
		return nil, "", "", err
	}
	stage, err := os.MkdirTemp(r.cache(), ".git-")
	if err != nil {
		return nil, "", "", err
	}
	defer os.RemoveAll(stage)
	work := filepath.Join(stage, "work")
	commit, err := ecopm.GitTree(r.ctx, origin, pin, filepath.Join(stage, "objects"), work)
	if err != nil {
		return nil, "", "", err
	}
	m, err := readProjectPackage(work)
	if err != nil {
		return nil, "", "", err
	}
	if m.ID != id {
		return nil, "", "", fmt.Errorf("Git capsule is %s; expected %s", m.ID, id)
	}
	archive := filepath.Join(stage, "package.tdx")
	if err := packCapsuleProject(m.Path, archive); err != nil {
		return nil, "", "", err
	}
	raw, err := readPackageArchive(archive)
	return raw, m.Version, commit, err
}

func readPackageArchive(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ecopm.ReadBounded(f, ecopm.ArchiveLimit)
}

func (r *packageResolution) materialize(
	pin ecopm.Pin, fetch func() ([]byte, error),
) (projectPackage, error) {
	path := filepath.Join(r.cache(), pin.SHA256)
	source := filepath.Join(path, "source")
	raw, err := readPackageArchive(filepath.Join(path, "package.tdx"))
	missing := os.IsNotExist(err)
	if missing && !r.offline {
		raw, err = fetch()
	}
	if err != nil {
		return projectPackage{}, fmt.Errorf("read %s %s: %w", pin.ID, pin.Version, err)
	}
	if ecopm.Digest(raw) != pin.SHA256 {
		return projectPackage{}, fmt.Errorf("archive checksum mismatch for %s %s", pin.ID, pin.Version)
	}
	if pin.Release != nil {
		if err := pin.Release.Verify(); err != nil {
			return projectPackage{}, err
		}
	}
	entries, err := verifiedEcoArchive(bytes.NewReader(raw))
	if err != nil {
		return projectPackage{}, err
	}
	if missing {
		if err := storePackage(r.cache(), path, raw, entries); err != nil {
			return projectPackage{}, err
		}
	}
	if err := verifyPackageTree(source, entries); err != nil {
		return projectPackage{}, err
	}
	m, err := readProjectPackage(source)
	if err != nil {
		return projectPackage{}, err
	}
	if m.ID != pin.ID || m.Version != pin.Version {
		return projectPackage{}, fmt.Errorf("archive manifest does not match %s %s", pin.ID, pin.Version)
	}
	if !m.Native.Empty() {
		return projectPackage{}, fmt.Errorf("fetched package %s may not run native build steps", pin.ID)
	}
	for _, dep := range m.Dependencies {
		if dep.Path != "" {
			return projectPackage{}, fmt.Errorf("fetched package %s may only name registry deps", pin.ID)
		}
	}
	return projectPackage{root: source, manifest: m, pin: pin}, nil
}

func storePackage(cache, dest string, archive []byte, entries map[string][]byte) error {
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(cache, ".package-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, "package.tdx"), archive, 0o600); err != nil {
		return err
	}
	if err := unpackEcoEntries(entries, filepath.Join(stage, "source")); err != nil {
		return err
	}
	if err := os.Rename(stage, dest); err != nil {
		// Another invocation can finish the same content-addressed download first.
		if info, statErr := os.Lstat(dest); statErr != nil || !info.IsDir() {
			return err
		}
	}
	return nil
}

func verifyPackageTree(root string, entries map[string][]byte) error {
	files := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		want, exists := entries[filepath.ToSlash(rel)]
		if !exists || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected file in cached package: %s", rel)
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		got, err := ecopm.ReadBounded(file, int64(len(want)))
		if err != nil || !bytes.Equal(want, got) {
			return fmt.Errorf("cached package content changed: %s", rel)
		}
		files++
		return nil
	})
	if err == nil && files != len(entries) {
		return fmt.Errorf("cached package is missing files: %s", root)
	}
	return err
}
