package linkcore

import (
	"bytes"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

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
