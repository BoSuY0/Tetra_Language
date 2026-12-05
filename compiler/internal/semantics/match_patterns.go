package semantics

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func matchValueTypeAllowed(name string, types map[string]*TypeInfo) bool {
	if isInt32Like(name) || name == "str" || name == "bool" || sourceScalarTypeV1(name) {
		return true
	}
	if _, tuple := tupleElements(name); tuple {
		return true
	}
	info := types[name]
	return info != nil && (info.Kind == TypeOptional || info.Kind == TypeEnum)
}

type patternChecker struct {
	types   map[string]*TypeInfo
	module  string
	imports map[string]string
}

func richPatternBindings(
	pattern frontend.Expr, typ string, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (map[string]string, error) {
	p := patternChecker{types: types, module: module, imports: imports}
	bindings := make(map[string]string)
	return bindings, p.check(pattern, typ, bindings)
}

func (p patternChecker) check(expr frontend.Expr, typ string, bindings map[string]string) error {
	info := p.types[typ]
	fail := func() error {
		return fmt.Errorf("%s: pattern does not match type '%s'", frontend.FormatPos(expr.Pos()), typ)
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if e.Name == "_" {
			return nil
		}
		if _, exists := bindings[e.Name]; exists {
			return fmt.Errorf("%s: duplicate pattern binding '%s'", frontend.FormatPos(e.At), e.Name)
		}
		if info == nil || typeMayContainRegion(typ, p.types) || typeMayContainPtr(typ, p.types) ||
			info.DropMethod != "" || info.Affine || typ == "fnptr" || info.Kind == TypeIsland ||
			info.Kind == TypeCap || info.Kind == TypeActor {
			return fmt.Errorf("%s: nested binding requires a plain value of type '%s'",
				frontend.FormatPos(e.At), typ)
		}
		bindings[e.Name] = typ
		return nil
	case *frontend.NoneLitExpr:
		if info == nil || info.Kind != TypeOptional {
			return fail()
		}
		return nil
	case *frontend.SomePatternExpr:
		if info == nil || info.Kind != TypeOptional {
			return fail()
		}
		return p.check(&frontend.IdentExpr{At: e.At, Name: e.Name}, info.ElemType, bindings)
	case *frontend.EnumCasePatternExpr:
		name, variant, found, err := resolveEnumCasePattern(e, p.types, p.module, p.imports)
		if err != nil {
			return err
		}
		if !found || name != typ {
			return fail()
		}
		if err := validateEnumCasePatternPayload(e, name, variant, p.module); err != nil {
			return err
		}
		for index, binding := range e.Bindings {
			if err := p.check(
				&frontend.IdentExpr{At: e.At, Name: binding}, variant.PayloadTypes[index], bindings,
			); err != nil {
				return err
			}
		}
		return nil
	case *frontend.FieldAccessExpr:
		name, variant, found, err := resolveEnumCaseExpr(e, nil, nil, p.types, p.module, p.imports)
		if err != nil {
			return err
		}
		if !found || name != typ || len(variant.PayloadTypes) != 0 {
			return fail()
		}
		e.EnumType, e.EnumOrdinal = name, variant.Ordinal
		return nil
	case *frontend.CallExpr:
		if err := p.checkCompound(e, typ, bindings); err != nil {
			return err
		}
		return nil
	default:
		applyTypeExpectation(expr, typ)
		name, err := inferExprTypeForDecl(expr, nil, nil, nil, p.types, p.module, p.imports)
		if err != nil {
			return err
		}
		if !matchPatternCompatible(typ, name, p.types) {
			return fail()
		}
		return nil
	}
}

func (p patternChecker) checkCompound(
	e *frontend.CallExpr, typ string, bindings map[string]string,
) error {
	info := p.types[typ]
	switch e.Name {
	case frontend.OrPatternCall:
		var first map[string]string
		for _, alternative := range e.Args {
			names := make(map[string]string)
			if err := p.check(alternative, typ, names); err != nil {
				return err
			}
			if first == nil {
				first = names
			} else if !maps.Equal(first, names) {
				return fmt.Errorf("%s: OR alternatives must bind the same names and types",
					frontend.FormatPos(alternative.Pos()))
			}
		}
		for name, binding := range first {
			if _, exists := bindings[name]; exists {
				return fmt.Errorf("%s: duplicate pattern binding '%s'", frontend.FormatPos(e.At), name)
			}
			bindings[name] = binding
		}
		return nil
	case frontend.UntilPatternCall, frontend.ThroughPatternCall:
		if ScalarKind(typ, p.types).Integer() || typ == "char" {
			for _, bound := range e.Args {
				switch bound.(type) {
				case *frontend.NumberExpr, *frontend.UnaryExpr, *frontend.CharExpr:
					if err := p.check(bound, typ, bindings); err != nil {
						return err
					}
				default:
					return fmt.Errorf("%s: range bound must be an integer or character literal",
						frontend.FormatPos(bound.Pos()))
				}
			}
			return nil
		}
	case frontend.SomePatternCall:
		if info != nil && info.Kind == TypeOptional {
			return p.check(e.Args[0], info.ElemType, bindings)
		}
	case frontend.TuplePatternCall:
		if items, ok := tupleElements(typ); ok && len(items) == len(e.Args) {
			for index, item := range items {
				if err := p.check(e.Args[index], item, bindings); err != nil {
					return err
				}
			}
			return nil
		}
	default:
		if name, ok := strings.CutPrefix(e.Name, frontend.EnumPatternPrefix); ok && len(e.TypeArgs) == 1 {
			concrete, err := resolveTypeName(&e.TypeArgs[0], p.module, p.imports)
			if err != nil {
				return err
			}
			if info != nil && info.Kind == TypeEnum && concrete == typ {
				variant, found := info.CaseMap[name]
				if found && len(variant.PayloadTypes) == len(e.Args) {
					e.TypeArgs[0] = frontend.TypeRef{At: e.TypeArgs[0].At, Name: concrete}
					for index, arg := range e.Args {
						if err := p.check(arg, variant.PayloadTypes[index], bindings); err != nil {
							return err
						}
					}
					return nil
				}
			}
		}
	}
	return fmt.Errorf("%s: pattern does not match type '%s'", frontend.FormatPos(e.At), typ)
}

func collectRichPatternLocals(
	pattern frontend.Expr, scrutType string, locals map[string]LocalInfo, slotIndex *int,
	types map[string]*TypeInfo, module string, imports map[string]string,
	scopes *scopeInfo, globals map[string]GlobalInfo,
) error {
	names, err := richPatternBindings(pattern, scrutType, types, module, imports)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if _, exists := globals[name]; exists {
			return fmt.Errorf("%s: pattern binding '%s' conflicts with a global",
				frontend.FormatPos(pattern.Pos()), name)
		}
		typ := names[name]
		local := LocalInfo{TypeName: typ, SlotCount: types[typ].SlotCount, Base: *slotIndex}
		if err := collectScopedLocal(name, local, pattern.Pos(), locals, slotIndex, scopes); err != nil {
			return err
		}
	}
	return nil
}
