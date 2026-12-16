// Shared by the bounded x64 telemetry checks and the real i386 runner.
// Each failing range is valid in bytes. A move must check *every* source
// and destination, while a zero in a packed integer array is ordinary data.
const range = (before, op, after = 'return 42') => `func main() -> Int uses alloc, mem:
    var src = core.collection_new<String>(2)
    var dst = core.collection_new<String>(2)
    src[0] = "first".copy()
    ${before}
    ${op}
    ${after}
`;
const move = 'core.collection_transfer(dst, 0, src, 0, 2)';
const fill = 'src[1] = "second".copy()';
export const emptySlots = [
  range('', 'core.collection_swap(src, 0, 1)'),
  range('', move),
  range(fill + '\n    dst[1] = "held".copy()', move),
  range(fill + '\n    dst[0] = "held".copy()', move),
];
export const filledSlots = [
  range(fill, move, 'return dst[0].len + dst[1].len - 11'),
  range('', 'core.collection_transfer(dst, 2, src, 2, 0)',
    'let view = core.string_borrow(src[0])\n    return view.len + src[0].len - 10'),
  `func main() -> Int uses alloc, mem:
    var a = core.make_i32(2)
    var b = core.make_i32(2)
    a[1] = 5
    core.collection_swap(a, 0, 1)
    core.collection_transfer(b, 0, a, 0, 2)
    return b[0] - 5 + b[1]
`,
];

export const returns = `func select(left: consume []u8, right: consume []u8, first: Bool) -> []u8:
    if first:
        return left
    return right

func pass(bytes: consume []u8) -> []u8 = bytes

func borrow_head(data: borrow []u8) -> borrow []u8:
    return data.prefix(3)

func snapshot(value: Int) -> fn(Int) -> Int:
    return fn(x: Int) -> Int:
        return x + value

func step(first: Bool) -> Int uses alloc, mem:
    var left = core.make_u8(16384)
    var right = core.make_u8(32768)
    left[0] = 21
    right[0] = 42
    let selected = select(left, right, first)
    let echo = pass(selected)
    let view = borrow_head(echo)
    let again: fn(borrow []u8) -> borrow []u8 = fn(xs: borrow []u8) -> borrow []u8:
        return xs.prefix(2)
    let narrow = again(view)
    let f = snapshot(narrow.len)
    if f(40) != 42 || view.len != 3:
        return 1
    if first:
        return narrow[0] - 21
    return narrow[0] - 42

func main() -> Int uses alloc, mem:
    for i in 0..<1024:
        if step(i % 2 == 0) != 0:
            return 2
    return 0
`;

export const boxes = `struct Pair:
    left: island
    tag: Int
    right: island

func send() -> []Pair uses alloc, mem, islands:
    unsafe:
        var boxes = core.collection_new<Pair>(2)
        for i in 0..<4:
            let a = core.island_new(65536)
            let b = core.island_new(65536)
            boxes[0] = Pair(left: a, tag: i, right: b)
        return boxes

func main() -> Int uses alloc, mem, islands:
    unsafe:
        for i in 0..<128:
            var boxes = send()
            let pair = boxes[0]
            let data = core.island_make_u8(pair.left, 8)
            if data.len != 8 || pair.tag != 3:
                return 1
            boxes[0] = Pair(left: pair.right, tag: pair.tag, right: pair.left)
            let next = boxes[0]
            drop(next.right)
        return 0
`;

// Borrowed arguments survive argument evaluation, including a failing try.
// A borrowed return also keeps its temporary alive until the final read.
export const temporary = `struct Packet:
    body: []u8?
struct Note:
    label: String
enum Failure:
    case invalid(String)

func bytes() -> Packet uses alloc, mem:
    return Packet(body: core.make_u8(128))

func note() -> Note? uses alloc, mem:
    return Note(label: "body".copy())

func parse(fail: Bool) -> String throws Failure uses alloc, mem:
    if fail:
        throw Failure.invalid("bad".copy())
    return "ok".copy()

func add(left: borrow String, right: borrow String) -> Int:
    return left.len + right.len

func pair(fail: Bool) -> Int throws Failure uses alloc, mem:
    let result = add("x".copy(), try parse(fail))
    return result

func forward(fail: Bool) -> Int throws Failure uses alloc, mem:
    return try pair(fail)

func view(text: borrow String) -> borrow String:
    return text

func dispose(data: consume []u8) -> Bool uses mem:
    drop(data)
    return true

func main() -> Int uses alloc, mem:
    var i = 0
    while i < 2048:
        let score = catch forward(i % 2 == 0):
        case Failure.invalid(reason):
            reason.len
        if score != 3:
            return 1
        let text = view("kept".copy())
        let card = bytes()
        var value = note()
        value = note()
        value = none
        if let body = card.body:
            if body.len != 128 || text.len != 4:
                return 2
        else:
            return 3
        let buffer = core.make_u8(32768)
        let release = i % 2 == 0 && dispose(buffer)
        if release != (i % 2 == 0):
            return 4
        i += 1
    return 0
`;

// Check that the two process roots retain independent snapshots across
// updates. The immediate loan to a typed callback must not keep a window.
export const snapshots = `struct Box<T>:
    value: T

struct Slot:
    item: Box<[]u8>

enum Message:
    case none_yet
    case filled([]u8)

var slot: Slot
var sent: Message

func count(data: borrow []u8) -> Int:
    return data.len

func update(bytes: borrow []u8, read: fn(borrow []u8) -> Int) -> Int uses alloc, mem:
    slot.item = Box<[]u8>(value: bytes.window(1, 16384).copy())
    sent = Message.filled(bytes.window(0, 16384).copy())
    return read(bytes.window(1, 2).borrow())

func verify(value: borrow Message) -> Int:
    match value:
    case Message.filled(data):
        if data[0] != 7 || data[1] != 9:
            return 3
        return 0
    case Message.none_yet:
        return 4

func main() -> Int uses alloc, mem:
    var bytes = core.make_u8(16385)
    for i in 0..<2048:
        bytes[0] = 7
        bytes[1] = 9
        if update(bytes, count) != 2:
            return 1
        bytes[1] = 2
        if slot.item.value[0] != 9:
            return 2
        if verify(sent) != 0:
            return 3
    return 0
`;

// An element write preserves every view. A replacement ends loans of
// the old allocation, but a view slot can subsequently be initialized.
export const rebindViews = `struct Buffers:
    data: []u8
    other: []u8

func tail(xs: borrow []u8) -> borrow []u8:
    return xs.suffix(1)

func text(xs: borrow String) -> borrow String:
    return xs.window(1, 2).borrow()

func replace(xs: inout []u8) -> Int uses alloc, mem:
    xs = core.make_u8(8)
    return xs.len

func label(xs: inout String) -> Int uses alloc, mem:
    xs = "replaced".copy()
    return xs.len

func fill(xs: inout []u8) -> Int uses mem:
    xs[0] = 42
    return 0

func update(xs: inout []u8) -> Int uses mem:
    return fill(xs)

func renew(box: inout Buffers) -> Int uses alloc, mem:
    return replace(box.data)

func step(n: Int) -> Int uses alloc, mem:
    var data = core.make_u8(n + 2)
    var old = data.window(1, 1)
    update(old)
    let rest = tail(data)
    if rest.len != n + 1 || rest[0] != 42:
        return 1
    if replace(data) != 8:
        return 2
    old = data.prefix(2)
    update(data)
    if old.len != 2 || old[0] != 42:
        return 3
    var message = "before".copy()
    let view = text(message)
    if view.len != 2 || label(message) != 8:
        return 4
    var box = Buffers(data: core.make_u8(n), other: core.make_u8(3))
    let kept = box.other.prefix(1)
    if renew(box) != 8 || kept.len != 1 || box.data.len != 8:
        return 5
    data = core.make_u8(n)
    return data.len - n + message.len - 8

func main() -> Int uses alloc, mem:
    var i = 0
    while i < 1000:
        if step(1 + i % 31) != 0:
            return 1
        i += 1
    return 0
`;

// Each pass mutates two callback slots while retaining their previous
// values. Also transfer a temporary factory result through calls and match.
// This must stay bounded with real allocation, even without optimization.
export const rebinding = `var saved: fn(Int) -> Int = inc

enum Event:
    case add(fn(Int) -> Int)
    case missing

func inc(x: Int) -> Int:
    return x + 1

func install(n: Int) -> Int:
    saved = fn(x: Int) -> Int = n + x
    return 0

func pack(n: Int) -> Event:
    return Event.add(fn(x: Int) -> Int = x + n)

func apply(f: fn(Int) -> Int, n: Int) -> Int:
    return f(n)

func identity(f: fn(Int) -> Int) -> fn(Int) -> Int:
    return f

func make(n: Int) -> fn(Int) -> Int:
    let add: fn(Int) -> Int = fn(x: Int) -> Int = n + x
    if n == 0:
        return inc
    return add

func main() -> Int:
    var current: fn(Int) -> Int = inc
    var other: fn(Int) -> Int = inc
    var i = 2
    while i < 4098:
        let before = saved
        let prior = current
        install(i)
        let n = i
        current = fn(x: Int) -> Int = x + n
        if prior(2) != i + 1 || before(2) != i + 1:
            return 1
        if current(2) != i + 2 || saved(2) != i + 2:
            return 2
        let f = identity(make(i))
        other = make(i)
        make(i)
        if other(1) != f(1) || make(i)(41) != apply(make(i), 41):
            return 3
        match pack(i):
        case Event.missing:
            return 4
        case Event.add(cb):
            if cb(1) != i + 1:
                return 5
        i += 1
    return make(0)(1) - 2
`;

// Moves, ordinary and throwing returns, defers, and discarded temporaries.
export const destructors = `struct Guard:
    key: Int
    data: []u8

extension Guard:
    func drop(self: inout Guard) -> void:
        let storage = self.data
        drop(storage)
        trace = trace * 10 + self.key

    func inspect(self: borrow Guard) -> Int:
        return self.key

    func close(self: Guard) -> Int:
        return self.key

impl Guard: Drop

var trace: Int

func make(key: Int) -> Guard uses alloc, mem:
    return Guard(key: key, data: core.make_u8(8192))

func check(n: Int) -> Int throws Int:
    if n < 0:
        throw 7
    return n

func read(owner: borrow Guard) -> Int:
    return owner.key

func finish(owner: consume Guard, n: Int) -> Int:
    return owner.key + n

func run(n: Int) -> Int throws Int uses alloc, mem:
    defer:
        trace = trace * 10 + 3
    var first = make(1)
    let second = make(2)
    first = make(4)
    defer:
        trace = trace * 10 + 5
    if n < 2:
        let third = make(6)
        return finish((first), try check(n))
    let moved = first
    first = make(7)
    return read(first)

func main() -> Int uses alloc, mem:
    for i in 0..<512:
        trace = 0
        let n = i % 4 - 1
        let value = catch run(n):
        case _:
            7
        if n < 2:
            if trace != 146532:
                return 1
            if n < 0 && value != 7 || n >= 0 && value != n + 4:
                return 2
        else if trace != 153427 || value != 7:
            return 3
        trace = 0
        make(1)
        let second = read(make(2))
        if make(3).key != 3 || second != 2 || trace != 123:
            return 4
        let view = make(4).inspect()
        let held = make(5)
        let closed = held.close()
        var last = make(6)
        last.drop()
        if view != 4 || closed != 5 || trace != 123456:
            return 5
    return 0
`;

// Two field names and a local can denote a single allocation.
export const rotations = `func change(text: inout String, choose: Bool) -> Int uses alloc, mem:
    if choose:
        text = "heap".copy()
    else:
        text = "static"
    return text.len

func relay(text: inout String, choose: Bool) -> Int uses alloc, mem:
    return change(text, choose)

func append(text: inout String) -> Int uses alloc, mem:
    let before = text.copy()
    text = before + "!"
    return text.len

func step(n: Int) -> Int uses alloc, mem:
    var a = core.make_u8(n + 2)
    var b = core.make_u8(n + 3)
    var c = core.make_u8(n + 4)
    a[0] = 17
    b[0] = 31
    c[0] = 42
    let held = a
    a = b
    b = c
    c = held
    if a.len != n + 3 || b.len != n + 4 || c.len != n + 2:
        return 1
    if a[0] != 31 || b[0] != 42 || c[0] != 17:
        return 2
    var text = "begin"
    var other = "first".copy()
    let choose = n % 2 == 1
    let size = relay(text, choose)
    append(text)
    if text.len != size + 1:
        return 3
    text = text.window(0, 2)
    other = "literal"
    change(other, !choose)
    if text.len != 2 || other.len + size != 10:
        return 4
    relay(text, !choose)
    change(other, choose)
    return text.len + other.len - 10

func main() -> Int uses alloc, mem:
    var n = 0
    while n < 1000:
        if step(n) != 0:
            return 1
        n += 1
    return 0
`;

// A mutable index remains stable only until the vacant slots are filled.
// Returning one box transfers its leaves before the enclosing walk.
export const cells = `struct Box:
    bytes: []u8

enum Stop:
    case early

func pick(xs: consume []Box, first: Bool) -> Box uses mem:
    if first:
        return xs[0]
    let last = xs[2]
    return last

func sort(early: Bool, first: Bool) -> Int throws Stop uses alloc, mem:
    var xs = core.collection_new<Box>(3)
    var k = 0
    while k < 3:
        var bytes = core.make_u8(16384 + k)
        bytes[0] = 3 - k
        xs[k] = Box(bytes: bytes)
        if early:
            throw Stop.early
        k += 1
    var pass = 0
    while pass < 2:
        k = 1
        while k < 3:
            if xs[k - 1].bytes[0] > xs[k].bytes[0]:
                let old = xs[k]
                xs[k] = xs[k - 1]
                xs[k - 1] = old
            k += 1
        pass += 1
    let j = 0
    let held = xs[j]
    xs[j] = xs[j + 1]
    xs[j + 1] = held
    let got = pick(xs, first)
    if first:
        return got.bytes[0] - 2
    return got.bytes[0] - 3

func main() -> Int uses alloc, mem:
    var n = 0
    var sum = 0
    while n < 1000:
        sum = sum + catch sort(n % 4 == 0, n % 2 == 0):
            case Stop.early:
                1
        n += 1
    return sum - 250
`;

// The old field and the replacement must live independently on both
// paths. Test both orders of binding and both allocator size classes.
export const detach = `struct Box:
    data: []u8
    spare: []u8

func renew(box: inout Box) -> Int uses alloc, mem:
    box.data = core.make_u8(19)
    return 0

func forward(box: inout Box) -> Int uses alloc, mem:
    return renew(box)

func check(size: Int, change: Bool) -> Int uses alloc, mem:
    var source = core.make_u8(size)
    source[0] = 42
    var box = Box(data: source, spare: core.make_u8(9))
    let saved = box.data
    if change:
        forward(box)
        box.data[0] = 17
        let replacement = box.data
        renew(box)
        if replacement[0] != 17 || box.data.len != 19:
            return 1
    if saved.len != size || saved[0] != 42 || source[0] != 42:
        return 2
    return box.spare.len - 9

func main() -> Int uses alloc, mem:
    var i = 0
    while i < 600:
        if check(4, i % 2 == 0) != 0 || check(65536, i % 2 == 1) != 0:
            return 1
        i += 1
    return 0
`;

// The pointer travels through both outcome payloads before its enclosing
// scalar call returns. Recursive calls must preserve the outer allocation.
export const rawBytes = `struct ByteOwner:
    address: ptr

struct View:
    bytes: []u8

enum Failed:
    case data(ptr)

func create(n: Int, fail: Bool) -> ByteOwner throws Failed
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(n)
        if fail:
            throw Failed.data(p)
        return ByteOwner(address: p)

func forward(n: Int, fail: Bool) -> ByteOwner throws Failed
uses alloc, mem:
    return try create(n, fail)

func recover(n: Int, fail: Bool) -> ByteOwner
uses alloc, mem:
    unsafe:
        let owner: ByteOwner = catch forward(n, fail):
            case Failed.data(p):
                ByteOwner(address: p)
        return owner

func check(n: Int, depth: Int) -> Int
uses alloc, capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let first = recover(n, depth == 0)
        let _ = core.store_i32(first.address, depth + 1, mem)
        let last = core.ptr_add(first.address, n - 1, mem)
        let outer = View(bytes: core.raw_slice_u8_from_parts(last, 1, mem))
        core.store_u8(last, 42u8, mem)
        if depth > 0 && check(16, depth - 1) != 0:
            return 1
        if outer.bytes[0] != 42:
            return 2
        return core.load_i32(first.address, mem) - depth - 1

func main() -> Int uses alloc, capability, mem:
    var i = 0
    while i < 1100:
        if check(65536, i % 4) != 0:
            return 1
        i += 1
    return 0
`;

export const repeatedBytes = `func main() -> Int uses alloc, capability, mem:
    var i = 0
    while i < 1100:
        unsafe:
            let mem = core.cap_mem()
            let p: ptr = core.__alloc_bytes_internal(65536)
            let _ = core.store_i32(p, i, mem)
            if core.load_i32(p, mem) != i:
                return 1
        i += 1
    return 0
`;

// A pointer written to a global outlives the function that allocated it.
export const escapedBytes = `var saved: ptr

func make() -> Int uses alloc, capability, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        let _ = core.store_i32(p, 42, core.cap_mem())
        saved = p
    return 0

func later() -> Int uses alloc, capability, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(8)
        let _ = core.store_i32(p, 33, core.cap_mem())
        return core.load_i32(p, core.cap_mem()) - 33

func main() -> Int uses alloc, capability, mem:
    if make() != 0 || later() != 0:
        return 1
    unsafe:
        return core.load_i32(saved, core.cap_mem()) - 42
`;

// Reusing a frame slot for the descriptor must not bypass a range check.
export const invalidExtent = `func checked(n: Int) -> Int uses alloc, capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(16)
        let q = core.ptr_add(p, 4, mem)
        let window = core.raw_slice_i32_from_parts(q, n, mem)
        return window.len - n

func main() -> Int uses alloc, capability, mem:
    return checked(4)
`;

// An incomplete sum owns its earlier fields on a throw. On success only
// the private leaves need retirement, even with a nested borrowed field.
export const pending = `struct Payload:
    bytes: []u8

enum Fault:
    case stopped

enum Part:
    case bytes([]u8)
    case empty

enum Bundle:
    case joined([]u8, Part, []u8)
    case empty

func wrap(bytes: consume []u8, fail: Bool) -> Payload throws Fault:
    if fail:
        throw Fault.stopped
    return Payload(bytes: bytes)

func fill() -> []u8 uses alloc, mem:
    return core.make_u8(65536)

func lend(bytes: borrow []u8, fail: Bool) -> borrow []u8 throws Fault:
    if fail:
        throw Fault.stopped
    return bytes

func assign(fail: Bool) -> Int throws Fault uses alloc, mem:
    var item = Payload(bytes: core.make_u8(1))
    let bytes = fill()
    item = try wrap(bytes, fail)
    return item.bytes.len - 65536

func join(bytes: borrow []u8, fail: Bool) -> Int throws Fault uses alloc, mem:
    let together = Bundle.joined(fill(), Part.bytes(fill()), try lend(bytes, fail))
    return 0

func step(fail: Bool) -> Int uses alloc, mem:
    var data = core.make_u8(4)
    data[2] = 42
    let a = catch assign(fail):
        case _:
            1
    let b = catch join(data, fail):
        case _:
            1
    if data[2] != 42:
        return 1
    if fail:
        return a + b - 2
    return a + b

func main() -> Int uses alloc, mem:
    var i = 0
    while i < 800:
        if step(i % 2 == 1) != 0:
            return 1
        i += 1
    return 0
`;

// Preserve both the caller's data and the installed copy across replacement.
export const installed = `struct Box:
    data: []u8

func install(box: inout Box, data: []u8) -> Int:
    box.data = data
    return 0

func issue(box: inout Box, n: Int) -> Int uses alloc, mem:
    var value = core.make_u8(n)
    value[0] = 41
    if n > 1:
        install(box, value)
        box.data[0] = 42
        if value[0] != 42:
            return 1
    return 0

func main() -> Int uses alloc, mem:
    var i = 0
    var box = Box(data: core.make_u8(8))
    while i < 900:
        if issue(box, 65536) != 0 || issue(box, 1) != 0:
            return 1
        if box.data.len != 65536 || box.data[0] != 42:
            return 2
        i += 1
    return 0
`;

// The copy has its own storage. Its temporary receiver must also
// retire, but an input borrowed by the receiver must stay live.
export const asyncCopies = `async func duplicate(xs: borrow []u8) -> []u8
uses alloc, mem:
    return xs.copy()

async func main() -> Int
uses alloc, mem:
    var data = core.make_u8(65536)
    data[0] = 42
    for i in 0..<1100:
        var bytes = (await duplicate(data)).copy()
        if bytes.len != 65536 || bytes[0] != 42:
            return 1
        bytes[0] = 0
    return data[0] - 42
`;

export const indirectError = `func fail() -> Int throws []u8 uses alloc, mem:
    throw core.make_u8(65536)

func invoke(cb: fn() -> Int throws []u8 uses alloc, mem) -> Int throws []u8
uses alloc, mem:
    return try cb()

func main() -> Int uses alloc, mem:
    var i = 0
    while i < 600:
        let code = catch invoke(fail):
            case _:
                42
        if code != 42:
            return 1
        i += 1
    return 0
`;

export const fields = `struct Pair:
    left: []u8
    right: []u8

enum Packet:
    case bytes([]u8)
    case empty

func unpack(packet: consume Packet) -> []u8 uses alloc, mem:
    match packet:
    case Packet.bytes(data):
        return data
    case Packet.empty:
        return core.make_u8(0)

func close(flag: Bool) -> Int uses alloc, mem:
    let left = core.make_u8(8192)
    let right = core.make_u8(4096)
    let a = Pair(left: left, right: right)
    let b = Pair(left: right, right: left)
    if flag:
        drop(left)
        if a.right.len != 4096:
            return 1
        drop(b.left)
    else:
        drop(a.left)
        if right.len != 4096 || b.left.len != 4096:
            return 2
    return 0

func main() -> Int uses alloc, mem:
    for i in 0..<1024:
        let bytes = unpack(Packet.bytes(core.make_u8(32768)))
        if bytes.len != 32768 || close(i % 2 == 0) != 0:
            return 3
    return 0
`;
