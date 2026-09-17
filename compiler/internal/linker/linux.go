package linker

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

func LinkLinuxX64(objects []*tobj.Object, mainName string) (*elf.Image, error) {
	return linkLinuxSysV(objects, mainName, "linux-x64", 60, func(codeSize, dataSize int) int {
		layout := elf.LinuxX64Layout(codeSize, dataSize)
		return layout.DataOffset - layout.CodeOffset
	})
}

// linuxSectionSizes describes the linked sections the ELF layout must place.
func linuxSectionSizes(res *linkcore.Result) elf.SectionSizes {
	return elf.SectionSizes{
		CodeSize:   len(res.Text),
		RDataSize:  len(res.RData),
		RDataAlign: res.RDataAlign,
		DataSize:   len(res.Data),
		BSSSize:    res.BSSSize,
		BSSAlign:   res.BSSAlign,
	}
}

// linuxX64SectionStartRels resolves the code-relative displacement bases of
// the read-only data, the writable data and the NOBITS region, plus the
// absolute code and data addresses, for a static or dynamic linux-x64 image.
func linuxX64SectionStartRels(
	res *linkcore.Result,
	dynamicImports []elf.DynamicImport,
) (rdataStartRel, dataStartRel, bssStartRel int, codeVaddr, dataVaddr uint64, err error) {
	sizes := linuxSectionSizes(res)
	if len(dynamicImports) == 0 {
		layout := elf.LinuxX64SectionLayout(sizes)
		return layout.RDataOffset - layout.CodeOffset,
			layout.DataOffset - layout.CodeOffset,
			layout.BSSOffset - layout.CodeOffset,
			uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset),
			uint64(elf.LinuxX64BaseVaddr + layout.DataOffset),
			nil
	}
	layout, err := elf.LinuxX64DynamicSectionLayout(sizes, dynamicImports)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}
	return layout.RDataOffset - layout.CodeOffset,
		layout.DataOffset - layout.CodeOffset,
		layout.BSSOffset - layout.CodeOffset,
		uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset),
		uint64(elf.LinuxX64BaseVaddr + layout.DataOffset),
		nil
}

func patchSectionRelocs(text []byte, startRel int, relocs []struct{ At, TargetOff int }) error {
	for _, reloc := range relocs {
		if reloc.At < 0 || reloc.At+4 > len(text) || reloc.TargetOff < 0 {
			return fmt.Errorf("section relocation out of range")
		}
		if err := x64.PatchRel32(text, reloc.At, startRel+reloc.TargetOff); err != nil {
			return err
		}
	}
	return nil
}

func LinkLinuxX32(objects []*tobj.Object, mainName string) (*elf.Image, error) {
	const x32SyscallBit = 0x40000000
	return linkLinuxSysV(
		objects,
		mainName,
		"linux-x32",
		x32SyscallBit+60,
		func(codeSize, dataSize int) int {
			layout := elf.LinuxX32Layout(codeSize, dataSize)
			return layout.DataOffset - layout.CodeOffset
		},
	)
}

func LinkLinuxX86(objects []*tobj.Object, mainName string) (*elf.Image, error) {
	for _, obj := range objects {
		if obj == nil {
			return nil, fmt.Errorf("nil object")
		}
		if obj.Target != "linux-x86" {
			return nil, fmt.Errorf(
				"linker target mismatch: linux-x86 expects 'linux-x86' object, got '%s' (module '%s')",
				obj.Target,
				obj.Module,
			)
		}
	}

	stub, stubCallAt := emitEntryStubSysVLinuxX86()
	res, err := linkcore.LinkX64Objects(objects, mainName, stub, stubCallAt, 0)
	if err != nil {
		return nil, err
	}
	if len(res.RData) != 0 || res.BSSSize != 0 {
		return nil, fmt.Errorf("read-only data and NOBITS sections are not supported for linux-x86")
	}
	dataStartRel := func(codeSize, dataSize int) int {
		layout := elf.LinuxX86Layout(codeSize, dataSize)
		return layout.DataOffset - layout.CodeOffset
	}(len(res.Text), len(res.Data))
	for _, reloc := range res.DataRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("data relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Data) {
			return nil, fmt.Errorf("data relocation target out of range")
		}
		if err := x64.PatchRel32(res.Text, reloc.At, dataStartRel+reloc.TargetOff); err != nil {
			return nil, err
		}
	}
	layout := elf.LinuxX86Layout(len(res.Text), len(res.Data))
	for _, reloc := range res.FuncAbsRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("absolute function address relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Text) {
			return nil, fmt.Errorf("absolute function address relocation target out of range")
		}
		addr := uint64(elf.LinuxX86BaseVaddr + layout.CodeOffset + reloc.TargetOff)
		if addr > uint64(^uint32(0)) {
			return nil, fmt.Errorf(
				"absolute function address relocation target exceeds 32-bit address range",
			)
		}
		binary.LittleEndian.PutUint32(res.Text[reloc.At:reloc.At+4], uint32(addr))
	}
	for _, reloc := range res.DataAbsRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("absolute data relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Data) {
			return nil, fmt.Errorf("absolute data relocation target out of range")
		}
		addr := uint64(elf.LinuxX86BaseVaddr + layout.DataOffset + reloc.TargetOff)
		if addr > uint64(^uint32(0)) {
			return nil, fmt.Errorf("absolute data relocation target exceeds 32-bit address range")
		}
		binary.LittleEndian.PutUint32(res.Text[reloc.At:reloc.At+4], uint32(addr))
	}
	return &elf.Image{Code: res.Text, Data: res.Data, EntryOffset: uint64(res.EntryOffset)}, nil
}

func linkLinuxSysV(
	objects []*tobj.Object,
	mainName string,
	expectedTarget string,
	sysExit uint32,
	dataStartRelFor func(codeSize, dataSize int) int,
) (*elf.Image, error) {
	for _, obj := range objects {
		if obj == nil {
			return nil, fmt.Errorf("nil object")
		}
		if obj.Target != expectedTarget {
			return nil, fmt.Errorf(
				"linker target mismatch: %s expects '%s' object, got '%s' (module '%s')",
				expectedTarget,
				expectedTarget,
				obj.Target,
				obj.Module,
			)
		}
	}

	stub, stubCallAt := emitEntryStubSysVUnixX64(sysExit)
	res, err := linkcore.LinkX64Objects(objects, mainName, stub, stubCallAt, 0)
	if err != nil {
		return nil, err
	}

	if len(res.IATRelocs) != 0 {
		return nil, fmt.Errorf("IAT relocations are not supported for %s", expectedTarget)
	}
	dynamicImports, dynamicCalls, err := linuxDynamicImports(res.ImportCalls, expectedTarget)
	if err != nil {
		return nil, err
	}
	dataStartRel := dataStartRelFor(len(res.Text), len(res.Data))
	dataVaddr := elf.LinuxX64BaseVaddr + elf.LinuxX64Layout(len(res.Text), len(res.Data)).DataOffset
	codeVaddr := uint64(elf.LinuxX64BaseVaddr + elf.LinuxX64Layout(len(res.Text), len(res.Data)).CodeOffset)
	if expectedTarget == "linux-x64" {
		var rdataStartRel, bssStartRel int
		var dataVaddr64 uint64
		rdataStartRel, dataStartRel, bssStartRel, codeVaddr, dataVaddr64, err =
			linuxX64SectionStartRels(res, dynamicImports)
		if err != nil {
			return nil, err
		}
		dataVaddr = int(dataVaddr64)
		rdataRelocs := make([]struct{ At, TargetOff int }, 0, len(res.RDataRelocs))
		for _, reloc := range res.RDataRelocs {
			if reloc.TargetOff >= len(res.RData) {
				return nil, fmt.Errorf("read-only data relocation target out of range")
			}
			rdataRelocs = append(rdataRelocs, struct{ At, TargetOff int }{reloc.At, reloc.TargetOff})
		}
		if err := patchSectionRelocs(res.Text, rdataStartRel, rdataRelocs); err != nil {
			return nil, fmt.Errorf("read-only data relocation: %w", err)
		}
		bssRelocs := make([]struct{ At, TargetOff int }, 0, len(res.BSSRelocs))
		for _, reloc := range res.BSSRelocs {
			if reloc.TargetOff >= res.BSSSize {
				return nil, fmt.Errorf("NOBITS relocation target out of range")
			}
			bssRelocs = append(bssRelocs, struct{ At, TargetOff int }{reloc.At, reloc.TargetOff})
		}
		if err := patchSectionRelocs(res.Text, bssStartRel, bssRelocs); err != nil {
			return nil, fmt.Errorf("NOBITS relocation: %w", err)
		}
	} else if len(res.RData) != 0 || res.BSSSize != 0 {
		return nil, fmt.Errorf(
			"read-only data and NOBITS sections are not supported for %s",
			expectedTarget,
		)
	}

	for _, reloc := range res.FuncAbsRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) || reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Text) {
			return nil, fmt.Errorf("absolute function address relocation out of range")
		}
		address := codeVaddr + uint64(reloc.TargetOff)
		if address > uint64(^uint32(0)) {
			return nil, fmt.Errorf("absolute function address relocation exceeds 32-bit address range")
		}
		binary.LittleEndian.PutUint32(res.Text[reloc.At:reloc.At+4], uint32(address))
	}
	for _, reloc := range res.DataRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("data relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Data) {
			return nil, fmt.Errorf("data relocation target out of range")
		}
		if err := x64.PatchRel32(res.Text, reloc.At, dataStartRel+reloc.TargetOff); err != nil {
			return nil, err
		}
	}
	for _, reloc := range res.DataAbsRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("absolute data relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Data) {
			return nil, fmt.Errorf("absolute data relocation target out of range")
		}
		address := uint64(dataVaddr + reloc.TargetOff)
		if address > uint64(^uint32(0)) {
			return nil, fmt.Errorf("absolute data relocation target exceeds 32-bit address range")
		}
		binary.LittleEndian.PutUint32(res.Text[reloc.At:reloc.At+4], uint32(address))
	}
	if expectedTarget != "linux-x64" &&
		(len(res.DataFuncDispRelocs) != 0 || len(res.DataFuncAbsRelocs) != 0 || len(res.DataDataAbsRelocs) != 0) {
		return nil, fmt.Errorf("static runtime data-to-code relocations are not supported for %s", expectedTarget)
	}
	for _, reloc := range res.DataFuncDispRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Data) || reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Text) {
			return nil, fmt.Errorf("data-to-code disp32 relocation out of range")
		}
		source := int64(dataVaddr) + int64(reloc.At) + 4
		target := int64(codeVaddr) + int64(reloc.TargetOff)
		displacement := target - source
		if displacement < -0x80000000 || displacement > 0x7fffffff {
			return nil, fmt.Errorf("data-to-code disp32 relocation exceeds signed range")
		}
		binary.LittleEndian.PutUint32(res.Data[reloc.At:reloc.At+4], uint32(int32(displacement)))
	}
	for _, reloc := range res.DataFuncAbsRelocs {
		if reloc.At < 0 || reloc.At+8 > len(res.Data) || reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Text) {
			return nil, fmt.Errorf("data-to-code abs64 relocation out of range")
		}
		binary.LittleEndian.PutUint64(
			res.Data[reloc.At:reloc.At+8],
			codeVaddr+uint64(reloc.TargetOff),
		)
	}
	for _, reloc := range res.DataDataAbsRelocs {
		if reloc.At < 0 || reloc.At+8 > len(res.Data) || reloc.TargetOff < 0 || reloc.TargetOff >= len(res.Data) {
			return nil, fmt.Errorf("data-to-data abs64 relocation out of range")
		}
		binary.LittleEndian.PutUint64(
			res.Data[reloc.At:reloc.At+8],
			uint64(dataVaddr)+uint64(reloc.TargetOff),
		)
	}

	return &elf.Image{
		Code:              res.Text,
		Data:              res.Data,
		RData:             res.RData,
		RDataAlign:        res.RDataAlign,
		BSSSize:           res.BSSSize,
		BSSAlign:          res.BSSAlign,
		EntryOffset:       uint64(res.EntryOffset),
		DynamicImports:    dynamicImports,
		DynamicCallRelocs: dynamicCalls,
	}, nil
}

func linuxDynamicImports(
	relocs []linkcore.ImportCallRel32Reloc,
	target string,
) ([]elf.DynamicImport, []elf.DynamicCallReloc, error) {
	if len(relocs) == 0 {
		return nil, nil, nil
	}
	if target != "linux-x64" {
		return nil, nil, fmt.Errorf("dynamic imports are not supported for %s", target)
	}
	byIdentity := make(map[string]elf.DynamicImport, len(relocs))
	symbolLibrary := make(map[string]string, len(relocs))
	calls := make([]elf.DynamicCallReloc, 0, len(relocs))
	for _, reloc := range relocs {
		library, symbol, err := parseLinuxDynamicImport(reloc.Name)
		if err != nil {
			return nil, nil, err
		}
		if previous, ok := symbolLibrary[symbol]; ok && previous != library {
			return nil, nil, fmt.Errorf(
				"dynamic import symbol %q is ambiguous between %q and %q",
				symbol,
				previous,
				library,
			)
		}
		symbolLibrary[symbol] = library
		identity := library + ":" + symbol
		byIdentity[identity] = elf.DynamicImport{Library: library, Symbol: symbol}
		calls = append(calls, elf.DynamicCallReloc{At: reloc.At, Library: library, Symbol: symbol})
	}
	identities := make([]string, 0, len(byIdentity))
	for identity := range byIdentity {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	imports := make([]elf.DynamicImport, 0, len(identities))
	for _, identity := range identities {
		imports = append(imports, byIdentity[identity])
	}
	return imports, calls, nil
}

func parseLinuxDynamicImport(identity string) (string, string, error) {
	if strings.Count(identity, ":") != 1 {
		return "", "", fmt.Errorf("dynamic import identity %q must be versioned SONAME:symbol", identity)
	}
	library, symbol, _ := strings.Cut(identity, ":")
	so := strings.LastIndex(library, ".so.")
	if !strings.HasPrefix(library, "lib") || so < 3 || so+4 >= len(library) ||
		!linuxImportToken(library, true) || !linuxImportToken(symbol, false) {
		return "", "", fmt.Errorf("dynamic import identity %q is malformed or unversioned", identity)
	}
	return library, symbol, nil
}

func linuxImportToken(value string, library bool) bool {
	if value == "" {
		return false
	}
	for index, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' && (library || index > 0) || char == '_' ||
			library && (char == '.' || char == '-' || char == '+') {
			continue
		}
		return false
	}
	return true
}
