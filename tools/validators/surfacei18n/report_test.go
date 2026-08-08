package surfacei18n

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateReportAcceptsScopedLocalizationEvidence(t *testing.T) {
	if err := ValidateReport(mustReportJSON(t, validI18nReport())); err != nil {
		t.Fatalf("ValidateReport returned error: %v", err)
	}
}

func TestValidateReportRejectsFullBidiClaimWithoutShapingEvidence(t *testing.T) {
	report := validI18nReport()
	report.TextScope.FullBidiClaim = true
	report.TextScope.BidiShapingEvidence = ""

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected full bidi claim without shaping evidence to be rejected")
	}
	if !strings.Contains(err.Error(), "bidi") || !strings.Contains(err.Error(), "shaping") {
		t.Fatalf("error = %q, want bidi shaping rejection", err.Error())
	}
}

func TestValidateReportRejectsMissingLocaleResourceSilentFallback(t *testing.T) {
	report := validI18nReport()
	report.Locales[1].ResourcePresent = false
	report.Locales[1].SilentFallback = true
	report.Locales[1].DiagnosticOnMissing = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected missing locale resource with silent fallback to be rejected")
	}
	if !strings.Contains(err.Error(), "locale") || !strings.Contains(err.Error(), "fallback") {
		t.Fatalf("error = %q, want locale fallback rejection", err.Error())
	}
}

func TestValidateReportRejectsUnpackagedTranslationAsset(t *testing.T) {
	report := validI18nReport()
	report.Locales[2].Packaged = false
	report.Package.TranslationAssetsPackaged = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected unpackaged translation assets to be rejected")
	}
	if !strings.Contains(err.Error(), "packaged") {
		t.Fatalf("error = %q, want packaged asset rejection", err.Error())
	}
}

func TestValidateReportRejectsUnsupportedHostLocaleClaim(t *testing.T) {
	report := validI18nReport()
	report.Targets[1].ProductionClaim = true
	report.Targets[1].LocaleResourceSmoke = false

	err := ValidateReport(mustReportJSON(t, report))
	if err == nil {
		t.Fatal("expected unsupported host localization claim to be rejected")
	}
	if !strings.Contains(err.Error(), "target") || !strings.Contains(err.Error(), "localization") {
		t.Fatalf("error = %q, want target localization rejection", err.Error())
	}
}

func validI18nReport() Report {
	return Report{
		Schema:         SchemaV1,
		Status:         "pass",
		Level:          LevelSurfaceI18nV1,
		Scope:          "surface-v1-scoped-linux-web-i18n",
		ReleaseScope:   "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
		GitHead:        "0123456789abcdef0123456789abcdef01234567",
		SameCommit:     true,
		Policy:         i18nPolicy(),
		Formatters:     i18nFormatters(),
		TextScope:      i18nTextScope(),
		Package:        i18nPackage(),
		Locales:        i18nLocales(),
		Targets:        i18nTargets(),
		Operations:     i18nOperations(),
		NegativeGuards: i18nNegativeGuards(),
		NonClaims:      i18nNonClaims(),
		Cases:          i18nCases(),
	}
}

func i18nPolicy() LocalePolicy {
	return LocalePolicy{
		Name:                       "surface-i18n-l10n-hooks-v1",
		DefaultLocale:              "en-US",
		FallbackPolicy:             "diagnostic-required",
		StringIDsRequired:          true,
		FormattingHooksRequired:    true,
		TranslationAssetPackaging:  true,
		MissingFallbackDiagnostics: true,
		SilentFallbackAllowed:      false,
		FullICUClaim:               false,
		FullUnicodeEditorClaim:     false,
	}
}

func i18nFormatters() []FormatterHook {
	return []FormatterHook{
		i18nFormatter("number", "deterministic-decimal-v1"),
		i18nFormatter("date", "iso-date-locale-pattern-v1"),
		i18nFormatter("plural", "one-other-plural-v1"),
	}
}

func i18nFormatter(name string, strategy string) FormatterHook {
	return FormatterHook{
		Name:         name,
		Strategy:     strategy,
		LocaleAware:  true,
		FullICUClaim: false,
	}
}

func i18nTextScope() TextScope {
	return TextScope{
		UTF8Storage:           true,
		ShapingTier:           "tier1-latin-simple-plus-direction-metadata",
		LayoutDirection:       "ltr-rtl-layout-metadata-v1",
		LTRLayoutEvidence:     true,
		RTLLayoutEvidence:     true,
		FullBidiClaim:         false,
		BidiShapingEvidence:   "nonclaim: full bidi shaping stays outside P30",
		ComplexScriptNonclaim: true,
	}
}

func i18nPackage() TranslationPackage {
	return TranslationPackage{
		Manifest:                    i18nArtifact("locales/surface-locales.manifest.json", "11", 256),
		TranslationAssetsPackaged:   true,
		LocaleResourceHashesPresent: true,
		SameCommit:                  true,
	}
}

func i18nArtifact(path string, hashPair string, size int64) ArtifactRef {
	return ArtifactRef{Path: path, SHA256: validSHA(hashPair), Size: size}
}

func i18nLocales() []LocaleResource {
	return []LocaleResource{
		i18nLocale("en-US", "ltr", "locales/en-US.json", "22", 320, true),
		i18nLocale("es-ES", "ltr", "locales/es-ES.json", "33", 328, false),
		i18nLocale("ar-EG", "rtl", "locales/ar-EG.json", "44", 336, false),
	}
}

func i18nLocale(
	locale string,
	direction string,
	path string,
	hashPair string,
	size int64,
	defaultLocale bool,
) LocaleResource {
	ids := i18nRequiredIDs()
	return LocaleResource{
		Locale:              locale,
		Direction:           direction,
		ResourcePath:        path,
		SHA256:              validSHA(hashPair),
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

func i18nRequiredIDs() []string {
	return []string{
		"app.title",
		"nav.settings",
		"action.save",
		"count.files.one",
		"count.files.other",
	}
}

func i18nTargets() []TargetLocaleStatus {
	return []TargetLocaleStatus{
		i18nTarget(
			"linux-x64",
			"production",
			true,
			"linux-x64 localized surface app render smoke",
		),
		i18nTarget(
			"wasm32-web",
			"production",
			true,
			"wasm32-web browser-canvas localized render smoke",
		),
		i18nTarget(
			"windows-x64",
			"nonclaim",
			false,
			"blocked until target-host locale packaging evidence exists",
		),
		i18nTarget(
			"macos-x64",
			"nonclaim",
			false,
			"blocked until target-host locale packaging evidence exists",
		),
	}
}

func i18nTarget(
	target string,
	tier string,
	production bool,
	evidence string,
) TargetLocaleStatus {
	return TargetLocaleStatus{
		Target:               target,
		Tier:                 tier,
		ProductionClaim:      production,
		LocaleResourceSmoke:  production,
		LayoutDirectionSmoke: production,
		Evidence:             evidence,
	}
}

func i18nOperations() []Operation {
	return []Operation{
		i18nOperation("localized app build", "build"),
		i18nOperation("localized app render", "render"),
		i18nOperation("locale resource packaging", "package"),
		i18nOperation("missing locale diagnostics", "diagnostic"),
	}
}

func i18nOperation(name string, kind string) Operation {
	return Operation{Name: name, Kind: kind, Ran: true, Pass: true}
}

func i18nNegativeGuards() NegativeGuards {
	return NegativeGuards{
		FullBidiWithoutShapingRejected: true,
		MissingLocaleResourceRejected:  true,
		SilentFallbackRejected:         true,
		MissingStringIDRejected:        true,
		UnpackagedTranslationRejected:  true,
		UnsupportedHostLocaleRejected:  true,
		FullICUClaimRejected:           true,
	}
}

func i18nNonClaims() []string {
	return []string{
		"No full bidi production shaping beyond scoped layout direction metadata.",
		"No full ICU or CLDR database claim.",
		"No full Unicode editor-grade localization semantics.",
		"No platform-native localization framework parity claim.",
	}
}

func i18nCases() []CaseReport {
	return []CaseReport{
		i18nCase("basic localized Surface app builds", "positive"),
		i18nCase("basic localized Surface app renders", "positive"),
		i18nCase("full bidi claim without shaping evidence rejected", "negative"),
		i18nCase("missing locale resource silent fallback rejected", "negative"),
		i18nCase("unpackaged translation asset rejected", "negative"),
	}
}

func i18nCase(name string, kind string) CaseReport {
	return CaseReport{Name: name, Kind: kind, Ran: true, Pass: true}
}

func mustReportJSON(t *testing.T, report Report) []byte {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func validSHA(pair string) string {
	return "sha256:" + strings.Repeat(pair, 32)
}
