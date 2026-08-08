package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func validateArtifactHashManifest(path string) []string {
	label := "artifact hash manifest"
	if strings.TrimSpace(path) == "" {
		return []string{"--artifact-hashes is required"}
	}
	manifest, issues := readArtifactHashManifest(path, label)
	if len(issues) > 0 {
		return issues
	}
	issues = append(issues, validateArtifactHashManifestEnvelope(label, manifest)...)
	if len(issues) > 0 {
		return issues
	}

	root, manifestRel, rootIssues := resolveArtifactHashManifestRoot(path, manifest, label)
	if len(rootIssues) > 0 {
		return rootIssues
	}
	seen, rowIssues := validateArtifactHashManifestRows(label, root, manifest.Artifacts)
	issues = append(issues, rowIssues...)
	issues = append(issues, validateArtifactHashManifestActualPaths(label, root, manifestRel, seen)...)
	return issues
}

func readArtifactHashManifest(
	path string,
	label string,
) (artifactHashManifest, []string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return artifactHashManifest{}, []string{fmt.Sprintf("%s: %v", label, err)}
	}
	var manifest artifactHashManifest
	if err := decodeStrictJSON(raw, &manifest); err != nil {
		return artifactHashManifest{}, []string{fmt.Sprintf("%s: %v", label, err)}
	}
	return manifest, nil
}

func validateArtifactHashManifestEnvelope(
	label string,
	manifest artifactHashManifest,
) []string {
	var issues []string
	if manifest.Schema != artifactHashManifestSchema {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s schema = %q, want %s",
				label,
				manifest.Schema,
				artifactHashManifestSchema,
			),
		)
	}
	if strings.TrimSpace(manifest.Root) == "" {
		issues = append(issues, label+" root must not be empty")
	} else if filepath.IsAbs(
		manifest.Root,
	) || strings.Contains(
		filepath.ToSlash(manifest.Root),
		"..",
	) {
		issues = append(issues, fmt.Sprintf("%s root = %q is unsafe", label, manifest.Root))
	}
	if len(manifest.Artifacts) == 0 {
		issues = append(issues, label+" artifacts must not be empty")
	}
	return issues
}

func resolveArtifactHashManifestRoot(
	path string,
	manifest artifactHashManifest,
	label string,
) (string, string, []string) {
	root := filepath.Join(filepath.Dir(path), filepath.FromSlash(manifest.Root))
	manifestRel, err := filepath.Rel(root, path)
	if err != nil {
		return "", "", []string{fmt.Sprintf("%s: %v", label, err)}
	}
	return root, filepath.ToSlash(manifestRel), nil
}

func validateArtifactHashManifestRows(
	label string,
	root string,
	artifacts []artifactHashManifestRow,
) (map[string]bool, []string) {
	seen := map[string]bool{}
	lastPath := ""
	var issues []string
	for _, artifact := range artifacts {
		artifactPath := strings.TrimSpace(artifact.Path)
		if artifactPath == "" {
			issues = append(issues, label+" artifact missing path")
			continue
		}
		if filepath.IsAbs(artifactPath) || strings.Contains(filepath.ToSlash(artifactPath), "..") {
			issues = append(
				issues,
				fmt.Sprintf("%s artifact path %q is unsafe", label, artifactPath),
			)
			continue
		}
		if lastPath != "" && artifactPath < lastPath {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s artifacts must be sorted by path: %s appears before %s",
					label,
					artifactPath,
					lastPath,
				),
			)
		}
		lastPath = artifactPath
		if seen[artifactPath] {
			issues = append(
				issues,
				fmt.Sprintf("%s duplicate artifact path %s", label, artifactPath),
			)
			continue
		}
		seen[artifactPath] = true
		if artifact.Size < 0 {
			issues = append(
				issues,
				fmt.Sprintf("%s artifact %s has negative size", label, artifactPath),
			)
		}
		if err := validateArtifactSHA256(artifact.SHA256, artifactPath); err != nil {
			issues = append(issues, fmt.Sprintf("%s: %v", label, err))
			continue
		}
		actual, err := hashArtifact(root, artifactPath)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s artifact %s: %v", label, artifactPath, err))
			continue
		}
		if actual.Size != artifact.Size {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s size mismatch for %s: got %d want %d",
					label,
					artifactPath,
					actual.Size,
					artifact.Size,
				),
			)
		}
		if actual.SHA256 != artifact.SHA256 {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s sha256 mismatch for %s: got %s want %s",
					label,
					artifactPath,
					actual.SHA256,
					artifact.SHA256,
				),
			)
		}
		if actual.Schema != artifact.Schema {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s schema mismatch for %s: got %q want %q",
					label,
					artifactPath,
					actual.Schema,
					artifact.Schema,
				),
			)
		}
	}
	return seen, issues
}

func validateArtifactHashManifestActualPaths(
	label string,
	root string,
	manifestRel string,
	seen map[string]bool,
) []string {
	var issues []string
	actualPaths, err := listArtifactPaths(root, manifestRel)
	if err != nil {
		issues = append(issues, fmt.Sprintf("%s: %v", label, err))
		return issues
	}
	for _, actualPath := range actualPaths {
		if !seen[actualPath] {
			issues = append(
				issues,
				fmt.Sprintf("%s missing listed hash for artifact %s", label, actualPath),
			)
		}
	}
	return issues
}

func evidenceArtifactPaths(options validateOptions) []string {
	paths := []string{options.TargetsReport}
	for _, input := range options.TargetReports {
		paths = append(paths, input.ABIReport, input.AtomicReport, input.FuzzReport)
	}
	for _, input := range options.RunnerReports {
		paths = append(paths, input.Report)
	}
	if strings.TrimSpace(options.BrutalReport) != "" {
		paths = append(paths, options.BrutalReport)
	}
	return paths
}

func validateArtifactHashManifestCoversEvidence(
	manifestPath string,
	evidencePaths []string,
) []string {
	label := "artifact hash manifest"
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil
	}
	var manifest artifactHashManifest
	if err := decodeStrictJSON(raw, &manifest); err != nil {
		return nil
	}
	if strings.TrimSpace(manifest.Root) == "" || filepath.IsAbs(manifest.Root) ||
		strings.Contains(filepath.ToSlash(manifest.Root), "..") {
		return nil
	}
	root := filepath.Clean(
		filepath.Join(filepath.Dir(manifestPath), filepath.FromSlash(manifest.Root)),
	)
	root, err = filepath.Abs(root)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", label, err)}
	}
	seen := map[string]bool{}
	for _, artifact := range manifest.Artifacts {
		seen[filepath.ToSlash(strings.TrimSpace(artifact.Path))] = true
	}

	var issues []string
	for _, path := range evidencePaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			issues = append(
				issues,
				fmt.Sprintf("%s does not cover required evidence file %s: %v", label, path, err),
			)
			continue
		}
		rel, err := filepath.Rel(root, absPath)
		if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
			rel == ".." ||
			filepath.IsAbs(rel) {
			issues = append(
				issues,
				fmt.Sprintf("%s does not cover required evidence file %s", label, path),
			)
			continue
		}
		rel = filepath.ToSlash(rel)
		if !seen[rel] {
			issues = append(
				issues,
				fmt.Sprintf("%s does not cover required evidence file %s", label, path),
			)
		}
	}
	return issues
}

func validateArtifactSHA256(value string, path string) error {
	if !strings.HasPrefix(value, "sha256:") {
		return fmt.Errorf("artifact %s has invalid sha256 format %q", path, value)
	}
	hexPart := strings.TrimPrefix(value, "sha256:")
	if len(hexPart) != 64 {
		return fmt.Errorf("artifact %s sha256 must contain 64 hex chars", path)
	}
	for _, ch := range hexPart {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return fmt.Errorf("artifact %s sha256 has non-hex characters", path)
		}
	}
	return nil
}

func hashArtifact(root, rel string) (artifactHashManifestRow, error) {
	path := filepath.Join(root, filepath.FromSlash(rel))
	file, err := os.Open(path)
	if err != nil {
		return artifactHashManifestRow{}, err
	}
	defer file.Close()
	h := sha256.New()
	size, err := io.Copy(h, file)
	if err != nil {
		return artifactHashManifestRow{}, err
	}
	return artifactHashManifestRow{
		Path:   filepath.ToSlash(rel),
		SHA256: "sha256:" + hex.EncodeToString(h.Sum(nil)),
		Size:   size,
		Schema: artifactJSONSchema(path),
	}, nil
}

func listArtifactPaths(root, manifestRel string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == manifestRel {
			return nil
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

func artifactJSONSchema(path string) string {
	if filepath.Ext(path) != ".json" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var envelope struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return ""
	}
	return envelope.Schema
}
