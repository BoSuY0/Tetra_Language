package proof

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/maps"
)

// TestSealedSample is opt-in: its inputs are the completed, guarded sample run.
func TestSealedSample(t *testing.T) {
	root := os.Getenv("TETRA_PROOF_SAMPLE")
	if root == "" {
		t.Skip("set TETRA_PROOF_SAMPLE after the sealed sample run")
	}
	var results []struct {
		Label    string   `json:"label"`
		Complete bool     `json:"complete"`
		Passed   []string `json:"passed"`
	}
	raw, err := os.ReadFile(filepath.Join(root, "log", "sample", "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &results); err != nil || len(results) != 6 {
		t.Fatalf("sample results: %v, %d rows", err, len(results))
	}
	for _, row := range results {
		if !row.Complete {
			t.Fatalf("incomplete sample phase: %s", row.Label)
		}
	}
	readSource := func(image string) maps.Sources {
		t.Helper()
		source, err := maps.SourceTree(filepath.Join(root, image), "compiler")
		if err != nil {
			t.Fatal(err)
		}
		return source
	}
	old, body, outer := readSource("sample-old"), readSource("sample-body"), readSource("sample-outer")
	changed, err := maps.ChangedFunctions(old, body)
	if err != nil || len(changed) != 1 ||
		!strings.HasPrefix(changed[0], "compiler/internal/cache/cache.go:") {
		t.Fatalf("body edit: %v, %v", changed, err)
	}
	if _, err := maps.ChangedFunctions(old, outer); err == nil {
		t.Fatal("declaration edit did not invalidate the source map")
	}
	for index, name := range []string{
		"TestCompilerCacheABIVersionDocumentsActorRefAndMemoryCallABIV3",
		"TestCacheKeyIncludesCompilerVersion",
	} {
		id := "./compiler/internal/cache/" + name
		profilePath := filepath.Join(root, "log", "sample", fmt.Sprintf("old-cover-%d.cover", index))
		profile, err := os.Open(profilePath)
		if err != nil {
			t.Fatal(err)
		}
		paths := map[string]string{}
		scanner := bufio.NewScanner(profile)
		for scanner.Scan() {
			line := scanner.Text()
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			colon := strings.LastIndex(fields[0], ":")
			if colon < 0 || !strings.HasPrefix(line, "tetra_language/compiler/") {
				continue
			}
			name := line[:colon]
			paths[name] = "compiler/" + strings.TrimPrefix(name, "tetra_language/compiler/")
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
		if _, err := profile.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		// This is a profile projection only. Child-process and input completeness
		// were not established, so it is never supplied to a proof engine.
		projected, err := maps.Coverage(old, profile, paths, maps.CoverageContext{
			TestID: id, Image: "sample-old", Complete: true, MatchesPass: true})
		profile.Close()
		if err != nil {
			t.Fatalf("profile projection for %s: %v", id, err)
		}
		t.Logf("%s: body edit profile projection unreached=%t; outer edit invalidates map",
			id, maps.Unreached(old, projected, changed))
		for _, image := range []string{"sample-body", "sample-outer"} {
			evidence := TestEvidence{Previous: PreviousPass{TestID: id, RunID: "sample-old",
				Fresh: true, Passed: true, ImageEvidence: ImageEvidence{Image: "sample-old", Sealed: true}},
				Current: ImageEvidence{Image: image, Sealed: true}, Kind: "go",
				Class: "ordinary", ClassificationKnown: true, NativeKnown: true}
			engine, err := New(Config{Named: []string{id}, Mode: "run",
				Evidence: map[string]TestEvidence{id: evidence}})
			if err != nil {
				t.Fatal(err)
			}
			if skipped, err := engine.Skip(context.Background(), id); err != nil || skipped != "" {
				t.Fatalf("shadow sample skipped %q, error %v", skipped, err)
			}
			for _, decision := range engine.Decisions() {
				if decision.WouldSkip {
					t.Fatalf("incomplete evidence accepted: %+v", decision)
				}
			}
			t.Logf("%s on %s: N1=run N2=run N3=run; identity, inputs, determinism unknown", id, image)
		}
	}
}
