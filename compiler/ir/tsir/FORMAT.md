# TSIR v1 wire format

A Todex starts with the eight ASCII bytes `TETRATDX` and the version byte
`01`. The next 32 bytes are the Ed25519 public key. The last 64 bytes are the
Ed25519 signature over every preceding byte, including the header and key.
The SHA-256 of the complete file is its cache identity. A valid signature
does not establish trust in a signer.

The payload uses minimal unsigned LEB128 integers with a 32-bit limit.
Signed 32-bit constants use zigzag encoding. Strings contain a byte count
and that many bytes. Lists contain an element count and their elements.
Booleans contain exactly `0` or `1`. There is no padding or trailing data.

The payload has these fields in order:

1. Entry name and capability mask. Bit zero grants literal stdout.
2. Functions sorted by name. A function contains its name, parameter types,
   result type, uses mask, optional closed generic instance, and blocks.
3. Memory facts in function, block, and instruction order. Each fact contains
   those three indexes and the length of its immutable stdout literal.
4. TargetCaps: GPU, compute, SIMD, pixel format, and memory limit.
5. RenderIR kernels and pass signatures, each sorted by name. Entries retain
   the order of their signature fields and bytecode.

A function starts in block zero. A block contains parameter types, opcode
records, and a terminator. References are one-based indexes into the current
block, starting with parameters, then instructions. An instruction with no
result cannot be used as an operand. An edge supplies an argument for every
parameter of its destination block. Instruction operands are used before the
instruction defines a value.

Type zero is void and type one is a signed 32-bit word. The initial profile
uses the same word representation for checked Boolean values. Opcodes 1–14
are constant, add, subtract, multiply, divide, remainder, negate, equal,
not equal, less than, less than or equal, greater than, greater than or equal,
and call. Opcode 15 writes an immutable byte string to stdout. The opcode is
followed by its immediate, callee name, or literal when applicable, then by its
operand list. Terminators 1–3 are return, jump, and branch. Each has a value
reference (zero when absent), then its edges where applicable. A branch lists
the nonzero edge first. Block indexes and memory fact indexes are zero-based.

The loader checks the signature and bounded wire format before checking the
program. It checks every call signature and effect and reconstructs the memory
facts from the exact write instructions. The format cannot express raw memory
addresses, imported functions, or host symbols outside its declared graph.
CPU, OS, and renderer selection occur after verification.
