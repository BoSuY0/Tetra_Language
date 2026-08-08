package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateProductSliceAcceptsCompleteSummary(t *testing.T) {
	dir := writeProductSliceFixture(t)
	if err := validateProductSlice(productSliceOptions{ReportDir: dir}); err != nil {
		t.Fatalf("validateProductSlice failed: %v", err)
	}
}

func TestValidateProductSliceRejectsMissingFlagshipRuntime(t *testing.T) {
	dir := writeProductSliceFixture(t)
	if err := os.Remove(filepath.Join(dir, "flagship", "linux-x64-real-window-block-system.json")); err != nil {
		t.Fatal(err)
	}
	err := validateProductSlice(productSliceOptions{ReportDir: dir})
	if err == nil {
		t.Fatalf("expected missing flagship runtime report to fail")
	}
	if !strings.Contains(err.Error(), "flagship/linux-x64-real-window-block-system.json") {
		t.Fatalf("error = %v, want flagship runtime diagnostic", err)
	}
}

func TestValidateProductSliceRejectsMissingNonclaim(t *testing.T) {
	dir := writeProductSliceFixture(t)
	path := filepath.Join(dir, "surface-product-slice-summary.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.Replace(string(raw), `"no-electron-api-compatibility",`, "", 1))
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeProductSliceHashManifest(t, dir)
	err = validateProductSlice(productSliceOptions{ReportDir: dir})
	if err == nil {
		t.Fatalf("expected missing nonclaim to fail")
	}
	if !strings.Contains(err.Error(), "no-electron-api-compatibility") {
		t.Fatalf("error = %v, want missing nonclaim diagnostic", err)
	}
}

func writeProductSliceFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, path := range productSliceRequiredArtifacts() {
		if path == "artifact-hashes.json" {
			continue
		}
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	summary := productSliceSummary{
		Schema:               productSliceSummarySchema,
		ReleaseScope:         productSliceReleaseScope,
		Producer:             productSliceProducer,
		GitDirty:             boolPtrProductSlice(true),
		CommandLine:          "bash scripts/release/surface/surface-product-slice-gate.sh --report-dir reports/surface-product-slice/product-gate",
		FlagshipSource:       "examples/surface_migration_tetra_control_center.tetra",
		AppID:                "studio-shell",
		ArtifactHashManifest: "artifact-hashes.json",
		ClaimScanner:         "validated",
		Manifest:             "validated",
		Docs:                 "validated",
		ProductClaim:         boolPtrProductSlice(false),
		FinalSignoff:         boolPtrProductSlice(false),
		Categories: []productSliceCategory{
			{Name: "flagship-runtime", Status: "validated", SourceReport: "flagship/flagship-runtime-summary.json", Evidence: "flagship runtime", Pass: true},
			{Name: "developer-loop", Status: "validated", SourceReport: "dev-workflow/surface-dev-workflow.json", Evidence: "developer loop", Pass: true},
			{Name: "package-update", Status: "validated", SourceReport: "package/surface-package.json", Evidence: "package update", Pass: true},
			{Name: "claim-governance", Status: "validated", SourceReport: "claims/claim-governance-summary.json", Evidence: "claims", Pass: true},
			{Name: "docs-manifest", Status: "validated", SourceReport: "docs-manifest/docs-manifest-summary.json", Evidence: "docs manifest", Pass: true},
		},
		RequiredArtifacts: productSliceRequiredArtifacts(),
		Nonclaims: []string{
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
		},
		Validations: productSliceValidations{
			FlagshipRuntime: "validated",
			DeveloperLoop:   "validated",
			Package:         "validated",
			Claims:          "validated",
			Manifest:        "validated",
			Docs:            "validated",
			ArtifactHashes:  "validated",
		},
		Pass: true,
	}
	raw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "surface-product-slice-summary.json"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	writeProductSliceHashManifest(t, dir)
	return dir
}

func writeProductSliceHashManifest(t *testing.T, dir string) {
	t.Helper()
	type artifact struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size_bytes"`
	}
	var artifacts []artifact
	for _, path := range productSliceRequiredArtifacts() {
		if path == "artifact-hashes.json" {
			continue
		}
		full := filepath.Join(dir, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		artifacts = append(artifacts, artifact{
			Path:   path,
			SHA256: "sha256:" + hex.EncodeToString(sum[:]),
			Size:   int64(len(raw)),
		})
	}
	manifest := map[string]any{
		"schema":    productSliceHashSchema,
		"artifacts": artifacts,
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "artifact-hashes.json"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func boolPtrProductSlice(value bool) *bool {
	return &value
}
