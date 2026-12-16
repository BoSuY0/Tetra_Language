import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const file = join(mkdtempSync(join(work, 'numbers-')), 'main.t4');
const program = `func main() -> Int:
    let count: Int = 0b10_1010
    let word = 0xFF_FFu16
    let wide = 0b1${'_0000'.repeat(15)}000u64
    let small = 1_2.3_4e-0_1f64
    if count != 4_2 || word != 65535u16 || wide != 9223372036854775808u64:
        return 1
    if small != 1.234f64 || -2u8 != -2:
        return 2
    return\t0
`;
writeFileSync(file, program);
for (const compiler of [stage0, stage2]) {
  evaluate(compiler, ['check', file]);
  evaluate(compiler, ['run', '-O0', file]);
}
// The Go optimizer loses a short-circuit branch label in this program.
evaluate(stage2, ['run', '-O3', file]);

function reject(source, message) {
  writeFileSync(file, source);
  evaluate(stage0, ['check', file], false);
  assert.match(evaluate(stage2, ['check', file], false), message);
}
// The width of a shift count is independent of its left operand. Arithmetic
// can infer a literal's width from either operand, but never from a cast.
for (const [expr, error] of [
  ['1i32 + 2i64', /type mismatch/],
  ['1usize == 1u64', /type mismatch/],
  ['1isize - 1i64', /type mismatch/],
  ['3u16 & 1u8', /same integer type/],
  ['1i8 - 128i8', /outside i8/],
  ['3i16 - 32768i16', /outside i16/],
  ['1i64 - 9223372036854775808i64', /outside i64/],
  ['1u8 & 256', /integer outside/],
  ['4294967296', /outside i32/],
  ['-9223372036854775808', /outside i32/],
  ['1i32 + 2147483648', /outside i32/],
  ['bswap16(1u8)', /width mismatch/],
  ['bswap32(4u64)', /width mismatch/],
  ['false as Int', /invalid cast/],
  ['4 as Bool', /invalid cast/],
]) {
  reject(`func main() -> Int:\n    let x = ${expr}\n    return 0\n`, error);
}
reject('func invalid() -> void:\n    return value()\n' +
  'func value() -> Int:\n    return 42\nfunc main() -> Int:\n    return 0\n', /type mismatch/);
for (const op of ['&=', '|=', '^=']) {
  reject('func main() -> Int:\n    var a = 4u8\n    a ' + op + ' 1i32\n    return 0\n',
    /same integer type/);
}
const scalarPrograms = [
`func take(x: u32, y: u64, z: i64, f: f32) -> Int:
    if 4294967295 != x || 18446744073709551615 != y:
        return 1
    if -9223372036854775808 != z:
        return 2
    if 0.5 * f != 0.25f32 || (0xff_ff_ff_ff) & x != x:
        return 3
    return 0
func main() -> Int:
    return take(4294967295, 18446744073709551615, -9223372036854775808, 0.5f32)
`,
`func seed(x: Int) -> Int:
    return x - 1

func adjust(x: u8) -> u8:
    var y = x
    y += -1
    y &= 63
    return y

func main() -> Int:
    const n = seed(44)
    const result: f32 = 0.5
    const wide: u64 = 18446744073709551615
    var signed: i8 = 7
    signed <<= 256
    if adjust(n as u8) != 42u8 || wide != 0xffffffffffffffffu64:
        return 1
    if result != 0.5f32 || signed != 7i8:
        return 2
    return 0
`,
`var x: [16]u8
var y: [16]u8
func main() -> Int:
    unsafe:
        let a: *mut i8 = x.ptr as *mut i8
        let b: *mut char = y.ptr as *mut char
        a.write(-42i8)
        b.write('Z')
        if a.read() != -42i8 || b.read() != 'Z':
            return 1
    return 0
`,
`var x: [16]u8
var y: [16]u8
func main() -> Int:
    unsafe:
        let a: *mut usize = x.ptr as *mut usize
        let b: *mut isize = y.ptr as *mut isize
        a.write(42usize)
        b.write(-42isize)
        if a.read() != 42usize || b.read() != -42isize:
            return 1
    return 0
`,
`func sum(x: u8, y: u8) -> Int:
    return x + y
func main() -> Int:
    if sum(255u8, 1u8) != 256:
        return 1
    return 0
`,
`func s16(x: i16) -> i16:
    return bswap16(x)

func s32(x: Int) -> Int:
    return bswap32(x)

func s64(x: i64) -> i64:
    return bswap64(x)

func main() -> Int:
    if s16(128i16) != -32768i16:
        return 1
    if s32(128) != -2147483648:
        return 2
    if s64(128i64) != -9223372036854775808i64:
        return 3
    if s16(-32768i16) != 128i16 || s32(-2147483648) != 128:
        return 4
    if s64(-9223372036854775808i64) != 128i64:
        return 5
    return 0
`,
`func half(x: Int64) -> i64:
    return x / 2

func via_u32(n: u32) -> u32:
    return n

func via_byte(n: i8) -> i8:
    return n

func main() -> Int:
    let a: i8 = -128
    let b: i16 = -32768
    let c: i64 = -9223372036854775808
    let d: u32 = 4294967295
    let e: u64 = 18446744073709551615
    if a != -128i8 || b != -32768i16:
        return 1
    if c != -9223372036854775808i64 || d != 0xffffffffu32:
        return 2
    if e != 0xffffffffffffffffu64 || half(4294967296) != 2147483648i64:
        return 3
    if a != via_byte(-128) || d != via_u32(4294967295):
        return 4
    let total: u64 = 2147483647 + 2
    if total != 2147483649u64:
        return 5
    return 0
`,
`var n: Int

func set() -> void:
    n = 42

func prepare() -> Void:
    return set()

func take(x: unit) -> Int:
    return n

func main() -> Int:
    return take(prepare()) - 42
`,
`func via_uint(n: c_uint) -> c_uint:
    return n

func main() -> Int:
    let n: c_uint = 42
    if via_uint(n) != 42:
        return 1
    return 0
`,
`func logical(w: usize) -> usize:
    return (w + 1) >> 1

func arithmetic(w: isize) -> isize:
    return (w - 1) >> 1

func main() -> Int:
    let a: isize = -3
    let b: usize = 39
    if arithmetic(a) != -2isize:
        return 1
    if logical(b) != 20usize:
        return 2
    let c = 0usize - 1usize
    if c < 0usize:
        return 3
    if 1usize > 2usize || 1isize > 2isize:
        return 4
    return 0
`,
`func infer(x: u8, y: i64) -> Int:
    if (2 | x) != 3u8:
        return 1
    if (10 - 2) + y != 42i64 || 2 * y != 68i64:
        return 2
    if 3i32 << 2u64 != 12:
        return 3
    return 0
func main() -> Int:
    return infer(1u8, 34i64)
`,
];
for (const source of scalarPrograms) {
  writeFileSync(file, source);
  for (const compiler of [stage0, stage2]) {
    for (const flag of ['-O0', '-O3']) evaluate(compiler, ['run', flag, file]);
  }
  const wasm = file + '.wasm';
  evaluate(stage2, ['build', '--target=wasm32-wasi', '-O3', '-o', wasm, file]);
  evaluate(process.execPath, ['--no-warnings', 'scripts/tools/wasi_run_module.mjs', wasm]);
}
for (const bad of ['1__0', '0x_10', '0b1_', '1_u32', '1_.2', '3.4_e2', '3e+_2']) {
  reject(`func main() -> Int:\n    let value = ${bad}\n    return 0\n`, /digit separator/);
}
for (const bad of ['0b', '0b2', '0Xf', '0B1', '0x1_0000_0000_0000_0000u64', '-1u32', '-1u64']) {
  reject(`func main() -> Int:\n    let value = ${bad}\n    return 0\n`, /integer|unary/);
}
reject('func main() -> Int:\n  \treturn 0\n', /tabs are not supported/);
for (const keyword of ['if', 'let', 'false', 'in', 'none', 'print', 'async', 'unsafe']) {
  reject('func main() -> Int:\n    let ' + keyword + ' = 3\n    return 0\n',
    /expected identifier/);
}
reject('struct island:\n    id: Int\nfunc main() -> Int:\n    return 0\n',
  /reserved type name/);
reject('func main() -> Int: return 0\n', /expected an indented block/);
// In a continued Flow condition the line with the colon sets the body margin.
reject('func main() -> Int:\n    if true &&\n        true:\n        return 0\n    return 1\n',
  /expected an indented block/);
for (const body of [
  '    var x = 0\n    if false ||\n       false:\n        x = 1\n      x = 2\n    return x - 2\n',
  ' var x = 0\n if true:\n  if false ||\n   false:\n// comment\n' +
    '    x = 1\n  x = 2\n return x - 2\n',
]) {
  writeFileSync(file, 'func main() -> Int:\n' + body);
  for (const compiler of [stage0, stage2]) evaluate(compiler, ['run', '-O0', file]);
  evaluate(stage2, ['fmt', '--write', file]);
  evaluate(stage2, ['fmt', '--check', file]);
  for (const compiler of [stage0, stage2]) evaluate(compiler, ['run', '-O0', file]);
}
reject('func main() -> Int {return 1 2;}\n', /expected statement/);
reject('func main() -> Int { if (true) { return 1; }\n', /expected }/);

writeFileSync(file, `fun plus(x: i32): i32 { return x + 1 }
fun main(): i32 uses alloc, mem {
    var xs: []u8 = make_u8(3)
    xs[1] = 41
    val middle = xs.window(1, 1)
    return plus(middle[0] as i32) - 42
}
`);
for (const cc of [stage0, stage2]) {
  evaluate(cc, ['check', file]);
  for (const opt of ['-O0', '-O3']) evaluate(cc, ['run', opt, file]);
}

const optional = 'func score(input: Int?) -> Int:\n' +
  '    if let none = input:\n        return 7\n    return 1\n' +
  'func main() -> Int:\n\t// A comment does not open a block.\n' +
  '    let present: Int? = 3; return score(none) + score(present) - 8\n';
const legacy = 'struct Point { x: Int; y: Int; }\n' +
  'fun sum(p: Point) -> Int { return p.x + p.y; }\n' +
  'func main() -> Int {\n' +
  '    let f: fn(Int) -> Int = fn(x: Int) -> Int { return x + 1; };\n' +
  '    var result = 0; for i in 0..<4 { result += f(i); }\n' +
  '    let p = Point(x: result, y: 32);\n' +
  '    if (sum(p) == 42) {return 0;} else {return 1;}\n}\n';
for (const source of [optional, legacy]) {
  writeFileSync(file, source);
  for (const compiler of [stage0, stage2]) {
    for (const flag of ['-O0', '-O3']) evaluate(compiler, ['run', flag, file]);
  }
}

const compound = `func next() -> Int:
    return 0
func main() -> Int uses alloc, mem:
    var values = core.make_i32(2)
    values[1] = 3
    values[1 + next()] += 2
    return values[1] - 5
`;
reject(compound, /compound index assignment target with side effects/);
writeFileSync(file, compound.replace('1 + next()', '1 + 0'));
for (const compiler of [stage0, stage2]) evaluate(compiler, ['run', '-O3', file]);

for (const op of ['actor_recv_system()', 'actor_recv_system_until(0)']) {
  const source = `func main() -> Int
uses actors:
    let event = core.${op}
    return event.status
`;
  reject(source, /missing uses effect/);
  writeFileSync(file, source.replace('uses actors:', 'uses actors, runtime:'));
  for (const compiler of [stage0, stage2]) evaluate(compiler, ['check', file]);
}
console.log('Radix, separators, arithmetic, indentation and receive effects passed.');
