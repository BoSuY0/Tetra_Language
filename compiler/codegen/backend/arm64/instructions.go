package arm64

import (
	"fmt"

	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
)

func (f *frame) instruction(op *machine.NativeInstruction) error {
	i := op.Encoding
	emitError := func(reason string) error {
		return fmt.Errorf("%s: %s (IR %d)", frontend.FormatPos(i.Pos), reason, i.Kind)
	}
	if op.TailSelf || i.HasMemoryRawBounds || i.RequiresMemDomain || i.RequiresPrivacyContext ||
		i.HasGuardedConsumeTransportV2 {
		return emitError("protected runtime operation is unsupported")
	}
	if s, ok := ir.LegacyIntegerOperation(i.Kind); ok {
		return f.scalar(op, s)
	}
	switch i.Kind {
	case ir.IRLabel:
	case ir.IRConstI32, ir.IRConstU32, ir.IRConstI64:
		if _, imm := f.homes.Immediates[op.Defs[0]]; imm {
			return nil
		}
		bits := i.Imm64
		if i.Kind == ir.IRConstI32 {
			bits = uint64(uint32(i.Imm))
		}
		f.p.constant(t0, bits)
		f.put(op.Defs[0], t0)
	case ir.IRScalar:
		info, err := ir.DecodeScalar(i)
		if err != nil {
			return err
		}
		return f.scalar(op, info)
	case ir.IRI64FromI32, ir.IRI64FromU32:
		kind := scalar.I32
		if i.Kind == ir.IRI64FromU32 {
			kind = scalar.U32
		}
		return f.scalar(op, ir.ScalarInstructionInfo{Op: ir.ScalarCast, Kind: kind, Other: scalar.I64})
	case ir.IRLoadLocal, ir.IRStoreLocal, ir.IRLocalAddr:
		if i.Local < 0 || i.Local >= f.body.Body.LocalSlots {
			return emitError("local slot out of range")
		}
		slot := f.local + i.Local*8
		switch i.Kind {
		case ir.IRLoadLocal:
			f.p.loadStore(true, 8, t0, sp, slot)
			f.put(op.Defs[0], t0)
		case ir.IRStoreLocal:
			f.read(op.Uses[0], t0)
			f.p.loadStore(false, 8, t0, sp, slot)
		default:
			f.p.addImmediate(t0, sp, slot)
			f.put(op.Defs[0], t0)
		}
	case ir.IRLoadGlobal, ir.IRStoreGlobal:
		if i.Local < 0 || i.Local >= f.p.globalSlots {
			return emitError("global slot out of range")
		}
		f.p.address(t1, uint32(i.Local*8), true)
		if i.Kind == ir.IRLoadGlobal {
			f.p.loadStore(true, 8, t0, t1, 0)
			f.put(op.Defs[0], t0)
		} else {
			f.read(op.Uses[0], t0)
			f.p.loadStore(false, 8, t0, t1, 0)
		}
	case ir.IRStrLit:
		if err := f.literal(op); err != nil {
			return err
		}
	case ir.IRWrite:
		f.read(op.Uses[0], 1)
		f.read(op.Uses[1], 2)
		f.p.constant(0, 1)
		return f.p.write()
	case ir.IRCall:
		f.call(op)
	case ir.IRCapIO, ir.IRCapMem:
		// Semantics checks the capability; the lowered value carries no address.
		f.put(op.Defs[0], xzr)
	case ir.IRPtrAdd:
		f.read(op.Uses[0], t0)
		f.read(op.Uses[1], t1)
		f.p.emit(0x8b000000 | t1<<16 | t0<<5 | t0)
		f.put(op.Defs[0], t0)
	case ir.IRMmioReadI32, ir.IRMmioWriteI32:
		if f.p.config.Target != "aarch64-freestanding" {
			return emitError("MMIO needs a freestanding target")
		}
		f.p.emit(0xd5033fbf) // dmb sy
		f.memoryIO(op, 4, i.Kind == ir.IRMmioReadI32)
		f.p.emit(0xd5033fbf)
	case ir.IRMemReadI32, ir.IRMemReadU8, ir.IRMemReadPtr:
		width := map[ir.IRInstrKind]int{ir.IRMemReadI32: 4, ir.IRMemReadU8: 1, ir.IRMemReadPtr: 8}
		f.memoryIO(op, width[i.Kind], true)
	case ir.IRMemWriteI32, ir.IRMemWriteU8, ir.IRMemWritePtr, ir.IRMemWriteArchPtr:
		width := map[ir.IRInstrKind]int{
			ir.IRMemWriteI32: 4, ir.IRMemWriteU8: 1, ir.IRMemWritePtr: 8, ir.IRMemWriteArchPtr: 8,
		}
		f.memoryIO(op, width[i.Kind], false)
	case ir.IRRawLoad, ir.IRRawStore:
		return f.rawAccess(op)
	case ir.IRColumnVectorPrefix:
		return f.columnVectorPrefix(op)
	case ir.IRVectorBinary:
		return f.vectorBinary(op)
	case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked, ir.IRIndexStoreI32:
		return f.indexAccess(op, 4)
	case ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked, ir.IRIndexStoreU8:
		return f.indexAccess(op, 1)
	case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked, ir.IRIndexStoreU16:
		return f.indexAccess(op, 2)
	case ir.IRInlineAssembly:
		return f.assembly(op)
	case ir.IRDeviceOperation:
		return f.device(op)
	default:
		return emitError("instruction is unsupported by the ARM64 backend")
	}
	return nil
}

func (f *frame) literal(op *machine.NativeInstruction) error {
	i := op.Encoding
	blob := &f.p.output.RData
	blobs := f.p.rdataBlobs
	key := i.BlobKey()
	writable := i.BlobStorage == ir.IRBlobStorageMutableV1
	if writable {
		blob, blobs = &f.p.output.Data, f.p.dataBlobs
	} else if i.BlobStorage != ir.IRBlobStorageImmutableV1 {
		return fmt.Errorf("unknown ARM64 data storage kind %d", i.BlobStorage)
	}
	offset, exists := blobs[key]
	if !exists {
		offset = uint32(len(*blob))
		blobs[key] = offset
		*blob = append(*blob, i.Str...)
		if len(i.Str) == 0 {
			*blob = append(*blob, 0)
		}
	}
	f.p.address(t0, offset, writable)
	f.put(op.Defs[0], t0)
	f.p.constant(t0, uint64(len(i.Str)))
	f.put(op.Defs[1], t0)
	return nil
}

func (f *frame) memoryIO(op *machine.NativeInstruction, width int, read bool) {
	f.read(op.Uses[0], t0)
	if read {
		f.p.loadStore(true, width, t1, t0, 0)
		f.put(op.Defs[0], t1)
	} else {
		f.read(op.Uses[1], t1)
		f.p.loadStore(false, width, t1, t0, 0)
		if len(op.Defs) != 0 {
			f.put(op.Defs[0], xzr)
		}
	}
}

func (f *frame) rawAccess(op *machine.NativeInstruction) error {
	width, offset, signed, err := ir.DecodeRawAccess(*op.Encoding)
	if err != nil {
		return err
	}
	if op.Encoding.Volatile {
		f.p.emit(0xd5033fbf) // dmb sy
	}
	f.read(op.Uses[0], t0)
	if offset != 0 {
		f.p.constant(t2, uint64(offset))
		f.p.emit(0x8b000000 | t2<<16 | t0<<5 | t0)
	}
	if op.Encoding.Kind == ir.IRRawStore {
		f.read(op.Uses[1], t1)
		f.p.loadStore(false, int(width), t1, t0, 0)
	} else {
		f.p.loadStore(true, int(width), t1, t0, 0)
		if signed {
			f.p.narrow(t1, int(width)*8, true)
		}
		f.put(op.Defs[0], t1)
	}
	if op.Encoding.Volatile {
		f.p.emit(0xd5033fbf)
	}
	return nil
}

func (f *frame) indexAccess(op *machine.NativeInstruction, width int) error {
	unchecked := false
	switch op.Encoding.Kind {
	case ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		unchecked = true
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		unchecked = op.Encoding.BoundsProven
	}
	if unchecked && op.Encoding.ProofID == "" {
		return fmt.Errorf("ARM64 index access is missing its bounds proof")
	}
	f.read(op.Uses[0], t0)
	f.read(op.Uses[2], t2)
	if !unchecked {
		f.read(op.Uses[1], t1)
		f.p.compare(t2, t1, 0)
		f.p.emit(0x54000000 | 2<<5 | 3) // b.lo +8 (unsigned index below length)
		f.p.emit(0xd4200000)            // brk #0
	}
	shift := uint32(width / 2)
	f.p.emit(0x8b204000 | t2<<16 | shift<<10 | t0<<5 | t0) // add x9, x9, w11, uxtw #shift
	if len(op.Defs) == 0 {
		f.read(op.Uses[3], t1)
		f.p.loadStore(false, width, t1, t0, 0)
	} else {
		f.p.loadStore(true, width, t1, t0, 0)
		f.put(op.Defs[0], t1)
	}
	return nil
}

func (f *frame) device(op *machine.NativeInstruction) error {
	switch ir.DeviceOp(op.Encoding.Imm64) {
	case ir.DeviceVolatileRead, ir.DeviceVolatileWrite:
		width := int(op.Encoding.Imm)
		if width != 1 && width != 2 && width != 4 && width != 8 {
			return fmt.Errorf("invalid ARM64 volatile access width %d", width)
		}
		f.memoryIO(op, width, ir.DeviceOp(op.Encoding.Imm64) == ir.DeviceVolatileRead)
	case ir.DeviceFenceRead:
		f.p.emit(0xd50339bf) // dmb ishld
	case ir.DeviceFenceWrite:
		f.p.emit(0xd5033abf) // dmb ishst
	case ir.DeviceFenceFull:
		f.p.emit(0xd5033bbf) // dmb ish
	case ir.DeviceFenceCompiler:
	case ir.DeviceRelax:
		f.p.emit(0xd503203f) // yield
	default:
		return fmt.Errorf("ARM64 does not support x86 port I/O")
	}
	return nil
}
