package surface2truth

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureHead = "0123456789abcdef0123456789abcdef01234567"
const fixtureScanSHA256 = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestScanRepositoryFindsAllBlockerClasses(t *testing.T) {
	root := newFixtureRepository(t)
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("ScanRepository failed: %v", err)
	}

	want := []string{
		BlockerCurrentDerivedGolden,
		BlockerGoSceneEnrichment,
		BlockerHardcodedPerformanceObservations,
		BlockerManualMorphFrameRenderer,
		BlockerProceduralReferenceRGBA,
		BlockerReconstructedInspector,
		BlockerSourceNameCommandStream,
	}
	if got := blockerClasses(report.Blockers); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("blocker classes = %v, want %v", got, want)
	}
	wantHead := strings.TrimSpace(gitOutput(t, root, "rev-parse", "HEAD"))
	if report.GitHead != wantHead {
		t.Fatalf("git_head = %q, want %q", report.GitHead, wantHead)
	}
	if len(report.ScanSHA256) != len("sha256:")+64 ||
		!strings.HasPrefix(report.ScanSHA256, "sha256:") {
		t.Fatalf("scan_sha256 = %q, want sha256:<64 lowercase hex>", report.ScanSHA256)
	}
	if report.WorktreeDirty {
		t.Fatal("clean fixture repository reported worktree_dirty=true")
	}
	if report.Status != StatusHistoricalNonclaim || report.PromotionEligible {
		t.Fatalf("report identity = %#v, want honest historical nonclaim", report)
	}
	if report.TrustedSurface2Producers == nil || len(report.TrustedSurface2Producers) != 1 || report.TrustedSurface2Producers[0] != TrustedGoldenProducer {
		t.Fatalf(
			"trusted_surface2_producers = %#v, want validator-owned golden producer",
			report.TrustedSurface2Producers,
		)
	}
}

func TestScanRepositoryBindsCompleteContentAndDirtyState(t *testing.T) {
	root := newFixtureRepository(t)
	first, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("first ScanRepository failed: %v", err)
	}
	second, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("second ScanRepository failed: %v", err)
	}
	if first.ScanSHA256 != second.ScanSHA256 {
		t.Fatalf("identical scans differ: %q != %q", first.ScanSHA256, second.ScanSHA256)
	}

	changed := filepath.Join(root, "packages", "tetra-surface", "lib", "core", "morph", "morph.tetra")
	file, err := os.OpenFile(changed, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open scan input: %v", err)
	}
	if _, err := file.WriteString("\n# changed content\n"); err != nil {
		_ = file.Close()
		t.Fatalf("change scan input: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close scan input: %v", err)
	}
	third, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("third ScanRepository failed: %v", err)
	}
	if third.ScanSHA256 == first.ScanSHA256 {
		t.Fatalf("scan_sha256 did not change after complete content changed: %q", third.ScanSHA256)
	}
	if !third.WorktreeDirty {
		t.Fatal("modified fixture repository reported worktree_dirty=false")
	}
}

func TestScanRepositoryRejectsNestedRepositoryDirectory(t *testing.T) {
	root := newFixtureRepository(t)
	nested := filepath.Join(root, "tools")
	report, err := ScanRepository(nested)
	if err == nil {
		t.Fatalf("ScanRepository(%s) = %#v, want canonical-root error", nested, report)
	}
	if !strings.Contains(err.Error(), "canonical repository root") {
		t.Fatalf("ScanRepository nested error = %v, want canonical-root diagnostic", err)
	}
}

func TestScanRepositoryRejectsMissingRequiredScanFile(t *testing.T) {
	root := newFixtureRepository(t)
	required := filepath.Join(root, "packages", "tetra-surface", "lib", "core", "morph", "morph.tetra")
	if err := os.Remove(required); err != nil {
		t.Fatalf("remove required scan file: %v", err)
	}
	report, err := ScanRepository(root)
	if err == nil {
		t.Fatalf("ScanRepository with missing required file = %#v, want error", report)
	}
	if !strings.Contains(err.Error(), "required scan file") {
		t.Fatalf("missing required scan file error = %v", err)
	}
}

func TestCurrentRepositoryReportIsMarkerFreeButNotPromotionEligible(t *testing.T) {
	root := currentRepositoryRoot(t)
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("ScanRepository current repository failed: %v", err)
	}
	if err := Validate(report); err != nil {
		t.Fatalf("Validate current report failed: %v", err)
	}
	if len(report.Blockers) != 0 || report.Status != StatusPromotionCandidate || report.PromotionEligible {
		t.Fatalf("current marker-free non-promotable report = %#v", report)
	}
	if len(report.TrustedSurface2Producers) != 1 || report.TrustedSurface2Producers[0] != TrustedGoldenProducer {
		t.Fatalf("trusted producers = %v, want canonical golden verifier", report.TrustedSurface2Producers)
	}
}

func TestValidateRejectsMalformedPromotableReportWithBlockers(t *testing.T) {
	report := historicalReport()
	report.PromotionEligible = true
	if err := Validate(report); err == nil {
		t.Fatal("Validate accepted promotion_eligible=true while blockers remain")
	}
}

func TestValidateRejectsMalformedIdentity(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Report)
	}{
		{
			name: "schema",
			mutate: func(report *Report) {
				report.Schema = "tetra.surface.truth-reset.v1"
			},
		},
		{
			name: "git head",
			mutate: func(report *Report) {
				report.GitHead = "CURRENT_HEAD"
			},
		},
		{
			name: "scan sha256",
			mutate: func(report *Report) {
				report.ScanSHA256 = "sha256:1234"
			},
		},
		{
			name: "status",
			mutate: func(report *Report) {
				report.Status = StatusPromotionCandidate
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report := historicalReport()
			test.mutate(&report)
			if err := Validate(report); err == nil {
				t.Fatalf("Validate accepted malformed %s", test.name)
			}
		})
	}
}

func TestValidateRejectsDirtyPromotionClaim(t *testing.T) {
	report := promotableReport(CandidateSchemaV1, "tools/cmd/self-authorized-surface2")
	report.WorktreeDirty = true
	err := Validate(report)
	if err == nil || !strings.Contains(err.Error(), "dirty worktree") {
		t.Fatalf("Validate dirty promotion error = %v", err)
	}
}

func TestValidateRejectsUnsortedDuplicateAndUnknownBlockers(t *testing.T) {
	tests := []struct {
		name     string
		blockers []Blocker
	}{
		{
			name: "unsorted",
			blockers: []Blocker{
				{Class: BlockerSourceNameCommandStream, Path: "z.go", Marker: "z"},
				{Class: BlockerGoSceneEnrichment, Path: "a.go", Marker: "a"},
			},
		},
		{
			name: "duplicate",
			blockers: []Blocker{
				{Class: BlockerGoSceneEnrichment, Path: "a.go", Marker: "a"},
				{Class: BlockerGoSceneEnrichment, Path: "a.go", Marker: "a"},
			},
		},
		{
			name: "unknown",
			blockers: []Blocker{
				{Class: "unknown-class", Path: "a.go", Marker: "a"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report := historicalReport()
			report.Blockers = test.blockers
			if err := Validate(report); err == nil {
				t.Fatalf("Validate accepted %s blockers: %#v", test.name, test.blockers)
			}
		})
	}
}

func TestValidateRejectsHistoricalStatusWithoutBlockers(t *testing.T) {
	report := historicalReport()
	report.Blockers = nil
	if err := Validate(report); err == nil {
		t.Fatal("Validate accepted historical_nonclaim without blockers")
	}
}

func TestValidateRejectsNilRequiredArrays(t *testing.T) {
	t.Run("blockers", func(t *testing.T) {
		report := historicalReport()
		report.Blockers = nil
		report.Status = StatusPromotionCandidate
		err := Validate(report)
		if err == nil || !strings.Contains(err.Error(), "blockers must be an explicit array") {
			t.Fatalf("Validate nil blockers error = %v", err)
		}
	})
	t.Run("trusted producers", func(t *testing.T) {
		report := historicalReport()
		report.TrustedSurface2Producers = nil
		err := Validate(report)
		if err == nil ||
			!strings.Contains(err.Error(), "trusted_surface2_producers must be an explicit array") {
			t.Fatalf("Validate nil trusted producers error = %v", err)
		}
	})
}

func TestValidateRejectsBlockerOutsideValidatorOwnedRules(t *testing.T) {
	report := historicalReport()
	report.Blockers[0].Marker = "invented marker not owned by validator rules"
	err := Validate(report)
	if err == nil || !strings.Contains(err.Error(), "validator-owned scan rules") {
		t.Fatalf("Validate unowned blocker error = %v", err)
	}
}

func TestRequirePromotableRejectsLegacySurfaceV1Candidate(t *testing.T) {
	report := promotableReport(
		"tetra.surface.visual-regression.v1",
		"tools/internal/repocmd/surface-visual-diff",
	)
	err := RequirePromotable("", report)
	if err == nil || !strings.Contains(err.Error(), "legacy Surface v1") {
		t.Fatalf("RequirePromotable error = %v, want legacy Surface v1 rejection", err)
	}
}

func TestRequirePromotableRejectsUntrustedSurface2Producer(t *testing.T) {
	report := promotableReport(CandidateSchemaV1, "tools/cmd/untrusted-surface2")
	report.TrustedSurface2Producers = []string{"tools/cmd/trusted-surface2"}
	err := RequirePromotable("", report)
	if err == nil || !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("RequirePromotable error = %v, want untrusted producer rejection", err)
	}
}

func TestRequirePromotableRejectsMissingTrustedProducerSelection(t *testing.T) {
	report := promotableReport(CandidateSchemaV1, "tools/cmd/surface2-candidate")
	report.TrustedSurface2Producers = []string{}
	err := RequirePromotable("", report)
	if err == nil || !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("RequirePromotable error = %v, want missing trust rejection", err)
	}
}

func TestRequirePromotableRejectsReportSelfAuthorization(t *testing.T) {
	report := promotableReport(CandidateSchemaV1, "tools/cmd/self-authorized-surface2")
	if err := Validate(report); err == nil || !strings.Contains(err.Error(), "validator-owned") {
		t.Fatalf("Validate error = %v, want report-owned trust rejection", err)
	}
	err := RequirePromotable("", report)
	if err == nil || !strings.Contains(err.Error(), "validator-owned") {
		t.Fatalf("RequirePromotable error = %v, want self-authorization rejection", err)
	}
}

func TestRequirePromotableRejectsRescanMismatchesAndDirtyWorktree(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(string, *Report)
		want   string
	}{
		{
			name: "head",
			mutate: func(_ string, report *Report) {
				report.GitHead = fixtureHead
			},
			want: "git_head mismatch",
		},
		{
			name: "content",
			mutate: func(_ string, report *Report) {
				report.ScanSHA256 = fixtureScanSHA256
			},
			want: "scan_sha256 mismatch",
		},
		{
			name: "blockers",
			mutate: func(_ string, report *Report) {
				report.Blockers = report.Blockers[1:]
			},
			want: "blockers mismatch",
		},
		{
			name: "dirty mismatch",
			mutate: func(root string, _ *Report) {
				path := filepath.Join(root, "untracked-after-scan.txt")
				if err := os.WriteFile(path, []byte("dirty"), 0o644); err != nil {
					t.Fatalf("write dirty sentinel: %v", err)
				}
			},
			want: "worktree_dirty mismatch",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := newFixtureRepository(t)
			report, err := ScanRepository(root)
			if err != nil {
				t.Fatalf("ScanRepository failed: %v", err)
			}
			test.mutate(root, &report)
			err = RequirePromotable(root, report)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("RequirePromotable error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestRequirePromotableRejectsDirtyWorktreeAfterMatchingRescan(t *testing.T) {
	root := newFixtureRepository(t)
	path := filepath.Join(root, "dirty-before-scan.txt")
	if err := os.WriteFile(path, []byte("dirty"), 0o644); err != nil {
		t.Fatalf("write dirty sentinel: %v", err)
	}
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("ScanRepository failed: %v", err)
	}
	err = RequirePromotable(root, report)
	if err == nil || !strings.Contains(err.Error(), "dirty worktree") {
		t.Fatalf("RequirePromotable error = %v, want dirty-worktree rejection", err)
	}
}

func TestRequirePromotableRejectsPolicyEntryWithoutVerifier(t *testing.T) {
	const producer = "tools/cmd/future-surface2-producer"
	original := trustedSurface2ProducerPolicy
	trustedSurface2ProducerPolicy = []trustedProducerPolicy{{name: producer}}
	t.Cleanup(func() {
		trustedSurface2ProducerPolicy = original
	})
	root := newCleanCandidateRepository(t)
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("ScanRepository failed: %v", err)
	}
	report.PromotionEligible = true
	report.CandidateSchema = CandidateSchemaV1
	report.CandidateProducer = producer
	report.CandidateBundle = "reports/surface2/approved"
	err = RequirePromotable(root, report)
	if err == nil || !strings.Contains(err.Error(), "verifier callback") {
		t.Fatalf("RequirePromotable error = %v, want missing verifier rejection", err)
	}
}

func TestSelectApprovedBundleVerifiesBeforeClaimingEligibility(t *testing.T) {
	root := newCleanCandidateRepository(t)
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatal(err)
	}
	err = SelectApprovedBundle(root, &report, "reports/surface2/missing-approved-bundle")
	if err == nil {
		t.Fatal("missing approved bundle was selected")
	}
	if report.PromotionEligible {
		t.Fatal("unverified approved bundle made report promotion eligible")
	}
}

func TestRequirePromotableInvokesValidatorOwnedVerifier(t *testing.T) {
	const producer = "tools/cmd/future-surface2-producer"
	called := false
	original := trustedSurface2ProducerPolicy
	trustedSurface2ProducerPolicy = []trustedProducerPolicy{{
		name: producer,
		verify: func(_ string, _ Report) error {
			called = true
			return errors.New("producer proof rejected")
		},
	}}
	t.Cleanup(func() {
		trustedSurface2ProducerPolicy = original
	})
	root := newCleanCandidateRepository(t)
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatalf("ScanRepository failed: %v", err)
	}
	report.PromotionEligible = true
	report.CandidateSchema = CandidateSchemaV1
	report.CandidateProducer = producer
	report.CandidateBundle = "reports/surface2/approved"
	err = RequirePromotable(root, report)
	if err == nil || !strings.Contains(err.Error(), "producer proof rejected") {
		t.Fatalf("RequirePromotable error = %v, want verifier rejection", err)
	}
	if !called {
		t.Fatal("validator-owned producer verifier was not called")
	}
}

func TestSelectApprovedBundleIsExplicitAndFailClosed(t *testing.T) {
	report := Report{
		Schema: SchemaV1, GitHead: fixtureHead, WorktreeDirty: true,
		ScanSHA256: fixtureScanSHA256, Status: StatusPromotionCandidate,
		Assessment: AssessmentStaticInventory, Blockers: []Blocker{},
		TrustedSurface2Producers: trustedSurface2ProducerPolicyCopy(),
	}
	if err := SelectApprovedBundle(".", &report, "reports/surface2/approved"); err != nil {
		t.Fatalf("SelectApprovedBundle: %v", err)
	}
	if report.CandidateSchema != CandidateSchemaV1 || report.CandidateProducer != TrustedGoldenProducer ||
		report.CandidateBundle != "reports/surface2/approved" || report.PromotionEligible {
		t.Fatalf("selected dirty candidate = %#v", report)
	}
	if err := Validate(report); err != nil {
		t.Fatalf("Validate selected dirty candidate: %v", err)
	}
	if err := SelectApprovedBundle(".", &report, "../outside"); err == nil {
		t.Fatal("SelectApprovedBundle accepted repository traversal")
	}
}

func TestTrustedGoldenProducerRejectsMissingApprovedBundle(t *testing.T) {
	root := newCleanCandidateRepository(t)
	report, err := ScanRepository(root)
	if err != nil {
		t.Fatal(err)
	}
	err = SelectApprovedBundle(root, &report, "reports/surface2/missing-approved")
	if err == nil || !strings.Contains(err.Error(), "missing-approved") {
		t.Fatalf("SelectApprovedBundle error = %v, want missing approved bundle rejection", err)
	}
	if report.PromotionEligible {
		t.Fatal("missing approved bundle made report promotion eligible")
	}
}

func historicalReport() Report {
	return Report{
		Schema:            SchemaV1,
		GitHead:           fixtureHead,
		WorktreeDirty:     false,
		ScanSHA256:        fixtureScanSHA256,
		Status:            StatusHistoricalNonclaim,
		PromotionEligible: false,
		Assessment:        AssessmentStaticInventory,
		Blockers: []Blocker{{
			Class:  BlockerGoSceneEnrichment,
			Path:   "tools/cmd/surface-runtime-smoke/surface_smoke_render.go",
			Marker: "func blockSceneSnapshotNodesForScenario(",
		}},
		TrustedSurface2Producers: []string{},
	}
}

func promotableReport(schema string, producer string) Report {
	return Report{
		Schema:                   SchemaV1,
		GitHead:                  fixtureHead,
		WorktreeDirty:            false,
		ScanSHA256:               fixtureScanSHA256,
		Status:                   StatusPromotionCandidate,
		PromotionEligible:        true,
		Assessment:               AssessmentStaticInventory,
		Blockers:                 []Blocker{},
		TrustedSurface2Producers: []string{producer},
		CandidateSchema:          schema,
		CandidateProducer:        producer,
		CandidateBundle:          "reports/surface2/approved",
	}
}

func blockerClasses(blockers []Blocker) []string {
	seen := make(map[string]bool)
	var classes []string
	for _, blocker := range blockers {
		if !seen[blocker.Class] {
			seen[blocker.Class] = true
			classes = append(classes, blocker.Class)
		}
	}
	return classes
}

func newFixtureRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := []struct {
		path    string
		content string
	}{
		{
			path: "tools/internal/surfacerender/stream.go",
			content: `strings.HasSuffix(` +
				`source, "surface_morph_rendered_studio_shell.tetra")`,
		},
		{
			path: "tools/cmd/surface-runtime-smoke/surface_smoke_render.go",
			content: "func blockSceneSnapshotNodesForScenario(" +
				"scenario headlessScenario)",
		},
		{
			path: "packages/tetra-surface/lib/core/morph/morph.tetra",
			content: "func render_studio_shell_frame(" +
				"active: Bool, frame: inout surface.Frame) -> Int",
		},
		{
			path:    "scripts/release/surface/surface-template-smoke.sh",
			content: "write_drift_golden() {",
		},
		{
			path:    "scripts/release/surface/morph-rendered-beauty-gate.sh",
			content: "# required scan fixture",
		},
		{
			path:    "scripts/release/surface/surface-dev-workflow-smoke.sh",
			content: "# required scan fixture",
		},
		{
			path:    "scripts/release/surface/surface-inspector-smoke.sh",
			content: "# required scan fixture",
		},
		{
			path:    "scripts/release/surface/surface-reference-apps-smoke.sh",
			content: "write_rgba_artifact() {",
		},
		{
			path: "tools/internal/repocmd/surface-perf-smoke/main.go",
			content: `{Name: "startup_time", Unit: "ms", ` +
				`Budget: 250, Observed: 120, Pass: true}`,
		},
		{
			path:    "tools/validators/surfaceinspector/report.go",
			content: "func SnapshotFromReportRaw(raw []byte)",
		},
	}
	for _, file := range files {
		fullPath := filepath.Join(root, filepath.FromSlash(file.path))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("MkdirAll fixture path: %v", err)
		}
		if err := os.WriteFile(fullPath, []byte(file.content), 0o644); err != nil {
			t.Fatalf("WriteFile fixture: %v", err)
		}
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(
		t,
		root,
		"-c",
		"user.name=Surface 2 Test",
		"-c",
		"user.email=surface2@example.invalid",
		"commit",
		"-qm",
		"fixture",
	)
	return root
}

func newCleanCandidateRepository(t *testing.T) string {
	t.Helper()
	root := newFixtureRepository(t)
	seen := make(map[string]bool)
	for _, rule := range repositoryScanRules {
		if seen[rule.path] {
			continue
		}
		seen[rule.path] = true
		fullPath := filepath.Join(root, filepath.FromSlash(rule.path))
		if err := os.WriteFile(fullPath, []byte("reviewed marker-free fixture\n"), 0o644); err != nil {
			t.Fatalf("clear scan marker from %s: %v", rule.path, err)
		}
	}
	git(t, root, "add", ".")
	git(
		t,
		root,
		"-c",
		"user.name=Surface 2 Test",
		"-c",
		"user.email=surface2@example.invalid",
		"commit",
		"-qm",
		"remove blockers",
	)
	return root
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	_ = gitOutput(t, root, args...)
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, output)
	}
	return string(output)
}

func currentRepositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve current repository root: %v", err)
	}
	return root
}
