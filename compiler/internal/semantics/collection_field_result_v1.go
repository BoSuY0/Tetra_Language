package semantics

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasederive"
)

type CollectionFieldResultContractV1 struct {
	Field               FieldInfo
	ElementLayout       CollectionElementLayoutV1
	BackingDescriptorID string
	ElementDescriptorID string
	ResultRelease       releasederive.ResultV1
}

type collectionFieldScopeV1 struct {
	structs map[string]bool
	funcs   map[string]bool
}

func collectionFieldSourceScopeV1(world *module.World) collectionFieldScopeV1 {
	scope := collectionFieldScopeV1{map[string]bool{}, map[string]bool{}}
	for _, file := range world.Files {
		if file == nil || file.Module != world.EntryModule || world.InterfaceModules[file.Module] {
			continue
		}
		for _, decl := range file.Structs {
			if len(decl.TypeParams) == 0 {
				scope.structs[qualifyName(file.Module, decl.Name)] = true
			}
		}
		for _, fn := range file.Funcs {
			if len(fn.TypeParams) == 0 && !fn.Synthetic && !fn.Closure {
				scope.funcs[checkedFuncFullName(file.Module, fn)] = true
			}
		}
	}
	return scope
}

func collectionFieldReturnCandidateV1(
	entry string, contexts map[string]semanticInterproceduralFunction,
	funcs map[string]FuncSig, types map[string]*TypeInfo, scope collectionFieldScopeV1,
) string {
	mainName := qualifyName(entry, "main")
	main := contexts[mainName]
	if !collectionFieldLocalSourceV1(main, funcs[mainName], entry, 2) {
		return ""
	}
	result, ok := main.fn.Body[0].(*frontend.LetStmt)
	if !ok || result.Mutable {
		return ""
	}
	callee := collectionFieldDirectCalleeV1(entry, result.Value)
	context, sig := contexts[callee], funcs[callee]
	if !scope.funcs[callee] || !scope.structs[sig.ReturnType] ||
		!collectionFieldLocalSourceV1(context, sig, entry, 3) ||
		!collectionFieldNamedTypeV1(context.fn.ReturnType) ||
		!collectionFieldNamedTypeV1(result.Type) {
		return ""
	}
	contract, err := DeriveCollectionFieldResultContractV1(sig.ReturnType, types)
	if err != nil || contract.ElementLayout.OwnedLeaves[0].TypeName != "[]u8" {
		return ""
	}
	field := contract.Field
	backing, ok := context.fn.Body[0].(*frontend.LetStmt)
	if !ok {
		return ""
	}
	producer := collectionFieldDirectCalleeV1(entry, backing.Value)
	producerSig := funcs[producer]
	if !scope.funcs[producer] ||
		!collectionFieldLocalSourceV1(contexts[producer], producerSig, entry, -1) ||
		producerSig.ReturnType != field.TypeName {
		return ""
	}
	packed, ok := context.fn.Body[1].(*frontend.LetStmt)
	if !ok || packed.Mutable || !collectionFieldNamedTypeV1(packed.Type) {
		return ""
	}
	lit, ok := packed.Value.(*frontend.StructLitExpr)
	if !ok || len(lit.Fields) != 1 || !collectionFieldNamedTypeV1(lit.Type) ||
		lit.Fields[0].Name != field.Name || !collectionFieldIdentV1(lit.Fields[0].Value, backing.Name) {
		return ""
	}
	exit, ok := context.fn.Body[2].(*frontend.ReturnStmt)
	if !ok || !collectionFieldIdentV1(exit.Value, packed.Name) {
		return ""
	}
	read, ok := main.fn.Body[1].(*frontend.ReturnStmt)
	if !ok {
		return ""
	}
	value := read.Value
	if subtract, ok := value.(*frontend.BinaryExpr); ok && subtract.Op == frontend.TokenMinus {
		if _, literal := subtract.Right.(*frontend.NumberExpr); !literal {
			return ""
		}
		value = subtract.Left
	}
	length, ok := value.(*frontend.FieldAccessExpr)
	if !ok || length.Field != "len" {
		return ""
	}
	index, ok := length.Base.(*frontend.IndexExpr)
	if !ok {
		return ""
	}
	if _, literal := index.Index.(*frontend.NumberExpr); !literal {
		return ""
	}
	base, ok := index.Base.(*frontend.FieldAccessExpr)
	if !ok || base.Field != field.Name || !collectionFieldIdentV1(base.Base, result.Name) {
		return ""
	}
	return callee
}

func collectionFieldLocalSourceV1(
	ctx semanticInterproceduralFunction, sig FuncSig, module string, statements int,
) bool {
	fn := ctx.fn
	return fn != nil && !ctx.interfaceModule && ctx.module == module &&
		!fn.Async && !fn.HasThrows && !fn.Synthetic && !fn.Closure && fn.ExtensionOf == "" &&
		fn.ExportName == "" &&
		len(fn.Params) == 0 && len(fn.TypeParams) == 0 &&
		sig.ReleaseContractLocal && sig.ReturnOwnership != "borrow" &&
		(statements < 0 || len(fn.Body) == statements)
}

func collectionFieldDirectCalleeV1(module string, expr frontend.Expr) string {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call.Name == "" || strings.Contains(call.Name, ".") ||
		len(call.Args) != 0 || len(call.TypeArgs) != 0 {
		return ""
	}
	return qualifyName(module, call.Name)
}

func collectionFieldNamedTypeV1(ref frontend.TypeRef) bool {
	return ref.Kind == frontend.TypeRefNamed && ref.Name != "" && len(ref.TypeArgs) == 0
}

func collectionFieldIdentV1(expr frontend.Expr, name string) bool {
	id, ok := expr.(*frontend.IdentExpr)
	return ok && id.Name == name
}

func DeriveCollectionFieldResultContractV1(
	name string, types map[string]*TypeInfo,
) (CollectionFieldResultContractV1, error) {
	fail := func(reason string) (CollectionFieldResultContractV1, error) {
		return CollectionFieldResultContractV1{}, fmt.Errorf(
			"collection field result %s: %s", name, reason,
		)
	}
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.Repr != frontend.StructReprDefault ||
		len(info.Fields) != 1 || info.SlotCount != 2 {
		return fail("expected one direct owning field")
	}
	field := info.Fields[0]
	if field.Name == "" || field.Offset != 0 || field.SlotCount != 2 || field.FunctionTypeValue ||
		!reflect.DeepEqual(info.FieldMap[field.Name], field) {
		return fail("field and result slots disagree")
	}
	collection := types[field.TypeName]
	if collection == nil || collection.Kind != TypeSlice || collection.SlotCount != 2 ||
		!ownedAllocationSliceType(collection.ElemType) {
		return fail("expected an owned slice of flat owned slices")
	}
	layout, err := collectionElementLayoutV1(collection.ElemType, types)
	if err != nil || layout == nil || !reflect.DeepEqual(layout, collection.CollectionElement) ||
		layout.NestedV7 != nil || layout.OptionalV4 != nil || layout.EnumV7 != nil ||
		len(layout.OwnedLeaves) != 1 || layout.OwnedLeaves[0].Path != "" ||
		layout.OwnedLeaves[0].TypeName != collection.ElemType || layout.OwnedLeaves[0].IslandV12 {
		return fail("no canonical element destruction layout")
	}
	backing, err := OwnedAllocationDescriptorIDV1(field.TypeName)
	if err != nil {
		return CollectionFieldResultContractV1{}, err
	}
	element, err := OwnedAllocationDescriptorIDV1(collection.ElemType)
	if err != nil {
		return CollectionFieldResultContractV1{}, err
	}
	result, err := releasederive.DeriveReleaseDescriptorV1(releasederive.OwnershipTree{
		Kind:             releasederive.NodeStruct,
		ShapeKey:         semanticOwnedAggregateReleaseShapeV1(name),
		EarlyReleaseSafe: true,
		Children: []releasederive.OwnershipChild{{
			Path: field.Name, Tree: semanticOwnedAllocationReleaseTreeV1(field.TypeName),
		}},
	})
	if err != nil {
		return CollectionFieldResultContractV1{}, err
	}
	return CollectionFieldResultContractV1{field, *layout, backing, element, result}, nil
}
