package wasmcore

import "bytes"

const scopedBufferHeader = 8

// The private header records the original and final heap cursor. Verified
// code cannot address that header through a buffer. The drop also checks the
// cursor so a misplaced release cannot rewind over another allocation.
func emitScopedBufferAlloc(
	body *bytes.Buffer, heap uint32, ptr, size, previous, end, reserve int,
) {
	local := func(op byte, slot int) {
		body.WriteByte(op)
		WriteULEB(body, uint32(slot))
	}
	getHeap := func() {
		body.WriteByte(0x23)
		WriteULEB(body, heap)
	}
	local(0x21, size) // local.set
	emitWasmLocalNonNegativeCheck(body, size)
	local(0x20, size)
	WriteI32Const(body, 1<<31-1-scopedBufferHeader)
	body.WriteByte(0x4a) // i32.gt_s
	emitWasmTrapIf(body)
	getHeap()
	local(0x21, previous)
	local(0x20, size)
	WriteI32Const(body, scopedBufferHeader)
	body.WriteByte(0x6a) // i32.add
	local(0x21, reserve)
	emitHeapBumpAndGrow(body, heap, ptr, reserve, end)

	local(0x20, ptr)
	local(0x20, previous)
	body.Write([]byte{0x36, 2, 0}) // i32.store offset=0
	local(0x20, ptr)
	getHeap()
	body.Write([]byte{0x36, 2, 4}) // i32.store offset=4
	local(0x20, ptr)
	WriteI32Const(body, scopedBufferHeader)
	body.WriteByte(0x6a)
	local(0x22, ptr) // local.tee payload address
	WriteI32Const(body, 0)
	local(0x20, size)
	body.Write([]byte{0xfc, 0x0b, 0}) // memory.fill
	local(0x20, ptr)
}

func emitScopedBufferDrop(body *bytes.Buffer, heap uint32, ptr int) {
	WriteI32Const(body, scopedBufferHeader)
	body.WriteByte(0x6b) // i32.sub
	body.WriteByte(0x22) // local.tee header address
	WriteULEB(body, uint32(ptr))
	body.Write([]byte{0x28, 2, 4}) // i32.load offset=4
	body.WriteByte(0x23)           // global.get
	WriteULEB(body, heap)
	body.WriteByte(0x47) // i32.ne
	emitWasmTrapIf(body)
	body.WriteByte(0x20) // local.get
	WriteULEB(body, uint32(ptr))
	body.Write([]byte{0x28, 2, 0}) // i32.load offset=0
	body.WriteByte(0x24)           // global.set
	WriteULEB(body, heap)
}
