package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func validateIslandBorrowedAggregateBodyV10(
	fn *frontend.FuncDecl, sig FuncSig, locals map[string]LocalInfo,
	types map[string]*TypeInfo, state *regionState,
) error {
	if state == nil || !state.islandBorrowedAggregateV10 {
		return nil
	}
	_, proved := CheckedIslandBorrowedAggregateSourceV10(CheckedFunc{
		CanonicalAggregateReleaseV1: state.canonicalAggregateReleaseV1,
		ExplicitMemoryRuntimeV2:     state.explicitMemoryRuntimeV2, Decl: fn, Locals: locals,
		Async: sig.Async, ReturnSlots: sig.ReturnSlots, ParamSlots: sig.ParamSlots,
	}, sig, types)
	if !proved {
		return fmt.Errorf("%s: borrowed Island field allocation requires the checked "+
			"single-parameter allocation-return body and exact owner summary",
			frontend.FormatPos(fn.Pos))
	}
	return nil
}

// This source coordinate is not a release claim. The plan and physical input
// must repeat its checked signature, owner path and parameter-slot proof.
type IslandBorrowedAggregateSourceV10 struct {
	Length                                                  int32
	RootName, RootType, FieldPath, Operand, Builtin, Source string
	RootSlots, FieldOffset                                  int
}

func CheckedIslandBorrowedAggregateSourceV10(
	fn CheckedFunc, sig FuncSig, types map[string]*TypeInfo,
) (IslandBorrowedAggregateSourceV10, bool) {
	var out IslandBorrowedAggregateSourceV10
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Async || fn.Decl.Async || fn.Decl.Closure || fn.Decl.ExportName != "" ||
		!sig.ReleaseContractLocal || sig.Async || sig.HasBudget || sig.ThrowsType != "" ||
		len(fn.Decl.Params) != 1 || len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		sig.ParamOwnership[0] != "borrow" || sig.ReturnOwnership != "borrow" ||
		len(fn.Decl.Body) != 1 || fn.ReturnSlots != 2 {
		return out, false
	}
	root := fn.Decl.Params[0].Name
	local, known := fn.Locals[root]
	info := types[sig.ParamTypes[0]]
	if !known || local.TypeName != sig.ParamTypes[0] || local.Base != 0 ||
		info == nil || info.Kind != TypeStruct || local.SlotCount != info.SlotCount ||
		local.SlotCount != fn.ParamSlots || fn.ParamSlots <= 0 {
		return out, false
	}
	unsafe, ok := fn.Decl.Body[0].(*frontend.UnsafeStmt)
	if !ok || len(unsafe.Body) < 1 || len(unsafe.Body) > 2 {
		return out, false
	}
	exit, ok := unsafe.Body[len(unsafe.Body)-1].(*frontend.ReturnStmt)
	if !ok {
		return out, false
	}
	call, ok := exit.Value.(*frontend.CallExpr)
	if !ok || len(call.Args) != 2 {
		return out, false
	}
	literal, literalLength := call.Args[1].(*frontend.NumberExpr)
	length, knownLength := int32(0), false
	if literalLength {
		length, knownLength = literal.Int32Value()
	}
	if !knownLength || length <= 0 {
		return out, false
	}
	result := ""
	switch call.Name {
	case "core.island_make_u8":
		result = "[]u8"
	case "core.island_make_u16":
		result = "[]u16"
	case "core.island_make_i32":
		result = "[]i32"
	case "core.island_make_bool":
		result = "[]bool"
	default:
		return out, false
	}
	operand, known := resourcePathForExpr(call.Args[0])
	if !known || sig.ReturnType != result {
		return out, false
	}
	path := operand
	if len(unsafe.Body) == 2 {
		alias, ok := unsafe.Body[0].(*frontend.LetStmt)
		if !ok || alias.Mutable || alias.Name != operand || fn.Locals[alias.Name].TypeName != "island" {
			return out, false
		}
		path, known = resourcePathForExpr(alias.Value)
		if !known {
			return out, false
		}
	}
	if !strings.HasPrefix(path, root+".") {
		return out, false
	}
	relative := strings.TrimPrefix(path, root+".")
	owners := sig.ReturnOwnerSummary[""]
	regionParam, regionProved := sig.ReturnRegionSummary[""]
	if len(sig.ReturnOwnerSummary) != 1 || len(owners) != 1 || owners[0].ParamIndex != 0 ||
		owners[0].ParamPath != relative || len(sig.ReturnRegionSummary) != 1 ||
		!regionProved || regionParam != 0 {
		return out, false
	}
	typeName, offset := local.TypeName, 0
	for _, segment := range strings.Split(relative, ".") {
		info := types[typeName]
		if info == nil || info.Kind != TypeStruct || segment == "" {
			return out, false
		}
		field, found := info.FieldMap[segment]
		if !found || field.Offset < 0 || field.SlotCount <= 0 ||
			field.Offset+field.SlotCount > info.SlotCount {
			return out, false
		}
		offset += field.Offset
		typeName = field.TypeName
	}
	if typeName != "island" || offset < 0 || offset >= fn.ParamSlots {
		return out, false
	}
	return IslandBorrowedAggregateSourceV10{
		RootName: root, RootType: local.TypeName, FieldPath: relative, Operand: operand,
		Builtin: call.Name, Source: frontend.FormatPos(call.At),
		RootSlots: local.SlotCount, FieldOffset: offset, Length: length,
	}, true
}
