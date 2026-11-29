package lower

import (
	"encoding/json"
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
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

var asyncCollectionPlanConsumersV4 = map[string][]string{
	"compiler_async_slice_lane_memory_pack/lib/async_slice_lanes.tetra": {
		"sum_i32_local", "sum_i32_throw_local", "score_bool_local", "sum_u16_local",
		"sum_box_i32_local",
	},
	"compiler_async_slice_shape_pack/lib/async_slice_shapes.tetra": {
		"sum_optional_local", "sum_optional_throw_local", "sum_generic_local",
		"sum_generic_throw_local", "sum_box_local", "sum_box_throw_local",
		"sum_route_local", "sum_route_throw_local",
	},
}

type asyncCollectionPlanCaseV4 struct {
	name        string
	certificate semantics.AsyncCollectionCarrierCertificateV4
	plan        AsyncCollectionCarrierPlanV4
}

func asyncCollectionPlanCasesV4(t *testing.T) []asyncCollectionPlanCaseV4 {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	files := make([]string, 0, len(asyncCollectionPlanConsumersV4))
	for file := range asyncCollectionPlanConsumersV4 {
		files = append(files, file)
	}
	sort.Strings(files)
	cases := []asyncCollectionPlanCaseV4{}
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(root, "examples/microservices", file))
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw) + "\nfunc main() -> Int\nuses alloc, mem:\n    return fallback()\n"
		parsed, err := frontend.ParseFile([]byte(source), file)
		if err != nil {
			t.Fatalf("%s: parse: %v", file, err)
		}
		checked, err := semantics.CheckWorldOpt(&module.World{
			EntryModule: parsed.Module,
			Files:       []*frontend.FileAST{parsed},
			ByModule:    map[string]*frontend.FileAST{parsed.Module: parsed},
		}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
		if err != nil {
			t.Fatalf("%s: check: %v", file, err)
		}
		for _, name := range asyncCollectionPlanConsumersV4[file] {
			id := ""
			for candidate := range checked.FuncSigs {
				if candidate == name || strings.HasSuffix(candidate, "."+name) {
					id = candidate
				}
			}
			certificate, err := semantics.BuildAsyncCollectionCarrierCertificateV4(checked, id)
			if err != nil {
				t.Fatalf("%s: certificate: %v", name, err)
			}
			if err := semantics.ValidateAsyncCollectionCarrierCertificateV4(
				checked, certificate); err != nil {
				t.Fatalf("%s: certificate validate: %v", name, err)
			}
			plan, err := PlanAsyncCollectionCarrierV4(certificate)
			if err != nil {
				t.Fatalf("%s: plan: %v", name, err)
			}
			if err := ValidateAsyncCollectionCarrierPlanV4(certificate, plan); err != nil {
				t.Fatalf("%s: plan validate: %v", name, err)
			}
			cases = append(cases, asyncCollectionPlanCaseV4{name, certificate, plan})
		}
	}
	if len(cases) != 13 {
		t.Fatalf("planned %d consumers, want 13", len(cases))
	}
	return cases
}

func cloneAsyncCollectionPlanV4(
	t *testing.T,
	plan AsyncCollectionCarrierPlanV4,
) AsyncCollectionCarrierPlanV4 {
	t.Helper()
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var clone AsyncCollectionCarrierPlanV4
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}

func asyncCollectionPathV4(
	t *testing.T,
	site AsyncCollectionPlanSiteV4,
	name string,
) (int, AsyncCollectionPlanPathV4) {
	t.Helper()
	for index, path := range site.Paths {
		if path.Name == name {
			return index, path
		}
	}
	t.Fatalf("%s: path %q missing", site.NodeID, name)
	return -1, AsyncCollectionPlanPathV4{}
}

func asyncCollectionCountV4(
	path AsyncCollectionPlanPathV4,
	resource string,
) (moves, releases, births int) {
	for _, step := range path.Steps {
		births += step.Births
		if step.Resource == resource {
			moves += step.Moves
			releases += step.Releases
		}
	}
	return moves, releases, births
}

func TestAsyncCollectionCarrierV4PlanMovesOneToken(t *testing.T) {
	want := map[string]string{
		"sum_i32_local": "token:result", "sum_i32_throw_local": "token:result",
		"score_bool_local": "lease:0", "sum_u16_local": "token:result",
		"sum_box_i32_local": "token:result",
	}
	moved := 0
	for _, tc := range asyncCollectionPlanCasesV4(t) {
		if len(tc.plan.Sites) != 1 {
			t.Fatalf("%s sites = %d", tc.name, len(tc.plan.Sites))
		}
		site := tc.plan.Sites[0]
		expected, ok := want[tc.name]
		if !ok {
			// A set-9 Task moves its one consumed token through the child.
			expected = "token:0"
			if len(site.Tokens) != 1 || site.Tokens[0] != expected || len(site.Leases) != 0 {
				t.Fatalf("%s tokens = %v leases = %v", tc.name, site.Tokens, site.Leases)
			}
		}
		if site.ResultResource != expected {
			t.Fatalf("%s result resource = %q, want %q", tc.name, site.ResultResource,
				expected)
		}
		for _, path := range site.Paths {
			joins := 0
			for _, step := range path.Steps {
				if step.Births != 0 {
					t.Fatalf("%s %s births at %s", tc.name, path.Name, step.Kind)
				}
				if step.Kind == AsyncCollectionStepCommitMoveV4 {
					joins++
					if step.Resource != site.ResultResource || step.Moves != 1 {
						t.Fatalf("%s %s join moves %#v", tc.name, path.Name, step)
					}
				}
			}
			if (path.Name == "success") != (joins == 1) || joins > 1 {
				t.Fatalf("%s %s joins %d results", tc.name, path.Name, joins)
			}
		}
		_, success := asyncCollectionPathV4(t, site, "success")
		moves, releases, _ := asyncCollectionCountV4(success, site.ResultResource)
		wantMoves := 1
		if expected == "token:0" {
			wantMoves = 2 // caller to child, then child to caller: one token
		}
		if moves != wantMoves || releases != 1 {
			t.Fatalf("%s success moves %d releases %d of %s", tc.name, moves, releases,
				site.ResultResource)
		}
		moved++
	}
	t.Logf("%d consumer plans move exactly one result resource with zero births", moved)
}

func TestAsyncCollectionCarrierV4PlanReleasesLeaseOnce(t *testing.T) {
	cases := asyncCollectionPlanCasesV4(t)
	checkedPaths := 0
	for _, tc := range cases {
		site := tc.plan.Sites[0]
		names := []string{}
		for _, path := range site.Paths {
			names = append(names, path.Name)
		}
		wantNames := []string{"success", "construction_failed", "cancelled_before_candidate",
			"cancelled_after_candidate", "unobserved_drop", "unwind"}
		if site.Throwing {
			wantNames = append([]string{"success", "source_failed"}, wantNames[1:]...)
		}
		if strings.Join(names, ",") != strings.Join(wantNames, ",") {
			t.Fatalf("%s paths = %v, want %v", tc.name, names, wantNames)
		}
		resources := append(append([]string{}, site.Leases...), site.Tokens...)
		if site.ResultResource == "token:result" {
			resources = append(resources, site.ResultResource)
		}
		for _, path := range site.Paths {
			for _, resource := range resources {
				_, releases, _ := asyncCollectionCountV4(path, resource)
				want := 1
				if resource == "token:result" &&
					(path.Name == "source_failed" || path.Name == "construction_failed" ||
						path.Name == "cancelled_before_candidate") {
					want = 0 // no candidate exists to own a result token
				}
				if releases != want {
					t.Fatalf("%s %s releases %s %d times", tc.name, path.Name, resource,
						releases)
				}
			}
			checkedPaths++
		}
	}

	var flags asyncCollectionPlanCaseV4
	for _, tc := range cases {
		if tc.name == "score_bool_local" {
			flags = tc
		}
	}
	site := flags.plan.Sites[0]
	if site.ResultKind != "borrowed_slice_bool" || len(site.Tokens) != 0 ||
		strings.Join(site.Leases, ",") != "lease:0" {
		t.Fatalf("borrowed []bool site = %#v", site)
	}
	for _, path := range site.Paths {
		ends := 0
		for _, step := range path.Steps {
			if step.Kind == AsyncCollectionStepEndLeaseV4 && step.Resource == "lease:0" {
				ends++
				if step.Side != AsyncCollectionSideCallerV4 {
					t.Fatalf("%s: the child ends the parent lease", path.Name)
				}
			}
			if step.Kind == AsyncCollectionStepDropViewV4 && step.Releases != 0 {
				t.Fatalf("%s: a dropped view releases the lease", path.Name)
			}
			if step.Kind == AsyncCollectionStepDropTokenV4 ||
				step.Kind == AsyncCollectionStepReleaseResultV4 {
				t.Fatalf("%s: a borrowed []bool has a token step", path.Name)
			}
		}
		if ends != 1 {
			t.Fatalf("%s ends the []bool lease %d times", path.Name, ends)
		}
	}

	type mutation func(*AsyncCollectionCarrierPlanV4)
	at := func(plan *AsyncCollectionCarrierPlanV4, name string) *AsyncCollectionPlanPathV4 {
		index, _ := asyncCollectionPathV4(t, plan.Sites[0], name)
		return &plan.Sites[0].Paths[index]
	}
	find := func(path *AsyncCollectionPlanPathV4, kind AsyncCollectionStepKindV4) int {
		for index, step := range path.Steps {
			if step.Kind == kind {
				return index
			}
		}
		t.Fatalf("%s has no %s", path.Name, kind)
		return -1
	}
	remove := func(path *AsyncCollectionPlanPathV4, index int) {
		path.Steps = append(path.Steps[:index:index], path.Steps[index+1:]...)
	}
	mutations := map[string]mutation{
		"schema":    func(p *AsyncCollectionCarrierPlanV4) { p.Schema += "x" },
		"status":    func(p *AsyncCollectionCarrierPlanV4) { p.Status = "SELECTED" },
		"selection": func(p *AsyncCollectionCarrierPlanV4) { p.Selection = "V4" },
		"contract":  func(p *AsyncCollectionCarrierPlanV4) { p.CarrierContract = "x" },
		"cert":      func(p *AsyncCollectionCarrierPlanV4) { p.CertificateDigest = "x" },
		"function":  func(p *AsyncCollectionCarrierPlanV4) { p.FunctionID += "x" },
		"digest":    func(p *AsyncCollectionCarrierPlanV4) { p.Digest = "x" },
		"site_dropped": func(p *AsyncCollectionCarrierPlanV4) {
			p.Sites = nil
		},
		"path_dropped": func(p *AsyncCollectionCarrierPlanV4) {
			p.Sites[0].Paths = p.Sites[0].Paths[1:]
		},
		"result_resource": func(p *AsyncCollectionCarrierPlanV4) {
			p.Sites[0].ResultResource = "token:result"
		},
		"birth": func(p *AsyncCollectionCarrierPlanV4) {
			at(p, "success").Steps[0].Births = 1
		},
		"double_end": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			path.Steps = append(path.Steps, path.Steps[find(path, AsyncCollectionStepEndLeaseV4)])
		},
		"missing_end": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unobserved_drop")
			remove(path, find(path, AsyncCollectionStepEndLeaseV4))
		},
		"missing_end_unwind": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			remove(path, find(path, AsyncCollectionStepEndLeaseV4))
		},
		"missing_end_failure": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "construction_failed")
			remove(path, find(path, AsyncCollectionStepEndLeaseV4))
		},
		"missing_end_cancel_before": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_before_candidate")
			remove(path, find(path, AsyncCollectionStepEndLeaseV4))
		},
		"missing_end_cancel_after": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_after_candidate")
			remove(path, find(path, AsyncCollectionStepEndLeaseV4))
		},
		"view_drop_releases": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_after_candidate")
			path.Steps[find(path, AsyncCollectionStepDropViewV4)].Releases = 1
		},
		"child_ends_lease": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			path.Steps[find(path, AsyncCollectionStepEndLeaseV4)].Side =
				AsyncCollectionSideChildV4
		},
		"relabel_success": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "construction_failed")
			path.Steps[find(path, AsyncCollectionStepCommitV4)].Outcome =
				AsyncCollectionOutcomeSuccessV4
		},
		"outcome_not_last": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			index := find(path, AsyncCollectionStepCommitV4)
			path.Steps[index-1], path.Steps[index] = path.Steps[index], path.Steps[index-1]
		},
		"double_commit": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			index := find(path, AsyncCollectionStepCommitV4)
			path.Steps = append(path.Steps[:index+1:index+1], path.Steps[index:]...)
		},
		"cancel_before_publishes": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_before_candidate")
			step := AsyncCollectionPlanStepV4{Side: AsyncCollectionSideChildV4,
				Kind: AsyncCollectionStepCommitV4, Outcome: AsyncCollectionOutcomeCancelledV4}
			path.Steps = append([]AsyncCollectionPlanStepV4{path.Steps[0], step},
				path.Steps[1:]...)
		},
		"join_moves_twice": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			index := find(path, AsyncCollectionStepCommitMoveV4)
			path.Steps = append(path.Steps[:index+1:index+1], path.Steps[index:]...)
		},
		"join_on_failure": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "construction_failed")
			path.Steps[find(path, AsyncCollectionStepReadFailureV4)].Kind =
				AsyncCollectionStepCommitMoveV4
		},
		"child_after_claim": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			path.Steps = append(path.Steps[:len(path.Steps)-1:len(path.Steps)-1],
				AsyncCollectionPlanStepV4{Side: AsyncCollectionSideChildV4,
					Kind: AsyncCollectionStepZeroSpanV4},
				path.Steps[len(path.Steps)-1])
		},
		"after_frame": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			path.Steps = append(path.Steps, AsyncCollectionPlanStepV4{
				Side: AsyncCollectionSideCallerV4, Kind: AsyncCollectionStepClaimChildrenV4})
		},
		"frame_dropped": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			remove(path, find(path, AsyncCollectionStepReleaseFrameV4))
		},
		"unknown_resource": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			path.Steps[find(path, AsyncCollectionStepEndLeaseV4)].Resource = "lease:9"
		},
		"unknown_kind": func(p *AsyncCollectionCarrierPlanV4) {
			at(p, "success").Steps[0].Kind = "emit_code"
		},
		"lend_moves": func(p *AsyncCollectionCarrierPlanV4) {
			at(p, "success").Steps[0].Moves = 1
		},
	}
	tokenMutations := map[string]mutation{
		"token_double_release": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			index := find(path, AsyncCollectionStepReleaseResultV4)
			path.Steps = append(path.Steps[:index+1:index+1], path.Steps[index:]...)
		},
		"token_leaked_cancel": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_after_candidate")
			remove(path, find(path, AsyncCollectionStepDropTokenV4))
		},
		"token_leaked_failure": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "construction_failed")
			remove(path, find(path, AsyncCollectionStepReleaseSourceV4))
		},
		"token_leaked_cancel_before": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_before_candidate")
			remove(path, find(path, AsyncCollectionStepReleaseSourceV4))
		},
		"token_released_twice_failure": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "source_failed")
			index := find(path, AsyncCollectionStepReleaseSourceV4)
			path.Steps = append(path.Steps[:index+1:index+1], path.Steps[index:]...)
		},
		"token_released_unobserved": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unobserved_drop")
			remove(path, find(path, AsyncCollectionStepReleaseResultV4))
		},
		"move_counts_birth": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			path.Steps[find(path, AsyncCollectionStepMoveArgumentV4)].Births = 1
		},
		"caller_releases_source": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			index := find(path, AsyncCollectionStepReleaseResultV4)
			path.Steps[index].Kind = AsyncCollectionStepReleaseSourceV4
		},
		"source_failed_zero_span": func(p *AsyncCollectionCarrierPlanV4) {
			// The reviewed defect: source_failed planned like construction failure.
			path := at(p, "source_failed")
			index := find(path, AsyncCollectionStepErrorCarrierV4)
			path.Steps[index] = AsyncCollectionPlanStepV4{Side: AsyncCollectionSideChildV4,
				Kind: AsyncCollectionStepZeroSpanV4}
			path.Steps = append(path.Steps[:index+1:index+1],
				append([]AsyncCollectionPlanStepV4{{Side: AsyncCollectionSideChildV4,
					Kind: AsyncCollectionStepDetailV4}}, path.Steps[index+1:]...)...)
			take := find(path, AsyncCollectionStepTakeErrorV4)
			path.Steps[take] = AsyncCollectionPlanStepV4{Side: AsyncCollectionSideCallerV4,
				Kind: AsyncCollectionStepReadFailureV4}
		},
		"source_failed_no_carrier": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "source_failed")
			remove(path, find(path, AsyncCollectionStepErrorCarrierV4))
		},
		"source_failed_wrong_carrier": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "source_failed")
			path.Steps[find(path, AsyncCollectionStepErrorCarrierV4)].Field += "x"
		},
		"source_failed_untaken": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "source_failed")
			path.Steps[find(path, AsyncCollectionStepTakeErrorV4)] =
				AsyncCollectionPlanStepV4{Side: AsyncCollectionSideCallerV4,
					Kind: AsyncCollectionStepReadFailureV4}
		},
		"source_failed_detail": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "source_failed")
			index := find(path, AsyncCollectionStepErrorCarrierV4)
			path.Steps = append(path.Steps[:index+1:index+1],
				append([]AsyncCollectionPlanStepV4{{Side: AsyncCollectionSideChildV4,
					Kind: AsyncCollectionStepDetailV4}}, path.Steps[index+1:]...)...)
		},
		"construction_failed_carrier": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "construction_failed")
			path.Steps[find(path, AsyncCollectionStepZeroSpanV4)] = AsyncCollectionPlanStepV4{
				Side: AsyncCollectionSideChildV4, Kind: AsyncCollectionStepErrorCarrierV4,
				Field: p.Sites[0].ErrorCarrier}
		},
		"error_carrier_site": func(p *AsyncCollectionCarrierPlanV4) {
			p.Sites[0].ErrorCarrier = ""
		},
		"result_fresh_not_moved": func(p *AsyncCollectionCarrierPlanV4) {
			// A pass-through token relabelled fresh: the source token leaks.
			p.Sites[0].ResultResource = "token:result"
		},
	}
	leaseMutations := map[string]mutation{
		"unwind_order": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "unwind")
			result := find(path, AsyncCollectionStepReleaseResultV4)
			lease := find(path, AsyncCollectionStepEndLeaseV4)
			path.Steps[result], path.Steps[lease] = path.Steps[lease], path.Steps[result]
		},
		"lease_end_before_join": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "success")
			lease := find(path, AsyncCollectionStepEndLeaseV4)
			step := path.Steps[lease]
			remove(path, lease)
			path.Steps = append([]AsyncCollectionPlanStepV4{path.Steps[0], step},
				path.Steps[1:]...)
		},
		"token_result_before_write": func(p *AsyncCollectionCarrierPlanV4) {
			path := at(p, "cancelled_after_candidate")
			drop := find(path, AsyncCollectionStepDropTokenV4)
			step := path.Steps[drop]
			remove(path, drop)
			path.Steps = append([]AsyncCollectionPlanStepV4{path.Steps[0], step},
				path.Steps[1:]...)
		},
	}
	route, lanes := asyncCollectionPlanCaseV4{}, asyncCollectionPlanCaseV4{}
	for _, tc := range cases {
		switch tc.name {
		case "sum_route_throw_local":
			route = tc
		case "sum_i32_throw_local":
			lanes = tc
		}
	}
	total, invariant := 0, 0
	for _, run := range []struct {
		tc        asyncCollectionPlanCaseV4
		mutations map[string]mutation
	}{{flags, mutations}, {route, tokenMutations}, {lanes, leaseMutations}} {
		for name, mutate := range run.mutations {
			mutated := cloneAsyncCollectionPlanV4(t, run.tc.plan)
			mutate(&mutated)
			if name != "digest" {
				digest, err := asyncCollectionPlanDigestV4(mutated)
				if err != nil {
					t.Fatal(err)
				}
				mutated.Digest = digest
			}
			err := ValidateAsyncCollectionCarrierPlanV4(run.tc.certificate, mutated)
			if err == nil {
				t.Fatalf("%s: plan mutation %s accepted", run.tc.name, name)
			}
			for _, site := range mutated.Sites {
				invalid := false
				for _, path := range site.Paths {
					if asyncCollectionValidatePathV4(site, path) != nil {
						invalid = true
					}
				}
				if invalid {
					invariant++
					break
				}
			}
			total++
		}
	}
	t.Logf("checked %d paths; plan mutations rejected %d/%d (%d by path invariants alone)",
		checkedPaths, total, total, invariant)
}

// asyncCollectionSourceProbeV4 holds await targets whose result is not one of
// their consumed tokens, plus a two-token pass-through and a throwing target.
const asyncCollectionSourceProbeV4 = `
enum E:
    case failed

async func conv(values: consume []i32, src: borrow []u16) -> []u16
uses alloc, mem:
    return core.slice_copy_u16(src)

async func use_conv(values: consume []i32, src: borrow []u16) -> Int
uses alloc, mem:
    let out: []u16 = await conv(values, src)
    return out[0]

async func pick(first: consume []i32, second: consume []i32) -> []i32
uses alloc, mem:
    return second

async func use_pick(first: consume []i32, second: consume []i32) -> Int
uses alloc, mem:
    let out: []i32 = await pick(first, second)
    return out[0]

async func fail_conv(values: borrow []i32, fail: Bool) -> []i32 throws E
uses alloc, mem:
    if fail:
        throw E.failed
    return core.slice_copy_i32(values)

async func use_fail(values: borrow []i32) -> Int throws E
uses alloc, mem:
    let out: []i32 = try await fail_conv(values, false)
    return out[0]

func main() -> Int
uses alloc, mem:
    return 0
`

func asyncCollectionSourcePlansV4(t *testing.T) map[string]asyncCollectionPlanCaseV4 {
	t.Helper()
	parsed, err := frontend.ParseFile([]byte(asyncCollectionSourceProbeV4), "probe.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: parsed.Module,
		Files:       []*frontend.FileAST{parsed},
		ByModule:    map[string]*frontend.FileAST{parsed.Module: parsed},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	out := map[string]asyncCollectionPlanCaseV4{}
	for _, name := range []string{"use_conv", "use_pick", "use_fail"} {
		id := ""
		for candidate := range checked.FuncSigs {
			if candidate == name || strings.HasSuffix(candidate, "."+name) {
				id = candidate
			}
		}
		certificate, err := semantics.BuildAsyncCollectionCarrierCertificateV4(checked, id)
		if err != nil {
			t.Fatalf("%s: certificate: %v", name, err)
		}
		plan, err := PlanAsyncCollectionCarrierV4(certificate)
		if err != nil {
			t.Fatalf("%s: plan: %v", name, err)
		}
		if err := ValidateAsyncCollectionCarrierPlanV4(certificate, plan); err != nil {
			t.Fatalf("%s: plan validate: %v", name, err)
		}
		out[name] = asyncCollectionPlanCaseV4{name, certificate, plan}
	}
	return out
}

func TestAsyncCollectionCarrierV4PlanReleasesNonResultSource(t *testing.T) {
	plans := asyncCollectionSourcePlansV4(t)
	for _, tc := range []struct {
		name, source, result, released string
	}{
		{"use_conv", "fresh", "token:result", "token:0"},
		{"use_pick", "argument:1", "token:1", "token:0"},
	} {
		site := plans[tc.name].plan.Sites[0]
		certSite := plans[tc.name].certificate.AwaitSites[0]
		if certSite.ResultSource != tc.source || site.ResultResource != tc.result {
			t.Fatalf("%s source %q result %q, want %q %q", tc.name, certSite.ResultSource,
				site.ResultResource, tc.source, tc.result)
		}
		for _, path := range site.Paths {
			sources := 0
			for _, step := range path.Steps {
				if step.Resource != tc.released || step.Releases == 0 {
					continue
				}
				if step.Kind != AsyncCollectionStepReleaseSourceV4 ||
					step.Side != AsyncCollectionSideChildV4 {
					t.Fatalf("%s %s releases source %s by %s %s", tc.name, path.Name,
						tc.released, step.Side, step.Kind)
				}
				sources++
			}
			if sources != 1 {
				t.Fatalf("%s %s releases consumed source %s %d times", tc.name, path.Name,
					tc.released, sources)
			}
			_, success := asyncCollectionPathV4(t, site, "success")
			moves, _, _ := asyncCollectionCountV4(success, tc.released)
			if moves != 1 {
				t.Fatalf("%s moves source %s %d times, want caller to child only",
					tc.name, tc.released, moves)
			}
		}
		// Moving the released source into the result is the reviewed defect.
		mutated := cloneAsyncCollectionPlanV4(t, plans[tc.name].plan)
		mutated.Sites[0].ResultResource = tc.released
		if ValidateAsyncCollectionCarrierPlanV4(plans[tc.name].certificate, mutated) == nil {
			t.Fatalf("%s: source token as result accepted", tc.name)
		}
	}
	t.Logf("2 non-result consumed sources released once by the child on every path")
}

func TestAsyncCollectionCarrierV4PlanWritesErrorCarrier(t *testing.T) {
	tc := asyncCollectionSourcePlansV4(t)["use_fail"]
	site := tc.plan.Sites[0]
	errSlot := tc.certificate.AwaitSites[0].Error
	if errSlot == nil || site.ErrorCarrier != errSlot.TypeName+"@"+errSlot.Digest {
		t.Fatalf("error carrier = %q, certificate %#v", site.ErrorCarrier, errSlot)
	}
	_, failed := asyncCollectionPathV4(t, site, "source_failed")
	kinds := []string{}
	for _, step := range failed.Steps {
		kinds = append(kinds, string(step.Kind))
		if (step.Kind == AsyncCollectionStepErrorCarrierV4 ||
			step.Kind == AsyncCollectionStepTakeErrorV4) && step.Field != site.ErrorCarrier {
			t.Fatalf("source_failed %s field %q", step.Kind, step.Field)
		}
	}
	want := "lend_argument,write_error_carrier,commit_outcome,preflight,claim," +
		"validate_candidate,take_error_carrier,end_lease"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("source_failed steps = %s, want %s", strings.Join(kinds, ","), want)
	}
	_, construction := asyncCollectionPathV4(t, site, "construction_failed")
	for _, step := range construction.Steps {
		if step.Kind == AsyncCollectionStepErrorCarrierV4 ||
			step.Kind == AsyncCollectionStepTakeErrorV4 {
			t.Fatalf("construction_failed carries the E carrier")
		}
	}
	t.Logf("source_failed writes and takes %s with zero detail", site.ErrorCarrier)
}

func TestAsyncCollectionCarrierV4HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/internal/runtimeabi/async_collection_carrier_v4.go": true,
		"compiler/internal/semantics/async_collection_carrier_v4.go":  true,
		"compiler/internal/lower/async_collection_carrier_v4.go":      true,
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
	if len(names) < 60 {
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
			if !strings.Contains(string(raw), "AsyncCollection") {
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
