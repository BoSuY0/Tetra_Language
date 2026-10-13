package actorprogram

import (
	"bytes"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

// BuildSourceEntryDeclarationV3 derives the specialized symbol's P61 input
// from the source function's logical identity. It creates metadata only. It
// cannot authenticate checked IR, emit a leaf body or grant a P68 permit.
func BuildSourceEntryDeclarationV3(
	definition EntryDefinitionV1,
	logical DigestV1,
) (ProgramInputV1, error) {
	if zeroDigestV1(logical) || !definition.EntrySymbol.HasContractDigest ||
		definition.EntrySymbol.ContractDigest != logical {
		return ProgramInputV1{}, fmt.Errorf("P68 source entry: source logical identity changed")
	}
	abi, err := leafCallABIDigestV3(definition.Kind)
	if err != nil {
		return ProgramInputV1{}, err
	}
	prefix := "__tetra_actor_program_leaf_v2_l"
	if definition.Kind == EntryKindTaskV1 {
		prefix = "__tetra_task_program_leaf_v2_l"
	}
	definition.EntrySymbol = tobj.Symbol{
		Name:         prefix + hex.EncodeToString(logical[:]),
		Section:      tobj.SymbolSectionCodeV1,
		HasSignature: true, ReturnSlots: 1,
		HasContractDigest: true, ContractDigest: logical,
		HasCallABIDigest: true, CallABIDigest: abi,
	}
	return BuildActorTaskProgramInputV1(definition)
}

// ValidateSourceEntryDeclarationsV3 joins canonical source declarations to
// every P61 row, the complete v3 dispatch plan and the target note. Passing
// this payload check still does not prove executable source-leaf origin.
func ValidateSourceEntryDeclarationsV3(
	inputs []ProgramInputV1,
	registry RegistryV1,
	plan DispatchPlanV3,
	binding DispatchBindingV3,
	note ActorProgramTargetNoteV3,
	join TargetNoteJoinV3,
) error {
	for _, input := range inputs {
		if err := ValidateActorTaskProgramInputV1(input); err != nil {
			return err
		}
		kind := EntryKindV1(uint16(input.RowBytes[6]) | uint16(input.RowBytes[7])<<8)
		abi, err := leafCallABIDigestV3(kind)
		if err != nil {
			return err
		}
		prefix := "__tetra_actor_program_leaf_v2_l"
		if kind == EntryKindTaskV1 {
			prefix = "__tetra_task_program_leaf_v2_l"
		}
		if input.EntrySymbol.CallABIDigest != abi ||
			input.EntrySymbol.Name != prefix+hex.EncodeToString(input.EntrySymbol.ContractDigest[:]) {
			return fmt.Errorf("P68 source entry: declaration is not a specialized v3 symbol")
		}
	}
	want, err := GenerateActorTaskProgramRegistryV1(inputs)
	if err != nil {
		return err
	}
	if !bytes.Equal(registry.Bytes(), want.Bytes()) {
		return fmt.Errorf("P68 source entry: P61 rows differ from source declarations")
	}
	return ValidateActorProgramTargetNoteV3(note.Bytes(), registry, plan, binding, join)
}
