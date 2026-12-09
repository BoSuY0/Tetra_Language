package lower

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

const asyncStringViewPlanMainV4 = "\nfunc main() -> Int:\n    return fallback()\n"

const asyncStringViewPlanStaticFixtureV4 = `module lib.async_string_view_plan

enum ViewErr:
    case failed

async func pass(text: String) -> String:
    return text

async func pass_throw(text: String, fail: Bool) -> String throws ViewErr:
    if fail:
        throw ViewErr.failed
    return text

async func literal() -> String:
    return "static"

async func score_static() -> Int:
    let out: String = await pass("abc")
    return out.len

async func score_static_throw() -> Int throws ViewErr:
    let out: String = try await pass_throw("abc", false)
    return out.len

async func score_literal() -> Int:
    let out: String = await literal()
    return out.len

func fallback() -> Int:
    return 1
`

func asyncStringViewPlanCheckV4(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source+asyncStringViewPlanMainV4), "plan-v4.tetra")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return checked
}

func asyncStringViewPlanPackV4(t *testing.T, path string) *semantics.CheckedProgram {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	return asyncStringViewPlanCheckV4(t, string(raw))
}

func mustAsyncStringViewPlanV4(
	t *testing.T,
	checked *semantics.CheckedProgram,
	id string,
) (semantics.AsyncStringViewLifetimeCertificateV4, AsyncStringViewCarrierPlanV4) {
	t.Helper()
	certificate, err := semantics.BuildAsyncStringViewLifetimeCertificateV4(checked, id)
	if err != nil {
		t.Fatalf("%s: certificate: %v", id, err)
	}
	if err := semantics.ValidateAsyncStringViewLifetimeCertificateV4(checked,
		certificate); err != nil {
		t.Fatalf("%s: validate certificate: %v", id, err)
	}
	plan, err := PlanAsyncStringViewCarrierV4(certificate)
	if err != nil {
		t.Fatalf("%s: plan: %v", id, err)
	}
	if err := ValidateAsyncStringViewCarrierPlanV4(certificate, plan); err != nil {
		t.Fatalf("%s: validate plan: %v", id, err)
	}
	return certificate, plan
}

func asyncStringViewPlanFindV4(
	t *testing.T,
	plan AsyncStringViewCarrierPlanV4,
	side string,
	name string,
) AsyncStringViewPlanPathV4 {
	t.Helper()
	for _, path := range plan.Paths {
		if path.Side == side && path.Name == name {
			return path
		}
	}
	t.Fatalf("plan has no %s path %s", side, name)
	return AsyncStringViewPlanPathV4{}
}

func asyncStringViewPlanKindsV4(path AsyncStringViewPlanPathV4) string {
	kinds := make([]string, 0, len(path.Steps))
	for _, step := range path.Steps {
		kinds = append(kinds, string(step.Kind))
	}
	return strings.Join(kinds, ",")
}

func TestAsyncStringViewCarrierV4PlanStaticNoLease(t *testing.T) {
	checked := asyncStringViewPlanCheckV4(t, asyncStringViewPlanStaticFixtureV4)
	for _, name := range []string{"score_static", "score_static_throw", "score_literal"} {
		id := "lib.async_string_view_plan." + name
		certificate, plan := mustAsyncStringViewPlanV4(t, checked, id)
		site := certificate.AwaitSites[0]
		if site.ViewKind != runtimeabi.AsyncStringViewStaticV4 || site.LeaseBirths != 0 {
			t.Fatalf("%s: site = %+v", id, site)
		}
		for _, path := range plan.Paths {
			if path.Lease != "" || path.Parent != "" {
				t.Fatalf("%s %s: static path names lease %q parent %q", id, path.Name,
					path.Lease, path.Parent)
			}
			for _, step := range path.Steps {
				if step.Births != 0 || step.Lease != "" || step.Parent != "" ||
					step.Kind == AsyncStringViewStepReleaseParentV4 ||
					step.Kind == AsyncStringViewStepEndLeaseV4 {
					t.Fatalf("%s %s: static step %+v", id, path.Name, step)
				}
			}
		}
		join := asyncStringViewPlanFindV4(t, plan, "consumer", "join_success")
		if got := asyncStringViewPlanKindsV4(join); got !=
			"preflight,claim,validate_view,read_static_view" {
			t.Fatalf("%s: static join = %s", id, got)
		}
		success := asyncStringViewPlanFindV4(t, plan, "producer", "success")
		if got := asyncStringViewPlanKindsV4(success); got != "write_view,commit_outcome" {
			t.Fatalf("%s: static success = %s", id, got)
		}
		unwind := asyncStringViewPlanFindV4(t, plan, "consumer", "unwind")
		if got := asyncStringViewPlanKindsV4(unwind); got != "claim_children,release_frame" {
			t.Fatalf("%s: static unwind = %s", id, got)
		}
	}

	parent := asyncStringViewPlanPackV4(t, "examples/services/microservices/"+
		"compiler_async_string_memory_pack/lib/async_string_memory.tetra")
	_, plan := mustAsyncStringViewPlanV4(t, parent, "lib.async_string_memory.score_local")
	births := 0
	for _, path := range plan.Paths {
		for _, step := range path.Steps {
			births += step.Births
		}
	}
	success := asyncStringViewPlanFindV4(t, plan, "producer", "success")
	if births != 1 || asyncStringViewPlanKindsV4(success) !=
		"write_view,birth_lease,commit_outcome" {
		t.Fatalf("parent plan births=%d success=%s", births, asyncStringViewPlanKindsV4(success))
	}
	join := asyncStringViewPlanFindV4(t, plan, "consumer", "join_success")
	if got := asyncStringViewPlanKindsV4(join); got !=
		"preflight,claim,validate_view,move_lease,end_lease,release_retained_parent" {
		t.Fatalf("parent join = %s", got)
	}
}

func TestAsyncStringViewCarrierV4PlanNestedTryAwaitUnwind(t *testing.T) {
	roots := []struct {
		path string
		id   string
	}{
		{"examples/services/microservices/compiler_async_string_memory_pack/lib/" +
			"async_string_memory.tetra", "lib.async_string_memory.score_throw_local"},
		{"examples/services/microservices/compiler_async_optional_generic_string_pack/lib/" +
			"async_string_shapes.tetra", "lib.async_string_shapes.score_optional_throw_local"},
		{"examples/services/microservices/compiler_async_optional_generic_string_pack/lib/" +
			"async_string_shapes.tetra", "lib.async_string_shapes.score_generic_throw_local"},
	}
	rejected, attempted := 0, 0
	for _, root := range roots {
		checked := asyncStringViewPlanPackV4(t, root.path)
		certificate, plan := mustAsyncStringViewPlanV4(t, checked, root.id)
		if !plan.Throwing {
			t.Fatalf("%s: plan is not throwing", root.id)
		}
		wants := map[string]string{
			"try_await_unwind_error": "preflight,claim,validate_view,read_failure," +
				"release_error,release_retained_parent,release_frame",
			"try_await_unwind_view": "preflight,claim,validate_view,move_lease," +
				"end_lease,release_retained_parent,release_frame",
			"unwind":    "claim_children,end_lease,release_retained_parent,release_frame",
			"cancel":    "claim_children,end_lease,release_retained_parent,release_frame",
			"join_busy": "preflight,preserve_task",
		}
		for name, want := range wants {
			if got := asyncStringViewPlanKindsV4(
				asyncStringViewPlanFindV4(t, plan, "consumer", name)); got != want {
				t.Fatalf("%s %s = %s, want %s", root.id, name, got, want)
			}
		}
		failed := asyncStringViewPlanFindV4(t, plan, "producer", "source_failed")
		if got := asyncStringViewPlanKindsV4(failed); got !=
			"write_zero_view,write_failure,commit_outcome" {
			t.Fatalf("%s source_failed = %s", root.id, got)
		}
		cancelled := asyncStringViewPlanFindV4(t, plan, "producer", "cancelled")
		if got := asyncStringViewPlanKindsV4(cancelled); got !=
			"release_unselected_lease,write_zero_view,commit_outcome" {
			t.Fatalf("%s cancelled = %s", root.id, got)
		}

		clone := func() AsyncStringViewCarrierPlanV4 {
			raw, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			var out AsyncStringViewCarrierPlanV4
			if err := json.Unmarshal(raw, &out); err != nil {
				t.Fatal(err)
			}
			return out
		}
		pathIndex := func(p AsyncStringViewCarrierPlanV4, side, name string) int {
			for index, path := range p.Paths {
				if path.Side == side && path.Name == name {
					return index
				}
			}
			t.Fatalf("no %s %s", side, name)
			return -1
		}
		swap := func(steps []AsyncStringViewPlanStepV4, a, b int) {
			steps[a], steps[b] = steps[b], steps[a]
		}
		mutations := map[string]func(*AsyncStringViewCarrierPlanV4){
			"error_after_parent": func(p *AsyncStringViewCarrierPlanV4) {
				steps := p.Paths[pathIndex(*p, "consumer", "try_await_unwind_error")].Steps
				swap(steps, 4, 5)
			},
			"frame_before_parent": func(p *AsyncStringViewCarrierPlanV4) {
				steps := p.Paths[pathIndex(*p, "consumer", "try_await_unwind_error")].Steps
				swap(steps, 5, 6)
			},
			"view_lease_after_parent": func(p *AsyncStringViewCarrierPlanV4) {
				steps := p.Paths[pathIndex(*p, "consumer", "try_await_unwind_view")].Steps
				swap(steps, 4, 5)
			},
			"unwind_frame_not_last": func(p *AsyncStringViewCarrierPlanV4) {
				steps := p.Paths[pathIndex(*p, "consumer", "unwind")].Steps
				swap(steps, 2, 3)
			},
			"unwind_lease_twice": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "unwind")
				p.Paths[index].Steps = append(p.Paths[index].Steps[:2:2],
					p.Paths[index].Steps[1:]...)
			},
			"unwind_without_parent": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "unwind")
				steps := p.Paths[index].Steps
				p.Paths[index].Steps = append(steps[:2:2], steps[3:]...)
			},
			"unwind_without_frame": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "unwind")
				p.Paths[index].Steps = p.Paths[index].Steps[:3]
			},
			"error_and_view_both": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "try_await_unwind_error")
				steps := p.Paths[index].Steps
				extra := AsyncStringViewPlanStepV4{Kind: AsyncStringViewStepEndLeaseV4,
					Lease: p.Paths[index].Lease, Releases: 1}
				p.Paths[index].Steps = append(steps[:5:5], append(
					[]AsyncStringViewPlanStepV4{extra}, steps[5:]...)...)
			},
			"error_not_released": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "try_await_unwind_error")
				p.Paths[index].Steps[4].Releases = 0
			},
			"join_releases_frame": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "join_success")
				p.Paths[index].Steps = append(p.Paths[index].Steps,
					AsyncStringViewPlanStepV4{Kind: AsyncStringViewStepReleaseFrameV4})
			},
			"join_births_lease": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "join_success")
				p.Paths[index].Steps[3].Births = 1
			},
			"producer_commit_first": func(p *AsyncStringViewCarrierPlanV4) {
				steps := p.Paths[pathIndex(*p, "producer", "success")].Steps
				swap(steps, 0, 2)
			},
			"producer_two_births": func(p *AsyncStringViewCarrierPlanV4) {
				steps := p.Paths[pathIndex(*p, "producer", "success")].Steps
				steps[1].Births = 2
			},
			"producer_ends_lease": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "producer", "success")
				steps := p.Paths[index].Steps
				end := AsyncStringViewPlanStepV4{Kind: AsyncStringViewStepEndLeaseV4,
					Lease: p.Paths[index].Lease, Releases: 1}
				p.Paths[index].Steps = append(steps[:2:2], end, steps[2])
			},
			"cancel_keeps_lease": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "producer", "cancelled")
				p.Paths[index].Steps = p.Paths[index].Steps[1:]
			},
			"foreign_lease": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "unwind")
				p.Paths[index].Steps[1].Lease = "lease:other"
			},
			"stale_parent": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "unwind")
				p.Paths[index].Steps[2].Parent = "other"
			},
			"static_relabel": func(p *AsyncStringViewCarrierPlanV4) {
				for index := range p.Paths {
					p.Paths[index].ViewKind = runtimeabi.AsyncStringViewStaticV4
				}
			},
			"selection": func(p *AsyncStringViewCarrierPlanV4) { p.Selection = "SELECTED" },
			"unknown_outcome": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "producer", "success")
				p.Paths[index].Outcome = "admitted"
			},
			"drop_path": func(p *AsyncStringViewCarrierPlanV4) {
				index := pathIndex(*p, "consumer", "scope_finish")
				p.Paths = append(p.Paths[:index:index], p.Paths[index+1:]...)
			},
		}
		for name, mutate := range mutations {
			for _, stamped := range []bool{false, true} {
				attempted++
				mutated := clone()
				mutate(&mutated)
				if stamped {
					digest, err := asyncStringViewPlanDigestV4(mutated)
					if err != nil {
						t.Fatal(err)
					}
					mutated.Digest = digest
				}
				if err := ValidateAsyncStringViewCarrierPlanV4(certificate, mutated); err == nil {
					t.Errorf("%s %s (restamped=%v) is accepted", root.id, name, stamped)
					continue
				}
				rejected++
			}
		}
	}
	if rejected != attempted || attempted != 3*2*21 {
		t.Fatalf("plan mutations rejected %d/%d", rejected, attempted)
	}
	t.Logf("plan mutations rejected: %d/%d", rejected, attempted)
}

func TestAsyncStringViewCarrierV4HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/runtime/runtimeabi/async_string_view_carrier.go":      true,
		"compiler/sema/semantics/async_string_view_lifetime.go":         true,
		"compiler/ir/lower/async_string_view_carrier.go":                true,
		"compiler/runtime/runtimeabi/async_string_view_carrier_test.go": true,
		"compiler/sema/semantics/async_string_view_lifetime_test.go":    true,
		"compiler/ir/lower/async_string_view_carrier_test.go":           true,
	}
	names := map[string]bool{}
	for path := range owned {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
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
			if !strings.HasSuffix(path, ".go") {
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
			text := string(raw)
			if !strings.Contains(text, "AsyncStringView") {
				return nil
			}
			for name := range names {
				if strings.Contains(text, name) {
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
		t.Fatalf("only %d files were scanned", scanned)
	}
	if runtimeabi.AsyncStringViewCarrierSelectionV4 != "NONE" ||
		runtimeabi.AsyncStringViewCarrierStatusV4 != "UNSELECTED_CONTRACT" {
		t.Fatal("String-view carrier is selected")
	}
	t.Logf("scanned %d Go files (tests included) for %d exported names", scanned, len(names))
}
