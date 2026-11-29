package lower

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

var asyncPointerLeasePlanRootsV4 = map[string][]string{
	"compiler_async_throw_memory_ptr_pack/lib/async_throw_memory.tetra": {
		"lib.async_throw_memory.load_local",
	},
	"compiler_async_optional_memory_ptr_pack/lib/async_optional_memory.tetra": {
		"lib.async_optional_memory.load_optional_local",
		"lib.async_optional_memory.load_throw_optional_local",
	},
	"compiler_async_generic_memory_ptr_pack/lib/async_generic_memory.tetra": {
		"lib.async_generic_memory.load_generic_local",
		"lib.async_generic_memory.load_throw_generic_local",
	},
	"compiler_async_enum_memory_ptr_pack/lib/async_enum_memory.tetra": {
		"lib.async_enum_memory.load_route_local",
		"lib.async_enum_memory.load_throw_route_local",
	},
}

func asyncPointerLeasePlanCertificatesV4(t *testing.T) []semantics.AsyncPointerLeaseCertificateV4 {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	certificates := []semantics.AsyncPointerLeaseCertificateV4{}
	for _, file := range []string{
		"compiler_async_throw_memory_ptr_pack/lib/async_throw_memory.tetra",
		"compiler_async_optional_memory_ptr_pack/lib/async_optional_memory.tetra",
		"compiler_async_generic_memory_ptr_pack/lib/async_generic_memory.tetra",
		"compiler_async_enum_memory_ptr_pack/lib/async_enum_memory.tetra",
	} {
		raw, err := os.ReadFile(filepath.Join(root, "examples/microservices", file))
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw) + "\nfunc main() -> Int\nuses alloc, capability, mem:\n" +
			"    return fallback()\n"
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
		for _, id := range asyncPointerLeasePlanRootsV4[file] {
			certificate, refusal := semantics.BuildAsyncPointerLeaseCertificateV4(checked, id)
			if refusal != nil {
				t.Fatalf("%s: %v", id, refusal)
			}
			certificates = append(certificates, certificate)
		}
	}
	if len(certificates) != 7 {
		t.Fatalf("certified %d roots, want 7", len(certificates))
	}
	return certificates
}

func cloneAsyncPointerLeasePlanV4(plan AsyncPointerLeasePlanV4) AsyncPointerLeasePlanV4 {
	clone := plan
	clone.Paths = make([]AsyncPointerLeasePlanPathV4, len(plan.Paths))
	for index, path := range plan.Paths {
		clone.Paths[index] = AsyncPointerLeasePlanPathV4{
			Name:  path.Name,
			Steps: append([]AsyncPointerLeasePlanStepV4(nil), path.Steps...),
		}
	}
	return clone
}

func asyncPointerLeasePlanPathIndexV4(plan AsyncPointerLeasePlanV4, name string) int {
	for index, path := range plan.Paths {
		if path.Name == name {
			return index
		}
	}
	return -1
}

func TestAsyncPointerLeaseV4PlanTerminalPaths(t *testing.T) {
	certificates := asyncPointerLeasePlanCertificatesV4(t)
	rejected := map[string]int{}
	total, cancelBefore := 0, 0
	for _, certificate := range certificates {
		plan, err := PlanAsyncPointerLeaseV4(certificate)
		if err != nil {
			t.Fatalf("%s: %v", certificate.FunctionID, err)
		}
		if err := ValidateAsyncPointerLeasePlanV4(certificate, plan); err != nil {
			t.Fatalf("%s: %v", certificate.FunctionID, err)
		}
		if plan.Status != "UNSELECTED_CONTRACT" || plan.Selection != "NONE" {
			t.Fatalf("%s plan status = %s/%s", certificate.FunctionID, plan.Status,
				plan.Selection)
		}
		want := []string{AsyncPointerLeasePathSuccessV4}
		if certificate.TargetThrows {
			want = append(want, AsyncPointerLeasePathFailureV4)
		}
		want = append(want, AsyncPointerLeasePathCancelBeforeV4,
			AsyncPointerLeasePathCancelAfterV4, AsyncPointerLeasePathParentUnwindV4,
			AsyncPointerLeasePathUnobservedV4, AsyncPointerLeasePathStaleResumeV4,
			AsyncPointerLeasePathRaceLoserV4)
		got := []string{}
		for _, path := range plan.Paths {
			got = append(got, path.Name)
			last := path.Steps[len(path.Steps)-1]
			counts := map[string]int{}
			for _, step := range path.Steps {
				counts[step.Kind]++
			}
			closes := counts[AsyncPointerLeaseStepCloseEndV4]
			transfers := counts[AsyncPointerLeaseStepTransferV4]
			if path.Name == AsyncPointerLeasePathRaceLoserV4 {
				if closes != 0 || transfers != 0 {
					t.Fatalf("%s race loser closes or transfers", certificate.FunctionID)
				}
				continue
			}
			if closes != 1 || counts[AsyncPointerLeaseStepClaimV4] != 1 ||
				last.Kind != AsyncPointerLeaseStepParentReleaseV4 ||
				last.From != runtimeabi.AsyncPointerLeaseStateClosedV4 {
				t.Fatalf("%s %s does not claim and close once before parent release",
					certificate.FunctionID, path.Name)
			}
			if path.Steps[1].To != runtimeabi.AsyncPointerLeaseStateActiveV4 ||
				path.Steps[2].Kind != AsyncPointerLeaseStepSuspendV4 {
				t.Fatalf("%s %s does not publish ACTIVE before suspension",
					certificate.FunctionID, path.Name)
			}
			if (transfers == 1) != (path.Name == AsyncPointerLeasePathSuccessV4) {
				t.Fatalf("%s %s transfers %d", certificate.FunctionID, path.Name, transfers)
			}
			uncommitted := path.Name == AsyncPointerLeasePathCancelBeforeV4 ||
				path.Name == AsyncPointerLeasePathParentUnwindV4
			candidates := counts[AsyncPointerLeaseStepCandidateV4]
			cleans := counts[AsyncPointerLeaseStepCleanCarrierV4]
			if uncommitted && (candidates != 0 || cleans != 0 ||
				counts[AsyncPointerLeaseStepExcludeReadersV4] != 1) {
				t.Fatalf("%s %s = %+v, want claim, reader exclusion and close without a "+
					"candidate", certificate.FunctionID, path.Name, path.Steps)
			}
			if !uncommitted && candidates != 1 {
				t.Fatalf("%s %s commits %d candidates", certificate.FunctionID, path.Name,
					candidates)
			}
		}
		cancelBefore += asyncPointerLeaseCheckCancelBeforeRulesV4(t, certificate.FunctionID,
			plan)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s paths = %v, want %v", certificate.FunctionID, got, want)
		}

		reject := func(group string, mutate func(*AsyncPointerLeasePlanV4)) {
			t.Helper()
			for _, restamp := range []bool{false, true} {
				mutant := cloneAsyncPointerLeasePlanV4(plan)
				mutate(&mutant)
				if restamp {
					digest, err := asyncPointerLeasePlanDigestV4(mutant)
					if err != nil {
						t.Fatal(err)
					}
					mutant.Digest = digest
				}
				total++
				if err := ValidateAsyncPointerLeasePlanV4(certificate, mutant); err == nil {
					t.Errorf("%s: %s mutation (restamp %v) was accepted",
						certificate.FunctionID, group, restamp)
					continue
				}
				rejected[group]++
			}
		}
		for pathIndex, path := range plan.Paths {
			for stepIndex := range path.Steps {
				reject("step_kind", func(mutant *AsyncPointerLeasePlanV4) {
					mutant.Paths[pathIndex].Steps[stepIndex].Kind = "store_cap_mem"
				})
				reject("step_from", func(mutant *AsyncPointerLeasePlanV4) {
					mutant.Paths[pathIndex].Steps[stepIndex].From ^= 1
				})
				reject("step_to", func(mutant *AsyncPointerLeasePlanV4) {
					mutant.Paths[pathIndex].Steps[stepIndex].To ^= 4
				})
				reject("step_actor", func(mutant *AsyncPointerLeasePlanV4) {
					mutant.Paths[pathIndex].Steps[stepIndex].Actor += "x"
				})
				reject("step_drop", func(mutant *AsyncPointerLeasePlanV4) {
					steps := mutant.Paths[pathIndex].Steps
					mutant.Paths[pathIndex].Steps = append(steps[:stepIndex:stepIndex],
						steps[stepIndex+1:]...)
				})
				reject("step_repeat", func(mutant *AsyncPointerLeasePlanV4) {
					steps := mutant.Paths[pathIndex].Steps
					repeated := append(steps[:stepIndex+1:stepIndex+1], steps[stepIndex])
					mutant.Paths[pathIndex].Steps = append(repeated, steps[stepIndex+1:]...)
				})
			}
		}
		success := asyncPointerLeasePlanPathIndexV4(plan, AsyncPointerLeasePathSuccessV4)
		accessIndex := -1
		for index, step := range plan.Paths[success].Steps {
			if step.Kind == AsyncPointerLeaseStepAccessV4 {
				accessIndex = index
			}
		}
		if accessIndex < 0 {
			t.Fatalf("%s success path has no access", certificate.FunctionID)
		}
		reject("access_out_of_bounds", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Paths[success].Steps[accessIndex].AccessStart =
				certificate.LimitOffsetExclusive
		})
		reject("access_overflow", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Paths[success].Steps[accessIndex].AccessStart = ^uint64(0) - 4
			mutant.Paths[success].Steps[accessIndex].Width = 10
		})
		reject("access_below_offset", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Paths[success].Steps[accessIndex].AccessStart = certificate.OffsetBytes
			mutant.OffsetBytes++
		})
		reject("access_write_without_flag", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Paths[success].Steps[accessIndex].Write = true
		})
		reject("early_parent_release", func(mutant *AsyncPointerLeasePlanV4) {
			steps := mutant.Paths[success].Steps
			last := steps[len(steps)-1]
			last.From, last.To = runtimeabi.AsyncPointerLeaseStateTransferredV4,
				runtimeabi.AsyncPointerLeaseStateTransferredV4
			mutant.Paths[success].Steps = append(append(steps[:accessIndex+1:accessIndex+1],
				last), steps[accessIndex+1:len(steps)-1]...)
		})
		reject("race_loser_closes", func(mutant *AsyncPointerLeasePlanV4) {
			loser := asyncPointerLeasePlanPathIndexV4(*mutant, AsyncPointerLeasePathRaceLoserV4)
			mutant.Paths[loser].Steps = append(mutant.Paths[loser].Steps,
				AsyncPointerLeasePlanStepV4{Kind: AsyncPointerLeaseStepCloseBeginV4,
					Actor: AsyncPointerLeaseActorRuntimeV4,
					From:  runtimeabi.AsyncPointerLeaseStateActiveV4,
					To:    runtimeabi.AsyncPointerLeaseStateClosingV4})
		})
		reject("path_repeat", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Paths = append(mutant.Paths, mutant.Paths[0])
		})
		reject("path_drop", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Paths = mutant.Paths[1:]
		})
		reject("selected", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.Selection = "ASYNC_POINTER_LEASE_V4"
		})
		reject("certificate_digest", func(mutant *AsyncPointerLeasePlanV4) {
			mutant.CertificateDigest += "x"
		})
		failure := asyncPointerLeasePlanPathIndexV4(plan, AsyncPointerLeasePathFailureV4)
		if failure >= 0 {
			reject("failure_with_success_leaf", func(mutant *AsyncPointerLeasePlanV4) {
				steps := mutant.Paths[failure].Steps
				transfer := AsyncPointerLeasePlanStepV4{Kind: AsyncPointerLeaseStepTransferV4,
					Actor: AsyncPointerLeaseActorChildV4,
					From:  runtimeabi.AsyncPointerLeaseStateActiveV4,
					To:    runtimeabi.AsyncPointerLeaseStateTransferredV4}
				mutant.Paths[failure].Steps = append(append(steps[:5:5], transfer), steps[5:]...)
			})
		}
	}
	accepted := total
	for _, count := range rejected {
		accepted -= count
	}
	if accepted != 0 {
		t.Fatalf("accepted %d of %d plan mutations", accepted, total)
	}
	if cancelBefore != 7*len(certificates) {
		t.Fatalf("refused %d cancel before candidate shapes, want %d", cancelBefore,
			7*len(certificates))
	}
	t.Logf("planned %d roots; rejected %d plan mutations: %v", len(certificates), total,
		rejected)
	t.Logf("refused %d cancel before candidate shapes (7 per root)", cancelBefore)
}

// asyncPointerLeaseCheckCancelBeforeRulesV4 proves that the path rules alone,
// without the exact replay, refuse every cancel-before-candidate shape that
// releases the parent with an unclosed lease or cleans a carrier never committed.
func asyncPointerLeaseCheckCancelBeforeRulesV4(
	t *testing.T,
	id string,
	plan AsyncPointerLeasePlanV4,
) int {
	t.Helper()
	index := asyncPointerLeasePlanPathIndexV4(plan, AsyncPointerLeasePathCancelBeforeV4)
	if index < 0 {
		t.Fatalf("%s has no cancel before candidate path", id)
	}
	path := plan.Paths[index]
	if err := asyncPointerLeaseValidatePathV4(plan, path); err != nil {
		t.Fatalf("%s cancel before candidate: %v", id, err)
	}
	find := func(steps []AsyncPointerLeasePlanStepV4, kind string) int {
		for at, step := range steps {
			if step.Kind == kind {
				return at
			}
		}
		t.Fatalf("%s cancel before candidate has no %s", id, kind)
		return -1
	}
	without := func(kind string) []AsyncPointerLeasePlanStepV4 {
		steps := append([]AsyncPointerLeasePlanStepV4(nil), path.Steps...)
		at := find(steps, kind)
		return append(steps[:at], steps[at+1:]...)
	}
	insert := func(at int, step AsyncPointerLeasePlanStepV4) []AsyncPointerLeasePlanStepV4 {
		steps := append([]AsyncPointerLeasePlanStepV4(nil), path.Steps[:at]...)
		steps = append(steps, step)
		return append(steps, path.Steps[at:]...)
	}
	active := runtimeabi.AsyncPointerLeaseStateActiveV4
	release := path.Steps[len(path.Steps)-1]
	activeRelease := release
	activeRelease.From, activeRelease.To = active, active
	closeAt := find(path.Steps, AsyncPointerLeaseStepCloseBeginV4)
	cases := map[string][]AsyncPointerLeasePlanStepV4{
		"release_from_empty": {{Kind: AsyncPointerLeaseStepParentReleaseV4,
			Actor: AsyncPointerLeaseActorParentV4}},
		"release_while_active": append(append([]AsyncPointerLeasePlanStepV4(nil),
			path.Steps[:3]...), activeRelease),
		"no_claim":            without(AsyncPointerLeaseStepClaimV4),
		"no_reader_exclusion": without(AsyncPointerLeaseStepExcludeReadersV4),
		"no_close": append(append([]AsyncPointerLeasePlanStepV4(nil),
			path.Steps[:closeAt]...), activeRelease),
		"cleans_uncommitted_carrier": insert(closeAt, AsyncPointerLeasePlanStepV4{
			Kind: AsyncPointerLeaseStepCleanCarrierV4, Actor: AsyncPointerLeaseActorRuntimeV4,
			From: active, To: active}),
		"commits_candidate": insert(3, AsyncPointerLeasePlanStepV4{
			Kind: AsyncPointerLeaseStepCandidateV4, Actor: AsyncPointerLeaseActorChildV4,
			From: active, To: active}),
	}
	if len(cases) != 7 {
		t.Fatalf("%s has %d cancel before candidate shapes, want 7", id, len(cases))
	}
	refused := 0
	for name, steps := range cases {
		mutant := AsyncPointerLeasePlanPathV4{Name: path.Name, Steps: steps}
		if err := asyncPointerLeaseValidatePathV4(plan, mutant); err == nil {
			t.Errorf("%s cancel before candidate %s was accepted: %+v", id, name, steps)
			continue
		}
		refused++
	}
	return refused
}

// TestAsyncPointerLeaseV4ReviewerNotes pins the answers to the two w6-l2
// review notes: a forged certificate with a stale digest does not plan, and a
// stale resume refuses on the unclaimed ACTIVE lease, before the one
// current-generation claim and close.
func TestAsyncPointerLeaseV4ReviewerNotes(t *testing.T) {
	forged, stale := 0, 0
	for _, certificate := range asyncPointerLeasePlanCertificatesV4(t) {
		id := certificate.FunctionID
		forgeries := map[string]func(*semantics.AsyncPointerLeaseCertificateV4){
			"other_digest": func(c *semantics.AsyncPointerLeaseCertificateV4) {
				c.Digest = "sha256:" + strings.Repeat("0", 64)
			},
			"stale_digest_function": func(c *semantics.AsyncPointerLeaseCertificateV4) {
				c.FunctionID += "x"
			},
			"stale_digest_slot": func(c *semantics.AsyncPointerLeaseCertificateV4) {
				c.SourceFlatSlot++
			},
			"stale_digest_leaf": func(c *semantics.AsyncPointerLeaseCertificateV4) {
				c.SourceLeafDigest = "sha256:" + strings.Repeat("1", 64)
			},
		}
		for name, forge := range forgeries {
			mutant := certificate
			forge(&mutant)
			if _, err := PlanAsyncPointerLeaseV4(mutant); err == nil {
				t.Errorf("%s forged certificate %s planned", id, name)
				continue
			}
			forged++
		}
		plan, err := PlanAsyncPointerLeaseV4(certificate)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		staleIndex := asyncPointerLeasePlanPathIndexV4(plan, AsyncPointerLeasePathStaleResumeV4)
		path := plan.Paths[staleIndex]
		if err := asyncPointerLeaseValidatePathV4(plan, path); err != nil {
			t.Fatalf("%s stale resume: %v", id, err)
		}
		refuseAt, claimAt := -1, -1
		for at, step := range path.Steps {
			switch step.Kind {
			case AsyncPointerLeaseStepRefuseStaleV4:
				refuseAt = at
			case AsyncPointerLeaseStepClaimV4:
				claimAt = at
			}
		}
		if refuseAt < 0 || claimAt != refuseAt+1 {
			t.Fatalf("%s stale resume = %+v, want refusal right before the claim", id, path.Steps)
		}
		refusal := path.Steps[refuseAt]
		after := append([]AsyncPointerLeasePlanStepV4(nil), path.Steps[:refuseAt]...)
		after = append(after, path.Steps[claimAt], refusal)
		after = append(after, path.Steps[claimAt+1:]...)
		twice := append([]AsyncPointerLeasePlanStepV4(nil), path.Steps[:claimAt]...)
		twice = append(twice, refusal)
		twice = append(twice, path.Steps[claimAt:]...)
		for name, steps := range map[string][]AsyncPointerLeasePlanStepV4{
			"refuse_after_claim": after,
			"refuse_twice":       twice,
		} {
			mutant := AsyncPointerLeasePlanPathV4{Name: path.Name, Steps: steps}
			if err := asyncPointerLeaseValidatePathV4(plan, mutant); err == nil {
				t.Errorf("%s stale resume %s was accepted", id, name)
				continue
			}
			stale++
		}
	}
	if forged != 28 || stale != 14 {
		t.Fatalf("refused %d forged certificates and %d stale shapes, want 28 and 14",
			forged, stale)
	}
	t.Logf("refused %d forged certificates and %d stale resume shapes", forged, stale)
}

// TestAsyncPointerLeaseV4RefusesOverflowingAccess pins checked bounds
// arithmetic: an access with AccessStart near 2^64 and Width above the limit
// must not wrap past the bounds rule, in a restamped certificate or in a plan.
func TestAsyncPointerLeaseV4RefusesOverflowingAccess(t *testing.T) {
	const start, width = ^uint64(0) - 4, uint64(10)
	certificates, paths := 0, 0
	for _, certificate := range asyncPointerLeasePlanCertificatesV4(t) {
		id := certificate.FunctionID
		if width <= certificate.LimitOffsetExclusive {
			t.Fatalf("%s limit %d does not exercise the wrap", id,
				certificate.LimitOffsetExclusive)
		}
		mutant := certificate
		mutant.Uses = append(append([]semantics.AsyncPointerLeaseUseV4(nil),
			certificate.Uses...), semantics.AsyncPointerLeaseUseV4{
			Kind: semantics.AsyncPointerLeaseUseReadV4, Source: "overflow",
			AccessStart: start, Width: width,
		})
		mutant.Digest = ""
		raw, err := json.Marshal(mutant)
		if err != nil {
			t.Fatal(err)
		}
		mutant.Digest = runtimeabi.AsyncPointerLeaseDigestTextV4(string(raw))
		if _, err := PlanAsyncPointerLeaseV4(mutant); err == nil {
			t.Errorf("%s restamped certificate with an overflowing use planned", id)
		} else {
			certificates++
		}
		plan, err := PlanAsyncPointerLeaseV4(certificate)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		success := asyncPointerLeasePlanPathIndexV4(plan, AsyncPointerLeasePathSuccessV4)
		path := plan.Paths[success]
		path.Steps = append([]AsyncPointerLeasePlanStepV4(nil), path.Steps...)
		found := false
		for index := range path.Steps {
			if path.Steps[index].Kind == AsyncPointerLeaseStepAccessV4 {
				path.Steps[index].AccessStart, path.Steps[index].Width = start, width
				found = true
			}
		}
		if !found {
			t.Fatalf("%s success path has no access", id)
		}
		if err := asyncPointerLeaseValidatePathV4(plan, path); err == nil {
			t.Errorf("%s success path with an overflowing access was accepted", id)
		} else {
			paths++
		}
	}
	if certificates != 7 || paths != 7 {
		t.Fatalf("refused %d certificates and %d paths, want 7 and 7", certificates, paths)
	}
	t.Logf("refused %d overflowing certificates and %d overflowing paths", certificates,
		paths)
}

func TestAsyncPointerLeaseV4HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/internal/runtimeabi/async_pointer_lease_v4.go": true,
		"compiler/internal/semantics/async_pointer_lease_v4.go":  true,
		"compiler/internal/lower/async_pointer_lease_v4.go":      true,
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
	for name := range names {
		if !strings.Contains(name, "AsyncPointer") {
			t.Fatalf("exported name %s does not contain the AsyncPointer guard text", name)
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
			if !strings.Contains(string(raw), "AsyncPointer") {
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
		t.Fatalf("scanned only %d production files", scanned)
	}
	t.Logf("checked %d exported names against %d production files", len(names), scanned)
}
