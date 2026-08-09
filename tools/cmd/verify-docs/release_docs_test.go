package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testDocLines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func appendTestDocLines(base string, lines ...string) string {
	return base + "\n" + testDocLines(lines...)
}

func surfaceScopeSentence() string {
	return ("Surface v1 scope is linux-x64 real-window and wasm32-web browser-canvas. " +
		"macOS Surface, Windows Surface, and wasm32-wasi Surface UI are unsupported targets.")
}

func surfaceClaimTierSentence() string {
	return ("Claim tiers: PROD_STABLE_SCOPED, BETA_TARGET_HOST, EXPERIMENTAL, " +
		"UNSUPPORTED, NONCLAIM.")
}

func surfaceBoundarySentence() string {
	return ("Metadata-only accessibility is not production accessibility. DOM UI and user " +
		"JavaScript app logic are outside the Surface model.")
}

func surfaceGateCommand() string {
	return "bash scripts/release/surface/release-gate.sh"
}

func surfaceProductGateCommand() string {
	return "bash scripts/release/surface/product-gate.sh"
}

func TestCanonicalRegistriesValidateProduction(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if err := validateV1ScopeRegistry(
		root,
		filepath.Join(root, "docs", "contracts", "release", "v1-scope.v1.json"),
	); err != nil {
		t.Fatalf("v1 scope registry: %v", err)
	}
	if err := validateCanonicalPaths(
		root,
		filepath.Join(
			root,
			"docs",
			"contracts",
			"release",
			"canonical-paths.v1.json",
		),
		filepath.Join(root, "docs", "generated", "manifest.json"),
	); err != nil {
		t.Fatalf("canonical path registry: %v", err)
	}
}

func TestDuplicateCanonicalConceptRejectedByDocsVerifier(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "contracts", "release",
		"canonical-paths.v1.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	rows := value["rows"].([]any)
	duplicate := make(map[string]any)
	for key, item := range rows[0].(map[string]any) {
		duplicate[key] = item
	}
	duplicate["ordinal"] = float64(len(rows) + 1)
	value["rows"] = append(rows, duplicate)
	value["row_count"] = float64(len(rows) + 1)
	updated, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "canonical-paths.v1.json")
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	err = validateCanonicalPaths("", path, "")
	if err == nil || !strings.Contains(err.Error(), "duplicate concept_id") {
		t.Fatalf("want duplicate concept rejection, got %v", err)
	}
}

func TestVerifyReleaseTruthDocsRejectsMisleadingCurrentReleaseLanguage(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "current_supported_surface.md")
	body := strings.Join([]string{
		"# Current Surface",
		"",
		"The current public profile is v0.3.0.",
		"The current public baseline is v0.1.2.",
		"The current release is v0.6.",
		"Tetra is ready for v1.0.",
	}, "\n")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	err := verifyReleaseTruthDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected misleading release language failure")
	}
	for _, want := range []string{"current.*v0.3", "v0.1.2", "current.*v0.6", "ready for v1.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyReleaseTruthDocsRejectsPerformanceAndTargetParityClaims(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "release_notes.md")
	body := strings.Join([]string{
		"# Release Notes",
		"",
		"Tetra is the fastest language in the official benchmark result.",
		"The package also proves target parity for memory production.",
		"The allocator has broad zero-cost performance across targets.",
	}, "\n")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	err := verifyReleaseTruthDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected performance/target parity claim failure")
	}
	for _, want := range []string{
		"fastest language",
		"official benchmark",
		"target parity",
		"zero-cost performance",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyReleaseTruthDocsRejectsMemory100FormalProofAndLeakClaims(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "release_notes.md")
	body := strings.Join([]string{
		"# Release Notes",
		"",
		"The release proves full formal proof of memory safety.",
		"Memory production now has all-target memory parity.",
		"The memory model has no leaks.",
		"Memory 100% is guaranteed for users.",
	}, "\n")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	err := verifyReleaseTruthDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected Memory100/formal/leak claim failure")
	}
	for _, want := range []string{
		"full formal proof",
		"all-target memory parity",
		"no leaks",
		"memory 100%",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyReleaseTruthDocsRejectsProductionPersistentObjectMemoryClaim(
	t *testing.T,
) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "release_notes.md")
	body := strings.Join([]string{
		"# Release Notes",
		"",
		("Tetra now ships production object memory backed by persistent " +
			"memory, Todium, memoryfield, WAL, FTS, vacuum, retention, stale memory, " +
			"and false memory gates."),
	}, "\n")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	err := verifyReleaseTruthDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected production persistent/object memory claim failure")
	}
	for _, want := range []string{
		"production object memory",
		"persistent memory",
		"todium",
		"memoryfield",
	} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyReleaseTruthDocsAllowsPersistentObjectMemoryNonGoal(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "release_notes.md")
	body := strings.Join([]string{
		"# Release Notes",
		"",
		("Persistent/object memory is an explicit non-goal for this " +
			"release: no production object memory, no production persistent memory, " +
			"and no Todium or memoryfield production claim exists until retention/" +
			"WAL/FTS/vacuum/stale/false-memory gates exist."),
	}, "\n")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := verifyReleaseTruthDocs([]string{doc}); err != nil {
		t.Fatalf("verifyReleaseTruthDocs: %v", err)
	}
}

func TestVerifyReleaseTruthDocsAllowsHistoricalTodoExclusion(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "2026-04-27-tetra-stabilization-5000-todo.md")
	body := "Historical TODO mentions current v0.6 and v0.1.2 for audit context.\n"
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := verifyReleaseTruthDocs([]string{doc}); err != nil {
		t.Fatalf("verifyReleaseTruthDocs: %v", err)
	}
}

func TestCurrentReleaseTruthDocPathsCoverCurrentUserAndSpecDocs(t *testing.T) {
	paths := currentReleaseTruthDocPaths()
	text := strings.Join(paths, "\n")
	for _, want := range []string{
		"README.md",
		"docs/release/v1_0/v1_0_scope_decisions.md",
		"docs/spec/core/current_supported_surface.md",
		"docs/spec/surface/surface_v1.md",
		"docs/spec/flow/v0_2_scope.md",
		"docs/user/reference/examples_index.md",
		"docs/user/start/getting_started.md",
		"docs/user/start/language_tour.md",
		"docs/user/surface/surface_guide.md",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("currentReleaseTruthDocPaths missing %s in %v", want, paths)
		}
	}
	for _, forbidden := range []string{"docs/plans/", "docs/release-notes/"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf(
				"currentReleaseTruthDocPaths should not include historical %s paths: %v",
				forbidden,
				paths,
			)
		}
	}
}

func TestVerifyV10ScopeDecisionRecordAcceptsAutonomouslyDecidedScope(t *testing.T) {
	doc, actorManifest := writeV10ScopeDecisionFixture(
		t,
		validV10ScopeDecisionRecordBody(),
		validV10ActorManifestBody(),
	)
	if err := verifyV10ScopeDecisionRecord(doc, actorManifest); err != nil {
		t.Fatalf("verifyV10ScopeDecisionRecord: %v", err)
	}
}

func TestVerifyV10ScopeDecisionRecordRejectsPendingA0(t *testing.T) {
	body := strings.Replace(
		validV10ScopeDecisionRecordBody(),
		"Status: DECIDED",
		"Status: pending",
		1,
	)
	doc, actorManifest := writeV10ScopeDecisionFixture(
		t,
		body,
		validV10ActorManifestBody(),
	)
	err := verifyV10ScopeDecisionRecord(doc, actorManifest)
	if err == nil || !strings.Contains(err.Error(), "A0 status") {
		t.Fatalf("expected A0 status failure, got %v", err)
	}
}

func TestVerifyV10ScopeDecisionRecordRejectsApprovalShapedA0(t *testing.T) {
	body := strings.Replace(
		validV10ScopeDecisionRecordBody(),
		"Status: DECIDED",
		"Status: approved\nApproval scope: full v1",
		1,
	)
	doc, actorManifest := writeV10ScopeDecisionFixture(
		t,
		body,
		validV10ActorManifestBody(),
	)
	err := verifyV10ScopeDecisionRecord(doc, actorManifest)
	if err == nil ||
		(!strings.Contains(err.Error(), "want DECIDED") &&
			!strings.Contains(err.Error(), "approval-shaped")) {
		t.Fatalf("expected autonomous-decision validation failure, got %v", err)
	}
}

func TestVerifyV10ScopeDecisionRecordRejectsActorManifestDrift(t *testing.T) {
	body := strings.Replace(
		validV10ScopeDecisionRecordBody(),
		"strict_aggregate_release_gate",
		"strict_release_gate",
		1,
	)
	doc, actorManifest := writeV10ScopeDecisionFixture(
		t,
		body,
		validV10ActorManifestBody(),
	)
	err := verifyV10ScopeDecisionRecord(doc, actorManifest)
	if err == nil || !strings.Contains(err.Error(), "strict_aggregate_release_gate") {
		t.Fatalf("expected Actor capability drift failure, got %v", err)
	}
}

func writeV10ScopeDecisionFixture(
	t *testing.T,
	docBody string,
	manifestBody string,
) (string, string) {
	t.Helper()
	dir := t.TempDir()
	doc := filepath.Join(dir, "v1_0_scope_decisions.md")
	manifest := filepath.Join(dir, "actor-capability-manifest.v1.json")
	if err := os.WriteFile(doc, []byte(docBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(manifestBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return doc, manifest
}

func validV10ScopeDecisionRecordBody() string {
	lines := []string{
		"# Tetra v1.0.0 Scope Decisions",
		"Status: DECIDED",
		"Decision: A0",
		"Decision scope: full v1",
		"Decision authority: user-delegated autonomous technical adjudication",
		"Owner: architecture council under delegated authority",
		"Reviewer: /root/p13_docs_manifest_scope and /root/p15_feasibility",
		"Decision date: 2026-07-14",
		"Production baseline: linux-x64",
		"Surface headless oracle: release evidence target",
		"Surface linux-x64 real-window: production target",
		"Surface wasm32-web browser-canvas: production target",
		"Surface macOS: unsupported",
		"Surface Windows: unsupported",
		"Surface wasm32-wasi UI: unsupported",
		"Compiler macos-x64: build-only",
		"Compiler windows-x64: build-only",
		"Compiler wasm32-wasi: runner",
		"Compiler wasm32-web: runner",
		"Compiler linux-x86: build-only",
		"Compiler linux-x32: build-only",
		"Linux-x64 native Actor platform: mandatory",
		"Actor final report count: 16",
		"Eco distributed network: post-v1",
		"Historical flow scope: adopt",
		"Historical root scope duplicate: supersede",
		"Historical distributed Eco claim: post-v1",
	}
	lines = append(lines, v10ActorCapabilities()...)
	lines = append(lines, v10ActorReports()...)
	return strings.Join(lines, "\n") + "\n"
}

func validV10ActorManifestBody() string {
	return strings.Join([]string{
		`{`,
		`  "schema": "tetra.actor.capability_manifest.v1",`,
		`  "release_target": {`,
		`    "primary": "linux-x64",`,
		`    "full_production_targets": ["linux-x64"]`,
		`  },`,
		`  "required_v1_capabilities": [`,
		`    "` + strings.Join(v10ActorCapabilities(), `", "`) + `"`,
		`  ],`,
		`  "required_final_reports": [`,
		`    "` + strings.Join(v10ActorReports(), `", "`) + `"`,
		`  ]`,
		`}`,
	}, "\n") + "\n"
}

func v10ActorCapabilities() []string {
	return []string{
		"production_multithreaded_scheduler",
		"actor_lifecycle_supervision",
		"supervision_restart_tree",
		"cluster_membership",
		"reconnect_retry_tls_auth",
		"distributed_region_serialization",
		"full_structured_concurrency",
		"production_broker_deployment",
		"native_surface_host",
		"app_grade_text_filesystem_package",
		"flagship_native_reference_app",
		"benchmark_rust_c_parity",
		"runtime_stress_invariants",
		"strict_aggregate_release_gate",
	}
}

func v10ActorReports() []string {
	return []string{
		"actor-runtime-v2.json",
		"actor-scheduler-linux-x64.json",
		"actor-mailbox-memory.json",
		"actor-structured-concurrency.json",
		"actor-supervision.json",
		"actor-cluster-membership.json",
		"actor-distributed-runtime-v2.json",
		"actor-transport-security.json",
		"actor-broker-deployment.json",
		"surface-native-host.json",
		"surface-text-filesystem-app.json",
		"flagship-native-app.json",
		"benchmark-rust-c-parity.json",
		"runtime-stress-invariants.json",
		"artifact-hashes.json",
		"final-readiness.json",
	}
}

func TestVerifySurfaceReleaseDocsRejectsFakePromotionClaims(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{
			name: "macos-current",
			body: testDocLines(
				"macOS Surface is current for Surface v1.",
				"Unsupported targets: wasm32-wasi.",
				surfaceGateCommand(),
			),
			want: "macOS Surface",
		},
		{
			name: "windows-current",
			body: testDocLines(
				"Windows Surface is release-ready for Surface v1.",
				"Unsupported targets: wasm32-wasi.",
				surfaceGateCommand(),
			),
			want: "Windows Surface",
		},
		{
			name: "metadata-only-production-accessibility",
			body: testDocLines(
				"metadata-only accessibility is production accessibility.",
				"Unsupported targets: macOS, Windows, wasm32-wasi.",
				surfaceGateCommand(),
			),
			want: "metadata-only",
		},
		{
			name: "dom-ui-model",
			body: testDocLines(
				"DOM UI is the Surface model.",
				"Unsupported targets: macOS, Windows, wasm32-wasi.",
				surfaceGateCommand(),
			),
			want: "DOM UI",
		},
		{
			name: "user-js-allowed",
			body: testDocLines(
				"user JS app logic is allowed in Surface apps.",
				"Unsupported targets: macOS, Windows, wasm32-wasi.",
				surfaceGateCommand(),
			),
			want: "user JS",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := writeSurfaceReleaseDoc(t, tc.body)
			err := verifySurfaceReleaseDocs([]string{doc})
			if err == nil {
				t.Fatalf("expected Surface release docs fake-promotion failure")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestVerifySurfaceReleaseDocsRequireUnsupportedTargetsAndReleaseGate(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{
			name: "missing-unsupported-targets",
			body: testDocLines(
				"Surface v1 scope is linux-x64 real-window and wasm32-web browser-canvas.",
				surfaceGateCommand(),
			),
			want: "unsupported targets",
		},
		{
			name: "missing-release-gate-command",
			body: testDocLines(
				("Surface v1 scope is linux-x64 real-window and wasm32-web browser-" +
					"canvas. Unsupported targets: macOS, Windows, wasm32-wasi."),
			),
			want: "release-gate.sh",
		},
		{
			name: "missing-claim-tier-vocabulary",
			body: testDocLines(
				surfaceScopeSentence(),
				"",
				surfaceGateCommand(),
				surfaceProductGateCommand(),
			),
			want: "PROD_STABLE_SCOPED",
		},
		{
			name: "missing-product-gate-command",
			body: testDocLines(
				surfaceScopeSentence()+" "+surfaceClaimTierSentence(),
				"",
				surfaceGateCommand(),
			),
			want: "product-gate.sh",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := writeSurfaceReleaseDoc(t, tc.body)
			err := verifySurfaceReleaseDocs([]string{doc})
			if err == nil {
				t.Fatalf("expected Surface release docs requirement failure")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}

	okDoc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			strings.Join([]string{
				surfaceScopeSentence(),
				surfaceBoundarySentence(),
				surfaceClaimTierSentence(),
			}, " "),
			"",
			surfaceGateCommand(),
			surfaceProductGateCommand(),
		),
	)
	if err := verifySurfaceReleaseDocs([]string{okDoc}); err != nil {
		t.Fatalf("verifySurfaceReleaseDocs accepted doc: %v", err)
	}
}

func TestVerifySurfaceReleaseDocsRequireP28GovernancePerDocument(t *testing.T) {
	fullDoc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence()+" "+surfaceClaimTierSentence(),
			"",
			surfaceGateCommand(),
			surfaceProductGateCommand(),
		),
	)
	missingTierDoc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence(),
			"",
			surfaceGateCommand(),
			surfaceProductGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{fullDoc, missingTierDoc})
	if err == nil {
		t.Fatalf("expected per-document claim-tier requirement failure")
	}
	if !strings.Contains(err.Error(), "PROD_STABLE_SCOPED") {
		t.Fatalf("error = %v, want PROD_STABLE_SCOPED diagnostic", err)
	}
}

func TestVerifySurfaceReleaseDocsRejectsMixedGPUProductionWithoutEvidenceClause(
	t *testing.T,
) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence()+" "+surfaceClaimTierSentence(),
			"",
			"Surface GPU rendering is production supported without additional evidence.",
			"",
			surfaceGateCommand(),
			surfaceProductGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected mixed GPU production claim failure")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "gpu") {
		t.Fatalf("error = %v, want GPU diagnostic", err)
	}
}

func TestVerifySurfaceReleaseDocsAcceptsWrappedNonclaimRecord(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence(),
			surfaceClaimTierSentence(),
			"- **Tier:** `NONCLAIM`",
			("  - **Surface meaning:** Windows/macOS production, GPU rendering, "+
				"and platform widgets are"),
			"    unsupported and must not be claimed as current production support.",
			surfaceGateCommand(),
			surfaceProductGateCommand(),
		),
	)
	if err := verifySurfaceReleaseDocs([]string{doc}); err != nil {
		t.Fatalf("verifySurfaceReleaseDocs wrapped nonclaim: %v", err)
	}
}

func TestVerifySurfaceReleaseDocsAcceptsScopedCompatibilityAndNonclaims(t *testing.T) {
	for _, statement := range []string{
		("Self-host evidence is current and records blockers for a cross-platform " +
			"bootstrap story; it does not claim Surface support."),
		("The report keeps lib.core.widgets supported as a Surface v1 compatibility " +
			"layer, proves Button/TextBox equivalence, and records Block as the only " +
			"core primitive."),
		("The fixture remains experimental metadata-only accessibility evidence " +
			"rather than platform accessibility or production accessibility support."),
	} {
		doc := writeSurfaceReleaseDoc(
			t,
			testDocLines(
				surfaceScopeSentence(),
				surfaceClaimTierSentence(),
				statement,
				surfaceBoundarySentence(),
				surfaceGateCommand(),
				surfaceProductGateCommand(),
			),
		)
		if err := verifySurfaceReleaseDocs([]string{doc}); err != nil {
			t.Fatalf("verifySurfaceReleaseDocs scoped statement %q: %v", statement, err)
		}
	}
}

func TestVerifySurfaceReleaseDocsRejectsFinalCurrentClaimOwnership(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence()+" "+surfaceClaimTierSentence(),
			"",
			"The release gate is the source of truth for the final current claim.",
			"",
			surfaceGateCommand(),
			surfaceProductGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected final current claim ownership failure")
	}
	if !strings.Contains(err.Error(), "final current claim") {
		t.Fatalf("error = %v, want final current claim diagnostic", err)
	}
}

func TestSurfaceDocsOverclaimRejectsTmpEvidenceAsCurrentProof(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence()+" "+surfaceBoundarySentence(),
			"",
			(surfaceGateCommand()+
				" --report-dir /tmp/tetra-surface-release-v1-current"),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected Surface release docs to reject /tmp current evidence")
	}
	if !strings.Contains(err.Error(), "/tmp") {
		t.Fatalf("error = %v, want /tmp rejection", err)
	}
}

func TestSurfaceOverclaimRejectsGPUAndNativeWidgets(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence()+" "+surfaceBoundarySentence(),
			"",
			("GPU rendering is production-supported for Surface v1. Platform-native "+
				"widgets are release-ready."),
			"",
			surfaceGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected Surface docs to reject GPU/native-widget overclaims")
	}
	for _, want := range []string{"GPU", "native widget"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestUnsupportedSurfaceTargetsRejectsCrossPlatformProductionClaim(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence(),
			"",
			("Surface is a production cross-platform UI runtime across macOS, "+
				"Windows, linux, and wasm32-wasi."),
			"",
			surfaceGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected Surface docs to reject cross-platform production overclaim")
	}
	if !strings.Contains(err.Error(), "cross-platform") {
		t.Fatalf("expected cross-platform in error, got %v", err)
	}
}

func TestSurfaceOverclaimRejectsRichTextScreenReaderDOMReactUserJS(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence(),
			"",
			("Rich text editing is production-supported. Full screen-reader support "+
				"is release-ready. DOM UI is production-supported. React apps are "+
				"current Surface apps. User JS app logic is allowed in Surface apps."),
			"",
			surfaceGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf(
			"expected Surface docs to reject rich-text/screen-reader/DOM/React/user-JS overclaims",
		)
	}
	for _, want := range []string{"rich text", "screen-reader", "DOM UI", "React", "user JS"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestSurfaceBlockSystemRejectsCoreWidgetPrimitiveClaims(t *testing.T) {
	doc := writeSurfaceReleaseDoc(
		t,
		testDocLines(
			surfaceScopeSentence(),
			"",
			("Button is a core Surface primitive. TextField is a core Surface "+
				"primitive. Card is a core Surface primitive."),
			"",
			surfaceGateCommand(),
		),
	)
	err := verifySurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected Surface docs to reject core widget primitive claims")
	}
	for _, want := range []string{"Button", "TextField", "Card"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyMemoryIslandsSurfaceReleaseDocsRejectsIncompleteScope(t *testing.T) {
	doc := writeMemoryIslandsSurfaceReleaseDoc(
		t,
		"Memory/Islands/Surface scoped release truth.\n",
	)
	err := verifyMemoryIslandsSurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected incomplete Memory/Islands/Surface release docs failure")
	}
	for _, want := range []string{
		"validate-island-proof",
		"memory-islands-surface-production-gate.sh",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyMemoryIslandsSurfaceReleaseDocsRejectsBroadOverclaim(t *testing.T) {
	doc := writeMemoryIslandsSurfaceReleaseDoc(t, strings.Join([]string{
		validMemoryIslandsSurfaceReleaseDocBody(),
		"Memory/Islands/Surface is fully production-ready across all targets.",
	}, "\n"))
	err := verifyMemoryIslandsSurfaceReleaseDocs([]string{doc})
	if err == nil {
		t.Fatalf("expected Memory/Islands/Surface broad overclaim failure")
	}
	if !strings.Contains(err.Error(), "fully production-ready") {
		t.Fatalf("expected fully production-ready in error, got %v", err)
	}
}

func TestVerifyMemoryIslandsSurfaceReleaseDocsAcceptsScopedEvidence(t *testing.T) {
	doc := writeMemoryIslandsSurfaceReleaseDoc(
		t,
		validMemoryIslandsSurfaceReleaseDocBody(),
	)
	if err := verifyMemoryIslandsSurfaceReleaseDocs([]string{doc}); err != nil {
		t.Fatalf("verifyMemoryIslandsSurfaceReleaseDocs: %v", err)
	}
}

func TestVerifyFinalMemoryIslandsSurfaceProductionAuditRejectsMissingCommands(
	t *testing.T,
) {
	body := strings.ReplaceAll(
		validFinalMemoryIslandsSurfaceProductionAuditBody(),
		"git status --short",
		"",
	)
	doc := writeFinalMemoryIslandsSurfaceProductionAudit(t, body)
	err := verifyMemorySurfaceAudit([]string{doc})
	if err == nil {
		t.Fatalf("expected final production audit to reject missing command evidence")
	}
	if !strings.Contains(err.Error(), "git status --short") {
		t.Fatalf("expected git status command in error, got %v", err)
	}
}

func TestVerifyFinalMemoryIslandsSurfaceProductionAuditRejectsBroadReadyClaim(
	t *testing.T,
) {
	doc := writeFinalMemoryIslandsSurfaceProductionAudit(
		t,
		appendTestDocLines(
			validFinalMemoryIslandsSurfaceProductionAuditBody(),
			"Integrated: PROD_READY_PROVEN across all targets.",
		),
	)
	err := verifyMemorySurfaceAudit([]string{doc})
	if err == nil {
		t.Fatalf(
			"expected final production audit to reject broad PROD_READY_PROVEN claim",
		)
	}
	if !strings.Contains(strings.ToLower(err.Error()), "prod_ready_proven") {
		t.Fatalf("expected PROD_READY_PROVEN in error, got %v", err)
	}
}

func TestVerifyFinalMemoryIslandsSurfaceProductionAuditAcceptsScopedEvidence(
	t *testing.T,
) {
	doc := writeFinalMemoryIslandsSurfaceProductionAudit(
		t,
		validFinalMemoryIslandsSurfaceProductionAuditBody(),
	)
	if err := verifyMemorySurfaceAudit([]string{doc}); err != nil {
		t.Fatalf("verifyFinalMemoryIslandsSurfaceProductionAudit: %v", err)
	}
}

func TestVerifyFinalMemoryIslandsSurfaceProductionAuditAcceptsWrappedCommands(
	t *testing.T,
) {
	body := strings.Replace(
		validFinalMemoryIslandsSurfaceProductionAuditBody(),
		("Commands: go test -buildvcs=false ./tools/cmd/verify-docs -run " +
			"'Final|Production|Audit|Overclaim' -count=1"),
		("Commands: go test -buildvcs=false ./tools/cmd/verify-docs -run\n" +
			"'Final\\|Production\\|Audit\\|Overclaim' -count=1"),
		1,
	)
	body = strings.Replace(
		body,
		("Commands: go run -buildvcs=false ./tools/cmd/verify-docs --" +
			"manifest docs/generated/manifest.json"),
		("Commands: go run -buildvcs=false ./tools/cmd/verify-docs\n" +
			"--manifest docs/generated/manifest.json"),
		1,
	)
	doc := writeFinalMemoryIslandsSurfaceProductionAudit(t, body)
	if err := verifyMemorySurfaceAudit([]string{doc}); err != nil {
		t.Fatalf("verify wrapped final audit commands: %v", err)
	}
}

func TestVerifyMemoryIslandsFinalProductionReadinessAuditRejectsMissingSections(
	t *testing.T,
) {
	body := strings.ReplaceAll(
		validMemoryIslandsFinalProductionReadinessAuditBody(),
		"## Command Log",
		"## Commands",
	)
	body = strings.ReplaceAll(body, "## Artifact Hashes", "## Hashes")
	body = strings.ReplaceAll(body, "## Residual Risks", "## Risks")
	doc := writeMemoryIslandsFinalProductionReadinessAudit(t, body)
	err := verifyMemoryReadinessAudit([]string{doc})
	if err == nil {
		t.Fatalf(
			("expected final Memory/Islands audit to reject missing command " +
				"log/artifact hash/residual risk sections"),
		)
	}
	for _, want := range []string{"command log", "artifact hashes", "residual risks"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyMemoryIslandsFinalProductionReadinessAuditRejectsBroadReadyClaim(
	t *testing.T,
) {
	doc := writeMemoryIslandsFinalProductionReadinessAudit(
		t,
		validMemoryIslandsFinalProductionReadinessAuditBody()+"\nMemory verdict: `PROD_READY_PROVEN`\n",
	)
	err := verifyMemoryReadinessAudit([]string{doc})
	if err == nil {
		t.Fatalf("expected final Memory/Islands audit to reject broad ready claim")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "prod_ready_proven") {
		t.Fatalf("expected PROD_READY_PROVEN in error, got %v", err)
	}
}

func TestVerifyMemoryIslandsFinalProductionReadinessAuditAcceptsHonestScopedEvidence(
	t *testing.T,
) {
	doc := writeMemoryIslandsFinalProductionReadinessAudit(
		t,
		validMemoryIslandsFinalProductionReadinessAuditBody(),
	)
	if err := verifyMemoryReadinessAudit([]string{doc}); err != nil {
		t.Fatalf("verifyMemoryIslandsFinalProductionReadinessAudit: %v", err)
	}
}

func TestVerifyMemoryIslandsFinalProductionReadinessAuditAcceptsWrappedCommands(
	t *testing.T,
) {
	body := validMemoryIslandsFinalProductionReadinessAuditBody()
	original := strings.Join([]string{
		"`go test -race -buildvcs=false ./compiler/internal/islandkernel",
		"./compiler/internal/memoryfacts ./compiler/internal/memoryfacts_test",
		"./compiler/internal/semantics ./compiler/internal/plir",
		"./compiler/internal/validation ./cli/internal/actornet -count=1`",
	}, " ")
	wrapped := strings.Join([]string{
		"`go test -race -buildvcs=false ./compiler/internal/islandkernel",
		"./compiler/internal/memoryfacts ./compiler/internal/memoryfacts_test",
		"./compiler/internal/semantics ./compiler/internal/plir",
		"./compiler/internal/validation ./cli/internal/actornet -count=1`",
	}, "\n")
	if !strings.Contains(body, original) {
		t.Fatal("test fixture lost race command")
	}
	body = strings.Replace(body, original, wrapped, 1)
	doc := writeMemoryIslandsFinalProductionReadinessAudit(t, body)
	if err := verifyMemoryReadinessAudit([]string{doc}); err != nil {
		t.Fatalf("verifyMemoryIslandsFinalProductionReadinessAudit: %v", err)
	}
}

func TestVerifyMemoryIslandsFinalActorBenchmarkHandoffRejectsActorProductionClaimWithoutGate(
	t *testing.T,
) {
	doc := writeMemoryIslandsFinalActorBenchmarkHandoff(
		t,
		appendTestDocLines(
			validMemoryIslandsFinalActorBenchmarkHandoffBody(),
			"The production actor runtime is ready now.",
			"The actor production gate passed.",
		),
	)
	err := verifyActorBenchmarkHandoff([]string{doc})
	if err == nil {
		t.Fatalf(
			"expected final actor handoff to reject production actor claim without gate evidence",
		)
	}
	for _, want := range []string{"production actor runtime", "actor production gate passed"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyMemoryIslandsFinalActorBenchmarkHandoffRejectsBenchmarkOverclaim(
	t *testing.T,
) {
	doc := writeMemoryIslandsFinalActorBenchmarkHandoff(
		t,
		appendTestDocLines(
			validMemoryIslandsFinalActorBenchmarkHandoffBody(),
			"Benchmark phase may claim an official benchmark result and C++/Rust parity.",
		),
	)
	err := verifyActorBenchmarkHandoff([]string{doc})
	if err == nil {
		t.Fatalf("expected final actor handoff to reject benchmark overclaim")
	}
	for _, want := range []string{"official benchmark", "c++/rust parity"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyMemoryIslandsFinalActorBenchmarkHandoffAcceptsScopedPreconditions(
	t *testing.T,
) {
	doc := writeMemoryIslandsFinalActorBenchmarkHandoff(
		t,
		validMemoryIslandsFinalActorBenchmarkHandoffBody(),
	)
	if err := verifyActorBenchmarkHandoff([]string{doc}); err != nil {
		t.Fatalf("verifyMemoryIslandsFinalActorBenchmarkHandoff: %v", err)
	}
}

func TestVerifyMemoryIslandsFinalActorBenchmarkHandoffAcceptsWrappedEvidence(
	t *testing.T,
) {
	body := validMemoryIslandsFinalActorBenchmarkHandoffBody()
	body = strings.Replace(
		body,
		"separate Actor Runtime Production Foundation plan",
		"separate Actor Runtime Production Foundation\nplan",
		1,
	)
	body = strings.Replace(
		body,
		"fake-evidence rejection",
		"fake-evidence\nrejection",
		1,
	)
	doc := writeMemoryIslandsFinalActorBenchmarkHandoff(t, body)
	if err := verifyActorBenchmarkHandoff([]string{doc}); err != nil {
		t.Fatalf("verify wrapped actor/benchmark handoff: %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsBroadActorProductionClaim(
	t *testing.T,
) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		validActorRuntimeFoundationDocBody()+".\nThe full production actor runtime is ready now.\n",
	)
	err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	)
	if err == nil {
		t.Fatalf(
			"expected actor foundation docs to reject broad production actor claim",
		)
	}
	if !strings.Contains(
		strings.ToLower(err.Error()),
		"full production actor runtime",
	) {
		t.Fatalf("expected full production actor runtime in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsProdReadyProvenClaim(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		validActorRuntimeFoundationDocBody()+".\nActor foundation verdict: PROD_READY_PROVEN.\n",
	)
	err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	)
	if err == nil {
		t.Fatalf("expected actor foundation docs to reject PROD_READY_PROVEN claim")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "prod_ready_proven") {
		t.Fatalf("expected PROD_READY_PROVEN in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsAllowsProdReadyProvenNonClaim(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		validActorRuntimeFoundationDocBody()+"\n`PROD_READY_PROVEN`: `NOT_CLAIMED`.\n",
	)
	if err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	); err != nil {
		t.Fatalf("verifyActorRuntimeFoundationDocs: %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsNonLinuxDistributedClaim(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		appendTestDocLines(
			validActorRuntimeFoundationDocBody()+".",
			"Windows distributed actor runtime support is production-ready.",
		),
	)
	err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	)
	if err == nil {
		t.Fatalf(
			"expected actor foundation docs to reject non-Linux distributed actor claim",
		)
	}
	if !strings.Contains(
		strings.ToLower(err.Error()),
		"windows distributed actor runtime",
	) {
		t.Fatalf("expected Windows distributed actor runtime in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsDistributedZeroCopyClaim(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		validActorRuntimeFoundationDocBody()+".\nDistributed zero-copy pointer transfer is supported.\n",
	)
	err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	)
	if err == nil {
		t.Fatalf("expected actor foundation docs to reject distributed zero-copy claim")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "distributed zero-copy") {
		t.Fatalf("expected distributed zero-copy in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsMissingDistributedTargetMatrix(
	t *testing.T,
) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		strings.Replace(
			validActorRuntimeFoundationDocBody(),
			distributedRuntimeTargetMatrixDocBody(),
			"",
			1,
		),
	)
	err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	)
	if err == nil {
		t.Fatalf("expected actor foundation docs to require distributed target matrix")
	}
	if !strings.Contains(err.Error(), "Distributed Runtime Target Matrix") {
		t.Fatalf("expected Distributed Runtime Target Matrix in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsMissingBenchmarkNonClaim(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(
		t,
		strings.Replace(
			validActorRuntimeFoundationDocBody(),
			"no benchmark superiority, no C++/Rust parity, and no official benchmark claim",
			"",
			1,
		),
	)
	err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	)
	if err == nil {
		t.Fatalf("expected actor foundation docs to require actor benchmark nonclaim")
	}
	if !strings.Contains(err.Error(), "no benchmark superiority") {
		t.Fatalf("expected actor benchmark nonclaim in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsRejectsStaleManifestFeature(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(t, validActorRuntimeFoundationDocBody())
	features := validActorRuntimeFoundationFeatures()
	features[0].Stability = ("current Linux-x64 runtime evidence without the final actor " +
		"foundation gate")
	err := verifyActorRuntimeFoundationDocs([]string{doc}, features)
	if err == nil {
		t.Fatalf("expected actor foundation docs to reject stale manifest feature")
	}
	if !strings.Contains(err.Error(), "tetra.actor.production_foundation.v1") {
		t.Fatalf("expected production foundation schema in error, got %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsAcceptsScopedGateEvidence(t *testing.T) {
	doc := writeActorRuntimeFoundationDoc(t, validActorRuntimeFoundationDocBody())
	if err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	); err != nil {
		t.Fatalf("verifyActorRuntimeFoundationDocs: %v", err)
	}
}

func TestVerifyActorRuntimeFoundationDocsAcceptsTargetRecordForm(t *testing.T) {
	body := strings.Replace(
		validActorRuntimeFoundationDocBody(),
		distributedRuntimeTargetMatrixDocBody(),
		distributedRuntimeTargetRecordBody(),
		1,
	)
	doc := writeActorRuntimeFoundationDoc(t, body)
	if err := verifyActorRuntimeFoundationDocs(
		[]string{doc},
		validActorRuntimeFoundationFeatures(),
	); err != nil {
		t.Fatalf("verify Actor target record form: %v", err)
	}
}

func TestDefaultActorRuntimeFoundationDocPathsIncludeHistoricalFinalAudit(
	t *testing.T,
) {
	paths := defaultActorRuntimeFoundationDocPaths()
	want := filepath.FromSlash(
		"docs/audits/runtime/actors/actor-runtime-production-foundation-final.md",
	)
	for _, path := range paths {
		if path == want {
			return
		}
	}
	t.Fatalf("defaultActorRuntimeFoundationDocPaths() missing %q: %#v", want, paths)
}

func TestVerifyRAMContractCompilerDocsRejectsIncompleteDocs(t *testing.T) {
	paths := writeRAMContractDocsSet(t, "RAM Contract Compiler\n")
	err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	)
	if err == nil {
		t.Fatalf("expected incomplete RAM contract docs failure")
	}
	for _, want := range []string{"tetra.ram-contract-report.v1", "ram-contract-linux-x64-smoke.sh"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q in error, got %v", want, err)
		}
	}
}

func TestVerifyRAMContractCompilerDocsRejectsForbiddenClaim(t *testing.T) {
	paths := writeRAMContractDocsSet(
		t,
		validRAMContractDocsBody()+"\nRAM Contract Compiler proves zero heap for all programs.\n",
	)
	err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	)
	if err == nil {
		t.Fatalf("expected RAM contract docs forbidden claim failure")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "zero heap for all programs") {
		t.Fatalf("expected zero heap claim in error, got %v", err)
	}
}

func TestVerifyRAMContractCompilerDocsRejectsUnsupportedValidatorFlag(t *testing.T) {
	paths := writeRAMContractDocsSet(
		t,
		appendTestDocLines(
			validRAMContractDocsBody(),
			("go run ./tools/cmd/validate-ram-contract-release "+
				"--report reports/ram-contract-release"),
		),
	)
	err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	)
	if err == nil {
		t.Fatalf("expected unsupported RAM contract validator flag failure")
	}
	if !strings.Contains(err.Error(), "validate-ram-contract-release --report") {
		t.Fatalf("expected unsupported flag in error, got %v", err)
	}
}

func TestVerifyRAMContractCompilerDocsRejectsStaleReadinessHead(t *testing.T) {
	if _, ok := currentGitHeadForDocs(); !ok {
		t.Skip("git head unavailable")
	}
	paths := writeRAMContractDocsSet(t, validRAMContractDocsBody())
	stale := "0000000000000000000000000000000000000000"
	body := validRAMContractDocsBody() + "\nGit head: " + stale + "\n"
	if err := os.WriteFile(paths.Readiness, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	)
	if err == nil {
		t.Fatalf("expected stale readiness git head failure")
	}
	if !strings.Contains(err.Error(), "stale readiness git head "+stale) {
		t.Fatalf("expected stale head in error, got %v", err)
	}
}

func TestVerifyRAMContractCompilerDocsAcceptsDirectParentReadinessHead(t *testing.T) {
	parent, ok := currentGitParentForDocs()
	if !ok {
		t.Skip("git parent unavailable")
	}
	paths := writeRAMContractDocsSet(t, validRAMContractDocsBody())
	body := validRAMContractDocsBody() + "\nGit head: " + parent + "\n"
	if err := os.WriteFile(paths.Readiness, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	); err != nil {
		t.Fatalf(
			"verifyRAMContractCompilerDocs accepted direct parent evidence head: %v",
			err,
		)
	}
}

func TestVerifyRAMContractCompilerDocsAcceptsScopedEvidence(t *testing.T) {
	paths := writeRAMContractDocsSet(t, validRAMContractDocsBody())
	if err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	); err != nil {
		t.Fatalf("verifyRAMContractCompilerDocs: %v", err)
	}
}

func TestVerifyRAMContractCompilerDocsAcceptsWrappedNonclaim(t *testing.T) {
	body := strings.Replace(
		validRAMContractDocsBody(),
		"no full formal proof claim\nno all-target RAM parity claim",
		("no\nall-target RAM parity claim\n" + strings.Repeat("boundary ", 48) +
			"\nno full formal proof claim"),
		1,
	)
	paths := writeRAMContractDocsSet(t, body)
	if err := verifyRAMContractCompilerDocs(
		paths,
		[]featureManifest{validVerifyDocsRAMContractFeature()},
	); err != nil {
		t.Fatalf("verify wrapped RAM nonclaim: %v", err)
	}
}
