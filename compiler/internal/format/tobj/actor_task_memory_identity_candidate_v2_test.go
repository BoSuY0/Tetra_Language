package tobj

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

// The runtimeabi package tests independently replay the pinned V63/V103
// projections. This package reads the real authored witnesses again; it does
// not fabricate an identity catalog or use a generated runtime provider.
func actorCandidateIdentityForTestV2(t *testing.T) *runtimeabi.ActorTaskMemoryIdentityCatalogV2 {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source location unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	var sources []runtimeabi.ActorTaskMemoryIdentitySourceV2
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(spec.SourcePath)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		tag := regexp.MustCompile(
			"<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + regexp.QuoteMeta(
				spec.SourceEntryID,
			) + "\npayload_sha256=([0-9a-f]{64})\n-->\n",
		)
		matches := tag.FindAllStringSubmatchIndex(text, -1)
		if len(matches) != 1 || !strings.HasSuffix(text[:matches[0][0]], "```\n") {
			t.Fatal("exact authored authority tag absent or duplicated")
		}
		end := matches[0][0] - len("```\n")
		start := strings.LastIndex(text[:end], "```text\n")
		if start < 0 {
			t.Fatal("tag has no attached text block")
		}
		preimage := text[start+len("```text\n") : end]
		digest := sha256.Sum256([]byte(preimage))
		if hex.EncodeToString(digest[:]) != spec.AuthoredSHA256 ||
			spec.AuthoredSHA256 != text[matches[0][2]:matches[0][3]] ||
			len(preimage) != spec.PreimageBytes ||
			!strings.HasPrefix(preimage, "schema="+spec.Schema+"\n") ||
			!strings.HasSuffix(preimage, "\n") {
			t.Fatal("authored evidence differs from tagged current source")
		}
		sources = append(
			sources,
			runtimeabi.ActorTaskMemoryIdentitySourceV2{ID: spec.ID, AuthoredPreimage: preimage},
		)
	}
	if len(sources) != 13 {
		t.Fatal("identity input is not the approved thirteen leaves")
	}
	identity, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	if err := identity.VerifyV2(); err != nil {
		t.Fatal(err)
	}
	return identity
}

func actorCandidateParentForTestV2(
	t *testing.T,
	requirements ObjectRequirementV1,
) ObjectRequirementProfileV1 {
	t.Helper()
	parent, err := NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateObjectRequirementProfileV1(parent); err != nil {
		t.Fatal(err)
	}
	return parent
}

func actorCandidateForTestV2(
	t *testing.T,
	parent ObjectRequirementProfileV1,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) *ActorTaskMemoryIdentityCandidateV2 {
	t.Helper()
	candidate, err := BuildActorTaskMemoryIdentityCandidateV2(parent, identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.VerifyV2(); err != nil {
		t.Fatal(err)
	}
	return candidate
}

func actorCandidateRowForTestV2(
	t *testing.T,
	parent *ObjectRequirementProfileV1,
	kind ObjectContractKindV1,
) *ObjectRequirementRowIdentityV1 {
	t.Helper()
	for i := range parent.Rows {
		if parent.Rows[i].Kind == kind {
			return &parent.Rows[i]
		}
	}
	t.Fatalf("test parent lacks kind %d", kind)
	return nil
}

func TestActorTaskMemoryIdentityCandidateV2CurrentParent(t *testing.T) {
	for _, test := range []struct {
		name         string
		requirements ObjectRequirementV1
		changes      int
	}{
		{"actor", ObjectRequirementOwnerActorTaskV1, 3},
		{"distribution", ObjectRequirementOwnerActorTaskV1 | ObjectRequirementRuntimeHandle4V1, 4},
		{"all-current-rows", (1 << 18) - 1, 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			identity := actorCandidateIdentityForTestV2(t)
			parent := actorCandidateParentForTestV2(t, test.requirements)
			before := CloneObjectRequirementProfileV1(parent)
			// This encodes only the requirement-table metadata. No TOBJ code or
			// Data sections, runtime objects, files or native programs are made.
			wireBefore, err := ObjectContractTableBytesV1(parent)
			if err != nil {
				t.Fatal(err)
			}
			candidate := actorCandidateForTestV2(t, parent, identity)
			rows := candidate.RowsV2()
			if len(rows) != len(parent.Rows) || candidate.DigestV2() == ([32]byte{}) {
				t.Fatal("candidate lost full parent rows")
			}
			wantAffected := map[ObjectContractKindV1]runtimeabi.ActorTaskMemoryIdentityIDV2{
				24: 6,
				25: 4,
				26: 3,
				32: 13,
			}
			changes, entries := 0, 0
			for i, row := range rows {
				if row.Kind != parent.Rows[i].Kind || row.ParentDigest != parent.Rows[i].Digest {
					t.Fatal("parent order or identity changed")
				}
				if leafID := wantAffected[row.Kind]; leafID != 0 {
					leaf, ok := identity.LeafV2(leafID)
					if !ok || row.SuccessorLeaf != leafID ||
						hex.EncodeToString(row.ParentDigest[:]) != leaf.Source.ParentSHA256 ||
						row.SuccessorDigest != sha256.Sum256([]byte(leaf.SuccessorPreimage)) ||
						row.SuccessorDigest == row.ParentDigest {
						t.Fatal("affected row is not the exact source successor")
					}
					changes++
				} else if row.SuccessorLeaf != 0 || row.SuccessorDigest != row.ParentDigest {
					t.Fatal("unaffected parent row changed")
				}
				if row.Kind == 31 {
					entries++
					if hex.EncodeToString(
						row.ParentDigest[:],
					) != "6fd4c6b2483d0f02353291bdf6b1b8a7795224cafac97590a417fbebcc6416b4" {
						t.Fatal("kind31 no longer has current predecessor identity")
					}
				}
			}
			if changes != test.changes || entries != 1 {
				t.Fatal("wrong affected-row or current-entry set")
			}
			if test.name == "actor" && parent.HasRow(24) {
				t.Fatal("distribution row was silently added")
			}
			wireAfter, err := ObjectContractTableBytesV1(parent)
			if err != nil || !bytes.Equal(wireBefore, wireAfter) || !reflect.DeepEqual(parent, before) {
				t.Fatal("candidate changed selected predecessor table bytes")
			}
			again := actorCandidateForTestV2(t, parent, identity)
			if again.DigestV2() != candidate.DigestV2() {
				t.Fatal("same sources and parent are not deterministic")
			}
			// Manually transplanting even one comparison digest into a live V1
			// profile must still fail the existing selected-profile validator.
			for i, row := range rows {
				if row.SuccessorLeaf == 0 {
					continue
				}
				mixed := CloneObjectRequirementProfileV1(parent)
				mixed.Rows[i].Digest = row.SuccessorDigest
				if err := ValidateObjectRequirementProfileV1(mixed); err == nil {
					t.Fatal("unselected successor admitted to a V1 profile")
				}
				if wire, err := ObjectContractTableBytesV1(mixed); err == nil || wire != nil {
					t.Fatal("unselected successor encoded as V1 table")
				}
			}
			rows[0].SuccessorDigest[0] ^= 1
			parent.Rows[0].Digest[0] ^= 1
			*identity = runtimeabi.ActorTaskMemoryIdentityCatalogV2{}
			if err := candidate.VerifyV2(); err != nil {
				t.Fatalf("caller row/catalog mutation reached retained evidence: %v", err)
			}
			retainedWire, err := ObjectContractTableBytesV1(candidate.parent)
			if err != nil || !bytes.Equal(wireBefore, retainedWire) {
				t.Fatal("retained predecessor changed")
			}
		})
	}
}

func TestActorTaskMemoryIdentityCandidateV2InputRefusals(t *testing.T) {
	identity := actorCandidateIdentityForTestV2(t)
	for _, test := range []struct {
		name string
		edit func(*ObjectRequirementProfileV1)
	}{
		{"zero", func(p *ObjectRequirementProfileV1) { *p = ObjectRequirementProfileV1{} }},
		{"non-actor", func(p *ObjectRequirementProfileV1) {
			*p = actorCandidateParentForTestV2(t, ObjectRequirementUsesMemoryV1)
		}},
		{"target", func(p *ObjectRequirementProfileV1) { p.Target = "darwin-arm64" }},
		{
			"schema",
			func(p *ObjectRequirementProfileV1) { p.Schema = "tetra.tobj.object-requirement-profile.v2" },
		},
		{"unknown-bits", func(p *ObjectRequirementProfileV1) { p.Requirements |= 1 << 63 }},
		{
			"unclosed-bits",
			func(p *ObjectRequirementProfileV1) { p.Requirements = ObjectRequirementOwnerActorTaskV1 },
		},
		{"missing-row", func(p *ObjectRequirementProfileV1) { p.Rows = p.Rows[1:] }},
		{
			"extra-row",
			func(p *ObjectRequirementProfileV1) {
				p.Rows = append(
					p.Rows,
					ObjectRequirementRowIdentityV1{Kind: 33},
				)
			},
		},
		{"duplicate-row", func(p *ObjectRequirementProfileV1) { p.Rows[1] = p.Rows[0] }},
		{
			"reordered",
			func(p *ObjectRequirementProfileV1) { p.Rows[0], p.Rows[1] = p.Rows[1], p.Rows[0] },
		},
		{"unaffected-row", func(p *ObjectRequirementProfileV1) { p.Rows[0].Digest[0] ^= 1 }},
		{
			"affected-parent",
			func(p *ObjectRequirementProfileV1) { actorCandidateRowForTestV2(t, p, 24).Digest[0] ^= 1 },
		},
		{"old-entry", func(p *ObjectRequirementProfileV1) {
			raw, err := hex.DecodeString("e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e")
			if err != nil {
				t.Fatal(err)
			}
			copy(actorCandidateRowForTestV2(t, p, 31).Digest[:], raw)
		}},
		{"entry-absent", func(p *ObjectRequirementProfileV1) {
			for i, row := range p.Rows {
				if row.Kind == 31 {
					p.Rows = append(p.Rows[:i], p.Rows[i+1:]...)
					break
				}
			}
		}},
		{"integrated-absent", func(p *ObjectRequirementProfileV1) { p.Rows = p.Rows[:len(p.Rows)-1] }},
		{"successor-as-parent", func(p *ObjectRequirementProfileV1) {
			leaf, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
			if !ok {
				t.Fatal("integrated leaf absent")
			}
			actorCandidateRowForTestV2(t, p, 32).Digest = leaf.SuccessorDigest
		}},
		{"authored-as-parent", func(p *ObjectRequirementProfileV1) {
			leaf, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryScopeV2)
			if !ok {
				t.Fatal("scope leaf absent")
			}
			actorCandidateRowForTestV2(t, p, 26).Digest = sha256.Sum256([]byte(leaf.AuthoredPreimage))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := actorCandidateParentForTestV2(
				t,
				ObjectRequirementOwnerActorTaskV1|ObjectRequirementRuntimeHandle4V1,
			)
			test.edit(&parent)
			if candidate, err := BuildActorTaskMemoryIdentityCandidateV2(
				parent,
				identity,
			); candidate != nil ||
				err == nil {
				t.Fatal("invalid parent received candidate evidence")
			}
		})
	}
	for _, test := range []struct {
		name     string
		identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2
	}{
		{"nil-identity", nil}, {"zero-identity", &runtimeabi.ActorTaskMemoryIdentityCatalogV2{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := actorCandidateParentForTestV2(t, ObjectRequirementOwnerActorTaskV1)
			if candidate, err := BuildActorTaskMemoryIdentityCandidateV2(
				parent,
				test.identity,
			); candidate != nil ||
				err == nil {
				t.Fatal("unverified identity catalog accepted")
			}
		})
	}
}

func TestActorTaskMemoryIdentityCandidateV2RetainedRefusals(t *testing.T) {
	identity := actorCandidateIdentityForTestV2(t)
	for _, test := range []struct {
		name string
		edit func(*ActorTaskMemoryIdentityCandidateV2)
	}{
		{"parent-schema", func(c *ActorTaskMemoryIdentityCandidateV2) { c.parent.Schema = "changed" }},
		{"parent-target", func(c *ActorTaskMemoryIdentityCandidateV2) { c.parent.Target = "changed" }},
		{"parent-bits", func(c *ActorTaskMemoryIdentityCandidateV2) {
			c.parent.Requirements ^= ObjectRequirementOwnerActorTaskV1
		}},
		{"parent-row", func(c *ActorTaskMemoryIdentityCandidateV2) { c.parent.Rows[0].Digest[0] ^= 1 }},
		{"identity-absent", func(c *ActorTaskMemoryIdentityCandidateV2) { c.identity = nil }},
		{"identity-zero", func(c *ActorTaskMemoryIdentityCandidateV2) {
			*c.identity = runtimeabi.ActorTaskMemoryIdentityCatalogV2{}
		}},
		{"rows-missing", func(c *ActorTaskMemoryIdentityCandidateV2) { c.rows = c.rows[1:] }},
		{
			"rows-reordered",
			func(c *ActorTaskMemoryIdentityCandidateV2) { c.rows[0], c.rows[1] = c.rows[1], c.rows[0] },
		},
		{"row-kind", func(c *ActorTaskMemoryIdentityCandidateV2) { c.rows[0].Kind = 33 }},
		{"row-parent", func(c *ActorTaskMemoryIdentityCandidateV2) { c.rows[0].ParentDigest[0] ^= 1 }},
		{
			"row-successor",
			func(c *ActorTaskMemoryIdentityCandidateV2) { c.rows[0].SuccessorDigest[0] ^= 1 },
		},
		{"row-leaf", func(c *ActorTaskMemoryIdentityCandidateV2) {
			c.rows[0].SuccessorLeaf = runtimeabi.ActorTaskMemoryBaseV2
		}},
		{"digest", func(c *ActorTaskMemoryIdentityCandidateV2) { c.digest[0] ^= 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := actorCandidateParentForTestV2(
				t,
				ObjectRequirementOwnerActorTaskV1|ObjectRequirementRuntimeHandle4V1,
			)
			candidate := actorCandidateForTestV2(t, parent, identity)
			test.edit(candidate)
			if err := candidate.VerifyV2(); err == nil {
				t.Fatal("mutated candidate verified")
			}
		})
	}
	var absent *ActorTaskMemoryIdentityCandidateV2
	if absent.VerifyV2() == nil || (&ActorTaskMemoryIdentityCandidateV2{}).VerifyV2() == nil {
		t.Fatal("nil/zero candidate verified")
	}
	if absent.DigestV2() != ([32]byte{}) || absent.RowsV2() != nil {
		t.Fatal("nil candidate exposed evidence")
	}
}
