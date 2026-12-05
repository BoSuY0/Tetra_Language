package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler"
	"tetra_language/internal/strictjson"
)

// Phase 0 removed the old orchestrators from the active tree. This archive
// contains the complete compiler tree, ledger and bound inputs from its parent
// dd3700fdb23eb05ddb17d86ec2bb8fb45122d879. It is test data only.
const historicalArchive = "testdata/full-v1-pre-phase-zero.tar.gz"
const historicalArchiveSHA256 = "fa6f467a439bc6ada970ce693e83df88b2c5ee6aca7eb87797aee2a2d876e216"
const historicalManifestSHA256 = "2f5d3e85474208b4ad0ef72334488cd45fbbd28bc09e946ba596e246abf9382b"

var historicalCompilerDir string
var prepareHistoricalCompiler = sync.OnceValues(func() (string, error) {
	raw, err := os.ReadFile(historicalArchive)
	if err != nil {
		return "", err
	}
	if bytesSHA256(raw) != historicalArchiveSHA256 {
		return "", fmt.Errorf("historical compiler archive digest mismatch")
	}
	zip, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	defer zip.Close()
	historicalCompilerDir, err = os.MkdirTemp("", "tetra-historical-compiler-")
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(historicalCompilerDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	reader := tar.NewReader(zip)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return historicalCompilerDir, nil
		}
		if err != nil {
			return "", err
		}
		name := filepath.FromSlash(strings.TrimSuffix(header.Name, "/"))
		switch header.Typeflag {
		case tar.TypeXGlobalHeader:
			// git archive records the originating commit in this header.
		case tar.TypeDir:
			if err := root.MkdirAll(name, 0o700); err != nil {
				return "", err
			}
		case tar.TypeReg:
			file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return "", err
			}
			_, copyErr := io.Copy(file, reader)
			if closeErr := file.Close(); copyErr != nil || closeErr != nil {
				return "", fmt.Errorf("extract %s: copy %v, close %v", name, copyErr, closeErr)
			}
		default:
			return "", fmt.Errorf("unexpected entry in historical archive: %s", name)
		}
	}
})

func TestMain(m *testing.M) {
	code := m.Run()
	if historicalCompilerDir != "" {
		if err := os.RemoveAll(historicalCompilerDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
	}
	os.Exit(code)
}

func historicalCompilerRoot(t *testing.T) string {
	t.Helper()
	root, err := prepareHistoricalCompiler()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestBuildPreActorCharacterizationIsClosedAndComplete(t *testing.T) {
	snapshot := loadHistoricalCompilerSnapshot(t)
	report, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePreActorCharacterization(snapshot, report); err != nil {
		t.Fatalf("validate characterization: %v", err)
	}

	if report.Schema != characterizationSchemaV1 ||
		report.TaskID != characterizationTaskID ||
		report.Verdict != preActorVerdict || report.PromotionEligible {
		t.Fatalf("unexpected characterization identity: %#v", report)
	}
	if report.RowCount != 28 || report.MandatoryRowCount != 26 ||
		report.CharacterizedRowCount != 21 || report.PlannedRowCount != 7 {
		t.Fatalf(
			"unexpected row counts: total=%d mandatory=%d characterized=%d planned=%d",
			report.RowCount,
			report.MandatoryRowCount,
			report.CharacterizedRowCount,
			report.PlannedRowCount,
		)
	}
	if report.ForbiddenRuleObservations[forbiddenFinalPassRuleID] {
		t.Fatal("pre-Actor characterization observed the forbidden final claim")
	}

	requiredBindings := map[string]bool{
		"compiler-tree":                       false,
		"semantics-tree":                      false,
		"lowering-tree":                       false,
		"runtime-abi-tree":                    false,
		"tobj-tree":                           false,
		"linker-tree":                         false,
		"generated-release-descriptor-leaves": false,
		"object-contract-registry":            false,
		"generated-manifest":                  false,
		"full-v1-feature-ledger":              false,
	}
	for _, binding := range report.Bindings {
		if _, ok := requiredBindings[binding.ID]; ok {
			requiredBindings[binding.ID] = true
		}
		if len(binding.SHA256) != 64 || binding.BytesU64 == "" {
			t.Fatalf("invalid binding: %#v", binding)
		}
	}
	for id, found := range requiredBindings {
		if !found {
			t.Fatalf("missing invalidation binding %q", id)
		}
	}

	for _, row := range report.Rows {
		if row.LedgerImplementationState != "OPEN" ||
			row.EvidenceState != evidenceNotAccepted || len(row.Gaps) == 0 {
			t.Fatalf("row is not fail-closed: %#v", row)
		}
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"PASS"`)) {
		t.Fatal("pre-Actor characterization contains a forbidden final verdict token")
	}
}

func loadHistoricalCompilerSnapshot(t *testing.T) compilerSnapshot {
	t.Helper()
	snapshot, err := loadCompilerSnapshotUsing(historicalCompilerRoot(t), loadHistoricalManifest)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func loadHistoricalManifest(root string) (compiler.Manifest, error) {
	// The Phase 0 archive binds the manifest to the compiler that generated it.
	// The live compiler can expose other builtins.
	var manifest compiler.Manifest
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(generatedManifestLocator)))
	if err != nil {
		return manifest, err
	}
	if bytesSHA256(raw) != historicalManifestSHA256 {
		return manifest, fmt.Errorf("historical compiler manifest digest mismatch")
	}
	if err := strictjson.DecodeExtensible(raw, &manifest, strictjson.DefaultLimits()); err != nil {
		return manifest, err
	}
	return validateGeneratedManifestBoundaries(manifest)
}

func TestGeneratedManifestMatchesCurrentCompiler(t *testing.T) {
	root, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadAndValidateGeneratedManifest(root); err != nil {
		t.Fatal(err)
	}
}

func TestPreActorCharacterizationRejectsSemanticMutations(t *testing.T) {
	snapshot := loadHistoricalCompilerSnapshot(t)
	valid, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		t.Fatal(err)
	}

	mutations := []struct {
		name   string
		mutate func(*compilerCharacterizationV1)
		reseal bool
	}{
		{
			name: "missing-row",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows = value.Rows[1:]
			},
			reseal: true,
		},
		{
			name: "duplicate-row",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[1].ScopeRowID = value.Rows[0].ScopeRowID
			},
			reseal: true,
		},
		{
			name: "docs-only-green",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].LedgerImplementationState = "PASS"
			},
			reseal: true,
		},
		{
			name: "accepted-evidence-without-evidence",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].EvidenceState = "ACCEPTED"
			},
			reseal: true,
		},
		{
			name: "missing-gap",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].Gaps = nil
			},
			reseal: true,
		},
		{
			name: "successor-drift",
			mutate: func(value *compilerCharacterizationV1) {
				value.Rows[0].SuccessorTask = "V1-087"
			},
			reseal: true,
		},
		{
			name: "stale-compiler-binding",
			mutate: func(value *compilerCharacterizationV1) {
				value.Bindings[0].SHA256 = strings.Repeat("0", 64)
			},
			reseal: true,
		},
		{
			name: "missing-binding",
			mutate: func(value *compilerCharacterizationV1) {
				value.Bindings = value.Bindings[1:]
			},
			reseal: true,
		},
		{
			name: "promotion-forgery",
			mutate: func(value *compilerCharacterizationV1) {
				value.PromotionEligible = true
			},
			reseal: true,
		},
		{
			name: "forbidden-final-observation",
			mutate: func(value *compilerCharacterizationV1) {
				value.ForbiddenRuleObservations[forbiddenFinalPassRuleID] = true
			},
			reseal: true,
		},
		{
			name: "root-digest-forgery",
			mutate: func(value *compilerCharacterizationV1) {
				value.RootSHA256 = strings.Repeat("f", 64)
			},
		},
	}

	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			candidate := cloneCharacterizationForTest(t, valid)
			mutation.mutate(&candidate)
			if mutation.reseal {
				if err := sealCharacterization(&candidate); err != nil {
					t.Fatal(err)
				}
			}
			if err := validatePreActorCharacterization(snapshot, candidate); err == nil {
				t.Fatal("semantic mutation was accepted")
			}
		})
	}
}

func TestNegativeFixtureCorpusRejectsEveryMutation(t *testing.T) {
	result, err := runNegativeFixtures(loadHistoricalCompilerSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	if result.Schema != negativeFixtureSchemaV1 ||
		result.Status != negativeFixtureStatus ||
		result.CaseCount < 10 || result.RejectedCount != result.CaseCount {
		t.Fatalf("unexpected negative fixture result: %#v", result)
	}
	if len(result.Cases) != result.CaseCount {
		t.Fatalf("negative fixture cases = %d, want %d", len(result.Cases), result.CaseCount)
	}
	for _, current := range result.Cases {
		if current.ID == "" || current.ObservedDiagnostic == "" || !current.Rejected {
			t.Fatalf("invalid negative fixture result: %#v", current)
		}
	}
}

func TestPreActorCharacterizationCannotPromoteFinalAggregate(t *testing.T) {
	snapshot := loadHistoricalCompilerSnapshot(t)
	report, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateFinalEligibility(report); err == nil {
		t.Fatal("pre-Actor characterization was accepted as final")
	}
}

func cloneCharacterizationForTest(
	t *testing.T,
	value compilerCharacterizationV1,
) compilerCharacterizationV1 {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result compilerCharacterizationV1
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
