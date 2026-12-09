// Package surface2truth inventories legacy Surface blockers and prevents those
// artifacts from being promoted as Surface 2 proof.
package surface2truth

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/internal/surface2golden"
)

const (
	SchemaV1                                = "tetra.surface2.truth-reset.v1"
	CandidateSchemaV1                       = "tetra.surface2.golden-approval.v1"
	TrustedGoldenProducer                   = "internal/surface2golden"
	StatusHistoricalNonclaim                = "historical_nonclaim"
	StatusPromotionCandidate                = "promotion_candidate"
	AssessmentStaticInventory               = "static_inventory_not_provenance"
	ScanDigestSchemaV1                      = "tetra.surface2.truth-reset.scan-input.v1"
	BlockerSourceNameCommandStream          = "source-name-command-stream"
	BlockerGoSceneEnrichment                = "go-scene-enrichment"
	BlockerManualMorphFrameRenderer         = "manual-morph-frame-renderer"
	BlockerCurrentDerivedGolden             = "current-derived-golden"
	BlockerProceduralReferenceRGBA          = "procedural-reference-rgba"
	BlockerHardcodedPerformanceObservations = "hardcoded-performance-observations"
	BlockerReconstructedInspector           = "reconstructed-inspector"
)

var gitHeadPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var scanSHA256Pattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// trustedSurface2ProducerPolicy is validator-owned. Adding an entry is a code
// review decision; a report cannot grant trust to its own producer.
type trustedProducerPolicy struct {
	name   string
	verify func(root string, report Report) error
}

var trustedSurface2ProducerPolicy = []trustedProducerPolicy{{
	name: TrustedGoldenProducer,
	verify: func(root string, report Report) error {
		if !validRepositoryPath(report.CandidateBundle) {
			return errors.New("candidate_bundle must be a repository-relative approved bundle")
		}
		return surface2golden.VerifyApprovedBundle(
			filepath.Join(root, filepath.FromSlash(report.CandidateBundle)),
			report.GitHead,
		)
	},
}}

var knownBlockerClasses = map[string]bool{
	BlockerCurrentDerivedGolden:             true,
	BlockerGoSceneEnrichment:                true,
	BlockerHardcodedPerformanceObservations: true,
	BlockerManualMorphFrameRenderer:         true,
	BlockerProceduralReferenceRGBA:          true,
	BlockerReconstructedInspector:           true,
	BlockerSourceNameCommandStream:          true,
}

type Blocker struct {
	Class  string `json:"class"`
	Path   string `json:"path"`
	Marker string `json:"marker"`
}

type Report struct {
	Schema                   string    `json:"schema"`
	GitHead                  string    `json:"git_head"`
	WorktreeDirty            bool      `json:"worktree_dirty"`
	ScanSHA256               string    `json:"scan_sha256"`
	Status                   string    `json:"status"`
	PromotionEligible        bool      `json:"promotion_eligible"`
	Assessment               string    `json:"assessment"`
	Blockers                 []Blocker `json:"blockers"`
	TrustedSurface2Producers []string  `json:"trusted_surface2_producers"`
	CandidateSchema          string    `json:"candidate_schema,omitempty"`
	CandidateProducer        string    `json:"candidate_producer,omitempty"`
	CandidateBundle          string    `json:"candidate_bundle,omitempty"`
}

// SelectApprovedBundle attaches an explicit validator-verifiable candidate.
// It never makes a dirty or statically blocked report promotion eligible.
func SelectApprovedBundle(root string, report *Report, bundle string) error {
	if report == nil {
		return errors.New("truth report is required")
	}
	bundle = filepath.ToSlash(filepath.Clean(strings.TrimSpace(bundle)))
	if !validRepositoryPath(bundle) {
		return errors.New("approved bundle must be repository-relative")
	}
	report.CandidateSchema = CandidateSchemaV1
	report.CandidateProducer = TrustedGoldenProducer
	report.CandidateBundle = bundle
	report.PromotionEligible = false
	if report.WorktreeDirty || len(report.Blockers) != 0 {
		return nil
	}
	policy, ok := trustedProducerPolicyFor(report.CandidateProducer)
	if !ok || policy.verify == nil {
		return errors.New("approved golden producer has no validator-owned verifier")
	}
	if err := policy.verify(root, *report); err != nil {
		return fmt.Errorf("verify approved golden bundle: %w", err)
	}
	report.PromotionEligible = true
	return nil
}

type scanRule struct {
	class  string
	path   string
	marker string
	// Optional is reserved for deleted legacy producers. Their old path remains
	// under a negative rule so reintroducing the exact substitute is detected,
	// while physical deletion is the desired clean state.
	optional bool
}

var repositoryScanRules = []scanRule{
	{
		class:  BlockerSourceNameCommandStream,
		path:   "tools/internal/surfacerender/stream.go",
		marker: `strings.HasSuffix(source, "surface_morph_rendered_studio_shell.tetra")`,
	},
	{
		class:  BlockerSourceNameCommandStream,
		path:   "tools/internal/surfacerender/stream.go",
		marker: `strings.HasSuffix(source, "surface_morph_guest_dashboard.tetra")`,
	},
	{
		class:    BlockerGoSceneEnrichment,
		path:     "tools/cmd/surface-runtime-smoke/surface_smoke_render.go",
		marker:   "func blockSceneSnapshotNodesForScenario(",
		optional: true,
	},
	{
		class:    BlockerGoSceneEnrichment,
		path:     "tools/cmd/surface-runtime-smoke/surface_smoke_render.go",
		marker:   `QualityLevel:         "rich-renderable-block-scene-v1"`,
		optional: true,
	},
	{
		class:  BlockerManualMorphFrameRenderer,
		path:   "packages/tetra-surface/lib/core/morph/morph.tetra",
		marker: "func render_studio_shell_frame(",
	},
	{
		class:  BlockerManualMorphFrameRenderer,
		path:   "packages/tetra-surface/lib/core/morph/morph.tetra",
		marker: "func render_guest_dashboard_frame(",
	},
	{
		class:  BlockerCurrentDerivedGolden,
		path:   "scripts/release/surface/morph-rendered-beauty-gate.sh",
		marker: "write_drift_golden() {",
	},
	{
		class:  BlockerCurrentDerivedGolden,
		path:   "scripts/release/surface/surface-dev-workflow-smoke.sh",
		marker: "write_drift_golden() {",
	},
	{
		class:  BlockerCurrentDerivedGolden,
		path:   "scripts/release/surface/surface-inspector-smoke.sh",
		marker: "write_drift_golden() {",
	},
	{
		class:  BlockerCurrentDerivedGolden,
		path:   "scripts/release/surface/surface-reference-apps-smoke.sh",
		marker: "write_drift_golden() {",
	},
	{
		class:  BlockerCurrentDerivedGolden,
		path:   "scripts/release/surface/surface-template-smoke.sh",
		marker: "write_drift_golden() {",
	},
	{
		class:  BlockerProceduralReferenceRGBA,
		path:   "scripts/release/surface/surface-reference-apps-smoke.sh",
		marker: "write_rgba_artifact() {",
	},
	{
		class:  BlockerProceduralReferenceRGBA,
		path:   "scripts/release/surface/surface-reference-apps-smoke.sh",
		marker: `write_rgba_artifact "$frame_path" 420 280 1680 "$frame_payload"`,
	},
	{
		class:  BlockerHardcodedPerformanceObservations,
		path:   "tools/internal/repocmd/surface-perf-smoke/main.go",
		marker: `{Name: "startup_time", Unit: "ms", Budget: 250, Observed: 120, Pass: true}`,
	},
	{
		class:  BlockerHardcodedPerformanceObservations,
		path:   "tools/internal/repocmd/surface-perf-smoke/main.go",
		marker: `MeasurementTool: "surface-perf-smoke deterministic harness"`,
	},
	{
		class:  BlockerReconstructedInspector,
		path:   "tools/validators/surfaceinspector/report.go",
		marker: "func SnapshotFromReportRaw(",
	},
}

func ScanRepository(root string) (Report, error) {
	root, err := repositoryRoot(root)
	if err != nil {
		return Report{}, err
	}
	head, err := resolveGitHead(root)
	if err != nil {
		return Report{}, err
	}
	dirty, err := resolveWorktreeDirty(root)
	if err != nil {
		return Report{}, err
	}

	blockers := make([]Blocker, 0, len(repositoryScanRules))
	contents := make(map[string][]byte)
	present := make(map[string]bool)
	scanHasher := sha256.New()
	hashScanField(scanHasher, "digest-schema", []byte(ScanDigestSchemaV1))
	for _, rule := range repositoryScanRules {
		raw, ok := contents[rule.path]
		if !ok {
			raw, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(rule.path)))
			if errors.Is(err, os.ErrNotExist) && rule.optional {
				raw, err = nil, nil
				present[rule.path] = false
			} else if errors.Is(err, os.ErrNotExist) {
				return Report{}, fmt.Errorf("required scan file %s is missing", rule.path)
			}
			if err != nil {
				return Report{}, fmt.Errorf("scan %s: %w", rule.path, err)
			}
			contents[rule.path] = raw
			if raw != nil {
				present[rule.path] = true
			}
		}
		hashScanField(scanHasher, "rule-class", []byte(rule.class))
		hashScanField(scanHasher, "rule-path", []byte(rule.path))
		hashScanField(scanHasher, "rule-marker", []byte(rule.marker))
		hashScanField(scanHasher, "rule-present", []byte(fmt.Sprintf("%t", present[rule.path])))
		hashScanField(scanHasher, "rule-content", raw)
		if len(raw) > 0 && strings.Contains(string(raw), rule.marker) {
			blockers = append(blockers, Blocker{
				Class:  rule.class,
				Path:   rule.path,
				Marker: rule.marker,
			})
		}
	}
	sortBlockers(blockers)

	status := StatusPromotionCandidate
	if len(blockers) > 0 {
		status = StatusHistoricalNonclaim
	}
	report := Report{
		Schema:                   SchemaV1,
		GitHead:                  head,
		WorktreeDirty:            dirty,
		ScanSHA256:               "sha256:" + hex.EncodeToString(scanHasher.Sum(nil)),
		Status:                   status,
		PromotionEligible:        false,
		Assessment:               AssessmentStaticInventory,
		Blockers:                 blockers,
		TrustedSurface2Producers: trustedSurface2ProducerPolicyCopy(),
	}
	return report, nil
}

func Validate(report Report) error {
	var issues []string
	if report.Schema != SchemaV1 {
		issues = append(issues, fmt.Sprintf("schema is %q, want %q", report.Schema, SchemaV1))
	}
	if !gitHeadPattern.MatchString(report.GitHead) {
		issues = append(issues, "git_head must be an exact 40-character lowercase hex commit")
	}
	if !scanSHA256Pattern.MatchString(report.ScanSHA256) {
		issues = append(issues, "scan_sha256 must be sha256 followed by 64 lowercase hex characters")
	}
	if report.Assessment != AssessmentStaticInventory {
		issues = append(
			issues,
			fmt.Sprintf(
				"assessment is %q, want %q",
				report.Assessment,
				AssessmentStaticInventory,
			),
		)
	}
	if report.Blockers == nil {
		issues = append(issues, "blockers must be an explicit array")
	}
	if report.TrustedSurface2Producers == nil {
		issues = append(
			issues,
			"trusted_surface2_producers must be an explicit array",
		)
	}
	issues = append(issues, validateBlockers(report.Blockers)...)
	issues = append(
		issues,
		validateTrustedProducers(report.TrustedSurface2Producers)...,
	)
	if !sameStrings(
		report.TrustedSurface2Producers,
		trustedSurface2ProducerPolicyCopy(),
	) {
		issues = append(
			issues,
			"trusted_surface2_producers differs from validator-owned policy",
		)
	}
	issues = append(issues, validateCandidate(report)...)

	if len(report.Blockers) > 0 {
		if report.Status != StatusHistoricalNonclaim {
			issues = append(
				issues,
				fmt.Sprintf(
					"status is %q while blockers remain, want %q",
					report.Status,
					StatusHistoricalNonclaim,
				),
			)
		}
		if report.PromotionEligible {
			issues = append(issues, "promotion_eligible must be false while blockers remain")
		}
	} else if report.Status != StatusPromotionCandidate {
		issues = append(
			issues,
			fmt.Sprintf(
				"status is %q without blockers, want %q",
				report.Status,
				StatusPromotionCandidate,
			),
		)
	}

	if report.PromotionEligible {
		if report.WorktreeDirty {
			issues = append(issues, "promotion_eligible cannot be true for a dirty worktree")
		}
		if report.CandidateSchema != CandidateSchemaV1 {
			issues = append(issues, "promotion requires the explicit Surface 2 candidate schema")
		}
		if !contains(report.TrustedSurface2Producers, report.CandidateProducer) {
			issues = append(issues, "candidate producer is not trusted for Surface 2 promotion")
		}
	}
	if len(issues) == 0 {
		return nil
	}
	sort.Strings(issues)
	return errors.New(strings.Join(issues, "; "))
}

func RequirePromotable(root string, report Report) error {
	if isLegacySurfaceV1Schema(report.CandidateSchema) {
		return fmt.Errorf(
			"legacy Surface v1 candidate schema %q is categorically ineligible for Surface 2 proof",
			report.CandidateSchema,
		)
	}
	if err := Validate(report); err != nil {
		return err
	}
	current, err := ScanRepository(root)
	if err != nil {
		return err
	}
	if report.GitHead != current.GitHead {
		return fmt.Errorf(
			"git_head mismatch: report %q, repository %q",
			report.GitHead,
			current.GitHead,
		)
	}
	if report.ScanSHA256 != current.ScanSHA256 {
		return fmt.Errorf(
			"scan_sha256 mismatch: report %q, repository %q",
			report.ScanSHA256,
			current.ScanSHA256,
		)
	}
	if !sameBlockers(report.Blockers, current.Blockers) {
		return errors.New("blockers mismatch between report and repository rescan")
	}
	if report.WorktreeDirty != current.WorktreeDirty {
		return fmt.Errorf(
			"worktree_dirty mismatch: report %t, repository %t",
			report.WorktreeDirty,
			current.WorktreeDirty,
		)
	}
	if current.WorktreeDirty {
		return errors.New("Surface 2 promotion rejects a dirty worktree")
	}
	if len(report.Blockers) > 0 {
		return fmt.Errorf("Surface 2 promotion blocked by %d blocker entries", len(report.Blockers))
	}
	if !report.PromotionEligible {
		return errors.New("promotion_eligible is false")
	}
	if report.CandidateSchema != CandidateSchemaV1 {
		return fmt.Errorf("candidate_schema is %q, want %q", report.CandidateSchema, CandidateSchemaV1)
	}
	if strings.TrimSpace(report.CandidateProducer) == "" {
		return errors.New("an explicit Surface 2 candidate producer must be selected")
	}
	if len(report.TrustedSurface2Producers) == 0 {
		return errors.New("trusted_surface2_producers must explicitly allow a producer")
	}
	if !contains(report.TrustedSurface2Producers, report.CandidateProducer) {
		return fmt.Errorf(
			"candidate producer %q is not trusted for Surface 2 promotion",
			report.CandidateProducer,
		)
	}
	policy, ok := trustedProducerPolicyFor(report.CandidateProducer)
	if !ok {
		return fmt.Errorf(
			"candidate producer %q has no validator-owned policy entry",
			report.CandidateProducer,
		)
	}
	if policy.verify == nil {
		return fmt.Errorf(
			"candidate producer %q policy has no verifier callback",
			report.CandidateProducer,
		)
	}
	if err := policy.verify(root, report); err != nil {
		return fmt.Errorf("verify candidate producer %q: %w", report.CandidateProducer, err)
	}
	return nil
}

func validateBlockers(blockers []Blocker) []string {
	var issues []string
	for index, blocker := range blockers {
		if !knownBlockerClasses[blocker.Class] {
			issues = append(issues, fmt.Sprintf("unknown blocker class %q", blocker.Class))
		}
		if !validRepositoryPath(blocker.Path) {
			issues = append(issues, fmt.Sprintf("blocker path %q is not repository-relative", blocker.Path))
		}
		if strings.TrimSpace(blocker.Marker) == "" {
			issues = append(issues, fmt.Sprintf("blocker %d marker is required", index))
		}
		if !validatorOwnsBlocker(blocker) {
			issues = append(
				issues,
				fmt.Sprintf(
					"blocker %d is not present in validator-owned scan rules",
					index,
				),
			)
		}
		if index > 0 {
			previous := blockers[index-1]
			if blocker == previous {
				issues = append(issues, fmt.Sprintf("duplicate blocker at index %d", index))
			} else if blockerLess(blocker, previous) {
				issues = append(issues, "blockers must be deterministically sorted")
			}
		}
	}
	return issues
}

func validateTrustedProducers(producers []string) []string {
	var issues []string
	for index, producer := range producers {
		if strings.TrimSpace(producer) == "" || producer != strings.TrimSpace(producer) {
			issues = append(issues, fmt.Sprintf("trusted producer at index %d is invalid", index))
		}
		if index > 0 {
			if producer == producers[index-1] {
				issues = append(issues, fmt.Sprintf("duplicate trusted producer %q", producer))
			} else if producer < producers[index-1] {
				issues = append(issues, "trusted_surface2_producers must be sorted")
			}
		}
	}
	return issues
}

func validateCandidate(report Report) []string {
	var issues []string
	hasSchema := strings.TrimSpace(report.CandidateSchema) != ""
	hasProducer := strings.TrimSpace(report.CandidateProducer) != ""
	hasBundle := strings.TrimSpace(report.CandidateBundle) != ""
	if hasSchema != hasProducer || hasSchema != hasBundle {
		issues = append(issues, "candidate_schema, candidate_producer, and candidate_bundle must be selected together")
	}
	if isLegacySurfaceV1Schema(report.CandidateSchema) {
		issues = append(issues, "legacy Surface v1 schemas are ineligible for Surface 2 proof")
	} else if hasSchema && report.CandidateSchema != CandidateSchemaV1 {
		issues = append(
			issues,
			fmt.Sprintf("candidate_schema is %q, want %q", report.CandidateSchema, CandidateSchemaV1),
		)
	}
	if hasBundle && !validRepositoryPath(report.CandidateBundle) {
		issues = append(issues, "candidate_bundle must be repository-relative")
	}
	return issues
}

func repositoryRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("repository root is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("stat repository root: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("repository root %s is not a directory", root)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("canonicalize repository root: %w", err)
	}
	command := exec.Command("git", "-C", root, "rev-parse", "--show-toplevel")
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("resolve canonical repository root for %s: %w", root, err)
	}
	gitRoot := strings.TrimSpace(string(output))
	gitRoot, err = filepath.EvalSymlinks(gitRoot)
	if err != nil {
		return "", fmt.Errorf("canonicalize git repository root: %w", err)
	}
	if root != gitRoot {
		return "", fmt.Errorf(
			"repository root %s is not the canonical repository root %s",
			root,
			gitRoot,
		)
	}
	return root, nil
}

func resolveGitHead(root string) (string, error) {
	command := exec.Command("git", "-C", root, "rev-parse", "--verify", "HEAD")
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("resolve git HEAD for %s: %w", root, err)
	}
	head := strings.TrimSpace(string(output))
	if !gitHeadPattern.MatchString(head) {
		return "", fmt.Errorf("git HEAD is %q, want exact 40-character lowercase hex", head)
	}
	return head, nil
}

func resolveWorktreeDirty(root string) (bool, error) {
	command := exec.Command(
		"git",
		"-C",
		root,
		"status",
		"--porcelain=v1",
		"--untracked-files=all",
	)
	output, err := command.Output()
	if err != nil {
		return false, fmt.Errorf("resolve git worktree state for %s: %w", root, err)
	}
	return len(output) > 0, nil
}

func validRepositoryPath(value string) bool {
	if value == "" || strings.Contains(value, "\\") || strings.ContainsRune(value, '\x00') {
		return false
	}
	if strings.HasPrefix(value, "/") || path.Clean(value) != value {
		return false
	}
	return value != "." && value != ".." && !strings.HasPrefix(value, "../")
}

func sortBlockers(blockers []Blocker) {
	sort.Slice(blockers, func(left int, right int) bool {
		return blockerLess(blockers[left], blockers[right])
	})
}

func blockerLess(left Blocker, right Blocker) bool {
	if left.Class != right.Class {
		return left.Class < right.Class
	}
	if left.Path != right.Path {
		return left.Path < right.Path
	}
	return left.Marker < right.Marker
}

func validatorOwnsBlocker(blocker Blocker) bool {
	for _, rule := range repositoryScanRules {
		if blocker.Class == rule.class &&
			blocker.Path == rule.path &&
			blocker.Marker == rule.marker {
			return true
		}
	}
	return false
}

func isLegacySurfaceV1Schema(schema string) bool {
	return strings.HasPrefix(schema, "tetra.surface.") && strings.HasSuffix(schema, ".v1")
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func hashScanField(hasher hash.Hash, label string, value []byte) {
	_, _ = hasher.Write([]byte(label))
	_, _ = hasher.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = hasher.Write(size[:])
	_, _ = hasher.Write(value)
}

func trustedSurface2ProducerPolicyCopy() []string {
	policy := make([]string, len(trustedSurface2ProducerPolicy))
	for index, entry := range trustedSurface2ProducerPolicy {
		policy[index] = entry.name
	}
	return policy
}

func trustedProducerPolicyFor(name string) (trustedProducerPolicy, bool) {
	for _, policy := range trustedSurface2ProducerPolicy {
		if policy.name == name {
			return policy, true
		}
	}
	return trustedProducerPolicy{}, false
}

func sameStrings(left []string, right []string) bool {
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func sameBlockers(left []Blocker, right []Blocker) bool {
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
