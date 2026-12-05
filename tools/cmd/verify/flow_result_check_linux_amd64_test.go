package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	verifyfull "tetra_language/tools/internal/verify/full"
)

func TestFlowResultChecksScopedV1Findings(t *testing.T) {
	candidate, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	blob := strings.Repeat("c", 40)
	names := []string{"__rt/runtime.t4", "compiler/selfhostrt/host.t4", "examples/main.t4",
		"lib/library.tetra"}
	entries := make([]verifyfull.TreeEntry, 0, len(names))
	for _, name := range names {
		entries = append(entries, verifyfull.TreeEntry{Path: []byte(name), Mode: "100644", OID: blob})
	}
	raw, err := json.Marshal(flowDataManifest{
		Schema: flowDataManifestSchema, Candidate: candidate, Tree: tree, Entries: entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	projection := flowDataProjection{
		Candidate: candidate, Tree: tree, ManifestSHA256: fmt.Sprintf("%x", sha256.Sum256(raw)),
		Files: len(entries), Bytes: 128,
	}
	const frame = "{\"schema\":\"tetra.flow-only-result.v1\",\"finding_count\":1,\"loca" +
		"tions\":[{\"path\":\"examples/main.t4\",\"line\":2,\"column\":3}],\"" +
		"status\":\"complete-findings\"}" + "\n"
	got, err := checkFlowResult(projection, raw, flowResultObservation{
		Stdout: []byte(frame), StdoutComplete: true, Exited: true, ExitCode: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := flowResultLocation{Path: "examples/main.t4", Line: 2, Column: 3}
	if got.Projection != projection || got.Status != flowResultFindings || got.FindingCount != 1 ||
		len(got.Locations) != 1 || got.Locations[0] != want {
		t.Fatalf("unexpected scoped Flow observation: %+v", got)
	}
}
