package linker

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/macho"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

func LinkMacOSX64(objects []*tobj.Object, mainName string) (*macho.MachOImage, error) {
	const expectedTarget = "macos-x64"
	for _, obj := range objects {
		if obj == nil {
			return nil, fmt.Errorf("nil object")
		}
		if obj.Target != expectedTarget {
			return nil, fmt.Errorf(
				"linker target mismatch: macos-x64 expects '%s' object, got '%s' (module '%s')",
				expectedTarget,
				obj.Target,
				obj.Module,
			)
		}
	}

	stub, callAt := buildDarwinEntryStubX64()
	res, err := linkcore.LinkX64Objects(objects, mainName, stub.Buf, callAt, 0)
	if err != nil {
		return nil, err
	}
	if err := linkcore.BindPlatformCImports(res); err != nil {
		return nil, err
	}
	if len(res.ImportCalls)+len(res.BSSRelocs)+len(res.DataAbsRelocs)+len(res.FuncAbsRelocs) != 0 {
		return nil, fmt.Errorf("unsupported Mach-O x64 executable relocation")
	}

	rdataRelocs := make([]macho.DataReloc, 0, len(res.RDataRelocs))
	for _, reloc := range res.RDataRelocs {
		rdataRelocs = append(rdataRelocs, macho.DataReloc{
			At:        reloc.At,
			TargetOff: uint32(reloc.TargetOff),
		})
	}
	dataRelocs := make([]macho.DataReloc, 0, len(res.DataRelocs))
	for _, reloc := range res.DataRelocs {
		dataRelocs = append(dataRelocs, macho.DataReloc{
			At:        reloc.At,
			TargetOff: uint32(reloc.TargetOff),
		})
	}

	image := &macho.MachOImage{
		Text:              res.Text,
		RData:             res.RData,
		Data:              res.Data,
		EntryTextOff:      uint32(res.EntryOffset),
		DataRelocs:        rdataRelocs,
		MutableDataRelocs: dataRelocs,
		TextSymbols:       res.Symbols,
		RDataAlign:        res.RDataAlign,
	}
	for _, reloc := range res.IATRelocs {
		image.ImportRelocs = append(image.ImportRelocs, macho.ImportReloc{
			At: reloc.At, Name: reloc.Name,
		})
	}
	for _, reloc := range res.DataFuncDispRelocs {
		image.RelativeCodePtrs = append(image.RelativeCodePtrs, macho.DataReloc{
			At: reloc.At, TargetOff: uint32(reloc.TargetOff),
		})
	}
	for _, reloc := range res.DataFuncAbsRelocs {
		image.AbsolutePtrs = append(image.AbsolutePtrs, macho.PointerReloc{
			At: reloc.At, TargetOff: uint32(reloc.TargetOff), TargetIsText: true,
		})
	}
	for _, reloc := range res.DataDataAbsRelocs {
		image.AbsolutePtrs = append(image.AbsolutePtrs, macho.PointerReloc{
			At: reloc.At, TargetOff: uint32(reloc.TargetOff),
		})
	}
	return image, nil
}

func buildDarwinEntryStubX64() (*x64.Emitter, int) {
	stub := &x64.Emitter{}
	stub.SubRspImm32(8) // dyld calls the LC_MAIN entry with the System V ABI.
	callAt := stub.CallRel32()
	stub.AddRspImm32(8)
	stub.Ret() // dyld runs process termination with the result of main.
	return stub, callAt
}
