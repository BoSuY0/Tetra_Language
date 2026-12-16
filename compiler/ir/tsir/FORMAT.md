# TSIR v1 wire format

A Todex starts with the eight ASCII bytes `TETRATDX` and the version byte
`01`. The next 32 bytes are the Ed25519 public key. The last 64 bytes are the
Ed25519 signature over every preceding byte, including the header and key.
The SHA-256 of the complete file is its cache identity. A valid signature
does not establish trust in a signer.

The payload uses minimal unsigned LEB128 integers with a 32-bit limit. Wide
constants have a 64-bit limit.
Signed 32-bit constants use zigzag encoding. Strings contain a byte count
and that many bytes. Lists contain an element count and their elements.
Booleans contain exactly `0` or `1`. There is no padding or trailing data.

The payload has these fields in order:

1. Entry name and capability mask. Bit zero grants literal stdout. Bit three
   grants window and input operations through Surface.
2. Functions sorted by name. A function contains its name, parameter types,
   result type, uses mask, optional closed generic instance, and blocks. A
   result type of three introduces a list of two or more result types
   before the uses mask. It is only valid in a function signature.
   The uses mask also records local memory (bit one) and allocation (bit two).
   These bits do not grant a host capability. Scalar and record `inout`
   values travel back in the result list, after the explicit return values.
3. Memory facts in function, block, and instruction order. Each fact contains
   those three indexes and the byte limit: the length of a literal or 16 MiB
   for a buffer allocation.
4. TargetCaps: GPU, compute, SIMD, pixel format, and memory limit.
5. RenderIR kernels and pass signatures, each sorted by name. Entries retain
   the order of their signature fields and bytecode.
6. Only when bit four is set: the Surface library digest and a list of
   structured application units sorted by module name.

A function starts in block zero. A block contains parameter types, opcode
records, and a terminator. References are one-based indexes into the current
block, starting with parameters, then instruction results. Each result in a
multi-result call gets its own reference, in signature order. An instruction
without a result keeps one reference slot that cannot be used as an operand.
An edge supplies an argument for every
parameter of its destination block. Instruction operands are used before the
instruction defines a value.

Type zero is void. Types one and two are 32- and 64-bit scalar carriers. They
hold integer and floating-point bits. A scalar operation specifies how to read
its operands. Checked Boolean values use the 32-bit carrier. Opcodes 1–14
are constant, add, subtract, multiply, divide, remainder, negate, equal,
not equal, less than, less than or equal, greater than, greater than or equal,
and call. Opcode 15 writes an immutable byte string to stdout. Opcodes 16 and 17
carry unsigned 32- and 64-bit constants. Opcode 18 takes an operation ID, an
operand kind, and an auxiliary kind. The auxiliary kind is zero except for a
shift count or a cast destination. The IDs in `compiler/ir/scalar` are stable.

Types 4–6 are owned buffers with element sizes 1, 2, and 4 bytes. Types 7–9
are read-only borrows of those buffers. Types 10–12 are exclusive borrows.
A buffer carries its own extent. Code cannot convert a scalar to a buffer.
Opcode 19 has an owner type field and takes an element count. It allocates a
zeroed buffer. Opcodes 20 and 21 read and write an element. Their operands are
the buffer, a count, and an index. A write has a fourth operand, the value.
Opcode 22 releases an owner. Opcode 23 takes the buffer, a count, a start,
and a length. It returns a read-only window. Opcode 24 carries a literal byte
string and returns an immutable byte buffer. The supplied count can narrow
the buffer extent. Materialized code checks the count and the index or
window before it uses an address.

Only an owner can release a buffer. Each function consumes owners in reverse
allocation order or transfers them in allocation order. Edges preserve that
order. The verifier tracks a read window's owner or exclusive borrow across
edges and rejects inconsistent origins at a join. A release invalidates its
windows. A call cannot pass aliased buffers if one formal is exclusive or
owned. A function cannot return a borrow.

Opcode 25 exchanges a window packet with Surface. Its operands are a read-only
word buffer, a read-only byte buffer, and an exclusive byte buffer. The word
buffer contains one to nine words. The first word selects open, close, view,
poll, event, or cursor. Other commands return `-1` without reaching the host.
The operation requires `uses mem, surface` and an explicit `surface` grant.

Opcode 26 waits for a frame with the same permissions. Its only operand is
a read-only word buffer containing exactly [4, window handle, timeout in ms].
A bad count or command returns -1. Native hosts poll with the timeout; browser
hosts yield until the next animation frame. An ordinary packet exchange does
not require a suspending import.
The handle and status values are 32-bit scalars. The host borrows all buffers
only for the call. The materializer selects a compiler-owned provider and
passes the verified extents. The signed program contains no foreign symbol.

Each opcode is followed by its immediate fields when applicable, then by its
operand list. Terminators 1–3 are return, jump, and branch. Each has a value
reference (zero when absent), then its edges where applicable. A branch lists
the nonzero edge first. Terminator 4 returns a list of references instead of a
single reference. Each type must match the function's result list. Block
indexes and memory fact indexes are zero-based.

The loader checks the signature and bounded wire format before checking the
program. It checks every call signature and effect and reconstructs the memory
facts from the exact literals and allocations. The format cannot express raw
memory addresses, imported functions, or host symbols outside its declared graph.
CPU, OS, and renderer selection occur after verification.

## Structured Surface and service units

Bit four requires bit three. It binds the bundled Surface providers, not
arbitrary native inputs. The flat function and memory lists must be empty
and TargetCaps must be unset. The library identity is the SHA-256 of the
sorted transitive library entries, each encoded as module name, colon,
lowercase hex source SHA-256 and newline.

Bit five selects a closed service graph instead. It cannot be combined with
bits three or four. Every unit must declare a service and no unit may import
a provider. Both graph forms may additionally grant IO (bit zero).

Each unit contains its module name, memory plan SHA-256 and definitions.
A definition contains an operation, name or literal, type, wide immediate,
labels and operand references. References are one-based and consume earlier
definitions once. Zero denotes an absent operand. The last definition is
the module root. Records, calls, effects and structured control flow remain
explicit until the materializer resolves the provider types.

The verifier reconstructs the reachable modules, checks canonical encoding,
types and effects, then compares the memory plans and RenderIR to the signed
values. The bundle contains neither application source nor native objects.
If a provider changes, rebuild the bundle with the matching compiler.

### Portable unit memory plans

New unit plans contain `p1:` and 64 lowercase hexadecimal digits. All units
use the same scheme. The bootstrap compiler can still verify old unprefixed
plans against its private memory pipeline. Rebuild old bundles from source
to use them with the native compiler.

Compute the world hash as SHA-256 of the canonical payload (no envelope),
with each plan set to `p1:` followed by 64 zero bytes. For each unit, hash
one 13-byte row per definition in order. A row contains a one-byte role and
three little-endian u32 indexes: first definition of its subtree, consuming
definition, and closest enclosing region or function. Zero means absent.
Roles are value parameter (1), borrow (2), inout (3), consume (4), local,
bind or range (5), load, member or index (6), store (7), construct (8),
`core.make_u8` (9), other invocation (10), return (11), or other (0).

The plan digest is SHA-256 of the ASCII domain `tetra.unit-memory.v1`, the
32-byte world hash, the zero-based little-endian u32 unit ordinal and the
32-byte row hash. This binds the evaluation order, lifetime boundaries and
ownership modes to all imported code. A plan never authorizes an allocation
or a release. Each compiler derives and checks its own physical storage plan.
