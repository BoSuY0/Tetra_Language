package wasmcore

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/codegen/backend/wasmrdata"
	"tetra_language/compiler/ir/model"
)

const (
	PageSize      = 65536
	DataBase      = uint32(0x1000)
	wasmHeapAlign = 16
)

type DataLayout struct {
	rdata         []byte
	mutable       []byte
	rdataSeen     map[ir.BlobKey]uint32
	mutableSeen   map[ir.BlobKey]uint32
	reserveGrowth bool
}

func LayoutData(functions []Function, reserveGrowth bool) (*DataLayout, error) {
	d := &DataLayout{
		rdataSeen:     make(map[ir.BlobKey]uint32),
		mutableSeen:   make(map[ir.BlobKey]uint32),
		reserveGrowth: reserveGrowth,
	}
	for _, fn := range functions {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRStrLit {
				continue
			}
			if err := d.addString(instr); err != nil {
				return nil, fmt.Errorf(
					"wasm backend: function '%s' string/blob: %w",
					fn.Name,
					err,
				)
			}
		}
	}
	if uint64(DataBase)+uint64(len(d.rdata))+uint64(len(d.mutable)) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("wasm backend: static data exceeds addressable heap layout")
	}
	return d, nil
}

func (d *DataLayout) addString(instr ir.IRInstr) error {
	key := instr.BlobKey()
	var payload *[]byte
	var seen map[ir.BlobKey]uint32
	switch instr.BlobStorage {
	case ir.IRBlobStorageImmutableV1:
		payload = &d.rdata
		seen = d.rdataSeen
	case ir.IRBlobStorageMutableV1:
		payload = &d.mutable
		seen = d.mutableSeen
	default:
		return fmt.Errorf("invalid blob storage class %d", instr.BlobStorage)
	}
	if _, ok := seen[key]; ok {
		return nil
	}
	off := uint32(len(*payload))
	*payload = append(*payload, instr.Str...)
	if d.reserveGrowth {
		for len(*payload) < int(off)+StringSlotCapacity(len(instr.Str)) {
			*payload = append(*payload, 0)
		}
	}
	seen[key] = off
	return nil
}

func (d *DataLayout) address(instr ir.IRInstr) (uint32, error) {
	key := instr.BlobKey()
	switch instr.BlobStorage {
	case ir.IRBlobStorageImmutableV1:
		off, ok := d.rdataSeen[key]
		if !ok {
			return 0, fmt.Errorf("wasm backend: immutable blob was not collected")
		}
		return DataBase + off, nil
	case ir.IRBlobStorageMutableV1:
		off, ok := d.mutableSeen[key]
		if !ok {
			return 0, fmt.Errorf("wasm backend: mutable blob was not collected")
		}
		return d.mutableBase() + off, nil
	default:
		return 0, fmt.Errorf("wasm backend: invalid blob storage class %d", instr.BlobStorage)
	}
}

func (d *DataLayout) mutableBase() uint32 {
	return DataBase + uint32(len(d.rdata))
}

func (d *DataLayout) RDataInterval() wasmrdata.IntervalV1 {
	return wasmrdata.IntervalV1{Offset: DataBase, Bytes: uint32(len(d.rdata))}
}

func (d *DataLayout) segmentCount() uint32 {
	var count uint32
	if len(d.rdata) > 0 {
		count++
	}
	if len(d.mutable) > 0 {
		count++
	}
	return count
}

func StringSlotCapacity(length int) int {
	const growthSlack = 8
	const alignment = 8
	return (length + growthSlack + alignment - 1) &^ (alignment - 1)
}

func (d *DataLayout) End() uint32 {
	return DataBase + uint32(len(d.rdata)) + uint32(len(d.mutable))
}

func writeWasmActiveDataSegmentV1(sec *bytes.Buffer, offset uint32, payload []byte) {
	sec.WriteByte(0x00) // active segment for memidx 0
	sec.WriteByte(0x41) // i32.const
	WriteSLEB32(sec, int32(offset))
	sec.WriteByte(0x0b) // end expr
	WriteULEB(sec, uint32(len(payload)))
	sec.Write(payload)
}

func emitImmutableRDataStoreGuardV1(
	body *bytes.Buffer,
	data *DataLayout,
	addressLocal int,
	storeBytes uint32,
) error {
	lower, end, active, err := wasmrdata.GuardBoundsV1(
		data.RDataInterval(),
		storeBytes,
	)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	body.WriteByte(0x20) // local.get effective address
	WriteULEB(body, uint32(addressLocal))
	WriteI32Const(body, int32(lower))
	body.WriteByte(0x4f) // i32.ge_u
	body.WriteByte(0x20) // local.get effective address
	WriteULEB(body, uint32(addressLocal))
	WriteI32Const(body, int32(end))
	body.WriteByte(0x49) // i32.lt_u
	body.WriteByte(0x71) // i32.and
	body.WriteByte(0x04) // if
	body.WriteByte(0x40) // blocktype empty
	body.WriteByte(0x00) // unreachable
	body.WriteByte(0x0b) // end
	return nil
}

func wasmIndexStoreBytesV1(kind ir.IRInstrKind) uint32 {
	switch kind {
	case ir.IRIndexStoreI32:
		return 4
	case ir.IRIndexStoreU16:
		return 2
	default:
		return 1
	}
}

func AlignHeapBase(End uint32) (uint32, error) {
	const mask = wasmHeapAlign - 1
	if End > ^uint32(0)-mask {
		return 0, fmt.Errorf("wasm backend: static data exceeds addressable heap layout")
	}
	return (End + mask) &^ mask, nil
}

func MemoryPages(used uint32) uint32 {
	pages := (uint64(used) + uint64(PageSize) - 1) / uint64(PageSize)
	if pages == 0 {
		return 1
	}
	return uint32(pages)
}

// WriteSection adds the constant and mutable data segments to the module.
func (d *DataLayout) WriteSection(module *bytes.Buffer) {
	if d.segmentCount() == 0 {
		return
	}
	WriteSection(module, 11, func(section *bytes.Buffer) {
		WriteULEB(section, d.segmentCount())
		if len(d.rdata) > 0 {
			writeWasmActiveDataSegmentV1(section, DataBase, wasmrdata.PublishBeforeInstance(d.rdata))
		}
		if len(d.mutable) > 0 {
			writeWasmActiveDataSegmentV1(section, d.mutableBase(), d.mutable)
		}
	})
}
