package linkcore

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

type taskAuthorityFinalFixtureV5 struct {
	c4      *taskAuthorityFinalFixtureV4
	input   TaskAuthorityFinalInputV5
	objects []*tobj.Object
}

// newTaskAuthorityFinalFixtureV5 links C v4's fifteen closed objects plus the
// replayed async_smoke caller leaf into one sixteen-object image.
func newTaskAuthorityFinalFixtureV5(t *testing.T) *taskAuthorityFinalFixtureV5 {
	t.Helper()
	c4 := newTaskAuthorityFinalFixtureV4(t)
	origin := asyncAuthorityOriginForTestV3(t)
	objects := append(append([]*tobj.Object(nil), c4.objects...), origin.ObjectV3())
	base := c4.input
	base.Image = taskAuthorityLinkForTestV4(t, objects)
	return &taskAuthorityFinalFixtureV5{
		c4: c4,
		input: TaskAuthorityFinalInputV5{
			Base: base, AsyncLeaf: origin.ObjectV3(), AsyncOrigin: origin,
		},
		objects: objects,
	}
}

func taskAuthorityWantV5(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func taskAuthorityExtraObjectForTestV5(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__task_authority_final_extra_v5",
		CompilerVersion:    "task-authority-final-extra-v5",
		RequirementProfile: &profile,
		Code:               []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "__task_authority_final_extra_v5", Section: tobj.SymbolSectionCodeV1,
		}},
	}
}

func TestTaskAuthorityFinalV5ClosedSetIncludesAsyncLeaf(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV5(t)
	image := fixture.input.Base.Image
	if got := len(image.normalStackOriginLedgerV2.placement.entries); got != 16 {
		t.Fatalf("final image ledger has %d objects, want 16", got)
	}
	place, err := image.normalStackOriginLedgerV2.placement.placementForV3(fixture.input.AsyncLeaf)
	if err != nil {
		t.Fatal(err)
	}
	permit, err := PrepareTaskAuthorityFinalPermitV5(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := PrepareTaskAuthorityFinalPermitV5(fixture.input); again != nil {
		t.Fatal("one image yielded two C v5 permits")
	} else {
		taskAuthorityWantV5(t, err, "Task authority final v5: image already received its permit")
	}
	if v4, err := PrepareTaskAuthorityFinalPermitV4(fixture.input.Base); v4 != nil {
		t.Fatal("a C v5 image also yielded a C v4 permit")
	} else {
		taskAuthorityWantV5(t, err, "Task authority final v4: image already received its permit")
	}
	grant, err := permit.ConsumeV5(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	if grant.DigestV5() == ([32]byte{}) || grant.LeafCodeBaseV5() != place.codeBase {
		t.Fatal("C v5 grant does not bind the async leaf placement")
	}
	edges := grant.LeafEdgesV5()
	if len(edges) != len(fixture.input.AsyncLeaf.Relocs) {
		t.Fatalf("C v5 grant has %d leaf edges, want %d",
			len(edges), len(fixture.input.AsyncLeaf.Relocs))
	}
	for index, edge := range edges {
		reloc := fixture.input.AsyncLeaf.Relocs[index]
		if edge.TextAt != place.codeBase+int(reloc.At) || edge.Name != reloc.Name ||
			edge.TargetAt != image.Symbols[reloc.Name] {
			t.Fatalf("leaf edge %d is not the final-image resolution", index)
		}
	}
	taskAuthorityComparePackageAPatchesV4(t, &taskAuthorityFinalFixtureV4{
		input: fixture.input.Base, constructor: fixture.c4.constructor,
	}, grant.PatchesV5())
	grant.PatchesV5()[0].Value ^= 1
	grant.LeafEdgesV5()[0].TargetAt ^= 1
	if !reflect.DeepEqual(grant.PatchesV5(), grant.patches) ||
		!reflect.DeepEqual(grant.LeafEdgesV5(), grant.edges) {
		t.Fatal("C v5 grant accessors do not return copies")
	}
	var absent *TaskAuthorityFinalGrantV5
	if absent.PatchesV5() != nil || absent.LeafEdgesV5() != nil ||
		absent.LeafCodeBaseV5() != -1 || absent.DigestV5() != ([32]byte{}) {
		t.Fatal("absent C v5 grant reports content")
	}
	if !reflect.DeepEqual(permit.input, TaskAuthorityFinalInputV5{}) || permit.patches != nil ||
		permit.edges != nil || permit.digest != ([32]byte{}) ||
		permit.state != taskAuthorityPermitUsedV4 {
		t.Fatal("used C v5 permit still retains its input")
	}
	_, err = permit.ConsumeV5(fixture.input)
	taskAuthorityWantV5(t, err, "Task authority final v5: permit was already used")
}

func TestTaskAuthorityFinalV4RefusesSixteenObjectImage(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV5(t)
	for range 2 {
		permit, err := PrepareTaskAuthorityFinalPermitV4(fixture.input.Base)
		if permit != nil {
			t.Fatal("C v4 admitted a sixteen-object image")
		}
		taskAuthorityWantV5(t, err,
			"Task authority final v4: final image object set is not the closed source set")
	}
	if _, err := PrepareTaskAuthorityFinalPermitV5(fixture.input); err != nil {
		t.Fatalf("C v4 refusal marked the image: %v", err)
	}
}

func TestTaskAuthorityFinalV5DeniesMissingExtraOrForeignLeaf(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV5(t)
	otherOrigin := asyncAuthorityOriginForTestV3(t)
	for _, tc := range []struct {
		name   string
		mutate func(*TaskAuthorityFinalInputV5) func()
		want   string
	}{
		{"absent_origin", func(input *TaskAuthorityFinalInputV5) func() {
			input.AsyncOrigin = nil
			return func() {}
		}, "Task authority final v5: async source leaf origin is absent"},
		{"absent_leaf", func(input *TaskAuthorityFinalInputV5) func() {
			input.AsyncLeaf = nil
			return func() {}
		}, "Task authority final v5: async source leaf origin is absent"},
		{"cloned_leaf", func(input *TaskAuthorityFinalInputV5) func() {
			input.AsyncLeaf = taskAuthorityCloneObjectForTestV4(t, input.AsyncLeaf)
			return func() {}
		}, "Task authority final v5: async source leaf is not the retained P3 origin"},
		{"foreign_origin", func(input *TaskAuthorityFinalInputV5) func() {
			input.AsyncOrigin, input.AsyncLeaf = otherOrigin, otherOrigin.ObjectV3()
			return func() {}
		}, "Task authority final v5: closed source object is not linked"},
		{"missing_leaf_image", func(input *TaskAuthorityFinalInputV5) func() {
			input.Base.Image = taskAuthorityLinkForTestV4(t, fixture.c4.objects)
			return func() {}
		}, "Task authority final v5: final image object set is not the closed source set"},
		{"extra_object_image", func(input *TaskAuthorityFinalInputV5) func() {
			objects := append(append([]*tobj.Object(nil), fixture.objects...),
				taskAuthorityExtraObjectForTestV5(t))
			input.Base.Image = taskAuthorityLinkForTestV4(t, objects)
			return func() {}
		}, "Task authority final v5: final image object set is not the closed source set"},
		{"v4_image_without_leaf", func(input *TaskAuthorityFinalInputV5) func() {
			input.Base = fixture.c4.input
			return func() {}
		}, "Task authority final v5: final image object set is not the closed source set"},
		{"mutated_origin", func(input *TaskAuthorityFinalInputV5) func() {
			code := input.AsyncLeaf.Code
			code[0] ^= 1
			return func() { code[0] ^= 1 }
		}, "Task authority final v5: async source leaf origin: " +
			"async source origin v3: retained object changed"},
		{"mutated_leaf_text", func(input *TaskAuthorityFinalInputV5) func() {
			place, err := input.Base.Image.normalStackOriginLedgerV2.placement.placementForV3(
				input.AsyncLeaf)
			if err != nil {
				t.Fatal(err)
			}
			at := place.codeBase + taskAuthorityFreeCodeByteForTestV4(t, input.AsyncLeaf)
			input.Base.Image.Text[at] ^= 1
			return func() { input.Base.Image.Text[at] ^= 1 }
		}, "Task authority final v5: normal-stack candidate: immutable final linked image changed"},
		{"missing_b_join", func(input *TaskAuthorityFinalInputV5) func() {
			input.Base.Join = nil
			return func() {}
		}, "Task authority final v5: B producer or join origin is absent"},
		{"foreign_b_producer", func(input *TaskAuthorityFinalInputV5) func() {
			object := input.Base.Producer
			at := taskAuthorityFreeCodeByteForTestV4(t, object)
			object.Code[at] ^= 1
			return func() { object.Code[at] ^= 1 }
		}, "Task authority final v5: B producer origin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := fixture.input
			restore := tc.mutate(&input)
			permit, err := PrepareTaskAuthorityFinalPermitV5(input)
			restore()
			if permit != nil {
				t.Fatal("foreign C v5 input yielded a permit")
			}
			taskAuthorityWantV5(t, err, tc.want)
		})
	}
	if _, err := PrepareTaskAuthorityFinalPermitV5(fixture.input); err != nil {
		t.Fatalf("refused prepares marked or changed the image: %v", err)
	}
}

func TestTaskAuthorityFinalV5ConsumeOnce(t *testing.T) {
	t.Parallel()
	erased := func(t *testing.T, permit *TaskAuthorityFinalPermitV5) {
		t.Helper()
		if permit.state != taskAuthorityPermitUsedV4 ||
			!reflect.DeepEqual(permit.input, TaskAuthorityFinalInputV5{}) ||
			permit.patches != nil || permit.edges != nil || permit.digest != ([32]byte{}) {
			t.Fatal("C v5 permit was not erased by its first use")
		}
		_, err := permit.ConsumeV5(TaskAuthorityFinalInputV5{})
		taskAuthorityWantV5(t, err, "Task authority final v5: permit was already used")
	}
	for _, tc := range []struct {
		name   string
		mutate func(*taskAuthorityFinalFixtureV5, *TaskAuthorityFinalPermitV5) (
			TaskAuthorityFinalInputV5, func())
		want string
	}{
		{"foreign_origin", func(f *taskAuthorityFinalFixtureV5, _ *TaskAuthorityFinalPermitV5) (
			TaskAuthorityFinalInputV5, func(),
		) {
			input := f.input
			input.AsyncOrigin = asyncAuthorityOriginForTestV3(t)
			return input, func() {}
		}, "Task authority final v5: image or origin identity changed"},
		{"relinked_image", func(f *taskAuthorityFinalFixtureV5, _ *TaskAuthorityFinalPermitV5) (
			TaskAuthorityFinalInputV5, func(),
		) {
			input := f.input
			input.Base.Image = taskAuthorityLinkForTestV4(t, f.objects)
			return input, func() {}
		}, "Task authority final v5: image or origin identity changed"},
		{"mutated_leaf_text", func(f *taskAuthorityFinalFixtureV5, _ *TaskAuthorityFinalPermitV5) (
			TaskAuthorityFinalInputV5, func(),
		) {
			image := f.input.Base.Image
			place, err := image.normalStackOriginLedgerV2.placement.placementForV3(
				f.input.AsyncLeaf)
			if err != nil {
				t.Fatal(err)
			}
			at := place.codeBase + taskAuthorityFreeCodeByteForTestV4(t, f.input.AsyncLeaf)
			image.Text[at] ^= 1
			return f.input, func() { image.Text[at] ^= 1 }
		}, "Task authority final v5: retained input changed"},
		{"reserved_for_async", func(f *taskAuthorityFinalFixtureV5, p *TaskAuthorityFinalPermitV5) (
			TaskAuthorityFinalInputV5, func(),
		) {
			_, digest, _ := p.readyV5()
			if !p.issueAsyncV5(digest) || p.issueAsyncV5(digest) {
				t.Fatal("async mark is not set exactly once")
			}
			return f.input, func() {}
		}, "Task authority final v5: permit is reserved for its async permit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newTaskAuthorityFinalFixtureV5(t)
			permit, err := PrepareTaskAuthorityFinalPermitV5(fixture.input)
			if err != nil {
				t.Fatal(err)
			}
			input, restore := tc.mutate(fixture, permit)
			grant, err := permit.ConsumeV5(input)
			restore()
			if grant != nil {
				t.Fatal("foreign C v5 use returned a grant")
			}
			taskAuthorityWantV5(t, err, tc.want)
			erased(t, permit)
		})
	}
	fixture := newTaskAuthorityFinalFixtureV5(t)
	permit, err := PrepareTaskAuthorityFinalPermitV5(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	if permit.issueAsyncV5([32]byte{1}) {
		t.Fatal("async mark accepted a foreign digest")
	}
	grant, err := permit.consumeForAsyncV5(fixture.input)
	if grant != nil {
		t.Fatal("async use without the async mark returned a grant")
	}
	taskAuthorityWantV5(t, err, "Task authority final v5: permit issued no async permit")
	erased(t, permit)
	if permit.issueAsyncV5([32]byte{2}) {
		t.Fatal("used permit accepted the async mark")
	}
	var absent *TaskAuthorityFinalPermitV5
	if _, err := absent.ConsumeV5(fixture.input); err == nil {
		t.Fatal("absent C v5 permit was used")
	}
	if _, _, ready := absent.readyV5(); ready || absent.issueAsyncV5([32]byte{1}) {
		t.Fatal("absent C v5 permit reports READY")
	}
}

func TestTaskAuthorityFinalV5HasNoProductionSelection(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	names := []string{
		"PrepareTaskAuthorityFinalPermitV5(",
		".ConsumeV5(",
		".useV5(",
		"TaskAuthorityFinalInputV5{",
	}
	dir := filepath.Join(root, "compiler", "internal", "linker", "linkcore")
	owners := map[string]bool{
		filepath.Join(dir, "task_authority_final_v5.go"):   true,
		filepath.Join(dir, "async_authority_permit_v5.go"): true,
	}
	scanned := 0
	for _, top := range []string{"compiler", "cli", "tools"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(
			path string, entry os.DirEntry, err error,
		) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++
			for _, name := range names {
				if !strings.Contains(string(raw), name) {
					continue
				}
				public := name == "PrepareTaskAuthorityFinalPermitV5(" || name == ".ConsumeV5("
				own := filepath.Base(path) == "task_authority_final_v5.go"
				if !owners[path] || (public && !own) {
					t.Errorf("%s selects the C v5 final permit through %q", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned == 0 {
		t.Fatal("no production source was scanned")
	}
}
