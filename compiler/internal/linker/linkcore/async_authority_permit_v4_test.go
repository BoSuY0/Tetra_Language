package linkcore

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// asyncAuthoritySmokeTextV3 is examples/async/async_smoke.tetra. Its caller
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
