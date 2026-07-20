package planroot

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type planRootCorpus struct {
	Schema              string `json:"schema"`
	RowContentPrefix    string `json:"row_content_prefix"`
	ProjectedInputJSON  string `json:"projected_input_json"`
	ContentRootSHA256   string `json:"content_root_sha256"`
	PlanAuthoritySHA256 string `json:"plan_authority_sha256"`
}

func loadPlanRootCorpus(t *testing.T) planRootCorpus {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	input, err := os.ReadFile(filepath.Join(filepath.Dir(file), "testdata", "plan_root_vectors.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus planRootCorpus
	if err := json.Unmarshal(input, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != "tetra.v1.plan-root-vectors.v1" {
		t.Fatalf("corpus schema = %q", corpus.Schema)
	}
	return corpus
}

func syntheticRows() []Row {
	return syntheticRowsForCorpus(planRootCorpus{
		RowContentPrefix:   "row:",
		ProjectedInputJSON: `{"schema":"projection-fixture","payload":{"ok":true}}`,
	})
}

func syntheticRowsForCorpus(corpus planRootCorpus) []Row {
	paths := ActivePaths()
	rows := make([]Row, len(paths))
	for i, path := range paths {
		rows[i] = Row{Path: path, Bytes: []byte(corpus.RowContentPrefix + path)}
	}
	rows[ProjectedOutputIndex-1].Bytes = []byte(corpus.ProjectedInputJSON)
	return rows
}

func TestActiveProjectionMatchesExecutionKernelSchema(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	if err := ValidateAuthoritySchema(repoRoot); err != nil {
		t.Fatalf("ValidateAuthoritySchema: %v", err)
	}

	paths := ActivePaths()
	paths[0] = "mutated"
	if ActivePaths()[0] == "mutated" {
		t.Fatal("ActivePaths exposes mutable authority state")
	}
}

func TestPlanRootFinalizeAndVerifyActiveProjection(t *testing.T) {
	t.Parallel()
	corpus := loadPlanRootCorpus(t)
	finalRows, result, err := Finalize(syntheticRowsForCorpus(corpus))
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if result.RowCount != 15 || ExcludedOutputIndex != 16 {
		t.Fatalf("active bounds = rows %d, excluded %d", result.RowCount, ExcludedOutputIndex)
	}
	if hex.EncodeToString(result.ContentRoot[:]) != corpus.ContentRootSHA256 || hex.EncodeToString(result.PlanAuthority[:]) != corpus.PlanAuthoritySHA256 {
		t.Fatalf("golden projection drift: content=%x authority=%x", result.ContentRoot, result.PlanAuthority)
	}
	if !bytes.Contains(finalRows[ProjectedOutputIndex-1].Bytes, []byte(`"plan_authority_sha256":"`)) {
		t.Fatalf("final projected output lacks plan authority: %s", finalRows[ProjectedOutputIndex-1].Bytes)
	}
	verified, err := Verify(finalRows)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if verified.ContentRoot != result.ContentRoot || verified.PlanAuthority != result.PlanAuthority {
		t.Fatal("reprojection changed roots")
	}
}

func TestPlanRootRejectsOrderSetAndProjectionViolations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func([]Row) []Row
	}{
		{"omitted row", func(rows []Row) []Row { return rows[:len(rows)-1] }},
		{"extra output", func(rows []Row) []Row { return append(rows, Row{Path: "output-16", Bytes: []byte("pointer")}) }},
		{"reordered", func(rows []Row) []Row { rows[0], rows[1] = rows[1], rows[0]; return rows }},
		{"duplicate projected key", func(rows []Row) []Row {
			rows[ProjectedOutputIndex-1].Bytes = []byte(`{"plan_authority_sha256":"a","plan_authority_sha256":"b"}`)
			return rows
		}},
		{"nested projected key", func(rows []Row) []Row {
			rows[ProjectedOutputIndex-1].Bytes = []byte(`{"nested":{"plan_authority_sha256":"a"}}`)
			return rows
		}},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := Finalize(test.edit(syntheticRows())); err == nil {
				t.Fatal("Finalize accepted invalid projection")
			}
		})
	}
}

func TestPlanRootMutationChangesAuthority(t *testing.T) {
	t.Parallel()
	rows, first, err := Finalize(syntheticRows())
	if err != nil {
		t.Fatal(err)
	}
	mutated := syntheticRows()
	mutated[7].Bytes = []byte(strings.Repeat("x", 257))
	_, second, err := Finalize(mutated)
	if err != nil {
		t.Fatal(err)
	}
	if first.PlanAuthority == second.PlanAuthority {
		t.Fatal("one-row mutation retained plan authority")
	}
	if _, err := Verify(rows); err != nil {
		t.Fatalf("original finalized rows no longer verify: %v", err)
	}
}

func TestPlanRootVerifyRejectsNonCanonicalProjectedBytes(t *testing.T) {
	t.Parallel()
	rows, _, err := Finalize(syntheticRows())
	if err != nil {
		t.Fatal(err)
	}
	rows[ProjectedOutputIndex-1].Bytes = append([]byte(" \n"), rows[ProjectedOutputIndex-1].Bytes...)
	if _, err := Verify(rows); err == nil {
		t.Fatal("Verify accepted non-canonical projected bytes")
	}
}
