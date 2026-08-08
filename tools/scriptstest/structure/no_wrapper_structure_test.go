package structure

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestNoWrapperTargetDirectoriesHaveReadmes(t *testing.T) {
	root := repoRoot(t)
	requiredReadmes := []string{
		"scripts/README.md",
		"scripts/ci/README.md",
		"scripts/dev/README.md",
		"scripts/release/README.md",
		"scripts/tools/README.md",
		"cli/internal/README.md",
	}

	for _, rel := range requiredReadmes {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("%s must exist: %v", rel, err)
		}
		if info.IsDir() {
			t.Fatalf("%s must be a README file, got directory", rel)
		}
		if info.Size() == 0 {
			t.Fatalf("%s must document the target directory boundary", rel)
		}
	}
}

func TestNoWrapperScriptstestDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "tools/scriptstest")
}

func TestNoWrapperReleaseDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "scripts/release")
}

func TestNoWrapperCompilerTestDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "compiler/tests")
	assertChildDirectoriesHaveReadmes(t, "compiler/testdata")
}

func TestNoWrapperToolAndExampleDirectoriesHaveReadmes(t *testing.T) {
	assertChildDirectoriesHaveReadmes(t, "tools/validators")
	assertChildDirectoriesHaveReadmes(t, "examples/smoke")
}

func assertChildDirectoriesHaveReadmes(t *testing.T, parentRel string) {
	t.Helper()

	root := repoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(parentRel), "*"))
	if err != nil {
		t.Fatalf("glob %s child directories: %v", parentRel, err)
	}

	var missing []string
	for _, match := range matches {
		info, err := os.Stat(match)
		if err != nil {
			t.Fatalf("stat child directory %s: %v", match, err)
		}
		if !info.IsDir() {
			continue
		}

		readmePath := filepath.Join(match, "README.md")
		readmeInfo, err := os.Stat(readmePath)
		if err != nil {
			rel, relErr := filepath.Rel(root, readmePath)
			if relErr != nil {
				t.Fatalf("relativize child README %s: %v", readmePath, relErr)
			}
			missing = append(missing, rel)
			continue
		}
		if readmeInfo.IsDir() || readmeInfo.Size() == 0 {
			rel, relErr := filepath.Rel(root, readmePath)
			if relErr != nil {
				t.Fatalf("relativize child README %s: %v", readmePath, relErr)
			}
			missing = append(missing, rel)
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf(
			"every %s child directory must document its boundary: %s",
			parentRel,
			strings.Join(missing, ", "),
		)
	}
}

func TestNoWrapperRootScriptEntryPointsAreRemoved(t *testing.T) {
	root := repoRoot(t)
	entries, err := os.ReadDir(filepath.Join(root, "scripts"))
	if err != nil {
		t.Fatalf("read scripts directory: %v", err)
	}

	var rootFiles []string
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "README.md" {
			continue
		}
		path := filepath.Join(root, "scripts", entry.Name())
		info, err := entry.Info()
		if err != nil {
			t.Fatalf("stat scripts root file %s: %v", path, err)
		}
		if strings.HasSuffix(entry.Name(), ".sh") || info.Mode().Perm()&0111 != 0 ||
			hasShebang(t, path) {
			rootFiles = append(rootFiles, filepath.Join("scripts", entry.Name()))
		}
	}
	if len(rootFiles) > 0 {
		sort.Strings(rootFiles)
		t.Fatalf(
			"root-level scripts entrypoint wrappers must be removed; found: %s",
			strings.Join(rootFiles, ", "),
		)
	}
}

func TestCompatibilityScriptWrappersHaveMetadata(t *testing.T) {
	root := repoRoot(t)
	wrappers := map[string]string{
		"scripts/release/v0.4.0_0/gate.sh": "scripts/release/v0.4.0_0/README.md",
	}
	required := []string{
		"Compatibility-Owner: release",
		"Compatibility-Reason: downstream automation still calls this stable alias",
		"Compatibility-Expires: 2026-12-31",
		"Canonical-Entrypoint: scripts/release/post_v0_4/wasm-ui-gui-production-gate.sh",
	}

	for scriptRel, readmeRel := range wrappers {
		for _, rel := range []string{scriptRel, readmeRel} {
			raw, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				t.Fatalf("read compatibility wrapper metadata file %s: %v", rel, err)
			}
			text := string(raw)
			for _, want := range required {
				if !strings.Contains(text, want) {
					t.Fatalf("compatibility wrapper metadata file %s missing %q", rel, want)
				}
			}
		}
	}
}

func TestMaintainedScriptsHaveUsageText(t *testing.T) {
	root := repoRoot(t)
	scriptsRoot := filepath.Join(root, "scripts")
	var missing []string

	err := filepath.Walk(scriptsRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		if !isUsageCheckedScript(path) {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ToLower(string(raw))
		if strings.Contains(text, "usage:") || strings.Contains(text, "usage()") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		missing = append(missing, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("scan scripts for usage text: %v", err)
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("maintained scripts must include usage text: %s", strings.Join(missing, ", "))
	}
}

func TestAPIDiffReportToolScriptsStayUnderHardCeiling(t *testing.T) {
	root := repoRoot(t)
	patterns := []string{
		filepath.Join(root, "scripts", "tools", "api_diff_report.mjs"),
		filepath.Join(root, "scripts", "tools", "api_diff_report", "*.mjs"),
	}

	var matches []string
	for _, pattern := range patterns {
		globbed, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("glob api diff report tool scripts: %v", err)
		}
		matches = append(matches, globbed...)
	}
	if len(matches) == 0 {
		t.Fatal("api diff report tool script must exist")
	}

	var oversized []string
	for _, match := range matches {
		raw, err := os.ReadFile(match)
		if err != nil {
			t.Fatalf("read api diff report tool script %s: %v", match, err)
		}
		lines := physicalLineCount(string(raw))
		if lines <= 400 {
			continue
		}
		rel, err := filepath.Rel(root, match)
		if err != nil {
			t.Fatalf("relativize api diff report tool script %s: %v", match, err)
		}
		oversized = append(oversized, filepath.ToSlash(rel))
	}
	if len(oversized) > 0 {
		sort.Strings(oversized)
		t.Fatalf(
			"api diff report tool scripts must stay under 400 lines: %s",
			strings.Join(oversized, ", "),
		)
	}
}

func physicalLineCount(text string) int {
	if text == "" {
		return 0
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines
}

func isUsageCheckedScript(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bash", ".js", ".mjs", ".ps1", ".py", ".sh":
		return true
	default:
		return false
	}
}

func TestRootSmokeReportsLiveUnderReports(t *testing.T) {
	root := repoRoot(t)
	smokeReports := []string{
		"smoke_linux.json",
		"smoke_linux_islands_debug.json",
		"smoke_macos_build.json",
		"smoke_windows_build.json",
	}
	for _, name := range smokeReports {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			t.Fatalf("%s must live under reports/smoke/runtime, not repository root", name)
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat root smoke report %s: %v", name, err)
		}

		canonical := filepath.Join(root, "reports", "smoke", "runtime", name)
		raw, err := os.ReadFile(canonical)
		if err != nil {
			t.Fatalf("read canonical smoke report %s: %v", name, err)
		}
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatalf("canonical smoke report %s must remain valid JSON: %v", name, err)
		}
		for _, field := range []string{"target", "host", "version", "cases"} {
			if _, ok := payload[field]; !ok {
				t.Fatalf("canonical smoke report %s missing %s", name, field)
			}
		}
	}
}

func TestRootDumpGeneratorIsConsolidatedIntoToolCommand(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{"create_dumps.go", "create_dumps_test.go"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Fatalf("%s must not live in the repository root; use tools/cmd/dump-project", rel)
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat root dump generator %s: %v", rel, err)
		}
	}

	for _, rel := range []string{
		"tools/cmd/dump-project/main.go",
		"tools/cmd/dump-project/main_test.go",
		"scripts/dev/dump-project.sh",
	} {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("canonical dump-project path %s must exist: %v", rel, err)
		}
		if info.IsDir() {
			t.Fatalf("canonical dump-project path %s must be a file", rel)
		}
	}
}

func TestRootCompilerAnalysisDocsLiveUnderAudits(t *testing.T) {
	root := repoRoot(t)
	rootRel := "Tetra_Analyz_Compilier-Verify.md"
	if _, err := os.Stat(filepath.Join(root, rootRel)); err == nil {
		t.Fatalf("%s must live under docs/audits/compiler, not repository root", rootRel)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat root compiler analysis doc %s: %v", rootRel, err)
	}

	canonicalRel := "docs/audits/compiler/proof-validation-audit.md"
	canonicalPath := filepath.Join(root, canonicalRel)
	info, err := os.Stat(canonicalPath)
	if err != nil {
		t.Fatalf("canonical compiler analysis doc %s must exist: %v", canonicalRel, err)
	}
	if info.IsDir() || info.Size() == 0 {
		t.Fatalf("canonical compiler analysis doc %s must be a non-empty file", canonicalRel)
	}
}

func TestRootBugLedgersLiveUnderProjectIssues(t *testing.T) {
	root := repoRoot(t)
	canonical := map[string]string{
		"TetraProjects_Bugs.md": "docs/project/issues/microservice-bug-hunt-ledger.md",
		"Tetra_BUGS.md":         "docs/project/issues/tetra-bugs-fixed-ledger.md",
	}

	for rootRel, canonicalRel := range canonical {
		if _, err := os.Stat(filepath.Join(root, rootRel)); err == nil {
			t.Fatalf("%s must live under docs/project/issues, not repository root", rootRel)
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat root bug ledger %s: %v", rootRel, err)
		}

		raw, err := os.ReadFile(filepath.Join(root, canonicalRel))
		if err != nil {
			t.Fatalf("read canonical bug ledger %s: %v", canonicalRel, err)
		}
		text := string(raw)
		for _, want := range []string{"status: historical", "scope: fixed bug ledger"} {
			if !strings.Contains(text, want) {
				t.Fatalf("canonical bug ledger %s missing metadata %q", canonicalRel, want)
			}
		}
	}

	indexRel := "docs/project/issues/README.md"
	info, err := os.Stat(filepath.Join(root, indexRel))
	if err != nil {
		t.Fatalf("canonical issue index %s must exist: %v", indexRel, err)
	}
	if info.IsDir() || info.Size() == 0 {
		t.Fatalf("canonical issue index %s must be a non-empty file", indexRel)
	}
}

func TestRootWorkflowMemoryDocsLiveUnderProjectDocs(t *testing.T) {
	root := repoRoot(t)
	canonical := map[string]string{
		"ATTEMPTS.md": "docs/project/history/surface-morph-rendered-beauty-attempts.md",
		"CONTROL.md":  "docs/project/governance/surface-morph-rendered-beauty-control.md",
		"NOTES.md":    "docs/project/history/surface-morph-rendered-beauty-notes.md",
		"PLAN.md": filepath.Join(
			"docs/plans/2026-06/structure-and-morph",
			"surface-morph-rendered-beauty/execution-state.md",
		),
	}

	for rootRel, canonicalRel := range canonical {
		if _, err := os.Stat(filepath.Join(root, rootRel)); err == nil {
			t.Fatalf("%s must live in canonical project docs, not repository root", rootRel)
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat root workflow memory doc %s: %v", rootRel, err)
		}

		raw, err := os.ReadFile(filepath.Join(root, canonicalRel))
		if err != nil {
			t.Fatalf("read canonical workflow memory doc %s: %v", canonicalRel, err)
		}
		text := string(raw)
		for _, want := range []string{"status: historical", "scope: Surface Morph rendered beauty"} {
			if !strings.Contains(text, want) {
				t.Fatalf("canonical workflow memory doc %s missing metadata %q", canonicalRel, want)
			}
		}
	}

	for _, indexRel := range []string{
		"docs/project/README.md",
		"docs/project/history/README.md",
		"docs/project/governance/README.md",
		"docs/plans/2026-06/structure-and-morph/surface-morph-rendered-beauty/README.md",
	} {
		info, err := os.Stat(filepath.Join(root, indexRel))
		if err != nil {
			t.Fatalf("canonical workflow memory index %s must exist: %v", indexRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("canonical workflow memory index %s must be a non-empty file", indexRel)
		}
	}
}

func TestCurrentSupportedSurfaceLegacyPathIsStub(t *testing.T) {
	root := repoRoot(t)
	legacyRel := "docs/spec/current_supported_surface.md"
	canonicalRel := "docs/spec/core/current_supported_surface.md"

	raw, err := os.ReadFile(filepath.Join(root, legacyRel))
	if err != nil {
		t.Fatalf("read legacy current supported surface path %s: %v", legacyRel, err)
	}
	text := string(raw)
	if len(raw) > 2000 {
		t.Fatalf("%s must be a compact compatibility stub, got %d bytes", legacyRel, len(raw))
	}
	for _, want := range []string{
		"status: historical",
		"compatibility_stub: true",
		"owner: docs",
		"expires: 2026-12-31",
		canonicalRel,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("legacy current supported surface stub missing %q", want)
		}
	}

	info, err := os.Stat(filepath.Join(root, canonicalRel))
	if err != nil {
		t.Fatalf("canonical current supported surface %s must exist: %v", canonicalRel, err)
	}
	if info.IsDir() || info.Size() == 0 {
		t.Fatalf("canonical current supported surface %s must be a non-empty file", canonicalRel)
	}
}

func TestDocsPlanTreeIsConsolidatedIntoDocsPlans(t *testing.T) {
	root := repoRoot(t)
	if _, err := os.Stat(filepath.Join(root, "docs", "plan")); err == nil {
		t.Fatalf("docs/plan must be consolidated into docs/plans")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat docs/plan: %v", err)
	}

	requiredIndexes := []string{
		"docs/plans/2026-06/compiler/README.md",
		"docs/plans/2026-06/contract-driven-release-validation/README.md",
		"docs/plans/2026-06/contract-platform/README.md",
		"docs/plans/2026-06/memory/README.md",
		"docs/plans/2026-06/native-surface/README.md",
		"docs/plans/2026-06/quality/README.md",
		"docs/plans/2026-06/surface-electron/README.md",
	}
	for _, rel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("canonical plan index %s must exist: %v", rel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("canonical plan index %s must be a non-empty file", rel)
		}
	}
}

func TestDocsPlansRootLooseJunePlansAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "docs", "plans", "2026-06-*.md"))
	if err != nil {
		t.Fatalf("glob docs/plans root June plans: %v", err)
	}
	if len(matches) > 0 {
		var rels []string
		for _, match := range matches {
			rel, relErr := filepath.Rel(root, match)
			if relErr != nil {
				t.Fatalf("relativize loose plan %s: %v", match, relErr)
			}
			rels = append(rels, filepath.ToSlash(rel))
		}
		sort.Strings(rels)
		t.Fatalf(
			"loose June plans must live under thematic docs/plans/2026-06 directories: %s",
			strings.Join(rels, ", "),
		)
	}

	requiredIndexes := []string{
		"docs/plans/2026-06/actors-memory/root/README.md",
		"docs/plans/2026-06/benchmark-vnext/root-backend/README.md",
		"docs/plans/2026-06/benchmark-vnext/root-runtime/README.md",
		"docs/plans/2026-06/product-memory-toon/root/README.md",
		"docs/plans/2026-06/structure-and-morph/root/README.md",
	}
	for _, rel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("root-requested plan index %s must exist: %v", rel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root-requested plan index %s must be a non-empty file", rel)
		}
	}
}

func TestDocsAuditsRootMemoryIdealVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	matches, err := filepath.Glob(
		filepath.Join(root, "docs", "audits", "memory-ideal-vslice-*.md"),
	)
	if err != nil {
		t.Fatalf("glob docs/audits root memory ideal audits: %v", err)
	}
	if len(matches) > 0 {
		var rels []string
		for _, match := range matches {
			rel, relErr := filepath.Rel(root, match)
			if relErr != nil {
				t.Fatalf("relativize loose memory ideal audit %s: %v", match, relErr)
			}
			rels = append(rels, filepath.ToSlash(rel))
		}
		sort.Strings(rels)
		t.Fatalf(
			"root memory ideal audit variants must live under docs/audits/memory/root-v*: %s",
			strings.Join(rels, ", "),
		)
	}

	requiredIndexes := []string{
		"docs/audits/memory/root-v0-v1/README.md",
		"docs/audits/memory/root-v2-v3/README.md",
		"docs/audits/memory/root-v4/README.md",
		"docs/audits/memory/root-v5-v6/README.md",
		"docs/audits/memory/root-v7/README.md",
		"docs/audits/memory/root-v8-v9/README.md",
		"docs/audits/memory/root-v10-v11/README.md",
	}
	for _, rel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("root memory ideal audit index %s must exist: %v", rel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root memory ideal audit index %s must be a non-empty file", rel)
		}
	}
}

func TestDocsAuditsRootRuntimeServiceVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	rootFiles := []string{
		"production-http-json-stack-v1.md",
		"production-postgres-driver-pool-v1.md",
		"region-aware-stdlib-v1.md",
		"runtime-hardening-v1.md",
	}

	var loose []string
	for _, name := range rootFiles {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits runtime service audit %s: %v", rel, err)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root runtime service audit variants must live under docs/audits/runtime/root-services: %s",
			strings.Join(loose, ", "),
		)
	}

	indexRel := "docs/audits/runtime/root-services/README.md"
	info, err := os.Stat(filepath.Join(root, indexRel))
	if err != nil {
		t.Fatalf("root runtime service audit index %s must exist: %v", indexRel, err)
	}
	if info.IsDir() || info.Size() == 0 {
		t.Fatalf("root runtime service audit index %s must be a non-empty file", indexRel)
	}
}

func TestDocsAuditsRootRuntimeActorVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	rootFiles := []string{
		"async-io-reactor-v1.md",
		"per-core-scheduler-v1.md",
		"thread-per-core-allocator-v1.md",
		"typed-actor-ownership-transfer-v1.md",
	}

	var loose []string
	for _, name := range rootFiles {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits runtime actor audit %s: %v", rel, err)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root runtime actor audit variants must live under "+
				"docs/audits/runtime/actors/root-runtime: %s",
			strings.Join(loose, ", "),
		)
	}

	indexRel := "docs/audits/runtime/actors/root-runtime/README.md"
	info, err := os.Stat(filepath.Join(root, indexRel))
	if err != nil {
		t.Fatalf("root runtime actor audit index %s must exist: %v", indexRel, err)
	}
	if info.IsDir() || info.Size() == 0 {
		t.Fatalf("root runtime actor audit index %s must be a non-empty file", indexRel)
	}
}

func TestDocsAuditsRootPerformanceVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	rootFiles := []string{
		"benchmark-matrix-hardening-v1.md",
		"claim-tiers-v1.md",
		"local-benchmark-tier1-v1.md",
		"performance-blocker-reports-v1.md",
	}

	var loose []string
	for _, name := range rootFiles {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits performance audit %s: %v", rel, err)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root performance audit variants must live under "+
				"docs/audits/performance/root-performance: %s",
			strings.Join(loose, ", "),
		)
	}

	indexRel := "docs/audits/performance/root-performance/README.md"
	info, err := os.Stat(filepath.Join(root, indexRel))
	if err != nil {
		t.Fatalf("root performance audit index %s must exist: %v", indexRel, err)
	}
	if info.IsDir() || info.Size() == 0 {
		t.Fatalf("root performance audit index %s must be a non-empty file", indexRel)
	}
}

func TestDocsAuditsRootCompilerBackendVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	canonical := map[string]string{
		"abi-verification-v1.md":                    "root-coverage",
		"backend-coverage-audit-v1.md":              "root-coverage",
		"backend-differential-validation-v1.md":     "root-validation",
		"register-backend-coverage-expansion-v1.md": "root-coverage",
		"translation-validation-v2.md":              "root-validation",
		"value-ssa-ir-v1.md":                        "root-coverage",
	}

	var loose []string
	for name, group := range canonical {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits compiler backend audit %s: %v", rel, err)
		}

		canonicalRel := filepath.Join("docs", "audits", "compiler", "backend", group, name)
		info, err := os.Stat(filepath.Join(root, canonicalRel))
		if err != nil {
			t.Fatalf("root compiler backend audit path %s must exist: %v", canonicalRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler backend audit path %s must be a non-empty file", canonicalRel)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root compiler backend audit variants must live under docs/audits/compiler/backend/root-*: %s",
			strings.Join(loose, ", "),
		)
	}

	requiredIndexes := []string{
		"docs/audits/compiler/backend/root-coverage/README.md",
		"docs/audits/compiler/backend/root-validation/README.md",
	}
	for _, indexRel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, indexRel))
		if err != nil {
			t.Fatalf("root compiler backend audit index %s must exist: %v", indexRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler backend audit index %s must be a non-empty file", indexRel)
		}
	}
}

func TestDocsAuditsRootCompilerLanguageVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	canonical := map[string]string{
		"default-layout-freedom-v1.md":         "root-surface",
		"first-class-callables-v1.md":          "root-surface",
		"formal-core-v1.md":                    "root-core",
		"full-feature-surface-audit-v1.md":     "root-surface",
		"protocol-trait-object-decision-v1.md": "root-surface",
		"stable-generic-collections-v1.md":     "root-surface",
	}

	var loose []string
	for name := range canonical {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits compiler language audit %s: %v", rel, err)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root compiler language audit variants must live under docs/audits/compiler/language/root-*: %s",
			strings.Join(loose, ", "),
		)
	}

	for name, group := range canonical {
		canonicalRel := filepath.Join("docs", "audits", "compiler", "language", group, name)
		info, err := os.Stat(filepath.Join(root, canonicalRel))
		if err != nil {
			t.Fatalf("root compiler language audit path %s must exist: %v", canonicalRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler language audit path %s must be a non-empty file", canonicalRel)
		}
	}

	requiredIndexes := []string{
		"docs/audits/compiler/language/root-core/README.md",
		"docs/audits/compiler/language/root-surface/README.md",
	}
	for _, indexRel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, indexRel))
		if err != nil {
			t.Fatalf("root compiler language audit index %s must exist: %v", indexRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler language audit index %s must be a non-empty file", indexRel)
		}
	}
}

func TestDocsAuditsRootCompilerSafetyVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	canonical := map[string]string{
		"fuzz-property-differential-v1.md": "root-gates",
		"lifetime-module-boundaries-v1.md": "root-borrow",
		"noalias-mutable-borrow-v1.md":     "root-borrow",
		"safe-borrow-returns-v1.md":        "root-borrow",
		"self-hosting-gate-v1.md":          "root-gates",
		"truthful_safe_values_audit.md":    "root-borrow",
	}

	var loose []string
	for name := range canonical {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits compiler safety audit %s: %v", rel, err)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root compiler safety audit variants must live under docs/audits/compiler/safety/root-*: %s",
			strings.Join(loose, ", "),
		)
	}

	for name, group := range canonical {
		canonicalRel := filepath.Join("docs", "audits", "compiler", "safety", group, name)
		info, err := os.Stat(filepath.Join(root, canonicalRel))
		if err != nil {
			t.Fatalf("root compiler safety audit path %s must exist: %v", canonicalRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler safety audit path %s must be a non-empty file", canonicalRel)
		}
	}

	requiredIndexes := []string{
		"docs/audits/compiler/safety/root-borrow/README.md",
		"docs/audits/compiler/safety/root-gates/README.md",
	}
	for _, indexRel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, indexRel))
		if err != nil {
			t.Fatalf("root compiler safety audit index %s must exist: %v", indexRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler safety audit index %s must be a non-empty file", indexRel)
		}
	}
}

func TestDocsAuditsRootCompilerOptimizerVariantsAreConsolidated(t *testing.T) {
	root := repoRoot(t)
	canonical := map[string]string{
		"inlining-specialization-v1.md":     "root-specialization",
		"optimizer-core-coverage-v1.md":     "root-passes",
		"optimizer-pass-contract-v1.md":     "root-passes",
		"pgo-lto-target-cpu-v1.md":          "root-passes",
		"specialization-machine-code-v1.md": "root-specialization",
		"vectorization-v1.md":               "root-passes",
	}

	var loose []string
	for name := range canonical {
		rel := filepath.Join("docs", "audits", name)
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			loose = append(loose, filepath.ToSlash(rel))
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat docs/audits compiler optimizer audit %s: %v", rel, err)
		}
	}
	if len(loose) > 0 {
		sort.Strings(loose)
		t.Fatalf(
			"root compiler optimizer audit variants must live under "+
				"docs/audits/compiler/optimizer/root-*: %s",
			strings.Join(loose, ", "),
		)
	}

	for name, group := range canonical {
		canonicalRel := filepath.Join("docs", "audits", "compiler", "optimizer", group, name)
		info, err := os.Stat(filepath.Join(root, canonicalRel))
		if err != nil {
			t.Fatalf("root compiler optimizer audit path %s must exist: %v", canonicalRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler optimizer audit path %s must be a non-empty file", canonicalRel)
		}
	}

	requiredIndexes := []string{
		"docs/audits/compiler/optimizer/root-passes/README.md",
		"docs/audits/compiler/optimizer/root-specialization/README.md",
	}
	for _, indexRel := range requiredIndexes {
		info, err := os.Stat(filepath.Join(root, indexRel))
		if err != nil {
			t.Fatalf("root compiler optimizer audit index %s must exist: %v", indexRel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compiler optimizer audit index %s must be a non-empty file", indexRel)
		}
	}
}

func TestDocsAuditsRootCompatibilityStabilityVariantIsConsolidated(t *testing.T) {
	root := repoRoot(t)
	rootRel := filepath.Join("docs", "audits", "compatibility-stability-v1.md")
	if _, err := os.Stat(filepath.Join(root, rootRel)); err == nil {
		t.Fatalf(
			"%s must live under docs/audits/security/root-compatibility, not docs/audits root",
			filepath.ToSlash(rootRel),
		)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat docs/audits root compatibility stability audit %s: %v", rootRel, err)
	}

	required := []string{
		"docs/audits/security/root-compatibility/README.md",
		"docs/audits/security/root-compatibility/compatibility-stability-v1.md",
	}
	for _, rel := range required {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("root compatibility stability audit path %s must exist: %v", rel, err)
		}
		if info.IsDir() || info.Size() == 0 {
			t.Fatalf("root compatibility stability audit path %s must be a non-empty file", rel)
		}
	}
}

func hasShebang(t *testing.T, path string) bool {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open scripts root file %s: %v", path, err)
	}
	defer file.Close()

	prefix := make([]byte, 2)
	n, err := file.Read(prefix)
	if err != nil && n == 0 {
		return false
	}
	return n == len(prefix) && string(prefix) == "#!"
}

func TestNoWrapperCompilerRootTestsAreDocumentedExceptions(t *testing.T) {
	root := repoRoot(t)
	allowed := map[string]bool{
		"abi_suite_test.go":                         true,
		"actors_capacity_test.go":                   true,
		"actors_declaration_state_test.go":          true,
		"actors_runtime_symbols_test.go":            true,
		"actors_scheduler_targets_test.go":          true,
		"actors_test.go":                            true,
		"actors_typed_messages_test.go":             true,
		"atomic_suite_test.go":                      true,
		"atomic_target_diagnostics_test.go":         true,
		"compatibility_stability_v1_test.go":        true,
		"compiler_build_helpers_test.go":            true,
		"compiler_core_runtime_test.go":             true,
		"compiler_examples_microservices_test.go":   true,
		"compiler_external_test.go":                 true,
		"compiler_interface_only_callable_test.go":  true,
		"compiler_interface_only_region_test.go":    true,
		"compiler_interface_only_resources_test.go": true,
		"compiler_language_world_test.go":           true,
		"compiler_pipeline_stage_test.go":           true,
		"compiler_suite_test.go":                    true,
		"compiler_targets_cache_test.go":            true,
		"compiler_test.go":                          true,
		"distributed_actor_runtime_test.go":         true,
		"explain_reports_alloc_test.go":             true,
		"explain_reports_bounds_test.go":            true,
		"explain_reports_memory_test.go":            true,
		"explain_reports_test.go":                   true,
		"feature_surface_audit_test.go":             true,
		"ffi_target_diagnostics_test.go":            true,
		"filesystem_runtime_test.go":                true,
		"first_class_callables_coverage_test.go":    true,
		"formal_core_v1_test.go":                    true,
		"fuzz_property_differential_v1_test.go":     true,
		"fuzz_suite_test.go":                        true,
		"link_object_contract_test.go":              true,
		"manifest_test.go":                          true,
		"memory_fuzz_oracle_v1_test.go":             true,
		"net_runtime_http_test.go":                  true,
		"net_runtime_linux_x64_epoll_test.go":       true,
		"net_runtime_linux_x64_socket_test.go":      true,
		"net_runtime_target_helpers_test.go":        true,
		"net_runtime_target_smoke_test.go":          true,
		"net_runtime_test.go":                       true,
		"plir_api_test.go":                          true,
		"protocol_trait_object_decision_test.go":    true,
		"ram_contract_build_test.go":                true,
		"reports_internal_test.go":                  true,
		"runtime_heap_telemetry_test.go":            true,
		"runtime_hardening_v1_test.go":              true,
		"runtime_override_test.go":                  true,
		"security_review_gate_v1_test.go":           true,
		"self_hosting_gate_v1_test.go":              true,
		"surface_runtime_test.go":                   true,
		"task_runtime_cancellation_actor_test.go":   true,
		"task_runtime_deadlines_test.go":            true,
		"task_runtime_group_cancel_test.go":         true,
		"task_runtime_helpers_test.go":              true,
		"task_runtime_lowering_test.go":             true,
		"task_runtime_targets_test.go":              true,
		"task_runtime_test.go":                      true,
		"tetra_bug_regression_test.go":              true,
		"translation_validation_v2_test.go":         true,
		"wasm_policy_test.go":                       true,
		"wasm_runtime_diagnostics_test.go":          true,
	}

	matches, err := filepath.Glob(filepath.Join(root, "compiler", "*_test.go"))
	if err != nil {
		t.Fatalf("glob compiler root tests: %v", err)
	}

	var unexpected []string
	for _, match := range matches {
		name := filepath.Base(match)
		if !allowed[name] {
			unexpected = append(unexpected, filepath.Join("compiler", name))
		}
	}
	if len(unexpected) > 0 {
		sort.Strings(unexpected)
		t.Fatalf(
			("compiler root tests must move under compiler/tests or be " +
				"documented in compiler/tests/README.md: %s"),
			strings.Join(unexpected, ", "),
		)
	}

	readmePath := filepath.Join(root, "compiler", "tests", "README.md")
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("read compiler/tests README: %v", err)
	}
	for name := range allowed {
		if !strings.Contains(string(readme), "`"+name+"`") {
			t.Fatalf(
				"compiler root test exception %s must be documented in compiler/tests/README.md",
				name,
			)
		}
	}
}
