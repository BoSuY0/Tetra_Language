package x64core

import (
	"encoding/binary"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	ctarget "tetra_language/compiler/target"
)

const (
	cRegAX  = 0
	cRegSP  = 4
	cRegBP  = 5
	cRegR11 = 11
)

var cGPRegisters = map[string]byte{
	"rax": 0, "rcx": 1, "rdx": 2, "rbx": 3, "rsp": 4, "rbp": 5, "rsi": 6, "rdi": 7,
	"r8": 8, "r9": 9, "r10": 10, "r11": 11, "r12": 12, "r13": 13, "r14": 14, "r15": 15,
}

func cABIPlan(abi x64abi.ABI, opt x64.CodegenOptions, shape *ir.CCallABI) (
	x64abi.ABIPlan, error,
) {
	triple := "linux-x64"
	switch abi.(type) {
	case *x64abi.Win64:
		triple = "windows-x64"
	case *x64abi.SysVUnix:
		if opt.EffectivePointerWidthBits() == 32 {
			triple = "linux-x32"
		}
	default:
		return x64abi.ABIPlan{}, fmt.Errorf("C ABI is unavailable for this x64 target")
	}
	target, err := ctarget.Parse(triple)
	if err != nil {
		return x64abi.ABIPlan{}, err
	}
	classifier, err := x64abi.NewClassifier(target)
	if err != nil {
		return x64abi.ABIPlan{}, err
	}
	param := func(value ir.CValue) (x64abi.ABIParam, error) {
		out := x64abi.ABIParam{Type: value.Scalar}
		layout := &ctarget.AggregateLayout{SizeBytes: value.Size, AlignBytes: value.Align}
		for _, leaf := range value.Leaves {
			scalar, ok := target.ScalarLayout(leaf.Type)
			if !ok || scalar.SizeBytes != leaf.Size {
				return out, fmt.Errorf("C leaf %q has an invalid target width", leaf.Type)
			}
			layout.Fields = append(layout.Fields, ctarget.FieldLayout{
				Type: leaf.Type, OffsetBytes: leaf.Offset, SizeBytes: leaf.Size,
				AlignBytes: scalar.AlignBytes, ABIBytes: scalar.ABIBytes,
			})
		}
		if out.Type == "" {
			out.Type = "record"
			out.Layout = layout
		}
		return out, nil
	}
	signature := x64abi.ABISignature{
		Variadic: shape.Variadic, FixedParamCount: shape.Fixed,
		Params: make([]x64abi.ABIParam, len(shape.Params)),
	}
	for i, value := range shape.Params {
		if signature.Params[i], err = param(value); err != nil {
			return x64abi.ABIPlan{}, err
		}
	}
	if shape.Return.Size != 0 {
		ret, err := param(shape.Return)
		if err != nil {
			return x64abi.ABIPlan{}, err
		}
		signature.Return = &ret
	}
	return classifier.ClassifySignature(signature)
}

func cAlign(size, align int) int { return (size + align - 1) &^ (align - 1) }

// Map Tetra's stack slots to C memory images first. Register moves then
// cannot overwrite a live argument, and aggregate padding stays zero.
func emitCCall(
	e *x64.Emitter, abi x64abi.ABI, opt x64.CodegenOptions, instr ir.IRInstr,
	depth *int, patches *[]x64obj.CallPatch,
) error {
	if !instr.CABI.Indirect && !tobj.ValidCLinkName(instr.Name) {
		return fmt.Errorf("invalid C function symbol %q", instr.Name)
	}
	return emitCCallBoundary(e, abi, opt, instr, depth, patches, x64obj.PatchCCallRel32)
}

func emitCCallBoundary(
	e *x64.Emitter, abi x64abi.ABI, opt x64.CodegenOptions, instr ir.IRInstr,
	depth *int, patches *[]x64obj.CallPatch, linkage x64obj.PatchKind,
) error {
	shape := instr.CABI
	if err := shape.CheckSlots(instr.ArgSlots, instr.RetSlots); err != nil {
		return err
	}
	if *depth < instr.ArgSlots {
		return fmt.Errorf("C call %q has an operand stack underflow", instr.Name)
	}
	plan, err := cABIPlan(abi, opt, shape)
	if err != nil {
		return err
	}
	shadow := plan.Win64ShadowSpaceBytes
	size := shadow
	for _, loc := range plan.Params {
		if loc.StackSlotBytes != 0 {
			size = max(size, shadow+loc.StackOffsetBytes+loc.StackSlotBytes)
		}
	}
	params := make([]int, len(plan.Params))
	for i, loc := range plan.Params {
		if loc.StackSlotBytes != 0 && !loc.Indirect {
			params[i] = shadow + loc.StackOffsetBytes
			continue
		}
		align := max(loc.AlignBytes, 8)
		if loc.Indirect {
			align = max(align, 16)
		}
		size = cAlign(size, align)
		params[i] = size
		size += cAlign(loc.SizeBytes, 8)
	}
	ret := cAlign(size, max(plan.Return.AlignBytes, 8))
	size = ret + cAlign(plan.Return.SizeBytes, 8)
	frame := cAlign(size+8*instr.RetSlots+8*(*depth%2), 16) - 8*(*depth%2)
	if frame > 8<<20 {
		return fmt.Errorf("C call frame exceeds 8 MiB")
	}
	cAdjustStack(e, -frame)

	slot := 0
	if shape.Indirect {
		slot++
	}
	for i, value := range shape.Params {
		dst := params[i]
		cZero(e, dst, cAlign(value.Size, 8))
		for _, leaf := range value.Leaves {
			src := frame + (instr.ArgSlots-1-slot)*8
			e.MovRaxFromRspDisp(int32(src))
			cStore(e, cRegAX, cRegSP, dst+leaf.Offset, leaf.Size)
			slot++
		}
	}
	if plan.Return.Indirect {
		cZero(e, ret, cAlign(plan.Return.SizeBytes, 8))
		cLEA(e, cGPRegisters[plan.Return.Register], cRegSP, ret)
	}
	for i, loc := range plan.Params {
		switch {
		case loc.Indirect && loc.Register != "":
			cLEA(e, cGPRegisters[loc.Register], cRegSP, params[i])
		case loc.Indirect:
			cLEA(e, cRegAX, cRegSP, params[i])
			cStore(e, cRegAX, cRegSP, shadow+loc.StackOffsetBytes, 8)
		case loc.StackSlotBytes == 0:
			cLoadRegisters(e, loc, params[i])
		}
	}
	for _, mirror := range plan.Win64VarargFloatMirrors {
		eReg := cGPRegisters[mirror.GPRegister]
		cLoad(e, eReg, cRegSP, params[mirror.ParamIndex], 8, false)
	}
	if plan.SysVRequiresAL {
		e.MovEaxImm32(uint32(plan.SysV_ALSSERegisterCount))
	}
	if shape.Indirect {
		cLoad(e, cRegR11, cRegSP, frame+(instr.ArgSlots-1)*8, 8, false)
		e.Emit(0x41, 0xff, 0xd3) // call r11
	} else {
		at := e.CallSymbol()
		*patches = append(*patches, x64obj.CallPatch{
			At: at, Name: instr.Name, Kind: linkage,
		})
	}
	if !plan.Return.Indirect {
		cStoreRegisters(e, plan.Return, ret)
	}
	for i, leaf := range shape.Return.Leaves {
		cLoadLeaf(e, cRegSP, ret+leaf.Offset, leaf)
		dst := frame + (instr.ArgSlots-1-i)*8
		cStore(e, cRegAX, cRegSP, dst, 8)
	}
	cAdjustStack(e, frame+(instr.ArgSlots-instr.RetSlots)*8)
	*depth += instr.RetSlots - instr.ArgSlots
	return nil
}

func emitCAddress(e *x64.Emitter, name string, patches *[]x64obj.CallPatch) error {
	if !tobj.ValidCLinkName(name) {
		return fmt.Errorf("invalid C address symbol %q", name)
	}
	if e.Freestanding {
		*patches = append(*patches, x64obj.CallPatch{
			At: e.LeaRaxRipDisp(), Name: name, Kind: x64obj.PatchCAddrRel32,
		})
		e.PushRax()
		return nil
	}
	// The linker resolves this load to a GOT entry, or relaxes it to LEA for
	// a local non-preemptible definition.
	e.Emit(0x48, 0x8b, 0x05, 0, 0, 0, 0)
	*patches = append(*patches, x64obj.CallPatch{
		At: len(e.Buf) - 4, Name: name, Kind: x64obj.PatchCGOTDisp32,
	})
	e.PushRax()
	return nil
}

func cRegisterOffset(loc x64abi.ABILocation, i int) int {
	if len(loc.RegisterOffsets) != 0 {
		return loc.RegisterOffsets[i]
	}
	return 0
}

func cLoadRegisters(e *x64.Emitter, loc x64abi.ABILocation, at int) {
	for i, reg := range loc.Registers {
		offset := at + cRegisterOffset(loc, i)
		if xmm, ok := strings.CutPrefix(reg, "xmm"); ok {
			cXMM(e, xmm[0]-'0', cRegSP, offset, false)
		} else {
			size := 8
			if len(loc.Classes) == 0 && loc.SizeBytes < 8 {
				size = loc.SizeBytes
			}
			cLoad(e, cGPRegisters[reg], cRegSP, offset, size, loc.Extension == x64abi.ABIExtendSign)
		}
	}
}

func cStoreRegisters(e *x64.Emitter, loc x64abi.ABILocation, at int) {
	for i, reg := range loc.Registers {
		offset := at + cRegisterOffset(loc, i)
		if xmm, ok := strings.CutPrefix(reg, "xmm"); ok {
			cXMM(e, xmm[0]-'0', cRegSP, offset, true)
		} else {
			cStore(e, cGPRegisters[reg], cRegSP, offset, 8)
		}
	}
}

func cZero(e *x64.Emitter, at, size int) {
	if size != 0 {
		e.XorEaxEax()
	}
	for off := 0; off < size; off += 8 {
		cStore(e, cRegAX, cRegSP, at+off, 8)
	}
}

func cAdjustStack(e *x64.Emitter, add int) {
	if add > 0 {
		e.AddRspImm32(int32(add))
	} else if add < 0 {
		e.SubRspImm32(int32(-add))
	}
}

func cLoadLeaf(e *x64.Emitter, base byte, at int, leaf ir.CLeaf) {
	signed := false
	switch leaf.Type {
	case "i8", "i16", "i32", "isize", "c_int", "c_long":
		signed = true
	}
	cLoad(e, cRegAX, base, at, leaf.Size, signed)
	if leaf.Type == "bool" {
		e.TestEaxEax()
		e.Emit(0x0f, 0x95, 0xc0) // setne al
	}
}

func cLoad(e *x64.Emitter, reg, base byte, at, size int, signed bool) {
	switch size {
	case 1, 2:
		opcode := byte(0xb6 + size - 1)
		if signed {
			opcode += 8
		}
		cMem(e, reg, base, at, 0, signed, 0x0f, opcode)
	case 4:
		if signed {
			cMem(e, reg, base, at, 0, true, 0x63)
		} else {
			cMem(e, reg, base, at, 0, false, 0x8b)
		}
	case 8:
		cMem(e, reg, base, at, 0, true, 0x8b)
	}
}

func cStore(e *x64.Emitter, reg, base byte, at, size int) {
	switch size {
	case 1:
		cMem(e, reg, base, at, 0, false, 0x88)
	case 2:
		cMem(e, reg, base, at, 0x66, false, 0x89)
	default:
		cMem(e, reg, base, at, 0, size == 8, 0x89)
	}
}

func cLEA(e *x64.Emitter, reg, base byte, at int) {
	cMem(e, reg, base, at, 0, true, 0x8d)
}

func cXMM(e *x64.Emitter, reg, base byte, at int, store bool) {
	if store {
		cMem(e, reg, base, at, 0x66, false, 0x0f, 0xd6)
	} else {
		cMem(e, reg, base, at, 0xf3, false, 0x0f, 0x7e)
	}
}

func cMem(
	e *x64.Emitter, reg, base byte, at int, prefix byte, wide bool, opcode ...byte,
) {
	if prefix != 0 {
		e.Emit(prefix)
	}
	rex := byte(0x40) | (reg>>3)<<2 | (base >> 3)
	if wide {
		rex |= 8
	}
	if rex != 0x40 || opcode[0] == 0x88 && reg >= 4 {
		e.Emit(rex)
	}
	e.Emit(opcode...)
	e.Emit(0x80 | (reg&7)<<3 | base&7)
	if base&7 == 4 {
		e.Emit(0x24) // Scale 1, no index, base RSP or R12.
	}
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(at))
}
