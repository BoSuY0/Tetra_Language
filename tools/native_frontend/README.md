# Native compiler and runtime checks on Linux x64

Build with the reviewed native compiler and the matching source tree.
This private driver imports the lexer, formatter, lowering, verification, object,
actor wire, HTTP, PostgreSQL, HTML, JSON, TOON and Capsule modules.
It never executes campaign inputs.
The [memory target](#allocator-lifecycle) runs a separately linked, trusted worker. Only the
explicit `compare lower` command also runs a trusted compiler to build
TSIR for fixed inputs. There is no Go, shell or Node child. The driver
requires procfs, the loader and libc.
Use a fresh, private working directory for **each** run. The driver is
not a sandbox. The directory below lies in memory, so copy the evidence of a
failure to the disk.

```sh
set -eu
work=$(mktemp -d /dev/shm/tetra-frontend-XXXXXXXX)
env PATH='' "$compiler" build -I tetra-compiler -I . \
  tools/native_frontend/main.t4 -o "$work/driver"
env PATH='' "$work/driver" audit
run() {
    dir=$(mktemp -d "$work/run-XXXXXXXX")
    printf '%s\n' "$dir"
    env -C "$dir" PATH='' "$work/driver" "$@"
}
run seeds lexer
run compare lexer
run properties lexer
run seeds comments
run compare comments
run explore comments 4000
run case comments 2
run replay comments "$dir/evidence/input"
run seeds parser
run seeds diagnostics
run properties parser
run properties diagnostics
run decisions parser
run decisions diagnostics
run compare parser
run compare diagnostics
run seeds valid
run seeds errors
run sweep valid
run sweep errors
run explore parser 3000
run explore diagnostics 3000
run explore valid 2000
run explore errors 2000
run case diagnostics 3
run replay diagnostics "$dir/evidence/input"
run case errors 3
run replay errors "$dir/evidence/vector"
run seeds format
run compare format
run properties format
run explore lexer 1500
run explore format 6000
run case format 91
run replay format "$dir/evidence/input"
run seeds lower
run controls lower
run sweep lower
run explore lower 2000
run case lower 3
run replay lower "$dir/evidence/input"
run seeds link
run compare link
run properties link
run explore link 4000
run case link 65535
run replay link "$dir/evidence/input"
run seeds frame
run properties frame
run compare frame
run explore frame 3000
run case frame 65535
run replay frame "$dir/evidence/input"
run seeds identity
run properties identity
run compare identity
run explore identity 3000
run case identity 65535
run replay identity "$dir/evidence/input"
for target in http pg-frame html json-string json-view strict-json json-scan \
    ordered-json toon capsule manifest; do
    run seeds "$target"
    run properties "$target"
    run compare "$target"
    run explore "$target" 3000
    run case "$target" 65535
    run replay "$target" "$dir/evidence/input"
done
run controls capsule
dir=$(mktemp -d "$work/run-XXXXXXXX")
cp "$compiler" "$dir/tetra"
env -C "$dir" PATH='' "$work/driver" compare lower
```

## Contracts

- `audit` needs the checkout. It checks 78 pinned Go files, the
  Python actor relay and its two endpoint sources, the
  regression inventory, ordered seeds, lexer cases, comment fixtures,
  syntax cases and lowering source domain. A changed registration or regression
  requires a new independent comparison.
- `seeds lexer` tests the termination invariant of `FuzzLexer` on its
  12 original inputs. The document lexer must reach EOF or identify an
  error in the source. Check the byte coordinates independently. Accepted
  input must have advancing, bounded tokens, gaps containing only whitespace
  or comments, and EOF at the exact input length. Preview errors invalidate
  part of the tape. Only the recorded error position is checked on rejection.
- `compare lexer` checks the fixed token tables below. `properties lexer`
  runs the five archived crashers, separately from registered fuzz seeds.
- `seeds comments` runs the six `FuzzSourceCommentMask` registrations.
  `compare comments` checks the independent table below. Both actions
  require an exact reference digest over the complete worker streams.
- `seeds format` tests `FuzzFormatSourceIdempotent` on four registrations
  and three minimized regressions. Even a lexical rejection must reach the
  formatter. Require a matching JSON diagnostic for known initial errors.
  A successful first pass must reformat successfully to identical bytes.
  Each pass runs in a new process. `compare format` additionally checks
  the exact reference outputs and incomplete-body error. Expected results
  never come from the candidate.
- `properties format` runs 11 cases from four Go parents and five native
  regressions. See [the fixtures](main.parts/properties.t4). These are
  separate from the seed inventory and the timed campaigns.
- `explore TARGET MS` generates cases for a monotonic dispatch budget
  of 1–65535 ms. An admitted input may finish after the deadline. No
  observations, no successful format pass, only one outcome for comments, parser or diagnostics,
  or exhaustion of the 65535 ordinals before the deadline fails the campaign.
  Counts include repeats.
  This is not coverage-guided search or a replacement for target `--fuzz`.
- `case TARGET N` generates one case by its one-based ordinal. For lexer, comments,
  parser, diagnostics and format,
  [Byte mutations v1](main.parts/generator.t4) cycles through the seeds,
  starts a multiplicative generator at N and mutates a span, bit or byte
  sequence. Splices, comment markers and line endings are included.
  `replay TARGET FILE` instead runs exact bytes, including empty files
  and invalid UTF-8, up to 16,384 bytes (1,048,577 for `strict-json`).
  Use an absolute path outside
  the new output directory. Neither mode counts as timed exploration.

## Flow syntax and recovery

The [syntax parser](../../tetra-compiler/frontend/flow_syntax.t4) uses the native lexer and
comment mask. It parses a bounded subset of Flow and brace syntax. It does not resolve
imports, check types or execute the source. It is separate from the compiler build path.
The [worker](main.parts/flow_result.t4) checks strict file parsing, standalone program
restrictions, ordered errors and repeatable recovery. It compares the full native node
records on success and mutates a copy of the caller buffer to test source ownership.

| Target | Go registration | Seeds | Replay bytes |
| --- | --- | ---: | --- |
| parser | FuzzParser | 27 | Raw source |
| diagnostics | FuzzFlowFileDiagnostics | 14 | Raw source with at most 128 LF bytes |
| valid | FuzzFlowValidPrograms | 2 | Depth, spaces, CRLF, module |
| errors | FuzzFlowIndependentErrors | 7 | First error, second error, spaces, CRLF |

For generated inputs, use exactly four bytes. Booleans must be 0 or 1. Depth and spaces
use the byte modulo eight plus one. Error selectors use the byte modulo seven. The
[generator](main.parts/flow_generator.t4) enumerates the reduced domain in tuple order,
last field fastest, for `sweep`. This covers 256 valid programs and 784 error pairs.
Ordinal N uses index `(N - 1) * 257 % domain` and varies the first byte by multiples of
its modulus. The [independent checks](main.parts/flow_oracle.t4) require the expected
tree, positions and errors for each generated input, including during timed runs.

The [layout pass](../../tetra-compiler/frontend/flow_syntax.parts/layout.t4) inserts braces
and maps token positions back to the input. On a recoverable error, the parser removes the
declaration containing the diagnostic and retries. Removing a header can change how the
surviving text parses. Replay always starts from the original bytes.

Seeds, sweeps, 33 [diagnostic cases](main.parts/flow_properties.t4) and 24
[parser cases](main.parts/flow_boundaries.t4) check the complete projection against frozen
Go results. The parser cases include long sequences of incomplete declarations. Keep the
same worker timeout for these inputs. The projection includes the path, three outcomes,
selected declaration and statement fields, and ordered diagnostics. It groups declarations
as in Go while retaining source order within each category. It does not establish expression
tree or type equivalence.

The [Flow child checks](../native_pilot/README.md#generated-flow-children)
cover protocol requirements, extension methods, implementations, throwing
functions, optional bindings, catch expressions and single-return closures.
The Go projection flattens extension methods and appends synthetic closures.
It excludes protocol requirements and does not descend into `IfLetStmt`.
The native snapshot retains those subtrees.

`decisions parser` and `decisions diagnostics` compare inputs and both strict decisions.
`compare parser` and `compare diagnostics` also require the complete projection. Each
command checks the original 8192 mutations, then all 16384 in order. A mismatch at either
point prevents completion. See the [comparison record][progress].

[progress]: ../../docs/testing/native_progress.md#flow-comparison-and-recovery-limits

## Comments and lexer comparisons

The [mask](../../tetra-compiler/frontend/comments.t4) validates UTF-8 first.
It uses the [literal and comment scanner](../../tetra-compiler/frontend/quoted.t4)
shared with the lexer. It skips quoted regions without interpreting escapes.
A line comment excludes its trailing CR and LF. A block stops at the first
closing delimiter. The worker checks that caller bytes did not change.
The [parent](main.parts/comments.t4) shares literal boundaries but derives
the expected comment extents separately. It verifies every range, kind,
byte, line ending and diagnostic. A fresh second pass must produce the
identical mask with no spans. Malformed UTF-8 and open blocks are the only
allowed rejections. A timeout or a worker failure is never a rejection.

The [comment fixtures](main.parts/comment_cases.t4) preserve the five
`TestMaskSourceComments` rows at indices 0–4 and both
`TestMaskSourceCommentsDiagnostics` rows at 5–6. These use
`comments.tetra`. The remaining 22 cases and fuzz inputs use `fuzz.tetra`.
They cover CR, CRLF, non-nesting blocks, raw and escaped quotes, characters,
interpolation at both sides of the depth limit, NUL, invalid UTF-8 and
16 KiB inputs. The diagnostic rows check masking only. File parsing and
recovery are separate obligations.

The [token fixtures](main.parts/token_cases.t4) preserve table order and
duplicates from `compiler/frontend/syntax/lexer_test.go`. Indices are local
to `compare lexer`. Compare every token including EOF, or the rejection
offset for the three malformed escape and string cases.

| Index | Reference or additional control |
| --- | --- |
| 0–72 | TestLexTokenTypes |
| 73–83 | TestLexStringEscapes |
| 84–87 | TestLexNumbers |
| 88–90 | TestLexComments |
| 91–98 | TestLexMultiCharOperators |
| 99 | TestLexCRLFAndLFPositionTracking |
| 100 | TestLexUnicodeInStringsAndComments |
| 101 | TestLexFlowTestBlockTokenCoverage |
| 102 | TestPlan250LexMixedNewlinesEOFAndDocComments |
| 103 | TestPlan250LexDocCommentsRemainTrivia |
| 104 | TestLexLineCommentsDoNotNest |
| 105 | TestLexPositionTracking |
| 106–112 | Block prefixes, interpolation, raw and multiline literal boundaries |
| 113–114 | TestLexLongLineAndLargeFileSmoke |

The fixed table admits a 32 KiB identifier and an 86,016-byte file. It
does not raise the replay limit. The Go trace represents keywords as
words with their spelling, because the native parser distinguishes them
by spelling. This does not establish keyword behavior in the parser.

`properties lexer` preserves `TestLexArchivedFuzzCrashers` in filename
order. Its contract is termination, not equal acceptance. In particular,
`invalid_utf8.tetra` contains a printable backslash escape and
`mixed_whitespace.tetra` contains a tab. The two lexers make different
decisions on both. Keep their original bytes and review the differences.

## Lowering and IR checks

The [generator](main.parts/lowering.t4) implements the byte contract of
`FuzzLoweringPipelineVerifiesIR`. Missing bytes are zero. Only the first
four bytes participate. The fourth byte modulo four selects local addition,
maximum by branching, a two-argument call, or accumulation over a range.
The first three templates take two integers modulo 64. The loop uses the
first integer and the third byte modulo eight. No input byte can inject
user code, an import, a path or a flag.

- `seeds lower` keeps all four original byte vectors. Two select addition;
  none selects the call. Do not count this run as full template coverage.
- `sweep lower` checks all 12,800 distinct programs. The frozen SHA-256
  covers each representative and its exact Go-generated source in template,
  first operand, then second operand or loop-bound order. Before dispatch
  the driver checks the generator. Before publishing it checks the actual
  observed sequence against the same independent digest.
- `explore lower MS` and `case lower N` use scalar-ssa-v1. The representative
  index is `((N - 1) * 4099) % 12800`. High bits vary without changing the
  source. Each cycle covers the entire source domain. This deterministic
  schedule is not Go's coverage-guided strategy.
- `compare lower` requires a trusted, matching, bundled `./tetra` in the
  working directory. It checks twelve fixed inputs including the original
  seeds, an empty vector, high bits, both branch outcomes and the missing
  call template. It compares every byte of `build --emit=tsir` with a
  [separate encoder](main.parts/product.t4) over the observed graph. No
  output, wrong output or an unsuccessful build fails the comparison.
- `controls lower` is separate from fuzz activity. These [stack checks](
  main.parts/controls.t4) submit twelve balanced and twelve malformed cases
  to the production instruction emitter and stack verifier. A negative
  must name its fixture, exit 1 and emit the exact expected error.

The [worker](main.parts/compile.t4) registers and declares a single module,
checks and lowers function bodies, verifies the stack and constructs SSA
(single static assignment) blocks. It checks local and argument slots,
branch destinations, heights, function signatures and calls for this
closed subset. The [parent](main.parts/graph.t4) checks the source, block
inputs, operand definitions, arities, edge widths and exits. It interprets
the graph with a step limit and compares the answer to direct arithmetic.
An unsupported operation is a failure. This does not verify arbitrary
programs, runtime ABI metadata or machine code.

## Portable x64 linking

The original [linker generator](../../compiler/link/linker/linkcore/linkcore_fuzz_test.go)
does not supply a requirement profile. Go refuses the first shuffled object before
linking. Its no-panic test accepts this error. The native worker checks both paths:

1. Pass the first header up to the absent profile to the native reader. Require
   rejection and record the module using the reference diagnostic. This is a
   projection of an in-memory error, not a valid historical wire format.
2. Supply the baseline profile for the target, code section and portable ISA.
   [Link the objects](../../tetra-compiler/link/objects.parts/portable.t4) in module order.
   Require the precise entry, call and address patches, table, padding, data, names,
   offsets and deferred relocation records. The parent computes a separate layout
   for these small bodies. Fixed runs must also match the Go transcript hashes.

`seeds link` replays the three registrations. For `case`, `compare` and `explore`,
ordinal N gives raw count (N−1) modulo 256 and seed N times 0x9e3779b97f4a7c15
modulo 2^64. Ordinals 1–5 instead use 0, 2^63, 2^64−1, 2^31−1 and 2^32.
`compare link` checks the first 1024 ordinals. Replay takes exactly nine bytes:
uint64le seed and a count byte. The [generator](main.parts/link_cases.t4)
reproduces the signed conversion, random draws and shuffle in Tetra.

`properties link` takes no argument. Replay a row with its one-byte identifier:

- 0–4: entry and calls, function address, data, cache-line alignment, Windows IAT.
- 5–10: entry parameters, returns, mixed targets, two symbol offsets, empty name.
- 11–16: unnamed call, IAT and address, bad site, bad data, unresolved call.
- 17–21: duplicate definition, changed ABI digest, no main, unknown kind, trailing byte.
- 22–25: three non-data addends and missing target.
- 26–75: the 50 trials of `TestLinkX64ObjectsRandomizedCallRel32Patches`.
  Each process starts at seed 1 and consumes earlier draws including shuffles.

Every refusal requires exit 1, empty stdout and exact stderr. Neither a signal
nor a different diagnostic counts. The IAT example checks Windows records
on Linux. It does not run a Windows program or bind a system library.

## Allocator lifecycle

Build the probe with the same absolute `compiler` path and private `work` directory
as above. The control is a real typed module whose three operations refuse every
request. The [adapter](../native_memory/bridge.t4) checks its pinned TOBJ v10
digest before using the declaration, profile and symbol records. It emits x64
calls to the three ownership imports. The linker binds them to the native v2 heap.
Do not substitute the control or a Go helper for the positive run.

```sh
src=tools/native_memory
mkdir "$work/abi"
env PATH='' "$compiler" interface -o "$work/abi/heap_calls.t4i" "$src/contract/heap_calls.t4"
env PATH='' "$compiler" build --memory-runtime-v2 --emit=tobj \
    -o "$work/control.tobj" "$src/contract/heap_calls.t4"
env PATH='' "$compiler" build -I tetra-compiler -I . "$src/bridge.t4" -o "$work/bridge"
env PATH='' "$work/bridge" "$work/control.tobj" > "$work/adapter.tobj"
probe() {
    env PATH='' "$compiler" build --memory-runtime-v2 -I "$work/abi" -I tetra-compiler -I . \
        --link-object "$work/$1.tobj" "$src/worker.t4" -o "$work/$1"
}
probe adapter
probe control
memory() {
    dir=$(mktemp -d "$work/memory-XXXXXXXX")
    printf '%s\n' "$dir"
    cp "$work/$1" "$dir/memory-worker"
    env -C "$dir" PATH='' "$work/driver" "$2" memory "$3" "${@:4}"
}
```

Use Bash for the example. Supply approved worker SHA-256 values from an independent
build. These hashes bind the executable, not the TOBJ. In a fresh directory for each
command, the driver copies the worker to a sealed descriptor and checks the digest
before any child runs. Keep descriptor 100 free.

```sh
memory adapter seeds "$adapter_sha"
memory adapter properties "$adapter_sha"
memory adapter compare "$adapter_sha"
memory adapter explore "$adapter_sha" 4000
memory adapter case "$adapter_sha" 65535
memory adapter replay "$adapter_sha" "$dir/evidence/input"
if memory control seeds "$control_sha"; then exit 1; fi
```

The last command must fail with `allocator lifecycle mismatch`. A missing worker or
wrong digest is a setup error. The control must run and produce a framed observation.

- `seeds` checks both registrations of `FuzzMemoryAllocationLifecycle`.
  `properties` covers empty and odd inputs, zero-sized requests, explicit drops,
  64 live blocks, ignored tails, every byte size at all five supported alignments,
  and all 256 raw alignment values. `compare` checks 1,024 deterministic vectors.
  All three tables have separate Go reference hashes.
- Each ordinal starts at state `i`, takes `i * 37 % 139` bytes, and advances
  `x = x * 48271 % 2147483647` before each byte. Take bits 8–15. Replace size
  multiples of seven with zero. Replace alignment bytes not divisible by three
  with `1 << (byte % 5)`. Truncate the last pair to the requested length.
- The [worker](../native_memory/worker.t4) consumes complete pairs in the first
  128 bytes. Zero size pops the newest live allocation if possible. Otherwise
  allocate with the raw alignment modulo 33. Verify the five output words,
  root binding, alignment, capacity and uniqueness of live addresses and tokens.
  Check both drop phases. Release survivors in insertion order.
- The driver models the expected status, size class, live count and logical bytes
  after each operation. These intermediate counters are reconstructed. The real
  heap checks empty root counters during process shutdown. A nonzero exit invalidates
  even a complete response. The Go reference also reads operation pins; the native
  root has no equivalent public snapshot. No pointer, token or authority is logged.

## HTTP and PostgreSQL

Both raw-byte targets support `seeds`, `properties`, `compare`, `explore`,
`case` and `replay`. No socket, service or credentials are required. Each
registration has five seeds. Fixed tables bind the full input and output
sequence to independent Go results. Timed runs require both outcomes.
Input size is at most 16,384 bytes. Ordinals 1–1,024 form the comparison
window. Even ordinals mutate seeds; odd ones generate structured or raw
[protocol inputs](main.parts/protocol_inputs.t4).

- `pg-frame` checks `FuzzReadFrameDoesNotPanic` with a 1,024-byte payload cap.
  [Buffered inspection](../../lib/core/postgres/client.tetra) and the TLS
  reader use the same unsigned length check. The parent [derives](main.parts/postgres.t4)
  the expected error, exact bytes consumed, type and payload independently.
  The 15 properties include short reads, malformed and oversized lengths,
  type zero, trailing bytes and the separate eight-byte cap.
- `http` runs the [server parser](../../lib/core/http/message.tetra) and a
  [test-only Tetra implementation](main.parts/http_request.t4) of the
  `FuzzHTTPParseRequest` contract. Only the latter is compared byte for byte
  with Go. It uses the shared HTTP token, header and span operations.
  The 36 properties also cover pipeline offsets, body truncation, custom
  limits, ambiguous framing, numeric overflow and borrowed request bytes.
  The parent checks line, field and body slices against the input and
  checks the server's own rules on seeds, properties and structured vectors.

The HTTP policies differ. For example, the server requires Host and HTTP/1.1,
parses connection token lists and recognizes chunked heads. The reference
accepts HTTP/1.0, allows missing Host, caps heads at 8,192 bytes and fields at
64, and accepts only identity transfer coding. Do not use the compatibility
parser for server admission. The [decision log](main.parts/http_oracle.t4)
records both outcomes, including on replay. A successful campaign can
contain policy differences; it does not establish interchangeability.

## HTML and JSON

All three targets take raw bytes, up to 16,384 per process. The fixed tables
bind every input and result to an independent Go comparison. The parent also
checks each response during exploration and replay. No database is used.

| Target | Go registration | Seeds | Property rows |
| --- | --- | ---: | ---: |
| html | FuzzAppendEscapedRemovesRawHTMLSpecials | 4 | 6 |
| json-string | FuzzAppendStringProducesValidJSON | 5 | 9 |
| json-view | FuzzParseValueView | 5 | 35 |

- `html` checks all five named entities and preserves every other byte. Its
  properties also verify sorted fortunes and the benchmark's numeric apostrophe.
- `json-string` checks exact quoting and independently decodes the result.
  Each malformed UTF-8 byte becomes one replacement character. The strict
  library writer still rejects malformed input. Properties test both writers,
  capacity failure without partial output, message and world payloads.
- `json-view` compares the [view](../../tetra-compiler/runtime/json_view.t4)
  against an [independent parser](main.parts/owned_json.t4) that copies values.
  Both reject duplicate decoded keys, invalid UTF-8 and unpaired surrogates.
  The comparison preserves number spelling and array order, sorts decoded keys
  and includes storage counts. Properties also check input, depth, collection,
  value and decoded-byte limits, region reuse and borrowed addresses. This is
  a single-document workspace. Parse again only after consuming the previous view.

`compare` checks ordinals 1–1024 of the [same generator](main.parts/encoding_inputs.t4)
as `explore`. Even ordinals edit a seed. Odd ordinals generate byte sequences
or structured JSON, including depth 255–257. Timed view campaigns must see both
acceptance and rejection. The two encoders must return a value for every input.

## Strict JSON

These targets exercise the internal validator separately from `json-view`.
The worker uses [native strict validation](../../tetra-compiler/runtime/strict_json.t4).
The parent independently walks the tokens, decodes escapes, sorts object keys
and checks for duplicates. Both use bounded, iterative stacks. The input bytes
are never interpreted as Tetra code.

- `strict-json` runs the seven registrations of `FuzzStrictJSONValidate`.
  Its 88 properties start with the decoded `regression-valid` corpus entry.
  Limits are 1 MiB, depth 64, 4,096 items or keys per collection, 8,192 values
  and 65,536 decoded bytes per string. Replay accepts one byte beyond 1 MiB
  so the validator's refusal can be observed. Larger files fail admission.
  Accepted documents must also pass the view decoder. The worker converts
  numbers to binary64. The [parent](main.parts/rounding.t4) checks both exact
  decimal rounding boundaries, ties to even, signed zero and overflow without
  calling the worker's float parser. A valid JSON number can overflow.
- `json-scan` runs the nine registrations of `FuzzScanAcceptsImpliesTokenWalk`.
  Its 71 properties include duplicate escaped keys, wide objects, limits,
  and 8,192 nested empty arrays. Check each document against six profiles:
  default, unlimited, zero settings (default), tight, six values, depth one.
  The tight profile permits 400 input bytes, depth three, three items or keys,
  12 values and four decoded bytes per string. The fast scan uses raw string
  lengths and declines escaped keys. The full validator checks the input byte
  budget first, then falls back to decoded strings when necessary. Fast
  acceptance must imply token acceptance. The default validation decision
  determines the campaign rejection count. The transport cap is 16 KiB even
  for the unlimited profile. Comparisons cover decisions, not Go error text.

Each target has [its own seeds and pinned tables](main.parts/strict_inputs.t4).
Even ordinals edit a registration. Odd ordinals generate decimals, nested arrays,
escaped keys, repeated keys, Unicode escapes and padded documents. `compare`
uses the first 1,024 ordinals. A timed campaign must observe both outcomes.

## Ordered JSON and TOON encoding

`ordered-json` exercises `FuzzOrderedJSONParser` and the default TOON encoder.
Use the same commands as for the strict targets. Each input is at most 16 KiB.
The [ordered parser](../../tetra-compiler/runtime/strict_json.t4) rejects duplicate
decoded keys. Its source-order index is valid only until the next scan. The
[JSON writer](../../tetra-compiler/runtime/ordered_json.t4) keeps insertion order
and all significant digits. It normalizes signed zero and adjusts large exponents
in decimal without converting the number to binary64.

- `seeds` runs the five registrations. `properties` runs 67 cases, starting
  with the decoded `regression-number-order`. These include depth boundaries,
  very large exponents, control characters, keys in different orders, and
  a small document that expands to nearly 4 MB of indented TOON.
- `compare` checks the first 1,024 ordinals. Even ordinals mutate a seed.
  Odd ordinals generate numbers, nested arrays, tables, duplicate keys and
  strings. The fixed checks hash the original inputs and both outputs against
  the independent Go tables.
- The parent independently parses the input and compact JSON. It checks
  member order, strings, number spelling and decimal equality by subtracting
  signed exponents one digit at a time. For arbitrary replay and timed inputs,
  it checks TOON framing and UTF-8. These checks alone do not establish TOON
  semantic equality.
- `audit` reads the nine original encoder files under
  `internal/toon/testdata/upstream/v3.3.0/fixtures/encode`. It checks the pinned
  bytes, file count and every expected string. `TOON-v3.3-encode` reports 118
  default cases and 35 option cases.
  The [bounded v3.3 encoder](../../tetra-compiler/driver/toon_v33.t4)
  supports comma, tab and pipe delimiters, indentation of one to four spaces,
  and safe key folding. The separate CLI report format retains its trailing
  newline.

## TOON decoding and conversion

`toon` exercises `FuzzConvertTOONToJSON`. The [decoder](../../tetra-compiler/driver/toon_decode.t4)
reads at most 16 KiB, with strict two-space indentation, depth 32 and a limit of
1,024 items or keys per collection. The worker reparses successful JSON and
converts it to default TOON. The parent independently checks JSON syntax,
TOON framing and the refusal code vocabulary. A workspace failure (including
expanded JSON over 1 MiB or 8,192 values) fails the campaign, never the input.

- `seeds` runs five registrations. `properties` checks 85 cases, including
  `regression-root-array`, declared and actual counts, quoted delimiters,
  invalid UTF-8, exact depth and collection limits, a 16 KiB scalar and
  a table whose JSON repeats a 480-byte key in 1,024 rows.
- `compare` checks 1,024 ordinals. Odd ordinals generate nested, tabular,
  scalar and malformed documents. Even ordinals mutate the original seeds.
  All three fixed tables cover the input and either the exact error code
  or both output byte strings. Arbitrary replay does not prove equivalence.
- `audit` checks all 13 pinned v3.3 decode files. The four counts on the
  `TOON-v3.3-decode` line are 218 default-group cases (including strict and
  lenient modes), 18 indent or path options, 38 expected refusals within
  these groups, and 34 additional limit and mode checks. Fixture expectations
  come from the upstream documents, independently of the worker.

## Manifest shape

`manifest` runs `FuzzValidateManifestDoesNotPanic` on its original
four registrations. The [bounded reader](manifest_shape.t4) applies
the 512-byte limit **before** trimming. Payload M is a single stage:
0 skipped, 1 empty, 2 TOON, 3 strict JSON or envelope, 4 missing version,
5 formats, 6–7 target or builtin array, 8–9 empty targets or builtins,
10 unsorted builtins, 11–15 missing triple, OS, architecture, ABI or
format, 16 reached inventory checks. Stage 16 grants no release approval.
The summary reports oversize separately. A crash, invalid stage or
workspace failure cannot satisfy a refusal.

`properties` covers 40 inputs including the Go negative suite, the last
in-bound byte and the first excluded byte, integer limits, duplicate keys,
TOON and two well-shaped rows with an incomplete target inventory.
`compare` checks 1,024 ordered input/stage pairs. Even ordinals mutate
registrations. Odd ones cycle through structured documents. Timed runs
require all 16 stages and no missing observations. The oracle for arbitrary
replay checks framing and the size boundary, not the precise diagnostic.
Keep the Go validator for format semantics, target inventory, ABI, feature
claims, noncanonical field spellings and documents outside this profile.

## Broker certificate metadata

`broker` replays `FuzzBrokerCertificateNodeID` offline. Build a private
[unit worker](broker.t4src) with the original library and certificate parts.
Use the same compiler and working directory setup as above:

```sh
mkdir "$work/unit.parts"
cp tools/native_frontend/broker.t4src "$work/unit.t4"
cp lib/core/tls.tetra "$work/unit.parts/tls.t4"
cp tetra-compiler/runtime/actor_certs.t4 "$work/unit.parts/"
env PATH='' "$compiler" build -l ssl -l crypto -I tetra-compiler -I . \
    "$work/unit.t4" -o "$work/broker-worker"
key=$(sha256sum "$work/broker-worker" | cut -d' ' -f1)
broker() {
    dir=$(mktemp -d "$work/run-XXXXXXXX")
    cp "$work/broker-worker" "$dir/"
    action=$1
    shift
    env -C "$dir" PATH='' "$work/driver" "$action" broker "$key" "$@"
}
broker seeds
broker properties
broker compare
broker explore 5000
broker case 65535
```

Each input starts with the CA flag (0 or 1) followed by the DNS bytes.
The worker constructs one in-memory X.509 object and checks the actual
SAN and CA metadata. Separately it calls the verification guard with
no verified chain. It opens no connection. Payload B contains the
certificate ID (zero for refusal) and the unverified peer ID (always zero).
The parent enumerates all 127 permitted names independently. The fixed
tables bind four registrations, 272 properties and 1,024 ordinals.
Even ordinals mutate only the DNS bytes. Odd ordinals alternate boundary
coverage with mixed-case names. This checks neither handshakes nor CRLs.

## Capsule parsing

`capsule` exercises `FuzzParseCapsuleDoesNotPanic`. Each worker gets up to
three seconds and 16 KiB of input. The parent creates a fresh
`evidence/case-<index>/Tetra.capsule` for each input. The worker reads it
through the driver, checks it against the replay input and writes its
64-byte hex SHA-256 to stdout **before** parsing. It does not resolve or
execute anything declared in the file.

- The [input tables](main.parts/capsule_inputs.t4) cover four registrations,
  101 properties and 1,024 comparison rows. Even ordinals mutate a seed.
  Odd ordinals use 24 structured variants. Fixed comparisons cover the
  input, decision and all projected fields. A replay alone checks invariants.
- A refusal requires the digest alone on stdout, exit 1 and a recognized
  parser diagnostic. The parent checks line numbers when present and records
  byte 0. A read error, signal or workspace failure fails the campaign.
- Success adds the framed C response. Its payload starts with byte 1.
  Each field has a one-byte kind (1–13) and three uint32le-length-prefixed
  strings. The parent checks required name, ID and version, field order
  and uniqueness by key within each kind. Artifact and native rows use
  the remaining columns to break ties. The projection omits file paths
  and the implicit schema.
- `controls capsule` is separate. Go accepts an empty ID suffix, ignores
  a parent-relative source, retains a parent-relative entry and uses the
  last repeated entry. Tetra must reject each with the expected diagnostic.
  These four differences need independent review. Do not count them as
  matching results.

## Actor frames and references

The [registration source](../../compiler/actorwire/frame_fuzz_test.go) defines
12 inputs for `frame` and three for `identity`. The driver checks registration
bytes before dispatch. Each worker starts in a fresh process. `compare` runs the
first 1024 [generated cases](main.parts/actor_inputs.t4) of each target. Both
timed campaigns require at least one acceptance and one refusal. A refusal is
a checked codec result. A worker exit, timeout or signal fails the campaign.

- `frame` takes raw bytes. The buffer decoder consumes the first 60 bytes and
  the broker's local packet interface requires exactly 60. Every input also
  crosses a real private Linux sequenced socket pair. The worker compares
  the relayed bytes to the decoded and re-encoded frame, checks inactive slots
  and observes peer closure. No v1 frame may enter the two-slot ABI.
- `identity` takes exactly one little-endian uint64. It checks version, local
  and remote fields, reconstruction, current and stale generations, current
  and stale epochs, zero counters, legacy handle separation and the typed
  message hash. It does not replace scheduler-private references.

For `properties frame`, rows 0–7 cover the typed round trip, legacy width,
bad header, count and node limits. Rows 8–18 cover the three monitor kinds
and eight invalid combinations. Rows 19–20 exercise rejection details 1 and 2.
Rows 21–22 cover dirty padding and an extra byte. The Go encoder accepts rows
19–20 but its decoder rejects them before reading the detail. The native
broker already admits them. The pinned expectation uses the Go encoder for
these two rows and identifies the differences in `complete`. This is not a
clean parity result. See [the register](../../docs/testing/native_progress.md#w08-actor-wire).

For `properties identity`, rows 0–2 are the original local, remote and legacy
references. Rows 3–8 exercise zero generation, zero epoch, invalid node IDs and
unexpected local fields. Rows 9–11 exercise maximum fields and invalid version.

### Real distributed actor endpoints

The separate [Tetra relay](../../testdata/selfhost/actor_packets.t4) **executes**
two trusted programs, unlike the fuzz driver. Use a clean private directory,
procfs and a host that permits local socket pairs, child subreaping and executable
sealed memory files. Run the source audit first. From the repository root:

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . \
  testdata/selfhost/actor_packets.t4 -o "$work/relay"
for side in sender receiver; do
    src="examples/actors/distributed/$side.tetra"
    env PATH='' "$compiler" build -O3 -I . "$src" -o "$work/$side"
    env PATH='' "$compiler" build -O3 --actor-workers=2 -I . "$src" -o "$work/$side-2"
done
env PATH='' "$work/relay" "$work/sender" "$work/receiver" >"$work/serial.tsv"
env PATH='' "$work/relay" "$work/sender-2" "$work/receiver-2" >"$work/parallel.tsv"
```

Require zero exit and the final `complete` row with 12 packets. The first two
rows hash the sealed images. Compare those hashes to the intended inputs.
The next 33 rows bind the original readiness, membership, incoming and outgoing
bytes and child exits to an independent Python trace. The relay uses FD 3,
an empty search path and a 12-second deadline. It checks the typed tag
independently and observes the original padding before the codec clears it.
The Python gate remains required pending review.

## Network campaigns

Two more drivers test the network modules of `lib/core` in process. The
[engine](campaign.t4) forks one worker with limits of 768 MiB of memory, the
run time plus 120 s of CPU and 15 s without progress. It keeps inputs that
reach a new state and mutates them. This is state-guided, not
coverage-guided search. Every seed is fixed.

- [network](network.t4) links `ssl` and `crypto`. Its targets are `dns`, `values`,
  `websocket`, `jwt`, `tls`, `reactor`, `server`, `client` and `pool`.
- [peers](peers.t4) also links `nghttp2` and `llhttp`. Its targets are `hpack`,
  `http`, `chunk` and `h2`.

```sh
include='-I . -I tetra-compiler -I testdata/selfhost -I tools/native_frontend
  -I examples/services/integrations/jobstream/src -I examples/services/integrations/jobwire/src'
"$compiler" build -O2 $include -l ssl -l crypto \
  -o "$work/network" tools/native_frontend/network.t4
"$compiler" build -O2 $include -l ssl -l crypto -l nghttp2 -l llhttp \
  -o "$work/peers" tools/native_frontend/peers.t4
cd "$(mktemp -d "$work/run-XXXXXXXX")"
"$work/network" dns splits
"$work/network" dns explore 1800000 1
"$work/network" dns replay "$PWD/failure-dns-11"
```

- Use a fresh private directory for each command. `explore MS SEED` writes
  `corpus-TARGET-SEED` (rows of 4,096 bytes: a big-endian 16-bit length, then
  the input), `failure-TARGET-CODE` for the first input of each failure code,
  and `stop-TARGET-N` for an input that crashed or stopped the worker.
- `splits` runs every fixed input cut at every offset. `websocket`, `tls`,
  `http`, `chunk` and `h2` deliver both parts and require the same outcome for
  each cut. The other targets get the first part only.
- `accepted` counts inputs that reach past the first refusal. `states` counts
  distinct observations. Exit status 1 means a failure, a crash or a stall.
- `hpack` compares with the nghttp2 decoder and `h2` with an nghttp2 server
  session. `http` and `chunk` compare with [a model of RFC 9112](peers.parts/rfc.t4)
  and strict llhttp. A message that both sides accept must have the same
  boundaries, fields and body. `h2_excused` lists the errors where nghttp2 ends
  the connection and RFC 9113 asks for a stream reset.
- llhttp ignores a `Connection` option beside a tab, where RFC 9110 allows
  white space, and obeys the obsolete `Proxy-Connection`. Only for such a
  message the RFC model decides whether the connection stays open. Its
  boundaries, fields and body must still agree.
- `reactor`, `server`, `client` and `pool` run random operation orders against a
  model. Watches, leases, descriptors and mappings must return to their start.
  `pool` starts its own PostgreSQL. Its working directory needs the file
  `../project/api/migrations/001_jobs.sql`, as for the other database fixtures.
- The engine reports 9001 for a descriptor leak, 9002 for 32 MiB of growth in
  resident memory, 9003 for a cut that changes the outcome and 9004 for 1,024
  pages of growth in mappings. Other codes are in the source of each target.

Run [the planted defects](planted.t4) after a change to a campaign. For each
target the driver plants one defect in a copy of the library and requires the
campaign to find it. The unchanged copy must pass with the same seed and time.

```sh
"$compiler" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
  -o "$work/planted" tools/native_frontend/planted.t4
"$work/planted" "$compiler" "$(mktemp -d "$work/planted-XXXXXXXX")"
```

## Evidence

Keep the entire working directory and the process exit. Require both a
zero exit and `evidence/complete` in a fresh directory. Partial output
is diagnostic information only. These files are not Verify receipts.

- `manifest`: driver SHA-256, target, ordered input digest or control-pair
  count, generator, action, numeric argument and timeout per process in
  milliseconds. Lowering records the domain digest and, for the production
  comparison, the compiler digest.
- `trace.tsv`: index, phase, input SHA-256, input length, capture status,
  wait status, signal, exit code, stdout length and stderr length.
  Indices start at zero for fixed tables and one for mutation campaigns.
  For each row, `streams.bin`
  holds the exact input, stdout and stderr, concatenated in that order.
  A successful worker response ends with a byte tag (E for EOF, R for
  lexer rejection, T for tokens, M for mask, D for mask diagnostic, F for
  format, P for syntax, X for linking, A for actor frames, I for actor identities,
  H for HTML, J for JSON strings, V for JSON views, G for PostgreSQL, Q for HTTP,
  S for strict JSON, K for scans, O for ordered JSON, U for TOON, C for Capsule, Y for memory
  or L for lowering) and two 64-byte hex
  SHA-256 fields for input and payload. The lexer rejection payload is a two-byte
  big-endian offset.
  Stack controls use a two-byte case and polarity selector and plain
  text responses instead of a framed worker response.
- `encodings.bin`: input and H, J, V, G, Q, S, K, O, U, C or Y result pairs.
  Each byte string starts with a uint32le length. H and J hold the exact encoded bytes.
  V is a single zero byte for rejection. Success is byte 1, four uint32le counts (borrowed
  strings, copied strings, arrays, objects) and the compact JSON document.
  G holds status (0 success, 1 EOF, 2 unexpected EOF, 3 malformed, 4 oversized),
  uint32le bytes consumed and, on success, type and payload. Q stores the
  compatibility result. Rejection is one byte: 1 incomplete, 2 head too large,
  3 too many fields, 4 body too large, 5 bad request, 6 bad header, 7 version,
  8 transfer coding. Success starts with zero, uint32le consumed and body
  length, one keep-alive byte and uint32le field count. Length-prefixed method,
  target, path, query, version, Host, queries value, body and field pairs follow.
  S begins with 0 (refused), 2 (numeric overflow) or 1 followed by the typed
  value. Tags are `n`, `t`, `f`, `d` plus little-endian binary64, or `s` plus
  uint32le length and UTF-8. Arrays and objects have bracket and brace delimiters
  without separators. Object keys are strings ordered by decoded bytes.
  K contains six pairs of single-byte fast-scan and validation decisions.
  O is byte 0 for refusal. Otherwise it contains byte 1, a uint32le byte
  count, that many compact JSON bytes and the remaining TOON bytes.
  U uses the same success layout. Byte 0 is followed by the ASCII TOON
  error code on refusal.
  C stores the [Capsule projection](#capsule-parsing) without the file digest.
  Y begins with version 1 and pair count. Allocation records contain 1, pair
  index, status and uint16le usable size. Drop records contain 2 (pop) or 3
  (cleanup), original allocation index, begin and finish statuses. Append live
  count and uint16le logical bytes to each record. Other fields are single bytes.
- `http.tsv`: index, input SHA-256, server code, compatibility code and both
  keep-alive observations. The first two Q bytes in `streams.bin` are server
  code and keep-alive, followed by the compatibility result. Server codes:
  0 complete, 1 missing terminator, 2 invalid, 3 unsupported, 4 limit,
  5 short body, 6 chunked head only. Interpret persistence only on success.
  `server_only` and `reference_only` count one-sided completion. `rejected`
  counts compatibility refusals, including incomplete input.
- `actor.bin`: all input and A or I payload pairs, each byte string prefixed
  by a uint32le length. A starts with one-byte results for decode, wide ABI
  and encode. On success it adds send, monitor, bound and peer flags, then
  the full canonical record. I starts with decode status. Success adds the
  remote flag, node, epoch, slot and generation (uint16le fields), reconstructed
  uint64le and six status bytes for current, zero and adjacent generation
  and epoch. See the [codec](../../tetra-compiler/driver/actor_wire.parts/codec.t4)
  and [reference](../../tetra-compiler/driver/actor_wire.parts/identity.t4) status codes.
- `links.bin`: successful input and X payload pairs. All counts, offsets and
  byte lengths are uint32le. Each byte string starts with its length. X contains
  the stale diagnostic, counted TOBJ strings in input order, entry offset, text,
  read-only and writable strings, then counted code symbols (name, offset),
  data references (site, offset) and imports (site, name). Code symbols are in
  module order. Negative rows use the trace and streams only.
- M contains the input-length mask followed by nine-byte spans (big-endian
  uint32 start and exclusive end, then 1 for block or 0 for line). D is
  one LF-terminated tab-separated row: file, code, severity, line, byte
  column, message and hint.
- T repeats four little-endian uint32 fields (native kind, line, byte
  column and value length), followed by the value bytes. String values
  are decoded, integers are decimal, EOF is empty and other values retain
  the source spelling. Fixed table input hashes use uint32le lengths
  followed by the exact input bytes in index order.
- `syntax.bin`: for each case, the original input or vector, the source and
  the P payload. Each has a little-endian uint32 byte count. The payload
  is the tab-separated projection. The first line starts with s, then file
  acceptance, program acceptance, recovered file presence and the path.
  For mutation comparisons, `decisions.bin` holds source length (uint32le),
  source and two bytes (file and program acceptance). For generated cases,
  replay the last `vector`, not the expanded source in `input`.
- `programs.bin`: lowering inputs followed by generated sources, each
  prefixed by its own little-endian uint32 byte count. The lowering
  payload begins with that source and continues with the entry ID,
  symbol count, instruction count and the scalar graphs. Graph fields
  and references are bytes; see the worker and decoder above.
- `products.tsv`: index, capture and wait statuses, signal, exit code,
  source digest and expected product digest. Keep each numbered source,
  expected bytes, actual TSIR, stdout and stderr alongside this table.
- `input`: latest original bytes for replay, written before starting the
  worker. `first` is the most recent successful first pass, which can
  belong to an earlier case. Use the trace to associate the bytes.
- `complete`: hashes of the trace, streams and any additional tables, completed inputs, initial
  rejections and elapsed nanoseconds. Any timeout, signal, capture error,
  unrecognized diagnostic, incomplete response or second-pass mismatch
  prevents publication. Retain failures before reduction or rerunning.
