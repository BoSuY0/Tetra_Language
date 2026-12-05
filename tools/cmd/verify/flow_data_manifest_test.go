package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	verifyfull "tetra_language/tools/internal/verify/full"
)

func TestFlowDataManifestConsistency(t *testing.T) {
	candidate, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	blob := strings.Repeat("c", 40)
	entry := func(name, mode string) verifyfull.TreeEntry {
		return verifyfull.TreeEntry{Path: []byte(name), Mode: mode, OID: blob}
	}
	subtrees := map[string][]verifyfull.TreeEntry{
		"examples": {
			entry("archive.t4/nested.t4", "100644"),
			entry(".hidden/unused.t4", "100644"),
			entry("Capsule.t4", "100644"),
			entry("visible.TETRA", "100755"),
		},
		"lib":                 {entry("library.tetra", "100644"), entry("README.md", "100644")},
		"__rt":                {entry(".prelude.t4", "100644")},
		"compiler/selfhostrt": {entry("Tetra.capsule", "100644"), entry("host.t4", "100644")},
	}
	raw, err := json.Marshal(flowDataManifest{
		Schema: flowDataManifestSchema, Candidate: candidate, Tree: tree,
		Entries: []verifyfull.TreeEntry{
			entry("__rt/.prelude.t4", "100644"),
			entry("compiler/selfhostrt/host.t4", "100644"),
			entry("examples/archive.t4/nested.t4", "100644"),
			entry("examples/visible.TETRA", "100755"),
			entry("lib/library.tetra", "100644"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	manifest, err := decodeFlowDataManifest(candidate, tree, fmt.Sprintf("%x", sha256.Sum256(raw)),
		raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := manifest.match(subtrees); err != nil {
		t.Fatal(err)
	}
}
