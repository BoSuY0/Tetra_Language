package release_gate_wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseSurfaceGateRunsAllSurfaceEvidenceSlices(t *testing.T) {
	root := repoRoot(t)
	gatePath := filepath.Join(root, "scripts", "release", "surface", "gate.sh")
	raw, err := os.ReadFile(gatePath)
	if err != nil {
		t.Fatalf("read Surface release gate script: %v", err)
	}
	gate := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/gate.sh [--report-dir DIR]",
		"scripts/release/surface/surface-headless-smoke.sh",
		"scripts/release/surface/surface-linux-x64-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-smoke.sh",
		"scripts/release/surface/surface-headless-text-focus-input-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-text-focus-input-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-text-focus-input-smoke.sh",
		"scripts/release/surface/surface-headless-component-tree-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-component-tree-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-component-tree-smoke.sh",
		"scripts/release/surface/surface-headless-component-tree-api-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-component-tree-api-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-component-tree-api-smoke.sh",
		"scripts/release/surface/surface-headless-minimal-toolkit-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-minimal-toolkit-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-minimal-toolkit-smoke.sh",
		"scripts/release/surface/surface-headless-toolkit-reuse-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-toolkit-reuse-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-toolkit-reuse-smoke.sh",
		"scripts/release/surface/surface-headless-accessibility-metadata-smoke.sh",
		"scripts/release/surface/surface-linux-x64-real-window-accessibility-metadata-smoke.sh",
		"scripts/release/surface/surface-wasm32-web-browser-canvas-accessibility-metadata-smoke.sh",
		"surface_reports=(",
		"surface-headless.json",
		"surface-linux-x64.json",
		"surface-linux-x64-real-window.json",
		"surface-wasm32-web.json",
		"surface-wasm32-web-browser-canvas.json",
		"surface-headless-text-focus-input.json",
		"surface-linux-x64-real-window-text-focus-input.json",
		"surface-wasm32-web-browser-canvas-text-focus-input.json",
		"surface-headless-component-tree.json",
		"surface-linux-x64-real-window-component-tree.json",
		"surface-wasm32-web-browser-canvas-component-tree.json",
		"surface-headless-component-tree-api.json",
		"surface-linux-x64-real-window-component-tree-api.json",
		"surface-wasm32-web-browser-canvas-component-tree-api.json",
		"surface-headless-minimal-toolkit.json",
		"surface-linux-x64-real-window-minimal-toolkit.json",
		"surface-wasm32-web-browser-canvas-minimal-toolkit.json",
		"surface-headless-toolkit-reuse.json",
		"surface-linux-x64-real-window-toolkit-reuse.json",
		"surface-wasm32-web-browser-canvas-toolkit-reuse.json",
		"surface-headless-accessibility-metadata.json",
		"surface-linux-x64-real-window-accessibility-metadata.json",
		"surface-wasm32-web-browser-canvas-accessibility-metadata.json",
		"go run ./tools/cmd/validate-surface-runtime",
		`--report "$report_dir/$report_name"`,
		("go run ./tools/cmd/validate-artifact-hashes --write --root " +
			"\"$report_dir\" --out \"$report_dir/artifact-hashes.json\""),
		"go run ./tools/cmd/validate-artifact-hashes --manifest \"$report_dir/artifact-hashes.json\"",
		"tetra.surface.runtime.v1",
		"no legacy UI sidecar artifacts",
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface release gate script missing %q", want)
		}
	}
}

func TestReleaseSurfaceFinalReleaseGateRunsCurrentSurfaceV1Evidence(t *testing.T) {
	root := repoRoot(t)
	gatePath := filepath.Join(root, "scripts", "release", "surface", "release-gate.sh")
	raw, err := os.ReadFile(gatePath)
	if err != nil {
		t.Fatalf("read Surface final release gate script: %v", err)
	}
	gate := normalizeShellContractText(string(raw))

	contract := loadSurfaceReleaseContract(t, root)
	reportPaths := requiredReportPaths(contract)
	assertEqualOrderedStrings(
		t,
		parseBashStringArray(t, gate, "required_reports"),
		reportPaths,
		"release-gate required_reports",
	)
	assertEqualOrderedStrings(t, ciArtifactPaths(t, contract), reportPaths, "contract ci_artifacts")

	assertSurfaceReleaseContractValidators(t, gate, contract,
		"validate-surface-runtime-release-summary",
		"validate-surface-security-report",
		"validate-surface-performance-budget",
		"validate-surface-dev-workflow",
		"validate-surface-inspector",
		"validate-surface-template-smoke",
		"validate-surface-reference-apps",
		"validate-surface-package",
		"validate-surface-crash-report",
		"validate-surface-i18n",
		"validate-surface-widget-migration",
		"validate-artifact-hashes",
		"validate-surface-release-state",
		"validate-surface-claims",
	)

	if contract.Producer != "scripts/release/surface/release-gate.sh" {
		t.Fatalf("Surface final release contract producer = %q", contract.Producer)
	}
	for _, want := range []string{
		"Usage: bash scripts/release/surface/release-gate.sh [--report-dir DIR]",
		`gate_contract="scripts/release/surface/contracts/surface-release-v1.json"`,
		`gate_contract_id="surface-release-v1"`,
		`if [[ "${TETRA_RUN_GATE_CONTRACT_EXEC:-}" != "1" ]]; then`,
		`go run ./tools/cmd/run-gate --contract "$gate_contract" --report-dir "$report_dir_arg"`,
		`if [[ "${TETRA_RUN_GATE_CONTRACT_ID:-}" != "$gate_contract_id" ]]; then`,
		`go run ./tools/cmd/run-gate --contract "$gate_contract" --report-dir "$report_dir_arg" --dry-run >/dev/null`,
		"source \"$script_dir/report-dir-guard.sh\"",
		("surface_release_require_fresh_report_dir \"$report_dir\" \"$repo_" +
			"root\" \"surface_release_gate:\""),
		"\"producer\": \"scripts/release/surface/release-gate.sh\"",
		"Surface v1 release gate must fail, not skip",
		"Chromium-compatible browser",
		"clipboard harness evidence is",
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface final release gate script missing %q", want)
		}
	}

	hashWrite := strings.Index(
		gate,
		("go run ./tools/cmd/validate-artifact-hashes --write --root " +
			"\"$report_dir\" --out \"$report_dir/artifact-hashes.json\""),
	)
	stateValidate := strings.Index(
		gate,
		("go run ./tools/cmd/validate-surface-release-state --report-dir " +
			"\"$report_dir\" --expected-status current --scope surface-v1-linux-web --" +
			"manifest docs/generated/manifest.json"),
	)
	if hashWrite < 0 || stateValidate < 0 {
		t.Fatalf(
			"Surface final release gate must include artifact hash write and release-state validation",
		)
	}
	if hashWrite > stateValidate {
		t.Fatalf(
			("Surface final release gate must write artifact-hashes.json " +
				"before validate-surface-release-state reads it"),
		)
	}
	delegationBlock := strings.Index(
		gate,
		`go run ./tools/cmd/run-gate --contract "$gate_contract" --report-dir "$report_dir_arg"`,
	)
	guardedContractIDCheck := strings.Index(
		gate,
		`if [[ "${TETRA_RUN_GATE_CONTRACT_ID:-}" != "$gate_contract_id" ]]; then`,
	)
	contractPreflight := strings.Index(
		gate,
		`go run ./tools/cmd/run-gate --contract "$gate_contract" --report-dir "$report_dir_arg" --dry-run >/dev/null`,
	)
	freshReportGuard := strings.Index(
		gate,
		`surface_release_require_fresh_report_dir "$report_dir" "$repo_root" "surface_release_gate:"`,
	)
	if delegationBlock < 0 || guardedContractIDCheck < 0 || contractPreflight < 0 ||
		freshReportGuard < 0 {
		t.Fatalf(
			("Surface final release gate must include non-dry-run delegation, " +
				"guarded contract check, contract preflight, and fresh report-dir guard"),
		)
	}
	if strings.Count(gate, "--dry-run") != 1 {
		t.Fatalf(
			"Surface final release gate must use dry-run exactly once inside guarded execution",
		)
	}
	if strings.Count(
		gate,
		`go run ./tools/cmd/run-gate --contract "$gate_contract" --report-dir "$report_dir_arg"`,
	) != 2 {
		t.Fatalf(
			("Surface final release gate must call run-gate once for non-dry-" +
				"run delegation and once for guarded dry-run validation"),
		)
	}
	if contractPreflight < freshReportGuard {
		t.Fatalf(
			("Surface final release gate must reject unsafe report " +
				"directories before guarded contract preflight"),
		)
	}
	if contractPreflight < guardedContractIDCheck {
		t.Fatalf("Surface final release gate dry-run preflight must be inside guarded execution")
	}
	firstEvidenceStep := strings.Index(
		gate,
		`scripts/release/surface/surface-headless-release-smoke.sh`,
	)
	if firstEvidenceStep < 0 {
		t.Fatalf("Surface final release gate must include the first headless release evidence step")
	}
	if delegationBlock > firstEvidenceStep {
		t.Fatalf(
			"Surface final release gate must delegate normal execution before release evidence steps",
		)
	}
	if contractPreflight > firstEvidenceStep {
		t.Fatalf(
			("Surface final release gate must validate the contract inside " +
				"guarded execution before release evidence steps"),
		)
	}
}

func TestReleaseSurfaceDocsClaimsGateRunsClaimScanner(t *testing.T) {
	root := repoRoot(t)
	gatePath := filepath.Join(root, "scripts", "release", "surface", "surface-docs-claims-gate.sh")
	raw, err := os.ReadFile(gatePath)
	if err != nil {
		t.Fatalf("read Surface docs claims gate script: %v", err)
	}
	gate := normalizeShellContractText(string(raw))
	for _, want := range []string{
		"Usage: bash scripts/release/surface/surface-docs-claims-gate.sh [--report-dir DIR]",
		`cmd=(go run ./tools/cmd/validate-surface-claims --root "$repo_root")`,
		`cmd+=(--report-dir "$report_dir")`,
		`"${cmd[@]}"`,
	} {
		if !strings.Contains(gate, want) {
			t.Fatalf("Surface docs claims gate script missing %q", want)
		}
	}
}
