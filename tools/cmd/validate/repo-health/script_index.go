package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/repohealth"
)

const scriptIndexSchema = "tetra.repo-health.script-index.v1"

type scriptIndexReport struct {
	Schema        string             `json:"schema"`
	PolicyVersion string             `json:"policy_version"`
	GitHead       string             `json:"git_head"`
	Summary       map[string]int     `json:"summary"`
	Scripts       []scriptIndexEntry `json:"scripts"`
}

type scriptIndexEntry struct {
	Path                 string `json:"path"`
	Domain               string `json:"domain"`
	Runtime              string `json:"runtime"`
	PhysicalLines        int    `json:"physical_lines"`
	HasStrictMode        bool   `json:"has_strict_mode"`
	HasUsage             bool   `json:"has_usage"`
	HasCleanupTrap       bool   `json:"has_cleanup_trap"`
	CompatibilityWrapper bool   `json:"compatibility_wrapper"`
	CompatibilityOwner   string `json:"compatibility_owner,omitempty"`
	CompatibilityReason  string `json:"compatibility_reason,omitempty"`
	CompatibilityExpires string `json:"compatibility_expires,omitempty"`
	CanonicalEntrypoint  string `json:"canonical_entrypoint,omitempty"`
	OverHardCeiling      bool   `json:"over_hard_ceiling"`
}

func buildScriptIndexReport(cwd string, opts reportOptions) (scriptIndexReport, error) {
	files, err := repohealth.DiscoverFiles(cwd, repohealth.DiscoverConfig{
		Roots:       opts.Roots,
		ExcludeDirs: repohealth.StringSet(defaultExcludeDirs),
	})
	if err != nil {
		return scriptIndexReport{}, err
	}

	var entries []scriptIndexEntry
	for _, file := range files {
		if !isScriptIndexPath(file.RelPath) {
			continue
		}
		raw, err := os.ReadFile(file.AbsPath)
		if err != nil {
			return scriptIndexReport{}, err
		}
		text := string(raw)
		metrics := repohealth.MeasureText(raw, 100)
		entry := scriptIndexEntry{
			Path:                 file.RelPath,
			Domain:               scriptDomain(file.RelPath),
			Runtime:              scriptRuntime(file.RelPath, text),
			PhysicalLines:        metrics.PhysicalLines,
			HasStrictMode:        scriptHasStrictMode(text),
			HasUsage:             scriptHasUsage(text),
			HasCleanupTrap:       strings.Contains(text, "trap "),
			CompatibilityOwner:   scriptMetadata(text, "Compatibility-Owner"),
			CompatibilityReason:  scriptMetadata(text, "Compatibility-Reason"),
			CompatibilityExpires: scriptMetadata(text, "Compatibility-Expires"),
			CanonicalEntrypoint:  scriptMetadata(text, "Canonical-Entrypoint"),
			OverHardCeiling:      metrics.PhysicalLines > 400,
		}
		entry.CompatibilityWrapper = entry.CanonicalEntrypoint != "" || isExecAlias(text)
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path < entries[j].Path
	})

	summary := map[string]int{"script_files": len(entries)}
	for _, entry := range entries {
		if entry.CompatibilityWrapper {
			summary["compatibility_wrappers"]++
		}
		if entry.OverHardCeiling {
			summary["over_hard_ceiling"]++
		}
		if !entry.HasUsage {
			summary["missing_usage"]++
		}
		if entry.HasCleanupTrap {
			summary["cleanup_trap_files"]++
		}
	}

	return scriptIndexReport{
		Schema:        scriptIndexSchema,
		PolicyVersion: policyVersion,
		GitHead:       gitHead(cwd),
		Summary:       summary,
		Scripts:       entries,
	}, nil
}

func isScriptIndexPath(rel string) bool {
	rel = repohealth.NormalizeRelativePath(rel)
	if !strings.HasPrefix(rel, "scripts/") {
		return false
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".bash", ".js", ".mjs", ".ps1", ".py", ".sh":
		return true
	default:
		return false
	}
}

func scriptDomain(rel string) string {
	parts := strings.Split(repohealth.NormalizeRelativePath(rel), "/")
	if len(parts) < 2 || parts[0] != "scripts" || parts[1] == "" {
		return "root"
	}
	return parts[1]
}

func scriptRuntime(rel string, text string) string {
	firstLine := ""
	if lines := strings.SplitN(text, "\n", 2); len(lines) > 0 {
		firstLine = strings.ToLower(lines[0])
	}
	switch {
	case strings.Contains(firstLine, "bash"):
		return "bash"
	case strings.Contains(firstLine, "sh"):
		return "sh"
	case strings.Contains(firstLine, "python"):
		return "python"
	case strings.Contains(firstLine, "node"):
		return "node"
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".bash", ".sh":
		return "bash"
	case ".js", ".mjs":
		return "node"
	case ".ps1":
		return "pwsh"
	case ".py":
		return "python"
	default:
		return "unknown"
	}
}

func scriptHasStrictMode(text string) bool {
	return strings.Contains(text, "set -euo pipefail") ||
		strings.Contains(text, "Set-StrictMode")
}

func scriptHasUsage(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "usage:") || strings.Contains(lower, "usage()")
}

func scriptMetadata(text string, key string) string {
	prefixes := []string{key + ":", "# " + key + ":"}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, prefix := range prefixes {
			if strings.HasPrefix(trimmed, prefix) {
				return strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
			}
		}
	}
	return ""
}

func isExecAlias(text string) bool {
	hasExecAlias := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
			continue
		case trimmed == "set -euo pipefail":
			continue
		case strings.HasPrefix(trimmed, "script_dir=") || strings.HasPrefix(trimmed, "repo_root="):
			continue
		case strings.HasPrefix(trimmed, "exec bash ") &&
			strings.Contains(trimmed, "$repo_root/scripts/"):
			hasExecAlias = true
		default:
			return false
		}
	}
	return hasExecAlias
}
