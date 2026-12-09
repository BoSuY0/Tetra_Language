package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func actorChildSourcesForTestV2(
	t *testing.T,
	f actorIdentityFixtureV2,
) []MemoryActorChildBindingSourceV2 {
	t.Helper()
	specs := MemoryActorChildBindingParentSourcesV2()
	wantSchemas := []string{"tetra.actor.shadow-context-sidecar.v1", "tetra.exec.contract.v1"}
	if len(specs) != len(wantSchemas) {
		t.Fatal("parent-only witness set changed")
	}
	var sources []MemoryActorChildBindingSourceV2
	for i, spec := range specs {
		if spec.ID != 0 || spec.Schema != wantSchemas[i] {
			t.Fatal("parent-only witness became a successor leaf")
		}
		found := false
		for _, block := range f.blocks {
			if block.entry != spec.SourceEntryID {
				continue
			}
			if found || block.path != spec.SourcePath || block.digest != spec.AuthoredSHA256 ||
				len(block.preimage) != spec.PreimageBytes ||
				actorIdentityDigestForTestV2(
					actorIdentityReplaceForTestV2(block.preimage, f.v63),
				) != spec.V63SHA256 ||
				actorIdentityDigestForTestV2(
					actorIdentityReplaceForTestV2(block.preimage, f.parent),
				) != spec.ParentSHA256 {
				t.Fatal("parent-only witness differs from independent authored projection")
			}
			found = true
			sources = append(sources, MemoryActorChildBindingSourceV2{spec.Schema, block.preimage})
		}
		if !found {
			t.Fatalf("parent-only witness missing: %s", spec.Schema)
		}
	}
	return sources
}

func actorChildCatalogForTestV2(
	t *testing.T,
	identity *ActorTaskMemoryIdentityCatalogV2,
	sources []MemoryActorChildBindingSourceV2,
) *MemoryActorChildBindingCatalogV2 {
	t.Helper()
	catalog, err := BuildMemoryActorChildBindingCatalogV2(identity, sources)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.VerifyV2(); err != nil {
		t.Fatal(err)
	}
	return catalog
}

func actorChildLinesForTestV2(t *testing.T, preimage string, prefixes ...string) []string {
	t.Helper()
	var result []string
	for _, prefix := range prefixes {
		var matches []string
		for _, line := range strings.Split(preimage, "\n") {
			if strings.HasPrefix(line, prefix) {
				matches = append(matches, line)
			}
		}
		if len(matches) != 1 {
			t.Fatalf("source prefix %q has %d matches", prefix, len(matches))
		}
		result = append(result, matches[0])
	}
	return result
}

func actorChildExactLineForTestV2(t *testing.T, preimage, line string) {
	t.Helper()
	count := 0
	for _, candidate := range strings.Split(preimage, "\n") {
		if candidate == line {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one exact source line %q, got %d", line, count)
	}
}

func TestMemoryActorChildBindingCatalogV2CurrentSource(t *testing.T) {
	f := actorIdentityFixtureForTestV2(t)
	identity := actorIdentityCatalogForTestV2(t, f.sources)
	sources := actorChildSourcesForTestV2(t, f)
	before := memoryActorChildDescriptorsV1
	catalog := actorChildCatalogForTestV2(t, identity, sources)
	if catalog.DigestV2() == ([32]byte{}) {
		t.Fatal("empty binding identity")
	}
	// These six tuples come from the authored terminal inventory, not from
	// the new binding specification or its returned rows.
	cases := []struct {
		name                  string
		kind                  MemoryActorChildKindV1
		rank, entry           uint32
		extent                uint64
		source, terminal      ActorTaskMemoryIdentityIDV2
		parentWitness         int
		layout, inventoryName string
		prefixes              []string
	}{
		{
			"sidecar",
			1,
			1,
			2,
			262144,
			0,
			8,
			0,
			"actor_shadow_context_sidecar_sha256",
			"ACTOR_SHADOW_CONTEXT_MAPPING",
			[]string{"mapping|", "row|0|", "row|8|", "row|16|", "state|", "binding|", "mapping_lifetime|"},
		},
		{
			"structured",
			2,
			2,
			1,
			46153728,
			3,
			9,
			0,
			"structured_scope_sha256",
			"STRUCTURED_MAPPING",
			[]string{
				"scope_registry|8|",
				"scope_registry|48|",
				"scope_registry|176|",
				"scope_registry|208|",
				"scope_owner|16|",
				"scope_owner_bind|EMPTY_to_BINDING_",
				"scope_owner_bind|publish_ActorSlot_",
				"mapping|zero_tail_offset=",
			},
		},
		{
			"relations",
			3,
			3,
			1,
			67108864,
			5,
			10,
			0,
			"relations_supervision_sha256",
			"RELATION_METADATA_ARENA",
			[]string{
				"relation_index_slot|",
				"relations_root|",
				"admission_transition|",
				"relation_control|",
				"link_claim_control|",
				"system_credit_meta|",
			},
		},
		{
			"system-event",
			4,
			3,
			2,
			16777216,
			5,
			10,
			0,
			"relations_supervision_sha256",
			"SYSTEM_EVENT_MAPPING",
			[]string{
				"system_event|",
				"system_event_kind|",
				"system_credit_state|",
				"system_credit_transition|",
			},
		},
		{
			"kernel-scope",
			5,
			5,
			1,
			2113536,
			0,
			11,
			1,
			"execution_kernel_combined_sha256",
			"KERNEL_SCOPE_BINDING_MAPPING",
			[]string{"provider|", "layout|", "physical_abi|", "reactor_contract|"},
		},
		{
			"deadline",
			6,
			5,
			2,
			548864,
			0,
			11,
			1,
			"execution_kernel_combined_sha256",
			"KERNEL_DEADLINE_MAPPING",
			[]string{"provider|", "layout|", "physical_abi|", "reactor_contract|"},
		},
	}
	var total uint64
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			binding, ok := catalog.BindingV2(test.kind)
			if !ok {
				t.Fatal("missing child")
			}
			parent, ok := MemoryActorChildDescriptorForKindV1(test.kind)
			if !ok || binding.ParentDescriptor != parent || parent.Kind != test.kind ||
				parent.GroupRank != test.rank ||
				parent.EntryKind != test.entry ||
				parent.Extent != test.extent {
				t.Fatal("predecessor tuple changed")
			}
			total += parent.Extent
			terminal, ok := identity.LeafV2(test.terminal)
			if !ok || binding.TerminalIdentity != test.terminal ||
				binding.TerminalSource != terminal.Source ||
				binding.TerminalParentDigest != sha256.Sum256([]byte(terminal.ParentPreimage)) ||
				binding.TerminalSuccessorDigest != terminal.SuccessorDigest {
				t.Fatal("terminal group is not source-bound")
			}
			if test.source != 0 {
				source, ok := identity.LeafV2(test.source)
				if !ok || !reflect.DeepEqual(binding.Source, source) {
					t.Fatal("child source is not the exact catalog leaf")
				}
			} else {
				authored := sources[test.parentWitness].AuthoredPreimage
				v63, parent := actorIdentityReplaceForTestV2(
					authored,
					f.v63,
				), actorIdentityReplaceForTestV2(
					authored,
					f.parent,
				)
				if binding.Source.Source.ID != 0 ||
					binding.Source.AuthoredPreimage != authored ||
					binding.Source.V63Preimage != v63 ||
					binding.Source.ParentPreimage != parent ||
					binding.Source.SuccessorPreimage != parent ||
					binding.Source.SuccessorSchema != sources[test.parentWitness].Schema ||
					binding.Source.SuccessorDigest != sha256.Sum256([]byte(parent)) {
					t.Fatal("parent-only witness was substituted or became a new successor")
				}
			}
			raw := hex.EncodeToString(parent.LayoutDigest[:])
			if test.kind == MemoryActorChildStructuredV1 {
				if raw == binding.Source.Source.AuthoredSHA256 ||
					f.aliases[raw] != binding.Source.Source.AuthoredSHA256 ||
					binding.LayoutAliasRule != "v63-legacy-alias" {
					t.Fatal("structured raw alias was falsely treated as authored bytes")
				}
			} else if raw != binding.Source.Source.AuthoredSHA256 ||
				binding.LayoutAliasRule != "authored-source" {
				t.Fatal("unapproved layout alias")
			}
			content := "sha256_exact_frozen_mapping_before_unmap"
			if test.kind == MemoryActorChildSidecarV1 {
				content = "sha256_exact_frozen_mapping_before_single_unmap"
			}
			inventory := fmt.Sprintf(
				"inventory|%d=%s|mode=UNMAP_RECEIPT|extent=%d|receipt=ActorTerminalUnmapReceiptV1|layout="+
					"%s|content=%s",
				test.entry,
				test.inventoryName,
				test.extent,
				test.layout,
				content,
			)
			if binding.InventoryLine != inventory || binding.LayoutField != test.layout {
				t.Fatal("wrong inventory join")
			}
			for _, stage := range []struct{ preimage, layout string }{
				{terminal.AuthoredPreimage, raw},
				{terminal.V63Preimage, binding.Source.Source.V63SHA256},
				{terminal.ParentPreimage, binding.Source.Source.ParentSHA256},
				{terminal.SuccessorPreimage, hex.EncodeToString(binding.Source.SuccessorDigest[:])},
			} {
				actorChildExactLineForTestV2(t, stage.preimage, fmt.Sprintf("group_rank=%d", test.rank))
				actorChildExactLineForTestV2(t, stage.preimage, test.layout+"="+stage.layout)
				actorChildExactLineForTestV2(t, stage.preimage, inventory)
			}
			wantSource := actorChildLinesForTestV2(t, binding.Source.SuccessorPreimage, test.prefixes...)
			if !reflect.DeepEqual(binding.SourceObligationLines, wantSource) {
				t.Fatal("required source initialization or root obligation lost")
			}
			if test.kind == MemoryActorChildStructuredV1 {
				for _, exact := range []string{
					"scope_owner_bind|EMPTY_to_BINDING_initialize_matching_zero_completion_index_then_ACTIVE",
					"scope_owner_bind|publish_ActorSlot_scope_owner_root_only_after_ACTIVE|rollback_reverse",
				} {
					actorChildExactLineForTestV2(t, binding.Source.AuthoredPreimage, exact)
					actorChildExactLineForTestV2(t, strings.Join(binding.SourceObligationLines, "\n"), exact)
				}
			}
			var wantTerminal []string
			for _, line := range strings.Split(terminal.SuccessorPreimage, "\n") {
				if strings.HasPrefix(line, "inventory|") || strings.HasPrefix(line, "terminal|") ||
					strings.HasPrefix(line, "actor_shadow_terminal|") ||
					strings.HasPrefix(line, "forbidden|") {
					wantTerminal = append(wantTerminal, line)
				}
			}
			if len(wantTerminal) == 0 || !reflect.DeepEqual(binding.TerminalObligationLines, wantTerminal) {
				t.Fatal("terminal inventory, census or state obligation lost")
			}
			if binding.Schema != "tetra.memory.actor-child-binding.v2" ||
				binding.ProofScope != "identity-only-unselected-native-origin-unproved" ||
				binding.IdentityCatalogDigest != identity.DigestV2() {
				t.Fatal("binding claims authority outside identity-only scope")
			}
			obligations := []string{
				"constructor Code and Data origin",
				"mapping and owner generations",
				"including required nonzero generations",
				"before Memory mark-initialized",
				"all six children atomically",
				"single unmap receipt and exact charge release",
				"before any selection or activation",
			}
			if len(binding.NativeProofObligations) != len(obligations) {
				t.Fatal("native proof obligations missing")
			}
			for i, obligation := range obligations {
				if !strings.HasPrefix(binding.NativeProofObligations[i], "UNPROVED: ") ||
					!strings.Contains(binding.NativeProofObligations[i], obligation) {
					t.Fatal("native event was silently proved or omitted")
				}
			}
		})
	}
	if total != 132964352 || before != memoryActorChildDescriptorsV1 {
		t.Fatal("six-child geometry or V1 descriptors changed")
	}
	again := actorChildCatalogForTestV2(t, identity, sources)
	if again.DigestV2() != catalog.DigestV2() {
		t.Fatal("identical source bindings are not deterministic")
	}
	copyBinding, _ := catalog.BindingV2(MemoryActorChildStructuredV1)
	copyBinding.Source.Transforms[0].Parent = "changed"
	copyBinding.SourceObligationLines[0] = "changed"
	copyBinding.TerminalObligationLines[0] = "changed"
	copyBinding.NativeProofObligations[0] = "PROVED"
	copySpecs := MemoryActorChildBindingParentSourcesV2()
	copySpecs[0].Schema = "changed"
	sources[0].AuthoredPreimage = "changed"
	identity.sources[0].AuthoredPreimage = "changed"
	if err := catalog.VerifyV2(); err != nil {
		t.Fatalf("caller-owned evidence mutated retained catalog: %v", err)
	}
	for _, kind := range []MemoryActorChildKindV1{0, 7} {
		if _, ok := catalog.BindingV2(kind); ok {
			t.Fatal("unknown child returned")
		}
	}
}

func TestMemoryActorChildBindingCatalogV2SourceRefusals(t *testing.T) {
	f := actorIdentityFixtureForTestV2(t)
	sources := actorChildSourcesForTestV2(t, f)
	for _, test := range []struct {
		name string
		edit func([]MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2
	}{
		{
			"nil",
			func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 { return nil },
		},
		{
			"missing",
			func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 { return s[:1] },
		},
		{
			"extra",
			func(
				s []MemoryActorChildBindingSourceV2,
			) []MemoryActorChildBindingSourceV2 {
				return append(s, s[0])
			},
		},
		{
			"duplicate",
			func(
				s []MemoryActorChildBindingSourceV2,
			) []MemoryActorChildBindingSourceV2 {
				s[1] = s[0]
				return s
			},
		},
		{"reordered", func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
			s[0], s[1] = s[1], s[0]
			return s
		}},
		{"schema", func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
			s[0].Schema = "tetra.actor.shadow-context-sidecar.v2"
			return s
		}},
		{
			"sidecar-missing-lf",
			func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
				s[0].AuthoredPreimage = strings.TrimSuffix(s[0].AuthoredPreimage, "\n")
				return s
			},
		},
		{"kernel-extra-lf", func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
			s[1].AuthoredPreimage += "\n"
			return s
		}},
		{"sidecar-crlf", func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
			s[0].AuthoredPreimage = strings.ReplaceAll(s[0].AuthoredPreimage, "\n", "\r\n")
			return s
		}},
		{
			"kernel-parent-as-authored",
			func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
				s[1].AuthoredPreimage = actorIdentityReplaceForTestV2(s[1].AuthoredPreimage, f.parent)
				return s
			},
		},
		{
			"kernel-layout-alias",
			func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
				s[1].AuthoredPreimage = strings.Replace(
					s[1].AuthoredPreimage,
					"878db85fd3656e80a0897caab6d6f5ead19f6ff4580d351fba5f8e34e1cdf4cf",
					"1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0",
					1,
				)
				return s
			},
		},
		{
			"sidecar-obligation-omitted",
			func(s []MemoryActorChildBindingSourceV2) []MemoryActorChildBindingSourceV2 {
				s[0].AuthoredPreimage = strings.Replace(
					s[0].AuthoredPreimage,
					"binding|full_slot_generation_map_instance_generation_context_generation_range_and_state\n",
					"",
					1,
				)
				return s
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			identity := actorIdentityCatalogForTestV2(t, f.sources)
			input := append([]MemoryActorChildBindingSourceV2(nil), sources...)
			if catalog, err := BuildMemoryActorChildBindingCatalogV2(
				identity,
				test.edit(input),
			); catalog != nil ||
				err == nil {
				t.Fatal("invalid parent-only witness accepted")
			}
		})
	}
	for _, test := range []struct {
		name string
		edit func(*ActorTaskMemoryIdentityCatalogV2) *ActorTaskMemoryIdentityCatalogV2
	}{
		{
			"nil-identity",
			func(c *ActorTaskMemoryIdentityCatalogV2) *ActorTaskMemoryIdentityCatalogV2 { return nil },
		},
		{"zero-identity", func(c *ActorTaskMemoryIdentityCatalogV2) *ActorTaskMemoryIdentityCatalogV2 {
			return &ActorTaskMemoryIdentityCatalogV2{}
		}},
		{"identity-parent", func(c *ActorTaskMemoryIdentityCatalogV2) *ActorTaskMemoryIdentityCatalogV2 {
			c.leaves[2].Source.ParentSHA256 = c.leaves[2].Source.AuthoredSHA256
			return c
		}},
		{
			"structured-init-omitted",
			func(c *ActorTaskMemoryIdentityCatalogV2) *ActorTaskMemoryIdentityCatalogV2 {
				c.sources[2].AuthoredPreimage = strings.Replace(
					c.sources[2].AuthoredPreimage,
					"scope_owner_bind|EMPTY_to_BINDING_initialize_matching_zero_completion_index_then_ACTIVE\n",
					"",
					1,
				)
				return c
			},
		},
		{
			"structured-publish-omitted",
			func(c *ActorTaskMemoryIdentityCatalogV2) *ActorTaskMemoryIdentityCatalogV2 {
				c.sources[2].AuthoredPreimage = strings.Replace(
					c.sources[2].AuthoredPreimage,
					"scope_owner_bind|publish_ActorSlot_scope_owner_root_only_after_ACTIVE|rollback_reverse\n",
					"",
					1,
				)
				return c
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			identity := test.edit(actorIdentityCatalogForTestV2(t, f.sources))
			if catalog, err := BuildMemoryActorChildBindingCatalogV2(
				identity,
				sources,
			); catalog != nil ||
				err == nil {
				t.Fatal("unverified identity source accepted")
			}
		})
	}
}

func TestMemoryActorChildBindingCatalogV2RetainedRefusals(t *testing.T) {
	f := actorIdentityFixtureForTestV2(t)
	sources := actorChildSourcesForTestV2(t, f)
	for _, test := range []struct {
		name string
		edit func(*MemoryActorChildBindingCatalogV2)
	}{
		{"identity", func(c *MemoryActorChildBindingCatalogV2) { c.identity = nil }},
		{"source", func(c *MemoryActorChildBindingCatalogV2) { c.sources[0].AuthoredPreimage += "\n" }},
		{"digest", func(c *MemoryActorChildBindingCatalogV2) { c.digest[0] ^= 1 }},
		{
			"child-kind",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].ParentDescriptor.Kind = 2 },
		},
		{
			"rank",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].ParentDescriptor.GroupRank++ },
		},
		{
			"entry",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].ParentDescriptor.EntryKind++ },
		},
		{
			"extent",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].ParentDescriptor.Extent += 4096 },
		},
		{
			"layout-digest",
			func(
				c *MemoryActorChildBindingCatalogV2,
			) {
				c.bindings[1].ParentDescriptor.LayoutDigest[0] ^= 1
			},
		},
		{
			"alias-equality",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[1].LayoutAliasRule = "authored-source" },
		},
		{"source-parent", func(c *MemoryActorChildBindingCatalogV2) {
			c.bindings[1].Source.ParentPreimage = c.bindings[1].Source.AuthoredPreimage
		}},
		{"terminal-id", func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].TerminalIdentity++ }},
		{
			"terminal-source",
			func(
				c *MemoryActorChildBindingCatalogV2,
			) {
				c.bindings[0].TerminalSource = c.bindings[1].TerminalSource
			},
		},
		{
			"terminal-parent",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].TerminalParentDigest[0] ^= 1 },
		},
		{
			"terminal-successor",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].TerminalSuccessorDigest[0] ^= 1 },
		},
		{
			"inventory",
			func(
				c *MemoryActorChildBindingCatalogV2,
			) {
				c.bindings[0].InventoryLine = c.bindings[1].InventoryLine
			},
		},
		{
			"layout-field",
			func(
				c *MemoryActorChildBindingCatalogV2,
			) {
				c.bindings[0].LayoutField = c.bindings[1].LayoutField
			},
		},
		{"structured-init-line-missing", func(c *MemoryActorChildBindingCatalogV2) {
			b := &c.bindings[1]
			b.SourceObligationLines = append(b.SourceObligationLines[:5], b.SourceObligationLines[6:]...)
		}},
		{"structured-publish-line-missing", func(c *MemoryActorChildBindingCatalogV2) {
			b := &c.bindings[1]
			b.SourceObligationLines = append(b.SourceObligationLines[:6], b.SourceObligationLines[7:]...)
		}},
		{"source-line-duplicate", func(c *MemoryActorChildBindingCatalogV2) {
			b := &c.bindings[1]
			b.SourceObligationLines[6] = b.SourceObligationLines[5]
		}},
		{"terminal-census", func(c *MemoryActorChildBindingCatalogV2) {
			c.bindings[0].TerminalObligationLines = c.bindings[0].TerminalObligationLines[1:]
		}},
		{
			"native-obligation",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].NativeProofObligations[0] = "PROVED" },
		},
		{
			"catalog-join",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].IdentityCatalogDigest[0] ^= 1 },
		},
		{
			"proof-scope",
			func(c *MemoryActorChildBindingCatalogV2) { c.bindings[0].ProofScope = "native-origin-proved" },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := actorChildCatalogForTestV2(t, actorIdentityCatalogForTestV2(t, f.sources), sources)
			test.edit(catalog)
			if err := catalog.VerifyV2(); err == nil {
				t.Fatal("mutated child binding verified")
			}
		})
	}
	var absent *MemoryActorChildBindingCatalogV2
	if absent.VerifyV2() == nil || (&MemoryActorChildBindingCatalogV2{}).VerifyV2() == nil {
		t.Fatal("nil/zero child catalog verified")
	}
	if absent.DigestV2() != ([32]byte{}) {
		t.Fatal("nil catalog exposed digest")
	}
	if _, ok := absent.BindingV2(1); ok {
		t.Fatal("nil catalog exposed binding")
	}
}
