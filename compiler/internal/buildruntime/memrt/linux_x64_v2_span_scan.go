package memrt

import "tetra_language/compiler/internal/backend/x64"

// spanRecordScanGroupRecords is how many block records one unrolled scan
// step ORs together before it tests for an occupied record. Sixteen records
// span 128 bytes, the largest group whose record offsets all fit a signed
// 8-bit displacement from the group base.
const (
	spanRecordScanGroupRecords = 16
	spanRecordScanGroupBytes   = spanRecordScanGroupRecords *
		linuxX64MemorySpanBlockRecordBytes
)

// emitSpanOtherRecordsOccupiedScan proves that every block record of a span
// except the current one is FREE before the span is decommitted, so freeing
// one block can never revoke resident pages under a live neighbor. It reads
// the state dword of each record in [table, current) and in
// (current, table+count*records), sixteen records per step, and returns the
// jumps it takes as soon as any state is nonzero. It falls through only when
// every other record is FREE.
//
// The three locals hold the validated block table, the current record and
// the block count; the current record must lie inside the table. It clobbers
// rax, rcx, rdx, rsi and rdi.
func emitSpanOtherRecordsOccupiedScan(
	e *x64.Emitter,
	tableLocal int32,
	recordLocal int32,
	countLocal int32,
) []int {
	occupied := make([]int, 0, 4)
	e.MovRaxFromRbpDisp(tableLocal)
	e.MovRsiRax()
	emitWorkerMovRdxFromRbpDisp(e, recordLocal)
	occupied = append(occupied, emitSpanRecordRangeOccupiedScan(e)...)

	e.MovRaxFromRbpDisp(recordLocal)
	e.AddRaxImm32(linuxX64MemorySpanBlockRecordBytes)
	e.MovRsiRax()
	e.MovRaxFromRbpDisp(countLocal)
	e.ShlRaxImm8(linuxX64MemorySpanBlockRecordShift)
	emitWorkerMovRdxFromRbpDisp(e, tableLocal)
	e.AddRaxRdx()
	e.MovRdxRax()
	occupied = append(occupied, emitSpanRecordRangeOccupiedScan(e)...)
	return occupied
}

// emitSpanRecordRangeOccupiedScan ORs the state dword of every block record
// in [rsi, rdx) into ecx and returns the jumps taken when the result is
// nonzero. Both bounds are record aligned and rsi <= rdx. Whole groups are
// tested after each step; the remainder is ORed one record at a time and
// tested once.
func emitSpanRecordRangeOccupiedScan(e *x64.Emitter) []int {
	e.Emit(0x31, 0xc9)       // xor ecx, ecx
	e.Emit(0x48, 0x89, 0xd7) // mov rdi, rdx
	e.Emit(0x48, 0x29, 0xf7) // sub rdi, rsi
	// and rdi, -128: whole groups only, sign-extended imm8.
	e.Emit(0x48, 0x83, 0xe7, 0x80)
	e.Emit(0x48, 0x01, 0xf7) // add rdi, rsi: end of the whole groups

	groupAt := len(e.Buf)
	e.Emit(0x48, 0x39, 0xfe) // cmp rsi, rdi
	remainderAt := e.JaeRel32()
	e.Emit(0x0b, 0x0e) // or ecx, dword [rsi]
	for record := 1; record < spanRecordScanGroupRecords; record++ {
		// or ecx, dword [rsi+disp8]
		e.Emit(0x0b, 0x4e, byte(record*linuxX64MemorySpanBlockRecordBytes))
	}
	e.Emit(0x85, 0xc9) // test ecx, ecx
	occupied := []int{e.JnzRel32()}
	e.Emit(0x48, 0x81, 0xc6) // add rsi, imm32
	emitWorkerUint32(e, spanRecordScanGroupBytes)
	patchMemoryRuntimeJump(e, e.JmpRel32(), groupAt)

	patchMemoryRuntimeJump(e, remainderAt, len(e.Buf))
	recordAt := len(e.Buf)
	e.Emit(0x48, 0x39, 0xd6) // cmp rsi, rdx
	doneAt := e.JaeRel32()
	e.Emit(0x0b, 0x0e) // or ecx, dword [rsi]
	// add rsi, imm8
	e.Emit(0x48, 0x83, 0xc6, byte(linuxX64MemorySpanBlockRecordBytes))
	patchMemoryRuntimeJump(e, e.JmpRel32(), recordAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	e.Emit(0x85, 0xc9) // test ecx, ecx
	return append(occupied, e.JnzRel32())
}
