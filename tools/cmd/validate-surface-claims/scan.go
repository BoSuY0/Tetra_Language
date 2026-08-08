package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

func validateSurfaceClaims(opt surfaceClaimOptions) error {
	root := strings.TrimSpace(opt.Root)
	if root == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	files, err := surfaceClaimScanFiles(absRoot, opt.ReportDirs)
	if err != nil {
		return err
	}
	gitHead := strings.TrimSpace(opt.GitHead)
	if gitHead == "" {
		gitHead = currentSurfaceClaimGitHead(absRoot)
	}
	evidence := collectSurfaceClaimEvidence(files, gitHead)
	var issues []surfaceClaimIssue
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !utf8.Valid(raw) {
			continue
		}
		issues = append(issues, inspectSurfaceClaimText(absRoot, path, string(raw), evidence)...)
	}
	if len(issues) > 0 {
		return surfaceClaimIssuesError(issues)
	}
	return nil
}

func surfaceClaimScanFiles(root string, reportDirs []string) ([]string, error) {
	seen := map[string]bool{}
	var files []string
	addFile := func(path string) {
		clean := filepath.Clean(path)
		if seen[clean] {
			return
		}
		seen[clean] = true
		files = append(files, clean)
	}
	addPath := func(path string, required bool, reportRoot bool) error {
		info, err := os.Stat(path)
		if err != nil {
			if required {
				return err
			}
			return nil
		}
		if !info.IsDir() {
			if shouldScanSurfaceClaimFile(path) {
				addFile(path)
			}
			return nil
		}
		return filepath.WalkDir(path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if skipSurfaceClaimDir(path, reportRoot) {
					return filepath.SkipDir
				}
				return nil
			}
			if shouldScanSurfaceClaimFile(path) {
				addFile(path)
			}
			return nil
		})
	}
	for _, rel := range defaultSurfaceClaimScanPaths {
		if err := addPath(filepath.Join(root, filepath.FromSlash(rel)), false, false); err != nil {
			return nil, err
		}
	}
	for _, reportDir := range reportDirs {
		path := filepath.Clean(reportDir)
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if err := addPath(path, true, true); err != nil {
			return nil, fmt.Errorf("scan report-dir %s: %w", reportDir, err)
		}
	}
	sort.Strings(files)
	return files, nil
}

func skipSurfaceClaimDir(path string, reportRoot bool) bool {
	name := filepath.Base(path)
	switch name {
	case ".git", ".cache", ".workflow", "dumps", "graphify-out", "node_modules", "vendor":
		return true
	case "reports":
		return !reportRoot
	default:
		return false
	}
}

func shouldScanSurfaceClaimFile(path string) bool {
	base := filepath.Base(path)
	if strings.HasSuffix(base, "_test.go") {
		return false
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".go", ".json", ".md", ".sh", ".tetra", ".txt", ".yaml", ".yml":
		return true
	default:
		return false
	}
}

func currentSurfaceClaimGitHead(root string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func relativeSurfaceClaimPath(root string, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
