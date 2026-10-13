package compiler

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// autoCollectionSourceProductV3 is a provisional, source-only selection.
// It cannot authorize code generation or a runtime provider. The canonical
// checker must resolve its exact calls before the normal release, IR, object,
// provider, and linker checks can accept the product.
type autoCollectionSourceProductV3 struct {
	functions map[*frontend.FuncDecl]bool
	calls     map[*frontend.CallExpr]*frontend.FuncDecl
	checked   bool
}

// captureAutoCollectionSourceProductV3 adds only collection_new<[]u8> to the
// ordinary closed source vocabulary. It does not admit struct collections,
// other type arguments, function values, external interfaces, or new effects.
func captureAutoCollectionSourceProductV3(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
) *autoCollectionSourceProductV3 {
	if world == nil || len(world.Files) == 0 ||
		len(world.InterfaceModules) != 0 || len(world.InterfaceHashes) != 0 {
		return nil
	}
	if world.EntryModule != "" &&
		(world.Files[0] == nil || world.Files[0].Module != world.EntryModule) {
		return nil
	}
	product := &autoCollectionSourceProductV3{
		functions: make(map[*frontend.FuncDecl]bool),
		calls:     make(map[*frontend.CallExpr]*frontend.FuncDecl),
	}
	for _, file := range world.Files {
		if file == nil || len(file.Structs) != 0 || len(file.Enums) != 0 ||
			(file.Module != "" && autoIslandReservedNameV2(file.Module)) {
			return nil
		}
		for _, fn := range file.Funcs {
			if fn == nil || autoIslandReservedNameV2(fn.Name) ||
				len(fn.Body) == 0 || fn.HasThrows ||
				!autoCollectionSourceTypeV3(fn.ReturnType, 0) {
				return nil
			}
			for _, param := range fn.Params {
				if autoIslandReservedNameV2(param.Name) ||
					!autoCollectionSourceTypeV3(param.Type, 0) {
					return nil
				}
			}
			product.functions[fn] = true
		}
	}
	if !autoMemoryRuntimeV2WorldEligibleWithCollectionV3(
		world, opt, requireMain, target, product,
	) || len(product.calls) == 0 {
		return nil
	}
	return product
}

// The initial collection product has only Int, Byte, Bool, []u8 and [][]u8
// signatures. The ordinary Auto product retains its existing vocabulary.
func autoCollectionSourceTypeV3(ref frontend.TypeRef, depth int) bool {
	if len(ref.TypeArgs) != 0 || ref.Len != 0 || len(ref.Params) != 0 ||
		len(ref.ParamOwnership) != 0 || ref.Return != nil ||
		ref.ReturnOwnership != "" || ref.Throws != nil || len(ref.Uses) != 0 {
		return false
	}
	switch ref.Kind {
	case frontend.TypeRefNamed:
		if ref.Elem != nil {
			return false
		}
		if depth != 0 {
			return ref.Name == "u8"
		}
		switch ref.Name {
		case "Int", "i32", "UInt8", "Byte", "u8", "Bool", "bool":
			return true
		}
	case frontend.TypeRefSlice:
		if depth >= 2 || ref.Name != "" || ref.Elem == nil {
			return false
		}
		return autoCollectionSourceTypeV3(*ref.Elem, depth+1)
	}
	return false
}

func autoCollectionElementTypeV3(ref frontend.TypeRef, checked bool) bool {
	if ref.Kind != frontend.TypeRefSlice || ref.Elem == nil ||
		ref.Len != 0 || len(ref.TypeArgs) != 0 || len(ref.Params) != 0 ||
		len(ref.ParamOwnership) != 0 || ref.Return != nil ||
		ref.ReturnOwnership != "" || ref.Throws != nil || len(ref.Uses) != 0 {
		return false
	}
	if (!checked && ref.Name != "") || (checked && ref.Name != "[]u8") {
		return false
	}
	elem := *ref.Elem
	return elem.Kind == frontend.TypeRefNamed && elem.Name == "u8" &&
		elem.Elem == nil && elem.Len == 0 && len(elem.TypeArgs) == 0 &&
		len(elem.Params) == 0 && len(elem.ParamOwnership) == 0 &&
		elem.Return == nil && elem.ReturnOwnership == "" &&
		elem.Throws == nil && len(elem.Uses) == 0
}

// A positive unsuffixed i32 literal is the only length form in this initial
// product. It has no call, capture, or other argument-evaluation effect.
func autoCollectionLiteralLengthV3(call *frontend.CallExpr) bool {
	if call == nil || len(call.Args) != 1 || len(call.ArgLabels) != 0 {
		return false
	}
	length, ok := call.Args[0].(*frontend.NumberExpr)
	if !ok {
		return false
	}
	value, exact := length.Int32Value()
	return exact && value > 0
}

func autoCollectionNewCallEligibleV3(
	call *frontend.CallExpr,
	names autoMemoryRuntimeV2CallNames,
) bool {
	if names.collectionProduct == nil || names.collectionFunction == nil ||
		call == nil || call.Name != "core.collection_new" ||
		len(call.TypeArgs) != 1 ||
		names.bound["core"] || names.bound[call.Name] ||
		names.imports["core"] != "" ||
		!autoCollectionElementTypeV3(call.TypeArgs[0], names.collectionProduct.checked) ||
		!autoCollectionLiteralLengthV3(call) {
		return false
	}
	if (!names.collectionProduct.checked && call.ResolvedType != "") ||
		(names.collectionProduct.checked && call.ResolvedType != "[][]u8") {
		return false
	}
	names.collectionProduct.calls[call] = names.collectionFunction
	return true
}

func validateAutoCollectionCheckedSourceProductV3(
	product *autoCollectionSourceProductV3,
	checked *CheckedProgram,
) error {
	if product == nil || product.checked || checked == nil || len(product.calls) == 0 ||
		len(product.functions) != len(checked.Funcs) {
		return fmt.Errorf("auto collection v3 has no complete checked source product")
	}
	functions := make(map[*frontend.FuncDecl]semantics.CheckedFunc)
	declarations := make(map[string]bool, len(checked.Funcs))
	for _, fn := range checked.Funcs {
		if fn.Decl == nil || !product.functions[fn.Decl] ||
			!fn.CanonicalAggregateReleaseV1 || fn.Async ||
			fn.TouchesMutableGlobals || functions[fn.Decl].Decl != nil ||
			fn.Name == "" || declarations[fn.Name] {
			return fmt.Errorf("auto collection v3 has a foreign or noncanonical checked function")
		}
		sig, exists := checked.FuncSigs[fn.Name]
		if !exists || !sig.ReleaseContractLocal || sig.Generic || sig.Async ||
			sig.ReleaseLifecycleUnsupported != "" {
			return fmt.Errorf("auto collection v3 has an unproved release lifecycle")
		}
		functions[fn.Decl] = fn
		declarations[fn.Name] = true
	}
	if !autoCollectionCheckedLayoutV3(checked.Types) {
		return fmt.Errorf("auto collection v3 has a foreign owned element layout")
	}
	// Walk the actual checked declarations again. A retained call pointer is
	// insufficient if checking removed it, replaced its body, or introduced
	// another typed call. This walk has no authority to admit new vocabulary.
	actual := &autoCollectionSourceProductV3{
		calls: make(map[*frontend.CallExpr]*frontend.FuncDecl), checked: true,
	}
	for _, fn := range checked.Funcs {
		names := autoMemoryRuntimeV2CallNames{
			declarations: declarations,
			bound:        make(map[string]bool), module: fn.Module, imports: fn.Imports,
			collectionProduct: actual, collectionFunction: fn.Decl,
		}
		for _, param := range fn.Decl.Params {
			names.bound[param.Name] = true
		}
		if !autoMemoryRuntimeV2StmtsEligible(fn.Decl.Body, names) ||
			!autoMemoryRuntimeV2StmtsEligible(fn.Decl.Body, names) {
			return fmt.Errorf("auto collection v3 checked body lost its closed source vocabulary")
		}
	}
	if len(actual.calls) != len(product.calls) {
		return fmt.Errorf("auto collection v3 checked body changed its constructor set")
	}
	for call, declaration := range product.calls {
		fn, exists := functions[declaration]
		if !exists || actual.calls[call] != declaration ||
			call == nil || call.Name != "core.collection_new" ||
			call.ResolvedType != "[][]u8" || len(call.TypeArgs) != 1 ||
			!autoCollectionElementTypeV3(call.TypeArgs[0], true) ||
			!autoCollectionLiteralLengthV3(call) ||
			!autoCollectionHasEffectsV3(fn.Effects) ||
			!autoCollectionHasEffectsV3(checked.FuncSigs[fn.Name].Effects) {
			return fmt.Errorf("auto collection v3 lost its resolved builtin, type, or effects")
		}
	}
	return nil
}

func autoCollectionHasEffectsV3(effects []string) bool {
	alloc, mem := false, false
	for _, effect := range effects {
		switch effect {
		case "alloc":
			alloc = true
		case "mem":
			mem = true
		default:
			return false
		}
	}
	return alloc && mem
}

func autoCollectionCheckedLayoutV3(types map[string]*semantics.TypeInfo) bool {
	element, collection := types["[]u8"], types["[][]u8"]
	if element == nil || element.Kind != semantics.TypeSlice ||
		element.ElemType != "u8" || element.SlotCount != 2 ||
		collection == nil || collection.Kind != semantics.TypeSlice ||
		collection.ElemType != "[]u8" || collection.SlotCount != 2 ||
		collection.CollectionElement == nil {
		return false
	}
	layout := collection.CollectionElement
	if layout.ValueBytes != 16 || layout.Alignment != 8 || layout.Stride != 32 ||
		len(layout.ValueSlotOffsets) != 2 || layout.ValueSlotOffsets[0] != 0 ||
		layout.ValueSlotOffsets[1] != 8 || len(layout.OwnedLeaves) != 1 {
		return false
	}
	leaf := layout.OwnedLeaves[0]
	return leaf.Path == "" && leaf.TypeName == "[]u8" && leaf.ValueOffset == 0 &&
		leaf.TokenOffset == 16 && leaf.LiveOffset == 24
}
