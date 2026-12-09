package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/validators/surface"
)

func TestValidateSurfaceTokenGraphAcceptsContractAndReport(t *testing.T) {
	root := t.TempDir()
	writeTokenGraphCLIFile(
		t,
		filepath.Join(
			root,
			"examples",
			"surface",
			"morph_core",
			"surface_morph_command_palette.tetra",
		),
		"import lib.core.morph as morph\nfunc main() -> Int:\n    return morph.schema_v1()\n",
	)
	contractPath := filepath.Join(root, "surface-token-graph-contract.json")
	reportPath := filepath.Join(root, "surface-headless-morph.json")
	writeTokenGraphCLIFile(t, contractPath, string(validTokenGraphCLIContractRaw(t)))
	writeTokenGraphCLIFile(t, reportPath, string(validTokenGraphCLIReportRaw(t)))

	if err := validateSurfaceTokenGraph(
		tokenGraphCLIOptions{ContractPath: contractPath, ReportPath: reportPath, Root: root},
	); err != nil {
		t.Fatalf("validateSurfaceTokenGraph failed: %v", err)
	}
}

func TestValidateSurfaceTokenGraphRejectsMissingInputs(t *testing.T) {
	err := validateSurfaceTokenGraph(tokenGraphCLIOptions{})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "contract") {
		t.Fatalf(
			"validateSurfaceTokenGraph err = %v, want contract path rejection",
			err,
		)
	}
}

func validTokenGraphCLIContractRaw(t *testing.T) []byte {
	t.Helper()
	raw := []byte(("{\n  \"schema\": \"tetra.surface.token-graph.contract.v1\",\n " +
		" \"status\": \"current\",\n  \"surface_scope\": \"surface-toke" +
		"n-graph-linux-web\",\n  \"source_of_truth\": {\n    \"module\"" +
		": \"lib.core.morph\",\n    \"namespace\": \"tetra.surface.morp" +
		"h.app\",\n    \"source\": \"capsule\",\n    \"single_token_gra" +
		"ph\": true,\n    \"explicit_imports\": true,\n    \"no_global_" +
		"cascade\": true,\n    \"multiple_color_sources\": false\n  }," +
		"\n  \"required_categories\": [\"color\", \"space\", \"radius\"" +
		", \"border\", \"elevation\", \"opacity\", \"typography\", \"mo" +
		"tion\", \"z\", \"assets\", \"density\"],\n  \"required_tokens" +
		"\": [\"color.bg\", \"color.surface\", \"color.surfaceAlpha\", " +
		"\"color.accent\", \"color.muted\", \"color.warning\", \"space." +
		"3\", \"radius.sm\", \"radius.md\", \"radius.lg\", \"border.sub" +
		"tle\", \"border.glass\", \"elevation.2\", \"elevation.3\", \"o" +
		"pacity.disabled\", \"type.label\", \"motion.fast\", \"motion.s" +
		"oft\", \"z.base\", \"assets.gradient.vertical\", \"assets.icon" +
		".fallback\", \"density.1x\"],\n  \"reference_sources\": [\"exa" +
		"mples/surface/morph_core/surface_morph_command_palette.tetra\"" +
		"],\n  \"allowed_raw_literal_scopes\": [\n    {\"path\": \"lib/" +
		"core/morph/morph.tetra\", \"reason\": \"canonical token graph " +
		"source\"},\n    {\"path\": \"packages/tetra-surface/lib/core/widgets/style.tetra\", " +
		"\"reason\": \"legacy Surface v1 style compatibility\"},\n    {" +
		"\"path\": \"examples/apps/surface/block_*/surface_block_*.tetra\", " +
		"\"reason\": \"experimental raw Block fixture until recipe migr" +
		"ation\"}\n  ],\n  \"forbidden_runtime_models\": [\"CSS cascade" +
		" runtime\", \"DOM style runtime\", \"React runtime\", \"Electr" +
		"on runtime\", \"platform-native widgets\"],\n  \"override_orde" +
		"r\": [\"base\", \"theme\", \"density\", \"variant\", \"state\"" +
		", \"local\"],\n  \"density_dpi\": [\n    {\"target\": \"headle" +
		"ss\", \"token\": \"density.1x\", \"target_dpi\": 96, \"scale_m" +
		"illi\": 1000, \"rounding_policy\": \"integer-half-up-v1\"},\n " +
		"   {\"target\": \"linux-x64-real-window\", \"token\": \"densit" +
		"y.1x\", \"target_dpi\": 96, \"scale_milli\": 1000, \"rounding_" +
		"policy\": \"integer-half-up-v1\"},\n    {\"target\": \"wasm32-" +
		"web-browser-canvas\", \"token\": \"density.1x\", \"target_dpi" +
		"\": 96, \"scale_milli\": 1000, \"rounding_policy\": \"integer-" +
		"half-up-v1\"}\n  ],\n  \"diagnostics_required\": [\"alias_cycl" +
		"e\", \"missing_token\", \"duplicate_source\", \"raw_literal\"," +
		" \"unresolved_fallback\", \"css_runtime\", \"multiple_color_so" +
		"urces\", \"override_order\", \"density_dpi\"],\n  \"negative_g" +
		"uards\": {\n    \"alias_cycle_rejected\": true,\n    \"missing" +
		"_token_rejected\": true,\n    \"duplicate_source_rejected\": t" +
		"rue,\n    \"raw_literal_rejected\": true,\n    \"unresolved_fa" +
		"llback_rejected\": true,\n    \"css_runtime_rejected\": true," +
		"\n    \"multiple_color_sources_rejected\": true,\n    \"overri" +
		"de_order_rejected\": true,\n    \"density_dpi_rejected\": true" +
		"\n  },\n  \"nonclaims\": [\"no CSS cascade runtime\", \"no Rea" +
		"ct runtime\", \"no Electron runtime\", \"no DOM style runtime" +
		"\", \"no platform-native widgets\"]\n}"))
	return raw
}

func validTokenGraphCLIReportRaw(t *testing.T) []byte {
	t.Helper()
	hash := func(seed string) string { return "sha256:" + strings.Repeat(seed, 64) }
	report := surface.Report{
		Schema: "tetra.surface.runtime.v1",
		Source: "examples/apps/surface/morph_core/surface_morph_command_palette.tetra",
		Morph: &surface.MorphReport{
			Module:         "lib.core.morph",
			TokenGraphHash: hash("b"),
			Capsule: surface.MorphCapsuleReport{
				Namespace:       "tetra.surface.morph.app",
				ExplicitImports: true,
				NoGlobalCascade: true,
			},
			TokenGraph: &surface.MorphTokenGraphReport{
				Schema:          "tetra.surface.morph.token-graph.v1",
				Namespace:       "tetra.surface.morph.app",
				Version:         "1",
				Hash:            hash("b"),
				SourceOfTruth:   "capsule",
				ExplicitImports: true,
				NoGlobalCascade: true,
				FixedOverrideOrder: []string{
					"base",
					"theme",
					"density",
					"variant",
					"state",
					"local",
				},
				Categories: []string{
					"color",
					"space",
					"radius",
					"border",
					"elevation",
					"opacity",
					"typography",
					"motion",
					"z",
					"assets",
					"density",
				},
				Tokens:                     validTokenGraphCLITokens(),
				DensityDPI:                 validTokenGraphCLIDensityDPI(),
				Diagnostics:                validTokenGraphCLIDiagnostics(),
				AliasCycleRejected:         true,
				DuplicateSourceRejected:    true,
				RawLiteralsInAppCode:       false,
				UnresolvedFallbackRejected: true,
				FallbackToRandomDefault:    false,
			},
			Materials: validTokenGraphCLIMaterials(),
			AssetRefs: []surface.MorphAssetRefReport{
				{
					ID:         "command.search",
					TintToken:  "color.accent",
					FallbackID: "icon.fallback",
				},
			},
		},
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	return raw
}

func validTokenGraphCLITokens() []surface.MorphTokenReport {
	hash := func(seed string) string { return "sha256:" + strings.Repeat(seed, 64) }
	return []surface.MorphTokenReport{
		{
			ID:       "color.bg",
			Category: "color",
			Kind:     "rgba",
			Value:    "#0b0f14ff",
			Source:   "capsule",
			Hash:     hash("1"),
		},
		{
			ID:       "color.surface",
			Category: "color",
			Kind:     "rgba",
			Value:    "#181f26ff",
			Source:   "capsule",
			Hash:     hash("2"),
		},
		{
			ID:       "color.surfaceAlpha",
			Category: "color",
			Kind:     "rgba",
			Value:    "#181f26da",
			Source:   "capsule",
			Hash:     hash("3"),
		},
		{
			ID:       "color.accent",
			Category: "color",
			Kind:     "rgba",
			Value:    "#60aef4ff",
			Source:   "capsule",
			Hash:     hash("4"),
		},
		{
			ID:       "color.muted",
			Category: "color",
			Kind:     "rgba",
			Value:    "#7e90a3ff",
			Source:   "capsule",
			Hash:     hash("5"),
		},
		{
			ID:       "color.warning",
			Category: "color",
			Kind:     "rgba",
			Value:    "#f4cd5cff",
			Source:   "capsule",
			Hash:     hash("6"),
		},
		{
			ID:       "space.3",
			Category: "space",
			Kind:     "px",
			Value:    "12",
			Source:   "capsule",
			Hash:     hash("7"),
		},
		{
			ID:       "radius.sm",
			Category: "radius",
			Kind:     "px",
			Value:    "8",
			Source:   "capsule",
			Hash:     hash("8"),
		},
		{
			ID:       "radius.md",
			Category: "radius",
			Kind:     "px",
			Value:    "10",
			Source:   "capsule",
			Hash:     hash("9"),
		},
		{
			ID:       "radius.lg",
			Category: "radius",
			Kind:     "px",
			Value:    "18",
			Source:   "capsule",
			Hash:     hash("a"),
		},
		{
			ID:       "border.subtle",
			Category: "border",
			Kind:     "px",
			Value:    "1",
			Source:   "capsule",
			Hash:     hash("b"),
		},
		{
			ID:       "border.glass",
			Category: "border",
			Kind:     "px",
			Value:    "1",
			Source:   "capsule",
			Hash:     hash("c"),
		},
		{
			ID:       "elevation.2",
			Category: "elevation",
			Kind:     "shadow",
			Value:    "0 3 10 72",
			Source:   "capsule",
			Hash:     hash("d"),
		},
		{
			ID:       "elevation.3",
			Category: "elevation",
			Kind:     "shadow",
			Value:    "0 10 24 128",
			Source:   "capsule",
			Hash:     hash("e"),
		},
		{
			ID:       "opacity.disabled",
			Category: "opacity",
			Kind:     "alpha",
			Value:    "128",
			Source:   "capsule",
			Hash:     hash("f"),
		},
		{
			ID:       "type.label",
			Category: "typography",
			Kind:     "font",
			Value:    "Tetra UI 13 600 18",
			Source:   "capsule",
			Hash:     hash("1"),
		},
		{
			ID:       "motion.fast",
			Category: "motion",
			Kind:     "transition",
			Value:    "120 ease.out",
			Source:   "capsule",
			Hash:     hash("2"),
		},
		{
			ID:       "motion.soft",
			Category: "motion",
			Kind:     "transition",
			Value:    "180 ease.inOut",
			Source:   "capsule",
			Hash:     hash("3"),
		},
		{
			ID:       "z.base",
			Category: "z",
			Kind:     "layer",
			Value:    "0",
			Source:   "capsule",
			Hash:     hash("4"),
		},
		{
			ID:       "assets.gradient.vertical",
			Category: "assets",
			Kind:     "gradient",
			Value:    "vertical",
			Source:   "capsule",
			Hash:     hash("5"),
		},
		{
			ID:       "assets.icon.fallback",
			Category: "assets",
			Kind:     "icon",
			Value:    "fallback",
			Source:   "capsule",
			Hash:     hash("6"),
		},
		{
			ID:       "density.1x",
			Category: "density",
			Kind:     "dpi",
			Value:    "96/1000",
			Source:   "capsule",
			Hash:     hash("7"),
		},
	}
}

func validTokenGraphCLIDensityDPI() []surface.MorphDensityDPIReport {
	return []surface.MorphDensityDPIReport{
		{
			Target:         "headless",
			Token:          "density.1x",
			TargetDPI:      96,
			ScaleMilli:     1000,
			RoundingPolicy: "integer-half-up-v1",
		},
		{
			Target:         "linux-x64-real-window",
			Token:          "density.1x",
			TargetDPI:      96,
			ScaleMilli:     1000,
			RoundingPolicy: "integer-half-up-v1",
		},
		{
			Target:         "wasm32-web-browser-canvas",
			Token:          "density.1x",
			TargetDPI:      96,
			ScaleMilli:     1000,
			RoundingPolicy: "integer-half-up-v1",
		},
	}
}

func validTokenGraphCLIDiagnostics() surface.MorphTokenGraphDiagnosticsReport {
	return surface.MorphTokenGraphDiagnosticsReport{
		AliasCycleRejected:           true,
		MissingTokenRejected:         true,
		DuplicateSourceRejected:      true,
		RawLiteralRejected:           true,
		UnresolvedFallbackRejected:   true,
		CSSRuntimeRejected:           true,
		MultipleColorSourcesRejected: true,
		OverrideOrderRejected:        true,
		DensityDPIRejected:           true,
	}
}

func validTokenGraphCLIMaterials() []surface.MorphMaterialReport {
	return []surface.MorphMaterialReport{
		{
			Name:                    "surface.base",
			PaintStack:              []string{"fill", "border", "radius"},
			Fill:                    "color.surface",
			Border:                  "border.subtle",
			Radius:                  "radius.md",
			UnsupportedBlurRejected: true,
		},
		{
			Name: "translucent.panel",
			PaintStack: []string{
				"fill",
				"border",
				"radius",
				"shadow",
				"overlay",
			},
			Fill:                    "color.surfaceAlpha",
			Border:                  "border.glass",
			Radius:                  "radius.lg",
			Shadow:                  "elevation.3",
			Overlay:                 "assets.gradient.vertical",
			UnsupportedBlurRejected: true,
		},
	}
}

func writeTokenGraphCLIFile(t *testing.T, path string, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
