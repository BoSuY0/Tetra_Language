package command

const memoryPositiveSource = `
import lib.core.memory as memory

func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let src_allocator: raw.Allocator = core.memrt_allocator(mem)
        let src_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 4, alignment: 16),
            src_allocator,
            mem
        )
        let dst_allocator: raw.Allocator = core.memrt_allocator(mem)
        let dst_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 4, alignment: 16),
            dst_allocator,
            mem
        )
        let dst: ptr = core.borrow_raw(dst_allocation)
        let clear_status: Int = memory.memset_raw_u8(dst_allocation, 0, 4, mem)
        let seed_status: Int = memory.memset_raw_u8(src_allocation, 42, 4, mem)
        let copy_status: Int = memory.memcpy_raw_u8(
            dst_allocation,
            src_allocation,
            4,
            mem
        )
        let value: Int = core.load_u8(dst, mem)
        let result: raw.FreeResult = core.free_raw(dst_allocation, mem)
        match result:
        case raw.FreeResult.freed:
            return clear_status + seed_status + copy_status + value - 42
        case raw.FreeResult.rejected(returned, error):
            drop(returned)
            return 2
    return 1

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const memoryStressSource = `
import lib.core.memory as memory

func stress(
    src_allocation: borrow raw.Allocation,
    dst_allocation: borrow raw.Allocation,
    mem: cap.mem
) -> Int
uses mem:
    unsafe:
        let dst: ptr = core.borrow_raw(dst_allocation)
        var i: Int = 0
        while i < 32:
            let seed_status: Int = memory.memset_raw_u8(src_allocation, 7, 64, mem)
            let clear_status: Int = memory.memset_raw_u8(dst_allocation, 0, 64, mem)
            let copy_status: Int = memory.memcpy_raw_u8(
                dst_allocation,
                src_allocation,
                64,
                mem
            )
            if seed_status != 0:
                return 1
            if clear_status != 0:
                return 1
            if copy_status != 0:
                return 1
            let p: ptr = core.ptr_add(dst, i, mem)
            if core.load_u8(p, mem) != 7:
                return 1
            i = i + 1
        return 0
    return 1

func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let src_allocator: raw.Allocator = core.memrt_allocator(mem)
        let src_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 64, alignment: 16),
            src_allocator,
            mem
        )
        let dst_allocator: raw.Allocator = core.memrt_allocator(mem)
        let dst_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 64, alignment: 16),
            dst_allocator,
            mem
        )
        return stress(src_allocation, dst_allocation, mem)
    return 1

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const memoryFuzzSource = `
import lib.core.memory as memory

func fuzz(
    src_allocation: borrow raw.Allocation,
    dst_allocation: borrow raw.Allocation,
    mem: cap.mem
) -> Int
uses mem:
    unsafe:
        let dst: ptr = core.borrow_raw(dst_allocation)
        var n: Int = 1
        while n < 33:
            let seed_status: Int = memory.memset_raw_u8(src_allocation, 17, n, mem)
            let clear_status: Int = memory.memset_raw_u8(dst_allocation, 0, 64, mem)
            let copy_status: Int = memory.memcpy_raw_u8(
                dst_allocation,
                src_allocation,
                n,
                mem
            )
            if seed_status != 0:
                return 1
            if clear_status != 0:
                return 1
            if copy_status != 0:
                return 1
            if core.load_u8(dst, mem) != 17:
                return 1
            let last: ptr = core.ptr_add(dst, n - 1, mem)
            if core.load_u8(last, mem) != 17:
                return 1
            let sentinel: ptr = core.ptr_add(dst, n, mem)
            if core.load_u8(sentinel, mem) != 0:
                return 1
            n = n + 1
        return 0
    return 1

func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let src_allocator: raw.Allocator = core.memrt_allocator(mem)
        let src_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 64, alignment: 16),
            src_allocator,
            mem
        )
        let dst_allocator: raw.Allocator = core.memrt_allocator(mem)
        let dst_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 64, alignment: 16),
            dst_allocator,
            mem
        )
        return fuzz(src_allocation, dst_allocation, mem)
    return 1

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const allocInvalidSizeSource = `
func reject(bytes: Int, mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: bytes, alignment: 16),
            allocator,
            mem
        )
        drop(allocation)
        return 71

func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        return catch reject(0, mem):
        case raw.AllocateError.invalid_layout:
            2
        case raw.AllocateError.resource_exhausted:
            72
        case raw.AllocateError.os_error(detail):
            detail
    return 73
`

const sliceBoundsSource = `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[2] = 1
    return 0
`

const rawPtrAddNegativeSource = `
func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 4, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 0 - 1, mem)
        let _: UInt8 = core.store_u8(q, 7, mem)
        return 0
    return 0

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const rawPtrAddUpperSource = `
func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 16, mem)
        let _: UInt8 = core.store_u8(q, 7, mem)
        return 0
    return 0

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const rawI32WidthSource = `
func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 13, mem)
        let _: Int = core.load_i32(q, mem)
        return 0
    return 0

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const rawPtrWidthSource = `
func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 9, mem)
        let null: ptr = 0
        let _: ptr = core.store_ptr(q, null, mem)
        return 0
    return 0

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const rawStoreI32WidthSource = `
func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 13, mem)
        let _: Int = core.store_i32(q, 123, mem)
        return 0
    return 0

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const rawLoadPtrWidthSource = `
func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 9, mem)
        let _: ptr = core.load_ptr(q, mem)
        return 0
    return 0

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`

const rawPointerBoundsMetadataSource = `
func external(raw: ptr, n: Int) -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let q: ptr = core.ptr_add(raw, 0 - 1, mem)
        let xs: []u8 = core.raw_slice_u8_from_parts(q, n, mem)
        return xs.len
    return 0

func derived() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 24, alignment: 16),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let q: ptr = core.ptr_add(p, 8, mem)
        let _: UInt8 = core.store_u8(q, 7, mem)
        let value: UInt8 = core.load_u8(q, mem)
        return value
    return 0

func negative() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let base: ptr = core.borrow_raw(allocation)
        let neg: ptr = core.ptr_add(base, 0 - 1, mem)
        return 0
    return 0

func upper() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let base: ptr = core.borrow_raw(allocation)
        let limit: ptr = core.ptr_add(base, 16, mem)
        return 0
    return 0

func load_i32_width() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let base: ptr = core.borrow_raw(allocation)
        let address: ptr = core.ptr_add(base, 13, mem)
        return core.load_i32(address, mem)
    return 0

func store_ptr_width() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let base: ptr = core.borrow_raw(allocation)
        let address: ptr = core.ptr_add(base, 9, mem)
        let null: ptr = 0
        let _: ptr = core.store_ptr(address, null, mem)
        return 0
    return 0

func store_i32_width() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let base: ptr = core.borrow_raw(allocation)
        let address: ptr = core.ptr_add(base, 13, mem)
        return core.store_i32(address, 123, mem)
    return 0

func load_ptr_width() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let base: ptr = core.borrow_raw(allocation)
        let address: ptr = core.ptr_add(base, 9, mem)
        let _: ptr = core.load_ptr(address, mem)
        return 0
    return 0

func raw_slices() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let raw_slice_base: ptr = core.__alloc_bytes_internal(16)
        let raw_slice_view: []u8 = core.raw_slice_u8_from_parts(raw_slice_base, 8, mem)
        let raw_slice_negative: []u8 = core.raw_slice_u8_from_parts(
            raw_slice_base,
            0 - 1,
            mem
        )
        let raw_slice_overflow: []i32 = core.raw_slice_i32_from_parts(
            raw_slice_base,
            536870912,
            mem
        )
        return raw_slice_view.len +
            raw_slice_negative.len + raw_slice_overflow.len
    return 0

func main() -> Int:
    return 0
`

const allocationLengthContractReportSource = `
func main() -> Int
uses alloc, mem:
    var make_zero: []u8 = make_u8(0)
    var make_negative: []u16 = make_u16(0 - 1)
    var make_overflow: []i32 = make_i32(536870912)
    return make_zero.len + make_negative.len + make_overflow.len
`

const rawSliceNegativeLengthSource = `
func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = 0
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 0 - 1, mem)
        return xs.len + 98
    return 0
`

const rawSliceI32LengthOverflowSource = `
func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = 0
        let xs: []i32 = core.raw_slice_i32_from_parts(p, 536870912, mem)
        return xs.len + 98
    return 0
`

const memoryNegativeLengthSource = `
import lib.core.memory as memory

func exercise() -> Int throws raw.AllocateError
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let src_allocator: raw.Allocator = core.memrt_allocator(mem)
        let src_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 4, alignment: 16),
            src_allocator,
            mem
        )
        let dst_allocator: raw.Allocator = core.memrt_allocator(mem)
        let dst_allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 4, alignment: 16),
            dst_allocator,
            mem
        )
        let memset_status: Int = memory.memset_raw_u8(
            dst_allocation,
            0,
            0 - 1,
            mem
        )
        let memcpy_status: Int = memory.memcpy_raw_u8(
            dst_allocation,
            src_allocation,
            0 - 1,
            mem
        )
        return memset_status + memcpy_status - 2
    return 1

func main() -> Int
uses alloc, capability, mem:
    return catch exercise():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        detail
`
