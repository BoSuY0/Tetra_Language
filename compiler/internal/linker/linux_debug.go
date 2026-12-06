package linker

import (
	"cmp"
	"fmt"
	"slices"

	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

func linkLinuxDebug(
	objects []*tobj.Object, res *linkcore.Result, main string,
) (*elf.DebugInfo, error) {
	return linuxLinkedDebug(objects, res, main, false)
}

func linuxLinkedDebug(
	objects []*tobj.Object, res *linkcore.Result, main string, alwaysSymbols bool,
) (*elf.DebugInfo, error) {
	var debug elf.DebugInfo
	sizes := make(map[int]int)
	for _, obj := range objects {
		for _, fn := range obj.DebugFunctions {
			at, ok := res.Symbols[fn.Name]
			if !ok || fn.Start < 0 || fn.Size <= 0 || fn.Start > len(obj.Code)-fn.Size ||
				at < 0 || at > len(res.Text)-fn.Size {
				return nil, fmt.Errorf("ELF debug function %q is outside linked text", fn.Name)
			}
			fn.Start = at
			debug.Functions = append(debug.Functions, fn)
			sizes[at] = fn.Size
		}
	}
	if len(debug.Functions) == 0 && !alwaysSymbols {
		return nil, nil
	}
	debug.Main = main
	slices.SortFunc(debug.Functions, func(a, b debuginfo.Function) int {
		return cmp.Compare(a.Start, b.Start)
	})
	for name, at := range res.Symbols {
		debug.Symbols = append(debug.Symbols, elf.DebugSymbol{Name: name, Start: at, Size: sizes[at]})
	}
	if _, ok := res.Symbols["_start"]; !ok {
		debug.Symbols = append(debug.Symbols, elf.DebugSymbol{Name: "_start", Start: res.EntryOffset})
	}
	if _, ok := res.Symbols["main"]; !ok {
		at := res.Symbols[main]
		debug.Symbols = append(debug.Symbols, elf.DebugSymbol{Name: "main", Start: at, Size: sizes[at]})
	}
	slices.SortFunc(debug.Symbols, func(a, b elf.DebugSymbol) int {
		if n := cmp.Compare(a.Start, b.Start); n != 0 {
			return n
		}
		return cmp.Compare(a.Name, b.Name)
	})
	next := len(res.Text)
	for i := len(debug.Symbols) - 1; i >= 0; {
		at := debug.Symbols[i].Start
		for ; i >= 0 && debug.Symbols[i].Start == at; i-- {
			if debug.Symbols[i].Size == 0 {
				debug.Symbols[i].Size = next - at
			}
		}
		next = at
	}
	return &debug, nil
}
