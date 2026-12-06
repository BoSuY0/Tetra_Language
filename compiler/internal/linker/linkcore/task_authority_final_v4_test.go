package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/tasksourceabi"
)

type taskAuthorityFinalFixtureV4 struct {
	input       TaskAuthorityFinalInputV4
	objects     []*tobj.Object
	constructor *actors.TaskOwnerConstructorV3
}

func taskAuthorityCatalogsForTestV4(t *testing.T) (
	*runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	*runtimeabi.MemoryActorChildBindingCatalogV2,
) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is absent")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	read := func(spec runtimeabi.ActorTaskMemoryIdentitySourceSpecV2) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		tag := regexp.MustCompile(
			"<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" +
				regexp.QuoteMeta(spec.SourceEntryID) +
				"\npayload_sha256=([0-9a-f]{64})\n-->\n",
		)
		match := tag.FindAllStringSubmatchIndex(text, -1)
		if len(match) != 1 || !strings.HasSuffix(text[:match[0][0]], "```\n") {
			t.Fatal("authored identity tag is absent")
		}
		end := match[0][0] - 4
		start := strings.LastIndex(text[:end], "```text\n")
		if start < 0 {
			t.Fatal("authored identity body is absent")
		}
		body := text[start+8 : end]
		digest := sha256.Sum256([]byte(body))
		if len(body) != spec.PreimageBytes ||
			hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 {
			t.Fatal("authored identity body changed")
		}
		return body
	}
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		sources = append(sources, runtimeabi.ActorTaskMemoryIdentitySourceV2{
			ID: spec.ID, AuthoredPreimage: read(spec),
		})
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	var parents []runtimeabi.MemoryActorChildBindingSourceV2
	for _, spec := range runtimeabi.MemoryActorChildBindingParentSourcesV2() {
		parents = append(parents, runtimeabi.MemoryActorChildBindingSourceV2{
			Schema: spec.Schema, AuthoredPreimage: read(spec),
		})
	}
	bindings, err := runtimeabi.BuildMemoryActorChildBindingCatalogV2(identity, parents)
	if err != nil {
		t.Fatal(err)
	}
	return identity, bindings
}

func taskAuthorityMainForTestV4(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_authority_final_main_v4",
		CompilerVersion:    "task-authority-final-main-v4",
		RequirementProfile: &profile,
		Code: []byte{
			0x49, 0xbb, 0x54, 0x41, 0x46, 0x34, 0x4d, 0x41, 0x49, 0x4e,
			0xe8, 0, 0, 0, 0,
			0xc3,
		},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 11, Name: runtimeabi.TaskOwnerConstructV3Symbol,
		}},
	}
}

func taskAuthorityLeafOriginForTestV4(
	t *testing.T,
	checked *semantics.CheckedProgram,
) *TaskSourceLeafOriginV4 {
	t.Helper()
	predecessorLeaf, err := actors.BuildTaskOwnedSourceLeafV3(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	predecessor, err := CaptureTaskSourceLeafOriginV3(predecessorLeaf, checked)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := actors.BuildTaskOwnedSourceLeafV4(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	origin, err := CaptureTaskSourceLeafOriginV4(leaf, predecessor, checked)
	if err != nil {
		t.Fatal(err)
	}
	return origin
}

func taskAuthorityLinkForTestV4(t *testing.T, objects []*tobj.Object) *Result {
	t.Helper()
	image, err := LinkX64ObjectsWithKernelNormalStackOriginCandidateV2(
		objects, "main", []byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func newTaskAuthorityFinalFixtureV4(t *testing.T) *taskAuthorityFinalFixtureV4 {
	t.Helper()
	checked := taskSourceOriginCheckedFixtureV3(t, 3)
	identity, bindings := taskAuthorityCatalogsForTestV4(t)
	inputs, err := actors.BuildTaskOwnerConstructorInputsV3(checked, "worker", identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	scheduler, err := actorsrt.BuildTaskOwnerSchedulerV3(inputs)
	if err != nil {
		t.Fatal(err)
	}
	constructor, err := actors.BuildTaskOwnerConstructorV3(inputs, scheduler)
	if err != nil {
		t.Fatal(err)
	}
	leaf := taskAuthorityLeafOriginForTestV4(t, checked)
	var owner [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object
	for index := range owner {
		role := runtimeabi.TaskOwnerObjectRoleV3(index + 1)
		if role == runtimeabi.TaskOwnerObjectSourceLeafV3 {
			owner[index] = leaf.ObjectV4()
			continue
		}
		owner[index], err = constructor.ObjectV3(role)
		if err != nil {
			t.Fatal(err)
		}
	}
	producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	join, err := execkernel.BuildTaskTerminalJoinObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	main := taskAuthorityMainForTestV4(t)
	objects := []*tobj.Object{main, producer, join}
	objects = append(objects, owner[:]...)
	return &taskAuthorityFinalFixtureV4{
		input: TaskAuthorityFinalInputV4{
			Image: taskAuthorityLinkForTestV4(t, objects), MainName: "main",
			Main: main, Producer: producer, Join: join, Owner: owner,
			Constructor: constructor, Leaf: leaf, Checked: checked,
			Identity: identity, Bindings: bindings,
		},
		objects:     objects,
		constructor: constructor,
	}
}

func TestTaskAuthorityFinalV4CompleteImageYieldsExactlyOnePermit(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	permit, err := PrepareTaskAuthorityFinalPermitV4(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := permit.ConsumeV4(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	if grant.DigestV4() == ([32]byte{}) || len(grant.PatchesV4()) < 5 {
		t.Fatal("complete closed image grant is incomplete")
	}
	grant.PatchesV4()[0].Value ^= 0x01
	if !reflect.DeepEqual(grant.PatchesV4(), grant.patches) || grant.DigestV4() != grant.digest {
		t.Fatal("grant accessors do not return its own copy")
	}
	var absent *TaskAuthorityFinalGrantV4
	if absent.PatchesV4() != nil || absent.DigestV4() != ([32]byte{}) {
		t.Fatal("absent grant reports patches or a digest")
	}
	if _, err := permit.ConsumeV4(fixture.input); err == nil ||
		!strings.Contains(err.Error(), "already used") {
		t.Fatalf("second permit use = %v", err)
	}
	if again, err := PrepareTaskAuthorityFinalPermitV4(fixture.input); err == nil ||
		again != nil || !strings.Contains(err.Error(), "already received its permit") {
		t.Fatalf("prepare after the grant = %p, %v", again, err)
	}
	if !reflect.DeepEqual(permit.input, TaskAuthorityFinalInputV4{}) ||
		permit.patches != nil || permit.digest != ([32]byte{}) ||
		permit.state != taskAuthorityPermitUsedV4 {
		t.Fatal("used permit still retains its input")
	}
	taskAuthorityComparePackageAPatchesV4(t, fixture, grant.PatchesV4())
}

// taskAuthorityComparePackageAPatchesV4 checks the linkcore patch list against
// package A's independent private binding plan over the same final placement.
func taskAuthorityComparePackageAPatchesV4(
	t *testing.T,
	fixture *taskAuthorityFinalFixtureV4,
	patches []TaskAuthorityFinalPatchV4,
) {
	t.Helper()
	image := fixture.input.Image
	layout := elf.LinuxX64LayoutV8(
		len(image.Text), len(image.RData), len(image.Data), false,
		elf.NOBITSRequest{Size: image.BSSSize, Align: image.BSSAlign},
	)
	base := uint64(elf.LinuxX64BaseVaddr)
	codeVA := base + uint64(layout.CodeOffset)
	var placements [runtimeabi.TaskOwnerObjectRoleCountV3]execkernel.TaskOwnerObjectPlacementV3
	for index, object := range fixture.input.Owner {
		place, err := image.normalStackOriginLedgerV2.placement.placementForV3(object)
		if err != nil {
			t.Fatal(err)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			t.Fatal(err)
		}
		placement := execkernel.TaskOwnerObjectPlacementV3{
			Role:         runtimeabi.TaskOwnerObjectRoleV3(index + 1),
			CodeAddress:  codeVA + uint64(place.codeBase),
			CodeBytes:    uint64(len(object.Code)),
			RDataBytes:   uint64(len(object.RData)),
			DataBytes:    uint64(len(object.Data)),
			BSSBytes:     uint64(object.BSSBytes),
			ObjectDigest: sha256.Sum256(wire),
		}
		if len(object.RData) != 0 {
			placement.RDataAddress = base + uint64(layout.RDataOffset+place.rdataBase)
		}
		if len(object.Data) != 0 {
			placement.DataAddress = base + uint64(layout.DataOffset+place.dataBase)
		}
		if object.BSSBytes != 0 {
			placement.BSSAddress = base + uint64(layout.BSSOffset+place.bssBase)
		}
		placements[index] = placement
	}
	plan, err := execkernel.BuildTaskOwnerPrivateBindingPlanV3(
		fixture.input.Owner, placements, fixture.constructor.PrivateBindingSitesV3(),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := plan.PatchesV3()
	if len(want) != len(patches) {
		t.Fatalf("patch count %d, package A plan has %d", len(patches), len(want))
	}
	sort.Slice(want, func(left, right int) bool {
		return want[left].SourceAddress < want[right].SourceAddress
	})
	for index, patch := range want {
		got := patches[index]
		if uint64(got.TextAt) != patch.SourceAddress-codeVA || got.Value != patch.PatchValue ||
			got.Kind != patch.Kind || got.SourceRole != patch.SourceRole ||
			got.TargetRole != patch.TargetRole {
			t.Fatalf("patch %d differs from package A plan", index)
		}
	}
}

func TestTaskAuthorityFinalV4DeniesMissingOrForeignOrigins(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	base := fixture.input
	foreignScheduler, err := fixture.constructor.ObjectV3(runtimeabi.TaskOwnerObjectSchedulerV3)
	if err != nil {
		t.Fatal(err)
	}
	withoutJoin := make([]*tobj.Object, 0, len(fixture.objects)-1)
	for _, object := range fixture.objects {
		if object != base.Join {
			withoutJoin = append(withoutJoin, object)
		}
	}
	extra := taskAuthorityMainForTestV4(t)
	extra.Module = "__zzz_task_authority_foreign_v4"
	extra.Symbols[0].Name = "foreign_entry_v4"
	withExtra := append(append([]*tobj.Object(nil), fixture.objects...), extra)
	otherChecked := taskSourceOriginCheckedFixtureV3(t, 4)
	otherLeaf := taskAuthorityLeafOriginForTestV4(t, otherChecked)
	staleLeaf := *base.Leaf
	staleLeaf.postAt++
	failingLeaf := *base.Leaf
	failingLeaf.leaf = &taskSourceLeafOverrideV4{
		taskSourceLeafReplayV4: base.Leaf.leaf, replayErr: errors.New("replay refused"),
	}
	leafCopy := taskAuthorityCloneObjectForTestV4(t, base.Leaf.object)
	unmarshalable := taskAuthorityCloneObjectForTestV4(t, base.Owner[0])
	unmarshalable.Version = 1
	forgedSet := taskAuthorityForgedSetForTestV4(t, fixture.constructor,
		func(objects *taskAuthorityRoleDigestsV4, _ *[32]byte) { objects[0][0] ^= 0x01 })
	tampered := func(object *tobj.Object) (*tobj.Object, *Result) {
		clone := taskAuthorityCloneObjectForTestV4(t, object)
		clone.Code[taskAuthorityFreeCodeByteForTestV4(t, clone)] ^= 0x01
		objects := append([]*tobj.Object(nil), fixture.objects...)
		for index := range objects {
			if objects[index] == object {
				objects[index] = clone
			}
		}
		return clone, taskAuthorityLinkForTestV4(t, objects)
	}
	badProducer, badProducerImage := tampered(base.Producer)
	badJoin, badJoinImage := tampered(base.Join)
	schedulerRole := runtimeabi.TaskOwnerObjectSchedulerV3
	badScheduler, badSchedulerImage := tampered(base.Owner[schedulerRole-1])
	badSchedulerWire, err := tobj.MarshalObject(badScheduler)
	if err != nil {
		t.Fatal(err)
	}
	badSchedulerSet := taskAuthorityForgedSetForTestV4(t, fixture.constructor,
		func(objects *taskAuthorityRoleDigestsV4, _ *[32]byte) {
			objects[schedulerRole-1] = sha256.Sum256(badSchedulerWire)
		})
	override := func(edit func(*taskAuthorityConstructorOverrideV4)) taskAuthorityOwnerReplayV4 {
		constructor := &taskAuthorityConstructorOverrideV4{
			TaskOwnerConstructorV3: fixture.constructor,
		}
		edit(constructor)
		return constructor
	}
	for _, test := range []struct {
		name   string
		mutate func(*TaskAuthorityFinalInputV4)
		want   string
	}{
		{"missing A constructor", func(in *TaskAuthorityFinalInputV4) { in.Constructor = nil },
			"A construction origin is absent"},
		{"missing checked source", func(in *TaskAuthorityFinalInputV4) { in.Checked = nil },
			"A construction origin is absent"},
		{"missing identity", func(in *TaskAuthorityFinalInputV4) { in.Identity = nil },
			"A construction origin is absent"},
		{"missing bindings", func(in *TaskAuthorityFinalInputV4) { in.Bindings = nil },
			"A construction origin is absent"},
		{"missing leaf", func(in *TaskAuthorityFinalInputV4) { in.Leaf = nil },
			"source leaf origin is absent"},
		{"foreign leaf", func(in *TaskAuthorityFinalInputV4) { in.Leaf = otherLeaf },
			"source leaf origin is absent"},
		{"stale leaf seal", func(in *TaskAuthorityFinalInputV4) { in.Leaf = &staleLeaf },
			"source leaf origin: "},
		{"failing leaf replay", func(in *TaskAuthorityFinalInputV4) { in.Leaf = &failingLeaf },
			"source leaf replay: replay refused"},
		{"missing B producer", func(in *TaskAuthorityFinalInputV4) { in.Producer = nil },
			"B producer or join origin is absent"},
		{"missing B join", func(in *TaskAuthorityFinalInputV4) { in.Join = nil },
			"B producer or join origin is absent"},
		{"foreign B producer", func(in *TaskAuthorityFinalInputV4) { in.Producer = in.Join },
			"B producer origin: "},
		{"foreign B join", func(in *TaskAuthorityFinalInputV4) { in.Join = in.Main },
			"B join origin: "},
		{"relinked tampered B producer", func(in *TaskAuthorityFinalInputV4) {
			in.Producer, in.Image = badProducer, badProducerImage
		}, "B producer origin: "},
		{"relinked tampered B join", func(in *TaskAuthorityFinalInputV4) {
			in.Join, in.Image = badJoin, badJoinImage
		}, "B join origin: "},
		{"missing startup", func(in *TaskAuthorityFinalInputV4) { in.Main = nil },
			"startup origin is absent"},
		{"missing startup name", func(in *TaskAuthorityFinalInputV4) { in.MainName = "" },
			"startup origin is absent"},
		{"foreign startup symbol", func(in *TaskAuthorityFinalInputV4) {
			in.MainName = runtimeabi.TaskOwnerConstructV3Symbol
		}, "startup origin is not one ordinary entry object"},
		{"failing A replay", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = override(func(c *taskAuthorityConstructorOverrideV4) {
				c.replayErr = errors.New("construction refused")
			})
		}, "A construction replay: construction refused"},
		{"invalid A object set", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = override(func(c *taskAuthorityConstructorOverrideV4) {
				c.set = &runtimeabi.TaskOwnerObjectDigestSetV3{}
			})
		}, "A object set: "},
		{"sealed set with a foreign role digest", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = override(func(c *taskAuthorityConstructorOverrideV4) {
				c.set = &forgedSet
			})
		}, "A role 1 origin is foreign"},
		{"failing A object", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = override(func(c *taskAuthorityConstructorOverrideV4) {
				c.objectErr = errors.New("object refused")
			})
		}, "A role 1 origin: object refused"},
		{"unmarshalable A object", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[0] = unmarshalable
		}, "A role 1 wire: "},
		{"short A site inventory", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = override(func(c *taskAuthorityConstructorOverrideV4) {
				c.sites = fixture.constructor.PrivateBindingSitesV3()[:4]
			})
		}, "private site inventory is incomplete"},
		{"missing A role", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[runtimeabi.TaskOwnerObjectLocatorPageV3-1] = nil
		}, "A role 10 origin is absent"},
		{"unlinked scheduler copy", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[schedulerRole-1] = foreignScheduler
		}, "closed source object is not linked"},
		{"foreign scheduler role", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[schedulerRole-1] = in.Owner[runtimeabi.TaskOwnerObjectMaintenanceV3-1]
		}, "A role 11 origin is foreign"},
		{"relinked tampered scheduler", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[schedulerRole-1], in.Image = badScheduler, badSchedulerImage
		}, "A role 11 origin is foreign"},
		{"tampered scheduler in a sealed set", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[schedulerRole-1], in.Image = badScheduler, badSchedulerImage
			in.Constructor = override(func(c *taskAuthorityConstructorOverrideV4) {
				c.set = &badSchedulerSet
			})
		}, "A role 11 origin is foreign"},
		{"source-leaf role copy", func(in *TaskAuthorityFinalInputV4) {
			in.Owner[runtimeabi.TaskOwnerObjectSourceLeafV3-1] = leafCopy
		}, "A source-leaf role is not the retained V4 leaf origin"},
		{"missing B join in image", func(in *TaskAuthorityFinalInputV4) {
			in.Image = taskAuthorityLinkForTestV4(t, withoutJoin)
		}, "final image object set is not the closed source set"},
		{"foreign object in image", func(in *TaskAuthorityFinalInputV4) {
			in.Image = taskAuthorityLinkForTestV4(t, withExtra)
		}, "final image object set is not the closed source set"},
		{"missing image", func(in *TaskAuthorityFinalInputV4) { in.Image = nil },
			"retained final image is absent"},
		{"image without retained origin", func(in *TaskAuthorityFinalInputV4) {
			image, err := LinkX64Objects(fixture.objects, "main",
				[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0)
			if err != nil {
				t.Fatal(err)
			}
			in.Image = image
		}, "retained final image is absent"},
		{"foreign checked source", func(in *TaskAuthorityFinalInputV4) {
			in.Checked = otherChecked
		}, "source leaf origin is absent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := base
			test.mutate(&input)
			permit, err := PrepareTaskAuthorityFinalPermitV4(input)
			if err == nil || permit != nil ||
				!strings.HasPrefix(err.Error(), "Task authority final v4: "+test.want) {
				t.Fatalf("prepare = %v, %v; want %q", permit, err, test.want)
			}
		})
	}
}

func TestTaskAuthorityFinalV4DeniesForeignEdgeResolution(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	closed := []*tobj.Object{fixture.input.Main, fixture.input.Producer, fixture.input.Join}
	closed = append(closed, fixture.input.Owner[:]...)
	placed, err := taskAuthorityPlacementsV4(fixture.input.Image, closed)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkTaskAuthorityEdgesV4(fixture.input.Image, placed); err != nil {
		t.Fatal(err)
	}
	producer := fixture.input.Producer
	var call tobj.Reloc
	for _, reloc := range producer.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 {
			call = reloc
			break
		}
	}
	if call.Name == "" {
		t.Fatal("B producer has no call edge")
	}
	at := placed[producer].codeBase + int(call.At)
	fixture.input.Image.Text[at] ^= 0x10
	if err := checkTaskAuthorityEdgesV4(fixture.input.Image, placed); err == nil ||
		!strings.Contains(err.Error(), "is not resolved") {
		t.Fatalf("redirected B edge = %v", err)
	}
	fixture.input.Image.Text[at] ^= 0x10
	byteAt := placed[producer].codeBase
	fixture.input.Image.Text[byteAt] ^= 0x01
	if err := checkTaskAuthorityEdgesV4(fixture.input.Image, placed); err == nil ||
		!strings.Contains(err.Error(), "unpatched Text") {
		t.Fatalf("changed B byte = %v", err)
	}
}

func TestTaskAuthorityFinalV4RefusesMutationBeforeAndAfterRetention(t *testing.T) {
	t.Parallel()
	t.Run("before", func(t *testing.T) {
		for _, mutate := range []func(*TaskAuthorityFinalInputV4){
			func(in *TaskAuthorityFinalInputV4) { in.Producer.Code[0] ^= 1 },
			func(in *TaskAuthorityFinalInputV4) { in.Image.Text[len(in.Image.Text)-1] ^= 1 },
			func(in *TaskAuthorityFinalInputV4) {
				in.Owner[runtimeabi.TaskOwnerObjectSchedulerV3-1].Code[0] ^= 1
			},
			func(in *TaskAuthorityFinalInputV4) { in.Leaf.object.RData[0] ^= 1 },
		} {
			fixture := newTaskAuthorityFinalFixtureV4(t)
			mutate(&fixture.input)
			if permit, err := PrepareTaskAuthorityFinalPermitV4(fixture.input); err == nil {
				t.Fatalf("mutated input received permit %p", permit)
			}
		}
	})
	t.Run("after", func(t *testing.T) {
		fixture := newTaskAuthorityFinalFixtureV4(t)
		permit, err := PrepareTaskAuthorityFinalPermitV4(fixture.input)
		if err != nil {
			t.Fatal(err)
		}
		fixture.input.Owner[runtimeabi.TaskOwnerObjectSchedulerV3-1].Code[0] ^= 1
		if _, err := permit.ConsumeV4(fixture.input); err == nil ||
			!strings.HasPrefix(err.Error(), "Task authority final v4: retained input changed: ") {
			t.Fatalf("mutation after retention = %v", err)
		}
		fixture.input.Owner[runtimeabi.TaskOwnerObjectSchedulerV3-1].Code[0] ^= 1
		if _, err := permit.ConsumeV4(fixture.input); err == nil ||
			!strings.Contains(err.Error(), "already used") {
			t.Fatalf("restored input after failed use = %v", err)
		}
	})
}

func TestTaskAuthorityFinalV4DeniesStalePermitUse(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	permit, err := PrepareTaskAuthorityFinalPermitV4(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	stale := fixture.input
	stale.Image = taskAuthorityLinkForTestV4(t, fixture.objects)
	if _, err := PrepareTaskAuthorityFinalPermitV4(stale); err != nil {
		t.Fatal(err)
	}
	if _, err := permit.ConsumeV4(stale); err == nil ||
		!strings.Contains(err.Error(), "identity changed") {
		t.Fatalf("permit used on another image = %v", err)
	}
	if _, err := permit.ConsumeV4(fixture.input); err == nil {
		t.Fatal("permit survived a stale use")
	}
	var missing *TaskAuthorityFinalPermitV4
	if _, err := missing.ConsumeV4(fixture.input); err == nil {
		t.Fatal("absent permit was admitted")
	}
}

func TestTaskSourceLeafOriginV4DeniesForeignPredecessor(t *testing.T) {
	checked := taskSourceOriginCheckedFixtureV3(t, 3)
	other := taskSourceOriginCheckedFixtureV3(t, 4)
	predecessorLeaf, err := actors.BuildTaskOwnedSourceLeafV3(other, "worker")
	if err != nil {
		t.Fatal(err)
	}
	predecessor, err := CaptureTaskSourceLeafOriginV3(predecessorLeaf, other)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := actors.BuildTaskOwnedSourceLeafV4(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureTaskSourceLeafOriginV4(leaf, predecessor, checked); err == nil {
		t.Fatal("V4 leaf was bound to a foreign V3 predecessor")
	}
	if _, err := CaptureTaskSourceLeafOriginV4(leaf, predecessor, other); err == nil {
		t.Fatal("V4 leaf was bound to a foreign checked source")
	}
	if _, err := CaptureTaskSourceLeafOriginV4(nil, predecessor, other); err == nil {
		t.Fatal("absent V4 leaf was admitted")
	}
}

func TestTaskAuthorityFinalV4HasNoProductionSelection(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	names := []string{
		"PrepareTaskAuthorityFinalPermitV4(",
		"CaptureTaskSourceLeafOriginV4(",
		".ConsumeV4(",
	}
	own := filepath.Join(root, "compiler", "internal", "linker", "linkcore",
		"task_authority_final_v4.go")
	scanned := 0
	for _, dir := range []string{"compiler", "cli"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(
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
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
				path == own {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++
			for _, name := range names {
				if strings.Contains(string(raw), name) {
					t.Errorf("%s selects the final task permit through %q", path, name)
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

type (
	taskAuthorityPlaceMapV4 = map[*tobj.Object]p68ObjectPlacementV3
	taskAuthoritySiteV4     = runtimeabi.TaskOwnerPrivateBindingSiteV3
	taskAuthoritySetV4      = runtimeabi.TaskOwnerObjectDigestSetV3
)

func taskAuthorityCloneObjectForTestV4(t *testing.T, object *tobj.Object) *tobj.Object {
	t.Helper()
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	return clone
}

// taskAuthorityFreeCodeByteForTestV4 returns a Code byte that no relocation
// field covers.
func taskAuthorityFreeCodeByteForTestV4(t *testing.T, object *tobj.Object) int {
	t.Helper()
	used := make(map[int]bool, len(object.Relocs)*4)
	for _, reloc := range object.Relocs {
		if _, data := taskAuthorityDataSectionWidthV4(reloc.Kind); data {
			continue
		}
		for offset := 0; offset < 4; offset++ {
			used[int(reloc.At)+offset] = true
		}
	}
	for index := range object.Code {
		if !used[index] {
			return index
		}
	}
	t.Fatal("object has no free Code byte")
	return 0
}

func taskAuthorityClosedForTestV4(input TaskAuthorityFinalInputV4) []*tobj.Object {
	closed := []*tobj.Object{input.Main, input.Producer, input.Join}
	return append(closed, input.Owner[:]...)
}

func taskAuthorityPlacedCopyForTestV4(
	placed taskAuthorityPlaceMapV4,
) taskAuthorityPlaceMapV4 {
	out := make(taskAuthorityPlaceMapV4, len(placed))
	for object, place := range placed {
		out[object] = place
	}
	return out
}

func taskAuthoritySymbolsCopyForTestV4(symbols map[string]int) map[string]int {
	out := make(map[string]int, len(symbols))
	for name, at := range symbols {
		out[name] = at
	}
	return out
}

type taskAuthorityConstructorOverrideV4 struct {
	*actors.TaskOwnerConstructorV3
	replayErr error
	objectErr error
	set       *taskAuthoritySetV4
	sites     []taskAuthoritySiteV4
}

type taskAuthorityRoleDigestsV4 = [runtimeabi.TaskOwnerObjectRoleCountV3][32]byte

// taskAuthorityForgedSetForTestV4 seals a valid object set over edited role
// and edge digests of the real constructor set.
func taskAuthorityForgedSetForTestV4(
	t *testing.T,
	constructor *actors.TaskOwnerConstructorV3,
	edit func(*taskAuthorityRoleDigestsV4, *[32]byte),
) taskAuthoritySetV4 {
	t.Helper()
	actual := constructor.ObjectSetV3()
	var objects taskAuthorityRoleDigestsV4
	for index := range objects {
		objects[index] = actual.ObjectDigestV3(runtimeabi.TaskOwnerObjectRoleV3(index + 1))
	}
	edges := actual.EdgeDigestV3()
	edit(&objects, &edges)
	set, err := runtimeabi.BuildTaskOwnerObjectDigestSetV3(objects,
		constructor.ProgramBindingV3(), actual.IdentityDigestV3(),
		actual.ChildBindingDigestV3(), edges)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestTaskAuthorityFinalV4ConsumeDeniesChangedObjectSet(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	constructor := &taskAuthorityConstructorOverrideV4{
		TaskOwnerConstructorV3: fixture.constructor,
	}
	fixture.input.Constructor = constructor
	permit, err := PrepareTaskAuthorityFinalPermitV4(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	forged := taskAuthorityForgedSetForTestV4(t, fixture.constructor,
		func(_ *taskAuthorityRoleDigestsV4, edges *[32]byte) { edges[0] ^= 0x01 })
	constructor.set = &forged
	if _, err := permit.ConsumeV4(fixture.input); err == nil ||
		err.Error() != "Task authority final v4: image or origin content changed" {
		t.Fatalf("consume over a resealed object set = %v", err)
	}
}

func (override *taskAuthorityConstructorOverrideV4) ObjectV3(
	role runtimeabi.TaskOwnerObjectRoleV3,
) (*tobj.Object, error) {
	if override.objectErr != nil {
		return nil, override.objectErr
	}
	return override.TaskOwnerConstructorV3.ObjectV3(role)
}

func (override *taskAuthorityConstructorOverrideV4) VerifyReplayV3(
	checked *semantics.CheckedProgram,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	if override.replayErr != nil {
		return override.replayErr
	}
	return override.TaskOwnerConstructorV3.VerifyReplayV3(checked, identity, bindings)
}

func (override *taskAuthorityConstructorOverrideV4) ObjectSetV3() taskAuthoritySetV4 {
	if override.set != nil {
		return *override.set
	}
	return override.TaskOwnerConstructorV3.ObjectSetV3()
}

func (override *taskAuthorityConstructorOverrideV4) PrivateBindingSitesV3() []taskAuthoritySiteV4 {
	if override.sites != nil {
		return override.sites
	}
	return override.TaskOwnerConstructorV3.PrivateBindingSitesV3()
}

type taskSourceLeafOverrideV4 struct {
	taskSourceLeafReplayV4
	replayErr   error
	object      *tobj.Object
	objectErr   error
	predecessor *[32]byte
	activation  *[32]byte
	manifest    *[32]byte
	edges       []tasksourceabi.TaskSourceEdgeV3
	locator     *tasksourceabi.TaskSourceLocatorSiteV3
}

func (override *taskSourceLeafOverrideV4) VerifyReplayV4(
	checked *semantics.CheckedProgram,
) error {
	if override.replayErr != nil {
		return override.replayErr
	}
	return override.taskSourceLeafReplayV4.VerifyReplayV4(checked)
}

func (override *taskSourceLeafOverrideV4) ObjectV4() (*tobj.Object, error) {
	if override.objectErr != nil {
		return nil, override.objectErr
	}
	if override.object != nil {
		return override.object, nil
	}
	return override.taskSourceLeafReplayV4.ObjectV4()
}

func (override *taskSourceLeafOverrideV4) EdgesV4() []tasksourceabi.TaskSourceEdgeV3 {
	if override.edges != nil {
		return override.edges
	}
	return override.taskSourceLeafReplayV4.EdgesV4()
}

func (override *taskSourceLeafOverrideV4) LocatorSiteV4() tasksourceabi.TaskSourceLocatorSiteV3 {
	if override.locator != nil {
		return *override.locator
	}
	return override.taskSourceLeafReplayV4.LocatorSiteV4()
}

func (override *taskSourceLeafOverrideV4) RelocationManifestDigestV4() [32]byte {
	if override.manifest != nil {
		return *override.manifest
	}
	return override.taskSourceLeafReplayV4.RelocationManifestDigestV4()
}

func (override *taskSourceLeafOverrideV4) PredecessorManifestDigestV4() [32]byte {
	if override.predecessor != nil {
		return *override.predecessor
	}
	return override.taskSourceLeafReplayV4.PredecessorManifestDigestV4()
}

func (override *taskSourceLeafOverrideV4) ActivationDigestV4() [32]byte {
	if override.activation != nil {
		return *override.activation
	}
	return override.taskSourceLeafReplayV4.ActivationDigestV4()
}

func taskAuthorityLeafPartsForTestV4(
	t *testing.T,
	checked *semantics.CheckedProgram,
) (*TaskSourceLeafOriginV3, *actors.TaskOwnedSourceLeafV4) {
	t.Helper()
	predecessorLeaf, err := actors.BuildTaskOwnedSourceLeafV3(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	predecessor, err := CaptureTaskSourceLeafOriginV3(predecessorLeaf, checked)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := actors.BuildTaskOwnedSourceLeafV4(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	return predecessor, leaf
}

func TestTaskAuthorityFinalV4PrepareIsOncePerImage(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	first, err := PrepareTaskAuthorityFinalPermitV4(fixture.input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := PrepareTaskAuthorityFinalPermitV4(fixture.input)
	if err == nil || second != nil ||
		err.Error() != "Task authority final v4: image already received its permit" {
		t.Fatalf("second live permit for one image = %p, %v", second, err)
	}
	if _, err := first.ConsumeV4(fixture.input); err != nil {
		t.Fatal(err)
	}
	if again, err := PrepareTaskAuthorityFinalPermitV4(fixture.input); err == nil ||
		again != nil {
		t.Fatalf("prepare after the grant = %p, %v", again, err)
	}
	relinked := fixture.input
	relinked.Image = taskAuthorityLinkForTestV4(t, fixture.objects)
	if _, err := PrepareTaskAuthorityFinalPermitV4(relinked); err != nil {
		t.Fatalf("a separately linked image was refused: %v", err)
	}

	concurrent := fixture.input
	concurrent.Image = taskAuthorityLinkForTestV4(t, fixture.objects)
	const racers = 4
	var wait sync.WaitGroup
	permits := make([]*TaskAuthorityFinalPermitV4, racers)
	failures := make([]error, racers)
	for index := range permits {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			permits[index], failures[index] = PrepareTaskAuthorityFinalPermitV4(concurrent)
		}(index)
	}
	wait.Wait()
	issued := 0
	for index, permit := range permits {
		if permit != nil {
			issued++
			continue
		}
		if message := failures[index].Error(); message !=
			"Task authority final v4: image received a concurrent permit" &&
			message != "Task authority final v4: image already received its permit" {
			t.Fatalf("concurrent loser = %s", message)
		}
	}
	if issued != 1 {
		t.Fatalf("%d concurrent permits for one image", issued)
	}
}

func TestTaskAuthorityFinalV4IssueMarkIsOnceAndWeak(t *testing.T) {
	image := &Result{}
	if taskAuthorityFinalIssuedBeforeV4(image) || !taskAuthorityFinalIssueV4(image) {
		t.Fatal("a fresh image was already marked")
	}
	if !taskAuthorityFinalIssuedBeforeV4(image) || taskAuthorityFinalIssueV4(image) {
		t.Fatal("the issuance mark was set twice")
	}
	if taskAuthorityFinalIssuedBeforeV4(nil) {
		t.Fatal("an absent image is marked")
	}
	key := weak.Make(image)
	image = nil
	for attempt := 0; attempt < 200; attempt++ {
		runtime.GC()
		taskAuthorityFinalIssuedV4.mu.Lock()
		_, marked := taskAuthorityFinalIssuedV4.images[key]
		taskAuthorityFinalIssuedV4.mu.Unlock()
		if !marked {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the mark of an unreachable image was never dropped")
}

func TestTaskAuthorityFinalV4ConsumeDeniesChangedIdentity(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	base := fixture.input
	otherChecked := taskSourceOriginCheckedFixtureV3(t, 4)
	identity, bindings := taskAuthorityCatalogsForTestV4(t)
	leafCopy := *base.Leaf
	ownerCopy := taskAuthorityCloneObjectForTestV4(t, base.Owner[0])
	inputs, err := actors.BuildTaskOwnerConstructorInputsV3(
		base.Checked, "worker", base.Identity, base.Bindings,
	)
	if err != nil {
		t.Fatal(err)
	}
	scheduler, err := actorsrt.BuildTaskOwnerSchedulerV3(inputs)
	if err != nil {
		t.Fatal(err)
	}
	sameTypeConstructor, err := actors.BuildTaskOwnerConstructorV3(inputs, scheduler)
	if err != nil {
		t.Fatal(err)
	}
	var absent *TaskAuthorityFinalPermitV4
	if _, err := absent.ConsumeV4(base); err == nil ||
		err.Error() != "Task authority final v4: permit is absent" {
		t.Fatalf("absent permit use = %v", err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*TaskAuthorityFinalInputV4)
	}{
		{"image", func(in *TaskAuthorityFinalInputV4) {
			in.Image = taskAuthorityLinkForTestV4(t, fixture.objects)
		}},
		{"main name", func(in *TaskAuthorityFinalInputV4) { in.MainName = "other" }},
		{"main", func(in *TaskAuthorityFinalInputV4) {
			in.Main = taskAuthorityCloneObjectForTestV4(t, in.Main)
		}},
		{"producer", func(in *TaskAuthorityFinalInputV4) {
			in.Producer = taskAuthorityCloneObjectForTestV4(t, in.Producer)
		}},
		{"join", func(in *TaskAuthorityFinalInputV4) {
			in.Join = taskAuthorityCloneObjectForTestV4(t, in.Join)
		}},
		{"owner role", func(in *TaskAuthorityFinalInputV4) { in.Owner[0] = ownerCopy }},
		{"leaf", func(in *TaskAuthorityFinalInputV4) { in.Leaf = &leafCopy }},
		{"checked", func(in *TaskAuthorityFinalInputV4) { in.Checked = otherChecked }},
		{"identity", func(in *TaskAuthorityFinalInputV4) { in.Identity = identity }},
		{"bindings", func(in *TaskAuthorityFinalInputV4) { in.Bindings = bindings }},
		{"constructor", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = &taskAuthorityConstructorOverrideV4{
				TaskOwnerConstructorV3: fixture.constructor,
			}
		}},
		{"absent constructor", func(in *TaskAuthorityFinalInputV4) { in.Constructor = nil }},
		{"constructor of the same type", func(in *TaskAuthorityFinalInputV4) {
			in.Constructor = sameTypeConstructor
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := base
			input.Image = taskAuthorityLinkForTestV4(t, fixture.objects)
			permit, err := PrepareTaskAuthorityFinalPermitV4(input)
			if err != nil {
				t.Fatal(err)
			}
			changed := input
			test.mutate(&changed)
			if _, err := permit.ConsumeV4(changed); err == nil ||
				err.Error() != "Task authority final v4: image or origin identity changed" {
				t.Fatalf("consume with a changed %s = %v", test.name, err)
			}
			if !reflect.DeepEqual(permit.input, TaskAuthorityFinalInputV4{}) ||
				permit.patches != nil || permit.digest != ([32]byte{}) {
				t.Fatal("failed use kept the retained input")
			}
			if _, err := permit.ConsumeV4(input); err == nil ||
				!strings.Contains(err.Error(), "already used") {
				t.Fatalf("use after a failed use = %v", err)
			}
		})
	}
}

func TestTaskAuthorityFinalV4PlacementDeniesForeignImageState(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	image := fixture.input.Image
	closed := taskAuthorityClosedForTestV4(fixture.input)
	placed, err := taskAuthorityPlacementsV4(image, closed)
	if err != nil {
		t.Fatal(err)
	}
	leaf := fixture.input.Leaf.object
	producer := fixture.input.Producer
	if len(leaf.RData) == 0 || len(producer.Data) == 0 {
		t.Fatal("fixture has no closed RData or Data bytes")
	}
	flip := func(bytes []byte, at int) []byte {
		out := append([]byte(nil), bytes...)
		out[at] ^= 0x01
		return out
	}
	for _, test := range []struct {
		name   string
		mutate func(*Result, []*tobj.Object) []*tobj.Object
		want   string
	}{
		{"unchanged copy", func(*Result, []*tobj.Object) []*tobj.Object { return nil },
			"normal-stack candidate: retained ordinary origin is absent"},
		{"absent ledger", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.normalStackOriginLedgerV2 = nil
			return nil
		}, "retained final image is absent"},
		{"import call", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.ImportCalls = []ImportCallRel32Reloc{{At: 0, Name: "foreign"}}
			return nil
		}, "final image has a foreign import or provider route"},
		{"IAT relocation", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.IATRelocs = []IATDisp32Reloc{{At: 0, Name: "foreign"}}
			return nil
		}, "final image has a foreign import or provider route"},
		{"private memrt root", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.hasPrivateMemrtRoot = true
			return nil
		}, "final image has a foreign import or provider route"},
		{"RTM route", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.runtimeTrustOrdinary = &runtimeTrustOrdinaryBindingV1{}
			return nil
		}, "final image has a foreign import or provider route"},
		{"closed set too small", func(_ *Result, in []*tobj.Object) []*tobj.Object {
			return in[1:]
		}, "final image object set is not the closed source set"},
		{"duplicated object", func(_ *Result, in []*tobj.Object) []*tobj.Object {
			out := append([]*tobj.Object(nil), in...)
			out[1] = out[0]
			return out
		}, "closed source object is duplicated"},
		{"short Text", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.Text = c.Text[:placed[producer].codeBase+1]
			return nil
		}, "closed source placement is out of range"},
		{"short RData", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.RData = c.RData[:placed[leaf].rdataBase]
			return nil
		}, "closed source placement is out of range"},
		{"short Data", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.Data = c.Data[:placed[producer].dataBase]
			return nil
		}, "closed source placement is out of range"},
		{"short NOBITS", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.BSSSize = 0
			return nil
		}, "closed source placement is out of range"},
		{"RData byte", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.RData = flip(c.RData, placed[leaf].rdataBase)
			return nil
		}, "closed source RData or Data bytes differ"},
		{"Data byte", func(c *Result, _ []*tobj.Object) []*tobj.Object {
			c.Data = flip(c.Data, placed[producer].dataBase)
			return nil
		}, "closed source RData or Data bytes differ"},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := *image
			objects := test.mutate(&changed, closed)
			if objects == nil {
				objects = closed
			}
			if _, err := taskAuthorityPlacementsV4(&changed, objects); err == nil ||
				!strings.HasPrefix(err.Error(), test.want) {
				t.Fatalf("placement = %v; want %q", err, test.want)
			}
		})
	}
}

func TestTaskAuthorityFinalV4StartupDeniesForeignEntry(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	base := fixture.input
	placed, err := taskAuthorityPlacementsV4(base.Image, taskAuthorityClosedForTestV4(base))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkTaskAuthorityStartupV4(base, placed); err != nil {
		t.Fatal(err)
	}
	withMain := func(
		in *TaskAuthorityFinalInputV4, edit func(*tobj.Object),
	) taskAuthorityPlaceMapV4 {
		clone := taskAuthorityCloneObjectForTestV4(t, in.Main)
		edit(clone)
		out := taskAuthorityPlacedCopyForTestV4(placed)
		out[clone] = placed[in.Main]
		in.Main = clone
		return out
	}
	withSymbols := func(in *TaskAuthorityFinalInputV4, edit func(map[string]int)) {
		image := *in.Image
		image.Symbols = taskAuthoritySymbolsCopyForTestV4(image.Symbols)
		edit(image.Symbols)
		in.Image = &image
	}
	roleDefinedEntry := func(object *tobj.Object) func(
		*TaskAuthorityFinalInputV4,
	) taskAuthorityPlaceMapV4 {
		return func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			name := object.Symbols[0].Name
			mainAt := in.Image.Symbols[in.MainName]
			out := withMain(in, func(clone *tobj.Object) { clone.Symbols[0].Name = name })
			withSymbols(in, func(symbols map[string]int) { symbols[name] = mainAt })
			in.MainName = name
			return out
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4
		want   string
	}{
		{"entry symbol in Data", func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			return withMain(in, func(clone *tobj.Object) {
				clone.Symbols[0].Section = tobj.SymbolSectionDataV1
			})
		}, "startup origin does not own the entry symbol"},
		{"entry moved in image", func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			withSymbols(in, func(symbols map[string]int) { symbols[in.MainName]++ })
			return placed
		}, "startup origin does not own the entry symbol"},
		{"entry absent in image", func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			withSymbols(in, func(symbols map[string]int) { delete(symbols, in.MainName) })
			return placed
		}, "startup origin does not own the entry symbol"},
		{"entry absent in image at Text zero", func(
			in *TaskAuthorityFinalInputV4,
		) taskAuthorityPlaceMapV4 {
			withSymbols(in, func(symbols map[string]int) { delete(symbols, in.MainName) })
			out := taskAuthorityPlacedCopyForTestV4(placed)
			for _, symbol := range in.Main.Symbols {
				if symbol.Name == in.MainName {
					place := out[in.Main]
					place.codeBase = -int(symbol.Offset)
					out[in.Main] = place
				}
			}
			return out
		}, "startup origin does not own the entry symbol"},
		{"startup placement moved", func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			out := taskAuthorityPlacedCopyForTestV4(placed)
			place := out[in.Main]
			place.codeBase += 16
			out[in.Main] = place
			return out
		}, "startup origin does not own the entry symbol"},
		{"entry defined twice", func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			return withMain(in, func(clone *tobj.Object) {
				clone.Symbols = append(clone.Symbols, clone.Symbols[0])
			})
		}, "startup origin is not one ordinary entry object"},
		{"startup with NOBITS", func(in *TaskAuthorityFinalInputV4) taskAuthorityPlaceMapV4 {
			return withMain(in, func(clone *tobj.Object) { clone.BSSBytes = 8 })
		}, "startup origin is not one ordinary entry object"},
		{"entry defined by B producer", roleDefinedEntry(base.Producer),
			"startup symbol is defined by a closed role"},
		{"entry defined by A scheduler",
			roleDefinedEntry(base.Owner[runtimeabi.TaskOwnerObjectSchedulerV3-1]),
			"startup symbol is defined by a closed role"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := base
			changed := test.mutate(&input)
			if err := checkTaskAuthorityStartupV4(input, changed); err == nil ||
				err.Error() != test.want {
				t.Fatalf("startup = %v; want %q", err, test.want)
			}
		})
	}
}

func TestTaskAuthorityFinalV4EdgesDenyUnaccountedRelocations(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	image := fixture.input.Image
	placed, err := taskAuthorityPlacementsV4(image, taskAuthorityClosedForTestV4(fixture.input))
	if err != nil {
		t.Fatal(err)
	}
	if len(image.BSSRelocs) == 0 || len(image.RDataRelocs) == 0 ||
		len(image.DataRelocs) == 0 || len(image.DataDataAbsRelocs) == 0 {
		t.Fatal("fixture lacks a deferred edge kind")
	}
	main := fixture.input.Main
	withMain := func(edit func(*tobj.Object)) taskAuthorityPlaceMapV4 {
		clone := taskAuthorityCloneObjectForTestV4(t, main)
		edit(clone)
		out := taskAuthorityPlacedCopyForTestV4(placed)
		delete(out, main)
		out[clone] = placed[main]
		return out
	}
	for _, test := range []struct {
		name   string
		image  func(*Result)
		placed func() taskAuthorityPlaceMapV4
		want   string
	}{
		{"missing NOBITS edge", func(c *Result) { c.BSSRelocs = c.BSSRelocs[1:] }, nil,
			"NOBITS edge of "},
		{"duplicated NOBITS edge", func(c *Result) {
			c.BSSRelocs = append(append([]BSSDisp32Reloc(nil), c.BSSRelocs...), c.BSSRelocs[0])
		}, nil, "NOBITS edge of "},
		{"missing RData edge", func(c *Result) { c.RDataRelocs = c.RDataRelocs[1:] }, nil,
			"RData edge of "},
		{"duplicated RData edge", func(c *Result) {
			c.RDataRelocs = append(append([]RDataDisp32Reloc(nil), c.RDataRelocs...),
				c.RDataRelocs[0])
		}, nil, "RData edge of "},
		{"missing Data edge", func(c *Result) { c.DataRelocs = c.DataRelocs[1:] }, nil,
			"Data edge of "},
		{"duplicated Data edge", func(c *Result) {
			c.DataRelocs = append(append([]DataDisp32Reloc(nil), c.DataRelocs...), c.DataRelocs[0])
		}, nil, "Data edge of "},
		{"missing Data-section edge", func(c *Result) { c.DataDataAbsRelocs = nil }, nil,
			"Data-section edge of "},
		{"moved image symbol", func(c *Result) {
			c.Symbols = taskAuthoritySymbolsCopyForTestV4(c.Symbols)
			c.Symbols[runtimeabi.TaskOwnerConstructV3Symbol] += 16
		}, nil, "edge \"" + runtimeabi.TaskOwnerConstructV3Symbol + "\" of "},
		{"duplicated Code symbol", nil, func() taskAuthorityPlaceMapV4 {
			out := taskAuthorityPlacedCopyForTestV4(placed)
			out[taskAuthorityCloneObjectForTestV4(t, main)] = placed[main]
			return out
		}, "closed Code symbol \"main\" is duplicated"},
		{"edge to absent symbol", nil, func() taskAuthorityPlaceMapV4 {
			return withMain(func(clone *tobj.Object) { clone.Relocs[0].Name = "__absent_v4" })
		}, "edge \"__absent_v4\" of \"" + main.Module + "\" has a foreign target"},
		{"edge field out of range", nil, func() taskAuthorityPlaceMapV4 {
			return withMain(func(clone *tobj.Object) { clone.Relocs[0].At = 13 })
		}, "edge field of "},
		{"unadmitted edge kind", nil, func() taskAuthorityPlaceMapV4 {
			return withMain(func(clone *tobj.Object) { clone.Relocs[0].Kind = tobj.RelocKind(250) })
		}, "edge kind 250 of "},
		{"overlapping edge fields", nil, func() taskAuthorityPlaceMapV4 {
			return withMain(func(clone *tobj.Object) {
				clone.Relocs = append(clone.Relocs, clone.Relocs[0])
			})
		}, "edge fields of "},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := *image
			if test.image != nil {
				test.image(&changed)
			}
			placement := placed
			if test.placed != nil {
				placement = test.placed()
			}
			if err := checkTaskAuthorityEdgesV4(&changed, placement); err == nil ||
				!strings.HasPrefix(err.Error(), test.want) {
				t.Fatalf("edges = %v; want %q", err, test.want)
			}
		})
	}
	replace := func(object *tobj.Object, edit func(*tobj.Object)) taskAuthorityPlaceMapV4 {
		clone := taskAuthorityCloneObjectForTestV4(t, object)
		edit(clone)
		out := taskAuthorityPlacedCopyForTestV4(placed)
		delete(out, object)
		out[clone] = placed[object]
		return out
	}
	dataEnd, codeEnd := map[*tobj.Object]int{}, map[*tobj.Object]int{}
	for _, object := range taskAuthorityClosedForTestV4(fixture.input) {
		for _, reloc := range object.Relocs {
			end, ends := int(reloc.At)+4, codeEnd
			if width, data := taskAuthorityDataSectionWidthV4(reloc.Kind); data {
				end, ends = int(reloc.At)+width, dataEnd
			}
			if end > ends[object] {
				ends[object] = end
			}
		}
	}
	if len(dataEnd) == 0 || len(codeEnd) == 0 {
		t.Fatal("fixture lacks a Data-section or Code relocation")
	}
	admitted := map[string]taskAuthorityPlaceMapV4{
		"Data symbol named like a Code symbol": withMain(func(clone *tobj.Object) {
			symbol := clone.Symbols[0]
			symbol.Section, symbol.Offset = tobj.SymbolSectionDataV1, 0
			clone.Symbols = append(clone.Symbols, symbol)
		}),
	}
	for object, end := range dataEnd {
		admitted["Data ends at a Data-section field "+object.Module] = replace(object,
			func(clone *tobj.Object) { clone.Data = clone.Data[:end] })
	}
	for object, end := range codeEnd {
		admitted["Code ends at an edge field "+object.Module] = replace(object,
			func(clone *tobj.Object) { clone.Code = clone.Code[:end] })
	}
	for name, placement := range admitted {
		if err := checkTaskAuthorityEdgesV4(image, placement); err != nil {
			t.Fatalf("%s: edges = %v", name, err)
		}
	}
	for object, end := range dataEnd {
		short := replace(object, func(clone *tobj.Object) { clone.Data = clone.Data[:end-1] })
		if err := checkTaskAuthorityEdgesV4(image, short); err == nil ||
			!strings.HasPrefix(err.Error(), "Data-section edge of ") {
			t.Fatalf("Data short of a Data-section field of %s: edges = %v", object.Module, err)
		}
	}
}

func TestTaskAuthorityFinalV4PrivatePatchesDenyForeignSites(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	base := fixture.input
	placed, err := taskAuthorityPlacementsV4(base.Image, taskAuthorityClosedForTestV4(base))
	if err != nil {
		t.Fatal(err)
	}
	set := fixture.constructor.ObjectSetV3()
	if _, err := taskAuthorityPrivatePatchesV4(base, set, placed); err != nil {
		t.Fatal(err)
	}
	original := fixture.constructor.PrivateBindingSitesV3()
	firstOf := func(kind runtimeabi.TaskOwnerPrivateBindingKindV3) int {
		for index, site := range original {
			if site.Kind == kind {
				return index
			}
		}
		t.Fatalf("site kind %d is absent", kind)
		return 0
	}
	provider := firstOf(runtimeabi.TaskOwnerPrivateProviderBSSV3)
	locator := firstOf(runtimeabi.TaskOwnerPrivateLocatorV3)
	gate := firstOf(runtimeabi.TaskOwnerPrivateReturnGateV3)
	registry := firstOf(runtimeabi.TaskOwnerPrivateSourceRegistryV4)
	owner := func(role runtimeabi.TaskOwnerObjectRoleV3) *tobj.Object {
		return base.Owner[role-1]
	}
	sourceOf := func(site taskAuthoritySiteV4) *tobj.Object {
		return owner(site.SourceRole)
	}
	relocatedOffset := func(object *tobj.Object) uint32 {
		for _, reloc := range object.Relocs {
			if _, data := taskAuthorityDataSectionWidthV4(reloc.Kind); !data && reloc.At >= 3 {
				return reloc.At
			}
		}
		t.Fatal("source object has no Code relocation")
		return 0
	}
	without := func(kind runtimeabi.TaskOwnerPrivateBindingKindV3, all bool) func(
		[]taskAuthoritySiteV4,
	) []taskAuthoritySiteV4 {
		return func(
			sites []taskAuthoritySiteV4,
		) []taskAuthoritySiteV4 {
			out := sites[:0:0]
			dropped := false
			for _, site := range sites {
				if site.Kind == kind && (all || !dropped) {
					dropped = true
					continue
				}
				out = append(out, site)
			}
			return out
		}
	}
	edit := func(index int, change func(*taskAuthoritySiteV4)) func(
		[]taskAuthoritySiteV4,
	) []taskAuthoritySiteV4 {
		return func(
			sites []taskAuthoritySiteV4,
		) []taskAuthoritySiteV4 {
			change(&sites[index])
			return sites
		}
	}
	retarget := func(site *taskAuthoritySiteV4,
		role runtimeabi.TaskOwnerObjectRoleV3) {
		site.TargetRole = role
		site.TargetModule = owner(role).Module
		site.TargetObjectDigest = set.ObjectDigestV3(role)
	}
	withOwner := func(role runtimeabi.TaskOwnerObjectRoleV3, change func(*tobj.Object)) func(
		*TaskAuthorityFinalInputV4, taskAuthorityPlaceMapV4,
	) {
		return func(in *TaskAuthorityFinalInputV4, out taskAuthorityPlaceMapV4) {
			clone := taskAuthorityCloneObjectForTestV4(t, in.Owner[role-1])
			change(clone)
			out[clone] = out[in.Owner[role-1]]
			in.Owner[role-1] = clone
		}
	}
	type siteEdit = func(
		[]taskAuthoritySiteV4,
	) []taskAuthoritySiteV4
	type inputEdit = func(*TaskAuthorityFinalInputV4, taskAuthorityPlaceMapV4)
	front := func(index int, change func(*taskAuthoritySiteV4)) siteEdit {
		return func(sites []taskAuthoritySiteV4) []taskAuthoritySiteV4 {
			change(&sites[index])
			sites[0], sites[index] = sites[index], sites[0]
			return sites
		}
	}
	donate := func(forbidden runtimeabi.TaskOwnerObjectRoleV3) func(*taskAuthoritySiteV4) {
		for _, from := range original {
			if from.Kind == runtimeabi.TaskOwnerPrivateLocatorV3 &&
				from.SourceRole != forbidden && sourceOf(from).BSSBytes == 0 {
				return func(site *taskAuthoritySiteV4) {
					site.SourceRole, site.SourceOffset = from.SourceRole, from.SourceOffset
					site.SourceObjectDigest = from.SourceObjectDigest
				}
			}
		}
		t.Fatalf("no locator site can donate a source other than role %d", forbidden)
		return nil
	}
	rdataRole := runtimeabi.TaskOwnerObjectRoleV3(0)
	for role := runtimeabi.TaskOwnerObjectMemoryProviderV3; role <
		runtimeabi.TaskOwnerObjectRoleLimitV3; role++ {
		if role != runtimeabi.TaskOwnerObjectSourceLeafV3 && len(owner(role).RData) > 0 {
			rdataRole = role
			break
		}
	}
	if rdataRole == 0 {
		t.Fatal("no other role carries RData")
	}
	withText := func(change func(text []byte, at int)) inputEdit {
		return func(in *TaskAuthorityFinalInputV4, out taskAuthorityPlaceMapV4) {
			image := *in.Image
			image.Text = append([]byte(nil), image.Text...)
			site := original[provider]
			change(image.Text, out[in.Owner[site.SourceRole-1]].codeBase+int(site.SourceOffset))
			in.Image = &image
		}
	}
	withSourceReloc := func(at uint32) inputEdit {
		return withOwner(original[provider].SourceRole, func(clone *tobj.Object) {
			clone.Relocs = append(clone.Relocs, tobj.Reloc{Kind: tobj.RelocBSSDisp32, At: at})
		})
	}
	pageShapedProvider := func(in *TaskAuthorityFinalInputV4, out taskAuthorityPlaceMapV4) {
		providerRole := runtimeabi.TaskOwnerObjectMemoryProviderV3
		withOwner(providerRole, func(clone *tobj.Object) {
			clone.BSSBytes = taskAuthorityLocatorBytesV4
		})(in, out)
		place := out[in.Owner[providerRole-1]]
		place.bssBase = out[in.Owner[runtimeabi.TaskOwnerObjectLocatorPageV3-1]].bssBase
		out[in.Owner[providerRole-1]] = place
	}
	const virgin = "private source field is not a virgin RIP LEA"
	for _, test := range []struct {
		name  string
		sites siteEdit
		input func(*TaskAuthorityFinalInputV4, taskAuthorityPlaceMapV4)
		want  string
	}{
		{"short inventory", func(
			sites []taskAuthoritySiteV4,
		) []taskAuthoritySiteV4 {
			return sites[:4]
		}, nil, "private site inventory is incomplete"},
		{"long inventory", func(
			sites []taskAuthoritySiteV4,
		) []taskAuthoritySiteV4 {
			for len(sites) <= 256 {
				sites = append(sites, sites[0])
			}
			return sites
		}, nil, "private site inventory is incomplete"},
		{"zero source role", edit(provider, func(site *taskAuthoritySiteV4) {
			site.SourceRole = 0
		}), nil, "private site role is invalid"},
		{"source role past limit", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.SourceRole = runtimeabi.TaskOwnerObjectRoleLimitV3
			}), nil, "private site role is invalid"},
		{"zero target role", edit(provider, func(site *taskAuthoritySiteV4) {
			site.TargetRole = 0
		}), nil, "private site role is invalid"},
		{"target role past limit", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.TargetRole = runtimeabi.TaskOwnerObjectRoleLimitV3
			}), nil, "private site role is invalid"},
		{"foreign target module", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.TargetModule = "__foreign_v4"
			}), nil, "private site identity differs"},
		{"foreign source digest", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.SourceObjectDigest[0] ^= 0x01
			}), nil, "private site identity differs"},
		{"foreign target digest", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.TargetObjectDigest[0] ^= 0x01
			}), nil, "private site identity differs"},
		{"source offset before opcode", edit(provider,
			func(site *taskAuthoritySiteV4) { site.SourceOffset = 2 }),
			nil, "private site identity differs"},
		{"source offset past Code", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.SourceOffset = uint32(len(sourceOf(*site).Code) - 3)
			}), nil, "private site identity differs"},
		{"duplicated site", func(
			sites []taskAuthoritySiteV4,
		) []taskAuthoritySiteV4 {
			sites[provider+1] = sites[provider]
			return sites
		}, nil, "private source field is not a virgin RIP LEA"},
		{"shifted source field", edit(provider,
			func(site *taskAuthoritySiteV4) { site.SourceOffset++ }),
			nil, "private source field is not a virgin RIP LEA"},
		{"relocated source field", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.SourceOffset = relocatedOffset(sourceOf(*site))
			}), nil, "private source field is not a virgin RIP LEA"},
		{"locator to another role", edit(locator,
			func(site *taskAuthoritySiteV4) {
				retarget(site, runtimeabi.TaskOwnerObjectMemoryProviderV3)
			}), nil, "private locator target differs"},
		{"locator target offset", edit(locator,
			func(site *taskAuthoritySiteV4) { site.TargetOffset = 64 }),
			nil, "private locator target differs"},
		{"locator page size", nil, withOwner(runtimeabi.TaskOwnerObjectLocatorPageV3,
			func(clone *tobj.Object) { clone.BSSBytes *= 2 }),
			"private locator target differs"},
		{"locator page alignment", nil, func(
			in *TaskAuthorityFinalInputV4, out taskAuthorityPlaceMapV4,
		) {
			page := in.Owner[runtimeabi.TaskOwnerObjectLocatorPageV3-1]
			place := out[page]
			place.bssBase += 64
			out[page] = place
		}, "private locator target differs"},
		{"return gate from another role", edit(locator,
			func(site *taskAuthoritySiteV4) {
				site.Kind = runtimeabi.TaskOwnerPrivateReturnGateV3
			}), nil, "private return gate differs"},
		{"return gate past Code", edit(gate,
			func(site *taskAuthoritySiteV4) {
				site.TargetOffset = uint32(len(owner(site.TargetRole).Code))
			}), nil, "private return gate differs"},
		{"provider from another role", edit(registry,
			func(site *taskAuthoritySiteV4) {
				site.Kind = runtimeabi.TaskOwnerPrivateProviderBSSV3
			}), nil, "private provider lifecycle target differs"},
		{"provider past NOBITS", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.TargetOffset = uint32(owner(site.TargetRole).BSSBytes)
			}), nil, "private provider lifecycle target differs"},
		{"provider source with NOBITS", nil, withOwner(original[provider].SourceRole,
			func(clone *tobj.Object) { clone.BSSBytes = 64 }),
			"private provider lifecycle target differs"},
		{"registry from another role", edit(gate,
			func(site *taskAuthoritySiteV4) {
				site.Kind = runtimeabi.TaskOwnerPrivateSourceRegistryV4
			}), nil, "private source registry target differs"},
		{"registry target offset", edit(registry,
			func(site *taskAuthoritySiteV4) { site.TargetOffset = 4 }),
			nil, "private source registry target differs"},
		{"registry without RData", nil, withOwner(original[registry].TargetRole,
			func(clone *tobj.Object) { clone.RData = nil }),
			"private source registry target differs"},
		{"full inventory", func(
			sites []taskAuthoritySiteV4,
		) []taskAuthoritySiteV4 {
			for len(sites) < 256 {
				sites = append(sites, sites[0])
			}
			return sites
		}, nil, virgin},
		{"first admitted source offset", edit(provider,
			func(site *taskAuthoritySiteV4) { site.SourceOffset = 3 }), nil, virgin},
		{"last admitted source offset", edit(provider,
			func(site *taskAuthoritySiteV4) {
				site.SourceOffset = uint32(len(sourceOf(*site).Code) - 4)
			}), nil, virgin},
		{"relocated field head", nil,
			withSourceReloc(original[provider].SourceOffset - 3), virgin},
		{"relocated field tail", nil,
			withSourceReloc(original[provider].SourceOffset + 3), virgin},
		{"written source field", nil,
			withText(func(text []byte, at int) { text[at] = 0x01 }), virgin},
		{"foreign ModRM", nil,
			withText(func(text []byte, at int) { text[at-1] = 0x00 }), virgin},
		{"foreign opcode", nil,
			withText(func(text []byte, at int) { text[at-2] = 0x8b }), virgin},
		{"foreign REX", nil,
			withText(func(text []byte, at int) { text[at-3] = 0x40 }), virgin},
		{"locator to a page-shaped role", front(locator, func(site *taskAuthoritySiteV4) {
			retarget(site, runtimeabi.TaskOwnerObjectMemoryProviderV3)
		}), pageShapedProvider, "private locator target differs"},
		{"return gate from a foreign source", front(gate,
			donate(runtimeabi.TaskOwnerObjectRuntimeOwnerV3)), nil,
			"private return gate differs"},
		{"return gate to a foreign role", edit(gate, func(site *taskAuthoritySiteV4) {
			retarget(site, runtimeabi.TaskOwnerObjectMemoryProviderV3)
			site.TargetOffset = 0
		}), nil, "private return gate differs"},
		{"provider from a foreign source", front(provider,
			donate(runtimeabi.TaskOwnerObjectMemoryOwnerExtensionV3)), nil,
			"private provider lifecycle target differs"},
		{"provider to a foreign role", edit(provider, func(site *taskAuthoritySiteV4) {
			retarget(site, runtimeabi.TaskOwnerObjectLocatorPageV3)
			site.TargetOffset = 0
		}), nil, "private provider lifecycle target differs"},
		{"registry from a foreign source", front(registry,
			donate(runtimeabi.TaskOwnerObjectSchedulerV3)), nil,
			"private source registry target differs"},
		{"registry to a foreign role", edit(registry, func(site *taskAuthoritySiteV4) {
			retarget(site, rdataRole)
		}), nil, "private source registry target differs"},
		{"unknown kind", edit(provider, func(site *taskAuthoritySiteV4) {
			site.Kind = 99
		}), nil, "private site kind differs"},
		{"two locators", without(runtimeabi.TaskOwnerPrivateLocatorV3, false), nil,
			"private role cardinality differs"},
		{"no return gate", without(runtimeabi.TaskOwnerPrivateReturnGateV3, true), nil,
			"private role cardinality differs"},
		{"no provider", without(runtimeabi.TaskOwnerPrivateProviderBSSV3, true), nil,
			"private role cardinality differs"},
		{"no registry", without(runtimeabi.TaskOwnerPrivateSourceRegistryV4, true), nil,
			"private role cardinality differs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := base
			out := taskAuthorityPlacedCopyForTestV4(placed)
			if test.input != nil {
				test.input(&input, out)
			}
			sites := append([]taskAuthoritySiteV4(nil), original...)
			if test.sites != nil {
				sites = test.sites(sites)
			}
			input.Constructor = &taskAuthorityConstructorOverrideV4{
				TaskOwnerConstructorV3: fixture.constructor, sites: sites,
			}
			if _, err := taskAuthorityPrivatePatchesV4(input, set, out); err == nil ||
				err.Error() != test.want {
				t.Fatalf("patches = %v; want %q", err, test.want)
			}
		})
	}
	input, out := base, taskAuthorityPlacedCopyForTestV4(placed)
	withOwner(original[provider].SourceRole, func(clone *tobj.Object) {
		clone.Relocs = append(clone.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDataAbs64, At: original[provider].SourceOffset,
		})
	})(&input, out)
	if _, err := taskAuthorityPrivatePatchesV4(input, set, out); err != nil {
		t.Fatalf("Data-section field beside a source field: patches = %v", err)
	}
}

func TestTaskAuthorityFinalV4DigestBindsEveryInput(t *testing.T) {
	t.Parallel()
	fixture := newTaskAuthorityFinalFixtureV4(t)
	base := fixture.input
	placed, err := taskAuthorityPlacementsV4(base.Image, taskAuthorityClosedForTestV4(base))
	if err != nil {
		t.Fatal(err)
	}
	set := fixture.constructor.ObjectSetV3()
	patches, err := taskAuthorityPrivatePatchesV4(base, set, placed)
	if err != nil {
		t.Fatal(err)
	}
	want := taskAuthorityFinalDigestV4(base, set, placed, patches)
	if want != taskAuthorityFinalDigestV4(base, set, placed, patches) {
		t.Fatal("final digest is not deterministic")
	}
	otherSet := taskAuthoritySetV4{}
	for _, test := range []struct {
		name   string
		mutate func(
			*TaskAuthorityFinalInputV4, *taskAuthoritySetV4,
			taskAuthorityPlaceMapV4, []TaskAuthorityFinalPatchV4,
		)
	}{
		{"image", func(in *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			image := *in.Image
			ledger := *image.normalStackOriginLedgerV2
			ledger.finalSHA[0] ^= 0x01
			image.normalStackOriginLedgerV2 = &ledger
			in.Image = &image
		}},
		{"leaf seal", func(in *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			leaf := *in.Leaf
			leaf.seal[0] ^= 0x01
			in.Leaf = &leaf
		}},
		{"object set", func(_ *TaskAuthorityFinalInputV4, s *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			*s = otherSet
		}},
		{"main name", func(in *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			in.MainName = "other"
		}},
		{"object bytes", func(in *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			out taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			clone := taskAuthorityCloneObjectForTestV4(t, in.Main)
			clone.Code[0] ^= 0x01
			out[clone] = out[in.Main]
			in.Main = clone
		}},
		{"owner object bytes", func(in *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			out taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			clone := taskAuthorityCloneObjectForTestV4(t, in.Owner[0])
			clone.Code[0] ^= 0x01
			out[clone] = out[in.Owner[0]]
			in.Owner[0] = clone
		}},
		{"Code placement", func(in *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			out taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			place := out[in.Main]
			place.codeBase++
			out[in.Main] = place
		}},
		{"NOBITS placement", func(in *TaskAuthorityFinalInputV4,
			_ *taskAuthoritySetV4,
			out taskAuthorityPlaceMapV4, _ []TaskAuthorityFinalPatchV4) {
			place := out[in.Main]
			place.bssBase++
			out[in.Main] = place
		}},
		{"patch place", func(_ *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, p []TaskAuthorityFinalPatchV4) {
			p[0].TextAt++
		}},
		{"patch value", func(_ *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, p []TaskAuthorityFinalPatchV4) {
			p[0].Value++
		}},
		{"patch kind", func(_ *TaskAuthorityFinalInputV4, _ *taskAuthoritySetV4,
			_ taskAuthorityPlaceMapV4, p []TaskAuthorityFinalPatchV4) {
			p[0].Kind++
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input, changedSet := base, set
			out := taskAuthorityPlacedCopyForTestV4(placed)
			changedPatches := append([]TaskAuthorityFinalPatchV4(nil), patches...)
			test.mutate(&input, &changedSet, out, changedPatches)
			if taskAuthorityFinalDigestV4(input, changedSet, out, changedPatches) == want {
				t.Fatalf("final digest ignores the %s", test.name)
			}
		})
	}
}

func TestTaskSourceLeafOriginV4DeniesForeignLeafIdentity(t *testing.T) {
	checked := taskSourceOriginCheckedFixtureV3(t, 3)
	predecessor, leaf := taskAuthorityLeafPartsForTestV4(t, checked)
	origin, err := CaptureTaskSourceLeafOriginV4(leaf, predecessor, checked)
	if err != nil {
		t.Fatal(err)
	}
	object, err := leaf.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	changedObject := taskAuthorityCloneObjectForTestV4(t, object)
	changedObject.Code[taskAuthorityFreeCodeByteForTestV4(t, changedObject)] ^= 0x01
	zeroManifestObject := taskAuthorityCloneObjectForTestV4(t, object)
	clear(zeroManifestObject.RData[len(zeroManifestObject.RData)-32:])
	var zero, other [32]byte
	other[0] = 0x01
	edges := append(append([]tasksourceabi.TaskSourceEdgeV3(nil), leaf.EdgesV4()...),
		tasksourceabi.TaskSourceEdgeV3{})
	locator := leaf.LocatorSiteV4()
	locator.At++
	mutatedPredecessor, _ := taskAuthorityLeafPartsForTestV4(t, checked)
	mutatedPredecessor.object.Code[0] ^= 0x01
	staleObject := taskAuthorityCloneObjectForTestV4(t, object)
	staleObject.Version = 1
	foreignPredecessor, _ := taskAuthorityLeafPartsForTestV4(
		t, taskSourceOriginCheckedFixtureV3(t, 4),
	)
	for _, test := range []struct {
		name        string
		leaf        taskSourceLeafReplayV4
		predecessor *TaskSourceLeafOriginV3
		checked     *semantics.CheckedProgram
		want        string
	}{
		{"absent leaf", nil, predecessor, checked, "leaf origin is absent"},
		{"typed absent leaf", (*taskSourceLeafOverrideV4)(nil), predecessor, checked,
			"leaf origin is absent"},
		{"absent predecessor", leaf, nil, checked, "leaf origin is absent"},
		{"foreign predecessor source", leaf, foreignPredecessor, checked,
			"leaf origin is absent"},
		{"absent checked source", leaf, predecessor, nil, "leaf origin is absent"},
		{"changed predecessor", leaf, mutatedPredecessor, checked, "leaf predecessor: "},
		{"failing replay", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, replayErr: errors.New("replay refused"),
		}, predecessor, checked, "leaf replay: replay refused"},
		{"failing object", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, objectErr: errors.New("object refused"),
		}, predecessor, checked, "leaf object: object refused"},
		{"unmarshalable object", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, object: staleObject,
		}, predecessor, checked, "leaf wire: "},
		{"changed object", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, object: changedObject,
		}, predecessor, checked, "leaf object differs from V3 derivation"},
		{"foreign predecessor manifest", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, predecessor: &other,
		}, predecessor, checked, "leaf manifest or edge identity differs"},
		{"foreign activation", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, activation: &other,
		}, predecessor, checked, "leaf manifest or edge identity differs"},
		{"zero relocation manifest", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, manifest: &zero, object: zeroManifestObject,
		}, predecessor, checked, "leaf manifest or edge identity differs"},
		{"foreign edges", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, edges: edges,
		}, predecessor, checked, "leaf manifest or edge identity differs"},
		{"foreign locator", &taskSourceLeafOverrideV4{
			taskSourceLeafReplayV4: leaf, locator: &locator,
		}, predecessor, checked, "leaf manifest or edge identity differs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := CaptureTaskSourceLeafOriginV4(test.leaf, test.predecessor, test.checked)
			if err == nil || got != nil ||
				!strings.HasPrefix(err.Error(), "Task authority final v4: "+test.want) {
				t.Fatalf("capture = %v, %v; want %q", got, err, test.want)
			}
		})
	}

	otherChecked := taskSourceOriginCheckedFixtureV3(t, 4)
	otherPredecessor, _ := taskAuthorityLeafPartsForTestV4(t, otherChecked)
	for _, test := range []struct {
		name   string
		mutate func(*TaskSourceLeafOriginV4)
		want   string
	}{
		{"foreign predecessor", func(o *TaskSourceLeafOriginV4) {
			o.predecessor = otherPredecessor
		}, "retained leaf origin changed"},
		{"changed predecessor", func(o *TaskSourceLeafOriginV4) {
			o.predecessor = mutatedPredecessor
		}, "leaf predecessor: "},
		{"changed wire", func(o *TaskSourceLeafOriginV4) {
			o.wire = append([]byte(nil), o.wire...)
			o.wire[len(o.wire)-1] ^= 0x01
		}, "retained leaf origin changed"},
		{"changed object bytes", func(o *TaskSourceLeafOriginV4) {
			o.object = taskAuthorityCloneObjectForTestV4(t, o.object)
			o.object.Code[0] ^= 0x01
		}, "retained leaf origin changed"},
		{"changed manifest", func(o *TaskSourceLeafOriginV4) { o.manifest[0] ^= 0x01 },
			"retained leaf origin changed"},
		{"changed post offset", func(o *TaskSourceLeafOriginV4) { o.postAt++ },
			"retained leaf origin changed"},
		{"changed proof offset", func(o *TaskSourceLeafOriginV4) { o.proofAt++ },
			"retained leaf origin changed"},
		{"absent object", func(o *TaskSourceLeafOriginV4) { o.object = nil },
			"leaf origin is absent"},
		{"absent predecessor", func(o *TaskSourceLeafOriginV4) { o.predecessor = nil },
			"leaf origin is absent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := *origin
			test.mutate(&changed)
			if err := changed.verifyCurrentV4(); err == nil ||
				!strings.HasPrefix(err.Error(), "Task authority final v4: "+test.want) {
				t.Fatalf("verify = %v; want %q", err, test.want)
			}
		})
	}
	if err := origin.verifyCurrentV4(); err != nil {
		t.Fatal(err)
	}
	var absent *TaskSourceLeafOriginV4
	if absent.ObjectV4() != nil || origin.ObjectV4() != origin.object {
		t.Fatal("leaf origin object accessor differs")
	}
	if err := absent.verifyCurrentV4(); err == nil ||
		err.Error() != "Task authority final v4: leaf origin is absent" {
		t.Fatalf("absent origin verify = %v", err)
	}
}

func TestTaskSourceLeafOriginV4DerivationDeniesForeignPredecessorCode(t *testing.T) {
	checked := taskSourceOriginCheckedFixtureV3(t, 3)
	predecessor, leaf := taskAuthorityLeafPartsForTestV4(t, checked)
	manifest := leaf.RelocationManifestDigestV4()
	if _, _, _, err := deriveTaskSourceLeafObjectV4(predecessor, manifest); err != nil {
		t.Fatal(err)
	}
	fresh, err := actorprogramrt.BuildActivationSnapshotV2(actorprogram.EntryKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	freshAt := bytes.Index(predecessor.object.Code, fresh)
	if freshAt < 0 {
		t.Fatal("V3 activation is absent")
	}
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
		want   string
	}{
		{"second activation", func(object *tobj.Object) {
			object.Code = append(object.Code, fresh...)
		}, "Task authority final v4: V3 activation is not unique"},
		{"absent activation", func(object *tobj.Object) {
			object.Code[freshAt] ^= 0x01
		}, "Task authority final v4: V3 activation is not unique"},
		{"activation at offset zero", func(object *tobj.Object) {
			object.Code = append([]byte(nil), fresh...)
			object.Relocs = nil
			object.Symbols = object.Symbols[:0]
		}, "Task authority final v4: activation call count is 0"},
		{"undecodable Code", func(object *tobj.Object) {
			object.Code = append(object.Code, 0x06)
		}, "Task authority final v4: V3 Code is undecodable"},
		{"indirect call before activation", func(object *tobj.Object) {
			object.Code = append([]byte{0xff, 0xd0}, fresh...)
			object.Relocs = nil
			object.Symbols = object.Symbols[:0]
		}, "Task authority final v4: activation call count is 0"},
		{"third activation call", func(object *tobj.Object) {
			at := len(object.Code)
			call := []byte{0xe8, 0, 0, 0, 0}
			binary.LittleEndian.PutUint32(call[1:], uint32(int32(freshAt-(at+5))))
			object.Code = append(object.Code, call...)
		}, "Task authority final v4: activation call count is 3"},
		{"truncated registry", func(object *tobj.Object) {
			object.RData = object.RData[:8]
			for index := range object.Relocs {
				if object.Relocs[index].Kind == tobj.RelocRDataDisp32 {
					object.Relocs[index].Addend = 0
				}
			}
		}, "Task authority final v4: V3 registry is truncated"},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := *predecessor
			changed.object = taskAuthorityCloneObjectForTestV4(t, predecessor.object)
			test.mutate(changed.object)
			if _, _, _, err := deriveTaskSourceLeafObjectV4(&changed, manifest); err == nil ||
				err.Error() != test.want {
				t.Fatalf("derive = %v; want %q", err, test.want)
			}
		})
	}
	registry := actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	exact := *predecessor
	exact.object = taskAuthorityCloneObjectForTestV4(t, predecessor.object)
	if len(exact.object.RData) <= registry {
		t.Fatal("V3 leaf has no RData past its registry")
	}
	exact.object.RData = exact.object.RData[:registry]
	for index, reloc := range exact.object.Relocs {
		if reloc.Kind == tobj.RelocRDataDisp32 && int(reloc.Addend) >= registry {
			exact.object.Relocs[index].Addend = 0
		}
	}
	if _, _, _, err := deriveTaskSourceLeafObjectV4(&exact, manifest); err != nil {
		t.Fatalf("derive over an exact registry = %v", err)
	}
}
