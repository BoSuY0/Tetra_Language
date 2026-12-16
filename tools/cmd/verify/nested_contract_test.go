//go:build linux

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/testallplan"
)

func TestNestedNativeReportInventory(t *testing.T) {
	var reports []string
	for _, arch := range []string{"x86", "x64", "x32"} {
		for _, flag := range []string{"abi", "atomic-stress", "fuzz"} {
			reports = append(reports, arch+" --"+flag)
		}
	}
	checks := []string{
		"x86 island free executable smoke", "x86 actor-state self-host runtime smoke",
		"x32 island free executable smoke", "x32 actor-state self-host runtime smoke",
	}
	family, err := nativeReportFamily(reports, checks)
	if err != nil || len(family.Required) != 9 || len(family.Pending) != 0 {
		t.Fatalf("complete family: %+v, %v", family, err)
	}
	for _, wrong := range [][]string{checks[:3], append(slices.Clone(checks[:3]), checks[0])} {
		if _, err := nativeReportFamily(reports, wrong); err == nil {
			t.Fatalf("accepted invalid ILP32 coverage: %+v", wrong)
		}
	}
	want := testallplan.Child{
		ID: "native/linux-x86/atomic-stress", Target: "linux-x86",
		ResultMode: testallplan.ChildNativeReport, Artifact: "x86-atomic.json",
	}
	if !slices.Contains(family.Required, want) || family.ParentStep != "repo test script" {
		t.Fatalf("wrong evidence identity: %+v", family)
	}
	for _, tc := range []struct {
		name    string
		reports []string
	}{
		{"missing", reports[1:]},
		{"extra", append(slices.Clone(reports), "x86 --benchmark")},
		{"renamed", append(slices.Clone(reports[1:]), "x86 --build")},
		{"duplicate", append(slices.Clone(reports[1:]), reports[1])},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := nativeReportFamily(tc.reports, checks); err == nil {
				t.Fatal("accepted an incomplete or unknown native report declaration")
			}
		})
	}
	revision, err := family.Digest()
	if err != nil {
		t.Fatal(err)
	}
	family.Required[0].ResultMode = testallplan.ResultBuild
	substitution, err := family.Digest()
	if err != nil || substitution == revision {
		t.Fatalf("build substituted for suite report without changing revision: %v", err)
	}
}

func TestNestedInventoryRevisionsBindCandidate(t *testing.T) {
	root, approved := quickRepo(t)
	baseTree := quickGit(t, root, "rev-parse", approved+"^{tree}")
	const source = "internal/number/n.go"
	oid, err := nestedObject(t.Context(), root, baseTree, source)
	if err != nil {
		t.Fatal(err)
	}
	family := testallplan.ChildFamily{
		Inputs: []testallplan.Revision{{Path: source, OID: oid}},
	}
	inventory := testallplan.NestedInventory{Families: []testallplan.ChildFamily{family}}
	if err := requireNestedRevisions(t.Context(), root, baseTree, inventory); err != nil {
		t.Fatal(err)
	}
	writeAcceptFile(t, root, source, "package number\nfunc Value() int { return 3 }\n")
	head := quickCommit(t, root, approved)
	tree := quickGit(t, root, "rev-parse", head+"^{tree}")
	err = requireNestedRevisions(t.Context(), root, tree, inventory)
	if err == nil || !strings.Contains(err.Error(), "changed approved nested revision") {
		t.Fatalf("changed input was not rejected: %v", err)
	}
}

func TestNestedInventoryScopesExactAndUnicode(t *testing.T) {
	var leaves []string
	for i := 1; i <= 36; i++ {
		leaves = append(leaves, fmt.Sprintf("%sTestProbe/child%d", goMemoryPrefix, i))
	}
	light, err := soakFamily(leaves, "light", "full", testallplan.ColdSoakProfile)
	if err != nil || light.Environment[soakSwitch] != "light" || len(light.Required) != 36 {
		t.Fatalf("light profile: %+v, %v", light, err)
	}
	for _, tier := range []string{"", "full"} {
		exact, err := soakFamily(leaves, "light", tier, testallplan.ExactMemoryProfile)
		if err != nil || exact.Environment[soakSwitch] != tier || exact.Protocol == light.Protocol ||
			!slices.Equal(exact.Required, light.Required) {
			t.Fatalf("exact profile lost the explicit parameter or leaf set: %+v, %v", exact, err)
		}
	}
	if _, err := soakFamily(leaves, "light", "short", testallplan.ExactMemoryProfile); err == nil {
		t.Fatal("short tier was accepted for the exact roster")
	}
	if _, err := soakFamily(leaves[1:], "light", "full", testallplan.ExactMemoryProfile); err == nil {
		t.Fatal("partial historical roster was accepted")
	}
	var rules []skips.Entry
	for _, name := range []string{
		"TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime",
		"TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime",
	} {
		rules = append(rules, skips.Entry{
			Package: "./compiler/tests/semantics", Test: name, Reason: "requires opt-in",
			When: skips.Condition{Kind: "env_not_value", Names: []string{unicodeSwitch}, Value: "1"},
		})
	}
	unicode, err := unicodeFamily(rules)
	if err != nil || unicode.Environment[unicodeSwitch] != "1" || len(unicode.Required) != 12 ||
		unicode.Required[1].ResultMode != testallplan.ChildRejection ||
		!strings.HasSuffix(unicode.Required[1].ID, "/failure-status") {
		t.Fatalf("exhaustive profile: %+v, %v", unicode, err)
	}
	rules[0].When.Value = "0"
	if _, err := unicodeFamily(rules); err == nil {
		t.Fatal("unknown Unicode enablement policy was accepted")
	}
	if _, err := readNestedInventory(t.Context(), ".", "", "", testallplan.FullProfile,
		"windows-x64"); err == nil || !strings.Contains(err.Error(), "no approved nested inventory") {
		t.Fatalf("unsupported host was not refused: %v", err)
	}
}

func TestNestedPlanCannotDecodeAsLegacyPlan(t *testing.T) {
	for _, schema := range []string{testallplan.SchemaV3, testallplan.SchemaV2} {
		raw, err := json.Marshal(testallplan.NestedPlan{
			Plan: testallplan.Plan{Schema: schema},
			NestedInventory: testallplan.NestedInventory{
				Schema:     testallplan.NestedInventorySchema,
				Unresolved: []string{"unknown child roster"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		var legacy testallplan.Plan
		if err := strictjson.Decode(raw, &legacy, strictjson.DefaultLimits()); err == nil {
			t.Fatal("legacy strict model decoded a nested payload")
		}
	}
}
