package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	nativeReportsLeg = "merge.linux-native-reports"
	nativePendingLeg = "merge.linux-native-validator"
	cgoRefusalLeg    = "merge.cgo-refusals"
	unicodeSwitch    = "TETRA_SURFACE2_EXHAUSTIVE_UNICODE"
	soakSwitch       = "TETRA_MEMORY_SOAK_TIER"
	goMemoryPrefix   = "./compiler/tests/memory/"
	goUnicodePrefix  = "./compiler/tests/semantics/"
)

type nestedTier struct {
	Schema, State       string
	Unresolved          []string
	Environment         map[string]string
	ExactMemorySoakTier string        `json:"exact_memory_soak_tier"`
	ApprovedSkips       []skips.Entry `json:"approved_skips"`
	Legs                []struct {
		ID, Kind, Class, Owner string
		Cases                  []string
	}
}

func printNestedInventory(root string, args []string, out, diagnostic io.Writer) int {
	fs := flag.NewFlagSet("nested-inventory", flag.ContinueOnError)
	fs.SetOutput(diagnostic)
	approved := fs.String("approved", "", "independently approved Git commit ID")
	profile := fs.String("profile", "", "exact inventory profile")
	platform := fs.String("platform", testallplan.FullPlatform, "expected native host")
	lineBreakRoster := fs.String("line-break-roster", "",
		"independently selected LineBreak expectation file")
	lineBreakPin := fs.String("line-break-roster-sha256", "",
		"independently expected LineBreak roster SHA-256")
	bidiRoster := fs.String("bidi-character-roster", "",
		"independently selected BidiCharacter expectation file")
	bidiPin := fs.String("bidi-character-roster-sha256", "",
		"independently expected BidiCharacter roster SHA-256")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || !fullObjectID.MatchString(*approved) {
		fmt.Fprintln(diagnostic, "nested-inventory requires --approved SHA --profile PROFILE")
		return 4
	}
	withLineBreak := *lineBreakRoster != "" || *lineBreakPin != ""
	if withLineBreak && (*profile != testallplan.ExhaustiveUnicodeProfile ||
		*lineBreakRoster == "" || *lineBreakPin == "") {
		fmt.Fprintln(diagnostic,
			"LineBreak roster requires its file and SHA-256 on the Unicode release profile")
		return 4
	}
	withBidi := *bidiRoster != "" || *bidiPin != ""
	if withBidi && (*profile != testallplan.ExhaustiveUnicodeProfile ||
		*bidiRoster == "" || *bidiPin == "" || withLineBreak) {
		fmt.Fprintln(diagnostic,
			"BidiCharacter roster requires only its file and SHA-256 on the Unicode release profile")
		return 4
	}
	ctx := context.Background()
	var tree string
	var err error
	if *profile == testallplan.FullProfile {
		var contract fullContract
		contract, err = readFullContract(ctx, root, *approved)
		tree = contract.ApprovedTree
	} else {
		tree, _, err = fullCommitTree(ctx, root, *approved)
	}
	if err == nil {
		var inventory testallplan.NestedInventory
		inventory, err = readNestedInventory(ctx, root, *approved, tree, *profile, *platform)
		if err == nil {
			if withLineBreak {
				optIn := lineBreakReleaseInventory{NestedInventory: inventory}
				err = addApprovedLineBreakRoster(ctx, root, *lineBreakRoster, *lineBreakPin, &optIn)
				if err == nil {
					err = json.NewEncoder(out).Encode(optIn)
				}
			} else if withBidi {
				optIn := bidiCharacterReleaseInventory{NestedInventory: inventory}
				err = addApprovedBidiCharacterRoster(ctx, root, *bidiRoster, *bidiPin, &optIn)
				if err == nil {
					err = json.NewEncoder(out).Encode(optIn)
				}
			} else {
				err = json.NewEncoder(out).Encode(inventory)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "nested inventory incomplete:", err)
		return 2
	}
	return 0
}

func readNestedInventory(
	ctx context.Context, root, approved, tree, profile, platform string,
) (testallplan.NestedInventory, error) {
	if platform != testallplan.FullPlatform {
		return testallplan.NestedInventory{}, fmt.Errorf("no approved nested inventory for %q", platform)
	}
	raw, err := gitRead(ctx, root, nil, "show", tree+":"+fullTierSource)
	if err != nil {
		return testallplan.NestedInventory{}, err
	}
	var tier nestedTier
	if err := strictjson.DecodeExtensible(raw, &tier, strictjson.DefaultLimits()); err != nil {
		return testallplan.NestedInventory{}, err
	}
	if err := skips.Validate(tier.ApprovedSkips); err != nil {
		return testallplan.NestedInventory{}, err
	}
	inventory, err := nestedProfile(tier, profile)
	if err != nil {
		return testallplan.NestedInventory{}, err
	}
	inventory.Schema = testallplan.NestedInventorySchema
	inventory.ApprovedCommit, inventory.ApprovedTree = approved, tree
	inventory.Profile, inventory.Platform = profile, platform
	for i := range inventory.Families {
		family := &inventory.Families[i]
		for j, input := range family.Inputs {
			oid, err := nestedObject(ctx, root, tree, input.Path)
			if err != nil {
				return testallplan.NestedInventory{}, err
			}
			family.Inputs[j].OID = oid
		}
		digest, err := family.Digest()
		if err != nil {
			return testallplan.NestedInventory{}, err
		}
		family.RevisionSHA256 = digest
	}
	return inventory, nil
}

func nestedObject(ctx context.Context, root, tree, path string) (string, error) {
	raw, err := gitRead(ctx, root, nil, "rev-parse", "--verify", "--end-of-options", tree+":"+path)
	oid := strings.TrimSuffix(string(raw), "\n")
	if err != nil || !fullObjectID.MatchString(oid) || len(oid) != len(tree) {
		return "", fmt.Errorf("missing approved nested input %q", path)
	}
	return oid, nil
}

func requireNestedRevisions(
	ctx context.Context, root, tree string, inventory testallplan.NestedInventory,
) error {
	checked := make(map[string]bool)
	for _, family := range inventory.Families {
		for _, input := range family.Inputs {
			if checked[input.Path] {
				continue
			}
			actual, err := nestedObject(ctx, root, tree, input.Path)
			if err != nil {
				return err
			}
			if actual != input.OID {
				return fmt.Errorf("changed approved nested revision %q", input.Path)
			}
			checked[input.Path] = true
		}
	}
	return nil
}

func nestedProfile(tier nestedTier, profile string) (testallplan.NestedInventory, error) {
	empty := testallplan.NestedInventory{}
	if tier.Schema != "tetra.verify.test-tiers.v1" || tier.State != "complete" ||
		len(tier.Unresolved) != 0 {
		return empty, fmt.Errorf("no complete tier declaration")
	}
	legs := make(map[string][]string)
	for _, leg := range tier.Legs {
		if _, ok := legs[leg.ID]; leg.ID == "" || ok {
			return empty, fmt.Errorf("duplicate or empty tier leg %q", leg.ID)
		}
		legs[leg.ID] = leg.Cases
		switch leg.ID {
		case nativeReportsLeg, nativePendingLeg:
			if profile == testallplan.FullProfile &&
				(leg.Kind != "command" || leg.Class != "merge" || leg.Owner != fullRepoGate) {
				return empty, fmt.Errorf("unexpected native leg declaration for %q", leg.ID)
			}
		case cgoRefusalLeg:
			if profile == testallplan.FullProfile &&
				(leg.Kind != "go" || leg.Class != "merge" || leg.Owner != fullRepoGate) {
				return empty, fmt.Errorf("unexpected cgo refusal declaration")
			}
		case testallplan.ColdSoakProfile:
			soak := profile == testallplan.ColdSoakProfile || profile == testallplan.ExactMemoryProfile
			if soak && (leg.Kind != "sharded" || leg.Class != "cold" || leg.Owner != "verify full --cold") {
				return empty, fmt.Errorf("unexpected cold soak declaration")
			}
		}
	}
	switch profile {
	case testallplan.FullProfile:
		native, err := nativeReportFamily(legs[nativeReportsLeg], legs[nativePendingLeg])
		if err != nil {
			return empty, err
		}
		cgo, err := cgoRefusalFamily(legs[cgoRefusalLeg])
		if err != nil {
			return empty, err
		}
		return testallplan.NestedInventory{
			Families: []testallplan.ChildFamily{native, cgo},
			Unresolved: []string{
				testallplan.GoRosterTopLevelGap,
				"exact native case rosters inside the nine reports",
				"smoke cases, cgo refusal subtests and other wrapper children",
			},
		}, nil
	case testallplan.ColdSoakProfile, testallplan.ExactMemoryProfile:
		cases := legs[testallplan.ColdSoakProfile]
		family, err := soakFamily(cases, tier.Environment[soakSwitch], tier.ExactMemorySoakTier,
			profile)
		if err != nil {
			return empty, err
		}
		return testallplan.NestedInventory{
			Families:   []testallplan.ChildFamily{family},
			Unresolved: []string{"other Go tests and cold legs are not covered by this inventory"},
		}, nil
	case testallplan.ExhaustiveUnicodeProfile:
		family, err := unicodeFamily(tier.ApprovedSkips)
		if err != nil {
			return empty, err
		}
		return testallplan.NestedInventory{
			Families:   []testallplan.ChildFamily{family},
			Unresolved: []string{unicodeBatchGap},
		}, nil
	default:
		return empty, fmt.Errorf("no approved nested profile %q", profile)
	}
}

func revisionInputs(paths ...string) []testallplan.Revision {
	result := []testallplan.Revision{{Path: fullTierSource}}
	for _, path := range paths {
		result = append(result, testallplan.Revision{Path: path})
	}
	return result
}

func nativeReportFamily(cases, pending []string) (testallplan.ChildFamily, error) {
	family := testallplan.ChildFamily{
		ID: nativeReportsLeg, ParentStep: "repo test script",
		Protocol: "native-suites-only.v1",
		Inputs: revisionInputs(fullRepoGate, "cli/internal/cmd/tetra_commands.go",
			"compiler/driver/compiler_evidence_gates.go", "compiler/driver/abisuite",
			"tools/internal/repocmd/validate-linux-native-targets/main.go"),
	}
	if len(cases) != 9 || len(pending) != 4 {
		return family, fmt.Errorf("expected nine native reports and four explicit pending cases")
	}
	seen := make(map[string]bool)
	for _, entry := range cases {
		arch, suite, ok := strings.Cut(entry, " --")
		if !ok || !slices.Contains([]string{"x86", "x64", "x32"}, arch) ||
			!slices.Contains([]string{"abi", "atomic-stress", "fuzz"}, suite) || seen[entry] {
			return family, fmt.Errorf("invalid or duplicate native report %q", entry)
		}
		seen[entry] = true
		target := "linux-" + arch
		artifact := arch + "-" + strings.TrimSuffix(suite, "-stress") + ".json"
		family.Required = append(family.Required, testallplan.Child{
			ID: "native/" + target + "/" + suite, Target: target,
			ResultMode: testallplan.ChildNativeReport, Artifact: artifact,
		})
	}
	for _, name := range pending {
		if seen[name] || strings.TrimSpace(name) == "" {
			return family, fmt.Errorf("invalid or duplicate native pending name %q", name)
		}
		seen[name] = true
		family.Pending = append(family.Pending, name)
	}
	return family, nil
}

func cgoRefusalFamily(cases []string) (testallplan.ChildFamily, error) {
	family := testallplan.ChildFamily{
		ID: cgoRefusalLeg, ParentStep: "repo test script",
		Protocol:    "cgo-prewrite-refusal.v2",
		Environment: map[string]string{"CGO_ENABLED": "1"},
		Inputs: revisionInputs(fullRepoGate, "compiler/driver/memory_runtime_auto_test.go",
			"compiler/tests/memory/island_auto_route_test.go",
			"compiler/tests/memory/compiler_standalone_static_cgo_refusal_test.go",
			"compiler/tests/memory/compiler_explicit_island_static_route_cgo_test.go"),
	}
	if len(cases) != 4 {
		return family, fmt.Errorf("expected four declared cgo refusal tests")
	}
	for _, name := range cases {
		pkg := goMemoryPrefix
		switch name {
		case "TestAutoIslandStandaloneRunsNatively":
			pkg = "./compiler/"
		case "TestAutoIslandClosedSourceRouteV2Native",
			"TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal",
			"TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal":
		default:
			return family, fmt.Errorf("unknown cgo refusal %q", name)
		}
		child := testallplan.Child{ID: pkg + name, Target: testallplan.FullPlatform,
			ResultMode: testallplan.ChildRejection}
		if slices.Contains(family.Required, child) {
			return family, fmt.Errorf("duplicate cgo refusal %q", name)
		}
		family.Required = append(family.Required, child)
	}
	return family, nil
}

var exactLeaf = regexp.MustCompile(`^Test[A-Za-z0-9_]+(/[A-Za-z0-9_]+)*$`)

func soakFamily(cases []string, lightTier, exactTier, profile string,
) (testallplan.ChildFamily, error) {
	family := testallplan.ChildFamily{
		ID: profile, ParentStep: profile,
		Protocol:    "light-200k-vmhwm.v1",
		Environment: map[string]string{soakSwitch: "light"},
		Inputs: revisionInputs("compiler/tests/memory", "compiler/tests/testkit",
			"tools/internal/goshard/memory_exact.go", "scripts/ci/README.md"),
	}
	if lightTier != "light" || len(cases) != 36 {
		return family, fmt.Errorf("missing approved light tier or 36 named soak leaves")
	}
	if profile == testallplan.ExactMemoryProfile {
		// Approved trees before the explicit full tier did not have this field.
		if exactTier != "" && exactTier != "full" {
			return family, fmt.Errorf("unsupported exact soak tier %q", exactTier)
		}
		family.Environment[soakSwitch] = exactTier
		family.Protocol = "historical-exact-2m-smaps.v1"
	}
	for _, id := range cases {
		name, ok := strings.CutPrefix(id, goMemoryPrefix)
		child := testallplan.Child{ID: id, Target: testallplan.FullPlatform,
			ResultMode: testallplan.ResultRun}
		if !ok || !exactLeaf.MatchString(name) || slices.Contains(family.Required, child) {
			return family, fmt.Errorf("invalid or duplicate approved soak leaf %q", id)
		}
		family.Required = append(family.Required, child)
	}
	return family, nil
}

func unicodeFamily(approved []skips.Entry) (testallplan.ChildFamily, error) {
	family := testallplan.ChildFamily{
		ID: testallplan.ExhaustiveUnicodeProfile, ParentStep: testallplan.ExhaustiveUnicodeProfile,
		Protocol: "unicode-17.0.0-full-corpus.v1",
		Environment: map[string]string{unicodeSwitch: "1",
			"TETRA_BIDI_CASE_START": "", "TETRA_BIDI_CASE_END": ""},
		Inputs: revisionInputs("scripts/ci/README.md",
			"compiler/tests/semantics/surface_text_unicode_conformance_test.go",
			"compiler/tests/semantics/surface_text_unicode_conformance_runner_test.go",
			"compiler/tests/semantics/surface_text_unicode_fixture_test.go",
			"tools/unicodegen/testdata/17.0.0/BidiCharacterTest.txt.gz",
			"tools/unicodegen/testdata/17.0.0/LineBreakTest.txt.gz"),
	}
	for _, subject := range []struct {
		name     string
		controls []string
	}{
		{
			name:     "TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime",
			controls: []string{"removed-scalar-level", "visual-order"},
		},
		{
			name: "TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime",
			controls: []string{
				"terminal-boundary", "wrong-fixture", "oversized", "malformed-row",
				"truncated", "trailing",
			},
		},
	} {
		found := 0
		for _, rule := range approved {
			if rule.Package == "./compiler/tests/semantics" && rule.Test == subject.name &&
				rule.When.Kind == "env_not_value" && rule.When.Value == "1" &&
				slices.Equal(rule.When.Names, []string{unicodeSwitch}) {
				found++
			}
		}
		if found != 1 {
			return family, fmt.Errorf("missing or ambiguous Unicode opt-in for %q", subject.name)
		}
		id := goUnicodePrefix + subject.name
		controlID := id + "/failure-status"
		family.Required = append(family.Required,
			testallplan.Child{ID: id, ResultMode: testallplan.ResultRun,
				Target: testallplan.FullPlatform},
			testallplan.Child{ID: controlID, ResultMode: testallplan.ChildRejection,
				Target: testallplan.FullPlatform},
		)
		for _, control := range subject.controls {
			family.Required = append(family.Required, testallplan.Child{
				ID: controlID + "/" + control, ResultMode: testallplan.ChildRejection,
				Target: testallplan.FullPlatform,
			})
		}
	}
	return family, nil
}
