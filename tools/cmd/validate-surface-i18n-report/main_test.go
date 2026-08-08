package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surfacei18n"
)

func TestValidateSurfaceI18nReportCommandAcceptsValidReport(t *testing.T) {
	dir := t.TempDir()
	report := commandI18nReport()
	reportPath := filepath.Join(dir, "surface-i18n-report.json")
	writeI18nJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfaceI18nReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "surface i18n report OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestValidateSurfaceI18nReportCommandRejectsSilentFallback(t *testing.T) {
	dir := t.TempDir()
	report := commandI18nReport()
	report.Locales[1].ResourcePresent = false
	report.Locales[1].SilentFallback = true
	report.Locales[1].DiagnosticOnMissing = false
	reportPath := filepath.Join(dir, "surface-i18n-report.json")
	writeI18nJSON(t, reportPath, report)

	var stdout, stderr bytes.Buffer
	code := runValidateSurfaceI18nReport([]string{"--report", reportPath}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected nonzero exit, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "fallback") {
		t.Fatalf("stderr = %q, want fallback rejection", stderr.String())
	}
}

func commandI18nReport() surfacei18n.Report {
	return surfacei18n.Report{
		Schema:       surfacei18n.SchemaV1,
		Status:       "pass",
		Level:        surfacei18n.LevelSurfaceI18nV1,
		Scope:        "surface-v1-scoped-linux-web-i18n",
		ReleaseScope: "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:      "0123456789abcdef0123456789abcdef01234567",
		SameCommit:   true,
		Policy: surfacei18n.LocalePolicy{
			Name:                       "surface-i18n-l10n-hooks-v1",
			DefaultLocale:              "en-US",
			FallbackPolicy:             "diagnostic-required",
			StringIDsRequired:          true,
			FormattingHooksRequired:    true,
			TranslationAssetPackaging:  true,
			MissingFallbackDiagnostics: true,
			SilentFallbackAllowed:      false,
		},
		Formatters: []surfacei18n.FormatterHook{
			{Name: "number", Strategy: "deterministic-decimal-v1", LocaleAware: true},
			{Name: "date", Strategy: "iso-date-locale-pattern-v1", LocaleAware: true},
			{Name: "plural", Strategy: "one-other-plural-v1", LocaleAware: true},
		},
		TextScope: surfacei18n.TextScope{
			UTF8Storage:           true,
			ShapingTier:           "tier1-latin-simple-plus-direction-metadata",
			LayoutDirection:       "ltr-rtl-layout-metadata-v1",
			LTRLayoutEvidence:     true,
			RTLLayoutEvidence:     true,
			FullBidiClaim:         false,
			BidiShapingEvidence:   "nonclaim: full bidi shaping stays outside P30",
			ComplexScriptNonclaim: true,
		},
		Package: commandI18nPackage(),
		Locales: commandI18nLocales(),
		Targets: commandI18nTargets(),
		Operations: []surfacei18n.Operation{
			{Name: "localized app build", Kind: "build", Ran: true, Pass: true},
			{Name: "localized app render", Kind: "render", Ran: true, Pass: true},
			{Name: "locale resource packaging", Kind: "package", Ran: true, Pass: true},
		},
		NegativeGuards: surfacei18n.NegativeGuards{
			FullBidiWithoutShapingRejected: true,
			MissingLocaleResourceRejected:  true,
			SilentFallbackRejected:         true,
			MissingStringIDRejected:        true,
			UnpackagedTranslationRejected:  true,
			UnsupportedHostLocaleRejected:  true,
			FullICUClaimRejected:           true,
		},
		NonClaims: []string{
			"No full bidi production shaping beyond scoped layout direction metadata.",
			"No full ICU or CLDR database claim.",
			"No full Unicode editor-grade localization semantics.",
			"No platform-native localization framework parity claim.",
		},
		Cases: commandI18nCases(),
	}
}

func commandI18nPackage() surfacei18n.TranslationPackage {
	return surfacei18n.TranslationPackage{
		Manifest: commandI18nArtifact(
			"locales/surface-locales.manifest.json",
			"11",
			256,
		),
		TranslationAssetsPackaged:   true,
		LocaleResourceHashesPresent: true,
		SameCommit:                  true,
	}
}

func commandI18nArtifact(path string, hashPair string, size int64) surfacei18n.ArtifactRef {
	return surfacei18n.ArtifactRef{
		Path:   path,
		SHA256: validI18nSHA(hashPair),
		Size:   size,
	}
}

func commandI18nLocales() []surfacei18n.LocaleResource {
	return []surfacei18n.LocaleResource{
		commandI18nLocale("en-US", "ltr", "locales/en-US.json", "22", 320, true),
		commandI18nLocale("es-ES", "ltr", "locales/es-ES.json", "33", 328, false),
		commandI18nLocale("ar-EG", "rtl", "locales/ar-EG.json", "44", 336, false),
	}
}

func commandI18nLocale(
	locale string,
	direction string,
	path string,
	hashPair string,
	size int64,
	defaultLocale bool,
) surfacei18n.LocaleResource {
	ids := requiredCommandIDs()
	return surfacei18n.LocaleResource{
		Locale:              locale,
		Direction:           direction,
		ResourcePath:        path,
		SHA256:              validI18nSHA(hashPair),
		Size:                size,
		StringIDs:           ids,
		RequiredStringIDs:   ids,
		ResourcePresent:     true,
		DiagnosticOnMissing: true,
		SilentFallback:      false,
		Packaged:            true,
		Default:             defaultLocale,
	}
}

func commandI18nTargets() []surfacei18n.TargetLocaleStatus {
	return []surfacei18n.TargetLocaleStatus{
		commandI18nTarget("linux-x64", "production", true, "linux localized render smoke"),
		commandI18nTarget("wasm32-web", "production", true, "web localized render smoke"),
		commandI18nTarget(
			"windows-x64",
			"nonclaim",
			false,
			"blocked until target-host evidence exists",
		),
		commandI18nTarget(
			"macos-x64",
			"nonclaim",
			false,
			"blocked until target-host evidence exists",
		),
	}
}

func commandI18nTarget(
	target string,
	tier string,
	production bool,
	evidence string,
) surfacei18n.TargetLocaleStatus {
	return surfacei18n.TargetLocaleStatus{
		Target:               target,
		Tier:                 tier,
		ProductionClaim:      production,
		LocaleResourceSmoke:  production,
		LayoutDirectionSmoke: production,
		Evidence:             evidence,
	}
}

func commandI18nCases() []surfacei18n.CaseReport {
	return []surfacei18n.CaseReport{
		commandI18nCase("basic localized Surface app builds", "positive"),
		commandI18nCase("basic localized Surface app renders", "positive"),
		commandI18nCase("full bidi claim without shaping evidence rejected", "negative"),
		commandI18nCase("missing locale resource silent fallback rejected", "negative"),
		commandI18nCase("unpackaged translation asset rejected", "negative"),
	}
}

func commandI18nCase(name string, kind string) surfacei18n.CaseReport {
	return surfacei18n.CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func requiredCommandIDs() []string {
	return []string{"app.title", "nav.settings", "action.save", "count.files.one", "count.files.other"}
}

func writeI18nJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func validI18nSHA(pair string) string {
	return "sha256:" + strings.Repeat(pair, 32)
}
