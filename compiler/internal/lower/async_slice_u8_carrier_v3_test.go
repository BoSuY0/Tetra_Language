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

const asyncSliceU8PlanFixtureV3 = `
enum LeaseErr:
    case failed

async func pass(bytes: borrow []u8) -> []u8
uses alloc, mem:
    return core.slice_copy_u8(bytes)

async func pass_throw(bytes: borrow []u8, fail: Int) -> []u8 throws LeaseErr
uses alloc, mem:
    if fail == 1:
        throw LeaseErr.failed
    return core.slice_copy_u8(bytes)

async func make() -> []u8
uses alloc, mem:
    return core.make_u8(3)

async func sum_local(bytes: borrow []u8) -> Int
uses alloc, mem:
    let out: []u8 = await pass(bytes)
    return out[0]

async func relay(bytes: borrow []u8) -> []u8 throws LeaseErr
uses alloc, mem:
    let out: []u8 = try await pass_throw(bytes, 0)
    return out

async func relay_owned() -> []u8
uses alloc, mem:
    let out: []u8 = await make()
    return out

async func drop_mid() -> Int
uses alloc, mem:
    var src: []u8 = core.make_u8(3)
    let out: []u8 = await pass(src)
    drop(src)
    let again: []u8 = await pass(out)
    return again[0]

func main() -> Int:
    return 0
`

func asyncSliceU8PlanCertificateV3(
	t *testing.T,
	name string,
) semantics.AsyncBorrowLeaseCertificateV3 {
	t.Helper()
	prog, err := frontend.Parse([]byte(asyncSliceU8PlanFixtureV3))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name != name && !strings.HasSuffix(fn.Name, "."+name) {
			continue
		}
		certificate, err := semantics.BuildAsyncBorrowLeaseCertificateV3(checked, fn.Name)
		if err != nil {
			t.Fatalf("%s: certificate: %v", name, err)
		}
		err = semantics.ValidateAsyncBorrowLeaseCertificateV3(checked, certificate)
		if err != nil {
			t.Fatalf("%s: validate certificate: %v", name, err)
		}
		return certificate
	}
	t.Fatalf("function %q not found", name)
	return semantics.AsyncBorrowLeaseCertificateV3{}
}

func mustAsyncSliceU8PlanV3(
	t *testing.T,
	name string,
) (semantics.AsyncBorrowLeaseCertificateV3, AsyncSliceU8CarrierPlanV3) {
	t.Helper()
	certificate := asyncSliceU8PlanCertificateV3(t, name)
	plan, err := PlanAsyncSliceU8CarrierV3(certificate)
	if err != nil {
		t.Fatalf("%s: plan: %v", name, err)
	}
	if err := ValidateAsyncSliceU8CarrierPlanV3(certificate, plan); err != nil {
		t.Fatalf("%s: validate plan: %v", name, err)
	}
	if plan.Status != "UNSELECTED_CONTRACT" || plan.Selection != "NONE" ||
		plan.CertificateDigest != certificate.Digest || plan.Digest == "" {
		t.Fatalf("%s: incomplete plan %#v", name, plan)
	}
	return certificate, plan
}

func asyncSliceU8PlanKindsV3(path AsyncSliceU8PlanPathV3) string {
	kinds := make([]string, 0, len(path.Steps))
	for _, step := range path.Steps {
		label := string(step.Kind)
		if step.Lease != "" {
			label += "@" + step.Lease
		}
		kinds = append(kinds, label)
	}
	return strings.Join(kinds, " ")
}

func asyncSliceU8PlanCountsV3(path AsyncSliceU8PlanPathV3) (int, int) {
	births, releases := 0, 0
	for _, step := range path.Steps {
		births += step.Births
		releases += step.Releases
	}
	return births, releases
}

func asyncSliceU8PlanFindV3(
	t *testing.T,
	plan AsyncSliceU8CarrierPlanV3,
	side string,
	site string,
	name string,
) int {
	t.Helper()
	for index, path := range plan.Paths {
		if path.Side == side && path.Name == name && (site == "" || path.Site == site) {
			return index
		}
	}
	t.Fatalf("path %s %s %s missing", side, site, name)
	return -1
}

func cloneAsyncSliceU8PlanV3(plan AsyncSliceU8CarrierPlanV3) AsyncSliceU8CarrierPlanV3 {
	clone := plan
	clone.Paths = make([]AsyncSliceU8PlanPathV3, len(plan.Paths))
	for index, path := range plan.Paths {
		clone.Paths[index] = path
		clone.Paths[index].Steps = append([]AsyncSliceU8PlanStepV3{}, path.Steps...)
	}
	return clone
}

func TestAsyncSliceU8CarrierV3PlanMovesWithoutBirth(t *testing.T) {
	certificate, plan := mustAsyncSliceU8PlanV3(t, "sum_local")
	site := certificate.AwaitSites[0].NodeID
	join := plan.Paths[asyncSliceU8PlanFindV3(t, plan, "consumer", site, "join_success")]
	if got := asyncSliceU8PlanKindsV3(join); got !=
		"preflight claim validate_candidate commit_move end_lease@lease:0000" {
		t.Fatalf("sum_local join = %s", got)
	}
	if births, releases := asyncSliceU8PlanCountsV3(join); births != 0 || releases != 0 {
		t.Fatalf("sum_local join births=%d releases=%d", births, releases)
	}
	for _, path := range plan.Paths {
		if path.Side == "producer" {
			t.Fatalf("scalar Task sum_local has producer path %s", path.Name)
		}
	}
	busy := plan.Paths[asyncSliceU8PlanFindV3(t, plan, "consumer", site, "join_busy")]
	if got := asyncSliceU8PlanKindsV3(busy); got != "preflight preserve_task" {
		t.Fatalf("busy join = %s", got)
	}

	_, relay := mustAsyncSliceU8PlanV3(t, "relay")
	births := map[string]int{}
	for _, path := range relay.Paths {
		count, _ := asyncSliceU8PlanCountsV3(path)
		births[path.Side+":"+path.Name] += count
		if path.Side == "producer" &&
			path.Steps[len(path.Steps)-1].Kind != AsyncSliceU8StepCommitOutcomeV3 {
			t.Fatalf("relay %s does not write the outcome last", path.Name)
		}
	}
	success := relay.Paths[asyncSliceU8PlanFindV3(t, relay, "producer", "", "success")]
	if got := asyncSliceU8PlanKindsV3(success); got !=
		"birth_result write_carrier commit_outcome" {
		t.Fatalf("relay producer success = %s", got)
	}
	if births["producer:success"] != 1 || births["consumer:join_success"] != 0 ||
		births["producer:source_failed"] != 0 || births["producer:cancelled"] != 0 {
		t.Fatalf("relay births = %v", births)
	}
	_, owned := mustAsyncSliceU8PlanV3(t, "relay_owned")
	names := []string{}
	for _, path := range owned.Paths {
		names = append(names, path.Side+":"+path.Name)
	}
	if strings.Contains(strings.Join(names, ","), "source_failed") {
		t.Fatalf("nonthrowing relay_owned has a source_failed path: %v", names)
	}
	ownedJoin := owned.Paths[asyncSliceU8PlanFindV3(t, owned, "consumer", "", "join_success")]
	if got := asyncSliceU8PlanKindsV3(ownedJoin); got !=
		"preflight claim validate_candidate commit_move" {
		t.Fatalf("relay_owned join = %s", got)
	}
}

func TestAsyncSliceU8CarrierV3PlanReleasesUnobservedOnce(t *testing.T) {
	certificate, plan := mustAsyncSliceU8PlanV3(t, "drop_mid")
	if len(certificate.AwaitSites) != 2 || len(certificate.Leases) != 2 {
		t.Fatalf("drop_mid certificate = %#v", certificate)
	}
	for index, site := range certificate.AwaitSites {
		lease := certificate.Leases[index].ID
		for _, name := range AsyncSliceU8TeardownPathsV3 {
			path := plan.Paths[asyncSliceU8PlanFindV3(t, plan, "consumer", site.NodeID, name)]
			want := "claim_children release_result end_lease@" + lease + " release_frame"
			if got := asyncSliceU8PlanKindsV3(path); got != want {
				t.Fatalf("%s %s = %s, want %s", site.NodeID, name, got, want)
			}
			if births, releases := asyncSliceU8PlanCountsV3(path); births != 0 || releases != 1 {
				t.Fatalf("%s %s births=%d releases=%d", site.NodeID, name, births, releases)
			}
		}
	}
	_, relay := mustAsyncSliceU8PlanV3(t, "relay")
	cancelled := relay.Paths[asyncSliceU8PlanFindV3(t, relay, "producer", "", "cancelled")]
	if got := asyncSliceU8PlanKindsV3(cancelled); got !=
		"release_unselected_success write_zero_span write_detail commit_outcome" {
		t.Fatalf("relay cancelled = %s", got)
	}

	type mutation struct {
		family string
		plan   AsyncSliceU8CarrierPlanV3
	}
	mutations := []mutation{}
	add := func(
		family string,
		base AsyncSliceU8CarrierPlanV3,
		mutate func(*AsyncSliceU8CarrierPlanV3),
	) {
		for _, restamp := range []bool{false, true} {
			next := cloneAsyncSliceU8PlanV3(base)
			mutate(&next)
			if restamp {
				digest, err := asyncSliceU8PlanDigestV3(next)
				if err != nil {
					t.Fatal(err)
				}
				next.Digest = digest
			}
			mutations = append(mutations, mutation{family, next})
		}
	}
	for _, base := range []AsyncSliceU8CarrierPlanV3{plan, relay} {
		for pathIndex, path := range base.Paths {
			pathIndex := pathIndex
			for stepIndex, step := range path.Steps {
				stepIndex := stepIndex
				add("drop_step", base, func(p *AsyncSliceU8CarrierPlanV3) {
					steps := p.Paths[pathIndex].Steps
					p.Paths[pathIndex].Steps = append(steps[:stepIndex:stepIndex],
						steps[stepIndex+1:]...)
				})
				add("duplicate_step", base, func(p *AsyncSliceU8CarrierPlanV3) {
					steps := p.Paths[pathIndex].Steps
					p.Paths[pathIndex].Steps = append(steps[:stepIndex+1:stepIndex+1],
						steps[stepIndex:]...)
				})
				add("birth", base, func(p *AsyncSliceU8CarrierPlanV3) {
					p.Paths[pathIndex].Steps[stepIndex].Births++
				})
				add("release", base, func(p *AsyncSliceU8CarrierPlanV3) {
					p.Paths[pathIndex].Steps[stepIndex].Releases++
				})
				if step.Releases != 0 {
					add("unreleased", base, func(p *AsyncSliceU8CarrierPlanV3) {
						p.Paths[pathIndex].Steps[stepIndex].Releases = 0
					})
				}
				if stepIndex+1 < len(path.Steps) {
					add("reorder", base, func(p *AsyncSliceU8CarrierPlanV3) {
						steps := p.Paths[pathIndex].Steps
						steps[stepIndex], steps[stepIndex+1] = steps[stepIndex+1], steps[stepIndex]
					})
				}
			}
			if path.Side == "producer" {
				for at := 0; at < len(path.Steps); at++ {
					at := at
					add("public_write", base, func(p *AsyncSliceU8CarrierPlanV3) {
						steps := p.Paths[pathIndex].Steps
						entry := AsyncSliceU8PlanStepV3{Kind: AsyncSliceU8StepWriteEntryV3}
						p.Paths[pathIndex].Steps = append(append(steps[:at:at], entry),
							steps[at:]...)
					})
				}
			}
			add("release_moved", base, func(p *AsyncSliceU8CarrierPlanV3) {
				step := AsyncSliceU8PlanStepV3{Kind: AsyncSliceU8StepReleaseResultV3, Releases: 1}
				p.Paths[pathIndex].Steps = append(p.Paths[pathIndex].Steps, step)
			})
			add("outcome", base, func(p *AsyncSliceU8CarrierPlanV3) {
				p.Paths[pathIndex].Outcome++
			})
			add("drop_path", base, func(p *AsyncSliceU8CarrierPlanV3) {
				p.Paths = append(p.Paths[:pathIndex:pathIndex], p.Paths[pathIndex+1:]...)
			})
		}
		add("identity", base, func(p *AsyncSliceU8CarrierPlanV3) { p.Status = "SELECTED" })
		add("identity", base, func(p *AsyncSliceU8CarrierPlanV3) { p.Selection = "DEFAULT" })
		add("identity", base, func(p *AsyncSliceU8CarrierPlanV3) { p.CertificateDigest += "0" })
		add("identity", base, func(p *AsyncSliceU8CarrierPlanV3) { p.Throwing = !p.Throwing })
	}
	certificates := map[string]semantics.AsyncBorrowLeaseCertificateV3{
		plan.FunctionID:  certificate,
		relay.FunctionID: asyncSliceU8PlanCertificateV3(t, "relay"),
	}
	counts := map[string]int{}
	bySelf, total := 0, 0
	for _, item := range mutations {
		cert := certificates[item.plan.FunctionID]
		if ValidateAsyncSliceU8CarrierPlanV3(cert, item.plan) == nil {
			t.Fatalf("%s mutation accepted: %#v", item.family, item.plan)
		}
		counts[item.family]++
		total++
		for _, path := range item.plan.Paths {
			if asyncSliceU8ValidatePathV3(item.plan, path) != nil {
				bySelf++
				break
			}
		}
	}
	families := make([]string, 0, len(counts))
	for family := range counts {
		families = append(families, family)
	}
	sort.Strings(families)
	for _, family := range families {
		t.Logf("plan mutation family %s: %d rejected", family, counts[family])
	}
	t.Logf("plan mutations rejected: %d/%d (path invariants alone: %d)", total,
		len(mutations), bySelf)
}

func TestAsyncSliceU8CarrierV3HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	owned := map[string]bool{
		"compiler/internal/runtimeabi/async_slice_u8_carrier_v3.go": true,
		"compiler/internal/semantics/async_borrow_lease_v3.go":      true,
		"compiler/internal/lower/async_slice_u8_carrier_v3.go":      true,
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
			if !strings.Contains(text, "AsyncSliceU8") &&
				!strings.Contains(text, "AsyncBorrowLease") {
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
	if runtimeabi.AsyncSliceU8CarrierSelectionV3 != "NONE" {
		t.Fatal("set-7 carrier is selected")
	}
	t.Logf("scanned %d production files for %d exported names", scanned, len(names))
}
