package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/answer"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	fullContractSchema = "tetra.verify.test-all-contract.v1"
	fullTierSource     = "scripts/ci/test-tiers.json"
	fullWrapper        = "scripts/ci/test-all.sh"
	fullRepoGate       = "scripts/ci/test.sh"
)

var (
	fullObjectID    = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	fullAttemptID   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
	fullLiteralStep = regexp.MustCompile(`^run_step "([^"]+)"[[:space:]]`)
)

type fullContract struct {
	Schema         string                   `json:"schema"`
	ApprovedCommit string                   `json:"approved_commit"`
	ApprovedTree   string                   `json:"approved_tree"`
	Profile        string                   `json:"profile"`
	Platform       string                   `json:"platform"`
	Entrypoint     []string                 `json:"entrypoint"`
	Obligations    []testallplan.Obligation `json:"obligations"`
	VerifySkips    []skips.Entry            `json:"verify_approved_skips"`
	NativePending  []string                 `json:"native_suite_pending"`
	PackageDirs    []string                 `json:"package_directories"`
	Revisions      []fullRevision           `json:"revisions"`

	treeEntries []verifyfull.TreeEntry
}

type fullRevision struct {
	Role string `json:"role"`
	Path string `json:"path"`
	Mode string `json:"git_mode"`
	OID  string `json:"git_oid"`
}

func planFull(root string, args []string, out, diagnostic io.Writer) int {
	fs := flag.NewFlagSet("plan-full", flag.ContinueOnError)
	fs.SetOutput(diagnostic)
	approved := fs.String("approved", "", "independently selected approved commit ID")
	head := fs.String("head", "", "exact candidate commit ID")
	attempt := fs.String("attempt", "", "retained attempt ID")
	printContract := fs.Bool("print-contract", false, "print the approved contract instead of a plan")
	nested := fs.Bool("nested", false, "include the approved nested inventory in a v3 plan")
	goRoster := fs.String("go-roster", "", "independently retained Go roster for this exact tree")
	goRosterSHA := fs.String("go-roster-sha256", "", "independently expected Go roster digest")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 4
	}
	hasRoster, hasRosterSHA := false, false
	fs.Visit(func(f *flag.Flag) {
		hasRoster = hasRoster || f.Name == "go-roster"
		hasRosterSHA = hasRosterSHA || f.Name == "go-roster-sha256"
	})
	if (hasRoster || hasRosterSHA) && (!*nested || *goRoster == "" ||
		!goRosterDigest.MatchString(*goRosterSHA)) {
		fmt.Fprintln(diagnostic, "plan-full requires --nested and both Go roster arguments")
		return 4
	}
	if !fullObjectID.MatchString(*approved) ||
		(*printContract && (*head != "" || *attempt != "" || *nested)) ||
		(!*printContract && (!fullObjectID.MatchString(*head) || !fullAttemptID.MatchString(*attempt))) {
		fmt.Fprintln(diagnostic, "plan-full requires --approved SHA and either --print-contract"+
			" or --head SHA --attempt ID")
		return 4
	}
	ctx := context.Background()
	contract, err := readFullContract(ctx, root, *approved)
	if err != nil {
		fmt.Fprintln(diagnostic, "approved full contract:", err)
		return 2
	}
	var value any = contract
	if !*printContract {
		plan, err := buildFullPlan(ctx, root, *head, *attempt, contract)
		if err != nil {
			fmt.Fprintln(diagnostic, "full plan incomplete:", err)
			return 2
		}
		if *nested {
			inventory, err := readNestedInventory(
				ctx, root, contract.ApprovedCommit, contract.ApprovedTree, contract.Profile,
				contract.Platform,
			)
			if err == nil {
				err = requireNestedRevisions(ctx, root, plan.CandidateTree, inventory)
			}
			if err == nil && hasRoster {
				err = addApprovedGoRoster(ctx, root, *goRoster, *goRosterSHA, contract, plan, &inventory)
			}
			if err != nil {
				fmt.Fprintln(diagnostic, "nested full plan incomplete:", err)
				return 2
			}
			plan.Schema = testallplan.SchemaV3
			value = testallplan.NestedPlan{Plan: plan, NestedInventory: inventory}
		} else {
			value = plan
		}
	}
	if err := json.NewEncoder(out).Encode(value); err != nil {
		fmt.Fprintln(diagnostic, "write full plan:", err)
		return 2
	}
	return 0
}

func fullCommitTree(
	ctx context.Context, root, commit string,
) (string, verifyfull.TreeManifest, error) {
	verify := func(expr string) (string, error) {
		raw, err := gitRead(ctx, root, nil, "rev-parse", "--verify", "--end-of-options", expr)
		return strings.TrimSuffix(string(raw), "\n"), err
	}
	actual, err := verify(commit + "^{commit}")
	if err != nil || actual != commit || !fullObjectID.MatchString(actual) {
		return "", verifyfull.TreeManifest{}, fmt.Errorf("cannot resolve exact commit %q", commit)
	}
	tree, err := verify(commit + "^{tree}")
	if err != nil || !fullObjectID.MatchString(tree) || len(tree) != len(commit) {
		return "", verifyfull.TreeManifest{}, fmt.Errorf("cannot resolve tree for %s", commit)
	}
	manifest, err := readRepositoryTree(ctx, root, tree)
	return tree, manifest, err
}

func readFullContract(ctx context.Context, root, approved string) (fullContract, error) {
	tree, manifest, err := fullCommitTree(ctx, root, approved)
	if err != nil {
		return fullContract{}, err
	}
	read := func(name string) ([]byte, error) {
		return gitRead(ctx, root, nil, "show", tree+":"+name)
	}
	raw, err := read(fullTierSource)
	if err != nil {
		return fullContract{}, err
	}
	var tier struct {
		Schema, State string
		Script        string        `json:"script"`
		ScriptSHA     string        `json:"script_sha256"`
		Wrapper       string        `json:"quick_script"`
		WrapperSHA    string        `json:"quick_script_sha256"`
		ApprovedSkips []skips.Entry `json:"approved_skips"`
		Unresolved    []string
		Legs          []struct {
			ID, Kind, Class, Owner string
			Commands               []string `json:"command_lines"`
			Cases                  []string
		}
	}
	if err := strictjson.DecodeExtensible(raw, &tier, strictjson.DefaultLimits()); err != nil {
		return fullContract{}, err
	}
	if tier.Schema != "tetra.verify.test-tiers.v1" || tier.State != "complete" ||
		len(tier.Unresolved) != 0 || tier.Script != fullRepoGate || tier.Wrapper != fullWrapper ||
		tier.ApprovedSkips == nil {
		return fullContract{}, fmt.Errorf("invalid or incomplete tier inventory")
	}
	if err := skips.Validate(tier.ApprovedSkips); err != nil {
		return fullContract{}, err
	}
	wrapper, err := read(fullWrapper)
	if err != nil || tier.WrapperSHA != fmt.Sprintf("%x", sha256.Sum256(wrapper)) {
		return fullContract{}, fmt.Errorf("tier inventory does not bind %s", fullWrapper)
	}
	repoGate, err := read(fullRepoGate)
	if err != nil || tier.ScriptSHA != fmt.Sprintf("%x", sha256.Sum256(repoGate)) {
		return fullContract{}, fmt.Errorf("tier inventory does not bind %s", fullRepoGate)
	}
	if err := checkFullStepDeclarations(wrapper); err != nil {
		return fullContract{}, err
	}
	contract := fullContract{Schema: fullContractSchema, ApprovedCommit: approved, ApprovedTree: tree,
		Profile: testallplan.FullProfile, Platform: testallplan.FullPlatform,
		Obligations: testallplan.FullObligations(), VerifySkips: tier.ApprovedSkips,
	}
	for _, leg := range tier.Legs {
		switch leg.ID {
		case testallplan.FullProfile:
			if contract.Entrypoint != nil || leg.Kind != "command" || leg.Class != "separate" ||
				leg.Owner != fullWrapper ||
				!slices.Equal(leg.Commands, []string{"bash " + fullWrapper + " --full"}) {
				return fullContract{}, fmt.Errorf("invalid full tier entrypoint")
			}
			contract.Entrypoint = []string{"bash", fullWrapper, "--full"}
		case "merge.linux-native-validator":
			if contract.NativePending != nil || leg.Owner != fullRepoGate ||
				!slices.Equal(leg.Cases, verifyfull.NativeValidatorCases()) {
				return fullContract{}, fmt.Errorf("invalid native suite inventory")
			}
			contract.NativePending = []string{}
		}
	}
	if contract.Entrypoint == nil || contract.NativePending == nil {
		return fullContract{}, fmt.Errorf("tier inventory omits full or native validator leg")
	}
	if err := checkFullNativePending(repoGate, contract.NativePending); err != nil {
		return fullContract{}, err
	}
	contract.Revisions, contract.PackageDirs = fullContractInventory(manifest)
	contract.treeEntries = manifest.Entries
	revisions := make(map[string]fullRevision, len(contract.Revisions))
	for _, input := range contract.Revisions {
		if !utf8.ValidString(input.Path) || (input.Mode != "100644" && input.Mode != "100755") {
			return fullContract{}, fmt.Errorf("non-regular or non-UTF-8 approved input %q", input.Path)
		}
		revisions[input.Path] = input
	}
	for _, required := range fullRequiredInputs {
		if _, exists := revisions[required]; !exists {
			return fullContract{}, fmt.Errorf("missing approved input %s", required)
		}
	}
	return contract, nil
}

func checkFullStepDeclarations(wrapper []byte) error {
	known := map[string]int{"go test all packages": 2}
	for _, id := range append(testallplan.FullStepIDs(), testallplan.StabilizationStepIDs()...) {
		known[id] = 1
	}
	audit := answer.TestAllAuditStep
	auditStep := `run_step "` + audit + `" `
	auditMode := []string{
		`if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then`,
		`run_step "docs manifest diff" check_docs_manifest`,
		`run_step "docs verification" check_documentation`,
		`run_step "safety readiness evidence" check_safety_readiness`,
	}
	dispatch := []string{
		`if [[ -n "$shadow_capture_audit" ]]; then`,
		auditStep + "run_captured_audit",
		"else",
		auditStep + `go run ./tools/cmd/repo validate-ownership-audit --audit \`,
		answer.TestAllAuditPath + " --expected-status achieved",
		"fi",
	}
	lines := strings.Split(string(wrapper), "\n")
	for i := range lines {
		lines[i] = strings.TrimLeft(lines[i], " \t")
	}
	captureSetups, hasDispatch := 0, false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "start_shadow_capture" {
			captureSetups++
		}
		if line == dispatch[0] {
			end := i + len(dispatch)
			if known[audit] != 1 || captureSetups != 1 ||
				end > len(lines) || !slices.Equal(lines[i:end], dispatch) {
				return fmt.Errorf("unrecognized or duplicate captured audit dispatch")
			}
			if i < len(auditMode) || !slices.Equal(lines[i-len(auditMode):i], auditMode) {
				return fmt.Errorf("captured audit dispatch is outside the full/stabilization gate")
			}
			hasDispatch = true
			known[audit] = 0
			i = end - 1
			continue
		}
		if !strings.HasPrefix(line, "run_step ") && !strings.HasPrefix(line, "run_step\t") {
			continue
		}
		match := fullLiteralStep.FindStringSubmatch(line)
		if match == nil {
			return fmt.Errorf("unrecognized nonliteral test-all step declaration")
		}
		if known[match[1]] == 0 {
			return fmt.Errorf("unrecognized or duplicate test-all step %q", match[1])
		}
		known[match[1]]--
	}
	if captureSetups > 1 || (captureSetups == 1) != hasDispatch {
		return fmt.Errorf("approved wrapper must pair capture setup with the exact audit dispatch")
	}
	for _, name := range testallplan.FullStepIDs() {
		if known[name] != 0 {
			return fmt.Errorf("approved wrapper is missing full step %q", name)
		}
	}
	return nil
}

func checkFullNativePending(script []byte, expected []string) error {
	var actual []string
	for _, line := range strings.Split(string(script), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "--pending ") {
			continue
		}
		if !strings.HasPrefix(line, "--pending \"") {
			return fmt.Errorf("unrecognized native pending declaration")
		}
		name, _, ok := strings.Cut(strings.TrimPrefix(line, "--pending \""), "\"")
		if !ok || name == "" || slices.Contains(actual, name) {
			return fmt.Errorf("invalid native pending declaration")
		}
		actual = append(actual, name)
	}
	if !slices.Equal(actual, expected) {
		return fmt.Errorf("tier inventory does not match native pending declarations")
	}
	return nil
}

func buildFullPlan(
	ctx context.Context, root, head, attempt string, contract fullContract,
) (testallplan.Plan, error) {
	tree, manifest, err := fullCommitTree(ctx, root, head)
	if err != nil {
		return testallplan.Plan{}, err
	}
	revisions, dirs := fullContractInventory(manifest)
	seen := make(map[string]fullRevision, len(revisions))
	for _, input := range revisions {
		seen[input.Path] = input
	}
	for _, expected := range contract.Revisions {
		actual, exists := seen[expected.Path]
		if !exists {
			return testallplan.Plan{}, fmt.Errorf("missing approved %s input %q",
				expected.Role, expected.Path)
		}
		if actual != expected {
			return testallplan.Plan{}, fmt.Errorf("changed approved %s revision %q",
				expected.Role, expected.Path)
		}
		delete(seen, expected.Path)
	}
	for _, input := range revisions {
		if _, unknown := seen[input.Path]; unknown {
			return testallplan.Plan{}, fmt.Errorf("unknown %s input %q", input.Role, input.Path)
		}
	}
	if !slices.Equal(dirs, contract.PackageDirs) {
		return testallplan.Plan{}, fmt.Errorf("Go package directory inventory changed")
	}
	if err := checkFullGoDiscovery(ctx, root, contract.treeEntries, manifest.Entries); err != nil {
		return testallplan.Plan{}, err
	}
	raw, err := json.Marshal(contract)
	if err != nil {
		return testallplan.Plan{}, err
	}
	plan := testallplan.Plan{
		Schema: testallplan.SchemaV2,
		Identity: testallplan.Identity{
			CandidateSHA: head, CandidateTree: tree, AttemptID: attempt,
			Profile: contract.Profile, Mode: "full",
		},
		Platform:       contract.Platform,
		ContractSHA256: fmt.Sprintf("%x", sha256.Sum256(append(raw, '\n'))),
	}
	for _, obligation := range contract.Obligations {
		plan.RequiredSteps = append(plan.RequiredSteps, obligation.ID)
	}
	return plan, nil
}

func checkFullGoDiscovery(
	ctx context.Context, root string, expected, actual []verifyfull.TreeEntry,
) error {
	before, after := map[string]verifyfull.TreeEntry{}, map[string]verifyfull.TreeEntry{}
	for _, set := range []struct {
		items []verifyfull.TreeEntry
		byKey map[string]verifyfull.TreeEntry
	}{{expected, before}, {actual, after}} {
		for _, entry := range set.items {
			name := string(entry.Path)
			if strings.HasSuffix(name, ".go") && fullInputRole(name) == "" {
				set.byKey[name] = entry
			}
		}
	}
	for _, name := range treeDifferences(expected, actual) {
		old, existed := before[name]
		now, exists := after[name]
		if !existed && !exists {
			continue
		}
		if !exists || now.Mode != "100644" ||
			(existed && (old.Mode != now.Mode || !quickSourceInput(ctx, root, old, now))) ||
			(!existed && !quickSourceInput(ctx, root, now)) {
			return fmt.Errorf("changed Go discovery input %q needs approval", name)
		}
		if existed {
			beforePackage, err := fullGoPackage(ctx, root, name, old.OID)
			if err != nil {
				return err
			}
			afterPackage, err := fullGoPackage(ctx, root, name, now.OID)
			if err != nil {
				return err
			}
			if beforePackage != afterPackage {
				return fmt.Errorf("changed Go package clause %q needs approval", name)
			}
		}
	}
	return nil
}

func fullGoPackage(ctx context.Context, root, name, oid string) (string, error) {
	raw, err := gitRead(ctx, root, nil, "cat-file", "blob", oid)
	if err != nil {
		return "", err
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.PackageClauseOnly)
	if err != nil {
		return "", err
	}
	return file.Name.Name, nil
}

var fullRequiredInputs = []string{
	fullTierSource, fullWrapper, fullRepoGate, "scripts/dev/bootstrap.sh",
	"scripts/dev/selfhost.sh", "tetra-compiler/driver/target_matrix.t4",
	"tetra-compiler/driver/tests.t4", "tetra-compiler/driver/results.t4",
	"tools/internal/repocmd/validate-test-report/main.go",
	"tools/internal/repocmd/validate-test-report/source.go",
	"cli/internal/cmd/tetra_lsp_smoke.go", "compiler/driver/compiler_evidence_gates.go",
	"examples/cli/smoke/basic/hello.tetra", "go.work", "go.mod", "compiler/go.mod", "cli/go.mod",
	"tools/go.mod", "tools/internal/repocmd/validate-test-all-summary/main.go",
	"tools/internal/repocmd/validate-linux-native-targets/main.go",
	"scripts/dev/verify", "tools/native_docs/main.t4", "tools/native_docs/rules.entries",
	"tools/native_verify/main.t4", "tools/native_verify/tests.entries",
}

func fullContractInventory(manifest verifyfull.TreeManifest) ([]fullRevision, []string) {
	var revisions []fullRevision
	packages := make(map[string]bool)
	for _, entry := range manifest.Entries {
		name := string(entry.Path)
		role := fullInputRole(name)
		if role != "" {
			revisions = append(revisions, fullRevision{role, name, entry.Mode, entry.OID})
		}
		if strings.HasSuffix(name, ".go") && !strings.Contains("/"+name, "/testdata/") {
			packages[path.Dir(name)] = true
		}
	}
	dirs := make([]string, 0, len(packages))
	for dir := range packages {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	sort.Slice(revisions, func(i, j int) bool { return revisions[i].Path < revisions[j].Path })
	return revisions, dirs
}

func fullInputRole(name string) string {
	switch name {
	case fullTierSource:
		return "disposition"
	case "tools/internal/verify/testallplan/model.go", "tools/internal/verify/auditfacts/cmd/main.go":
		return "adapter"
	case fullWrapper, fullRepoGate, "scripts/dev/bootstrap.sh", "scripts/dev/selfhost.sh",
		"scripts/dev/verify", "scripts/ci/authority_lock_seed.py",
		"scripts/tools/test_todium_scope.sh", "cli/internal/cmd/tetra_lsp_smoke.go":
		return "adapter"
	case "docs/spec/core/current_supported_surface.md", "docs/spec/runtime/ownership_v1.md",
		"docs/spec/runtime/effects_capabilities_privacy_v1.md", "docs/generated/manifest.json",
		"docs/release/production/ownership_production_audit.md":
		return "fixture"
	case "compiler/driver/compiler_evidence_gates.go", "scripts/tools/test_knowledge_graph.py":
		return "oracle"
	}
	switch {
	case strings.HasPrefix(name, "scripts/ci/test-all/"),
		strings.HasPrefix(name, "tools/internal/repocmd/validate-test-all-summary/"),
		strings.HasPrefix(name, "tools/internal/repocmd/smoke-report-to-checklist/"),
		strings.HasPrefix(name, "tools/internal/repocmd/validate-wasi-smoke-report/"),
		strings.HasPrefix(name, "tools/internal/reportdecode/"),
		strings.HasPrefix(name, "internal/strictjson/"):
		return "adapter"
	case strings.HasPrefix(name, "tools/cmd/go-shard/"):
		return "discovery"
	case slices.Contains([]string{"go.work", "go.work.sum", "go.mod", "go.sum"}, path.Base(name)):
		return "discovery"
	case strings.HasPrefix(name, "tools/cmd/validate-"),
		strings.HasPrefix(name, "tools/internal/repocmd/validate-test-report/"),
		slices.Contains([]string{"tetra-compiler/driver/tests.t4", "tetra-compiler/driver/results.t4",
			"tetra-compiler/driver/case_host.t4", "tetra-compiler/driver/sources.t4",
			"tetra-compiler/runtime/cases.t4", "tetra-compiler/runtime/pattern.t4",
			"tetra-compiler/ir/suite.t4"}, name),
		strings.HasPrefix(name, "tools/internal/repocmd/validate-linux-native-targets/"),
		strings.HasPrefix(name, "tools/internal/repocmd/validate-ownership-audit/"),
		strings.HasPrefix(name, "tetra-compiler/driver/target_"),
		strings.HasPrefix(name, "tools/internal/repocmd/verify-docs/"),
		strings.HasPrefix(name, "tools/native_docs/"),
		strings.HasPrefix(name, "tools/native_verify/"),
		strings.HasPrefix(name, "tools/validators/"),
		strings.HasPrefix(name, "tools/knowledge_graph/"),
		strings.HasPrefix(name, "compiler/driver/abisuite/"),
		strings.HasPrefix(name, "compiler/tests/testkit/"),
		strings.HasSuffix(name, "_test.go"):
		return "oracle"
	case strings.Contains("/"+name, "/testdata/"),
		(strings.HasPrefix(name, "lib/") || strings.HasPrefix(name, "packages/")) &&
			(strings.HasSuffix(name, ".t4") || strings.HasSuffix(name, ".tetra")),
		strings.HasPrefix(name, "compiler/tests/"),
		strings.HasPrefix(name, "examples/"), strings.HasPrefix(name, "docs/benchmarks/"):
		return "fixture"
	}
	return ""
}
