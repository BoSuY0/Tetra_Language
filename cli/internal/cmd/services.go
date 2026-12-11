package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/cli/internal/cmd/eco"
	"tetra_language/cli/internal/cmd/workspace"
	"tetra_language/cli/internal/econet"
	"tetra_language/compiler"
)

func serviceMembers(root string) (map[string]projectPackage, error) {
	w, err := workspace.Load(root)
	if err != nil {
		return nil, err
	}
	members := map[string]projectPackage{}
	for _, path := range w.Members {
		dir := filepath.Join(w.Root, path)
		m, err := parseCapsule(filepath.Join(dir, "Capsule.t4"))
		if err != nil {
			return nil, err
		}
		if _, ok := members[m.ID]; ok {
			return nil, fmt.Errorf("duplicate workspace service %s", m.ID)
		}
		members[m.ID] = projectPackage{root: dir, manifest: m}
	}
	return members, nil
}

func serviceContract(pkg projectPackage) (econet.Contract, error) {
	m := pkg.manifest
	var zero econet.Contract
	entry, err := resolveProjectEntry(pkg.root, m)
	if err != nil {
		return zero, err
	}
	raw, err := os.ReadFile(entry)
	if err != nil {
		return zero, err
	}
	file, err := compiler.ParseFile(raw, entry)
	if err != nil {
		return zero, err
	}
	if m.ID != "tetra://"+file.Module || strings.Contains(file.Module, ".") {
		return zero, fmt.Errorf("%s: service module must match capsule ID", entry)
	}
	if file.ServiceName() != "" {
		return econet.Describe(m, file), nil
	}
	return zero, fmt.Errorf("%s: expected pub service", entry)
}

func resolveServices(root string, m capsuleManifest, packages map[string]projectPackage) error {
	members, err := serviceMembers(root)
	if err != nil {
		return err
	}
	visited := map[string]bool{m.ID: true}
	var visit func(capsuleManifest) error
	visit = func(parent capsuleManifest) error {
		for _, s := range parent.Services {
			pkg, ok := members[s.ID]
			if !ok || !ecopm.Matches(pkg.manifest.Version, s.Version) {
				return fmt.Errorf("%s: missing workspace service %s %s", parent.Path, s.ID, s.Version)
			}
			if prev, ok := packages[s.ID]; ok && prev.root != pkg.root {
				return fmt.Errorf("conflicting service origin %s", s.ID)
			}
			c, err := serviceContract(pkg)
			if err != nil {
				return err
			}
			if err := c.Check(s.Contract); err != nil {
				return err
			}
			packages[s.ID] = pkg
			if !visited[s.ID] {
				visited[s.ID] = true
				if err := visit(pkg.manifest); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(m)
}
