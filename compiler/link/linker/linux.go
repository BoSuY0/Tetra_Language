package linker

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/link/linker/linkcore"
	"tetra_language/compiler/runtime/runtimeabi"
)

func LinkLinuxX64(objects []*tobj.Object, mainName string) (*elf.Image, error) {
	return linkLinuxX64(objects, mainName, linuxExecutableOptions{})
}

func LinkLinuxX64Userland(objects []*tobj.Object, mainName string, pie bool) (*elf.Image, error) {
	return linkLinuxX64(objects, mainName, linuxExecutableOptions{pie: pie, processArguments: true})
}

type linuxExecutableOptions struct {
	pie, processArguments bool
}

func linkLinuxX64(
	objects []*tobj.Object, mainName string, options linuxExecutableOptions,
) (*elf.Image, error) {
	return linkLinuxSysV(objects, mainName, "linux-x64", 60, options,
		func(codeSize, dataSize int) int {
			layout := elf.LinuxX64LayoutV8(codeSize, 0, dataSize, false)
			return layout.DataOffset - layout.CodeOffset
		})
}

func LinkLinuxX32(objects []*tobj.Object, mainName string) (*elf.Image, error) {
	const x32SyscallBit = 0x40000000
	return linkLinuxSysV(
		objects,
		mainName,
		"linux-x32",
		x32SyscallBit+60,
		linuxExecutableOptions{},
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
	layout := elf.LinuxX86LayoutV8(len(res.Text), len(res.RData), len(res.Data))
	rdataStartRel := layout.RDataOffset - layout.CodeOffset
	dataStartRel := layout.DataOffset - layout.CodeOffset
	for _, reloc := range res.RDataRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("RData relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.RData) {
			return nil, fmt.Errorf("RData relocation target out of range")
		}
		if err := x64.PatchRel32(res.Text, reloc.At, rdataStartRel+reloc.TargetOff); err != nil {
			return nil, err
		}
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
	return &elf.Image{
		Code: res.Text, RData: res.RData, Data: res.Data, EntryOffset: uint64(res.EntryOffset),
	}, nil
}

func linkLinuxSysV(
	objects []*tobj.Object,
	mainName string,
	expectedTarget string,
	sysExit uint32,
	options linuxExecutableOptions,
	dataStartRelFor func(codeSize, dataSize int) int,
) (*elf.Image, error) {
	hostedIsland := false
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
		if expectedTarget == "linux-x64" {
			hostedIsland = hostedIsland || (options.processArguments &&
				linkcore.IsExactHostedIslandMemoryProvider(obj))
			for _, reloc := range obj.Relocs {
				if reloc.Kind == tobj.RelocImportCallRel32 {
					// A hosted library can leave workers alive when main returns.
					sysExit = 231 // exit_group
					break
				}
			}
		}
	}

	entryABI := linuxX64EntryCallABIV3{}
	if expectedTarget == "linux-x64" {
		var err error
		entryABI, err = resolveLinuxX64EntryCallABIV3(objects, mainName)
		if err != nil {
			return nil, err
		}
		if entryABI.requiresPrivacy {
			return nil, fmt.Errorf(
				"entry CallABI v3 privacy context requires runtime trust kernel-combined linking",
			)
		}
	}
	var stub []byte
	var stubCallAt, argumentsAt int
	if options.processArguments {
		record, err := linuxProcessArgumentsStorage()
		if err != nil {
			return nil, err
		}
		objects = append(append([]*tobj.Object(nil), objects...), record)
		stub, stubCallAt, argumentsAt = linuxProcessEntryWithExit(entryABI.binding, sysExit)
	} else {
		stub, stubCallAt = emitEntryStubSysVUnixX64WithMemoryBinding(sysExit, entryABI.binding)
	}
	initAt := -1
	if expectedTarget == "linux-x64" && linuxFaultEntry(objects) {
		var added int
		stub, added, initAt = prependLinuxFaultEntry(stub)
		stubCallAt += added
		argumentsAt += added
	}
	var res *linkcore.Result
	var err error
	if hostedIsland {
		res, err = linkcore.LinkX64HostedIslandObjects(objects, mainName, stub, stubCallAt,
			entryABI.paramSlots)
	} else {
		res, err = linkcore.LinkX64Objects(objects, mainName, stub, stubCallAt, 0, entryABI.paramSlots)
	}
	if err != nil {
		return nil, err
	}
	if initAt >= 0 {
		if err := bindLinuxFaultEntry(res, initAt); err != nil {
			return nil, err
		}
	}
	if options.processArguments {
		offset, ok := res.DataSymbols[runtimeabi.LinuxProcessArgumentsSymbol]
		if !ok {
			return nil, fmt.Errorf("missing Linux process arguments record")
		}
		res.DataRelocs = append(res.DataRelocs, linkcore.DataDisp32Reloc{
			At: argumentsAt, TargetOff: offset,
		})
	}

	if len(res.IATRelocs) != 0 {
		return nil, fmt.Errorf("IAT relocations are not supported for %s", expectedTarget)
	}
	dynamicImports, dynamicCalls, err := linuxDynamicImports(res.ImportCalls, expectedTarget)
	if err != nil {
		return nil, err
	}
	var rebase linuxPositionFixup
	if options.pie {
		if len(res.FuncAbsRelocs) != 0 || len(res.DataAbsRelocs) != 0 {
			return nil, fmt.Errorf("absolute 32-bit relocations require --no-pie")
		}
		rebase, err = appendLinuxPositionFixup(res)
		if err != nil {
			return nil, err
		}
	}
	var debug *elf.DebugInfo
	if expectedTarget == "linux-x64" {
		debug, err = linkLinuxDebug(objects, res, mainName)
		if err != nil {
			return nil, err
		}
		if initAt >= 0 {
			if err := reserveLinuxTrace(res, debug, objects, mainName); err != nil {
				return nil, err
			}
		}
		if debug != nil {
			res.RData, err = debug.ReserveFrames(res.RData)
			if err != nil {
				return nil, err
			}
		}
	}
	dataStartRel := dataStartRelFor(len(res.Text), len(res.Data))
	rdataStartRel := 0
	dataVaddr := elf.LinuxX64BaseVaddr + elf.LinuxX64Layout(len(res.Text), len(res.Data)).DataOffset
	codeVaddr := uint64(elf.LinuxX64BaseVaddr + elf.LinuxX64Layout(len(res.Text), len(res.Data)).CodeOffset)
	bssStartRel := 0
	if expectedTarget == "linux-x64" {
		layout := elf.LinuxX64LayoutV8(
			len(res.Text),
			len(res.RData),
			len(res.Data),
			false,
			elf.NOBITSRequest{Size: res.BSSSize, Align: res.BSSAlign},
		)
		rdataStartRel = layout.RDataOffset - layout.CodeOffset
		dataStartRel = layout.DataOffset - layout.CodeOffset
		bssStartRel = layout.BSSOffset - layout.CodeOffset
		dataVaddr = elf.LinuxX64BaseVaddr + layout.DataOffset
		codeVaddr = uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	} else if expectedTarget == "linux-x32" {
		layout := elf.LinuxX32LayoutV8(len(res.Text), len(res.RData), len(res.Data))
		rdataStartRel = layout.RDataOffset - layout.CodeOffset
		dataStartRel = layout.DataOffset - layout.CodeOffset
		dataVaddr = elf.LinuxX32BaseVaddr + layout.DataOffset
		codeVaddr = uint64(elf.LinuxX32BaseVaddr + layout.CodeOffset)
	}
	if len(dynamicImports) != 0 {
		rdataStartRel = elf.LinuxX64DynamicRDataStartRelV8(
			len(res.Text), len(res.RData), len(dynamicImports),
		)
		dataStartRel = elf.LinuxX64DynamicDataStartRelV8(
			len(res.Text), len(res.RData), len(dynamicImports),
		)
		dataVaddr = elf.LinuxX64DynamicDataVaddrV8(
			len(res.Text), len(res.RData), len(dynamicImports),
		)
		codeVaddr = uint64(elf.LinuxX64DynamicCodeVaddrV8(
			len(res.Text), len(res.RData), len(dynamicImports),
		))
		if res.BSSSize > 0 {
			dynamicBSSStartRel, err := elf.LinuxX64DynamicBSSStartRelV8(
				len(res.Text),
				len(res.RData),
				len(res.Data),
				dynamicImports,
				elf.NOBITSRequest{Size: res.BSSSize, Align: res.BSSAlign},
			)
			if err != nil {
				return nil, err
			}
			bssStartRel = dynamicBSSStartRel
		}
	}
	if options.pie {
		dataVaddr -= elf.LinuxX64BaseVaddr
		codeVaddr -= elf.LinuxX64BaseVaddr
		if err := rebase.apply(res.Text, int(codeVaddr), dataStartRel); err != nil {
			return nil, err
		}
	}
	if debug != nil {
		if err := debug.RelocateFrames(res.RData, rdataStartRel); err != nil {
			return nil, err
		}
	}
	for _, reloc := range res.BSSRelocs {
		if res.BSSSize == 0 {
			return nil, fmt.Errorf("NOBITS relocation without a NOBITS region")
		}
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("NOBITS relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= res.BSSSize {
			return nil, fmt.Errorf("NOBITS relocation target out of range")
		}
		if err := x64.PatchRel32(
			res.Text, reloc.At, bssStartRel+reloc.TargetOff,
		); err != nil {
			return nil, err
		}
	}
	for _, reloc := range res.RDataRelocs {
		if reloc.At < 0 || reloc.At+4 > len(res.Text) {
			return nil, fmt.Errorf("RData relocation out of range")
		}
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(res.RData) {
			return nil, fmt.Errorf("RData relocation target out of range")
		}
		if err := x64.PatchRel32(res.Text, reloc.At, rdataStartRel+reloc.TargetOff); err != nil {
			return nil, err
		}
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
		Code:                res.Text,
		RData:               res.RData,
		RDataAlign:          res.RDataAlign,
		Data:                res.Data,
		BSSSize:             res.BSSSize,
		BSSAlign:            res.BSSAlign,
		EntryOffset:         uint64(res.EntryOffset),
		PositionIndependent: options.pie,
		DynamicImports:      dynamicImports,
		DynamicCallRelocs:   dynamicCalls,
		Debug:               debug,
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
