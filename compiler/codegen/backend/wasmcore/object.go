package wasmcore

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"sort"

	"tetra_language/compiler/codegen/backend/islandv2"
	"tetra_language/compiler/codegen/backend/wasmscalar"
	"tetra_language/compiler/ir/model"
)

type Function struct {
	Name              string
	ExportName        string
	ParamSlots        int
	LocalSlots        int
	ReturnSlots       int
	ParamScalarKinds  []ir.IRScalarKindV1
	LocalScalarKinds  []ir.IRScalarKindV1
	ReturnScalarKinds []ir.IRScalarKindV1
	Instrs            []ir.IRInstr
}

type Object struct {
	Functions              []Function
	MainName               string
	GlobalSlots            int
	GlobalInits            []int32
	ReserveDevStringGrowth bool
}

// FunctionIndexNames reports the exact function indices of the final WebAssembly
// object. It is build-time diagnostic data; names are not embedded in the
// release module and therefore do not affect runtime RSS or package size.
type Signature struct {
	ParamSlots  int
	ReturnSlots int
}

type ObjectConfig struct {
	Target                 string
	ImportSignature        func(string) (Signature, bool)
	SymbolToken            func(string) uint32
	ReserveDevStringGrowth bool
}

func (c ObjectConfig) hash() func(string) uint32 {
	if c.SymbolToken != nil {
		return c.SymbolToken
	}
	return SymbolToken
}

func CodegenObject(
	funcs []ir.IRFunc,
	mainName string,
	dataPrefix [][]byte,
	config ObjectConfig,
) (*Object, error) {
	if err := islandv2.ValidateCodegenTarget("wasm32-web", funcs); err != nil {
		return nil, err
	}
	if len(funcs) == 0 {
		return nil, fmt.Errorf("wasm backend: no functions to compile")
	}
	for _, fn := range funcs {
		if err := ir.RejectSynchronousAsyncFallbackV1(config.Target, fn); err != nil {
			return nil, err
		}
		if config.Target == "wasm32-web" {
			if err := validateInstanceMemoryFunction(fn); err != nil {
				return nil, err
			}
		}
		if ir.UsesCABI(fn) {
			return nil, fmt.Errorf("extern C requires a native x64 C ABI target")
		}
	}
	out := make([]Function, 0, len(funcs))
	globalSlots := 0
	symbolTokens := make(map[uint32]string)
	functionNames := make(map[string]struct{}, len(funcs))
	functionSigs := make(map[string]Signature, len(funcs))
	for _, fn := range funcs {
		if err := validateWasmFunctionMetadata(
			functionNames,
			fn.Name,
			fn.ParamSlots,
			fn.LocalSlots,
			fn.ReturnSlots,
		); err != nil {
			return nil, err
		}
		if err := validateWasmLabelMetadata(fn.Name, fn.Instrs); err != nil {
			return nil, err
		}
		out = append(out, Function{
			Name:              fn.Name,
			ExportName:        fn.ExportName,
			ParamSlots:        fn.ParamSlots,
			LocalSlots:        fn.LocalSlots,
			ReturnSlots:       fn.ReturnSlots,
			ParamScalarKinds:  append([]ir.IRScalarKindV1(nil), fn.ParamScalarKinds...),
			LocalScalarKinds:  append([]ir.IRScalarKindV1(nil), fn.LocalScalarKinds...),
			ReturnScalarKinds: append([]ir.IRScalarKindV1(nil), fn.ReturnScalarKinds...),
			Instrs:            fn.Instrs,
		})
		functionSigs[fn.Name] = Signature{
			ParamSlots:  fn.ParamSlots,
			ReturnSlots: fn.ReturnSlots,
		}
	}
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRLoadGlobal || instr.Kind == ir.IRStoreGlobal {
				if instr.Local < 0 {
					return nil, wasmNegativeGlobalSlotError(fn.Name, instr.Local)
				}
				if instr.Local+1 > globalSlots {
					globalSlots = instr.Local + 1
				}
			} else if instr.Kind == ir.IRSymAddr {
				if err := validateWasmSymbolToken(symbolTokens, instr.Name, config.hash()); err != nil {
					return nil, err
				}
			} else if instr.Kind == ir.IRCall {
				if err := validateWasmCallMetadata(fn.Name, instr, functionSigs, config); err != nil {
					return nil, err
				}
			} else if instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal {
				if err := validateWasmLocalSlot(fn.Name, fn.LocalSlots, instr.Local); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	globalInits, err := wasmGlobalInitializers(globalSlots, dataPrefix)
	if err != nil {
		return nil, err
	}
	return &Object{
		Functions:              out,
		MainName:               mainName,
		GlobalSlots:            globalSlots,
		GlobalInits:            globalInits,
		ReserveDevStringGrowth: config.ReserveDevStringGrowth,
	}, nil
}

func ValidateObject(obj *Object, config ObjectConfig) error {
	if obj == nil {
		return fmt.Errorf("wasm backend: missing object")
	}
	if len(obj.Functions) == 0 {
		return fmt.Errorf("wasm backend: missing functions")
	}
	if err := validateWasmObjectFunctions(obj.Functions); err != nil {
		return err
	}
	if config.Target == "wasm32-web" {
		for _, fn := range obj.Functions {
			if err := validateInstanceMemoryInstructions(fn.Name, fn.Instrs); err != nil {
				return err
			}
		}
	}
	if err := validateWasmObjectGlobalSlots(obj); err != nil {
		return err
	}
	if err := validateWasmObjectLabels(obj.Functions); err != nil {
		return err
	}
	if err := validateWasmObjectLocalSlots(obj.Functions); err != nil {
		return err
	}
	if err := validateWasmObjectCalls(obj.Functions, config); err != nil {
		return err
	}
	if err := validateWasmObjectSymbolTokens(obj.Functions, config.hash()); err != nil {
		return err
	}
	return nil
}

func verifyControlFlowStackModel(fn Function) (map[int]int, []int, error) {
	labels := make(map[int]int)
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = i
		}
	}
	heights := make([]int, len(fn.Instrs))
	seen := make([]bool, len(fn.Instrs))
	type state struct {
		idx    int
		height int
	}
	work := []state{{idx: 0, height: 0}}
	for len(work) > 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		if cur.idx < 0 || cur.idx >= len(fn.Instrs) {
			continue
		}
		if fn.Instrs[cur.idx].Kind == ir.IRLabel && cur.height != 0 {
			return nil, nil, fmt.Errorf(
				"wasm backend: unsupported non-zero stack at label %d in function '%s'",
				fn.Instrs[cur.idx].Label,
				fn.Name,
			)
		}
		if seen[cur.idx] {
			if heights[cur.idx] != cur.height {
				return nil, nil, fmt.Errorf(
					"wasm backend: inconsistent stack height at instr %d in '%s'",
					cur.idx,
					fn.Name,
				)
			}
			continue
		}
		seen[cur.idx] = true
		heights[cur.idx] = cur.height
		pop, push, ok := wasmStackEffect(fn.Instrs[cur.idx])
		if !ok {
			return nil, nil, wasmUnsupportedInstrError(fn.Name, fn.Instrs[cur.idx].Kind)
		}
		if cur.height < pop {
			return nil, nil, fmt.Errorf(
				"wasm backend: stack underflow at instr %d in '%s'",
				cur.idx,
				fn.Name,
			)
		}
		nextHeight := cur.height - pop + push
		switch fn.Instrs[cur.idx].Kind {
		case ir.IRTrap:
		case ir.IRReturn:
			if cur.height != fn.ReturnSlots {
				return nil, nil, fmt.Errorf(
					"wasm backend: return stack mismatch at instr %d in '%s'",
					cur.idx,
					fn.Name,
				)
			}
		case ir.IRJmp:
			work = append(
				work,
				state{idx: labels[fn.Instrs[cur.idx].Label], height: nextHeight},
			)
		case ir.IRJmpIfZero:
			work = append(
				work,
				state{idx: labels[fn.Instrs[cur.idx].Label], height: nextHeight},
			)
			work = append(work, state{idx: cur.idx + 1, height: nextHeight})
		default:
			work = append(work, state{idx: cur.idx + 1, height: nextHeight})
		}
	}
	for i, reachable := range seen {
		if !reachable {
			heights[i] = -1
		}
	}
	return labels, heights, nil
}

func wasmStackEffect(instr ir.IRInstr) (int, int, bool) {
	if pop, push, ok := wasmscalar.StackEffect(instr); ok {
		return pop, push, true
	}
	switch instr.Kind {
	case ir.IRColumnVectorPrefix, ir.IRVectorBinary:
		return ir.StackEffect(&instr)
	case ir.IRWrite:
		return 2, 0, true
	case ir.IRStrLit:
		return 0, 2, true
	case ir.IRConstI32, ir.IRLoadLocal, ir.IRLoadGlobal, ir.IRSymAddr, ir.IRCapMem:
		return 0, 1, true
	case ir.IRStoreLocal, ir.IRStoreGlobal:
		return 1, 0, true
	case ir.IRAddI32, ir.IRSubI32, ir.IRCmpEqI32, ir.IRCmpLtI32,
		ir.IRMulI32, ir.IRDivI32, ir.IRModI32, ir.IRCmpGtI32,
		ir.IRCmpGeI32, ir.IRCmpLeI32, ir.IRCmpNeI32:
		return 2, 1, true
	case ir.IRNegI32:
		return 1, 1, true
	case ir.IRCall:
		return instr.ArgSlots, instr.RetSlots, true
	case ir.IRLabel, ir.IRJmp:
		return 0, 0, true
	case ir.IRJmpIfZero:
		return 1, 0, true
	case ir.IRReturn, ir.IRTrap:
		return 0, 0, true
	case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
		return 1, 2, true
	case ir.IRRawSliceFromParts:
		return instr.RawSliceInputSlots(), 2, true
	case ir.IRSliceWindow:
		return 4, 2, true
	case ir.IRSlicePrefix, ir.IRSliceSuffix:
		return 3, 2, true
	case ir.IRIslandNew:
		return 1, 1, true
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		return 2, 2, true
	case ir.IRIslandFree:
		return 1, 0, true
	case ir.IRIslandReset:
		return 1, 1, true
	case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		return 3, 1, true
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		return 4, 0, true
	case ir.IRMemReadI32Offset, ir.IRMemReadU8Offset, ir.IRMemReadPtrOffset:
		return 3, 1, true
	case ir.IRMemWriteI32Offset, ir.IRMemWriteU8Offset, ir.IRMemWritePtrOffset:
		return 4, 1, true
	default:
		return 0, 0, false
	}
}

func wasmUnsupportedInstrError(fnName string, kind ir.IRInstrKind) error {
	return fmt.Errorf(
		"wasm backend: unsupported IR instruction %d in function '%s'",
		kind,
		fnName,
	)
}

func wasmZeroStackSliceSentinel(instr ir.IRInstr) bool {
	switch instr.Kind {
	case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
		return instr.Local < 0 && instr.ArgSlots == 0 && instr.Imm == 0
	default:
		return false
	}
}

func emitWasmZeroSliceSentinel(body *bytes.Buffer) {
	body.WriteByte(0x1a) // drop length operand
	WriteI32Const(body, 0)
	WriteI32Const(body, 0)
}

func wasmDataGlobalIndex(
	fnName string,
	heapGlobalIndex uint32,
	slot int,
) (uint32, error) {
	if slot < 0 {
		return 0, wasmNegativeGlobalSlotError(fnName, slot)
	}
	return heapGlobalIndex + 1 + uint32(slot), nil
}

func wasmGlobalInitializers(globalSlots int, dataPrefix [][]byte) ([]int32, error) {
	inits := make([]int32, globalSlots)
	for i := 0; i < globalSlots && i < len(dataPrefix); i++ {
		if len(dataPrefix[i]) == 0 {
			continue
		}
		if len(dataPrefix[i]) < 4 {
			return nil, fmt.Errorf(
				"wasm backend: global data slot %d is %d bytes, want at least 4",
				i,
				len(dataPrefix[i]),
			)
		}
		inits[i] = int32(binary.LittleEndian.Uint32(dataPrefix[i][:4]))
	}
	return inits, nil
}

func wasmNegativeGlobalSlotError(fnName string, slot int) error {
	return fmt.Errorf(
		"wasm backend: negative global slot %d in function '%s'",
		slot,
		fnName,
	)
}

func validateWasmObjectFunctions(funcs []Function) error {
	functionNames := make(map[string]struct{}, len(funcs))
	for _, fn := range funcs {
		if err := validateWasmFunctionMetadata(
			functionNames,
			fn.Name,
			fn.ParamSlots,
			fn.LocalSlots,
			fn.ReturnSlots,
		); err != nil {
			return err
		}
	}
	return nil
}

func validateWasmFunctionMetadata(
	seen map[string]struct{},
	name string,
	paramSlots int,
	localSlots int,
	returnSlots int,
) error {
	if name == "" {
		return fmt.Errorf("wasm backend: function name is empty")
	}
	if _, ok := seen[name]; ok {
		return fmt.Errorf("wasm backend: duplicate function '%s'", name)
	}
	seen[name] = struct{}{}
	if paramSlots < 0 || localSlots < 0 || returnSlots < 0 || localSlots < paramSlots {
		return fmt.Errorf(
			"wasm backend: function '%s' has invalid slots params=%d locals=%d returns=%d",
			name,
			paramSlots,
			localSlots,
			returnSlots,
		)
	}
	return nil
}

func validateWasmObjectGlobalSlots(obj *Object) error {
	if obj.GlobalSlots < 0 {
		return fmt.Errorf("wasm backend: invalid global slot count %d", obj.GlobalSlots)
	}
	for _, fn := range obj.Functions {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRLoadGlobal && instr.Kind != ir.IRStoreGlobal {
				continue
			}
			if instr.Local < 0 {
				return wasmNegativeGlobalSlotError(fn.Name, instr.Local)
			}
			if instr.Local >= obj.GlobalSlots {
				return fmt.Errorf(
					"wasm backend: global slot %d in function '%s' exceeds object global slot count %d",
					instr.Local,
					fn.Name,
					obj.GlobalSlots,
				)
			}
		}
	}
	return nil
}

func validateWasmObjectLabels(funcs []Function) error {
	for _, fn := range funcs {
		if err := validateWasmLabelMetadata(fn.Name, fn.Instrs); err != nil {
			return err
		}
	}
	return nil
}

func validateWasmLabelMetadata(fnName string, instrs []ir.IRInstr) error {
	labels := make(map[int]struct{})
	for _, instr := range instrs {
		if instr.Kind != ir.IRLabel {
			continue
		}
		if instr.Label < 0 {
			return fmt.Errorf(
				"wasm backend: function '%s' negative label %d",
				fnName,
				instr.Label,
			)
		}
		if _, exists := labels[instr.Label]; exists {
			return fmt.Errorf(
				"wasm backend: function '%s' duplicate label %d",
				fnName,
				instr.Label,
			)
		}
		labels[instr.Label] = struct{}{}
	}
	for _, instr := range instrs {
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRJmpIfZero {
			continue
		}
		if instr.Label < 0 {
			return fmt.Errorf(
				"wasm backend: function '%s' negative label %d",
				fnName,
				instr.Label,
			)
		}
		if _, ok := labels[instr.Label]; !ok {
			return fmt.Errorf(
				"wasm backend: function '%s' unknown label %d",
				fnName,
				instr.Label,
			)
		}
	}
	return nil
}

func validateWasmObjectLocalSlots(funcs []Function) error {
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal {
				if err := validateWasmLocalSlot(fn.Name, fn.LocalSlots, instr.Local); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateWasmLocalSlot(fnName string, localSlots int, slot int) error {
	if slot < 0 || slot >= localSlots {
		return fmt.Errorf(
			"wasm backend: function '%s' local slot %d out of bounds (locals=%d)",
			fnName,
			slot,
			localSlots,
		)
	}
	return nil
}

func validateWasmObjectCalls(funcs []Function, config ObjectConfig) error {
	functionSigs := make(map[string]Signature, len(funcs))
	for _, fn := range funcs {
		functionSigs[fn.Name] = Signature{
			ParamSlots:  fn.ParamSlots,
			ReturnSlots: fn.ReturnSlots,
		}
	}
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRCall {
				if err := validateWasmCallMetadata(fn.Name, instr, functionSigs, config); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateWasmCallMetadata(
	fnName string,
	instr ir.IRInstr,
	functionSigs map[string]Signature,
	config ObjectConfig,
) error {
	if instr.Name == "" {
		return fmt.Errorf(
			"wasm backend: function '%s' call is missing target name",
			fnName,
		)
	}
	if instr.ArgSlots < 0 || instr.RetSlots < 0 {
		return fmt.Errorf(
			"wasm backend: function '%s' call %q has negative ABI slots args=%d rets=%d",
			fnName,
			instr.Name,
			instr.ArgSlots,
			instr.RetSlots,
		)
	}
	sig, ok := functionSigs[instr.Name]
	if !ok && config.ImportSignature != nil {
		sig, ok = config.ImportSignature(instr.Name)
	}
	if !ok {
		return fmt.Errorf("wasm backend: function '%s' calls unsupported symbol '%s'", fnName, instr.Name)
	}
	if instr.ArgSlots != sig.ParamSlots || instr.RetSlots != sig.ReturnSlots {
		return fmt.Errorf(
			"wasm backend: function '%s' call %q ABI mismatch args=%d rets=%d want args=%d rets=%d",
			fnName,
			instr.Name,
			instr.ArgSlots,
			instr.RetSlots,
			sig.ParamSlots,
			sig.ReturnSlots,
		)
	}
	return nil
}

func validateWasmObjectSymbolTokens(funcs []Function, hash func(string) uint32) error {
	symbolTokens := make(map[uint32]string)
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRSymAddr {
				if err := validateWasmSymbolToken(symbolTokens, instr.Name, hash); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateWasmSymbolToken(
	seen map[uint32]string, name string, hash func(string) uint32,
) error {
	if name == "" {
		return fmt.Errorf("wasm backend: symbol address is missing name")
	}
	token := hash(name)
	if previous, ok := seen[token]; ok {
		if previous != name {
			return fmt.Errorf(
				"wasm backend: symbol address token collision: %q and %q both map to 0x%08x",
				previous,
				name,
				token,
			)
		}
		return nil
	}
	seen[token] = name
	return nil
}

func SymbolToken(name string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return h.Sum32()
}
