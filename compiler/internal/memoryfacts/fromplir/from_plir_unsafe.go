package fromplir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/plir"
)

func provenanceClassForPLIRFact(fact plir.Fact, value plir.Value) ProvenanceClass {
	if value.Alloc != nil && value.Alloc.Builtin == "core.__alloc_bytes_internal" {
		return ProvenanceUnsafeVerifiedRoot
	}
	switch fact.Kind {
	case plir.FactProvenanceUnknown:
		return ProvenanceUnsafeUnknown
	case plir.FactBorrowedImm, plir.FactBorrowedMut:
		if value.Provenance.Kind == plir.ProvenanceExternal ||
			value.Provenance.Kind == plir.ProvenanceUnknown {
			return ProvenanceUnsafeUnknown
		}
		return ProvenanceSafeBorrowed
	case plir.FactOwned:
		return ProvenanceSafeOwned
	default:
		if value.Provenance.Kind == plir.ProvenanceExternal ||
			value.Provenance.Kind == plir.ProvenanceUnknown {
			return ProvenanceUnsafeUnknown
		}
		return ProvenanceSafeKnown
	}
}

func unsafeClassForPLIRFact(fact plir.Fact, value plir.Value) UnsafeClass {
	if value.Alloc != nil && value.Alloc.Builtin == "core.__alloc_bytes_internal" {
		return UnsafeVerifiedRoot
	}
	switch fact.Kind {
	case plir.FactProvenanceUnknown:
		return UnsafeUnknown
	default:
		if value.Provenance.Kind == plir.ProvenanceExternal ||
			value.Provenance.Kind == plir.ProvenanceUnknown {
			return UnsafeUnknown
		}
		return UnsafeSafe
	}
}

func borrowStateForPLIRFact(fact plir.Fact) BorrowState {
	switch fact.Kind {
	case plir.FactBorrowedImm:
		return BorrowImmutable
	case plir.FactBorrowedMut:
		return BorrowMutable
	case plir.FactMoved:
		return BorrowMoved
	default:
		return BorrowNone
	}
}

func aliasStateForPLIRFact(fact plir.Fact) AliasState {
	switch fact.Kind {
	case plir.FactNoAlias:
		return AliasMutableExclusive
	default:
		return AliasUnknown
	}
}

func escapeStateForPLIRFact(fact plir.Fact, value plir.Value) EscapeState {
	if fact.Kind == plir.FactNoEscape {
		return EscapeNoEscape
	}
	switch value.Escape {
	case plir.EscapeNoEscape:
		return EscapeNoEscape
	case plir.EscapeReturn:
		return EscapeReturn
	case plir.EscapeGlobal:
		return EscapeGlobal
	case plir.EscapeActor:
		return EscapeActor
	case plir.EscapeTask:
		return EscapeTask
	case plir.EscapeUnsafe:
		return EscapeUnsafe
	case plir.EscapeConservative:
		return EscapeConservative
	default:
		return EscapeUnknown
	}
}

func allocationSiteIDForPLIRValue(value plir.Value) string {
	if value.Alloc == nil {
		return ""
	}
	return nonEmpty(value.Alloc.Builtin, value.Provenance.Root, value.ID)
}

func ownerForPLIRValue(value plir.Value) string {
	return normalizeOwnerID(nonEmpty(value.Provenance.Root, value.Lifetime.Owner))
}

func islandIDForPLIRFact(fact plir.Fact, value plir.Value) string {
	if fact.IslandID != "" {
		return fact.IslandID
	}
	if value.Provenance.Kind != plir.ProvenanceIsland {
		return ""
	}
	root := value.Provenance.Root
	if root == "" {
		root = "unknown"
	}
	return "island:" + root
}

func epochForPLIRFact(fact plir.Fact, value plir.Value) int {
	if fact.Epoch != 0 {
		return fact.Epoch
	}
	if islandIDForPLIRFact(fact, value) != "" {
		return 1
	}
	return 0
}

func baseIDForPLIRFact(fact plir.Fact, value plir.Value) string {
	if fact.BaseID != "" {
		return fact.BaseID
	}
	if islandIDForPLIRFact(fact, value) != "" {
		return value.ID
	}
	return ""
}

func ownerFromOperationInput(op plir.Operation, index int) string {
	if index < 0 || index >= len(op.Inputs) {
		return ""
	}
	return normalizeOwnerID(op.Inputs[index])
}

func ownerFromTypedTaskOperationInput(op plir.Operation) string {
	for _, input := range op.Inputs {
		if !typedDomainOwnerInput(input, "task") {
			continue
		}
		return normalizeOwnerID(input)
	}
	return ""
}

func typedDomainOwnerInput(input string, domain string) bool {
	input = strings.TrimSpace(input)
	if input == "" {
		return false
	}
	if strings.HasPrefix(input, domain+":") ||
		strings.HasPrefix(input, "param:") ||
		strings.HasPrefix(input, "local:") {
		return true
	}
	return false
}

func normalizeOwnerID(owner string) string {
	owner = strings.TrimSpace(owner)
	for strings.HasPrefix(owner, "derived:") {
		owner = strings.TrimPrefix(owner, "derived:")
	}
	owner = strings.TrimPrefix(owner, "param:")
	owner = strings.TrimPrefix(owner, "local:")
	owner = strings.TrimPrefix(owner, "view:")
	owner = strings.TrimPrefix(owner, "alloc_intent:")
	if dot := strings.Index(owner, "."); dot > 0 {
		owner = owner[:dot]
	}
	return owner
}

func isCopyAllocationValue(value plir.Value) bool {
	return value.Kind == plir.ValueAllocIntent && value.Alloc != nil &&
		copyAllocationBuiltin(value.Alloc.Builtin)
}

func copyAllocationBuiltin(name string) bool {
	return name == "core.string_copy" ||
		(strings.HasPrefix(name, "core.slice_copy_") && !strings.HasPrefix(name, "core.slice_copy_into_"))
}

func isCopyIntoOperation(op plir.Operation) bool {
	return op.Kind == plir.OpCall && strings.Contains(op.Note, "copy_into")
}

// sourceFactKindsV1 lists the fact kinds a source path is looked up under, in
// lookup order.
var sourceFactKindsV1 = [...]plir.FactKind{
	plir.FactBorrowedImm,
	plir.FactBorrowedMut,
	plir.FactProvenanceKnown,
	plir.FactOwned,
	plir.FactNoEscape,
}

// valueIDPrefixesV1 lists the value-kind prefixes a path is looked up under,
// in lookup order.
var valueIDPrefixesV1 = [...]string{"view:", "alloc_intent:", "local:", "param:"}

const longestValueIDPrefixV1 = len("alloc_intent:")

// A path names a value under these candidate IDs, in this order: its owner,
// the owner under each value-kind prefix, and, for a path that is not its own
// owner, the path and the path under each prefix. Both lookups below walk the
// candidates in that order without building them: each prefix is written
// right in front of the name in one buffer.

// sourceFactIDForPath returns the first source fact recorded for a candidate
// ID of the path. A candidate without a kind prefix counts only when it is a
// value ID, when it holds a colon, or when no values are known.
func sourceFactIDForPath(
	path string,
	factIDs map[plirFactKey]FactID,
	values map[string]plir.Value,
) FactID {
	owner := normalizeOwnerID(path)
	if owner == "" {
		return ""
	}
	if id := sourceFactIDForNameV1(owner, factIDs, values); id != "" || path == owner {
		return id
	}
	return sourceFactIDForNameV1(path, factIDs, values)
}

func sourceFactIDForNameV1(
	name string,
	factIDs map[plirFactKey]FactID,
	values map[string]plir.Value,
) FactID {
	bare := len(values) == 0
	if !bare {
		if _, bare = values[name]; !bare {
			bare = strings.Contains(name, ":")
		}
	}
	if bare {
		for _, kind := range sourceFactKindsV1 {
			if id := factIDs[plirFactKey{kind: kind, valueID: name}]; id != "" {
				return id
			}
		}
	}
	var buffer [longestValueIDPrefixV1 + 83]byte
	key := append(buffer[:longestValueIDPrefixV1], name...)
	for _, prefix := range valueIDPrefixesV1 {
		start := longestValueIDPrefixV1 - len(prefix)
		copy(key[start:longestValueIDPrefixV1], prefix)
		for _, kind := range sourceFactKindsV1 {
			if id := factIDs[plirFactKey{kind: kind, valueID: string(key[start:])}]; id != "" {
				return id
			}
		}
	}
	return ""
}

// valueIDForPath returns the first candidate ID of the path that is a value
// ID, or "".
func valueIDForPath(path string, values map[string]plir.Value) string {
	owner := normalizeOwnerID(path)
	if owner == "" || len(values) == 0 {
		return ""
	}
	if id := valueIDForNameV1(owner, values); id != "" || path == owner {
		return id
	}
	return valueIDForNameV1(path, values)
}

func valueIDForNameV1(name string, values map[string]plir.Value) string {
	if _, ok := values[name]; ok {
		return name
	}
	var buffer [longestValueIDPrefixV1 + 83]byte
	key := append(buffer[:longestValueIDPrefixV1], name...)
	for _, prefix := range valueIDPrefixesV1 {
		start := longestValueIDPrefixV1 - len(prefix)
		copy(key[start:longestValueIDPrefixV1], prefix)
		if _, ok := values[string(key[start:])]; ok {
			return string(key[start:])
		}
	}
	return ""
}

func derivedFactID(parentID FactID, suffix string) FactID {
	return FactID(fmt.Sprintf("%s:%s", parentID, suffix))
}

func ffiDerivedFactID(parentID FactID, opID string, suffix string) FactID {
	return FactID(fmt.Sprintf("%s:%s:%s", parentID, safeFactIDPart(opID), suffix))
}

func aliasBoundaryDerivedFactID(parentID FactID, opID string, suffix string) FactID {
	return FactID(fmt.Sprintf("%s:%s:%s", parentID, safeFactIDPart(opID), suffix))
}

func claimForPLIRFact(fact plir.Fact) string {
	if fact.Kind == plir.FactProvenanceUnknown &&
		strings.Contains(strings.ToLower(fact.Reason), "raw slice") {
		return "external_unknown"
	}
	return fact.Kind.String()
}

func isSafeWrapperPromotionOperation(op plir.Operation) bool {
	if op.Kind != plir.OpUnsafe {
		return false
	}
	note := strings.ToLower(strings.TrimSpace(op.Note))
	return strings.Contains(note, "safe wrapper") &&
		(strings.Contains(
			note,
			"external",
		) || strings.Contains(
			note,
			"unsafe_unknown",
		) || strings.Contains(
			note,
			"raw",
		))
}

func unsafeOperationClaim(
	op plir.Operation,
) (string, ProvenanceClass, UnsafeClass, bool) {
	note := strings.ToLower(op.Note)
	switch {
	case unsafeStaticContractNote(note):
		return "unsafe_contract_static_untrusted", ProvenanceUnsafeUnknown, UnsafeUnknown, true
	case unsafeRuntimeCheckableContractNote(note):
		return "unsafe_contract_runtime_checkable", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "rejected_negative_offset"):
		return "rejected_negative_offset", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "rejected_upper_bound"):
		return "rejected_upper_bound", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "rejected_access_width_overflow"):
		return "rejected_access_width_overflow", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "rejected_negative_length"):
		return "rejected_negative_length", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "rejected_length_overflow"):
		return "rejected_length_overflow", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "allocation_base_metadata"):
		return "allocation_base_metadata", ProvenanceUnsafeVerifiedRoot, UnsafeVerifiedRoot, true
	case strings.Contains(
		note,
		"raw_slice_bounds",
	) && strings.Contains(
		note,
		"verified_allocation_root",
	):
		return "raw_slice_verified_allocation_root", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "raw memory gateway"):
		if op.UnsafeClass == plir.UnsafeChecked {
			return "raw_memory_access_checked", ProvenanceUnsafeChecked, UnsafeChecked, true
		}
		return "raw_memory_access_unknown", ProvenanceUnsafeUnknown, UnsafeUnknown, true
	case strings.Contains(note, "derived_allocation_offset"):
		return "derived_allocation_offset", ProvenanceUnsafeChecked, UnsafeChecked, true
	case strings.Contains(note, "checked_external_unknown"):
		return "checked_external_unknown", ProvenanceUnsafeUnknown, UnsafeUnknown, true
	case strings.Contains(note, "external-provenance view"):
		return "external_unknown", ProvenanceUnsafeUnknown, UnsafeUnknown, true
	default:
		return "", "", "", false
	}
}

func unsafeRuntimeCheckableContractNote(note string) bool {
	if !strings.Contains(note, "unsafe contract") ||
		!strings.Contains(note, "runtime_checkable") {
		return false
	}
	return strings.Contains(note, "nonnull") ||
		strings.Contains(note, "non_null") ||
		strings.Contains(note, "alignment") ||
		strings.Contains(note, "aligned") ||
		strings.Contains(note, "length") ||
		strings.Contains(note, "bounds")
}

func unsafeStaticContractNote(note string) bool {
	if !strings.Contains(note, "unsafe contract") {
		return false
	}
	return strings.Contains(note, "static_untrusted") ||
		strings.Contains(note, "noalias") ||
		strings.Contains(note, "no_alias") ||
		strings.Contains(note, "lifetime") ||
		strings.Contains(note, "region")
}

func finalizeUnsafeOperationFact(
	graph *Graph,
	id FactID,
	claim string,
	provenance ProvenanceClass,
	unsafeClass UnsafeClass,
) error {
	switch claim {
	case "unsafe_contract_runtime_checkable":
		return graph.MarkValidated(id, "unsafe_runtime_contract_validator")
	case "allocation_base_metadata":
		if provenance == ProvenanceUnsafeVerifiedRoot && unsafeClass == UnsafeVerifiedRoot {
			return graph.MarkValidated(id, "unsafe_verified_root_bounds_validator")
		}
	}
	if rawBoundsRuntimeCheckClaim(claim) && provenance == ProvenanceUnsafeChecked &&
		unsafeClass == UnsafeChecked {
		parent, ok := graph.Fact(id)
		if !ok {
			return fmt.Errorf(
				"memoryfacts: unsafe operation fact %q was not recorded",
				id,
			)
		}
		if err := addRawBoundsRuntimeCheckFact(graph, parent); err != nil {
			return err
		}
	}
	if provenance == ProvenanceUnsafeUnknown || unsafeClass == UnsafeUnknown {
		parent, ok := graph.Fact(id)
		if !ok {
			return fmt.Errorf(
				"memoryfacts: unsafe operation fact %q was not recorded",
				id,
			)
		}
		if claim == "unsafe_unknown_rejected_safe_facts" {
			return nil
		}
		return addUnsafeUnknownRejectedSafeFacts(graph, parent)
	}
	return nil
}

func rawBoundsRuntimeCheckClaim(claim string) bool {
	switch strings.ToLower(strings.TrimSpace(claim)) {
	case "raw_memory_access_checked",
		"rejected_access_width_overflow",
		"rejected_length_overflow":
		return true
	default:
		return false
	}
}

func addRawBoundsRuntimeCheckFact(graph *Graph, parent Fact) error {
	_, err := graph.DeriveFact(parent.ID, Fact{
		ID: derivedFactID(
			parent.ID,
			"raw_bounds_runtime_check_normal_build",
		),
		FunctionID:       parent.FunctionID,
		ValueID:          parent.ValueID,
		SiteID:           parent.SiteID,
		SourceSpan:       parent.SourceSpan,
		TypeName:         parent.TypeName,
		SourceStage:      parent.SourceStage,
		ProvenanceClass:  ProvenanceUnsafeChecked,
		UnsafeClass:      UnsafeChecked,
		EscapeState:      parent.EscapeState,
		Claim:            "raw_bounds_runtime_check_normal_build",
		ValidationState:  ValidationPass,
		ValidatorName:    "raw_bounds_width_validator",
		CostClass:        CostDynamicCheckRequired,
		NormalBuildCheck: true,
		Reason: ("Memory Ideal v6 keeps raw bounds width/overflow uncertainty as " +
			"a normal-build check or trap"),
	})
	return err
}

func addUnsafeUnknownRejectedSafeFacts(graph *Graph, parent Fact) error {
	_, err := graph.DeriveFact(parent.ID, Fact{
		ID:              derivedFactID(parent.ID, "unsafe_unknown_rejected_safe_facts"),
		FunctionID:      parent.FunctionID,
		ValueID:         parent.ValueID,
		SiteID:          parent.SiteID,
		SourceSpan:      parent.SourceSpan,
		TypeName:        parent.TypeName,
		SourceStage:     parent.SourceStage,
		ProvenanceClass: ProvenanceUnsafeUnknown,
		UnsafeClass:     UnsafeUnknown,
		EscapeState:     EscapeConservative,
		Claim:           "unsafe_unknown_rejected_safe_facts",
		ValidationState: ValidationFail,
		ValidatorName:   "unsafe_unknown_fact_validator",
		CostClass:       CostUnsupportedRejected,
		Reason: ("Memory Ideal v5 rejects unsafe_unknown promotion to safe_known, " +
			"provenance_known, or noalias facts"),
	})
	return err
}

func costClassForUnsafeOperationClaim(
	claim string,
	provenance ProvenanceClass,
	unsafeClass UnsafeClass,
) CostClass {
	if provenance == ProvenanceUnsafeUnknown || unsafeClass == UnsafeUnknown {
		return CostConservativeFallback
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(claim)), "rejected_") {
		return CostUnsupportedRejected
	}
	switch claim {
	case "derived_allocation_offset",
		"raw_memory_access_checked",
		"raw_slice_verified_allocation_root",
		"unsafe_contract_runtime_checkable":
		return CostDynamicCheckRequired
	default:
		return CostInstrumentationOnly
	}
}

func isUnsafeUnknown(f Fact) bool {
	return f.ProvenanceClass == ProvenanceUnsafeUnknown ||
		f.UnsafeClass == UnsafeUnknown
}

func nonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
