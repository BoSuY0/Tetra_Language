package lower

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/testkit/clonecheck"
)

var asyncAffinePlanSetsV4 = []string{
	"compiler_async_resource_pack/lib/async_resources.tetra",
	"compiler_async_resource_wrapper_pack/lib/async_wrappers.tetra",
	"compiler_async_generic_resource_pack/lib/async_generics.tetra",
	"compiler_async_throw_resource_pack/lib/async_throw_resources.tetra",
	"compiler_async_throw_resource_wrapper_pack/lib/async_throw_wrappers.tetra",
	"compiler_async_throw_generic_resource_pack/lib/async_throw_generics.tetra",
}

// asyncAffinePlanCertificatesV4 checks sets 12-17 and returns every P8
// certificate, sorted by function id.
func asyncAffinePlanCertificatesV4(
	t *testing.T,
) []semantics.AsyncAffineHandleLifetimeCertificateV4 {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	var out []semantics.AsyncAffineHandleLifetimeCertificateV4
	for _, path := range asyncAffinePlanSetsV4 {
		raw, err := os.ReadFile(filepath.Join(root, "examples/microservices", path))
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw) + "\nfunc main() -> Int\nuses alloc, capability, mem, runtime:\n" +
			"    return fallback()\n"
		file, err := frontend.ParseFile([]byte(source), filepath.Base(path))
		if err != nil {
			t.Fatalf("%s: parse: %v", path, err)
		}
		checked, err := semantics.CheckWorldOpt(&module.World{
			EntryModule: file.Module,
			Files:       []*frontend.FileAST{file},
			ByModule:    map[string]*frontend.FileAST{file.Module: file},
		}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
		if err != nil {
			t.Fatalf("%s: check: %v", path, err)
		}
		for _, fn := range checked.Funcs {
			if !fn.Async || !strings.HasPrefix(fn.Name, file.Module+".") {
				continue
			}
			certificate, err := semantics.BuildAsyncAffineHandleLifetimeCertificateV4(checked,
				fn.Name)
			if err != nil {
				continue
			}
			if err := semantics.ValidateAsyncAffineHandleLifetimeCertificateV4(checked,
				certificate); err != nil {
				t.Fatalf("%s: validate certificate: %v", fn.Name, err)
			}
			out = append(out, certificate)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FunctionID < out[j].FunctionID })
	if len(out) != 24 {
		t.Fatalf("sets 12-17 certify %d Tasks, want 24", len(out))
	}
	return out
}

func mustAsyncAffinePlanV4(
	t *testing.T,
	certificate semantics.AsyncAffineHandleLifetimeCertificateV4,
) AsyncAffineHandlePlanV4 {
	t.Helper()
	plan, err := PlanAsyncAffineHandleCarrierV4(certificate)
	if err != nil {
		t.Fatalf("%s: plan: %v", certificate.FunctionID, err)
	}
	if err := ValidateAsyncAffineHandlePlanV4(certificate, plan); err != nil {
		t.Fatalf("%s: validate plan: %v", certificate.FunctionID, err)
	}
	return plan
}

func cloneAsyncAffinePlanV4(plan AsyncAffineHandlePlanV4) AsyncAffineHandlePlanV4 {
	plan.Leaves = slices.Clone(plan.Leaves)
	for i := range plan.Leaves {
		plan.Leaves[i].Drop = slices.Clone(plan.Leaves[i].Drop)
	}
	plan.Paths = slices.Clone(plan.Paths)
	for i := range plan.Paths {
		plan.Paths[i].Steps = slices.Clone(plan.Paths[i].Steps)
	}
	return plan
}

func cloneAsyncAffinePlanJSONV4(
	t *testing.T, plan AsyncAffineHandlePlanV4,
) AsyncAffineHandlePlanV4 {
	t.Helper()
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var out AsyncAffineHandlePlanV4
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func requireAsyncAffinePlanCloneV4(t *testing.T, plan AsyncAffineHandlePlanV4) {
	t.Helper()
	wire := cloneAsyncAffinePlanJSONV4(t, plan)
	cloned := cloneAsyncAffinePlanV4(plan)
	if !reflect.DeepEqual(cloned, wire) {
		t.Fatalf("%s: typed copy does not match JSON round trip", plan.FunctionID)
	}
	clonecheck.Scribble(t, &cloned)
	if !reflect.DeepEqual(plan, wire) {
		t.Fatalf("%s: changing the typed copy changed its source", plan.FunctionID)
	}
}

func TestAsyncAffinePlanCloneV4(t *testing.T) {
	var filled AsyncAffineHandlePlanV4
	clonecheck.Fill(t, &filled)
	for _, test := range []struct {
		name string
		plan AsyncAffineHandlePlanV4
	}{
		{name: "all fields populated", plan: filled},
		{name: "nil slices"},
		{name: "empty slices", plan: AsyncAffineHandlePlanV4{
			Leaves: make([]AsyncAffinePlanLeafV4, 0, 2),
			Paths:  make([]AsyncAffinePlanPathV4, 0, 2),
		}},
		{name: "nested nil empty and omitted fields", plan: AsyncAffineHandlePlanV4{
			Leaves: []AsyncAffinePlanLeafV4{
				{}, {Drop: make([]runtimeabi.AsyncAffineDropOpV4, 0, 2)},
			},
			Paths: []AsyncAffinePlanPathV4{
				{},
				{Steps: make([]AsyncAffinePlanStepV4, 0, 2)},
				{Steps: []AsyncAffinePlanStepV4{{}}},
			},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			requireAsyncAffinePlanCloneV4(t, test.plan)
		})
	}
}

func asyncAffinePlanPathV4(
	t *testing.T,
	plan AsyncAffineHandlePlanV4,
	side string,
	name string,
) []AsyncAffinePlanPathV4 {
	t.Helper()
	var out []AsyncAffinePlanPathV4
	for _, path := range plan.Paths {
		if path.Side == side && path.Name == name {
			out = append(out, path)
		}
	}
	return out
}

// asyncAffineLedgerRowV4 is one modeled legacy right with its carrier claim.
type asyncAffineLedgerRowV4 struct {
	live    bool
	claimed bool
	cleared bool
	owner   string
	drops   int
	moves   int
	next    int
}

// asyncAffineLedgerV4 replays plan steps over modeled legacy rights. A birth,
// a copied claim, a move without a cleared source claim, a duplicate move,
// an out-of-order drop operation, or a second drop is a fatal ownership fault.
type asyncAffineLedgerV4 struct {
	leaves map[string]AsyncAffinePlanLeafV4
	rows   map[string]*asyncAffineLedgerRowV4
}

func newAsyncAffineLedgerV4(plan AsyncAffineHandlePlanV4) *asyncAffineLedgerV4 {
	ledger := &asyncAffineLedgerV4{
		leaves: map[string]AsyncAffinePlanLeafV4{},
		rows:   map[string]*asyncAffineLedgerRowV4{},
	}
	for _, leaf := range plan.Leaves {
		ledger.leaves[leaf.Name] = leaf
		row := &asyncAffineLedgerRowV4{live: true, owner: "frame"}
		if strings.HasPrefix(leaf.Name, "site:") {
			row.claimed, row.owner = true, "carrier"
		}
		ledger.rows[leaf.Name] = row
	}
	return ledger
}

func (l *asyncAffineLedgerV4) run(steps []AsyncAffinePlanStepV4) error {
	for _, step := range steps {
		if err := l.apply(step); err != nil {
			return fmt.Errorf("%s %s: %w", step.Kind, step.Leaf, err)
		}
	}
	return nil
}

func (l *asyncAffineLedgerV4) apply(step AsyncAffinePlanStepV4) error {
	if step.Births != 0 {
		return fmt.Errorf("fatal: a carrier step births a resource")
	}
	row := l.rows[step.Leaf]
	switch step.Kind {
	case AsyncAffineStepInstallClaimV4:
		if row == nil || !row.live {
			return fmt.Errorf("fatal: claim on a stale legacy row")
		}
		if row.claimed {
			return fmt.Errorf("fatal: copied claim")
		}
		row.claimed, row.owner = true, "carrier"
		row.moves++
	case AsyncAffineStepClearSourceV4:
		if row == nil || !row.claimed || row.owner != "carrier" {
			return fmt.Errorf("fatal: clear without a carrier claim")
		}
		row.cleared = true
	case AsyncAffineStepCommitMoveV4:
		if row == nil || !row.cleared {
			return fmt.Errorf("fatal: move without a cleared source claim")
		}
		if row.owner == "caller" {
			return fmt.Errorf("fatal: duplicate move")
		}
		row.owner = "caller"
		row.moves++
	case AsyncAffineStepLegacyDropV4:
		if row == nil {
			return fmt.Errorf("fatal: drop of an unknown leaf")
		}
		if step.Guard == AsyncAffineGuardOwnedV4 && row.owner != "frame" {
			return nil
		}
		leaf := l.leaves[step.Leaf]
		if row.next >= len(leaf.Drop) || leaf.Drop[row.next] != step.Op {
			if !row.live {
				return fmt.Errorf("fatal: second drop")
			}
			return fmt.Errorf("fatal: drop op %s out of order", step.Op)
		}
		row.next++
		if step.Releases == 1 {
			if !row.live || row.next != len(leaf.Drop) {
				return fmt.Errorf("fatal: second drop")
			}
			row.live = false
			row.drops++
		}
	}
	return nil
}

func TestAsyncAffineHandleCarrierV4PlanMoveNoBirth(t *testing.T) {
	certificates := asyncAffinePlanCertificatesV4(t)
	mutations, rejected := 0, 0
	for _, certificate := range certificates {
		plan := mustAsyncAffinePlanV4(t, certificate)
		requireAsyncAffinePlanCloneV4(t, plan)
		if plan.Selection != "NONE" || plan.Status != "UNSELECTED_CONTRACT" {
			t.Fatalf("%s: plan is selected", plan.FunctionID)
		}
		for _, path := range plan.Paths {
			for _, step := range path.Steps {
				if step.Births != 0 {
					t.Fatalf("%s %s: step %s births", plan.FunctionID, path.Name, step.Kind)
				}
			}
		}
		success := asyncAffinePlanPathV4(t, plan, AsyncAffinePlanSideProducerV4, "success")
		if len(success) != 1 {
			t.Fatalf("%s: %d success paths", plan.FunctionID, len(success))
		}
		ledger := newAsyncAffineLedgerV4(plan)
		if err := ledger.run(success[0].Steps); err != nil {
			t.Fatalf("%s: success: %v", plan.FunctionID, err)
		}
		result := ledger.rows[AsyncAffineLeafResultV4]
		if !result.live || result.drops != 0 || result.moves != 1 || result.owner != "carrier" {
			t.Fatalf("%s: success result row %+v", plan.FunctionID, *result)
		}
		if err := ledger.run(success[0].Steps); err == nil ||
			!strings.Contains(err.Error(), "copied claim") {
			t.Fatalf("%s: second install: %v", plan.FunctionID, err)
		}
		joins := asyncAffinePlanPathV4(t, plan, AsyncAffinePlanSideConsumerV4, "join_success")
		if len(joins) == 0 || len(joins) != len(certificate.AwaitSites) {
			t.Fatalf("%s: %d join paths for %d await sites", plan.FunctionID, len(joins),
				len(certificate.AwaitSites))
		}
		for _, join := range joins {
			ledger := newAsyncAffineLedgerV4(plan)
			if err := ledger.run(join.Steps); err != nil {
				t.Fatalf("%s: join: %v", plan.FunctionID, err)
			}
			row := ledger.rows["site:"+join.Site]
			if !row.live || row.drops != 0 || row.moves != 1 || row.owner != "caller" {
				t.Fatalf("%s: joined row %+v", plan.FunctionID, *row)
			}
			move := join.Steps[len(join.Steps)-2]
			if err := ledger.apply(move); err == nil ||
				!strings.Contains(err.Error(), "duplicate move") {
				t.Fatalf("%s: duplicate move: %v", plan.FunctionID, err)
			}
			unclear := newAsyncAffineLedgerV4(plan)
			if err := unclear.apply(move); err == nil ||
				!strings.Contains(err.Error(), "without a cleared") {
				t.Fatalf("%s: move without clear: %v", plan.FunctionID, err)
			}
			birth := join.Steps[len(join.Steps)-2]
			birth.Births = 1
			if err := newAsyncAffineLedgerV4(plan).apply(birth); err == nil {
				t.Fatalf("%s: birth was accepted", plan.FunctionID)
			}
		}
		count, refused := asyncAffinePlanMutationsV4(t, certificate, plan)
		mutations += count
		rejected += refused
	}
	if mutations == 0 || rejected != mutations {
		t.Fatalf("plan mutations rejected %d of %d", rejected, mutations)
	}
	t.Logf("plans=%d plan_mutations=%d rejected=%d", len(certificates), mutations, rejected)
}

// asyncAffinePlanMutationsV4 applies every single-field plan mutation, both
// with the stale digest and restamped, and counts the validator refusals.
func asyncAffinePlanMutationsV4(
	t *testing.T,
	certificate semantics.AsyncAffineHandleLifetimeCertificateV4,
	plan AsyncAffineHandlePlanV4,
) (int, int) {
	t.Helper()
	var edits []func(*AsyncAffineHandlePlanV4)
	add := func(edit func(*AsyncAffineHandlePlanV4)) { edits = append(edits, edit) }
	add(func(p *AsyncAffineHandlePlanV4) { p.Schema += "x" })
	add(func(p *AsyncAffineHandlePlanV4) { p.Status = "SELECTED" })
	add(func(p *AsyncAffineHandlePlanV4) { p.Selection = "DEFAULT" })
	add(func(p *AsyncAffineHandlePlanV4) { p.FunctionID += "x" })
	add(func(p *AsyncAffineHandlePlanV4) { p.CarrierContract += "x" })
	add(func(p *AsyncAffineHandlePlanV4) { p.CertificateDigest += "x" })
	add(func(p *AsyncAffineHandlePlanV4) { p.Throwing = !p.Throwing })
	ops := []runtimeabi.AsyncAffineDropOpV4{
		runtimeabi.AsyncAffineDropConsumeActorRightV4, runtimeabi.AsyncAffineDropCancelTaskV4,
		runtimeabi.AsyncAffineDropDrainTaskV4, runtimeabi.AsyncAffineDropCancelGroupV4,
		runtimeabi.AsyncAffineDropDrainGroupV4, runtimeabi.AsyncAffineDropCloseGroupV4,
		"stop_actor",
	}
	for index := range plan.Leaves {
		index := index
		add(func(p *AsyncAffineHandlePlanV4) {
			p.Leaves = append(p.Leaves[:index:index], p.Leaves[index+1:]...)
		})
		add(func(p *AsyncAffineHandlePlanV4) { p.Leaves[index].Name += "x" })
		add(func(p *AsyncAffineHandlePlanV4) { p.Leaves[index].Kind = p.Leaves[index].Kind%3 + 1 })
		add(func(p *AsyncAffineHandlePlanV4) { p.Leaves[index].Wrapper += "x" })
		add(func(p *AsyncAffineHandlePlanV4) { p.Leaves[index].LayoutDigest += "x" })
		add(func(p *AsyncAffineHandlePlanV4) { p.Leaves[index].Drop = p.Leaves[index].Drop[1:] })
		add(func(p *AsyncAffineHandlePlanV4) {
			p.Leaves[index].Drop = append(p.Leaves[index].Drop, "stop_actor")
		})
	}
	names := append(append([]string(nil), AsyncAffineProducerPathsV4...),
		AsyncAffineConsumerPathsV4...)
	guards := []string{"", AsyncAffineGuardPresentV4, AsyncAffineGuardOwnedV4}
	kinds := []AsyncAffineStepKindV4{
		AsyncAffineStepInstallClaimV4, AsyncAffineStepWriteCarrierV4,
		AsyncAffineStepWriteErrorV4, AsyncAffineStepCommitOutcomeV4, AsyncAffineStepClaimV4,
		AsyncAffineStepExcludeReadersV4, AsyncAffineStepValidateV4, AsyncAffineStepReadErrorV4,
		AsyncAffineStepClearSourceV4, AsyncAffineStepCommitMoveV4, AsyncAffineStepLegacyDropV4,
		AsyncAffineStepReleaseEnvelopeV4, AsyncAffineStepReleaseFrameV4,
	}
	outcomes := []AsyncAffineOutcomeV4{
		AsyncAffineOutcomeNoneV4, AsyncAffineOutcomeSuccessV4,
		AsyncAffineOutcomeSourceFailedV4, AsyncAffineOutcomeConstructionFailedV4,
		AsyncAffineOutcomeCancelledV4,
	}
	for pathIndex, path := range plan.Paths {
		pathIndex := pathIndex
		add(func(p *AsyncAffineHandlePlanV4) {
			p.Paths = append(p.Paths[:pathIndex:pathIndex], p.Paths[pathIndex+1:]...)
		})
		add(func(p *AsyncAffineHandlePlanV4) {
			p.Paths = append(p.Paths[:pathIndex+1:pathIndex+1], p.Paths[pathIndex:]...)
		})
		add(func(p *AsyncAffineHandlePlanV4) { p.Paths[pathIndex].Site += "x" })
		add(func(p *AsyncAffineHandlePlanV4) { p.Paths[pathIndex].Side += "x" })
		for _, name := range names {
			name := name
			add(func(p *AsyncAffineHandlePlanV4) { p.Paths[pathIndex].Name = name })
		}
		for _, outcome := range outcomes {
			outcome := outcome
			add(func(p *AsyncAffineHandlePlanV4) { p.Paths[pathIndex].Outcome = outcome })
		}
		for stepIndex := range path.Steps {
			stepIndex := stepIndex
			at := func(p *AsyncAffineHandlePlanV4) *AsyncAffinePlanStepV4 {
				return &p.Paths[pathIndex].Steps[stepIndex]
			}
			add(func(p *AsyncAffineHandlePlanV4) {
				steps := p.Paths[pathIndex].Steps
				p.Paths[pathIndex].Steps = append(steps[:stepIndex:stepIndex],
					steps[stepIndex+1:]...)
			})
			add(func(p *AsyncAffineHandlePlanV4) {
				steps := p.Paths[pathIndex].Steps
				p.Paths[pathIndex].Steps = append(steps[:stepIndex+1:stepIndex+1],
					steps[stepIndex:]...)
			})
			add(func(p *AsyncAffineHandlePlanV4) {
				steps := p.Paths[pathIndex].Steps
				if stepIndex+1 < len(steps) {
					steps[stepIndex], steps[stepIndex+1] = steps[stepIndex+1], steps[stepIndex]
				}
			})
			add(func(p *AsyncAffineHandlePlanV4) { at(p).Births = 1 })
			add(func(p *AsyncAffineHandlePlanV4) { at(p).Moves = 1 - at(p).Moves })
			add(func(p *AsyncAffineHandlePlanV4) { at(p).Moves = 2 })
			add(func(p *AsyncAffineHandlePlanV4) { at(p).Releases = 1 - at(p).Releases })
			add(func(p *AsyncAffineHandlePlanV4) { at(p).Leaf += "x" })
			for _, leaf := range plan.Leaves {
				leaf := leaf.Name
				add(func(p *AsyncAffineHandlePlanV4) { at(p).Leaf = leaf })
			}
			for _, op := range ops {
				op := op
				add(func(p *AsyncAffineHandlePlanV4) { at(p).Op = op })
			}
			for _, guard := range guards {
				guard := guard
				add(func(p *AsyncAffineHandlePlanV4) { at(p).Guard = guard })
			}
			for _, kind := range kinds {
				kind := kind
				add(func(p *AsyncAffineHandlePlanV4) { at(p).Kind = kind })
			}
			for _, outcome := range outcomes {
				outcome := outcome
				add(func(p *AsyncAffineHandlePlanV4) { at(p).Outcome = outcome })
			}
		}
	}
	count, refused := 0, 0
	for _, edit := range edits {
		for _, restamp := range []bool{false, true} {
			mutated := cloneAsyncAffinePlanV4(plan)
			edit(&mutated)
			if restamp {
				digest, err := asyncAffinePlanDigestV4(mutated)
				if err != nil {
					t.Fatal(err)
				}
				mutated.Digest = digest
			}
			if reflect.DeepEqual(mutated, plan) {
				continue
			}
			count++
			if err := ValidateAsyncAffineHandlePlanV4(certificate, mutated); err != nil {
				refused++
			} else {
				t.Errorf("%s: accepted mutated plan %+v", plan.FunctionID, mutated.Paths)
			}
		}
	}
	return count, refused
}

func TestAsyncAffineHandleCarrierV4PlanLegacyDropPaths(t *testing.T) {
	exact := map[runtimeabi.AsyncAffineKindV4]string{
		1: "cancel_legacy_task,drain_legacy_task",
		2: "consume_actor_right",
		3: "cancel_legacy_group,drain_legacy_group,close_legacy_group",
	}
	kinds := map[runtimeabi.AsyncAffineKindV4]int{}
	paths := map[string]int{}
	for _, certificate := range asyncAffinePlanCertificatesV4(t) {
		plan := mustAsyncAffinePlanV4(t, certificate)
		leaves := map[string]AsyncAffinePlanLeafV4{}
		for _, leaf := range plan.Leaves {
			leaves[leaf.Name] = leaf
		}
		for _, path := range plan.Paths {
			paths[path.Side+"/"+path.Name]++
			drops := map[string][]string{}
			for _, step := range path.Steps {
				if step.Kind == AsyncAffineStepLegacyDropV4 {
					drops[step.Leaf] = append(drops[step.Leaf], string(step.Op))
				}
			}
			for leaf, ops := range drops {
				kind := leaves[leaf].Kind
				if strings.Join(ops, ",") != exact[kind] {
					t.Fatalf("%s %s: %s drop %v, want %s", plan.FunctionID, path.Name, leaf, ops,
						exact[kind])
				}
				kinds[kind]++
			}
			site := "site:" + path.Site
			var want []string
			switch path.Name {
			case "success", "source_failed", "construction_failed", "cancel_before_publication":
				for _, value := range certificate.AffineFrameValues() {
					want = append(want, "frame:"+value.Name)
				}
			case "cancel_after_candidate_commit":
				want = []string{AsyncAffineLeafResultV4}
				for _, value := range certificate.AffineFrameValues() {
					want = append(want, "frame:"+value.Name)
				}
			case "unobserved", "caller_unwind":
				want = []string{site}
			}
			var got []string
			for leaf := range drops {
				got = append(got, leaf)
			}
			sort.Strings(got)
			sort.Strings(want)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("%s %s: drops %v, want %v", plan.FunctionID, path.Name, got, want)
			}
			ledger := newAsyncAffineLedgerV4(plan)
			if err := ledger.run(path.Steps); err != nil {
				t.Fatalf("%s %s: %v", plan.FunctionID, path.Name, err)
			}
			for _, leaf := range want {
				if strings.HasPrefix(leaf, "frame:") {
					continue
				}
				if row := ledger.rows[leaf]; row.live || row.drops != 1 {
					t.Fatalf("%s %s: %s row %+v", plan.FunctionID, path.Name, leaf, *row)
				}
			}
			if path.Name == "unobserved" || path.Name == "caller_unwind" {
				if err := ledger.run(path.Steps); err == nil ||
					!strings.Contains(err.Error(), "second drop") {
					t.Fatalf("%s %s: second drop: %v", plan.FunctionID, path.Name, err)
				}
			}
		}
	}
	for kind, ops := range exact {
		if kinds[kind] == 0 {
			t.Fatalf("no %s drop was planned", ops)
		}
	}
	for _, name := range AsyncAffineProducerPathsV4 {
		if paths[AsyncAffinePlanSideProducerV4+"/"+name] == 0 {
			t.Fatalf("no producer %s path", name)
		}
	}
	for _, name := range AsyncAffineConsumerPathsV4 {
		if paths[AsyncAffinePlanSideConsumerV4+"/"+name] == 0 {
			t.Fatalf("no consumer %s path", name)
		}
	}
	if paths["producer/source_failed"] != 12 || paths["consumer/join_failed"] == 0 {
		t.Fatalf("throwing paths %v", paths)
	}
	t.Logf("drops by kind=%v paths=%v", kinds, paths)
}

func TestAsyncAffineHandleCarrierV4HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/internal/runtimeabi/async_affine_handle_carrier_v4.go": true,
		"compiler/internal/semantics/async_affine_handle_lifetime_v4.go": true,
		"compiler/internal/lower/async_affine_handle_carrier_v4.go":      true,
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
			text := string(raw)
			if !strings.Contains(text, "AsyncAffine") {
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
		t.Fatalf("only %d production files were scanned", scanned)
	}
	if runtimeabi.AsyncAffineHandleSelectionV4 != "NONE" ||
		runtimeabi.AsyncAffineHandleStatusV4 != "UNSELECTED_CONTRACT" {
		t.Fatal("legacy affine handle carriers are selected")
	}
	t.Logf("scanned %d production files for %d exported names", scanned, len(names))
}
