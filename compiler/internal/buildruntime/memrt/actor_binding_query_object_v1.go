package memrt

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildLinuxX64ActorBindingQueryObject constructs the private query payload.
// It grants no linker privilege. Selection stays disabled until a versioned
// P68 permit, both validator call sites and the complete same-image closure
// are authenticated. The existing private-root denial therefore still applies.
func BuildLinuxX64ActorBindingQueryObject() (*tobj.Object, error) {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	emitActorBindingQueryV1(actorBindingQueryEmitterV1{e: e, loadRoot: func() {
		at := emitLinuxX64MemoryRootAddress(e)
		relocs = append(relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32, At: uint32(at),
			Name: runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1,
		})
	}})
	contract := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	return &tobj.Object{
		Target: contract.Target, Module: contract.Module, Code: e.Buf, Relocs: relocs,
		RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
			HasCallABIDigest: true, CallABIDigest: contract.PhysicalDigest,
		}},
	}, nil
}

// ValidateActorBindingQueryObject checks every byte and object field against
// the deterministic constructor, including code, dependencies and relocations.
// This proves payload identity, not permission to resolve a private root.
func ValidateActorBindingQueryObject(object *tobj.Object) error {
	expected, err := BuildLinuxX64ActorBindingQueryObject()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(object, expected) {
		return fmt.Errorf("ACTORMEMQUERY3001 query is not the exact closed native companion")
	}
	return nil
}
