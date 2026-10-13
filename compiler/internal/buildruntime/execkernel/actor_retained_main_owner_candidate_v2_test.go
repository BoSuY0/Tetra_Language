package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func actorRetainedCatalogsForTestV2(
	t *testing.T,
) (*runtimeabi.ActorTaskMemoryIdentityCatalogV2, *runtimeabi.MemoryActorChildBindingCatalogV2) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source origin absent")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../.."))
	read := func(spec runtimeabi.ActorTaskMemoryIdentitySourceSpecV2) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
		if err != nil {
			t.Fatal(err)
		}
		const marker = "<!-- TETRA-AUTHORITY-DIGEST-V1\n"
		lines := strings.SplitAfter(string(raw), "\n")
		found := ""
		for start, line := range lines {
			if line != "```text\n" {
				continue
			}
			end := start + 1
			for end < len(lines) && lines[end] != "```\n" {
				end++
			}
			if end+3 >= len(lines) || lines[end+1] != marker ||
				lines[end+2] != "entry_id="+spec.SourceEntryID+"\n" {
				continue
			}
			preimage := strings.Join(lines[start+1:end], "")
			digest := sha256.Sum256([]byte(preimage))
			if found != "" || len(preimage) != spec.PreimageBytes ||
				hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 ||
				lines[end+3] != "payload_sha256="+spec.AuthoredSHA256+"\n" {
				t.Fatal("authored source block differs")
			}
			found = preimage
		}
		if found == "" {
			t.Fatalf("exact source entry missing in %s", spec.SourcePath)
		}
		return found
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

func TestActorRetainedMainOwnerV2RejectsMissingCatalogs(t *testing.T) {
	if _, err := BuildActorRetainedMainOwnerCandidateV2(nil, nil); err == nil {
		t.Fatal("missing catalogs accepted")
	}
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	if _, err := BuildActorRetainedMainOwnerCandidateV2(identity, nil); err == nil {
		t.Fatal("missing child bindings accepted")
	}
	if err := ValidateActorRetainedMainOwnerCandidateV2(nil, identity, bindings); err == nil {
		t.Fatal("missing construction accepted")
	}
}

func TestActorRetainedMainOwnerV2ClosedUnboundSource(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorRetainedMainOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorRetainedMainOwnerCandidateV2(candidate, identity, bindings); err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 896 || !bytes.Equal(object.Data, make([]byte, 896)) {
		t.Fatal("source is not virgin896")
	}
	sites := candidate.EntrySitesV2()
	if len(sites) != 2 {
		t.Fatal("entry set differs")
	}
	for index, site := range sites {
		for _, at := range []uint32{site.ExpectedContinuationImmediate, site.ExpectedGetterImmediate} {
			if binary.LittleEndian.Uint64(object.Code[at:at+8]) != 0 {
				t.Fatal("source origin gate was prebound")
			}
		}
		at := site.GetterCallDisplacement
		getter := actorLifecycleWitnessGetterV3
		from, to := uint64(1), uint64(2)
		if index == 1 {
			getter = actorLifecycleAttachedBindWitnessGetterV3
			from, to = 3, 4
		}
		if object.Code[at-1] != 0xe8 || binary.LittleEndian.Uint32(object.Code[at:at+4]) != 0 ||
			site.GetterFrameDelta != 88 || site.GetterSymbol != getter {
			t.Fatal("getter call origin differs")
		}
		if site.PublicationFrom != from || site.PublicationTo != to ||
			binary.LittleEndian.Uint64(
				object.Code[site.PublicationValueImmediate:site.PublicationValueImmediate+8],
			) != to ||
			!bytes.Equal(
				object.Code[site.PublicationCompareExchangeOffset:site.PublicationCompareExchangeOffset+5],
				[]byte{0xf0, 0x48, 0x0f, 0xb1, 0x0b},
			) {
			t.Fatal("actual pre-admission publication edge differs")
		}
		for _, reloc := range object.Relocs {
			if reloc.At == at || reloc.Kind == tobj.RelocCallRel32 {
				t.Fatal("arbitrary getter call relocation accepted")
			}
		}
	}
	// Returned byte slices and descriptors cannot alter the retained construction.
	object.Code[0] ^= 1
	object.Data[0] = 4
	sites[0].GetterFrameDelta = 0
	fresh, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Data[0] != 0 || candidate.EntrySitesV2()[0].GetterFrameDelta != 88 ||
		fresh.Code[0] == object.Code[0] {
		t.Fatal("mutable object aliases construction")
	}
	if err := ValidateActorRetainedMainOwnerCandidateV2(candidate, identity, bindings); err != nil {
		t.Fatal(err)
	}
}

func TestActorRetainedMainOwnerV2RefusesSourceAndOriginSubstitution(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorRetainedMainOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []struct {
		name string
		edit func(*ActorRetainedMainOwnerCandidateV2)
	}{
		{
			"continuation descriptor",
			func(c *ActorRetainedMainOwnerCandidateV2) { c.sites[0].ExpectedContinuationImmediate++ },
		},
		{
			"getter stack origin",
			func(c *ActorRetainedMainOwnerCandidateV2) { c.sites[1].GetterFrameDelta = 80 },
		},
		{
			"attached getter",
			func(
				c *ActorRetainedMainOwnerCandidateV2,
			) {
				c.sites[1].GetterSymbol = actorLifecycleWitnessGetterV3
			},
		},
		{
			"capture publication",
			func(c *ActorRetainedMainOwnerCandidateV2) { c.sites[0].PublicationTo = 4 },
		},
		{
			"bind publication origin",
			func(c *ActorRetainedMainOwnerCandidateV2) { c.sites[1].PublicationCompareExchangeOffset++ },
		},
		{"identity catalog", func(c *ActorRetainedMainOwnerCandidateV2) { c.identityDigest[0] ^= 1 }},
		{"binding catalog", func(c *ActorRetainedMainOwnerCandidateV2) { c.bindingDigest[0] ^= 1 }},
		{"serialized source", func(c *ActorRetainedMainOwnerCandidateV2) { c.wire[len(c.wire)/2] ^= 1 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *candidate
			changed.wire = append([]byte(nil), candidate.wire...)
			mutation.edit(&changed)
			if ValidateActorRetainedMainOwnerCandidateV2(&changed, identity, bindings) == nil {
				t.Fatal("substitution accepted")
			}
		})
	}
}
