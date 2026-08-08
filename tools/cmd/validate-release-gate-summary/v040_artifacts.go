package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validateV040ReleaseArtifacts(summary releaseGateSummary, reportDir string) error {
	manifestPath := filepath.Join(reportDir, "artifact-hashes.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(
				"passing v0.4.0 summary missing artifact hash manifest %s",
				manifestPath,
			)
		}
		return err
	}
	var manifest releaseArtifactHashesManifest
	if err := decodeStrictJSON(raw, &manifest); err != nil {
		return fmt.Errorf("artifact-hashes.json is invalid: %w", err)
	}
	if manifest.Schema != releaseArtifactHashesSchema {
		return fmt.Errorf(
			"artifact-hashes.json schema = %q, want %q",
			manifest.Schema,
			releaseArtifactHashesSchema,
		)
	}
	if manifest.Root != "." {
		return fmt.Errorf("artifact-hashes.json root = %q, want %q", manifest.Root, ".")
	}
	artifacts, err := collectReleaseHashArtifacts(manifest)
	if err != nil {
		return err
	}
	if err := validateV040RequiredArtifacts(artifacts); err != nil {
		return err
	}
	for _, step := range summary.Steps {
		log := filepath.ToSlash(step.Log)
		if _, ok := artifacts[log]; !ok {
			return fmt.Errorf(
				"passing v0.4.0 summary missing step log %s in artifact-hashes.json",
				log,
			)
		}
	}
	return validateV040SecurityReviewDetachedHash(reportDir, artifacts)
}

func collectReleaseHashArtifacts(
	manifest releaseArtifactHashesManifest,
) (map[string]releaseHashArtifact, error) {
	artifacts := make(map[string]releaseHashArtifact, len(manifest.Artifacts))
	lastPath := ""
	for _, artifact := range manifest.Artifacts {
		path := filepath.ToSlash(artifact.Path)
		if path == "" || filepath.IsAbs(artifact.Path) || strings.Contains(path, "..") {
			return nil, fmt.Errorf("unsafe artifact path %q in artifact-hashes.json", artifact.Path)
		}
		if _, ok := artifacts[path]; ok {
			return nil, fmt.Errorf("duplicate artifact path %q in artifact-hashes.json", path)
		}
		if lastPath != "" && path < lastPath {
			return nil, fmt.Errorf(
				"artifact-hashes.json artifacts must be sorted by path: %s appears before %s",
				path,
				lastPath,
			)
		}
		if err := validateReleaseHashArtifactMetadata(artifact, path); err != nil {
			return nil, err
		}
		lastPath = path
		artifacts[path] = artifact
	}
	return artifacts, nil
}

func validateV040RequiredArtifacts(artifacts map[string]releaseHashArtifact) error {
	for _, required := range v040RequiredArtifacts {
		artifact, ok := artifacts[required.Path]
		if !ok {
			return fmt.Errorf(
				"passing v0.4.0 summary missing required artifact %s in artifact-hashes.json",
				required.Path,
			)
		}
		if required.Schema != "" && artifact.Schema != required.Schema {
			return fmt.Errorf(
				"artifact %s schema = %q, want %q",
				required.Path,
				artifact.Schema,
				required.Schema,
			)
		}
	}
	return nil
}

func validateV040SecurityReviewDetachedHash(
	reportDir string,
	artifacts map[string]releaseHashArtifact,
) error {
	review, ok := artifacts[v040SecurityReviewArtifactPath]
	if !ok {
		return fmt.Errorf(
			"passing v0.4.0 summary missing required artifact %s in artifact-hashes.json",
			v040SecurityReviewArtifactPath,
		)
	}
	if _, ok := artifacts[v040SecurityReviewDetachedHashPath]; !ok {
		return fmt.Errorf(
			"passing v0.4.0 summary missing required artifact %s in artifact-hashes.json",
			v040SecurityReviewDetachedHashPath,
		)
	}
	path := filepath.Join(reportDir, filepath.FromSlash(v040SecurityReviewDetachedHashPath))
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(
				"passing v0.4.0 summary missing %s file",
				v040SecurityReviewDetachedHashPath,
			)
		}
		return err
	}
	line := strings.TrimSuffix(string(raw), "\n")
	if strings.ContainsAny(line, "\r\n") {
		return fmt.Errorf(
			"%s must contain exactly one detached hash line",
			v040SecurityReviewDetachedHashPath,
		)
	}
	expected := review.SHA256 + "  " + v040SecurityReviewArtifactPath
	if line != expected {
		return fmt.Errorf(
			"%s = %q, want %q",
			v040SecurityReviewDetachedHashPath,
			line,
			expected,
		)
	}
	return nil
}

func validateReleaseHashArtifactMetadata(artifact releaseHashArtifact, path string) error {
	if artifact.Size < 0 {
		return fmt.Errorf("artifact %s has negative size", path)
	}
	if !strings.HasPrefix(artifact.SHA256, "sha256:") {
		return fmt.Errorf("artifact %s has invalid sha256 format %q", path, artifact.SHA256)
	}
	hexPart := strings.TrimPrefix(artifact.SHA256, "sha256:")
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
