package lower

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

const asyncScalarPlanFixtureV4 = `
enum AsyncErr:
    case failed

struct Box<T>:
    value: T

async func maybe_score(seed: Int) -> Int?:
    if seed == 0:
        return none
    return seed + 1

async func boxed_score(seed: Int) -> Box<Int?>:
    let score: Int? = await maybe_score(seed)
    return Box<Int?>(value: score)

async func throwing_score(seed: Int) -> Int? throws AsyncErr:
    if seed < 0:
        throw AsyncErr.failed
    return await maybe_score(seed)

async func tried(seed: Int) -> Int throws AsyncErr:
    let score: Int? = try await throwing_score(seed)
    return 1

func main() -> Int:
    return 0
`

func asyncScalarPlanCertificateV4(
	t *testing.T,
	functionID string,
) semantics.AsyncScalarOutcomeCertificateV4 {
	t.Helper()
	prog, err := frontend.Parse([]byte(asyncScalarPlanFixtureV4))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	certificate, err := semantics.BuildAsyncScalarOutcomeCertificateV4(checked, functionID)
	if err != nil {
		t.Fatalf("%s: certificate: %v", functionID, err)
	}
	return certificate
}

func asyncScalarPlanPathNamesV4(plan AsyncScalarOutcomePlanV4) []string {
	names := make([]string, 0, len(plan.Paths))
	for _, path := range plan.Paths {
		names = append(names, path.Side+":"+path.Name)
	}
	return names
}

func asyncScalarPlanStepKindsV4(path AsyncScalarOutcomePathV4) string {
	kinds := make([]string, 0, len(path.Steps))
	for _, step := range path.Steps {
		label := string(step.Kind)
		if step.Carrier != "" {
			label += "@" + step.Carrier + "." + step.Path
		}
		kinds = append(kinds, label)
	}
	return strings.Join(kinds, " ")
}

func cloneAsyncScalarPlanV4(plan AsyncScalarOutcomePlanV4) AsyncScalarOutcomePlanV4 {
	clone := plan
	clone.Paths = make([]AsyncScalarOutcomePathV4, len(plan.Paths))
	for index, path := range plan.Paths {
		clone.Paths[index] = path
		clone.Paths[index].Steps = append([]AsyncScalarOutcomeStepV4{}, path.Steps...)
	}
	return clone
}

func asyncScalarFindPathV4(
	t *testing.T,
	plan AsyncScalarOutcomePlanV4,
	name string,
) int {
	t.Helper()
	for index, path := range plan.Paths {
		if path.Name == name {
			return index
		}
	}
	t.Fatalf("path %q missing", name)
	return -1
}

func TestAsyncScalarOutcomeV4PlanTerminalExclusivity(t *testing.T) {
	throwingPaths := []string{
		"producer:success", "producer:source_failed", "producer:construction_failed",
		"producer:cancel_before_publication", "producer:cancel_after_success_commit",
		"producer:cancel_after_failure_commit", "consumer:join_success",
		"consumer:join_failed", "consumer:join_cancelled", "consumer:unobserved",
	}
	plainPaths := []string{
		"producer:success", "producer:construction_failed",
		"producer:cancel_before_publication", "producer:cancel_after_success_commit",
		"consumer:join_success", "consumer:join_cancelled", "consumer:unobserved",
	}
	cases := []struct {
		function string
		paths    []string
	}{
		{function: "boxed_score", paths: plainPaths},
		{function: "throwing_score", paths: throwingPaths},
		{function: "tried", paths: throwingPaths},
	}
	plans := map[string]AsyncScalarOutcomePlanV4{}
	certificates := map[string]semantics.AsyncScalarOutcomeCertificateV4{}
	for _, tc := range cases {
		certificate := asyncScalarPlanCertificateV4(t, tc.function)
		plan, err := PlanAsyncScalarOutcomeV4(certificate)
		if err != nil {
			t.Fatalf("%s: plan: %v", tc.function, err)
		}
		if err := ValidateAsyncScalarOutcomePlanV4(certificate, plan); err != nil {
			t.Fatalf("%s: validate: %v", tc.function, err)
		}
		if got := asyncScalarPlanPathNamesV4(plan); strings.Join(got, ",") !=
			strings.Join(tc.paths, ",") {
			t.Fatalf("%s: paths %v, want %v", tc.function, got, tc.paths)
		}
		if plan.Status != "UNSELECTED_CONTRACT" || plan.Selection != "NONE" ||
			plan.CertificateDigest != certificate.Digest || plan.Digest == "" {
			t.Fatalf("%s: plan header %#v", tc.function, plan)
		}
		plans[tc.function] = plan
		certificates[tc.function] = certificate
	}

	throwing := plans["throwing_score"]
	want := map[string]string{
		"success": "claim_winner exclude_readers " +
			"write_carrier_field@result.$.some write_carrier_field@result.$.tag " +
			"write_candidate_header commit_outcome release_retained_entries release_frame",
		"source_failed": "claim_winner exclude_readers " +
			"write_carrier_field@error.$ write_candidate_header commit_outcome " +
			"release_retained_entries release_frame",
		"construction_failed": "claim_winner exclude_readers " +
			"write_carrier_field@result.$.some write_carrier_field@result.$.tag " +
			"unwind_carrier_field@result.$.tag unwind_carrier_field@result.$.some " +
			"write_candidate_header commit_outcome release_retained_entries release_frame",
		"cancel_before_publication": "claim_winner exclude_readers " +
			"write_candidate_header commit_outcome release_retained_entries release_frame",
		"cancel_after_failure_commit": "claim_winner exclude_readers " +
			"write_carrier_field@error.$ write_candidate_header commit_outcome " +
			"cancel_ignored release_retained_entries release_frame",
		"join_failed": "claim_winner exclude_readers " +
			"read_carrier_field@error.$ commit_carrier_move@error. " +
			"release_retained_entries release_result_envelope",
		"join_cancelled": "claim_winner exclude_readers " +
			"release_retained_entries release_result_envelope",
	}
	for name, steps := range want {
		path := throwing.Paths[asyncScalarFindPathV4(t, throwing, name)]
		if got := asyncScalarPlanStepKindsV4(path); got != steps {
			t.Fatalf("%s steps:\n got %s\nwant %s", name, got, steps)
		}
	}
	errorLayout := certificates["throwing_score"].Error
	if errorLayout == nil || errorLayout.Fields[0].Path != "$" {
		t.Fatalf("error carrier layout %#v", errorLayout)
	}
	for _, path := range throwing.Paths {
		for _, step := range path.Steps {
			if step.Births != 0 || step.Release != "none" {
				t.Fatalf("%s: scalar step births or releases: %#v", path.Name, step)
			}
		}
	}

	type mutation struct {
		family string
		name   string
		apply  func(*AsyncScalarOutcomePlanV4)
	}
	step := func(name string, index int, apply func(*AsyncScalarOutcomeStepV4)) func(
		*AsyncScalarOutcomePlanV4,
	) {
		return func(plan *AsyncScalarOutcomePlanV4) {
			path := asyncScalarFindPathV4(t, *plan, name)
			steps := plan.Paths[path].Steps
			if index < 0 {
				index += len(steps)
			}
			apply(&steps[index])
		}
	}
	reorder := func(name string, left, right int) func(*AsyncScalarOutcomePlanV4) {
		return func(plan *AsyncScalarOutcomePlanV4) {
			steps := plan.Paths[asyncScalarFindPathV4(t, *plan, name)].Steps
			if left < 0 {
				left += len(steps)
			}
			if right < 0 {
				right += len(steps)
			}
			steps[left], steps[right] = steps[right], steps[left]
		}
	}
	insert := func(name string, at int, added AsyncScalarOutcomeStepV4) func(
		*AsyncScalarOutcomePlanV4,
	) {
		return func(plan *AsyncScalarOutcomePlanV4) {
			index := asyncScalarFindPathV4(t, *plan, name)
			steps := plan.Paths[index].Steps
			if at < 0 {
				at += len(steps)
			}
			out := append([]AsyncScalarOutcomeStepV4{}, steps[:at]...)
			out = append(out, added)
			plan.Paths[index].Steps = append(out, steps[at:]...)
		}
	}
	remove := func(name string, at int) func(*AsyncScalarOutcomePlanV4) {
		return func(plan *AsyncScalarOutcomePlanV4) {
			index := asyncScalarFindPathV4(t, *plan, name)
			steps := plan.Paths[index].Steps
			if at < 0 {
				at += len(steps)
			}
			out := append([]AsyncScalarOutcomeStepV4{}, steps[:at]...)
			plan.Paths[index].Steps = append(out, steps[at+1:]...)
		}
	}
	errorWrite := AsyncScalarOutcomeStepV4{
		Kind: AsyncScalarStepWriteFieldV4, Carrier: "error", Path: "$",
		Role: runtimeabi.AsyncScalarFieldOrdinalV4, Release: "none",
	}
	resultWrite := AsyncScalarOutcomeStepV4{
		Kind: AsyncScalarStepWriteFieldV4, Carrier: "result", Path: "$.some",
		Role: runtimeabi.AsyncScalarFieldIntV4, Release: "none",
	}
	mutations := []mutation{
		{"header", "schema", func(p *AsyncScalarOutcomePlanV4) { p.Schema += "x" }},
		{"header", "status", func(p *AsyncScalarOutcomePlanV4) { p.Status = "SELECTED" }},
		{"header", "selection", func(p *AsyncScalarOutcomePlanV4) { p.Selection = "v4" }},
		{"header", "function", func(p *AsyncScalarOutcomePlanV4) { p.FunctionID = "tried" }},
		{"header", "certificate", func(p *AsyncScalarOutcomePlanV4) {
			p.CertificateDigest = "async-scalar-outcome-cert:sha256:00"
		}},
		{"digest", "digest", func(p *AsyncScalarOutcomePlanV4) { p.Digest += "0" }},
		{"digest", "empty_digest", func(p *AsyncScalarOutcomePlanV4) { p.Digest = "" }},
		{"paths", "drop_source_failed", func(p *AsyncScalarOutcomePlanV4) {
			index := asyncScalarFindPathV4(t, *p, "source_failed")
			p.Paths = append(p.Paths[:index:index], p.Paths[index+1:]...)
		}},
		{"paths", "drop_join_failed", func(p *AsyncScalarOutcomePlanV4) {
			index := asyncScalarFindPathV4(t, *p, "join_failed")
			p.Paths = append(p.Paths[:index:index], p.Paths[index+1:]...)
		}},
		{"paths", "duplicate_success", func(p *AsyncScalarOutcomePlanV4) {
			p.Paths = append(p.Paths, p.Paths[0])
		}},
		{"paths", "rename_path", func(p *AsyncScalarOutcomePlanV4) {
			p.Paths[0].Name = "won"
		}},
		{"paths", "side", func(p *AsyncScalarOutcomePlanV4) {
			p.Paths[0].Side = asyncScalarPlanSideConsumerV4
		}},
		{"paths", "unknown_side", func(p *AsyncScalarOutcomePlanV4) { p.Paths[0].Side = "x" }},
		{"claim", "no_claim", remove("success", 0)},
		{"claim", "second_claim", insert("success", 2,
			asyncScalarStepV4(AsyncScalarStepClaimWinnerV4))},
		{"claim", "readers_first", reorder("success", 0, 1)},
		{"claim", "release_before_claim", reorder("join_success", 0, -2)},
		{"release", "frame_not_last", reorder("success", -1, -2)},
		{"release", "frame_on_consumer", step("join_success", -1,
			func(s *AsyncScalarOutcomeStepV4) { s.Kind = AsyncScalarStepReleaseFrameV4 })},
		{"release", "envelope_on_producer", step("success", -1,
			func(s *AsyncScalarOutcomeStepV4) { s.Kind = AsyncScalarStepReleaseEnvelopeV4 })},
		{"release", "frame_twice", insert("success", -1,
			asyncScalarStepV4(AsyncScalarStepReleaseFrameV4))},
		{"release", "write_after_release", insert("success", -1, resultWrite)},
		{"release", "carrier_release", step("success", 2,
			func(s *AsyncScalarOutcomeStepV4) { s.Release = "drop" })},
		{"release", "birth", step("success", 2,
			func(s *AsyncScalarOutcomeStepV4) { s.Births = 1 })},
		{"exclusivity", "success_writes_error", insert("success", 2, errorWrite)},
		{"exclusivity", "failure_writes_result", insert("source_failed", 2, resultWrite)},
		{"exclusivity", "cancel_writes_result", insert("cancel_before_publication", 2,
			resultWrite)},
		{"exclusivity", "cancel_after_writes_error", insert("cancel_after_success_commit",
			2, errorWrite)},
		{"exclusivity", "join_cancelled_reads", insert("join_cancelled", 2,
			AsyncScalarOutcomeStepV4{
				Kind: AsyncScalarStepReadFieldV4, Carrier: "result", Path: "$.some",
				Role: runtimeabi.AsyncScalarFieldIntV4, Release: "none",
			})},
		{"exclusivity", "unobserved_moves", insert("unobserved", 2,
			AsyncScalarOutcomeStepV4{
				Kind: AsyncScalarStepCommitMoveV4, Carrier: "result", Release: "none",
			})},
		{"exclusivity", "success_carrier_label", func(p *AsyncScalarOutcomePlanV4) {
			p.Paths[asyncScalarFindPathV4(t, *p, "success")].Carrier = "error"
		}},
		{"exclusivity", "join_failed_carrier", step("join_failed", 2,
			func(s *AsyncScalarOutcomeStepV4) { s.Carrier = "result" })},
		{"field", "offset", step("success", 3,
			func(s *AsyncScalarOutcomeStepV4) { s.Offset = 4 })},
		{"field", "role", step("success", 3,
			func(s *AsyncScalarOutcomeStepV4) {
				s.Role = runtimeabi.AsyncScalarFieldIntV4
			})},
		{"field", "path", step("success", 2,
			func(s *AsyncScalarOutcomeStepV4) { s.Path = "$.value" })},
		{"field", "missing_tag", remove("success", 3)},
		{"field", "field_order", reorder("success", 2, 3)},
		{"field", "read_offset", step("join_success", 3,
			func(s *AsyncScalarOutcomeStepV4) { s.Offset = 16 })},
		{"unwind", "missing_unwind", remove("construction_failed", 5)},
		{"unwind", "unwind_order", reorder("construction_failed", 4, 5)},
		{"unwind", "unwind_on_success", insert("success", 4, AsyncScalarOutcomeStepV4{
			Kind: AsyncScalarStepUnwindFieldV4, Carrier: "result", Path: "$.tag",
			Offset: 8, Role: runtimeabi.AsyncScalarFieldTagV4, Release: "none",
		})},
		{"unwind", "construction_carrier", func(p *AsyncScalarOutcomePlanV4) {
			p.Paths[asyncScalarFindPathV4(t, *p, "construction_failed")].Carrier = "result"
		}},
		{"commit", "no_commit", remove("success", -3)},
		{"commit", "double_commit", insert("success", -2,
			AsyncScalarOutcomeStepV4{
				Kind: AsyncScalarStepCommitOutcomeV4, Release: "none",
				Outcome: runtimeabi.AsyncScalarOutcomeSuccessV4,
			})},
		{"commit", "commit_before_header", reorder("success", -3, -4)},
		{"commit", "header_outcome", step("success", -4,
			func(s *AsyncScalarOutcomeStepV4) {
				s.Outcome = runtimeabi.AsyncScalarOutcomeCancelledV4
			})},
		{"commit", "relabel_commit", step("source_failed", -3,
			func(s *AsyncScalarOutcomeStepV4) {
				s.Outcome = runtimeabi.AsyncScalarOutcomeSuccessV4
			})},
		{"commit", "path_outcome", func(p *AsyncScalarOutcomePlanV4) {
			p.Paths[asyncScalarFindPathV4(t, *p, "success")].Outcome =
				runtimeabi.AsyncScalarOutcomeCancelledV4
		}},
		{"commit", "consumer_commit", insert("join_success", 2,
			AsyncScalarOutcomeStepV4{
				Kind: AsyncScalarStepCommitOutcomeV4, Release: "none",
				Outcome: runtimeabi.AsyncScalarOutcomeSuccessV4,
			})},
		{"cancel", "cancel_relabels", step("cancel_after_success_commit", -3,
			func(s *AsyncScalarOutcomeStepV4) {
				s.Outcome = runtimeabi.AsyncScalarOutcomeCancelledV4
			})},
		{"cancel", "cancel_before_commit", reorder("cancel_after_success_commit", -3, -4)},
		{"cancel", "cancel_dropped", remove("cancel_after_failure_commit", -3)},
		{"cancel", "unknown_step", step("cancel_after_success_commit", -3,
			func(s *AsyncScalarOutcomeStepV4) { s.Kind = "cancel_overwrite" })},
	}
	certificate := certificates["throwing_score"]
	counts := map[string][2]int{}
	rebuildOnly := []string{}
	for _, m := range mutations {
		mutated := cloneAsyncScalarPlanV4(throwing)
		m.apply(&mutated)
		if m.family != "digest" {
			digest, err := asyncScalarOutcomePlanDigestV4(mutated)
			if err != nil {
				t.Fatal(err)
			}
			mutated.Digest = digest
		}
		count := counts[m.family]
		count[1]++
		if err := ValidateAsyncScalarOutcomePlanV4(certificate, mutated); err != nil {
			count[0]++
			if strings.Contains(err.Error(), "does not match the certificate") {
				rebuildOnly = append(rebuildOnly, m.family+"/"+m.name)
			}
		} else {
			t.Errorf("%s/%s: mutation accepted", m.family, m.name)
		}
		counts[m.family] = count
	}
	if err := ValidateAsyncScalarOutcomePlanV4(certificate, throwing); err != nil {
		t.Fatalf("original plan rejected after mutations: %v", err)
	}
	if err := ValidateAsyncScalarOutcomePlanV4(certificates["tried"], throwing); err == nil {
		t.Fatal("a plan validated against another certificate")
	}
	plain := plans["boxed_score"]
	if err := ValidateAsyncScalarOutcomePlanV4(certificate, plain); err == nil {
		t.Fatal("a nonthrowing plan validated against a throwing certificate")
	}
	selected := certificate
	selected.Selection = "v4"
	if _, err := PlanAsyncScalarOutcomeV4(selected); err == nil {
		t.Fatal("a selected certificate was planned")
	}
	families := make([]string, 0, len(counts))
	total := 0
	for family, count := range counts {
		families = append(families, family)
		total += count[0]
	}
	sort.Strings(families)
	for _, family := range families {
		t.Logf("mutation family %s: %d/%d rejected", family, counts[family][0],
			counts[family][1])
	}
	t.Logf("plan mutations rejected: %d/%d", total, len(mutations))
	t.Logf("rejected only by the exact rebuild: %d %v", len(rebuildOnly), rebuildOnly)
}

func TestAsyncScalarOutcomeV4HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/internal/runtimeabi/async_scalar_outcome_v4.go": true,
		"compiler/internal/semantics/async_scalar_outcome_v4.go":  true,
		"compiler/internal/lower/async_scalar_outcome_v4.go":      true,
	}
	names := map[string]bool{}
	for path := range owned {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, path), nil,
			parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil && decl.Name.IsExported() {
					names[decl.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Name.IsExported() {
							names[spec.Name.Name] = true
						}
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							if name.IsExported() {
								names[name.Name] = true
							}
						}
					}
				}
			}
		}
	}
	if len(names) < 40 {
		t.Fatalf("only %d exported names were collected", len(names))
	}
	scanned := 0
	for _, dir := range []string{"compiler", "cli", "tools", "internal", "runtime"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				name := entry.Name()
				if strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if owned[filepath.ToSlash(rel)] {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++
			if !strings.Contains(string(raw), "AsyncScalar") {
				return nil
			}
			for name := range names {
				if strings.Contains(string(raw), name) {
					t.Errorf("%s references %s outside the owned contract files", rel, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 1000 {
		t.Fatalf("only %d production files were scanned", scanned)
	}
	t.Logf("scanned %d production files for %d exported names", scanned, len(names))
}
