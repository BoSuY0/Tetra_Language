package wasm32_wasi

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/backend/wasmcore"
	"tetra_language/compiler/internal/ir"
)

const previewBridge = "__tetra_wasi_preview1"

const (
	previewArgsSizes = iota
	previewArgs
	previewEnvSizes
	previewEnv
	previewOpen
	previewRead
	previewClose
	previewClock
)

// The bridge never accepts a guest-supplied write address. The host writes to
// reserved memory after the static data and before the guest heap.
const (
	previewBufferBytes = 32 * 1024
	previewTableSize   = 2048
	previewScratchSize = 16 + previewBufferBytes + 4*previewTableSize
)

var previewImports = [...]struct{ name, params string }{
	previewArgsSizes: {"args_sizes_get", "\x7f\x7f"},
	previewArgs:      {"args_get", "\x7f\x7f"},
	previewEnvSizes:  {"environ_sizes_get", "\x7f\x7f"},
	previewEnv:       {"environ_get", "\x7f\x7f"},
	previewOpen:      {"path_open", "\x7f\x7f\x7f\x7f\x7f\x7e\x7e\x7f\x7f"},
	previewRead:      {"fd_read", "\x7f\x7f\x7f\x7f"},
	previewClose:     {"fd_close", "\x7f"},
	previewClock:     {"clock_time_get", "\x7f\x7e\x7f"},
}

func needsPreviewBridge(funcs []Function) bool {
	for _, fn := range funcs {
		for _, op := range fn.Instrs {
			if op.Kind == ir.IRCall && op.Name == previewBridge {
				return true
			}
		}
	}
	return false
}

func previewMemory(end uint32) (address, heap uint32, err error) {
	address, err = wasmcore.AlignHeapBase(end)
	if err != nil || address > ^uint32(0)-previewScratchSize {
		return 0, 0, fmt.Errorf("WASI preview 1 scratch exceeds the linear memory address space")
	}
	return address, address + previewScratchSize, nil
}

func compilePreviewBridge(base uint32, firstImport, writeImport uint32) []byte {
	b := previewBody{
		base: base, buffer: base + 16, table: base + 16 + previewBufferBytes,
		length: base + 8, firstImport: firstImport, writeImport: writeImport,
	}
	b.Write([]byte{1, 1, 0x7f}) // one i32 local for the host error code
	// Selector values match lib.sys.wasi. They are private to the guest library.
	b.operation(0, func() { b.processStrings(previewArgsSizes, previewArgs) })
	b.operation(1, func() { b.processStrings(previewEnvSizes, previewEnv) })
	b.operation(2, b.byteAt)
	b.operation(3, func() { b.open(false) })
	b.operation(4, func() { b.open(true) })
	b.operation(5, b.read)
	b.operation(6, b.write)
	b.operation(7, func() { b.local(1); b.host(previewClose); b.constant(0) })
	b.operation(8, b.clock)
	b.constant(-52) // ENOSYS
	b.WriteByte(0x0b)
	return b.Bytes()
}

type previewBody struct {
	bytes.Buffer
	base, buffer, table, length uint32
	firstImport, writeImport    uint32
}

func (b *previewBody) constant(x int32) { wasmcore.WriteI32Const(&b.Buffer, x) }
func (b *previewBody) addr(x uint32)    { b.constant(int32(x)) }
func (b *previewBody) local(n byte)     { b.Write([]byte{0x20, n}) }
func (b *previewBody) load()            { b.Write([]byte{0x28, 0x02, 0x00}) }
func (b *previewBody) store()           { b.Write([]byte{0x36, 0x02, 0x00}) }

func (b *previewBody) operation(selector int32, emit func()) {
	b.local(0)
	b.constant(selector)
	b.Write([]byte{0x46, 0x04, 0x40}) // i32.eq, if void
	emit()
	b.Write([]byte{0x0f, 0x0b}) // return result, end if
}

// reject consumes the condition and returns a negative WASI errno if it is true.
func (b *previewBody) reject(errno int32) {
	b.Write([]byte{0x04, 0x40})
	b.constant(-errno)
	b.Write([]byte{0x0f, 0x0b})
}

func (b *previewBody) host(which uint32) { b.call(b.firstImport + which) }

func (b *previewBody) call(index uint32) {
	b.WriteByte(0x10)
	wasmcore.WriteULEB(&b.Buffer, index)
	b.Write([]byte{0x22, 5, 0x04, 0x40}) // local.tee errno, if void
	b.constant(0)
	b.local(5)
	b.Write([]byte{0x6b, 0x0f, 0x0b}) // -errno, return, end if
}

func (b *previewBody) greaterThan(limit uint32) {
	b.addr(limit)
	b.WriteByte(0x4b) // i32.gt_u
}

func (b *previewBody) clearLength() {
	b.addr(b.length)
	b.constant(0)
	b.store()
}

// publishLength leaves the published byte count as the operation result.
func (b *previewBody) publishLength(emit func()) {
	b.addr(b.length)
	emit()
	b.store()
	b.addr(b.length)
	b.load()
}

func (b *previewBody) processStrings(sizes, get uint32) {
	b.clearLength()
	b.addr(b.base)
	b.addr(b.base + 4)
	b.host(sizes)
	b.addr(b.base)
	b.load()
	b.greaterThan(previewTableSize)
	b.reject(42) // ENOBUFS
	b.addr(b.base + 4)
	b.load()
	b.greaterThan(previewBufferBytes)
	b.reject(42)
	b.addr(b.table)
	b.addr(b.buffer)
	b.host(get)
	b.publishLength(func() { b.addr(b.base + 4); b.load() })
}

func (b *previewBody) byteAt() {
	b.local(1)
	b.addr(b.length)
	b.load()
	b.WriteByte(0x4f) // i32.ge_u
	b.reject(21)      // EFAULT
	b.local(1)
	b.addr(b.buffer)
	b.Write([]byte{0x6a, 0x2d, 0x00, 0x00}) // i32.add, i32.load8_u
}

func (b *previewBody) checkTextRange() {
	b.local(3)
	b.WriteByte(0xad) // i64.extend_i32_u
	b.local(4)
	b.Write([]byte{0xad, 0x7c})                             // extend, i64.add
	b.Write([]byte{0x3f, 0x00, 0xad, 0x42, 16, 0x86, 0x56}) // memory bytes, i64.gt_u
	b.reject(21)
}

func (b *previewBody) open(write bool) {
	b.checkTextRange()
	b.local(1) // preopened directory descriptor
	b.constant(0)
	b.local(3)
	b.local(4)
	if write {
		b.constant(5)                  // O_CREAT | O_TRUNC
		b.Write([]byte{0x42, 0xc0, 0}) // FD_WRITE
	} else {
		b.constant(0)
		b.Write([]byte{0x42, 2}) // FD_READ
	}
	b.Write([]byte{0x42, 0}) // no inheriting rights
	b.constant(0)
	b.addr(b.base)
	b.host(previewOpen)
	b.addr(b.base)
	b.load()
}

func (b *previewBody) transfer(ptr, length func(), read bool) {
	b.addr(iovecAddr)
	ptr()
	b.store()
	b.addr(iovecAddr + 4)
	length()
	b.store()
	b.local(1) // file descriptor
	b.addr(iovecAddr)
	b.constant(1)
	b.addr(b.base)
	if read {
		b.host(previewRead)
	} else {
		b.call(b.writeImport)
	}
}

func (b *previewBody) read() {
	b.clearLength()
	b.local(2)
	b.greaterThan(previewBufferBytes)
	b.reject(42)
	b.transfer(func() { b.addr(b.buffer) }, func() { b.local(2) }, true)
	b.publishLength(func() { b.addr(b.base); b.load() })
}

func (b *previewBody) write() {
	b.checkTextRange()
	b.transfer(func() { b.local(3) }, func() { b.local(4) }, false)
	b.addr(b.base)
	b.load()
}

func (b *previewBody) clock() {
	b.clearLength()
	b.local(1)
	b.Write([]byte{0x42, 1}) // i64.const 1: nanosecond precision request
	b.addr(b.buffer)
	b.host(previewClock)
	b.publishLength(func() { b.constant(8) })
}
