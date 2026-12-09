package linkcore

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/buildruntime/actorprogramrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/tasksourceabi"
	"tetra_language/compiler/sema/semantics"
)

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
	dir := filepath.Join(root, "compiler", "link", "linker", "linkcore")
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
