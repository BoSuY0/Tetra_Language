package compiler

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func applyDriverLayout(
	obj *Object, module string, funcs []ir.IRFunc, world *World, checked *semantics.CheckedProgram,
) error {
	add := func(name string, attr frontend.DriverAttributes, size uint32, weak, readOnly bool) {
		section := attr.Section
		if section == "" && attr.Cold {
			section = ".text.unlikely"
		}
		obj.NativeLayout = append(obj.NativeLayout, tobj.NativePlacement{
			Name: name, Section: section, Align: attr.Align, Size: size,
			Weak: weak, Retain: attr.Used, ReadOnly: readOnly,
		})
	}
	for _, fn := range funcs {
		if fn.Driver.NeedsELFLayout() {
			add(fn.Name, fn.Driver, 0, false, false)
			if fn.ExportName != "" {
				add(fn.ExportName, fn.Driver, 0, fn.Driver.Weak, false)
			}
		}
	}
	data := checked.GlobalDataByModule[module]
	offsets := make([]uint32, len(data)+1)
	for i, blob := range data {
		offsets[i+1] = offsets[i] + uint32(len(blob))
	}
	if file := world.ByModule[module]; file != nil {
		for _, g := range file.Globals {
			if !g.Driver.NeedsELFLayout() {
				continue
			}
			global := checked.GlobalsByModule[module][g.Name]
			typeInfo := checked.Types[global.TypeName]
			if typeInfo == nil || global.DataIndex < 0 || global.DataIndex >= len(data) {
				return fmt.Errorf("%s: driver attributes require a stored global", g.Name)
			}
			end := global.DataIndex + max(typeInfo.SlotCount, 1)
			if end > len(data) {
				return fmt.Errorf("%s: global storage outside its data section", g.Name)
			}
			public := g.Driver.NoMangle || g.Driver.LinkName != "" || g.Driver.Weak
			name := module + "." + g.Name
			if public {
				name = g.Driver.SymbolName(g.Name)
			}
			off := offsets[global.DataIndex]
			obj.Symbols = append(obj.Symbols, tobj.Symbol{
				Name: name, Section: tobj.SymbolSectionDataV1, Offset: off, NativeExport: public,
			})
			readOnly := strings.HasPrefix(g.Driver.Section, ".rodata")
			if readOnly && g.Mutable {
				return fmt.Errorf("%s: a mutable global cannot use a read-only section", g.Name)
			}
			add(name, g.Driver, offsets[end]-off, g.Driver.Weak, readOnly)
		}
	}
	return nil
}
