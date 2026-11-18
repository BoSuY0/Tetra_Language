package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/trust"
)

func TestWorkspaceMetadataFailureExplainsGoWorkSum(t *testing.T) {
	var diagnostic workspaceMetadataDiagnostic
	for _, part := range []string{"standalone static V2: workspace metadata: ",
		"source record content changed"} {
		if _, err := diagnostic.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	err := diagnostic.annotate(errors.New("trust generator exited 1"))
	for _, text := range []string{"go.work", "go.work.sum", "go list -m all", "committed file"} {
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Fatalf("missing %q in %v", text, err)
		}
	}
	var other workspaceMetadataDiagnostic
	original := errors.New("another failure")
	if got := other.annotate(original); got != original {
		t.Fatalf("unrelated error changed: %v", got)
	}
}

func TestTrustPlanShowsUnknownsAndLock(t *testing.T) {
	var output bytes.Buffer
	code := printTrustPlan(&output, trust.Plan{ChangedInputs: []string{"compiler/input.go"},
		AffectedOutputs: []string{"compiler/generated.go"}, Unverified: []string{"module inputs"},
		Lock: "held; progress is not available", FixedPoint: "not checked"})
	for _, want := range []string{"compiler/input.go", "compiler/generated.go", "module inputs",
		"progress is not available", "not checked"} {
		if code != 0 || !strings.Contains(output.String(), want) {
			t.Fatalf("code=%d output=%s; missing %q", code, output.String(), want)
		}
	}
}
