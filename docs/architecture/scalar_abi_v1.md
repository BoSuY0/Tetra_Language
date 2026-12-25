# Tetra Scalar Semantics and ABI v1

> Some documents that this record names left the repository.
> See [how to read them](../spec/policy/reference_names.md#removed-documents).

Status: `DECIDED`

Decision ID: `TD-003-S`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document freezes source scalar semantics, Linux-x64 scalar slot encoding
and the scalar-bearing Task result header for Tetra v1. It is a normative child
of TD-003 and a dependency of compiler, Memory, Actor, target and object ABI
work. An implementation agent may not select a different width, overflow mode
or implicit conversion policy.

## 1. Problem and observed state

The repository currently canonicalizes source `Int` to `i32`, accepts an
explicit public `i64`, rejects source `u32`, stores numeric literals as `int32`
and implements arithmetic only for i32-like values. Other draft documents
incorrectly called `Int` signed i64 or made it target-native. Those statements
would silently change source values by target and make Actor, Task and Memory
ABI records disagree.

Observed source identity is branch `main`, commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty during
adjudication; repository modifications and deletions owned by the user were
read-only inputs and are not release evidence.

Provenance:

- `compiler/sema/semantics/semantics_core.go`, especially lines
  3302..3307, 4954..4963 and 5308..5315:
  `0591cf443b16ab12dc72d23e7073b53b4f6c8e445046bd6cce26f03fc75a55fc`;
- `compiler/frontend/syntax/frontend_core.go`, especially lines
  5426..5438:
  `e60dc33703882579bd01db22144b9e1bf5ef84bec56fda857f33080c6c6464ea`;
- `compiler/sema/semantics/semantics_expressions.go`, especially lines
  830..909:
  `f190a1b157dd56f50ea60eb6337c30fc0e146d6853fd2794ac2c7f2d5d3e7339`;
- `compiler/sema/semantics/model/types.go`:
  `388860c855fe2fcebb32da9c7baa73c78e47523d194e4dc7600bdb8eeb125bfd`;
- `compiler/ir/lower/lower_expressions.go`:
  `80ac443ff9300a8c2709d0f1b633a276146696170d9ba1e6ff1a36126c1f371a`;
- `compiler/target/target.go`:
  `6d23346da0a10730cfe03f3a3472a1542af843e6f2df68b79e892f3b984a8878`;
- `docs/spec/flow/flow_syntax_v1.md`, especially lines 77..82:
  `df1eb24cbee8519a0b5835cbea2d12612d593d5635e9b00435e7b3f2b25e7c37`.

These digests prove the observed baseline only. They do not claim that the
selected `u32`, full-width arithmetic or conversion intrinsics are already
implemented.

Independent reviewers: `/root/p05_compiler_semantics`,
`/root/p04_memory_tls_abi` and `/root/scalar_memory_rebuttal`. These are agent
reviews, not human signatures.

## 2. Hard constraints and affected modules/contracts

1. Source `Int` has one meaning on every target and every object format.
2. No implicit conversion may lose value, change signedness or reinterpret
   bits.
3. Integer overflow, division and literal failure are deterministic and
   machine-testable.
4. ABI padding is zero and checked before a scalar-bearing object is accepted.
5. Resource sizes, offsets, generations and authorities use checked arithmetic
   before mutation even when ordinary source arithmetic is modular.
6. Scalar source, logical ABI and target physical ABI digests remain separate.

Affected modules and contracts are parser and prelude declarations, semantic typing,
constant evaluation, PLIR, T4, TOBJ, lowering, linker/LTO/cache keys, C/FFI
boundaries, `TaskResultHeaderV1`, Memory layouts, target manifests, formatter,
LSP and release evidence.

## 3. Alternatives and weighted decision matrix

Weights follow the architecture adjudication order: safety/correctness 30,
v1 semantic fit 20, single ownership of meaning 15, machine proof 15, ABI and
migration 10, performance 5 and implementation cost 5.

| Alternative | Correct | v1 | Owner | Proof | ABI | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `Int=i32`; explicit `i64`,`u32`; checked conversions | 30 | 20 | 15 | 15 | 9 | 5 | 3 | **97** |
| Change `Int` to i64 globally | 20 | 14 | 15 | 13 | 2 | 4 | 2 | 70 |
| Make `Int` target-native | 8 | 10 | 2 | 4 | 1 | 5 | 4 | 34 |
| Keep i32-only; opaque u32/i64 records | 25 | 8 | 14 | 12 | 8 | 2 | 3 | 72 |

The first alternative is selected. It preserves current source truth, exposes
the widths required by v1 contracts and prevents a target or call site from
inventing conversions. The other alternatives are `REJECTED` in section 12.

## 4. Selected design: source semantics

`Int` is the canonical public spelling of signed two's-complement `i32`.
Explicit `i32` is the same type, not a conversion. `i64` is signed
two's-complement 64-bit and `u32` is unsigned 32-bit. These three types are
distinct except for the `Int`/`i32` alias.

An unsuffixed integer literal is `Int` and must be in
`0..2147483647`. Unary minus is an operator, so `-2147483648` is accepted only
by the dedicated minimum-literal rule and becomes exact `Int` minimum.
There is no contextual numeric widening: `i64` and `u32` literals require the
adjacent lowercase suffix `i64` or `u32` and must fit their exact ranges.
The exact `i64` minimum is accepted only when unary `-` is applied directly to
the magnitude `9223372036854775808i64`; that positive literal alone is out of
range. The same direct-literal exception produces `Int` minimum. Parentheses
do not erase the literal node, but any folded or computed operand is ordinary
modular unary minus. Unary minus over `u32` is always a compile error.

The lexical magnitude is decimal, `0x` hexadecimal or `0b` binary with at
least one digit and no separators. It is rejected before AST construction if
it exceeds `uint64`. `IntegerLiteralV1` stores base, exact `u64` magnitude,
suffix enum and original spelling; unary minus remains a separate `UnaryExpr`.
Original spelling is diagnostic-only and never enters semantic identity,
cache keys or formatter output. The canonical formatter preserves base but
uses lowercase prefix, digits and suffix, removes leading zeroes and prints
zero as `0`, `0x0` or `0b0`. A range error occurs before constant folding and
cannot wrap.

Arithmetic and relational operands must have the same scalar type. `+`, `-`
and `*` are modulo 2^32 for `Int`/`u32` and modulo 2^64 for `i64`. Unary minus
is modular for `Int` and `i64` and is not defined for `u32`. Signed `/` and `%`
truncate toward zero. Unsigned `/` and `%` use unsigned division. Division or
remainder by zero invokes `INTEGER_DIVIDE_BY_ZERO`; signed minimum divided by
minus one returns signed minimum, and its remainder is zero. Comparisons use
the operand type's signedness. Mixed-type arithmetic and comparison are
compile errors.

`INTEGER_DIVIDE_BY_ZERO` is a deterministic nonrecovering v1 language trap,
not a hardware exception and not an Actor message. The compiler guards zero
before every divide/remainder, guards signed minimum divided by minus one and
synthesizes the frozen result for that case. Native code calls the frozen trap
symbol; Wasm calls the frozen host import. Both terminate the process/instance
with trap code 1, the exact diagnostic and exit-equivalent 70. No target may
rely on `idiv`, `SIGFPE` or a WebAssembly arithmetic trap for semantics.

There are no implicit numeric conversions. The frozen conversion intrinsics
are:

```tetra
pub func i64_from_i32(value: Int) -> i64
pub func i64_from_u32(value: u32) -> i64
pub func i32_from_i64(value: i64) -> Int?
pub func i32_from_u32(value: u32) -> Int?
pub func u32_from_i32(value: Int) -> u32?
pub func u32_from_i64(value: i64) -> u32?
```

The first two are infallible and preserve the numeric value. A fallible
conversion returns `none` when the value is outside the destination range;
it never truncates, saturates or bitcasts. Generic inference never inserts a
conversion. FFI-specific `c_int`, `c_uint`, `native_int` and pointer-sized
classifiers are separate target-layout types and do not alias source `Int`.

The canonical source-semantics preimage is UTF-8, LF-terminated, has no CR and
includes exactly the bytes inside this fence plus one final LF:

```text
schema=tetra.scalar.source-semantics.v1
source_type|Int|canonical=i32|signed=true|bits=32|alias_of=i32
source_type|i64|signed=true|bits=64|distinct_from=Int
source_type|u32|signed=false|bits=32|distinct_from=Int
literal|unsuffixed=Int|range=0..2147483647
literal|Int_minimum=-2147483648|dedicated_unary_minus_rule=true
literal|i64_suffix=lowercase_adjacent_i64|positive_range=0..9223372036854775807
literal|u32_suffix=lowercase_adjacent_u32|range=0..4294967295
literal_minimum|Int=UnaryExpr_minus_direct_magnitude_2147483648_unsuffixed
literal_minimum|i64=UnaryExpr_minus_direct_magnitude_9223372036854775808i64
literal_minimum|same_positive_magnitude_without_minus=out_of_range|u32_minus=compile_error
literal_lexeme|decimal_digits|hex=0x_plus_hex_digits|binary=0b_plus_binary_digits
literal_lexeme|separator=forbidden|suffix=none_or_i64_or_u32|suffix_case=lowercase
literal_ast|base_u8|magnitude_u64|suffix_enum|original_spelling_diagnostics_only
literal_ast|unary_minus_is_separate_UnaryExpr|magnitude_over_uint64_reject_before_AST
literal_formatter|preserve_base|lowercase_prefix_digits_suffix|strip_leading_zeroes
literal_formatter|zero=0_or_0x0_or_0b0|original_spelling_not_semantic_or_cache_input
literal_rule|out_of_range=compile_error_before_constant_folding
operator|binary_arithmetic=plus,minus,multiply,divide,remainder|same_type_only
operator|plus_minus_multiply|Int=modulo_2_pow_32|i64=modulo_2_pow_64|u32=modulo_2_pow_32
operator|divide_remainder|signed_truncate_toward_zero|u32_unsigned
operator|divide_by_zero=INTEGER_DIVIDE_BY_ZERO
operator|signed_min_div_minus_one=minimum|signed_min_rem_minus_one=zero
operator|unary_minus|Int=modulo_2_pow_32|i64=modulo_2_pow_64|u32=compile_error
operator|comparison|same_type_only|signedness_from_operand_type
conversion|implicit_numeric=false
conversion|i64_from_i32|infallible|numeric_value_preserved
conversion|i64_from_u32|infallible|numeric_value_preserved
conversion|i32_from_i64|optional|range=-2147483648..2147483647
conversion|i32_from_u32|optional|range=0..2147483647
conversion|u32_from_i32|optional|range=0..4294967295
conversion|u32_from_i64|optional|range=0..4294967295
conversion_rule|failure=none|no_truncate|no_saturate|no_bitcast
resource_rule|sizes_offsets_counts_generations_authorities=checked_before_mutation
target_rule|source_Int_never_aliases_native_int_or_pointer_width
trap_rule|INTEGER_DIVIDE_BY_ZERO=nonrecovering_code_1|process_or_instance_terminal
lowering_rule|guard_zero_before_divrem|guard_signed_min_minus_one_and_synthesize
lowering_rule|hardware_or_Wasm_arithmetic_trap_as_semantics=forbidden
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=06f477e64542cdd60a5bd0e516a128942cc85bedff5b99a142d443f7f28cc5a1
payload_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
-->

Canonical source-semantics SHA-256:
`c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e`.

The cross-target trap ABI is:

```text
schema=tetra.scalar.trap-abi.v1
trap|1=INTEGER_DIVIDE_BY_ZERO
native_symbol|__tetra_scalar_trap_v1|param_slots=1|return_slots=0|noreturn
native_physical|linux_x64_sysv|rdi=zero_extended_trap_code_u32
native_effect|raw_write_fd2_exact_UTF8_then_exit_group_70
diagnostic|bytes=43|hex=74657472613a20666174616c207363616c617220494e54454745525f4449564944455f42595f5a45524f0a
unknown_code_diagnostic|bytes=33|hex=74657472613a20666174616c207363616c6172204142495f4d49534d415443480a
returned_diagnostic|bytes=34|hex=74657472613a20666174616c207363616c617220747261702072657475726e65640a
wasm_import|module=tetra.runtime|name=scalar_trap_v1|param=i32|result=none|noreturn
wasm_effect|record_same_code_and_UTF8|terminate_instance|CLI_exit_equivalent=70
caller_cleanup|none|trap_is_process_or_instance_terminal
unknown_code|helper_raw_write_unknown_code_diagnostic_then_exit_group_70
native_post_call_guard|raw_write_returned_diagnostic_then_raw_exit_group_70|no_recursive_helper
wasm_post_call_guard|unreachable_immediately_after_import_call|loader_classifies_return_as_ABI_MISMATCH_and_CLI_70
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=2802affdd611e0ac02566e939368efc0409b8eb65725a760da93d7b2bc54a906
payload_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
-->

Canonical trap-ABI SHA-256:
`4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727`.

## 5. Linux-x64 physical scalar ABI

Every scalar logical value occupies one eight-byte Linux-x64 call and object
slot. `Int`/`i32` stores its two's-complement bits in the low 32 bits and zero
in bits 32..63. `u32` stores its unsigned bits in the low 32 and zero in the
high 32. `i64` uses all 64 bits. Signedness affects operations, not padding.
Consumers reject nonzero high bits for an incoming i32/u32 object before using
the low bits. Register returns produced by external C code are normalized and
validated by the generated adapter before entering Tetra.

In-memory scalar size/alignment is 4/4 for `Int`/`i32` and `u32`, and 8/8 for
`i64`. A logical call slot is 8 bytes for all three. Aggregate layout follows
field size/alignment; call lowering never changes an aggregate field layout to
match slot width.

The canonical Linux-x64 physical preimage uses the canonical source digest
above and the same exact LF rule:

```text
schema=tetra.scalar.physical-abi.v1
target=linux-x64-sysv
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=8|encoding=twos_complement_i64
call_slot|size=8|align=8
call_slot|Int|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|i32|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|u32|bits_0_31=unsigned_value|bits_32_63=zero
call_slot|i64|bits_0_63=twos_complement_value
incoming_rule|Int_i32_u32_nonzero_high32=ABI_MISMATCH_before_value_use
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_call_slot_width
trap_call|symbol=__tetra_scalar_trap_v1|code_u32=rdi_low32_zero_extended|noreturn|post_call_guard_required
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=84c222c3eb6cc6ceb1181141f9dd63efb12e75687a24fa62d52a23860fb0596c
payload_sha256=8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521
-->

Canonical physical-ABI SHA-256:
`8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521`.

### 5.1 Other target physical profiles

Every TOBJ v8 object selects the one physical digest matching its exact
target. A linker rejects a scalar physical digest from another target even
when widths happen to agree. These build-only/runner profiles authenticate
layout and call lowering; they do not promote runtime or UI support.

```text
schema=tetra.scalar.physical-abi.v1
target=windows-x64-win64
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=8|encoding=twos_complement_i64
call_slot|size=8|align=8
call_slot|Int|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|i32|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|u32|bits_0_31=unsigned_value|bits_32_63=zero
call_slot|i64|bits_0_63=twos_complement_value
incoming_rule|Int_i32_u32_nonzero_high32=ABI_MISMATCH_before_value_use
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_call_slot_width
trap_call|symbol=__tetra_scalar_trap_v1|code_u32=rcx_low32_zero_extended|noreturn|post_call_guard_required
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=6fd2138472ce4908b537ed67c4a7ddbb8df6fd86fdc2656e603f227847acb33e
payload_sha256=4cd25f614a87e8cd39ff1af3058a6ed4c0a9a96f5c07b6f76b16609a051aa1cf
-->

Canonical Windows-x64 physical-ABI SHA-256:
`4cd25f614a87e8cd39ff1af3058a6ed4c0a9a96f5c07b6f76b16609a051aa1cf`.

```text
schema=tetra.scalar.physical-abi.v1
target=macos-x64-sysv
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=8|encoding=twos_complement_i64
call_slot|size=8|align=8
call_slot|Int|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|i32|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|u32|bits_0_31=unsigned_value|bits_32_63=zero
call_slot|i64|bits_0_63=twos_complement_value
incoming_rule|Int_i32_u32_nonzero_high32=ABI_MISMATCH_before_value_use
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_call_slot_width
trap_call|symbol=__tetra_scalar_trap_v1|code_u32=rdi_low32_zero_extended|noreturn|post_call_guard_required
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=8f01c4ad8f76ff7135ae2ad6f52150e929c20d106ca42dd32b34cda6e643ab1e
payload_sha256=94649934257980b69c4ea970fe07c6dba509fb5651544e370b2a890fcf5983f0
-->

Canonical macOS-x64 physical-ABI SHA-256:
`94649934257980b69c4ea970fe07c6dba509fb5651544e370b2a890fcf5983f0`.

```text
schema=tetra.scalar.physical-abi.v1
target=linux-x32-sysv-x32
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=8|encoding=twos_complement_i64
call_slot|size=8|align=8
call_slot|Int|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|i32|bits_0_31=twos_complement_value|bits_32_63=zero
call_slot|u32|bits_0_31=unsigned_value|bits_32_63=zero
call_slot|i64|bits_0_63=twos_complement_value
incoming_rule|Int_i32_u32_nonzero_high32=ABI_MISMATCH_before_value_use
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_call_slot_width
trap_call|symbol=__tetra_scalar_trap_v1|code_u32=edi_zero_extended|noreturn|post_call_guard_required
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=b650bcd5a60d71b9cce141a3ce4f03057bb78a6d1852c1df5de515b0313146ae
payload_sha256=ca01d3c0d1e3efbd674a920d9cd5472f840e00d6b3267d62a794ed14c9696eec
-->

Canonical Linux-x32 physical-ABI SHA-256:
`ca01d3c0d1e3efbd674a920d9cd5472f840e00d6b3267d62a794ed14c9696eec`.

```text
schema=tetra.scalar.physical-abi.v1
target=linux-x86-sysv-i386
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=4|encoding=twos_complement_i64
call_word|size=4|align=4
call_value|Int_i32_u32=one_word_exact_32_bits
call_value|i64=two_words_low32_then_high32
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_call_word_count
trap_call|symbol=__tetra_scalar_trap_v1|cdecl_stack_arg_u32_at_entry_esp_plus_4|noreturn|post_call_guard_required
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=058469f68390a25a9b57bf8506059e7b584f402fbf72a5a43700a6f74baf0eda
payload_sha256=ef85fadedcd0af1d2c3be96f218acacb271e726dcbc843819f37ca2494485762
-->

Canonical Linux-x86 physical-ABI SHA-256:
`ef85fadedcd0af1d2c3be96f218acacb271e726dcbc843819f37ca2494485762`.

```text
schema=tetra.scalar.physical-abi.v1
target=wasm32-wasi
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=8|encoding=twos_complement_i64
call_value|Int=i32|i32=i32|u32=i32_unsigned_operations|i64=i64
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_Wasm_value_type
trap_call|import=tetra.runtime.scalar_trap_v1|param=i32|result=none|unreachable_post_call_guard
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=99cb19feab841b764e9836f54554c71f58aa997a7b8d951db45d6798a3fd7cfc
payload_sha256=0c29ad8338f251903c975f4310497e6aa4611470fe6586b6429a20e1fe581694
-->

Canonical wasm32-wasi physical-ABI SHA-256:
`0c29ad8338f251903c975f4310497e6aa4611470fe6586b6429a20e1fe581694`.

```text
schema=tetra.scalar.physical-abi.v1
target=wasm32-web
endian=little
source_semantics_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
trap_abi_sha256=4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727
memory|Int|size=4|align=4|encoding=twos_complement_i32
memory|i32|size=4|align=4|encoding=twos_complement_i32
memory|u32|size=4|align=4|encoding=unsigned_u32
memory|i64|size=8|align=8|encoding=twos_complement_i64
call_value|Int=i32|i32=i32|u32=i32_unsigned_operations|i64=i64
aggregate_rule|field_layout_uses_memory_size_and_alignment_not_Wasm_value_type
trap_call|import=tetra.runtime.scalar_trap_v1|param=i32|result=none|unreachable_post_call_guard
object_rule|logical_scalar_digest_and_this_target_physical_digest_both_required
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=f60975bafec0b086cdbfe66a1f64255db95d6e36bdf9c553cc76ca581fe3543d
payload_sha256=59ba6ba955a3edf8d8f20247216b818c5c6eabd32299f3e478e54f6b4274a417
-->

Canonical wasm32-web physical-ABI SHA-256:
`59ba6ba955a3edf8d8f20247216b818c5c6eabd32299f3e478e54f6b4274a417`.

## 6. Actor Task-result scalar embedding boundary

Scalar owns only the representation of the `value` field: exact source
`Int` is one signed i32 at offset 8 and may not be widened to i64. Actor owns
the surrounding result and acquire records, cancellation causes, affine Task
return and dynamic error payload. Their sole current canonical preimage is
`schema=tetra.actor.task-result-header.physical-abi.v1` in
`actor_language_api_v1.md`, with SHA-256
`cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b`.

The superseded four-terminal header with a distinct `SHUTDOWN` variant is not
a v1 compatibility profile. Shutdown is the Actor cancellation cause
`RUNTIME_SHUTDOWN=7`. A compiler, TOBJ, cache entry or runtime object carrying
the former digest is stale and must be rebuilt before code selection. This
removes duplicate ownership of Actor ABI from the Scalar contract while
preserving the exact i32 scalar boundary.

## 7. Exact invariants, ownership, lifecycle, concurrency and memory ordering

Scalar values are copyable and have no source owner or destructor. Opaque
handles, generations, domain IDs, allocator authorities, pointer values and
timestamps are not scalars merely because their physical storage is u32/u64.
They retain their distinct type namespace and lifecycle. A scalar conversion
cannot manufacture, inspect or revoke an opaque authority.

Constant evaluation and runtime evaluation use identical arithmetic. Compiler
optimizations may reassociate only when they preserve the selected modular or
division semantics and all observable traps. A producer fully initializes
padding before release publication; a consumer acquire-loads publication and
validates the complete record before reading a scalar payload. This document
adds no independent synchronization primitive.

## 8. Failure behavior and resource limits

Literal, type and illegal-conversion failures are compile diagnostics.
Fallible conversions return `none` without mutation. Integer divide by zero is
a stable language trap. A stale physical or object digest is
`scalar_abi_v1_stale_object_rebuild`; malformed high or reserved bits from a
trusted native producer are `ABI_MISMATCH` and fail closed before source value
construction.

Runtime sizes, offsets, alignment multiplication, queue positions, budgets,
generations and authority issuance never rely on modular source arithmetic.
Their validators use checked target-width arithmetic and reject overflow before
reserving credit, publishing state or dereferencing a derived address.

## 9. Compatibility and migration

Current `Int=i32` source remains compatible. Existing explicit `i64` values
retain width but acquire complete operator and conversion rules. `u32` changes
from reserved target-layout spelling to a public source scalar. This requires
new parser/semantic/lowering coverage and a source contract bump.

Any object, interface, cache entry, LTO unit, generated manifest or Actor/Task
descriptor that encoded `Int=i64`, target-native `Int`, nonzero i32 high bits,
implicit conversions or the old i64 Task result value is stale. It is rebuilt;
v1 has no silent adapter. FFI wrappers must perform explicit checked conversion
between source scalars and target C/native classifiers.

## 10. Negative tests and evidence gates

Required tests cover every literal boundary plus one; minimum literal parsing;
same-type arithmetic boundaries; signed minimum divided by minus one; divide
and remainder by zero; every mixed-type operator; every conversion boundary;
forbidden truncation, saturation and bitcast; i32/u32 call slots with every
nonzero high-bit class; aggregate size/alignment; stale source and physical
digests; malformed Task terminal/flags/padding/offset tuples; and checked
resource arithmetic before mutation.

Evidence records source commit and dirty state, canonical source/physical/Task
header preimages and digests, compiler/toolchain and validator digests, target,
commands, generated object notes and negative-test results. Compiler constant
folding, interpreter/runner and Linux-x64 codegen must produce byte-identical
boundary results on the same clean candidate commit.

## 11. Invalidation and change control

A change to spelling, width, signedness, literal grammar, operator behavior,
conversion, memory layout, call-slot encoding, padding validation, Task result
layout, producer, validator or target adapter invalidates every dependent T4,
TOBJ, PLIR, cache, LTO, Actor, Memory, target and release report transitively.

Changes require a successor decision record, explicit compatibility boundary,
migration procedure, negative tests, regenerated canonical digests and two
independent same-commit agent reviews. Historical reports and generated
templates are never approvals.

## 12. Rejected alternatives and residual risks

- Global i64 `Int` is rejected because it contradicts current source truth,
  changes layouts and converts existing i32 runtime returns without proof.
- Target-native `Int` is rejected because one program would have different
  language semantics and object compatibility by target.
- Opaque-record emulation of i64/u32 is rejected because it blocks mandatory
  operators and creates an alternate scalar ABI.
- Implicit widening is rejected even when locally lossless because inference
  and overload selection would acquire context-dependent meaning.

Residual risks are implementation breadth in constant evaluation, codegen,
formatter/LSP and cross-target adapters. This contract does not claim floating
point, `u64`, vector types, atomics or C ABI scalar equivalence as source v1
features. Those nonclaims do not leave an implementation choice for any
scalar, Memory or Actor contract frozen here.
