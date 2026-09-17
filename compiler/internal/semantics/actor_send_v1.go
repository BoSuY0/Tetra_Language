package semantics

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const actorSendSymbolPrefixV1 = "__tetra_checked_send_v1_"

func actorRefMessageV1(name string) (string, bool) {
	base, args, known := actorPreludeApplicationV1(name)
	if !known || base != "ActorRef" || len(args) != 1 {
		return "", false
	}
	return args[0], true
}

// This is a logical compiler intrinsic, never an alias to legacy actor send.
// The checked call retains operation 5 for the later full-width ABI lowering.
func prepareActorSendV1(
	call *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) (bool, error) {
	bound := strings.HasPrefix(call.Name, actorSendSymbolPrefixV1)
	if bound {
		if call.ActorOperationV1 != 5 {
			return true, fmt.Errorf(
				"%s: ACTV1010: compiler-owned send symbol is not source-callable",
				frontend.FormatPos(call.At))
		}
	}
	if !bound && call.Name != "send_typed" && call.Name != "core.send_typed" {
		return false, nil
	}
	if _, shadowed := locals[call.Name]; shadowed {
		return false, nil
	}
	if _, shadowed := globals[call.Name]; shadowed {
		return false, nil
	}
	if len(call.Args) != 2 {
		if bound {
			return true, fmt.Errorf("%s: send_typed expects 2 arguments",
				frontend.FormatPos(call.At))
		}
		return false, nil // The ordinary call checker reports arity.
	}
	target, err := inferExprTypeForDecl(
		call.Args[0], locals, globals, funcs, types, module, imports,
	)
	if err != nil {
		return false, nil // Keep the normal argument diagnostic.
	}
	message, full := actorRefMessageV1(target)
	if !full {
		return false, nil
	}
	if len(call.TypeArgs) > 1 {
		return true, fmt.Errorf(
			"%s: ACTV1001: send_typed expects at most one message type argument",
			frontend.FormatPos(call.At))
	}
	if len(call.TypeArgs) == 1 {
		explicit, err := resolveTypeName(&call.TypeArgs[0], module, imports)
		if err != nil {
			return true, err
		}
		if explicit != message {
			return true, fmt.Errorf("%s: ACTV1001: send_typed message '%s' does not match '%s'",
				frontend.FormatPos(call.At), explicit, target)
		}
	}
	if err := validateActorSendableTypeV1(message, types, map[string]bool{}); err != nil {
		return true, fmt.Errorf("%s: ACTV1011: %w", frontend.FormatPos(call.At), err)
	}
	result, err := ensureTypeInfo("SendResult<"+message+">", types)
	if err != nil {
		return true, err
	}
	hash := sha256.Sum256([]byte(message))
	name := fmt.Sprintf("%s%x", actorSendSymbolPrefixV1, hash)
	if bound && call.Name != name {
		return true, fmt.Errorf("ACTV1010: full-v1 send identity does not match its message type")
	}
	if prior, exists := funcs[name]; exists {
		if len(prior.ParamTypes) != 2 || prior.ParamTypes[0] != target ||
			prior.ParamTypes[1] != message || prior.ReturnType != result.Name {
			return true, fmt.Errorf("ACTV1010: conflicting full-v1 send signature")
		}
	} else {
		spec := funcSigSpec{
			Public: true, ParamNames: []string{"target", "message"},
			ParamTypes: []string{target, message}, ParamOwnership: []string{"", "consume"},
			ParamSlots: 2 + types[message].SlotCount, ReturnType: result.Name,
			ReturnSlots: result.SlotCount, ReturnRegionParam: regionNone,
			ReturnResourceParam: regionNone, Effects: []string{"actors"},
			ReleaseContractLocal: true,
		}
		leaves := resourceLeafPaths(message, types, "")
		if len(leaves) != 0 {
			spec.ReturnResourceSummary = ReturnResourceSummary{}
			for _, returned := range []struct {
				name    string
				payload int
			}{
				{"not_sent", 2}, {"delivery_indeterminate", 0},
			} {
				ordinal := result.CaseMap[returned.name].Ordinal
				prefix := resourceEnumPayloadPath("", ordinal, returned.payload)
				for _, leaf := range leaves {
					path := joinResourcePath(prefix, leaf)
					spec.ReturnResourceSummary[path] = []ResourceProvenance{
						{ParamIndex: 1, ParamPath: leaf},
					}
				}
			}
		}
		derived, supported, err := actorResultReleaseV1(result.Name, types)
		if err != nil {
			return true, err
		}
		if supported {
			spec.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
		}
		sig, err := buildBuiltinFuncSig(name, spec, types)
		if err != nil {
			return true, err
		}
		funcs[name] = sig
	}
	call.Name = name
	call.TypeArgs = nil
	call.ActorOperationV1 = 5
	return true, nil
}

// Type eligibility is separate from runtime bounds and the owned-island closure
// check. Do not import the old eight-slot enum limit or accept opaque handles.
func validateActorSendableTypeV1(
	name string, types map[string]*TypeInfo, active map[string]bool,
) error {
	info, err := ensureTypeInfo(name, types)
	if err != nil {
		return err
	}
	if active[name] {
		return fmt.Errorf("recursive reference graph '%s' is not SendableV1", name)
	}
	if info.RuntimeOwned || info.Kind == TypeActorOpaque {
		return fmt.Errorf("opaque runtime type '%s' is not SendableV1", name)
	}
	active[name] = true
	defer delete(active, name)
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeBool, TypeStr, TypeIsland:
		return nil
	case TypeSlice, TypeArray, TypeOptional:
		return validateActorSendableTypeV1(info.ElemType, types, active)
	case TypeStruct:
		for _, field := range info.Fields {
			if err := validateActorSendableTypeV1(field.TypeName, types, active); err != nil {
				return err
			}
		}
		return nil
	case TypeEnum:
		for _, row := range info.EnumCases {
			for _, child := range row.PayloadTypes {
				if err := validateActorSendableTypeV1(child, types, active); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return fmt.Errorf("type '%s' is not SendableV1", name)
	}
}
