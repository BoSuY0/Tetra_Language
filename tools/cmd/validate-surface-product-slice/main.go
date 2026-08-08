package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	productSliceSummarySchema = "tetra.surface.product-slice-summary.v1"
	productSliceReleaseScope  = "surface-v1-linux-web"
	productSliceProducer      = "scripts/release/surface/surface-product-slice-gate.sh"
	productSliceHashSchema    = "tetra.release-artifact-hashes.v1alpha1"
)

type productSliceOptions struct {
	ReportDir    string
	SummaryPath  string
	ManifestPath string
}

type productSliceSummary struct {
	Schema               string                  `json:"schema"`
	ReleaseScope         string                  `json:"release_scope"`
	Producer             string                  `json:"producer"`
	GitDirty             *bool                   `json:"git_dirty"`
	CommandLine          string                  `json:"command_line"`
	FlagshipSource       string                  `json:"flagship_source"`
	AppID                string                  `json:"app_id"`
	ArtifactHashManifest string                  `json:"artifact_hash_manifest"`
	ClaimScanner         string                  `json:"claim_scanner"`
	Manifest             string                  `json:"manifest"`
	Docs                 string                  `json:"docs"`
	ProductClaim         *bool                   `json:"product_claim"`
	FinalSignoff         *bool                   `json:"final_signoff"`
	Categories           []productSliceCategory  `json:"categories"`
	RequiredArtifacts    map[string]string       `json:"required_artifacts"`
	Nonclaims            []string                `json:"nonclaims"`
	Validations          productSliceValidations `json:"validations"`
	Pass                 bool                    `json:"pass"`
}

type productSliceCategory struct {
	Name         string `json:"name"`
	Status       string `json:"status"`
	SourceReport string `json:"source_report"`
	Evidence     string `json:"evidence"`
	Pass         bool   `json:"pass"`
}

type productSliceValidations struct {
	FlagshipRuntime string `json:"flagship_runtime"`
	DeveloperLoop   string `json:"developer_loop"`
	Package         string `json:"package"`
	Claims          string `json:"claims"`
	Manifest        string `json:"manifest"`
	Docs            string `json:"docs"`
	ArtifactHashes  string `json:"artifact_hashes"`
}

type productSliceHashManifest struct {
	Schema    string                     `json:"schema"`
	Artifacts []productSliceHashArtifact `json:"artifacts"`
}

type productSliceHashArtifact struct {
	Path string `json:"path"`
}

func main() {
	var opt productSliceOptions
	flag.StringVar(&opt.ReportDir, "report-dir", "", "Surface product-slice report directory")
	flag.StringVar(&opt.SummaryPath, "summary", "", "summary path; defaults to <report-dir>/surface-product-slice-summary.json")
	flag.StringVar(&opt.ManifestPath, "manifest", "", "artifact hash manifest path; defaults to <report-dir>/artifact-hashes.json")
	flag.Parse()
	if err := validateProductSlice(opt); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateProductSlice(opt productSliceOptions) error {
	reportDir := strings.TrimSpace(opt.ReportDir)
	if reportDir == "" {
		return errors.New("report-dir is required")
	}
	summaryPath := strings.TrimSpace(opt.SummaryPath)
	if summaryPath == "" {
		summaryPath = filepath.Join(reportDir, "surface-product-slice-summary.json")
	}
	manifestPath := strings.TrimSpace(opt.ManifestPath)
	if manifestPath == "" {
		manifestPath = filepath.Join(reportDir, "artifact-hashes.json")
	}

	raw, err := os.ReadFile(summaryPath)
	if err != nil {
		return fmt.Errorf("surface-product-slice-summary.json read failed: %w", err)
	}
	var summary productSliceSummary
	if err := json.Unmarshal(raw, &summary); err != nil {
		return fmt.Errorf("surface-product-slice-summary.json decode failed: %w", err)
	}
	covered, hashIssues := productSliceHashCoverage(manifestPath)
	var issues []string
	issues = append(issues, validateProductSliceFields(summary)...)
	issues = append(issues, validateProductSliceRequiredArtifacts(reportDir, summary.RequiredArtifacts, covered)...)
	issues = append(issues, validateProductSliceCategories(reportDir, summary.Categories, covered)...)
	issues = append(issues, validateProductSliceNonclaims(summary.Nonclaims)...)
	issues = append(issues, hashIssues...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateProductSliceFields(summary productSliceSummary) []string {
	var issues []string
	for _, check := range []struct {
		field string
		got   string
		want  string
	}{
		{field: "schema", got: summary.Schema, want: productSliceSummarySchema},
		{field: "release_scope", got: summary.ReleaseScope, want: productSliceReleaseScope},
		{field: "producer", got: summary.Producer, want: productSliceProducer},
		{field: "flagship_source", got: summary.FlagshipSource, want: "examples/surface_migration_tetra_control_center.tetra"},
		{field: "app_id", got: summary.AppID, want: "studio-shell"},
		{field: "artifact_hash_manifest", got: summary.ArtifactHashManifest, want: "artifact-hashes.json"},
		{field: "claim_scanner", got: summary.ClaimScanner, want: "validated"},
		{field: "manifest", got: summary.Manifest, want: "validated"},
		{field: "docs", got: summary.Docs, want: "validated"},
		{field: "validations.flagship_runtime", got: summary.Validations.FlagshipRuntime, want: "validated"},
		{field: "validations.developer_loop", got: summary.Validations.DeveloperLoop, want: "validated"},
		{field: "validations.package", got: summary.Validations.Package, want: "validated"},
		{field: "validations.claims", got: summary.Validations.Claims, want: "validated"},
		{field: "validations.manifest", got: summary.Validations.Manifest, want: "validated"},
		{field: "validations.docs", got: summary.Validations.Docs, want: "validated"},
		{field: "validations.artifact_hashes", got: summary.Validations.ArtifactHashes, want: "validated"},
	} {
		if check.got != check.want {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json %s is %q, want %q", check.field, check.got, check.want))
		}
	}
	if strings.TrimSpace(summary.CommandLine) == "" {
		issues = append(issues, "surface-product-slice-summary.json command_line is required")
	}
	if summary.GitDirty == nil {
		issues = append(issues, "surface-product-slice-summary.json git_dirty is required")
	}
	issues = append(issues, productSliceRequireBool("product_claim", summary.ProductClaim, false)...)
	issues = append(issues, productSliceRequireBool("final_signoff", summary.FinalSignoff, false)...)
	if !summary.Pass {
		issues = append(issues, "surface-product-slice-summary.json pass must be true")
	}
	return issues
}

func validateProductSliceRequiredArtifacts(reportDir string, required map[string]string, covered map[string]bool) []string {
	want := productSliceRequiredArtifacts()
	var issues []string
	for key, path := range want {
		got := filepath.ToSlash(strings.TrimSpace(required[key]))
		if got != path {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json required_artifacts.%s is %q, want %q", key, got, path))
			continue
		}
		if key == "artifact_hashes" {
			continue
		}
		issues = append(issues, productSlicePathExists(reportDir, path)...)
		if !covered[path] {
			issues = append(issues, fmt.Sprintf("artifact-hashes.json missing required product-slice artifact %q", path))
		}
	}
	return issues
}

func validateProductSliceCategories(reportDir string, categories []productSliceCategory, covered map[string]bool) []string {
	required := map[string]string{
		"flagship-runtime": "flagship/flagship-runtime-summary.json",
		"developer-loop":   "dev-workflow/surface-dev-workflow.json",
		"package-update":   "package/surface-package.json",
		"claim-governance": "claims/claim-governance-summary.json",
		"docs-manifest":    "docs-manifest/docs-manifest-summary.json",
	}
	seen := map[string]productSliceCategory{}
	var issues []string
	for _, category := range categories {
		name := strings.TrimSpace(category.Name)
		if name == "" {
			issues = append(issues, "surface-product-slice-summary.json category name is required")
			continue
		}
		if _, ok := seen[name]; ok {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json duplicate category %q", name))
			continue
		}
		seen[name] = category
	}
	if len(categories) != len(required) {
		issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json categories length = %d, want %d", len(categories), len(required)))
	}
	for name, sourceReport := range required {
		category, ok := seen[name]
		if !ok {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json categories missing %q", name))
			continue
		}
		if category.Status != "validated" {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json category %s status is %q, want validated", name, category.Status))
		}
		if filepath.ToSlash(category.SourceReport) != sourceReport {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json category %s source_report is %q, want %q", name, category.SourceReport, sourceReport))
		}
		if strings.TrimSpace(category.Evidence) == "" {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json category %s evidence is required", name))
		}
		if !category.Pass {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json category %s pass must be true", name))
		}
		issues = append(issues, productSlicePathExists(reportDir, sourceReport)...)
		if !covered[sourceReport] {
			issues = append(issues, fmt.Sprintf("artifact-hashes.json missing category source_report %q", sourceReport))
		}
	}
	return issues
}

func validateProductSliceNonclaims(nonclaims []string) []string {
	set := map[string]bool{}
	for _, nonclaim := range nonclaims {
		set[strings.TrimSpace(nonclaim)] = true
	}
	var issues []string
	for _, required := range []string{
		"no-electron-api-compatibility",
		"no-react-runtime-claim",
		"no-css-runtime-claim",
		"no-dom-authored-application-ui",
		"nonclaim-macos-surface-production-support",
		"nonclaim-windows-surface-production-support",
		"no-gpu-renderer-parity",
		"no-native-widget-parity",
		"no-signing-or-notarization-claim",
		"no-automatic-network-update-claim",
	} {
		if !set[required] {
			issues = append(issues, fmt.Sprintf("surface-product-slice-summary.json nonclaims missing %q", required))
		}
	}
	return issues
}

func productSliceRequiredArtifacts() map[string]string {
	return map[string]string{
		"product_slice_summary":     "surface-product-slice-summary.json",
		"artifact_hashes":           "artifact-hashes.json",
		"flagship_runtime_summary":  "flagship/flagship-runtime-summary.json",
		"flagship_headless":         "flagship/headless-block-system.json",
		"flagship_linux":            "flagship/linux-x64-real-window-block-system.json",
		"flagship_wasm":             "flagship/wasm32-web-browser-canvas-block-system.json",
		"developer_loop":            "dev-workflow/surface-dev-workflow.json",
		"package":                   "package/surface-package.json",
		"claim_governance":          "claims/claim-governance-summary.json",
		"docs_manifest":             "docs-manifest/docs-manifest-summary.json",
		"category_flagship_runtime": "categories/flagship-runtime.json",
		"category_developer_loop":   "categories/developer-loop.json",
		"category_package_update":   "categories/package-update.json",
		"category_claim_governance": "categories/claim-governance.json",
		"category_docs_manifest":    "categories/docs-manifest.json",
	}
}

func productSliceHashCoverage(manifestPath string) (map[string]bool, []string) {
	covered := map[string]bool{}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return covered, []string{fmt.Sprintf("artifact-hashes.json read failed: %v", err)}
	}
	var manifest productSliceHashManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return covered, []string{fmt.Sprintf("artifact-hashes.json decode failed: %v", err)}
	}
	var issues []string
	if manifest.Schema != productSliceHashSchema {
		issues = append(issues, fmt.Sprintf("artifact-hashes.json schema is %q, want %q", manifest.Schema, productSliceHashSchema))
	}
	for _, artifact := range manifest.Artifacts {
		covered[filepath.ToSlash(artifact.Path)] = true
	}
	return covered, issues
}

func productSlicePathExists(reportDir string, rel string) []string {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return []string{fmt.Sprintf("unsafe product-slice artifact path %q", rel)}
	}
	if _, err := os.Stat(filepath.Join(reportDir, clean)); err != nil {
		return []string{fmt.Sprintf("product-slice artifact %q read failed: %v", rel, err)}
	}
	return nil
}

func productSliceRequireBool(field string, got *bool, want bool) []string {
	if got == nil {
		return []string{fmt.Sprintf("surface-product-slice-summary.json %s is missing", field)}
	}
	if *got != want {
		return []string{fmt.Sprintf("surface-product-slice-summary.json %s is %t, want %t", field, *got, want)}
	}
	return nil
}
