package semantics

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// ValidateActorExecutableABIV1 keeps static-only full-v1 types out of legacy
// code generation, including module-cache planning and incremental IR reuse.
// Replace this boundary only with complete full-width lowering/ABI validation.
func ValidateActorExecutableABIV1(checked *CheckedProgram) error {
	if err := ValidateActorTypesExecutableABIV1(checked); err != nil {
		return err
	}
	return validateAggregateAllocationExecutableV1(checked)
}

// ValidateActorTypesExecutableABIV1 is also required by canonical memory
// lowering. Aggregate cleanup support does not provide an actor runtime ABI.
func ValidateActorTypesExecutableABIV1(checked *CheckedProgram) error {
	var names []string
	for name, info := range checked.Types {
		if info != nil && (info.Kind == TypeActorOpaque || info.ActorResultName != "") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return fmt.Errorf("ACTV1099: '%s' requires full-v1 actor lowering; legacy ABI is forbidden",
		names[0])
}

// The legacy backend must not ignore aggregate ownership lanes just because
// this program has no ActorRef. This shared payload prerequisite remains static
// until source construction, projections and every cleanup path lower together.
func validateAggregateAllocationExecutableV1(checked *CheckedProgram) error {
	for _, fn := range checked.Funcs {
		if len(fn.LocalReleaseDescriptors) != 0 {
			return fmt.Errorf(
				"ACTV1098: '%s' requires complete aggregate allocation cleanup lowering", fn.Name)
		}
	}
	names := make([]string, 0, len(checked.FuncSigs))
	for name := range checked.FuncSigs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sig := checked.FuncSigs[name]
		for index, ref := range sig.ParamReleaseDescriptors {
			if ref == nil || index >= len(sig.ParamTypes) {
				continue
			}
			if _, aggregate, err := aggregateAllocationReleaseV1(
				sig.ParamTypes[index], checked.Types,
			); err != nil {
				return err
			} else if aggregate {
				return fmt.Errorf(
					"ACTV1098: '%s' requires complete aggregate allocation cleanup lowering", name)
			}
		}
	}
	return nil
}

// These are compiler-owned source names. Task and TaskScope additionally need
// hidden scope lifetimes; they must not fall back to user-defined legacy types.
func actorPreludeArityV1(name string) (int, bool) {
	switch name {
	case "ActorRef":
		return 1, true
	case "ActorEntry", "TaskEntry":
		return 2, true
	case "Instant":
		return 0, true
	case "Task", "TaskScope":
		return -1, true
	}
	definition, known := actorResultDefinitionsV1[name]
	return definition.arity, known
}

func validateActorPreludeDeclarationsV1(world *module.World) error {
	check := func(name string, at frontend.Position) error {
		if _, reserved := actorPreludeArityV1(name); reserved {
			return fmt.Errorf("%s: ACTV1002: compiler-owned type '%s' cannot be redeclared",
				frontend.FormatPos(at), name)
		}
		return nil
	}
	for _, file := range world.Files {
		for _, decl := range file.Structs {
			if err := check(decl.Name, decl.At); err != nil {
				return err
			}
			for _, parameter := range decl.TypeParams {
				if err := check(parameter, decl.At); err != nil {
					return err
				}
			}
		}
		for _, decl := range file.Enums {
			if err := check(decl.Name, decl.At); err != nil {
				return err
			}
		}
		for _, decl := range file.Protocols {
			if err := check(decl.Name, decl.At); err != nil {
				return err
			}
		}
		for _, decl := range file.Funcs {
			if strings.HasPrefix(decl.Name, actorSendSymbolPrefixV1) {
				return fmt.Errorf(
					"%s: ACTV1002: compiler-owned send namespace cannot be redeclared",
					frontend.FormatPos(decl.Pos))
			}
			if _, reserved := actorClockBuiltinV1(decl.Name); reserved {
				return fmt.Errorf("%s: ACTV1002: compiler-owned function '%s' cannot be redeclared",
					frontend.FormatPos(decl.Pos), decl.Name)
			}
			for _, parameter := range decl.TypeParams {
				if err := check(parameter, decl.Pos); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func resolveActorPreludeTypeV1(
	ref *frontend.TypeRef, moduleName string, imports map[string]string,
) (string, bool, error) {
	if ref.Kind != frontend.TypeRefNamed {
		return "", false, nil
	}
	// Generic substitution can already have produced a fully resolved name.
	if _, _, ok := actorPreludeApplicationV1(ref.Name); ok && len(ref.TypeArgs) == 0 {
		return ref.Name, true, nil
	}
	arity, known := actorPreludeArityV1(ref.Name)
	if !known {
		return "", false, nil
	}
	if arity < 0 {
		return "", true, fmt.Errorf(
			"%s: ACTV1003: '%s' requires compiler-owned scope lifetime support",
			frontend.FormatPos(ref.At), ref.Name,
		)
	}
	if len(ref.TypeArgs) != arity {
		return "", true, fmt.Errorf("%s: ACTV1001: '%s' expects %d type arguments, got %d",
			frontend.FormatPos(ref.At), ref.Name, arity, len(ref.TypeArgs))
	}
	if arity == 0 {
		return ref.Name, true, nil
	}
	args := make([]string, arity)
	for i := range ref.TypeArgs {
		var err error
		args[i], err = resolveTypeName(&ref.TypeArgs[i], moduleName, imports)
		if err != nil {
			return "", true, err
		}
	}
	return ref.Name + "<" + strings.Join(args, ",") + ">", true, nil
}

func actorPreludeApplicationV1(name string) (string, []string, bool) {
	if arity, known := actorPreludeArityV1(name); known && arity == 0 {
		return name, nil, true
	}
	base, body, ok := strings.Cut(name, "<")
	arity, known := actorPreludeArityV1(base)
	if !ok || !known || arity <= 0 || !strings.HasSuffix(body, ">") {
		return "", nil, false
	}
	body = strings.TrimSuffix(body, ">")
	var args []string
	depth, start := 0, 0
	for i, ch := range body {
		switch ch {
		case '<':
			depth++
		case '>':
			depth--
			if depth < 0 {
				return "", nil, false
			}
		case ',':
			if depth == 0 {
				args = append(args, body[start:i])
				start = i + 1
			}
		}
	}
	args = append(args, body[start:])
	if depth != 0 || len(args) != arity {
		return "", nil, false
	}
	for _, arg := range args {
		if arg == "" {
			return "", nil, false
		}
	}
	return base, args, true
}

func buildActorOpaqueTypeV1(name string) (*TypeInfo, []string, bool) {
	base, args, ok := actorPreludeApplicationV1(name)
	if !ok {
		return nil, nil, false
	}
	if base != "ActorRef" && base != "ActorEntry" && base != "TaskEntry" && base != "Instant" {
		return nil, nil, false
	}
	slots := 1
	if base == "ActorRef" {
		slots = 2
	}
	return &TypeInfo{
		Name: name, Kind: TypeActorOpaque, Public: true, SlotCount: slots,
		RuntimeOwned: true, ActorOpaqueName: base, TypeArguments: args,
	}, args, true
}

func bindActorPreludeArgumentsV1(
	param frontend.TypeRef, actual string, typeParams []string, subst map[string]string,
) (bool, error) {
	arity, known := actorPreludeArityV1(param.Name)
	if !known {
		return false, nil
	}
	base, args, ok := actorPreludeApplicationV1(actual)
	if !ok || base != param.Name || len(param.TypeArgs) != arity || len(args) != arity {
		return true, fmt.Errorf("ACTV1001: prelude type '%s' does not match '%s'",
			param.Name, actual)
	}
	for i, arg := range param.TypeArgs {
		if err := bindGenericType(arg, args[i], typeParams, subst); err != nil {
			return true, err
		}
	}
	return true, nil
}
