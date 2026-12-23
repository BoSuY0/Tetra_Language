package repohealth

import (
	"path/filepath"
	"strings"
)

type FileClass string

const (
	ClassProduction       FileClass = "production"
	ClassTest             FileClass = "test"
	ClassScript           FileClass = "script"
	ClassDocumentation    FileClass = "documentation"
	ClassWorkflowOrConfig FileClass = "workflow_or_config"
	ClassGenerated        FileClass = "generated"
	ClassFixture          FileClass = "fixture"
	ClassEvidence         FileClass = "evidence"
	ClassArchive          FileClass = "archive"
	ClassDump             FileClass = "dump"
	ClassVendorOrExternal FileClass = "vendor_or_external"
	ClassUnknown          FileClass = "unknown"
)

type Classification struct {
	Class      FileClass `json:"class"`
	Reason     string    `json:"reason"`
	Maintained bool      `json:"maintained"`
}

func ClassifyPath(rel string) Classification {
	rel = NormalizeRelativePath(rel)
	lower := strings.ToLower(rel)
	ext := strings.ToLower(filepath.Ext(rel))
	name := filepath.Base(rel)

	class := ClassUnknown
	reason := "no classification rule matched"

	switch {
	case rel == "." || rel == "":
		class, reason = ClassUnknown, "empty path"
	case strings.HasPrefix(lower, ".codegraph/") ||
		strings.HasPrefix(lower, ".codegraph-tool/") ||
		strings.Contains(lower, "/__pycache__/") ||
		strings.Contains(lower, "/build/"):
		class, reason = ClassGenerated, "local or generated build path"
	case strings.HasPrefix(lower, "vendor/") || strings.Contains(lower, "/vendor/"):
		class, reason = ClassVendorOrExternal, "vendor path"
	case strings.HasPrefix(lower, "tools/roadmapexec/capsule/") ||
		strings.HasPrefix(lower, "assets/") ||
		strings.Contains(lower, "/licenses/"):
		class, reason = ClassVendorOrExternal, "bundled runtime or external asset"
	case strings.HasPrefix(lower, "dumps/") || strings.Contains(lower, "/dumps/"):
		class, reason = ClassDump, "dump path"
	case strings.HasPrefix(lower, ".tmp/") ||
		strings.HasPrefix(lower, "reports/") ||
		strings.Contains(lower, "/logs/") ||
		name == "coverage.out":
		class, reason = ClassEvidence, "local evidence path"
	case strings.HasPrefix(lower, "docs/generated/") || strings.Contains(lower, "/generated/"):
		class, reason = ClassGenerated, "generated path"
	case strings.HasPrefix(lower, "testdata/") && (ext == ".in" || ext == ".t4src") ||
		strings.Contains(lower, "/testdata/") || strings.Contains(lower, "/fixtures/"):
		class, reason = ClassFixture, "fixture path"
	case strings.Contains(lower, "/archive/") || strings.Contains(lower, "/legacy/"):
		class, reason = ClassArchive, "archive or legacy path"
	case name == ".git" || name == ".gitignore" || name == ".ignore" ||
		name == ".gitattributes" || ext == ".dockerignore":
		class, reason = ClassWorkflowOrConfig, "ignore/config file"
	case name == "Kbuild" || name == "Cargo.lock" || ext == ".dockerfile" ||
		ext == ".conf" || ext == ".config" || ext == ".fragment" || ext == ".workspace" ||
		ext == ".list" || ext == ".sha256":
		class, reason = ClassWorkflowOrConfig, "build, dependency or verification input"
	case strings.HasPrefix(lower, "tetra-compiler/seed/") && ext == ".gz" ||
		strings.HasPrefix(lower, "tetra-compiler/runtime/") && ext == ".index" ||
		strings.HasPrefix(lower, "packages/tetra-surface/objects/") && (ext == ".o" || ext == ".tobj"):
		class, reason = ClassGenerated, "compiler seed, verified index or runtime object"
	case strings.HasPrefix(lower, "editors/") && (ext == ".png" || ext == ".svg"):
		class, reason = ClassProduction, "editor artwork"
	case ext == ".tdx" || ext == ".t4src":
		class, reason = ClassProduction, "Tetra application or portable source"
	case strings.HasPrefix(lower, ".github/") ||
		ext == ".yml" ||
		ext == ".yaml" ||
		ext == ".toml" ||
		ext == ".template":
		class, reason = ClassWorkflowOrConfig, "workflow/config extension"
	case ext == ".go" && strings.HasSuffix(lower, "_test.go"):
		class, reason = ClassTest, "Go test file"
	case ext == ".py" && (strings.Contains(lower, "/tests/") || strings.HasPrefix(name, "test_")):
		class, reason = ClassTest, "Python test file"
	case ext == ".go":
		class, reason = ClassProduction, "Go source"
	case ext == ".tetra" || ext == ".t4" || ext == ".capsule" || ext == ".toon":
		class, reason = ClassProduction, "Tetra source"
	case ext == ".py" ||
		ext == ".zig" || ext == ".s" || ext == ".inc" || ext == ".tmpl" ||
		ext == ".scm" || ext == ".vert" || ext == ".frag" ||
		ext == ".c" ||
		ext == ".h" ||
		ext == ".ld" ||
		ext == ".comp" ||
		ext == ".cpp" ||
		ext == ".rs" ||
		ext == ".rb" ||
		ext == ".css" ||
		ext == ".html" ||
		ext == ".js" ||
		ext == ".mjs" ||
		ext == ".ts":
		class, reason = ClassProduction, "source or web asset"
	case ext == ".sql":
		class, reason = ClassScript, "SQL setup script"
	case ext == ".patch":
		class, reason = ClassScript, "source patch"
	case ext == ".sh" || ext == ".bash" || ext == ".ps1" || strings.HasPrefix(lower, "scripts/"):
		class, reason = ClassScript, "script path or extension"
	case ext == ".md" || ext == ".txt" || strings.HasPrefix(lower, "docs/"):
		class, reason = ClassDocumentation, "documentation path or extension"
	case ext == ".json":
		if strings.HasPrefix(lower, "docs/schemas/") {
			class, reason = ClassWorkflowOrConfig, "schema/config"
		} else {
			class, reason = ClassEvidence, "JSON artifact or baseline"
		}
	case ext == ".wasm" || ext == ".pyc" || rel == "t" || rel == "tetra":
		class, reason = ClassGenerated, "generated binary artifact"
	case name == "go.mod" ||
		name == "go.sum" ||
		name == "go.work" ||
		name == "go.work.sum" ||
		name == "Dockerfile" ||
		name == "LICENSE":
		class, reason = ClassWorkflowOrConfig, "project metadata"
	}

	return Classification{
		Class:      class,
		Reason:     reason,
		Maintained: IsMaintainedClass(class),
	}
}

func IsMaintainedClass(class FileClass) bool {
	switch class {
	case ClassProduction,
		ClassTest,
		ClassScript,
		ClassDocumentation,
		ClassWorkflowOrConfig:
		return true
	default:
		return false
	}
}
