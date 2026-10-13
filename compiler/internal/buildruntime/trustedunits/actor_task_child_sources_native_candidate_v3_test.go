package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Read the actual thirteen authored identity witnesses and the two retained
// parent witnesses. No generated row or native source state supplies identity.
func actorNativeCatalogsForTestV3(
	t *testing.T,
) (*runtimeabi.ActorTaskMemoryIdentityCatalogV2, *runtimeabi.MemoryActorChildBindingCatalogV2) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path absent")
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
			"<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + regexp.QuoteMeta(
				spec.SourceEntryID,
			) + "\npayload_sha256=([0-9a-f]{64})\n-->\n",
		)
		matched := tag.FindAllStringSubmatchIndex(text, -1)
		if len(matched) != 1 || !strings.HasSuffix(text[:matched[0][0]], "```\n") {
			t.Fatal("exact authored source tag absent")
		}
		end := matched[0][0] - 4
		start := strings.LastIndex(text[:end], "```text\n")
		if start < 0 {
			t.Fatal("attached authored source body absent")
		}
		body := text[start+8 : end]
		digest := sha256.Sum256([]byte(body))
		if len(body) != spec.PreimageBytes || hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 ||
			text[matched[0][2]:matched[0][3]] != spec.AuthoredSHA256 {
			t.Fatal("authored body identity changed")
		}
		return body
	}
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		sources = append(
			sources,
			runtimeabi.ActorTaskMemoryIdentitySourceV2{ID: spec.ID, AuthoredPreimage: read(spec)},
		)
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	var parents []runtimeabi.MemoryActorChildBindingSourceV2
	for _, spec := range runtimeabi.MemoryActorChildBindingParentSourcesV2() {
		parents = append(
			parents,
			runtimeabi.MemoryActorChildBindingSourceV2{Schema: spec.Schema, AuthoredPreimage: read(spec)},
		)
	}
	bindings, err := runtimeabi.BuildMemoryActorChildBindingCatalogV2(identity, parents)
	if err != nil {
		t.Fatal(err)
	}
	return identity, bindings
}

func actorNativeCloneForTestV3(t *testing.T, object *tobj.Object) *tobj.Object {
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

func TestActorTaskChildSourcesNativeCandidateV3CompleteLayouts(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV3(t)
	objects, err := BuildActorTaskChildSourcesNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorTaskChildSourcesNativeCandidateV3(identity, bindings, objects); err != nil {
		t.Fatal(err)
	}
	if len(objects) != 4 {
		t.Fatal("Actor owns exactly source kinds1..4")
	}
	for index, object := range objects {
		kind := runtimeabi.MemoryActorChildKindV1(index + 1)
		binding, _ := bindings.BindingV2(kind)
		plan, err := actorChildNativePlanV3(identity, binding)
		if err != nil {
			t.Fatal(err)
		}
		var extent uint64
		for _, region := range plan {
			if uint64(region.offset) != extent {
				t.Fatal("whole mapping census has a gap")
			}
			extent += uint64(region.count) * uint64(region.stride)
		}
		if extent != binding.ParentDescriptor.Extent || len(object.Data) != 128 ||
			!bytes.Equal(object.Data, make([]byte, 128)) || object.BSSBytes != 0 {
			t.Fatal("authentic mapping extent or virgin source differs")
		}
		var create, mark, abort int
		for _, relocation := range object.Relocs {
			if relocation.Kind != tobj.RelocCallRel32 {
				continue
			}
			switch relocation.Name {
			case "__rtm_actor_child_create_v2":
				create++
			case "__rtm_actor_child_mark_initialized_v2":
				mark++
			case "__rtm_actor_child_abort_unpublished_v2":
				abort++
			default:
				t.Fatal("source calls an unowned operation")
			}
		}
		if create != 1 || mark != 1 || abort != 0 {
			t.Fatal("source bypasses sole reverse coordinator cleanup")
		}
	}
	// These control words are observable initializer behavior, not a digest
	// substitute. The native census also checks every remaining payload qword.
	structured, _ := bindings.BindingV2(runtimeabi.MemoryActorChildStructuredV1)
	plan, _ := actorChildNativePlanV3(identity, structured)
	if plan[2].count != 131104 || plan[2].stride != 320 || plan[2].words[0].value != 1<<8 ||
		plan[2].words[1].value != 1 {
		t.Fatal("FREE scope generation1 initialization absent")
	}
	relations, _ := bindings.BindingV2(runtimeabi.MemoryActorChildRelationsV1)
	plan, _ = actorChildNativePlanV3(identity, relations)
	if plan[1].words[0].value != 1<<32|0x10 || plan[2].words[0].value != 1<<32|0x20 ||
		plan[3].words[0].value != 1<<32|0x30 {
		t.Fatal("relations control generations/types absent")
	}
}

func TestActorTaskChildSourcesNativeCandidateV3RejectSubstitution(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV3(t)
	objects, err := BuildActorTaskChildSourcesNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []struct {
		name string
		edit func([]*tobj.Object)
	}{
		{"source-code", func(o []*tobj.Object) { o[0].Code[0] ^= 1 }},
		{"source-data", func(o []*tobj.Object) { o[0].Data[64] = 3 }},
		{"owner-generation", func(o []*tobj.Object) { o[2].Data[72] = 1 }},
		{"initializer-layout", func(o []*tobj.Object) { o[1].Data[80] = 1 }},
		{"reserved", func(o []*tobj.Object) { o[3].Data[127] = 1 }},
		{"call-target", func(o []*tobj.Object) { o[0].Relocs[0].Name = "__caller_supplied_origin" }},
		{"source-symbol", func(o []*tobj.Object) { o[1].Symbols[0].Offset++ }},
		{"metadata-only", func(o []*tobj.Object) { o[2].Code = nil }},
		{"missing-source", func(o []*tobj.Object) { o[3] = nil }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := make([]*tobj.Object, len(objects))
			for index := range changed {
				changed[index] = actorNativeCloneForTestV3(t, objects[index])
			}
			mutation.edit(changed)
			if ValidateActorTaskChildSourcesNativeCandidateV3(identity, bindings, changed) == nil {
				t.Fatal("substituted native source was admitted")
			}
		})
	}
}

func TestActorTaskChildSourcesNativeCandidateV3KernelOwnership(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV3(t)
	for _, kind := range []runtimeabi.MemoryActorChildKindV1{5, 6} {
		binding, _ := bindings.BindingV2(kind)
		if _, err := actorChildNativePlanV3(identity, binding); err == nil {
			t.Fatal("Actor source producer claimed a Kernel initializer")
		}
	}
	if objects, err := BuildActorTaskChildSourcesNativeCandidateV3(
		nil,
		bindings,
	); err == nil ||
		objects != nil {
		t.Fatal("unverified source catalog admitted")
	}
}

func TestActorTaskChildSourcesNativeCandidateV3ActualAttachedGuards(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV3(t)
	objects, err := BuildActorTaskChildSourcesNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	guard, err := EmitActorChildAttachedMainGuardV3(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, object := range objects {
		var count int
		for _, relocation := range object.Relocs {
			if relocation.Kind != tobj.RelocDataDisp32 ||
				relocation.Name != "__tetra_kernel_runtime_global_v1" {
				continue
			}
			if relocation.At < guard.Facts.KernelGlobalDisplacementOffset {
				t.Fatal("guard precedes real source Code")
			}
			start := relocation.At - guard.Facts.KernelGlobalDisplacementOffset
			end := uint64(start) + uint64(len(e.Buf))
			if end > uint64(len(object.Code)) {
				t.Fatal("guard exceeds source Code")
			}
			actual := append([]byte(nil), object.Code[start:uint32(end)]...)
			for _, branch := range guard.RefusalBranches {
				for byteIndex := 0; byteIndex < 4; byteIndex++ {
					actual[branch+byteIndex] = 0
				}
			}
			if !bytes.Equal(actual, e.Buf) {
				t.Fatal("source omitted or diverged from genuine attached-main checks")
			}
			// Both actual incoming E8 guards are ahead of this block. No call or
			// stack adjustment intervenes in the fixed source prologue.
			var callers, entries int
			for _, before := range object.Relocs {
				if before.At >= start || before.Kind != tobj.RelocFuncAddrDisp32 {
					continue
				}
				for _, symbol := range object.Symbols {
					if symbol.Section == tobj.SymbolSectionCodeV1 && symbol.HasSignature && symbol.Offset < start {
						if before.Name == symbol.Name {
							entries++
						}
					}
				}
				if strings.HasPrefix(before.Name, "__rtm_actor_source_") {
					callers++
				}
			}
			if callers == 0 || entries == 0 {
				t.Fatal("attached guard has no earlier real caller/target guard")
			}
			frameField := start + guard.Facts.FrameDisplacementOffset
			changed := make([]*tobj.Object, len(objects))
			for index := range changed {
				changed[index] = actorNativeCloneForTestV3(t, objects[index])
			}
			for index := range objects {
				if objects[index] == object {
					binary.LittleEndian.PutUint32(changed[index].Code[frameField:frameField+4], 128)
				}
			}
			if ValidateActorTaskChildSourcesNativeCandidateV3(identity, bindings, changed) == nil {
				t.Fatal("wrong actual frame geometry accepted")
			}
			count++
		}
		if count != 2 {
			t.Fatal("create and initializer do not both use the attached guard")
		}
	}
	// Source fixtures and complete-wire replay establish no actual FS or
	// Kernel lifetime. Genuine entry/role/native proof remains separate.
}
