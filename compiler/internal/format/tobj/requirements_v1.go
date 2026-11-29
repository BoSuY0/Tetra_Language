package tobj

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/ir"
)

const ObjectRequirementProfileSchemaV1 = "tetra.tobj.object-requirement-profile.v1"

type ObjectContractKindV1 uint32

const (
	ObjectContractScalarSourceV1 ObjectContractKindV1 = iota + 1
	ObjectContractScalarPhysicalV1
	ObjectContractTaskResultHeaderV1
	ObjectContractMemorySourceV1
	ObjectContractMemoryPhysicalV1
	ObjectContractMemoryCallABIV1
	ObjectContractMemoryFullProviderV1
	ObjectContractMemoryDomainBindingV1
	ObjectContractMemoryDomainOwnerV1
	ObjectContractMemoryAllocatorAuthorityV1
	ObjectContractMemoryProcessRootV1
	ObjectContractMemoryTypedOwnerDirectoryV1
	ObjectContractActorTaskCompositeLayoutV1
	ObjectContractRequestOwnerLayoutV1
	ObjectContractIslandOwnerLayoutV1
	ObjectContractRuntimeOwnerLayoutV1
	ObjectContractSurfaceOwnerLayoutV1
	ObjectContractMemrtKernelExtensionProviderV1
	ObjectContractMemrtTypedOwnerBindPhysicalV1
	ObjectContractRegistrySchemaV1
	ObjectContractScalarTrapABIV1
	ObjectContractKernelCombinedV1
	ObjectContractSurfaceExecutionV1
	ObjectContractActorDistributionV1
	ObjectContractSupervisorFactoryV1
	ObjectContractActorStructuredScopeV1
	ObjectContractIslandLayoutV1
	ObjectContractIslandBackingProviderV1
	ObjectContractIslandBackingOpenPhysicalV1
	ObjectContractIslandBackingClosePhysicalV1
	ObjectContractActorEntryABIV1
	ObjectContractActorRuntimeIntegratedV1
	ObjectContractPrivacyCallABIV1
)

type ObjectRequirementV1 uint64

const (
	ObjectRequirementUsesMemoryV1 ObjectRequirementV1 = 1 << iota
	ObjectRequirementKernelMemrtV1
	ObjectRequirementTaskResultV1
	ObjectRequirementOwnerActorTaskV1
	ObjectRequirementOwnerRequestV1
	ObjectRequirementOwnerIslandV1
	ObjectRequirementOwnerRuntimeV1
	ObjectRequirementOwnerSurfaceRenderV1
	ObjectRequirementOwnerSurfaceTextV1
	ObjectRequirementRuntimeHandle1V1
	ObjectRequirementRuntimeHandle2V1
	ObjectRequirementRuntimeHandle3V1
	ObjectRequirementRuntimeHandle4V1
	ObjectRequirementRuntimeHandle5V1
	ObjectRequirementStructuredScopeV1
	ObjectRequirementIslandBackingV1
	ObjectRequirementActorEntryABIV1
	ObjectRequirementActorRuntimeIntegratedV1
	ObjectRequirementUsesPrivacyV1
)

const objectRequirementKnownMaskV1 ObjectRequirementV1 = (1 << 19) - 1

type ObjectRequirementRowIdentityV1 struct {
	Kind   ObjectContractKindV1 `json:"kind"`
	Digest [32]byte             `json:"digest"`
}

type ObjectRequirementProfileV1 struct {
	Schema       string                           `json:"schema"`
	Target       string                           `json:"target"`
	Requirements ObjectRequirementV1              `json:"requirements"`
	Rows         []ObjectRequirementRowIdentityV1 `json:"rows"`
}

func CloneObjectRequirementProfileV1(
	profile ObjectRequirementProfileV1,
) ObjectRequirementProfileV1 {
	profile.Rows = append(
		[]ObjectRequirementRowIdentityV1(nil),
		profile.Rows...,
	)
	return profile
}

func (profile ObjectRequirementProfileV1) HasRequirement(
	requirement ObjectRequirementV1,
) bool {
	return profile.Requirements&requirement == requirement
}

func (profile ObjectRequirementProfileV1) HasRow(kind ObjectContractKindV1) bool {
	index := sort.Search(len(profile.Rows), func(index int) bool {
		return profile.Rows[index].Kind >= kind
	})
	return index < len(profile.Rows) && profile.Rows[index].Kind == kind
}

func DeriveObjectRequirementsV1(
	target string,
	funcs []ir.IRFunc,
) (ObjectRequirementProfileV1, error) {
	if target == "" {
		return ObjectRequirementProfileV1{}, fmt.Errorf("object requirements v1: target is empty")
	}
	requirements := ObjectRequirementV1(0)
	// Functions and instructions are read in place. An instruction is a large
	// record, and this pass needs two small fields of it.
	for functionIndex := range funcs {
		function := &funcs[functionIndex]
		if function.RequiresMemDomain {
			requirements |= ObjectRequirementUsesMemoryV1
		}
		if function.RequiresPrivacyContext {
			requirements |= ObjectRequirementUsesPrivacyV1
		}
		for instructionIndex := range function.Instrs {
			instruction := &function.Instrs[instructionIndex]
			typedUses := ObjectRequirementV1(instruction.RequirementUses)
			if typedUses&^objectRequirementKnownMaskV1 != 0 {
				return ObjectRequirementProfileV1{}, fmt.Errorf(
					"object requirements v1: function %q has unknown typed IR requirement bits %#x",
					function.Name,
					uint64(typedUses&^objectRequirementKnownMaskV1),
				)
			}
			requirements |= typedUses
			if isMemoryIRKindV1(instruction.Kind) {
				requirements |= ObjectRequirementUsesMemoryV1
			}
			if isIslandIRKindV1(instruction.Kind) {
				requirements |= ObjectRequirementIslandBackingV1
			}
		}
	}
	requirements = closeObjectRequirementsV1(requirements)
	rows, err := projectObjectRequirementRowsV1(target, requirements)
	if err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	return ObjectRequirementProfileV1{
		Schema:       ObjectRequirementProfileSchemaV1,
		Target:       target,
		Requirements: requirements,
		Rows:         rows,
	}, nil
}

func MergeObjectRequirementProfilesV1(
	profiles ...ObjectRequirementProfileV1,
) (ObjectRequirementProfileV1, error) {
	if len(profiles) == 0 {
		return ObjectRequirementProfileV1{}, fmt.Errorf("object requirements v1: no profiles")
	}
	target := profiles[0].Target
	requirements := ObjectRequirementV1(0)
	for _, profile := range profiles {
		if err := ValidateObjectRequirementProfileV1(profile); err != nil {
			return ObjectRequirementProfileV1{}, err
		}
		if profile.Target != target {
			return ObjectRequirementProfileV1{}, fmt.Errorf(
				"object requirements v1: target mismatch %q and %q",
				target,
				profile.Target,
			)
		}
		requirements |= profile.Requirements
	}
	requirements = closeObjectRequirementsV1(requirements)
	rows, err := projectObjectRequirementRowsV1(target, requirements)
	if err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	return ObjectRequirementProfileV1{
		Schema:       ObjectRequirementProfileSchemaV1,
		Target:       target,
		Requirements: requirements,
		Rows:         rows,
	}, nil
}

func ValidateObjectRequirementProfileV1(profile ObjectRequirementProfileV1) error {
	if profile.Schema != ObjectRequirementProfileSchemaV1 {
		return fmt.Errorf(
			"object requirements v1: schema %q, want %q",
			profile.Schema,
			ObjectRequirementProfileSchemaV1,
		)
	}
	if profile.Target == "" {
		return fmt.Errorf("object requirements v1: target is empty")
	}
	if profile.Requirements&^objectRequirementKnownMaskV1 != 0 {
		return fmt.Errorf("object requirements v1: unknown bits")
	}
	closed := closeObjectRequirementsV1(profile.Requirements)
	if closed != profile.Requirements {
		return fmt.Errorf("object requirements v1: requirement bits are not transitively closed")
	}
	wantRows, err := projectObjectRequirementRowsV1(profile.Target, profile.Requirements)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(profile.Rows, wantRows) {
		return fmt.Errorf(
			"object requirements v1: digest-row identity set does not match requirement closure",
		)
	}
	return nil
}

func closeObjectRequirementsV1(bits ObjectRequirementV1) ObjectRequirementV1 {
	for {
		before := bits
		if bits&ObjectRequirementKernelMemrtV1 != 0 {
			bits |= ObjectRequirementUsesMemoryV1 | ObjectRequirementRuntimeHandle1V1 |
				ObjectRequirementOwnerRequestV1 | ObjectRequirementOwnerIslandV1 |
				ObjectRequirementOwnerRuntimeV1
		}
		if bits&ObjectRequirementOwnerActorTaskV1 != 0 {
			bits |= ObjectRequirementUsesMemoryV1 | ObjectRequirementActorRuntimeIntegratedV1
		}
		if bits&ObjectRequirementOwnerRequestV1 != 0 {
			bits |= ObjectRequirementUsesMemoryV1 | ObjectRequirementKernelMemrtV1
		}
		if bits&ObjectRequirementOwnerIslandV1 != 0 {
			bits |= ObjectRequirementUsesMemoryV1 | ObjectRequirementIslandBackingV1
		}
		if bits&ObjectRequirementOwnerRuntimeV1 != 0 {
			bits |= ObjectRequirementUsesMemoryV1
		}
		if bits&(ObjectRequirementOwnerSurfaceRenderV1|ObjectRequirementOwnerSurfaceTextV1) != 0 {
			bits |= ObjectRequirementOwnerSurfaceRenderV1 | ObjectRequirementOwnerSurfaceTextV1 |
				ObjectRequirementUsesMemoryV1 | ObjectRequirementRuntimeHandle2V1
		}
		if bits&ObjectRequirementRuntimeHandle1V1 != 0 {
			bits |= ObjectRequirementOwnerRuntimeV1 | ObjectRequirementKernelMemrtV1
		}
		if bits&ObjectRequirementRuntimeHandle2V1 != 0 {
			bits |= ObjectRequirementOwnerRuntimeV1 | ObjectRequirementKernelMemrtV1
		}
		if bits&(ObjectRequirementRuntimeHandle3V1|ObjectRequirementRuntimeHandle4V1|
			ObjectRequirementRuntimeHandle5V1) != 0 {
			bits |= ObjectRequirementOwnerRuntimeV1 | ObjectRequirementKernelMemrtV1 |
				ObjectRequirementActorRuntimeIntegratedV1
		}
		if bits&ObjectRequirementActorEntryABIV1 != 0 {
			bits |= ObjectRequirementActorRuntimeIntegratedV1
		}
		if bits&ObjectRequirementActorRuntimeIntegratedV1 != 0 {
			bits |= ObjectRequirementKernelMemrtV1 | ObjectRequirementTaskResultV1 |
				ObjectRequirementOwnerActorTaskV1 | ObjectRequirementRuntimeHandle3V1 |
				ObjectRequirementRuntimeHandle5V1 | ObjectRequirementActorEntryABIV1 |
				ObjectRequirementStructuredScopeV1
		}
		if bits&ObjectRequirementStructuredScopeV1 != 0 {
			bits |= ObjectRequirementActorRuntimeIntegratedV1
		}
		if bits&ObjectRequirementIslandBackingV1 != 0 {
			bits |= ObjectRequirementUsesMemoryV1 | ObjectRequirementOwnerIslandV1
		}
		bits &= objectRequirementKnownMaskV1
		if bits == before {
			return bits
		}
	}
}

func projectObjectRequirementRowsV1(
	target string,
	bits ObjectRequirementV1,
) ([]ObjectRequirementRowIdentityV1, error) {
	rows := map[ObjectContractKindV1]struct{}{
		ObjectContractScalarSourceV1:   {},
		ObjectContractScalarPhysicalV1: {},
		ObjectContractRegistrySchemaV1: {},
		ObjectContractScalarTrapABIV1:  {},
	}
	add := func(kinds ...ObjectContractKindV1) {
		for _, kind := range kinds {
			rows[kind] = struct{}{}
		}
	}
	if bits&ObjectRequirementUsesMemoryV1 != 0 {
		add(
			ObjectContractMemorySourceV1,
			ObjectContractMemoryPhysicalV1,
			ObjectContractMemoryCallABIV1,
			ObjectContractMemoryFullProviderV1,
			ObjectContractMemoryDomainBindingV1,
			ObjectContractMemoryDomainOwnerV1,
			ObjectContractMemoryAllocatorAuthorityV1,
			ObjectContractMemoryProcessRootV1,
			ObjectContractMemoryTypedOwnerDirectoryV1,
		)
	}
	if bits&ObjectRequirementUsesPrivacyV1 != 0 {
		add(ObjectContractPrivacyCallABIV1)
	}
	if bits&ObjectRequirementKernelMemrtV1 != 0 {
		add(
			ObjectContractMemrtKernelExtensionProviderV1,
			ObjectContractMemrtTypedOwnerBindPhysicalV1,
		)
	}
	if bits&ObjectRequirementTaskResultV1 != 0 {
		add(ObjectContractTaskResultHeaderV1)
	}
	if bits&ObjectRequirementOwnerActorTaskV1 != 0 {
		add(ObjectContractActorTaskCompositeLayoutV1)
	}
	if bits&ObjectRequirementOwnerRequestV1 != 0 {
		add(ObjectContractRequestOwnerLayoutV1)
	}
	if bits&ObjectRequirementOwnerIslandV1 != 0 {
		add(ObjectContractIslandOwnerLayoutV1)
	}
	if bits&ObjectRequirementOwnerRuntimeV1 != 0 {
		add(ObjectContractRuntimeOwnerLayoutV1)
	}
	if bits&(ObjectRequirementOwnerSurfaceRenderV1|ObjectRequirementOwnerSurfaceTextV1) != 0 {
		add(ObjectContractSurfaceOwnerLayoutV1)
	}
	if bits&ObjectRequirementRuntimeHandle1V1 != 0 {
		add(ObjectContractKernelCombinedV1)
	}
	if bits&ObjectRequirementRuntimeHandle2V1 != 0 {
		add(ObjectContractSurfaceExecutionV1)
	}
	if bits&ObjectRequirementRuntimeHandle3V1 != 0 {
		add(ObjectContractActorRuntimeIntegratedV1)
	}
	if bits&ObjectRequirementRuntimeHandle4V1 != 0 {
		add(ObjectContractActorDistributionV1)
	}
	if bits&ObjectRequirementRuntimeHandle5V1 != 0 {
		add(ObjectContractSupervisorFactoryV1)
	}
	if bits&ObjectRequirementStructuredScopeV1 != 0 {
		add(ObjectContractActorStructuredScopeV1)
	}
	if bits&ObjectRequirementIslandBackingV1 != 0 {
		add(
			ObjectContractIslandLayoutV1,
			ObjectContractIslandBackingProviderV1,
			ObjectContractIslandBackingOpenPhysicalV1,
			ObjectContractIslandBackingClosePhysicalV1,
		)
	}
	if bits&ObjectRequirementActorEntryABIV1 != 0 {
		add(ObjectContractActorEntryABIV1)
	}
	if bits&ObjectRequirementActorRuntimeIntegratedV1 != 0 {
		add(ObjectContractActorRuntimeIntegratedV1)
	}
	kinds := make([]int, 0, len(rows))
	for kind := range rows {
		kinds = append(kinds, int(kind))
	}
	sort.Ints(kinds)
	out := make([]ObjectRequirementRowIdentityV1, len(kinds))
	for i, kind := range kinds {
		contractKind := ObjectContractKindV1(kind)
		digest, err := objectContractDigestV1(target, contractKind)
		if err != nil {
			return nil, err
		}
		out[i] = ObjectRequirementRowIdentityV1{Kind: contractKind, Digest: digest}
	}
	return out, nil
}

// NewObjectRequirementProfileV1 builds the exact closed TOBJ v9 requirement
// table for one target. Callers supply typed requirement bits, never row names.
func NewObjectRequirementProfileV1(
	target string,
	requirements ObjectRequirementV1,
) (ObjectRequirementProfileV1, error) {
	if target == "" {
		return ObjectRequirementProfileV1{}, fmt.Errorf("object requirements v1: target is empty")
	}
	if requirements&^objectRequirementKnownMaskV1 != 0 {
		return ObjectRequirementProfileV1{}, fmt.Errorf("object requirements v1: unknown bits")
	}
	requirements = closeObjectRequirementsV1(requirements)
	rows, err := projectObjectRequirementRowsV1(target, requirements)
	if err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	profile := ObjectRequirementProfileV1{
		Schema:       ObjectRequirementProfileSchemaV1,
		Target:       target,
		Requirements: requirements,
		Rows:         rows,
	}
	if err := ValidateObjectRequirementProfileV1(profile); err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	return profile, nil
}

// ObjectContractTableBytesV1 returns the exact TOBJ v9 header16 plus sorted
// rows40 image. The same bytes are used by the object writer, cache/LTO
// identity, and the final linker capability union.
func ObjectContractTableBytesV1(profile ObjectRequirementProfileV1) ([]byte, error) {
	if err := ValidateObjectRequirementProfileV1(profile); err != nil {
		return nil, err
	}
	if len(profile.Rows) > 64 {
		return nil, fmt.Errorf("object requirements v1: row count exceeds 64")
	}
	raw := make([]byte, 16+40*len(profile.Rows))
	binary.LittleEndian.PutUint32(raw[0:4], uint32(len(profile.Rows)))
	binary.LittleEndian.PutUint32(raw[4:8], 0)
	binary.LittleEndian.PutUint64(raw[8:16], uint64(profile.Requirements))
	for index, row := range profile.Rows {
		offset := 16 + index*40
		binary.LittleEndian.PutUint32(raw[offset:offset+4], uint32(row.Kind))
		binary.LittleEndian.PutUint32(raw[offset+4:offset+8], 0)
		copy(raw[offset+8:offset+40], row.Digest[:])
	}
	return raw, nil
}

// ParseObjectContractTableBytesV1 parses the exact standalone header16 plus
// sorted rows40 image used by TOBJ v9, declarations, cache/LTO identity, and
// the linker capability union.
func ParseObjectContractTableBytesV1(
	target string,
	raw []byte,
) (ObjectRequirementProfileV1, error) {
	if target == "" {
		return ObjectRequirementProfileV1{}, fmt.Errorf("object requirements v1: target is empty")
	}
	if len(raw) < 16 || len(raw) > 16+64*40 {
		return ObjectRequirementProfileV1{}, fmt.Errorf(
			"object contract table byte extent %d is out of range",
			len(raw),
		)
	}
	rowCount := binary.LittleEndian.Uint32(raw[0:4])
	if rowCount > 64 || len(raw) != 16+int(rowCount)*40 {
		return ObjectRequirementProfileV1{}, fmt.Errorf(
			"object contract table byte extent does not match row count %d",
			rowCount,
		)
	}
	if binary.LittleEndian.Uint32(raw[4:8]) != 0 {
		return ObjectRequirementProfileV1{}, fmt.Errorf(
			"object contract table reserved field is nonzero",
		)
	}
	requirements := ObjectRequirementV1(binary.LittleEndian.Uint64(raw[8:16]))
	if requirements&^objectRequirementKnownMaskV1 != 0 {
		return ObjectRequirementProfileV1{}, fmt.Errorf(
			"object contract table has unknown requirement bits",
		)
	}
	rows := make([]ObjectRequirementRowIdentityV1, rowCount)
	var previous ObjectContractKindV1
	for index := range rows {
		offset := 16 + index*40
		kind := ObjectContractKindV1(binary.LittleEndian.Uint32(raw[offset : offset+4]))
		if kind < ObjectContractScalarSourceV1 || kind > ObjectContractPrivacyCallABIV1 {
			return ObjectRequirementProfileV1{}, fmt.Errorf(
				"object contract table has unknown contract kind %d",
				kind,
			)
		}
		if index != 0 && kind <= previous {
			return ObjectRequirementProfileV1{}, fmt.Errorf(
				"object contract table kinds are not strictly increasing",
			)
		}
		if binary.LittleEndian.Uint32(raw[offset+4:offset+8]) != 0 {
			return ObjectRequirementProfileV1{}, fmt.Errorf(
				"object contract row %d flags are nonzero",
				index,
			)
		}
		var digest [32]byte
		copy(digest[:], raw[offset+8:offset+40])
		want, err := objectContractDigestV1(target, kind)
		if err != nil {
			return ObjectRequirementProfileV1{}, err
		}
		if !bytes.Equal(digest[:], want[:]) {
			return ObjectRequirementProfileV1{}, fmt.Errorf(
				"object contract row kind %d digest mismatch",
				kind,
			)
		}
		rows[index] = ObjectRequirementRowIdentityV1{Kind: kind, Digest: digest}
		previous = kind
	}
	profile := ObjectRequirementProfileV1{
		Schema:       ObjectRequirementProfileSchemaV1,
		Target:       target,
		Requirements: requirements,
		Rows:         rows,
	}
	if err := ValidateObjectRequirementProfileV1(profile); err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	return profile, nil
}

func ObjectContractTableDigestV1(
	profile ObjectRequirementProfileV1,
) ([32]byte, error) {
	raw, err := ObjectContractTableBytesV1(profile)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

func isMemoryIRKindV1(kind ir.IRInstrKind) bool {
	switch kind {
	case ir.IRAllocBytes,
		ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16, ir.IRRegionMakeSliceI32,
		ir.IRReleaseAllocation:
		return true
	default:
		return false
	}
}

func isIslandIRKindV1(kind ir.IRInstrKind) bool {
	switch kind {
	case ir.IRIslandNew, ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16,
		ir.IRIslandMakeSliceI32, ir.IRIslandFree, ir.IRIslandReset:
		return true
	default:
		return false
	}
}
