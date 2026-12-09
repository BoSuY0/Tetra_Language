package linkcore

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/runtime/buildruntime/actors"
	"tetra_language/compiler/sema/semantics"
)

func TestAsyncAuthorityPermitV3RefusesWithoutSourceAndConsume(t *testing.T) {
	permit, err := prepareAsyncAuthorityPermitV3(asyncAuthorityPermitInputV3{})
	if err == nil || permit != nil ||
		!strings.Contains(err.Error(), "source binding is absent") {
		t.Fatalf("prepare = %v, %v; want source refusal", permit, err)
	}
	var none *asyncAuthorityPermitV3
	if grant, err := none.consumeV3(TaskAuthorityFinalInputV4{}, nil); err == nil ||
		grant != nil {
		t.Fatal("absent async authority permit was consumed")
	}
	origin, err := CaptureAsyncSourceOriginV3(nil, plir.AsyncNativeLifecycleCertificateV3{})
	if err == nil || origin != nil {
		t.Fatalf("capture without a replay leaf = %v, %v", origin, err)
	}
}

// No production file may create, join, or use the P3 permit. Each owner file
// itself must join twice (prepare and consume) and use C's permit once. No
// production file may prepare or consume C's v5 final permit.
func TestAsyncAuthorityPermitV3HasNoProductionCaller(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	guarded := map[string]bool{
		"prepareAsyncAuthorityPermitV3": true,
		"consumeV3":                     true,
		"asyncAuthorityJoinV3":          true,
		"asyncAuthorityClosedImageV3":   true,
		"asyncAuthoritySealV3":          true,
		"consumeForAsyncV4":             true,
		"readyV4":                       true,
		"BindAsyncSourceCodeV3":         true,
		// P3 v5 and C v5: the async permit, its join and C's async use.
		"prepareAsyncAuthorityPermitV5":     true,
		"consumeV5":                         true,
		"asyncAuthorityJoinV5":              true,
		"asyncAuthorityClosedImageV5":       true,
		"asyncAuthoritySealV5":              true,
		"consumeForAsyncV5":                 true,
		"readyV5":                           true,
		"issueAsyncV5":                      true,
		"useV5":                             true,
		"PrepareTaskAuthorityFinalPermitV5": true,
		"ConsumeV5":                         true,
	}
	owners := map[string]map[string]int{
		filepath.Join("internal", "linker", "linkcore", "async_authority_permit_v3.go"): {
			"asyncAuthorityJoinV3": 2, "asyncAuthorityClosedImageV3": 1,
			"asyncAuthoritySealV3": 2, "consumeForAsyncV4": 1, "readyV4": 1,
		},
		filepath.Join("internal", "linker", "linkcore", "task_authority_final_v4.go"): {},
		filepath.Join("internal", "linker", "linkcore", "async_authority_permit_v5.go"): {
			"asyncAuthorityJoinV5": 2, "asyncAuthorityClosedImageV5": 1,
			"asyncAuthoritySealV5": 2, "consumeForAsyncV5": 1, "readyV5": 1,
			"issueAsyncV5": 1,
		},
		filepath.Join("internal", "linker", "linkcore", "task_authority_final_v5.go"): {
			"useV5": 2,
		},
	}
	seen := map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (entry.Name() == "testdata" ||
				strings.HasPrefix(entry.Name(), ".")) {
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
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		allowed, owner := owners[rel]
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			var name string
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if !guarded[name] {
				return true
			}
			if owner && allowed[name] > 0 {
				seen[rel+":"+name]++
			} else {
				t.Errorf("%s calls fail-closed P3 entry %s", rel, name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, calls := range owners {
		for name, want := range calls {
			if got := seen[rel+":"+name]; got != want {
				t.Errorf("scan saw %d %s calls in %s, want %d", got, name, rel, want)
			}
		}
	}
}

// asyncAuthoritySmokeTextV3 is examples/actors/async/async_smoke.tetra. Its caller
// root is the certified scalar Int root of the P3 lane.
const asyncAuthoritySmokeTextV3 = `async func answer() -> Int:
    return 42

async func caller() -> Int:
    let value: Int = await answer()
    return value

func main() -> Int:
    return 42
`

func asyncAuthorityCertificateForTestV3(t *testing.T) plir.AsyncNativeLifecycleCertificateV3 {
	t.Helper()
	file, err := frontend.ParseFile([]byte(asyncAuthoritySmokeTextV3), "async_smoke.tetra")
	if err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(checked, "caller")
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := plir.BuildAsyncNativeLifecycleCertificateV3(checked, program, source)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

func asyncAuthorityOriginForTestV3(t *testing.T) *AsyncSourceOriginV3 {
	t.Helper()
	certificate := asyncAuthorityCertificateForTestV3(t)
	leaf, err := actors.BuildAsyncSourceLeafV3(certificate)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := CaptureAsyncSourceOriginV3(leaf, certificate)
	if err != nil {
		t.Fatal(err)
	}
	return origin
}

// asyncAuthorityBindingForTestV3 lays the leaf Code and then each target's
// whole Code into one comparison buffer and binds every leaf edge. pick maps a
// target symbol to the object that must define it.
func asyncAuthorityBindingForTestV3(
	t *testing.T,
	origin *AsyncSourceOriginV3,
	pick func(name string) *tobj.Object,
) *AsyncSourceCodeBindingV3 {
	t.Helper()
	code := append([]byte(nil), origin.ObjectV3().Code...)
	var targets []AsyncSourcePatchTargetV3
	placed := map[*tobj.Object]int{}
	seen := map[string]bool{}
	for _, reloc := range origin.ObjectV3().Relocs {
		if seen[reloc.Name] {
			continue
		}
		seen[reloc.Name] = true
		object := pick(reloc.Name)
		if object == nil {
			t.Fatalf("no object defines %q", reloc.Name)
		}
		base, ok := placed[object]
		if !ok {
			for len(code)%16 != 0 {
				code = append(code, 0x90)
			}
			base = len(code)
			code = append(code, object.Code...)
			placed[object] = base
		}
		targets = append(targets, AsyncSourcePatchTargetV3{
			Name: reloc.Name, Object: object, CodeOffset: base,
		})
	}
	binding, err := BindAsyncSourceCodeV3(origin, code, 0, targets)
	if err != nil {
		t.Fatal(err)
	}
	return binding
}

// asyncAuthorityDefinerForTestV3 returns the one closed C object that defines
// name as a Code symbol.
func asyncAuthorityDefinerForTestV3(
	input TaskAuthorityFinalInputV4,
) func(name string) *tobj.Object {
	return func(name string) *tobj.Object {
		var found *tobj.Object
		for _, object := range taskAuthorityClosedForTestV4(input) {
			for _, symbol := range object.Symbols {
				if symbol.Name == name && symbol.Section == tobj.SymbolSectionCodeV1 {
					if found != nil {
						return nil
					}
					found = object
				}
			}
		}
		return found
	}
}

type asyncAuthorityFixtureV3 struct {
	c       *taskAuthorityFinalFixtureV4
	cPermit *TaskAuthorityFinalPermitV4
	origin  *AsyncSourceOriginV3
	binding *AsyncSourceCodeBindingV3
}

func newAsyncAuthorityFixtureV3(t *testing.T) *asyncAuthorityFixtureV3 {
	t.Helper()
	c := newTaskAuthorityFinalFixtureV4(t)
	cPermit, err := PrepareTaskAuthorityFinalPermitV4(c.input)
	if err != nil {
		t.Fatal(err)
	}
	origin := asyncAuthorityOriginForTestV3(t)
	binding := asyncAuthorityBindingForTestV3(t, origin, asyncAuthorityDefinerForTestV3(c.input))
	return &asyncAuthorityFixtureV3{c: c, cPermit: cPermit, origin: origin, binding: binding}
}

func (fixture *asyncAuthorityFixtureV3) inputV3() asyncAuthorityPermitInputV3 {
	return asyncAuthorityPermitInputV3{
		origin: fixture.origin, binding: fixture.binding,
		cPermit: fixture.cPermit, cInput: fixture.c.input,
	}
}

func asyncAuthorityWantV3(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// A complete C image with a READY permit and a binding whose every edge
// targets its closed C definer reaches the same-image join, which refuses:
// C's closed set has no async leaf role. Prepare never uses C's permit.
func TestAsyncAuthorityPermitV4JoinRefusesUnplacedLeafWithoutUsingC(t *testing.T) {
	t.Parallel()
	fixture := newAsyncAuthorityFixtureV3(t)
	if len(fixture.binding.PatchesV3()) != len(fixture.origin.ObjectV3().Relocs) {
		t.Fatal("binding does not patch every leaf edge")
	}
	for range 2 {
		permit, err := prepareAsyncAuthorityPermitV3(fixture.inputV3())
		if permit != nil || err == nil || err.Error() != AsyncAuthorityLeafUnplacedV3 {
			t.Fatalf("prepare = %p, %v; want the unplaced-leaf refusal", permit, err)
		}
	}
	if _, _, ready := fixture.cPermit.readyV4(); !ready {
		t.Fatal("async prepare used or erased C's permit")
	}
	if _, err := fixture.cPermit.ConsumeV4(fixture.c.input); err != nil {
		t.Fatalf("C permit after refused async prepare: %v", err)
	}
}

func TestAsyncAuthorityPermitV4DeniesEveryForeignInput(t *testing.T) {
	t.Parallel()
	fixture := newAsyncAuthorityFixtureV3(t)
	mutateCode := func(object *tobj.Object) func() {
		at := taskAuthorityFreeCodeByteForTestV4(t, object)
		object.Code[at] ^= 0x01
		return func() { object.Code[at] ^= 0x01 }
	}
	for _, tc := range []struct {
		name   string
		mutate func(*asyncAuthorityPermitInputV3) func()
		want   string
	}{
		{"absent_c_permit", func(input *asyncAuthorityPermitInputV3) func() {
			input.cPermit = nil
			return func() {}
		}, AsyncAuthorityCPermitAbsentV3},
		{"missing_b_producer", func(input *asyncAuthorityPermitInputV3) func() {
			input.cInput.Producer = nil
			return func() {}
		}, AsyncAuthorityCPermitForeignV3},
		{"missing_b_join", func(input *asyncAuthorityPermitInputV3) func() {
			input.cInput.Join = nil
			return func() {}
		}, AsyncAuthorityCPermitForeignV3},
		{"foreign_b_producer", func(input *asyncAuthorityPermitInputV3) func() {
			return mutateCode(input.cInput.Producer)
		}, "C v4 closed image: Task authority final v4: B producer origin"},
		{"foreign_b_join", func(input *asyncAuthorityPermitInputV3) func() {
			return mutateCode(input.cInput.Join)
		}, "C v4 closed image: Task authority final v4: B join origin"},
		{"relinked_image", func(input *asyncAuthorityPermitInputV3) func() {
			input.cInput.Image = taskAuthorityLinkForTestV4(t, fixture.c.objects)
			return func() {}
		}, AsyncAuthorityCPermitForeignV3},
		{"mutated_image", func(input *asyncAuthorityPermitInputV3) func() {
			text := input.cInput.Image.Text
			text[len(text)-1] ^= 0x01
			return func() { text[len(text)-1] ^= 0x01 }
		}, "C v4 closed image: Task authority final v4:"},
		{"mutated_origin", func(input *asyncAuthorityPermitInputV3) func() {
			code := input.origin.object.Code
			code[0] ^= 0x01
			return func() { code[0] ^= 0x01 }
		}, "async source origin v3: retained object changed"},
		{"mutated_binding", func(input *asyncAuthorityPermitInputV3) func() {
			code := input.binding.code
			code[0] ^= 0x01
			return func() { code[0] ^= 0x01 }
		}, "async source patch v3: retained Code changed"},
		{"foreign_binding_origin", func(input *asyncAuthorityPermitInputV3) func() {
			input.origin = asyncAuthorityOriginForTestV3(t)
			return func() {}
		}, "async authority v3: source binding is absent"},
		{"foreign_target", func(input *asyncAuthorityPermitInputV3) func() {
			definer := asyncAuthorityDefinerForTestV3(input.cInput)
			clones := map[*tobj.Object]*tobj.Object{}
			input.binding = asyncAuthorityBindingForTestV3(t, input.origin,
				func(name string) *tobj.Object {
					object := definer(name)
					if clones[object] == nil {
						clones[object] = taskAuthorityCloneObjectForTestV4(t, object)
					}
					return clones[object]
				})
			return func() {}
		}, "is not its C v4 closed definer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := fixture.inputV3()
			restore := tc.mutate(&input)
			permit, err := prepareAsyncAuthorityPermitV3(input)
			restore()
			if permit != nil {
				t.Fatal("foreign input yielded an async permit")
			}
			asyncAuthorityWantV3(t, err, tc.want)
		})
	}
	if _, _, ready := fixture.cPermit.readyV4(); !ready {
		t.Fatal("a refused async prepare used C's permit")
	}
	if _, err := fixture.cPermit.ConsumeV4(fixture.c.input); err != nil {
		t.Fatalf("C permit after refused async prepares: %v", err)
	}
	permit, err := prepareAsyncAuthorityPermitV3(fixture.inputV3())
	if permit != nil {
		t.Fatal("used C permit yielded an async permit")
	}
	asyncAuthorityWantV3(t, err, AsyncAuthorityCPermitUsedV3)
}

// readyAsyncAuthorityPermitForTestV3 builds the READY state that a successful
// prepare would retain. Prepare cannot reach it while C has no async leaf
// role, so the single-use consume contract is tested on this state.
func readyAsyncAuthorityPermitForTestV3(
	fixture *asyncAuthorityFixtureV3,
) *asyncAuthorityPermitV3 {
	_, digest, _ := fixture.cPermit.readyV4()
	return &asyncAuthorityPermitV3{
		state: asyncAuthorityPermitReadyV3, cPermit: fixture.cPermit,
		cInput: fixture.c.input, origin: fixture.origin, binding: fixture.binding,
		authoritySeal: asyncAuthoritySealV3(fixture.origin, fixture.binding, digest),
	}
}

func asyncAuthorityErasedV3(t *testing.T, permit *asyncAuthorityPermitV3) {
	t.Helper()
	if permit.state != asyncAuthorityPermitUsedV3 || permit.cPermit != nil ||
		!reflect.DeepEqual(permit.cInput, TaskAuthorityFinalInputV4{}) ||
		permit.origin != nil || permit.binding != nil ||
		permit.authoritySeal != ([32]byte{}) {
		t.Fatal("used async permit still retains its authority")
	}
}

func TestAsyncAuthorityPermitV4ConsumesCPermitExactlyOnce(t *testing.T) {
	t.Parallel()
	fixture := newAsyncAuthorityFixtureV3(t)
	permit := readyAsyncAuthorityPermitForTestV3(fixture)
	grant, err := permit.consumeV3(fixture.c.input, fixture.binding)
	if grant != nil || err == nil || err.Error() != AsyncAuthorityLeafUnplacedV3 {
		t.Fatalf("consume = %p, %v; want the unplaced-leaf refusal", grant, err)
	}
	asyncAuthorityErasedV3(t, permit)
	if fixture.cPermit.state != taskAuthorityPermitUsedV4 ||
		!reflect.DeepEqual(fixture.cPermit.input, TaskAuthorityFinalInputV4{}) {
		t.Fatal("async consume did not use and erase C's permit")
	}
	grant, err = permit.consumeV3(fixture.c.input, fixture.binding)
	if grant != nil {
		t.Fatal("second async consume returned a grant")
	}
	asyncAuthorityWantV3(t, err, "async authority v3: permit was already consumed")
	_, err = fixture.cPermit.ConsumeV4(fixture.c.input)
	asyncAuthorityWantV3(t, err, "Task authority final v4: permit was already used")
}

func TestAsyncAuthorityPermitV4ConsumeErasesBothOnForeignUse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mutate func(*asyncAuthorityFixtureV3) (TaskAuthorityFinalInputV4, *AsyncSourceCodeBindingV3)
		want   string
	}{
		{"relinked_image", func(f *asyncAuthorityFixtureV3) (
			TaskAuthorityFinalInputV4, *AsyncSourceCodeBindingV3,
		) {
			input := f.c.input
			input.Image = taskAuthorityLinkForTestV4(t, f.c.objects)
			return input, f.binding
		}, "async authority v3: C v4 permit use: Task authority final v4: " +
			"image or origin identity changed"},
		{"foreign_binding", func(f *asyncAuthorityFixtureV3) (
			TaskAuthorityFinalInputV4, *AsyncSourceCodeBindingV3,
		) {
			other := asyncAuthorityBindingForTestV3(t, f.origin,
				asyncAuthorityDefinerForTestV3(f.c.input))
			return f.c.input, other
		}, "async authority v3: retained authority identity changed"},
		{"absent_binding", func(f *asyncAuthorityFixtureV3) (
			TaskAuthorityFinalInputV4, *AsyncSourceCodeBindingV3,
		) {
			return f.c.input, nil
		}, "async authority v3: retained authority identity changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newAsyncAuthorityFixtureV3(t)
			permit := readyAsyncAuthorityPermitForTestV3(fixture)
			input, binding := tc.mutate(fixture)
			grant, err := permit.consumeV3(input, binding)
			if grant != nil {
				t.Fatal("foreign async consume returned a grant")
			}
			asyncAuthorityWantV3(t, err, tc.want)
			asyncAuthorityErasedV3(t, permit)
			if fixture.cPermit.state != taskAuthorityPermitUsedV4 {
				t.Fatal("foreign async consume left C's permit READY")
			}
		})
	}
}

type asyncAuthorityFixtureV5 struct {
	c       *taskAuthorityFinalFixtureV5
	cPermit *TaskAuthorityFinalPermitV5
	origin  *AsyncSourceOriginV3
	binding *AsyncSourceCodeBindingV3
}

// asyncAuthorityBindingForTestV5 binds the async leaf over a copy of the C v5
// final image Text: the leaf's call fields are cleared at its final placement
// and each target is its definer's final Code offset, so a correct binding
// rewrites exactly the linker's bytes.
func asyncAuthorityBindingForTestV5(
	t *testing.T,
	input TaskAuthorityFinalInputV5,
	pick func(name string) *tobj.Object,
) *AsyncSourceCodeBindingV3 {
	t.Helper()
	binding, err := asyncAuthorityBindV5(input, pick, 0)
	if err != nil {
		t.Fatal(err)
	}
	return binding
}

func asyncAuthorityBindV5(
	input TaskAuthorityFinalInputV5,
	pick func(name string) *tobj.Object,
	shift int,
) (*AsyncSourceCodeBindingV3, error) {
	image := input.Base.Image
	ledger := image.normalStackOriginLedgerV2.placement
	leaf, err := ledger.placementForV3(input.AsyncLeaf)
	if err != nil {
		return nil, err
	}
	code := append([]byte(nil), image.Text...)
	for _, reloc := range input.AsyncLeaf.Relocs {
		clear(code[leaf.codeBase+int(reloc.At) : leaf.codeBase+int(reloc.At)+4])
	}
	var targets []AsyncSourcePatchTargetV3
	seen := map[string]bool{}
	for _, reloc := range input.AsyncLeaf.Relocs {
		if seen[reloc.Name] {
			continue
		}
		seen[reloc.Name] = true
		object := pick(reloc.Name)
		if object == nil {
			continue
		}
		place, err := ledger.placementForV3(object)
		if err != nil {
			place = p68ObjectPlacementV3{}
		}
		targets = append(targets, AsyncSourcePatchTargetV3{
			Name: reloc.Name, Object: object, CodeOffset: place.codeBase + shift,
		})
	}
	return BindAsyncSourceCodeV3(input.AsyncOrigin, code, leaf.codeBase, targets)
}

func newAsyncAuthorityFixtureV5(t *testing.T) *asyncAuthorityFixtureV5 {
	t.Helper()
	c := newTaskAuthorityFinalFixtureV5(t)
	cPermit, err := PrepareTaskAuthorityFinalPermitV5(c.input)
	if err != nil {
		t.Fatal(err)
	}
	binding := asyncAuthorityBindingForTestV5(t, c.input,
		asyncAuthorityDefinerForTestV3(c.input.Base))
	return &asyncAuthorityFixtureV5{
		c: c, cPermit: cPermit, origin: c.input.AsyncOrigin, binding: binding,
	}
}

func (fixture *asyncAuthorityFixtureV5) inputV5() asyncAuthorityPermitInputV5 {
	return asyncAuthorityPermitInputV5{
		origin: fixture.origin, binding: fixture.binding,
		cPermit: fixture.cPermit, cInput: fixture.c.input,
	}
}

func asyncAuthorityErasedV5(t *testing.T, permit *asyncAuthorityPermitV5) {
	t.Helper()
	if permit.state != asyncAuthorityPermitUsedV3 || permit.cPermit != nil ||
		!reflect.DeepEqual(permit.cInput, TaskAuthorityFinalInputV5{}) ||
		permit.origin != nil || permit.binding != nil ||
		permit.authoritySeal != ([32]byte{}) {
		t.Fatal("used async v5 permit still retains its authority")
	}
}

func asyncAuthorityCErasedV5(t *testing.T, permit *TaskAuthorityFinalPermitV5) {
	t.Helper()
	if permit.state != taskAuthorityPermitUsedV4 ||
		!reflect.DeepEqual(permit.input, TaskAuthorityFinalInputV5{}) ||
		permit.patches != nil || permit.edges != nil || permit.digest != ([32]byte{}) {
		t.Fatal("C v5 permit was not used and erased")
	}
}

// One sixteen-object image yields one C v5 permit, which yields one async
// permit; its one use uses C once and erases both.
func TestAsyncAuthorityPermitV5PositiveSameImage(t *testing.T) {
	t.Parallel()
	fixture := newAsyncAuthorityFixtureV5(t)
	image := fixture.c.input.Base.Image
	if !bytes.Equal(fixture.binding.code, image.Text) {
		t.Fatal("binding over the final image Text does not reproduce the linker's bytes")
	}
	permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ready := fixture.cPermit.readyV5(); !ready {
		t.Fatal("async v5 prepare used C's permit")
	}
	again, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
	if again != nil || err == nil || err.Error() != AsyncAuthorityCPermitIssuedV5 {
		t.Fatalf("second prepare = %p, %v; want the issued refusal", again, err)
	}
	grant, err := permit.consumeV5(fixture.c.input, fixture.binding)
	if err != nil {
		t.Fatal(err)
	}
	asyncAuthorityErasedV5(t, permit)
	asyncAuthorityCErasedV5(t, fixture.cPermit)
	taskAuthorityComparePackageAPatchesV4(t, &taskAuthorityFinalFixtureV4{
		input: fixture.c.input.Base, constructor: fixture.c.c4.constructor,
	}, grant.c.PatchesV5())
	edges := grant.c.LeafEdgesV5()
	if len(grant.patches) != len(fixture.origin.ObjectV3().Relocs) ||
		len(edges) != len(grant.patches) {
		t.Fatal("async v5 grant does not patch every leaf edge")
	}
	for index, patch := range grant.patches {
		if patch.At != edges[index].TextAt || patch.TargetAt != image.Symbols[patch.Name] {
			t.Fatalf("leaf patch %d is not its final-image edge", index)
		}
	}
	grant, err = permit.consumeV5(fixture.c.input, fixture.binding)
	if grant != nil {
		t.Fatal("second async v5 consume returned a grant")
	}
	asyncAuthorityWantV3(t, err, "async authority v5: permit was already consumed")
	_, err = fixture.cPermit.ConsumeV5(fixture.c.input)
	asyncAuthorityWantV3(t, err, "Task authority final v5: permit was already used")
	if c, err := PrepareTaskAuthorityFinalPermitV5(fixture.c.input); c != nil {
		t.Fatal("image yielded a second C v5 permit")
	} else {
		asyncAuthorityWantV3(t, err, "Task authority final v5: image already received its permit")
	}
}

func TestAsyncAuthorityPermitV5DeniesEveryForeignInput(t *testing.T) {
	t.Parallel()
	fixture := newAsyncAuthorityFixtureV5(t)
	mutateCode := func(object *tobj.Object) func() {
		at := taskAuthorityFreeCodeByteForTestV4(t, object)
		object.Code[at] ^= 0x01
		return func() { object.Code[at] ^= 0x01 }
	}
	closedImage := "async authority v5: C v5 closed image: Task authority final v5: "
	for _, tc := range []struct {
		name   string
		mutate func(*asyncAuthorityPermitInputV5) func()
		want   string
	}{
		{"absent_c_permit", func(input *asyncAuthorityPermitInputV5) func() {
			input.cPermit = nil
			return func() {}
		}, AsyncAuthorityCPermitAbsentV5},
		{"missing_b_producer", func(input *asyncAuthorityPermitInputV5) func() {
			input.cInput.Base.Producer = nil
			return func() {}
		}, AsyncAuthorityCPermitForeignV5},
		{"missing_b_join", func(input *asyncAuthorityPermitInputV5) func() {
			input.cInput.Base.Join = nil
			return func() {}
		}, AsyncAuthorityCPermitForeignV5},
		{"foreign_b_producer", func(input *asyncAuthorityPermitInputV5) func() {
			return mutateCode(input.cInput.Base.Producer)
		}, closedImage + "B producer origin"},
		{"foreign_b_join", func(input *asyncAuthorityPermitInputV5) func() {
			return mutateCode(input.cInput.Base.Join)
		}, closedImage + "B join origin"},
		{"relinked_image", func(input *asyncAuthorityPermitInputV5) func() {
			input.cInput.Base.Image = taskAuthorityLinkForTestV4(t, fixture.c.objects)
			return func() {}
		}, AsyncAuthorityCPermitForeignV5},
		{"mutated_image", func(input *asyncAuthorityPermitInputV5) func() {
			text := input.cInput.Base.Image.Text
			text[len(text)-1] ^= 0x01
			return func() { text[len(text)-1] ^= 0x01 }
		}, closedImage + "normal-stack candidate: immutable final linked image changed"},
		{"mutated_origin", func(input *asyncAuthorityPermitInputV5) func() {
			code := input.origin.object.Code
			code[0] ^= 0x01
			return func() { code[0] ^= 0x01 }
		}, "async source origin v3: retained object changed"},
		{"mutated_binding", func(input *asyncAuthorityPermitInputV5) func() {
			code := input.binding.code
			code[0] ^= 0x01
			return func() { code[0] ^= 0x01 }
		}, "async source patch v3: retained Code changed"},
		{"foreign_binding_origin", func(input *asyncAuthorityPermitInputV5) func() {
			input.origin = asyncAuthorityOriginForTestV3(t)
			return func() {}
		}, "async authority v5: source binding is absent"},
		{"foreign_c_origin", func(input *asyncAuthorityPermitInputV5) func() {
			input.cInput.AsyncOrigin = asyncAuthorityOriginForTestV3(t)
			return func() {}
		}, AsyncAuthorityCPermitForeignV5},
		{"cloned_target", func(input *asyncAuthorityPermitInputV5) func() {
			definer := asyncAuthorityDefinerForTestV3(input.cInput.Base)
			clones := map[*tobj.Object]*tobj.Object{}
			binding, err := asyncAuthorityBindV5(input.cInput, func(name string) *tobj.Object {
				object := definer(name)
				if clones[object] == nil {
					clones[object] = taskAuthorityCloneObjectForTestV4(t, object)
				}
				return clones[object]
			}, 0)
			if err != nil {
				t.Fatal(err)
			}
			input.binding = binding
			return func() {}
		}, "is not its C v5 closed definer"},
		{"comparison_buffer_binding", func(input *asyncAuthorityPermitInputV5) func() {
			input.binding = asyncAuthorityBindingForTestV3(t, input.origin,
				asyncAuthorityDefinerForTestV3(input.cInput.Base))
			return func() {}
		}, "async authority v5: source binding is not at the C v5 leaf placement"},
		{"shifted_targets", func(input *asyncAuthorityPermitInputV5) func() {
			binding, err := asyncAuthorityBindV5(input.cInput,
				asyncAuthorityDefinerForTestV3(input.cInput.Base), 16)
			if err != nil {
				t.Fatal(err)
			}
			input.binding = binding
			return func() {}
		}, "async authority v5: source binding is not the C v5 image Text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := fixture.inputV5()
			restore := tc.mutate(&input)
			permit, err := prepareAsyncAuthorityPermitV5(input)
			restore()
			if permit != nil {
				t.Fatal("foreign input yielded an async v5 permit")
			}
			asyncAuthorityWantV3(t, err, tc.want)
		})
	}
	if fixture.cPermit.asyncIssued {
		t.Fatal("a refused async v5 prepare marked C's permit")
	}
	if _, _, ready := fixture.cPermit.readyV5(); !ready {
		t.Fatal("a refused async v5 prepare used C's permit")
	}
	if _, err := fixture.cPermit.ConsumeV5(fixture.c.input); err != nil {
		t.Fatalf("C v5 permit after refused async prepares: %v", err)
	}
	permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
	if permit != nil {
		t.Fatal("used C v5 permit yielded an async permit")
	}
	asyncAuthorityWantV3(t, err, AsyncAuthorityCPermitUsedV5)
}

// A direct C use after the async prepare is refused and erases C, so the async
// permit can no longer use it.
func TestAsyncAuthorityPermitV5ReservesCPermit(t *testing.T) {
	t.Parallel()
	fixture := newAsyncAuthorityFixtureV5(t)
	permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
	if err != nil {
		t.Fatal(err)
	}
	grant, err := fixture.cPermit.ConsumeV5(fixture.c.input)
	if grant != nil {
		t.Fatal("reserved C v5 permit was used directly")
	}
	asyncAuthorityWantV3(t, err, "Task authority final v5: permit is reserved for its async permit")
	asyncAuthorityCErasedV5(t, fixture.cPermit)
	async, err := permit.consumeV5(fixture.c.input, fixture.binding)
	if async != nil {
		t.Fatal("async v5 permit used an erased C permit")
	}
	asyncAuthorityWantV3(t, err,
		"async authority v5: C v5 permit use: Task authority final v5: permit was already used")
	asyncAuthorityErasedV5(t, permit)
}

func TestAsyncAuthorityPermitV5ConsumeErasesBothOnForeignUse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mutate func(*asyncAuthorityFixtureV5) (
			TaskAuthorityFinalInputV5, *AsyncSourceCodeBindingV3, func())
		want string
	}{
		{"relinked_image", func(f *asyncAuthorityFixtureV5) (
			TaskAuthorityFinalInputV5, *AsyncSourceCodeBindingV3, func(),
		) {
			input := f.c.input
			input.Base.Image = taskAuthorityLinkForTestV4(t, f.c.objects)
			return input, f.binding, func() {}
		}, "async authority v5: C v5 permit use: Task authority final v5: " +
			"image or origin identity changed"},
		{"mutated_leaf_text", func(f *asyncAuthorityFixtureV5) (
			TaskAuthorityFinalInputV5, *AsyncSourceCodeBindingV3, func(),
		) {
			text := f.c.input.Base.Image.Text
			at := f.binding.sourceAt + taskAuthorityFreeCodeByteForTestV4(t, f.origin.object)
			text[at] ^= 0x01
			return f.c.input, f.binding, func() { text[at] ^= 0x01 }
		}, "async authority v5: C v5 permit use: Task authority final v5: " +
			"retained input changed"},
		{"foreign_binding", func(f *asyncAuthorityFixtureV5) (
			TaskAuthorityFinalInputV5, *AsyncSourceCodeBindingV3, func(),
		) {
			other := asyncAuthorityBindingForTestV5(t, f.c.input,
				asyncAuthorityDefinerForTestV3(f.c.input.Base))
			return f.c.input, other, func() {}
		}, "async authority v5: retained authority identity changed"},
		{"absent_binding", func(f *asyncAuthorityFixtureV5) (
			TaskAuthorityFinalInputV5, *AsyncSourceCodeBindingV3, func(),
		) {
			return f.c.input, nil, func() {}
		}, "async authority v5: retained authority identity changed"},
		{"mutated_binding", func(f *asyncAuthorityFixtureV5) (
			TaskAuthorityFinalInputV5, *AsyncSourceCodeBindingV3, func(),
		) {
			code := f.binding.code
			code[0] ^= 0x01
			return f.c.input, f.binding, func() { code[0] ^= 0x01 }
		}, "async source patch v3: retained Code changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newAsyncAuthorityFixtureV5(t)
			permit, err := prepareAsyncAuthorityPermitV5(fixture.inputV5())
			if err != nil {
				t.Fatal(err)
			}
			input, binding, restore := tc.mutate(fixture)
			grant, err := permit.consumeV5(input, binding)
			restore()
			if grant != nil {
				t.Fatal("foreign async v5 consume returned a grant")
			}
			asyncAuthorityWantV3(t, err, tc.want)
			asyncAuthorityErasedV5(t, permit)
			asyncAuthorityCErasedV5(t, fixture.cPermit)
			grant, err = permit.consumeV5(fixture.c.input, fixture.binding)
			if grant != nil {
				t.Fatal("erased async v5 permit returned a grant")
			}
			asyncAuthorityWantV3(t, err, "async authority v5: permit was already consumed")
		})
	}
	var absent *asyncAuthorityPermitV5
	if _, err := absent.consumeV5(TaskAuthorityFinalInputV5{}, nil); err == nil {
		t.Fatal("absent async v5 permit was used")
	}
}
