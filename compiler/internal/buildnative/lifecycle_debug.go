package buildnative

import (
	"bytes"
	"fmt"
	"os"
	"sort"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
)

// The authenticated writer does not admit debug sections. Use the ordinary
// writer for a separate, non-executable file with the same text addresses.
func writeLifecycleDebug(path string, image *elf.Image, objects []*tobj.Object, main string) error {
	debug := &elf.DebugInfo{Main: main}
	for _, obj := range objects {
		if len(obj.DebugFunctions) == 0 {
			continue
		}
		offset := linkedDebugObjectOffset(image.Code, obj)
		if offset < 0 {
			continue
		}
		for _, fn := range obj.DebugFunctions {
			if fn.Start < 0 || fn.Size <= 0 || fn.Start > len(obj.Code)-fn.Size {
				return fmt.Errorf("invalid debug extent for %q", fn.Name)
			}
			fn.Start += offset
			debug.Functions = append(debug.Functions, fn)
			debug.Symbols = append(debug.Symbols, elf.DebugSymbol{
				Name: fn.Name, Start: fn.Start, Size: fn.Size,
			})
		}
	}
	if len(debug.Functions) == 0 {
		return fmt.Errorf("no debug objects match authenticated text")
	}
	rdata, err := debug.ReserveFrames(nil)
	if err != nil {
		return err
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(rdata), 0, false)
	if err := debug.RelocateFrames(rdata, layout.RDataOffset-layout.CodeOffset); err != nil {
		return err
	}
	ordinary := elf.Image{
		Code: image.Code, RData: rdata, EntryOffset: image.EntryOffset, Debug: debug,
	}
	if err := elf.WriteELF64LinuxX64(path, &ordinary); err != nil {
		return err
	}
	return os.Chmod(path, 0o644)
}

// Find the uniquely placed text for an object. Check every byte except the
// immediate fields that the object declares as relocations.
func linkedDebugObjectOffset(text []byte, object *tobj.Object) int {
	type span struct{ start, end int }
	var patches []span
	for _, reloc := range object.Relocs {
		width := 4
		switch reloc.Kind {
		case tobj.RelocDataFuncDisp32, tobj.RelocDataFuncAbs64, tobj.RelocDataDataAbs64:
			continue
		case tobj.RelocFuncAddrAbs64, tobj.RelocCAddrAbs64, tobj.RelocRDataAbs64, tobj.RelocDataAbs64:
			width = 8
		}
		at := int(reloc.At)
		if at < 0 || at > len(object.Code)-width {
			return -1
		}
		patches = append(patches, span{at, at + width})
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].start < patches[j].start })
	var stable []span
	for at, next := 0, 0; at <= len(patches); at++ {
		end := len(object.Code)
		if at < len(patches) {
			end = patches[at].start
		}
		if next < end {
			stable = append(stable, span{next, end})
		}
		if at < len(patches) {
			next = max(next, patches[at].end)
		}
	}
	var anchor span
	for _, run := range stable {
		if run.end-run.start > anchor.end-anchor.start {
			anchor = run
		}
	}
	if anchor.start == anchor.end {
		return -1
	}
	match := -1
	for start := anchor.start; start < len(text); {
		n := bytes.Index(text[start:], object.Code[anchor.start:anchor.end])
		if n < 0 {
			break
		}
		base := start + n - anchor.start
		start += n + 1
		if base > len(text)-len(object.Code) {
			break
		}
		valid := true
		for _, run := range stable {
			if !bytes.Equal(text[base+run.start:base+run.end], object.Code[run.start:run.end]) {
				valid = false
				break
			}
		}
		if valid {
			if match >= 0 {
				return -1
			}
			match = base
		}
	}
	return match
}
