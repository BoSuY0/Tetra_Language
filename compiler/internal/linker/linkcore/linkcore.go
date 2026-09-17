package linkcore

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/codegenvariant"
	"tetra_language/compiler/internal/format/tobj"
)

type DataDisp32Reloc struct {
	At        int
	TargetOff int
}

type DataAbs32Reloc struct {
	At        int
	TargetOff int
}

type FuncAbs32Reloc struct {
	At        int
	TargetOff int
}

type DataFuncDisp32Reloc struct {
	At        int
	TargetOff int
}

type DataFuncAbs64Reloc struct {
	At        int
	TargetOff int
}

type DataDataAbs64Reloc struct {
	At        int
	TargetOff int
}

type IATDisp32Reloc struct {
	At   int
	Name string
}

// RDataDisp32Reloc is a PC-relative code reference into the merged
// read-only data; TargetOff is relative to the read-only data start.
type RDataDisp32Reloc struct {
	At        int
	TargetOff int
}

// BSSDisp32Reloc is a PC-relative code reference into the merged NOBITS
// region; TargetOff is relative to the NOBITS start.
type BSSDisp32Reloc struct {
	At        int
	TargetOff int
}

type ImportCallRel32Reloc struct {
	At   int
	Name string
}

type Result struct {
	Text []byte
	Data []byte
	// RData is the merged read-only data; the target places it at RDataAlign.
	RData      []byte
	RDataAlign int
	// BSSSize bytes of NOBITS memory are reserved at BSSAlign by the target.
	BSSSize  int
	BSSAlign int

	Symbols            map[string]int
	RDataRelocs        []RDataDisp32Reloc
	BSSRelocs          []BSSDisp32Reloc
	DataRelocs         []DataDisp32Reloc
	DataAbsRelocs      []DataAbs32Reloc
	FuncAbsRelocs      []FuncAbs32Reloc
	DataFuncDispRelocs []DataFuncDisp32Reloc
	DataFuncAbsRelocs  []DataFuncAbs64Reloc
	DataDataAbsRelocs  []DataDataAbs64Reloc
	IATRelocs          []IATDisp32Reloc
	ImportCalls        []ImportCallRel32Reloc
	EntryOffset        int
}

const objectDataAlignment = 16

func alignObjectData(value int) int {
	return (value + objectDataAlignment - 1) &^ (objectDataAlignment - 1)
}

func alignSection(value, align int) int {
	return (value + align - 1) &^ (align - 1)
}

func LinkX64Objects(
	objects []*tobj.Object,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
) (*Result, error) {
	if mainName == "" {
		return nil, fmt.Errorf("missing main entry name")
	}
	if len(objects) == 0 {
		return nil, fmt.Errorf("no objects to link")
	}
	if entryStubCallAt < 0 || entryStubCallAt+4 > len(entryStub) {
		return nil, fmt.Errorf("entry stub call patch out of range")
	}
	if entryOffset < 0 || entryOffset > len(entryStub) {
		return nil, fmt.Errorf("entry offset out of range")
	}

	objs := make([]*tobj.Object, 0, len(objects))
	var target string
	var codegenCacheVariant string
	var codegenCacheVariantModule string
	for _, obj := range objects {
		if obj == nil {
			return nil, fmt.Errorf("nil object")
		}
		if obj.Target == "" {
			return nil, fmt.Errorf("missing object target for module '%s'", obj.Module)
		}
		if target == "" {
			target = obj.Target
		} else if obj.Target != target {
			return nil, fmt.Errorf(
				"mixed object targets: '%s' vs '%s' (module '%s')",
				target,
				obj.Target,
				obj.Module,
			)
		}
		if err := tobj.ValidateCodegenCacheVariantAttestation(
			obj.CodegenCacheVariant,
		); err != nil {
			return nil, fmt.Errorf(
				"invalid codegen cache variant attestation for module %q: %w",
				obj.Module,
				err,
			)
		}
		if err := codegenvariant.ValidateIntelTargetBinding(
			obj.Target,
			obj.CodegenCacheVariant,
		); err != nil {
			return nil, fmt.Errorf(
				"invalid Intel codegen variant target binding for module %q: %w",
				obj.Module,
				err,
			)
		}
		if err := validateObjectEmittedISARequirement(obj); err != nil {
			return nil, fmt.Errorf(
				"invalid emitted ISA requirement for module %q: %w",
				obj.Module,
				err,
			)
		}
		if obj.CodegenCacheVariant != "" {
			if codegenCacheVariant == "" {
				codegenCacheVariant = obj.CodegenCacheVariant
				codegenCacheVariantModule = obj.Module
			} else if obj.CodegenCacheVariant != codegenCacheVariant {
				return nil, fmt.Errorf(
					("mixed codegen cache variants: module %q uses %q; " +
						"module %q uses %q"),
					codegenCacheVariantModule,
					codegenCacheVariant,
					obj.Module,
					obj.CodegenCacheVariant,
				)
			}
		}
		objs = append(objs, obj)
	}
	sort.Slice(objs, func(i, j int) bool {
		return objs[i].Module < objs[j].Module
	})

	textSize := len(entryStub)
	dataSize := 0
	for _, obj := range objs {
		textSize += len(obj.Code)
		if len(obj.Data) > 0 {
			dataSize = alignObjectData(dataSize) + len(obj.Data)
		}
	}

	text := make([]byte, 0, textSize)
	data := make([]byte, 0, dataSize)
	text = append(text, entryStub...)

	symbols := make(map[string]int)
	symbolSigs := make(map[string]tobj.Symbol)
	objTextBases := make(map[*tobj.Object]int)
	objDataBases := make(map[*tobj.Object]int)
	objRDataBases := make(map[*tobj.Object]int)
	objBSSBases := make(map[*tobj.Object]int)
	var rdata []byte
	rdataAlign := objectDataAlignment
	bssSize := 0
	bssAlign := objectDataAlignment
	textOffset := len(entryStub)
	dataOffset := 0
	for _, obj := range objs {
		textBase := textOffset
		dataBase := dataOffset
		if len(obj.Data) > 0 {
			dataBase = alignObjectData(dataOffset)
			data = append(data, make([]byte, dataBase-dataOffset)...)
		}
		objTextBases[obj] = textBase
		objDataBases[obj] = dataBase
		if len(obj.RData) > 0 {
			align, err := tobj.SectionAlignment(obj.RDataAlign)
			if err != nil {
				return nil, fmt.Errorf("module '%s' read-only data: %w", obj.Module, err)
			}
			base := alignSection(len(rdata), align)
			rdata = append(rdata, make([]byte, base-len(rdata))...)
			rdata = append(rdata, obj.RData...)
			objRDataBases[obj] = base
			if align > rdataAlign {
				rdataAlign = align
			}
		} else if obj.RDataAlign != 0 {
			return nil, fmt.Errorf("module '%s' declares alignment for empty read-only data", obj.Module)
		}
		if obj.BSSBytes > 0 {
			align, err := tobj.SectionAlignment(obj.BSSAlign)
			if err != nil {
				return nil, fmt.Errorf("module '%s' NOBITS: %w", obj.Module, err)
			}
			base := alignSection(bssSize, align)
			objBSSBases[obj] = base
			bssSize = base + int(obj.BSSBytes)
			if align > bssAlign {
				bssAlign = align
			}
		} else if obj.BSSAlign != 0 {
			return nil, fmt.Errorf("module '%s' declares alignment for empty NOBITS", obj.Module)
		}
		for _, sym := range obj.Symbols {
			if sym.Name == "" {
				return nil, fmt.Errorf("empty symbol name in module '%s'", obj.Module)
			}
			if uint64(sym.Offset) >= uint64(len(obj.Code)) {
				return nil, fmt.Errorf(
					"symbol offset out of range for '%s' in module '%s'",
					sym.Name,
					obj.Module,
				)
			}
			if _, exists := symbols[sym.Name]; exists {
				return nil, fmt.Errorf("duplicate symbol '%s'", sym.Name)
			}
			symbols[sym.Name] = textBase + int(sym.Offset)
			if sym.HasSignature {
				symbolSigs[sym.Name] = sym
			}
		}
		text = append(text, obj.Code...)
		data = append(data, obj.Data...)
		textOffset += len(obj.Code)
		dataOffset = dataBase + len(obj.Data)
	}

	mainOffset, ok := symbols[mainName]
	if !ok {
		return nil, fmt.Errorf("missing entry symbol '%s'", mainName)
	}
	if sig, ok := symbolSigs[mainName]; ok &&
		(sig.ParamSlots != 0 || sig.ReturnSlots != 1) {
		return nil, fmt.Errorf(
			"entry symbol '%s' has incompatible signature params=%d returns=%d",
			mainName,
			sig.ParamSlots,
			sig.ReturnSlots,
		)
	}
	if err := x64.PatchRel32(text, entryStubCallAt, mainOffset); err != nil {
		return nil, err
	}

	var rdataRelocs []RDataDisp32Reloc
	var bssRelocs []BSSDisp32Reloc
	var dataRelocs []DataDisp32Reloc
	var dataAbsRelocs []DataAbs32Reloc
	var funcAbsRelocs []FuncAbs32Reloc
	var dataFuncDispRelocs []DataFuncDisp32Reloc
	var dataFuncAbsRelocs []DataFuncAbs64Reloc
	var dataDataAbsRelocs []DataDataAbs64Reloc
	var iatRelocs []IATDisp32Reloc
	var importCalls []ImportCallRel32Reloc

	for _, obj := range objs {
		textBase := objTextBases[obj]
		dataBase := objDataBases[obj]
		for _, reloc := range obj.Relocs {
			switch reloc.Kind {
			case tobj.RelocCallRel32:
				if reloc.Name == "" {
					return nil, fmt.Errorf(
						"call relocation with empty symbol name in module '%s'",
						obj.Module,
					)
				}
				if reloc.Addend != 0 {
					return nil, fmt.Errorf(
						"call relocation addend must be zero in module '%s'",
						obj.Module,
					)
				}
				target, ok := symbols[reloc.Name]
				if !ok {
					return nil, fmt.Errorf("unresolved symbol '%s'", reloc.Name)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"relocation out of range for '%s'",
						reloc.Name,
					)
				}
				if err := x64.PatchRel32(text, at, target); err != nil {
					return nil, err
				}
			case tobj.RelocFuncAddrDisp32:
				if reloc.Name == "" {
					return nil, fmt.Errorf(
						"function address relocation with empty symbol name in module '%s'",
						obj.Module,
					)
				}
				if reloc.Addend != 0 {
					return nil, fmt.Errorf(
						"function address relocation addend must be zero in module '%s'",
						obj.Module,
					)
				}
				target, ok := symbols[reloc.Name]
				if !ok {
					return nil, fmt.Errorf("unresolved symbol '%s'", reloc.Name)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"function address relocation out of range for '%s'",
						reloc.Name,
					)
				}
				if err := x64.PatchRel32(text, at, target); err != nil {
					return nil, err
				}
			case tobj.RelocFuncAddrAbs32:
				if reloc.Name == "" {
					return nil, fmt.Errorf(
						"function address relocation with empty symbol name in module '%s'",
						obj.Module,
					)
				}
				if reloc.Addend != 0 {
					return nil, fmt.Errorf(
						"function address relocation addend must be zero in module '%s'",
						obj.Module,
					)
				}
				target, ok := symbols[reloc.Name]
				if !ok {
					return nil, fmt.Errorf("unresolved symbol '%s'", reloc.Name)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"function address relocation out of range for '%s'",
						reloc.Name,
					)
				}
				funcAbsRelocs = append(funcAbsRelocs, FuncAbs32Reloc{
					At:        at,
					TargetOff: target,
				})
			case tobj.RelocDataDisp32:
				if reloc.Name != "" {
					return nil, fmt.Errorf(
						"data relocation symbol name must be empty in module '%s'",
						obj.Module,
					)
				}
				if len(obj.Data) == 0 {
					return nil, fmt.Errorf(
						"data relocation in empty data section for '%s'",
						obj.Module,
					)
				}
				if reloc.Addend >= uint32(len(obj.Data)) {
					return nil, fmt.Errorf(
						"data relocation out of range in '%s'",
						obj.Module,
					)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"data relocation out of range for '%s'",
						obj.Module,
					)
				}
				dataRelocs = append(dataRelocs, DataDisp32Reloc{
					At:        at,
					TargetOff: dataBase + int(reloc.Addend),
				})
			case tobj.RelocDataAbs32:
				if reloc.Name != "" {
					return nil, fmt.Errorf(
						"data relocation symbol name must be empty in module '%s'",
						obj.Module,
					)
				}
				if len(obj.Data) == 0 {
					return nil, fmt.Errorf(
						"data relocation in empty data section for '%s'",
						obj.Module,
					)
				}
				if reloc.Addend >= uint32(len(obj.Data)) {
					return nil, fmt.Errorf(
						"data relocation out of range in '%s'",
						obj.Module,
					)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"data relocation out of range for '%s'",
						obj.Module,
					)
				}
				dataAbsRelocs = append(dataAbsRelocs, DataAbs32Reloc{
					At:        at,
					TargetOff: dataBase + int(reloc.Addend),
				})
			case tobj.RelocDataFuncDisp32:
				if reloc.Name != "" || int(reloc.At)+4 > len(obj.Data) ||
					int(reloc.Addend) >= len(obj.Code) {
					return nil, fmt.Errorf("data-to-function disp32 relocation out of range in '%s'", obj.Module)
				}
				dataFuncDispRelocs = append(dataFuncDispRelocs, DataFuncDisp32Reloc{
					At:        dataBase + int(reloc.At),
					TargetOff: textBase + int(reloc.Addend),
				})
			case tobj.RelocDataFuncAbs64:
				if reloc.Name != "" || int(reloc.At)+8 > len(obj.Data) ||
					int(reloc.Addend) >= len(obj.Code) {
					return nil, fmt.Errorf("data-to-function abs64 relocation out of range in '%s'", obj.Module)
				}
				dataFuncAbsRelocs = append(dataFuncAbsRelocs, DataFuncAbs64Reloc{
					At:        dataBase + int(reloc.At),
					TargetOff: textBase + int(reloc.Addend),
				})
			case tobj.RelocDataDataAbs64:
				if reloc.Name != "" || int(reloc.At)+8 > len(obj.Data) ||
					int(reloc.Addend) >= len(obj.Data) {
					return nil, fmt.Errorf("data-to-data abs64 relocation out of range in '%s'", obj.Module)
				}
				dataDataAbsRelocs = append(dataDataAbsRelocs, DataDataAbs64Reloc{
					At:        dataBase + int(reloc.At),
					TargetOff: dataBase + int(reloc.Addend),
				})
			case tobj.RelocRDataDisp32:
				if reloc.Name != "" || uint64(reloc.Addend) >= uint64(len(obj.RData)) {
					return nil, fmt.Errorf(
						"read-only data relocation out of range in '%s'",
						obj.Module,
					)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"read-only data relocation out of range for '%s'",
						obj.Module,
					)
				}
				rdataRelocs = append(rdataRelocs, RDataDisp32Reloc{
					At:        at,
					TargetOff: objRDataBases[obj] + int(reloc.Addend),
				})
			case tobj.RelocBSSDisp32:
				if reloc.Name != "" || uint64(reloc.Addend) >= uint64(obj.BSSBytes) {
					return nil, fmt.Errorf(
						"NOBITS relocation out of range in '%s'",
						obj.Module,
					)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"NOBITS relocation out of range for '%s'",
						obj.Module,
					)
				}
				bssRelocs = append(bssRelocs, BSSDisp32Reloc{
					At:        at,
					TargetOff: objBSSBases[obj] + int(reloc.Addend),
				})
			case tobj.RelocIATDisp32:
				if reloc.Name == "" {
					return nil, fmt.Errorf(
						"IAT relocation with empty symbol name in module '%s'",
						obj.Module,
					)
				}
				if reloc.Addend != 0 {
					return nil, fmt.Errorf(
						"IAT relocation addend must be zero in module '%s'",
						obj.Module,
					)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf(
						"IAT relocation out of range for '%s'",
						reloc.Name,
					)
				}
				iatRelocs = append(iatRelocs, IATDisp32Reloc{At: at, Name: reloc.Name})
			case tobj.RelocImportCallRel32:
				if reloc.Name == "" {
					return nil, fmt.Errorf(
						"dynamic import call with empty identity in module '%s'",
						obj.Module,
					)
				}
				if reloc.Addend != 0 {
					return nil, fmt.Errorf(
						"dynamic import call addend must be zero in module '%s'",
						obj.Module,
					)
				}
				at := textBase + int(reloc.At)
				if at < 0 || at+4 > len(text) {
					return nil, fmt.Errorf("dynamic import call out of range for '%s'", reloc.Name)
				}
				importCalls = append(importCalls, ImportCallRel32Reloc{At: at, Name: reloc.Name})
			default:
				return nil, fmt.Errorf("unsupported relocation kind %d", reloc.Kind)
			}
		}
	}

	return &Result{
		Text:               text,
		Data:               data,
		RData:              rdata,
		RDataAlign:         rdataAlign,
		BSSSize:            bssSize,
		BSSAlign:           bssAlign,
		Symbols:            symbols,
		RDataRelocs:        rdataRelocs,
		BSSRelocs:          bssRelocs,
		DataRelocs:         dataRelocs,
		DataAbsRelocs:      dataAbsRelocs,
		FuncAbsRelocs:      funcAbsRelocs,
		DataFuncDispRelocs: dataFuncDispRelocs,
		DataFuncAbsRelocs:  dataFuncAbsRelocs,
		DataDataAbsRelocs:  dataDataAbsRelocs,
		IATRelocs:          iatRelocs,
		ImportCalls:        importCalls,
		EntryOffset:        entryOffset,
	}, nil
}

func validateObjectEmittedISARequirement(obj *tobj.Object) error {
	if obj == nil {
		return fmt.Errorf("missing object")
	}
	if err := tobj.ValidateEmittedISARequirementAttestation(
		obj.EmittedISARequirement,
	); err != nil {
		return err
	}
	return x64.ValidatePersistedEmittedISARequirement(
		obj.EmittedISARequirement,
		obj.CodegenCacheVariant,
	)
}

func CollectImports(iatRelocs []IATDisp32Reloc, extra []string) []string {
	importSet := make(map[string]struct{}, len(iatRelocs)+len(extra))
	for _, name := range extra {
		importSet[name] = struct{}{}
	}
	for _, reloc := range iatRelocs {
		importSet[reloc.Name] = struct{}{}
	}
	imports := make([]string, 0, len(importSet))
	for name := range importSet {
		imports = append(imports, name)
	}
	sort.Strings(imports)
	return imports
}
