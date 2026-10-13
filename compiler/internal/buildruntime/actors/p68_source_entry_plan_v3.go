package actors

import (
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/semantics"
)

// SourceEntryPlanV3 is a source-identity and physical-ABI plan. Input names
// the specialized leaf, not an ordinary body wrapper. No executable Code or
// compiler-origin receipt is produced, and no production route selects it.
type SourceEntryPlanV3 struct {
	SourceName            string
	RequiresMemoryDomain  bool
	OrdinaryCallABIDigest string
	Input                 actorprogram.ProgramInputV1
}

// BuildSourceEntryPlanV3 uses the canonical named function contract and the
// active v3 ABI, including owned-allocation lanes. It never substitutes a
// process-root binding or changes the legacy actorDispatchEntryCallV3 route.
func BuildSourceEntryPlanV3(
	name string,
	definition actorprogram.EntryDefinitionV1,
	checked *semantics.CheckedProgram,
) (SourceEntryPlanV3, error) {
	var zero SourceEntryPlanV3
	if checked == nil || name == "" || definition.EntrySymbol.Name != name {
		return zero, fmt.Errorf("P68 source entry: checked named source is absent")
	}
	sig, ok := checked.FuncSigs[name]
	if !ok || sig.Generic || sig.Async || sig.ReturnFunctionType ||
		len(sig.ReturnFunctionCaptures) != 0 {
		return zero, fmt.Errorf("P68 source entry: concrete non-async source signature is required")
	}
	var source *semantics.CheckedFunc
	for i := range checked.Funcs {
		if checked.Funcs[i].Name != name {
			continue
		}
		if source != nil {
			return zero, fmt.Errorf("P68 source entry: duplicate checked source %q", name)
		}
		source = &checked.Funcs[i]
	}
	if source == nil || !source.ExplicitMemoryRuntimeV2 {
		return zero, fmt.Errorf("P68 source entry: explicit linux-x64 Memory V2 source is required")
	}
	if source.ParamSlots != sig.ParamSlots || source.ReturnSlots != sig.ReturnSlots ||
		source.ReturnType != sig.ReturnType || source.ThrowsType != sig.ThrowsType ||
		source.ReturnOwnership != sig.ReturnOwnership ||
		source.TouchesMutableGlobals != sig.TouchesMutableGlobals ||
		source.Async != sig.Async || !reflect.DeepEqual(source.Effects, sig.Effects) {
		return zero, fmt.Errorf("P68 source entry: checked source signature changed")
	}
	logicalText, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		return zero, err
	}
	if !strings.HasPrefix(logicalText, "sha256:") || len(logicalText) != len("sha256:")+64 {
		return zero, fmt.Errorf("P68 source entry: canonical source digest is invalid")
	}
	logicalBytes, err := hex.DecodeString(strings.TrimPrefix(logicalText, "sha256:"))
	if err != nil {
		return zero, err
	}
	var logical actorprogram.DigestV1
	copy(logical[:], logicalBytes)
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		name, sig, checked.Types, checked.ReleaseDescriptors, true,
	)
	if err != nil {
		return zero, fmt.Errorf("P68 source entry %q CallABI v3: %w", name, err)
	}
	input, err := actorprogram.BuildSourceEntryDeclarationV3(definition, logical)
	if err != nil {
		return zero, err
	}
	result := SourceEntryPlanV3{SourceName: name, Input: input}
	if abi != nil {
		result.RequiresMemoryDomain = abi.RequiresMemDomain
		result.OrdinaryCallABIDigest = abi.PhysicalDigest
	}
	return result, nil
}
