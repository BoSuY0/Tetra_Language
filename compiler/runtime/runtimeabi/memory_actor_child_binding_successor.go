package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
)

const (
	MemoryActorChildBindingSchemaV2        = "tetra.memory.actor-child-binding.v2"
	MemoryActorChildBindingCatalogSchemaV2 = "tetra.memory.actor-child-binding-catalog.v2"
)

// These two witnesses are parent-only. They do not add successor identities
// beyond the thirteen approved Actor/Task leaves.
type MemoryActorChildBindingSourceV2 struct {
	Schema           string
	AuthoredPreimage string
}

type MemoryActorChildBindingV2 struct {
	Schema                  string
	ParentDescriptor        MemoryActorChildDescriptorV1
	Source                  ActorTaskMemoryIdentityLeafV2
	LayoutAliasRule         string
	TerminalIdentity        ActorTaskMemoryIdentityIDV2
	TerminalSource          ActorTaskMemoryIdentitySourceSpecV2
	TerminalParentDigest    [32]byte
	TerminalSuccessorDigest [32]byte
	InventoryLine           string
	LayoutField             string
	SourceObligationLines   []string
	TerminalObligationLines []string
	NativeProofObligations  []string
	IdentityCatalogDigest   [32]byte
	ProofScope              string
}

type MemoryActorChildBindingCatalogV2 struct {
	identity *ActorTaskMemoryIdentityCatalogV2
	sources  [2]MemoryActorChildBindingSourceV2
	bindings [MemoryActorChildCountV1]MemoryActorChildBindingV2
	digest   [32]byte
}

// ID zero distinguishes a parent-only witness from the thirteen catalog IDs.
func MemoryActorChildBindingParentSourcesV2() []ActorTaskMemoryIdentitySourceSpecV2 {
	result := make([]ActorTaskMemoryIdentitySourceSpecV2, len(memoryActorChildParentSpecsV2))
	for i, spec := range memoryActorChildParentSpecsV2 {
		result[i] = spec.ActorTaskMemoryIdentitySourceSpecV2
	}
	return result
}

func BuildMemoryActorChildBindingCatalogV2(
	identity *ActorTaskMemoryIdentityCatalogV2,
	sources []MemoryActorChildBindingSourceV2,
) (*MemoryActorChildBindingCatalogV2, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	if len(sources) != len(memoryActorChildParentSpecsV2) {
		return nil, fmt.Errorf("Actor child binding v2: exact two parent witnesses required")
	}
	retained, err := BuildActorTaskMemoryIdentityCatalogV2(identity.sources[:])
	if err != nil {
		return nil, err
	}
	catalog := &MemoryActorChildBindingCatalogV2{identity: retained}
	var parents [2]ActorTaskMemoryIdentityLeafV2
	for i, spec := range memoryActorChildParentSpecsV2 {
		if sources[i].Schema != spec.Schema {
			return nil, fmt.Errorf("Actor child binding v2: reordered or unknown parent witness")
		}
		parents[i], err = actorTaskProjectParentV2(spec, sources[i].AuthoredPreimage)
		if err != nil {
			return nil, err
		}
		catalog.sources[i] = sources[i]
	}
	for i, spec := range memoryActorChildBindingSpecsV2 {
		current, ok := MemoryActorChildDescriptorForKindV1(spec.parent.Kind)
		if !ok || current != spec.parent {
			return nil, fmt.Errorf("Actor child binding v2: frozen descriptor %d differs", spec.parent.Kind)
		}
		var source ActorTaskMemoryIdentityLeafV2
		if spec.source != 0 {
			source, ok = retained.LeafV2(spec.source)
			if !ok {
				return nil, fmt.Errorf("Actor child binding v2: source leaf absent")
			}
		} else {
			source = parents[spec.parentWitness]
		}
		terminal, ok := retained.LeafV2(spec.terminal)
		if !ok {
			return nil, fmt.Errorf("Actor child binding v2: terminal leaf absent")
		}
		binding, err := memoryActorChildBindV2(spec, source, terminal, retained.DigestV2())
		if err != nil {
			return nil, err
		}
		catalog.bindings[i] = binding
	}
	catalog.digest, err = actorTaskContentDigestV2(
		MemoryActorChildBindingCatalogSchemaV2,
		catalog.bindings,
	)
	if err != nil {
		return nil, err
	}
	return catalog, nil
}

func (catalog *MemoryActorChildBindingCatalogV2) VerifyV2() error {
	if catalog == nil {
		return fmt.Errorf("Actor child binding v2: catalog absent")
	}
	replayed, err := BuildMemoryActorChildBindingCatalogV2(catalog.identity, catalog.sources[:])
	if err != nil {
		return err
	}
	if catalog.digest != replayed.digest || !reflect.DeepEqual(catalog.bindings, replayed.bindings) {
		return fmt.Errorf("Actor child binding v2: retained binding differs from exact replay")
	}
	return nil
}

func (catalog *MemoryActorChildBindingCatalogV2) DigestV2() [32]byte {
	if catalog == nil {
		return [32]byte{}
	}
	return catalog.digest
}

func (catalog *MemoryActorChildBindingCatalogV2) BindingV2(
	kind MemoryActorChildKindV1,
) (MemoryActorChildBindingV2, bool) {
	if catalog == nil || kind < 1 || kind > MemoryActorChildCountV1 {
		return MemoryActorChildBindingV2{}, false
	}
	binding := catalog.bindings[kind-1]
	binding.Source.Transforms = append(
		[]ActorTaskMemoryIdentityTransformV2(nil),
		binding.Source.Transforms...)
	binding.SourceObligationLines = append([]string(nil), binding.SourceObligationLines...)
	binding.TerminalObligationLines = append([]string(nil), binding.TerminalObligationLines...)
	binding.NativeProofObligations = append([]string(nil), binding.NativeProofObligations...)
	return binding, true
}

type memoryActorChildBindingSpecV2 struct {
	parent         MemoryActorChildDescriptorV1
	source         ActorTaskMemoryIdentityIDV2
	parentWitness  int
	terminal       ActorTaskMemoryIdentityIDV2
	layoutField    string
	inventoryLine  string
	sourcePrefixes []string
}

func memoryActorChildBindV2(
	spec memoryActorChildBindingSpecV2,
	source, terminal ActorTaskMemoryIdentityLeafV2,
	catalogDigest [32]byte,
) (MemoryActorChildBindingV2, error) {
	raw := hex.EncodeToString(spec.parent.LayoutDigest[:])
	alias := "authored-source"
	if raw != source.Source.AuthoredSHA256 {
		// The sole descriptor alias is the normative V63 structured-scope
		// alias. It is not the hash of the authored structured-scope bytes.
		rule := actorTaskIdentityRulesV2[23]
		if spec.parent.Kind != MemoryActorChildStructuredV1 || raw != rule.authored ||
			source.Source.AuthoredSHA256 != rule.canonical || source.Source.V63SHA256 != rule.v63 ||
			source.Source.ParentSHA256 != rule.parent {
			return MemoryActorChildBindingV2{}, fmt.Errorf(
				"Actor child binding v2: unapproved descriptor alias",
			)
		}
		alias = "v63-legacy-alias"
	}
	stages := []struct{ preimage, layout string }{
		{terminal.AuthoredPreimage, raw},
		{terminal.V63Preimage, source.Source.V63SHA256},
		{terminal.ParentPreimage, source.Source.ParentSHA256},
		{terminal.SuccessorPreimage, hex.EncodeToString(source.SuccessorDigest[:])},
	}
	for _, stage := range stages {
		for _, line := range []string{
			fmt.Sprintf("group_rank=%d", spec.parent.GroupRank),
			spec.layoutField + "=" + stage.layout,
			spec.inventoryLine,
		} {
			if !memoryActorChildExactLineV2(stage.preimage, line) {
				return MemoryActorChildBindingV2{}, fmt.Errorf(
					"Actor child binding v2: source-to-terminal edge is not exact",
				)
			}
		}
	}
	entryPrefix := fmt.Sprintf("inventory|%d=", spec.parent.EntryKind)
	if !strings.HasPrefix(spec.inventoryLine, entryPrefix) ||
		!strings.Contains(spec.inventoryLine, fmt.Sprintf("|extent=%d|", spec.parent.Extent)) ||
		!strings.Contains(spec.inventoryLine, "|layout="+spec.layoutField+"|") {
		return MemoryActorChildBindingV2{}, fmt.Errorf("Actor child binding v2: inventory tuple differs")
	}
	sourceLines, err := memoryActorChildSelectLinesV2(source.SuccessorPreimage, spec.sourcePrefixes)
	if err != nil {
		return MemoryActorChildBindingV2{}, err
	}
	// Retain all actual terminal inventory/source-census and terminal-state
	// obligations from the checked successor leaf. No caller supplies them.
	var terminalLines []string
	for _, line := range strings.Split(terminal.SuccessorPreimage, "\n") {
		if strings.HasPrefix(line, "inventory|") || strings.HasPrefix(line, "terminal|") ||
			strings.HasPrefix(line, "actor_shadow_terminal|") || strings.HasPrefix(line, "forbidden|") {
			terminalLines = append(terminalLines, line)
		}
	}
	if len(terminalLines) == 0 {
		return MemoryActorChildBindingV2{}, fmt.Errorf(
			"Actor child binding v2: terminal obligations absent",
		)
	}
	return MemoryActorChildBindingV2{
		Schema: MemoryActorChildBindingSchemaV2, ParentDescriptor: spec.parent,
		Source: source, LayoutAliasRule: alias, TerminalIdentity: spec.terminal,
		TerminalSource:          terminal.Source,
		TerminalParentDigest:    sha256.Sum256([]byte(terminal.ParentPreimage)),
		TerminalSuccessorDigest: terminal.SuccessorDigest,
		InventoryLine:           spec.inventoryLine, LayoutField: spec.layoutField,
		SourceObligationLines: sourceLines, TerminalObligationLines: terminalLines,
		NativeProofObligations: append([]string(nil), memoryActorChildNativeObligationsV2[:]...),
		IdentityCatalogDigest:  catalogDigest, ProofScope: ActorTaskMemoryIdentityProofScopeV2,
	}, nil
}

func memoryActorChildExactLineV2(preimage, want string) bool {
	count := 0
	for _, line := range strings.Split(preimage, "\n") {
		if line == want {
			count++
		}
	}
	return count == 1
}

func memoryActorChildSelectLinesV2(preimage string, prefixes []string) ([]string, error) {
	var result []string
	for _, prefix := range prefixes {
		count := 0
		for _, line := range strings.Split(preimage, "\n") {
			if strings.HasPrefix(line, prefix) {
				result = append(result, line)
				count++
			}
		}
		if count != 1 {
			return nil, fmt.Errorf("Actor child binding v2: source obligation %q is not unique", prefix)
		}
	}
	return result, nil
}

// These are required future proofs, never facts asserted by this certificate.
// There is deliberately no flag or method that marks them proved.
var memoryActorChildNativeObligationsV2 = [...]string{
	"UNPROVED: authenticate exact constructor Code and Data origin and retained-main incoming CALL " +
		"edge",
	"UNPROVED: authenticate live Memory child kind, group rank, entry kind, extent, domain, " +
		"authority, mapping and owner generations",
	"UNPROVED: initialize the complete mapping under the exact source layout, including required " +
		"nonzero generations, reserved bytes and root links",
	"UNPROVED: authenticate source record and initializer completion before Memory " +
		"mark-initialized; no digest-only substitute",
	"UNPROVED: commit all six children atomically before exposure; reverse abort retains debit and " +
		"exactly-once unmap rules",
	"UNPROVED: authenticate final frozen inventory bytes, every source census, terminal state, " +
		"single unmap receipt and exact charge release",
	"UNPROVED: bind current-source provider, object, final mapping and P68 evidence before any " +
		"selection or activation",
}

var memoryActorChildParentSpecsV2 = [...]actorTaskIdentitySpecV2{
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			0,
			"tetra.actor.shadow-context-sidecar.v1",
			"docs/architecture/actor_task_composite_layout_v1.md",
			"4c54b3313870d2b80b15725f11d8807eb15e2a15278d8e1a2d961b4e8429cb7a",
			"89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8",
			"89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8",
			"89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8", 1415, 0,
		},
		nil,
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			0, "tetra.exec.contract.v1", "docs/architecture/execution_kernel_v1.md",
			"a21a6b9abcc00eb784b0ad8ac48a0f96810018549122538299f8433a5f156911",
			"377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
			"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
			"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa", 570, 7,
		},
		[]actorTaskIdentitySlotV2{{188, 15}, {505, 29}},
	},
}

var memoryActorChildBindingSpecsV2 = [...]memoryActorChildBindingSpecV2{
	{
		MemoryActorChildDescriptorV1{MemoryActorChildSidecarV1, 1, 2, 262144,
			memoryActorChildDigestV1("89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8")},
		0, 0, ActorTaskMemoryTerminalCoreV2, "actor_shadow_context_sidecar_sha256",
		"inventory|2=ACTOR_SHADOW_CONTEXT_MAPPING|mode=UNMAP_RECEIPT|extent=262144|receipt=" +
			"ActorTerminalUnmapReceiptV1|layout=actor_shadow_context_sidecar_sha256|content=" +
			"sha256_exact_frozen_mapping_before_single_unmap",
		[]string{"mapping|", "row|0|", "row|8|", "row|16|", "state|", "binding|", "mapping_lifetime|"},
	},
	{
		MemoryActorChildDescriptorV1{MemoryActorChildStructuredV1, 2, 1, 46153728,
			memoryActorChildDigestV1("bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462")},
		ActorTaskMemoryScopeV2,
		0,
		ActorTaskMemoryTerminalScopeV2,
		"structured_scope_sha256",
		"inventory|1=STRUCTURED_MAPPING|mode=UNMAP_RECEIPT|extent=46153728|receipt=" +
			"ActorTerminalUnmapReceiptV1|layout=structured_scope_sha256|content=" +
			"sha256_exact_frozen_mapping_before_unmap",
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
		MemoryActorChildDescriptorV1{MemoryActorChildRelationsV1, 3, 1, 67108864,
			memoryActorChildDigestV1("f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee")},
		ActorTaskMemoryRelationsV2,
		0,
		ActorTaskMemoryTerminalRelationsV2,
		"relations_supervision_sha256",
		"inventory|1=RELATION_METADATA_ARENA|mode=UNMAP_RECEIPT|extent=67108864|receipt=" +
			"ActorTerminalUnmapReceiptV1|layout=relations_supervision_sha256|content=" +
			"sha256_exact_frozen_mapping_before_unmap",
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
		MemoryActorChildDescriptorV1{MemoryActorChildSystemEventV1, 3, 2, 16777216,
			memoryActorChildDigestV1("f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee")},
		ActorTaskMemoryRelationsV2,
		0,
		ActorTaskMemoryTerminalRelationsV2,
		"relations_supervision_sha256",
		"inventory|2=SYSTEM_EVENT_MAPPING|mode=UNMAP_RECEIPT|extent=16777216|receipt=" +
			"ActorTerminalUnmapReceiptV1|layout=relations_supervision_sha256|content=" +
			"sha256_exact_frozen_mapping_before_unmap",
		[]string{
			"system_event|",
			"system_event_kind|",
			"system_credit_state|",
			"system_credit_transition|",
		},
	},
	{
		MemoryActorChildDescriptorV1{MemoryActorChildKernelScopeV1, 5, 1, 2113536,
			memoryActorChildDigestV1("377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af")},
		0, 1, ActorTaskMemoryTerminalKernelScopeV2, "execution_kernel_combined_sha256",
		"inventory|1=KERNEL_SCOPE_BINDING_MAPPING|mode=UNMAP_RECEIPT|extent=2113536|receipt=" +
			"ActorTerminalUnmapReceiptV1|layout=execution_kernel_combined_sha256|content=" +
			"sha256_exact_frozen_mapping_before_unmap",
		[]string{"provider|", "layout|", "physical_abi|", "reactor_contract|"},
	},
	{
		MemoryActorChildDescriptorV1{MemoryActorChildDeadlineV1, 5, 2, 548864,
			memoryActorChildDigestV1("377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af")},
		0, 1, ActorTaskMemoryTerminalKernelScopeV2, "execution_kernel_combined_sha256",
		"inventory|2=KERNEL_DEADLINE_MAPPING|mode=UNMAP_RECEIPT|extent=548864|receipt=" +
			"ActorTerminalUnmapReceiptV1|layout=execution_kernel_combined_sha256|content=" +
			"sha256_exact_frozen_mapping_before_unmap",
		[]string{"provider|", "layout|", "physical_abi|", "reactor_contract|"},
	},
}
