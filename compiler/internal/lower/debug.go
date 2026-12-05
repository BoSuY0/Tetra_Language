package lower

import (
	"cmp"
	"slices"
	"strings"

	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func debugPosition(at frontend.Position) debuginfo.Position {
	return debuginfo.Position{File: at.File, Line: at.Line, Column: at.Col}
}

// fn already uses the physical frame slots, including any hidden ABI fields
// inserted before source parameters or locals.
func functionDebugSource(
	fn semantics.CheckedFunc, types map[string]*semantics.TypeInfo,
) *debuginfo.Source {
	if fn.Decl.Synthetic || fn.Decl.Pos.File == "" || fn.Decl.Pos.Line < 1 {
		return nil
	}
	table := debugTypeTable{types: types, cache: make(map[debugTypeKey]*debuginfo.Type)}
	source := &debuginfo.Source{Name: fn.Decl.Name, At: debugPosition(fn.Decl.Pos),
		Return: table.describe(fn.ReturnType, false)}
	params := make(map[string]bool, len(fn.Decl.Params))
	add := func(name string, at frontend.Position, parameter bool) {
		local, ok := fn.Locals[name]
		if !ok || local.ActorField || local.Base < 0 || local.SlotCount <= 0 {
			return
		}
		typ := table.describe(local.TypeName, false)
		if typ != nil && typ.Bytes <= local.SlotCount*8 {
			source.Variables = append(source.Variables, debuginfo.Variable{
				Name: name, Type: typ, Slot: local.Base, Slots: local.SlotCount,
				At: debugPosition(at), Parameter: parameter,
			})
		}
	}
	for _, param := range fn.Decl.Params {
		params[param.Name] = true
		add(param.Name, param.At, true)
	}
	firstLocal := len(source.Variables)
	for name := range fn.Locals {
		if !params[name] && !strings.ContainsAny(name, ".$#") {
			add(name, frontend.Position{}, false)
		}
	}
	slices.SortFunc(source.Variables[firstLocal:], func(a, b debuginfo.Variable) int {
		if n := cmp.Compare(a.Slot, b.Slot); n != 0 {
			return n
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return source
}

type debugTypeKey struct {
	name string
	raw  bool
}

type debugTypeTable struct {
	types map[string]*semantics.TypeInfo
	cache map[debugTypeKey]*debuginfo.Type
}

func (t debugTypeTable) describe(name string, raw bool) *debuginfo.Type {
	info := t.types[name]
	if info == nil || info.Kind == semantics.TypeUnit {
		return nil
	}
	if info.ScalarBytes != 0 {
		raw = false
	}
	key := debugTypeKey{name, raw}
	if typ := t.cache[key]; typ != nil {
		return typ
	}
	typ := &debuginfo.Type{Name: name, Bytes: info.SlotCount * 8}
	t.cache[key] = typ
	if info.ScalarBytes != 0 {
		typ.Bytes = info.ScalarBytes
	}
	switch info.Kind {
	case semantics.TypeI8, semantics.TypeI16, semantics.TypeI32, semantics.TypeI64:
		typ.Encoding = debuginfo.Signed
	case semantics.TypeU8, semantics.TypeU16, semantics.TypeU32, semantics.TypeU64, semantics.TypeChar:
		typ.Encoding = debuginfo.Unsigned
	case semantics.TypeBool:
		typ.Encoding = debuginfo.Boolean
	case semantics.TypeF32, semantics.TypeF64:
		typ.Encoding = debuginfo.Float
	case semantics.TypePtr:
		typ.Encoding = debuginfo.Pointer
		typ.Element = t.describe(info.ElemType, true)
	default:
		typ.Encoding = debuginfo.Record
		if raw {
			layout, err := semantics.LayoutOf(name, t.types)
			if err != nil {
				break
			}
			typ.Bytes = layout.Size
			if info.Kind == semantics.TypeArray {
				typ.Encoding, typ.Count = debuginfo.Array, info.ArrayLen
				typ.Element = t.describe(info.ElemType, true)
				if typ.Element == nil {
					typ.Encoding = debuginfo.Record
				}
			}
			for _, field := range layout.Fields {
				typ.Fields = append(typ.Fields, debuginfo.Field{
					Name: field.Name, Type: t.describe(field.Type, true), Offset: field.ByteOffset,
				})
			}
			break
		}
		for _, field := range info.Fields {
			ft := t.describe(field.TypeName, false)
			if field.Name == "ptr" && info.ElemType != "" && (info.Kind == semantics.TypeSlice ||
				info.Kind == semantics.TypeStr || info.Kind == semantics.TypeArray) {
				ft = &debuginfo.Type{Name: "*" + info.ElemType, Bytes: 8, Encoding: debuginfo.Pointer,
					Element: t.describe(info.ElemType, true)}
			}
			typ.Fields = append(typ.Fields, debuginfo.Field{
				Name: field.Name, Type: ft, Offset: field.Offset * 8,
			})
		}
		if info.Kind == semantics.TypeOptional {
			typ.Fields = append(typ.Fields,
				debuginfo.Field{Name: "value", Type: t.describe(info.ElemType, false)},
				debuginfo.Field{Name: "tag", Type: t.describe("bool", false), Offset: (info.SlotCount - 1) * 8})
		}
	}
	return typ
}
