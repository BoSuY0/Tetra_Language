package semantics

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const nominalOptionalScopeDiagnosticV4 = "nominal optional collection requires " +
	"the exact local guarded puts"

type NominalOptionalCollectionV4 struct {
	CollectionType, OptionalType, Member string
	Root, Present, Second                *frontend.LetStmt
	Producer, SecondProducer             *frontend.CallExpr
	Branch                               *frontend.IfStmt
	Retires                              bool
	Puts                                 [2]*frontend.AssignStmt
	Return                               *frontend.ReturnStmt
}

func NominalOptionalCollectionSourceV4(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	var shape NominalOptionalCollectionV4
	if fn == nil || fn.Async || fn.HasThrows || fn.Closure || len(fn.TypeParams) != 0 ||
		len(fn.Uses) != 2 ||
		!slices.Contains(fn.Uses, "alloc") || !slices.Contains(fn.Uses, "mem") {
		return shape, false
	}
	var branch *frontend.IfStmt
	var arms [2][]frontend.Stmt
	switch {
	case len(fn.Params) == 0 && len(fn.Body) == 6:
		arms = [2][]frontend.Stmt{fn.Body[1:3], fn.Body[3:5]}
	case len(fn.Params) == 1 && len(fn.Body) == 3:
		param := fn.Params[0]
		typeName, err := resolveTypeName(&param.Type, module, imports)
		var ok bool
		branch, ok = fn.Body[1].(*frontend.IfStmt)
		if err != nil || typeName != "bool" || param.Ownership != "" || !ok ||
			!nominalOptionalNameV4(branch.Cond, param.Name) ||
			len(branch.Then) != 2 || len(branch.Else) != 2 {
			return shape, false
		}
		arms = [2][]frontend.Stmt{branch.Then, branch.Else}
	default:
		return shape, false
	}
	root, rootOK := fn.Body[0].(*frontend.LetStmt)
	present, presentOK := arms[0][0].(*frontend.LetStmt)
	second, secondOK := arms[1][0].(*frontend.LetStmt)
	ret, retOK := fn.Body[len(fn.Body)-1].(*frontend.ReturnStmt)
	if !rootOK || !presentOK || !secondOK || !retOK || present.Mutable || second.Mutable {
		return shape, false
	}
	collection, err := resolveTypeName(&root.Type, module, imports)
	if err != nil || !frontend.HasGroupedCollectionElementV4(root.Type) {
		return shape, false
	}
	elem, slice := sliceElemName(collection)
	nominal, opt := optionalElemName(elem)
	member, supported := nominalOptionalCollectionMemberV4(nominal, types)
	if !slice || !opt || !supported || collection != groupedCollectionTypeNameV4("[]", elem) {
		return shape, false
	}
	for _, decl := range []*frontend.LetStmt{present, second} {
		name, err := resolveTypeName(&decl.Type, module, imports)
		if err != nil || name != elem {
			return shape, false
		}
	}
	makeCall, direct := root.Value.(*frontend.CallExpr)
	if !direct || !collectionNewBuiltinV1(makeCall.Name) ||
		len(makeCall.TypeArgs) != 1 || len(makeCall.Args) != 1 {
		return shape, false
	}
	makeElem, err := resolveTypeName(&makeCall.TypeArgs[0], module, imports)
	length, lengthOK := nominalOptionalNumberV4(makeCall.Args[0])
	if err != nil || makeElem != elem || !lengthOK || length < 1 || length > 2147483647/48 ||
		(branch != nil && length != 1) {
		return shape, false
	}
	call := nominalOptionalLiteralProducerV4(present.Value, nominal, member, module, imports)
	if call == nil {
		return shape, false
	}
	retires := branch == nil && length == 1
	var secondCall *frontend.CallExpr
	if _, none := second.Value.(*frontend.NoneLitExpr); !none {
		if !retires && (branch != nil || length != 2) {
			return shape, false
		}
		secondCall = nominalOptionalLiteralProducerV4(
			second.Value, nominal, member, module, imports,
		)
		if secondCall == nil {
			return shape, false
		}
	}
	var slots [2]int32
	for i, name := range [2]string{present.Name, second.Name} {
		put, assigned := arms[i][1].(*frontend.AssignStmt)
		if !assigned || !nominalOptionalNameV4(put.Value, name) {
			return shape, false
		}
		index, indexed := put.Target.(*frontend.IndexExpr)
		if !indexed || !nominalOptionalNameV4(index.Base, root.Name) {
			return shape, false
		}
		slot, ok := nominalOptionalNumberV4(index.Index)
		if !ok || slot < 0 || slot >= length {
			return shape, false
		}
		slots[i] = slot
		shape.Puts[i] = put
	}
	if secondCall != nil && !retires && slots != [2]int32{0, 1} {
		return shape, false
	}
	sub, subtract := ret.Value.(*frontend.BinaryExpr)
	if (slots[0] == slots[1]) != (branch != nil || retires) ||
		!subtract || sub.Op != frontend.TokenMinus {
		return shape, false
	}
	field, accessed := sub.Left.(*frontend.FieldAccessExpr)
	if !accessed || field.Field != "len" || !nominalOptionalNameV4(field.Base, root.Name) {
		return shape, false
	}
	if _, ok := nominalOptionalNumberV4(sub.Right); !ok {
		return shape, false
	}
	return NominalOptionalCollectionV4{
		CollectionType: collection, OptionalType: elem, Member: member,
		Root: root, Present: present, Second: second, Producer: call,
		SecondProducer: secondCall,
		Branch:         branch, Retires: retires, Puts: shape.Puts, Return: ret,
	}, true
}

func nominalOptionalLiteralProducerV4(
	value frontend.Expr, nominal, member, module string, imports map[string]string,
) *frontend.CallExpr {
	lit, literal := value.(*frontend.StructLitExpr)
	if !literal || len(lit.Type.TypeArgs) != 0 || len(lit.Fields) != 1 ||
		lit.Fields[0].Name != member {
		return nil
	}
	litType, err := resolveTypeName(&lit.Type, module, imports)
	call, direct := lit.Fields[0].Value.(*frontend.CallExpr)
	if err != nil || litType != nominal || !direct || len(call.Args) != 0 || len(call.TypeArgs) != 0 {
		return nil
	}
	return call
}

func (shape NominalOptionalCollectionV4) IsPresentBirth(stmt *frontend.LetStmt) bool {
	return stmt != nil && (stmt == shape.Present ||
		stmt == shape.Second && shape.SecondProducer != nil)
}

func nominalOptionalCollectionMemberV4(name string, types map[string]*TypeInfo) (string, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.Repr != frontend.StructReprDefault ||
		info.SlotCount != 2 || info.RuntimeOwned || info.CompilerOwned || info.Opaque ||
		strings.ContainsAny(name, "<>[]") || strings.Contains(name, "__") || len(info.Fields) != 1 {
		return "", false
	}
	field := info.Fields[0]
	return field.Name, field.TypeName == "[]u8" && field.SlotCount == 2 && field.Offset == 0
}

func nominalOptionalNumberV4(expr frontend.Expr) (int32, bool) {
	if number, ok := expr.(*frontend.NumberExpr); ok {
		return number.Int32Value()
	}
	return 0, false
}

func nominalOptionalNameV4(expr frontend.Expr, want string) bool {
	name, ok := expr.(*frontend.IdentExpr)
	return ok && name.Name == want
}

func seedNominalOptionalCollectionV4(
	shape NominalOptionalCollectionV4, types map[string]*TypeInfo,
) error {
	if _, err := ensureTypeInfo(shape.OptionalType, types); err != nil {
		return err
	}
	guarded, err := collectionOptionalElementLayoutV4(shape.OptionalType, types)
	if err != nil || len(guarded.Leaves) != 1 || guarded.Leaves[0].Path != "value/"+shape.Member {
		return fmt.Errorf("nominal optional collection %q lacks its checked single member",
			shape.CollectionType)
	}
	root := makeSliceTypeInfo(shape.CollectionType, shape.OptionalType)
	root.CollectionElement = collectionOptionalValueLayoutV4(guarded)
	types[shape.CollectionType] = root
	return nil
}

func IsNominalOptionalCollectionV4(info *TypeInfo) bool {
	return info != nil && info.CollectionElement != nil &&
		info.CollectionElement.OptionalV4 != nil && len(info.CollectionElement.OptionalV4.Leaves) == 1 &&
		strings.HasPrefix(info.CollectionElement.OptionalV4.Leaves[0].Path, "value/")
}

func validateNominalOptionalCollectionScopesV4(program *CheckedProgram) error {
	nominal := map[string]bool{}
	for name, info := range program.Types {
		if IsNominalOptionalCollectionV4(info) {
			if info.Kind != TypeSlice || name != groupedCollectionTypeNameV4("[]", info.ElemType) {
				return errors.New(nominalOptionalScopeDiagnosticV4)
			}
			nominal[name] = true
		}
	}
	if len(nominal) == 0 {
		return nil
	}
	err := errors.New(nominalOptionalScopeDiagnosticV4)
	for _, info := range program.Types {
		if info == nil {
			continue
		}
		if nominal[info.ElemType] {
			return err
		}
		for _, field := range info.Fields {
			if nominal[field.TypeName] {
				return err
			}
		}
		for _, variant := range info.EnumCases {
			for _, name := range variant.PayloadTypes {
				if nominal[name] {
					return err
				}
			}
		}
	}
	for _, sig := range program.FuncSigs {
		if nominal[sig.ReturnType] || nominal[sig.ThrowsType] {
			return err
		}
		for _, name := range sig.ParamTypes {
			if nominal[name] {
				return err
			}
		}
	}
	for _, globals := range program.GlobalsByModule {
		for _, global := range globals {
			if nominal[global.TypeName] {
				return err
			}
		}
	}
	for _, fn := range program.Funcs {
		for name, local := range fn.Locals {
			if !nominal[local.TypeName] {
				continue
			}
			shape, ok := NominalOptionalCollectionSourceV4(fn.Decl, program.Types, fn.Module, fn.Imports)
			if !ok || name != shape.Root.Name || local.TypeName != shape.CollectionType {
				return err
			}
		}
	}
	return nil
}
