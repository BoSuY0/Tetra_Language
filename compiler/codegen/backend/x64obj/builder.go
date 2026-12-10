package x64obj

import (
	"bytes"
	"fmt"
	"sort"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/debuginfo"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
)

type Options struct {
	CollectImports bool
}

type LeaPatch struct {
	At         int
	DataIndex  int
	Mutable    bool
	SharedData string
}

type PatchKind uint8

const (
	PatchCallRel32 PatchKind = iota
	PatchFuncAddrRel32
	PatchCCallRel32
	PatchCGOTDisp32
	PatchCAddrRel32
)

type CallPatch struct {
	At   int
	Name string
	Kind PatchKind
}

type ImportPatch = x64.ImportPatch

type EmitFunc func(
	e *x64.Emitter,
	fn ir.IRFunc,
	dataBlobs *[][]byte,
	leaPatches *[]LeaPatch,
	callPatches *[]CallPatch,
	importPatches *[]ImportPatch,
	opt x64.CodegenOptions,
) error

func BuildObject(
	funcs []ir.IRFunc,
	emit EmitFunc,
	opt x64.CodegenOptions,
	options Options,
) (*tobj.Object, error) {
	return BuildObjectWithDataPrefix(funcs, nil, emit, opt, options)
}

func BuildObjectWithDataPrefix(
	funcs []ir.IRFunc,
	dataPrefix [][]byte,
	emit EmitFunc,
	opt x64.CodegenOptions,
	options Options,
) (*tobj.Object, error) {
	return buildObjectWithDataPrefixV3(funcs, dataPrefix, emit, opt, options, nil)
}

// BuildObjectWithDataPrefixAndCodeWitnessV3 retains emission boundaries and
// fixups. A caller must separately authenticate the checked IR and complete
// input set; this return value alone is not source provenance.
func BuildObjectWithDataPrefixAndCodeWitnessV3(
	funcs []ir.IRFunc,
	dataPrefix [][]byte,
	emit EmitFunc,
	opt x64.CodegenOptions,
	options Options,
) (*tobj.Object, *P68CodeWitnessV3, error) {
	witness := &P68CodeWitnessV3{}
	obj, err := buildObjectWithDataPrefixV3(
		funcs, dataPrefix, emit, opt, options, witness,
	)
	if err != nil {
		return nil, nil, err
	}
	return obj, witness, nil
}

func buildObjectWithDataPrefixV3(
	funcs []ir.IRFunc,
	dataPrefix [][]byte,
	emit EmitFunc,
	opt x64.CodegenOptions,
	options Options,
	witness *P68CodeWitnessV3,
) (*tobj.Object, error) {
	if len(funcs) == 0 {
		return nil, fmt.Errorf("missing IR functions")
	}
	if emit == nil {
		return nil, fmt.Errorf("missing emit function")
	}
	functionSigs := make(map[string]ir.IRFunc, len(funcs))
	var functionExtents []P68FunctionExtentV3
	for _, fn := range funcs {
		if fn.Name == "" {
			return nil, fmt.Errorf("function name is empty")
		}
		if fn.ParamSlots < 0 || fn.LocalSlots < 0 || fn.LocalSlots < fn.ParamSlots ||
			fn.ReturnSlots < 0 {
			return nil, fmt.Errorf("function '%s' has invalid slots", fn.Name)
		}
		if _, exists := functionSigs[fn.Name]; exists {
			return nil, fmt.Errorf("duplicate function '%s'", fn.Name)
		}
		functionSigs[fn.Name] = fn
	}

	e := &x64.Emitter{
		Freestanding: opt.Freestanding, LargeCodeModel: opt.LargeCodeModel,
		KernelReturnThunk:      opt.KernelReturnThunk,
		NativeFaultDiagnostics: opt.NativeFaultDiagnostics,
	}
	var leaPatches []LeaPatch
	dataBlobs := append([][]byte(nil), dataPrefix...)
	funcOffsets := make(map[string]int)
	symbolOffsets := make(map[string]int)
	symbolSigs := make(map[string]ir.IRFunc)
	cExports := make(map[string]struct{})
	var callPatches []CallPatch
	var importPatches []ImportPatch
	var debugFunctions []debuginfo.Function

	var importPatchesPtr *[]ImportPatch
	if options.CollectImports {
		importPatchesPtr = &importPatches
	}

	for _, fn := range funcs {
		if fn.Name == "" {
			return nil, fmt.Errorf("function name is empty")
		}
		if fn.ParamSlots < 0 || fn.LocalSlots < 0 || fn.LocalSlots < fn.ParamSlots ||
			fn.ReturnSlots < 0 {
			return nil, fmt.Errorf("function '%s' has invalid slots", fn.Name)
		}
		if _, exists := funcOffsets[fn.Name]; exists {
			return nil, fmt.Errorf("duplicate function '%s'", fn.Name)
		}
		if err := validateObjectLocalCallSignatures(fn, functionSigs); err != nil {
			return nil, err
		}
		funcOffsets[fn.Name] = len(e.Buf)
		symbolOffsets[fn.Name] = len(e.Buf)
		symbolSigs[fn.Name] = fn
		if fn.ExportName != "" && fn.ExportABI == nil && !fn.Driver.Interrupt {
			if _, exists := symbolOffsets[fn.ExportName]; exists {
				return nil, fmt.Errorf("duplicate exported symbol '%s'", fn.ExportName)
			}
			symbolOffsets[fn.ExportName] = len(e.Buf)
			symbolSigs[fn.ExportName] = fn
			if opt.Freestanding {
				cExports[fn.ExportName] = struct{}{}
			}
		}
		if opt.DebugInfo {
			e.StartDebugFunction(fn.Name, fn.Debug)
		}
		if err := emit(e, fn, &dataBlobs, &leaPatches, &callPatches, importPatchesPtr, opt); err != nil {
			return nil, err
		}
		if opt.DebugInfo {
			debugFunctions = append(debugFunctions, e.EndDebugFunction())
		}
		if witness != nil {
			functionExtents = append(functionExtents, p68FunctionExtentV3(
				fn.Name, funcOffsets[fn.Name], e.Buf,
			))
		}
	}
	for _, fn := range funcs {
		if fn.ExportABI == nil && !fn.Driver.Interrupt {
			continue
		}
		if !tobj.ValidCLinkName(fn.ExportName) ||
			fn.ExportABI != nil && (fn.ExportABI.Indirect || fn.ExportABI.Variadic) {
			return nil, fmt.Errorf("invalid C export %q", fn.ExportName)
		}
		if _, exists := cExports[fn.ExportName]; exists {
			return nil, fmt.Errorf("duplicate C export %q", fn.ExportName)
		}
		if _, exists := symbolOffsets[fn.ExportName]; exists && fn.ExportName != fn.Name {
			return nil, fmt.Errorf("C export %q conflicts with a Tetra symbol", fn.ExportName)
		}
		cExports[fn.ExportName] = struct{}{}
		symbolOffsets[fn.ExportName] = len(e.Buf)
		symbolSigs[fn.ExportName] = fn
		adapter := ir.IRFunc{
			Name: fn.ExportName, CExportTarget: fn.Name, ExportABI: fn.ExportABI,
			Driver:     fn.Driver,
			ParamSlots: fn.ParamSlots, LocalSlots: fn.ParamSlots, ReturnSlots: fn.ReturnSlots,
		}
		if opt.DebugInfo {
			e.StartDebugFunction(fn.ExportName, nil)
		}
		if err := emit(e, adapter, &dataBlobs, &leaPatches, &callPatches, importPatchesPtr,
			opt); err != nil {
			return nil, err
		}
		if opt.DebugInfo {
			debugFunctions = append(debugFunctions, e.EndDebugFunction())
		}
	}
	if err := e.ValidateEmittedISARequirement(opt); err != nil {
		return nil, fmt.Errorf("x64 object ISA requirement: %w", err)
	}

	code := e.Buf
	for _, fault := range e.FaultCalls {
		callPatches = append(callPatches, CallPatch{Name: fault.Name, At: fault.At})
	}
	var relocs []tobj.Reloc
	for _, at := range e.KernelReturnSites {
		relocs = append(relocs, tobj.Reloc{
			Kind: tobj.RelocCJumpRel32, At: uint32(at), Name: "__x86_return_thunk",
		})
	}
	validatePatchOffset := func(kind string, at int) error {
		if at < 0 || at > len(code)-4 {
			return fmt.Errorf("invalid patch offset %d for %s", at, kind)
		}
		return nil
	}

	for _, patch := range callPatches {
		patchLabel := "call"
		relocKind := tobj.RelocCallRel32
		switch patch.Kind {
		case PatchCallRel32:
		case PatchFuncAddrRel32:
			patchLabel = "function address"
			relocKind = tobj.RelocFuncAddrDisp32
		case PatchCCallRel32:
			patchLabel = "C function call"
			relocKind = tobj.RelocCCallRel32
		case PatchCGOTDisp32:
			patchLabel = "C symbol address"
			relocKind = tobj.RelocCGOTDisp32
		case PatchCAddrRel32:
			patchLabel = "C symbol address"
			relocKind = tobj.RelocCAddrDisp32
		default:
			return nil, fmt.Errorf(
				"unsupported symbol patch kind %d for %q",
				patch.Kind,
				patch.Name,
			)
		}
		if err := validatePatchOffset(patchLabel, patch.At); err != nil {
			return nil, err
		}
		if patch.Name == "" {
			return nil, fmt.Errorf("%s patch name is empty", patchLabel)
		}
		if e.AbsoluteSymbolField(patch.At) {
			if patch.Kind == PatchCCallRel32 || patch.Kind == PatchCAddrRel32 {
				relocKind = tobj.RelocCAddrAbs64
			} else {
				relocKind = tobj.RelocFuncAddrAbs64
			}
		} else if target, ok := funcOffsets[patch.Name]; ok && !opt.Freestanding &&
			(patch.Kind == PatchCallRel32 || patch.Kind == PatchFuncAddrRel32) {
			if err := x64.PatchRel32(code, patch.At, target); err != nil {
				return nil, err
			}
			continue
		}
		relocs = append(
			relocs,
			tobj.Reloc{
				Kind:   relocKind,
				At:     uint32(patch.At),
				Name:   patch.Name,
				Addend: 0,
			},
		)
	}
	for _, patch := range append(importPatches, e.ImportPatches...) {
		if err := validatePatchOffset("import", patch.At); err != nil {
			return nil, err
		}
		if patch.Name == "" {
			return nil, fmt.Errorf("import patch name is empty")
		}
		relocs = append(relocs, patch.ObjectReloc())
	}

	dataPrefixCount := len(dataPrefix)
	mutableBlobs := make([]bool, len(dataBlobs))
	// Separate global arrays keep separate storage even when both start at zero.
	// A repeated reference to the same array can reuse its first allocation.
	backingIndex := make(map[string]int)
	backingName := make(map[int]string)
	aliases := make(map[int]int)
	for index := 0; index < dataPrefixCount; index++ {
		mutableBlobs[index] = true
	}
	for _, patch := range leaPatches {
		if err := validatePatchOffset("data", patch.At); err != nil {
			return nil, err
		}
		if patch.DataIndex < 0 || patch.DataIndex >= len(dataBlobs) {
			return nil, fmt.Errorf("invalid data patch index %d", patch.DataIndex)
		}
		if patch.Mutable {
			mutableBlobs[patch.DataIndex] = true
		}
		if patch.SharedData == "" {
			continue
		}
		index := patch.DataIndex
		if !patch.Mutable || index < dataPrefixCount {
			return nil, fmt.Errorf("shared data %q must refer to a mutable blob", patch.SharedData)
		}
		if prior, ok := backingName[index]; ok && prior != patch.SharedData {
			return nil, fmt.Errorf("data blob %d has conflicting backing identities", index)
		}
		backingName[index] = patch.SharedData
		if first, ok := backingIndex[patch.SharedData]; ok {
			if first == index {
				continue
			}
			if !bytes.Equal(dataBlobs[first], dataBlobs[index]) {
				return nil, fmt.Errorf("shared data %q has different contents", patch.SharedData)
			}
			aliases[index] = first
		} else {
			backingIndex[patch.SharedData] = index
		}
	}

	dataOffsets := make([]int, len(dataBlobs))
	rdataOffsets := make([]int, len(dataBlobs))
	dataSize := 0
	rdataSize := 0
	for index, blob := range dataBlobs {
		if _, aliased := aliases[index]; aliased {
			continue
		}
		if mutableBlobs[index] {
			dataOffsets[index] = dataSize
			dataSize += len(blob)
			continue
		}
		rdataOffsets[index] = rdataSize
		rdataSize += len(blob)
	}
	data := make([]byte, 0, dataSize)
	rdata := make([]byte, 0, rdataSize)
	for index, blob := range dataBlobs {
		if _, aliased := aliases[index]; aliased {
			continue
		}
		if mutableBlobs[index] {
			data = append(data, blob...)
			continue
		}
		rdata = append(rdata, blob...)
	}

	for _, patch := range leaPatches {
		index := patch.DataIndex
		if first, aliased := aliases[index]; aliased {
			index = first
		}
		relocKind := tobj.RelocRDataDisp32
		addend := rdataOffsets[index]
		if mutableBlobs[index] {
			relocKind = tobj.RelocDataDisp32
			addend = dataOffsets[index]
		}
		if e.AbsoluteSymbolField(patch.At) {
			if mutableBlobs[index] {
				relocKind = tobj.RelocDataAbs64
			} else {
				relocKind = tobj.RelocRDataAbs64
			}
		}
		relocs = append(relocs, tobj.Reloc{
			Kind:   relocKind,
			At:     uint32(patch.At),
			Name:   "",
			Addend: uint32(addend),
		})
	}

	names := make([]string, 0, len(symbolOffsets))
	for name := range symbolOffsets {
		names = append(names, name)
	}
	sort.Strings(names)
	symbols := make([]tobj.Symbol, 0, len(names))
	for _, name := range names {
		fn := symbolSigs[name]
		sym, err := symbolForIRFunc(name, symbolOffsets[name], fn)
		if err != nil {
			return nil, err
		}
		_, sym.NativeExport = cExports[name]
		symbols = append(symbols, sym)
	}

	obj := &tobj.Object{
		EmittedISARequirement: emittedISARequirementAttestation(
			e.EmittedISARequirement(),
		),
		Code: code, RData: rdata, Data: data, Symbols: symbols, Relocs: relocs,
		DebugFunctions: debugFunctions,
	}
	if witness != nil {
		if err := witness.captureV3(obj, functionExtents, callPatches,
			importPatches, leaPatches); err != nil {
			return nil, err
		}
	}
	return obj, nil
}

func emittedISARequirementAttestation(
	requirement x64.EmittedISARequirement,
) string {
	switch requirement {
	case x64.EmittedISARequirementPortable:
		return tobj.EmittedISARequirementPortable
	case x64.EmittedISARequirementIntelAVX2:
		return tobj.EmittedISARequirementIntelAVX2
	case x64.EmittedISARequirementIntelAVX512F:
		return tobj.EmittedISARequirementIntelAVX512F
	default:
		return ""
	}
}

func symbolForIRFunc(name string, offset int, fn ir.IRFunc) (tobj.Symbol, error) {
	sym := tobj.Symbol{
		Name:         name,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(offset),
		HasSignature: true,
		ParamSlots:   fn.ParamSlots,
		ReturnSlots:  fn.ReturnSlots,
	}
	if fn.ContractDigest == "" {
		if fn.RequiresContractDigest {
			return tobj.Symbol{}, fmt.Errorf(
				"function '%s' missing contract digest",
				fn.Name,
			)
		}
	} else {
		digest, err := tobj.ParseContractDigest(fn.ContractDigest)
		if err != nil {
			return tobj.Symbol{}, fmt.Errorf(
				"function '%s' contract digest: %w",
				fn.Name,
				err,
			)
		}
		sym.HasContractDigest = true
		sym.ContractDigest = digest
	}
	if fn.CallABIDigest == "" {
		if fn.RequiresCallABIDigest {
			return tobj.Symbol{}, fmt.Errorf(
				"function '%s' missing call ABI digest",
				fn.Name,
			)
		}
		return sym, nil
	}
	callABIDigest, err := tobj.ParseContractDigest(fn.CallABIDigest)
	if err != nil {
		return tobj.Symbol{}, fmt.Errorf(
			"function '%s' call ABI digest: %w",
			fn.Name,
			err,
		)
	}
	sym.HasCallABIDigest = true
	sym.CallABIDigest = callABIDigest
	return sym, nil
}

func validateObjectLocalCallSignatures(
	fn ir.IRFunc,
	functionSigs map[string]ir.IRFunc,
) error {
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.CABI != nil {
			continue
		}
		target, ok := functionSigs[instr.Name]
		if !ok {
			continue
		}
		if instr.ArgSlots != target.ParamSlots || instr.RetSlots != target.ReturnSlots {
			return fmt.Errorf(
				"function '%s' call %q ABI mismatch args=%d rets=%d want args=%d rets=%d",
				fn.Name,
				instr.Name,
				instr.ArgSlots,
				instr.RetSlots,
				target.ParamSlots,
				target.ReturnSlots,
			)
		}
	}
	return nil
}
