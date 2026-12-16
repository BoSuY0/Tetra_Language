import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'text-literals-'));
const file = join(dir, 'main.t4');

const ergonomics = 'cli/internal/cmd/fmt/testdata/ergonomics/main.t4';
const greeting = evaluate(stage0, ['run', '--allocator=global', ergonomics]);
assert.equal(greeting, "Hello, Zoë! count=13; '\\(' true quoted 26");
assert.equal(evaluate(stage2, ['run', '-O3', ergonomics]), greeting);

const raw = '    print(' + String.fromCharCode(96) + 'back\\(tick)' + String.fromCharCode(96) + ')';
const code = String.raw`module main
import lib.core.fmt as format

struct Part:
    number: Int

extension Part:
    func display(self: borrow Part, output: inout []u8) -> Int
    uses mem:
        sequence = sequence * 10 + self.number + 2
        return format.write_i64(self.number as i64, output)

impl Part: format.Display

var sequence: Int

func step(n: Int) -> Part:
    sequence = sequence * 10 + n
    return Part(number: n)

func main() -> Int
uses alloc, io, mem:
    let digits = "\(step(1))-\(step(2))\n"
    print(digits)
    if sequence != 1234:
        return 1
    let inner = "abc"
    let part = "x\(inner) \((4 + 1) /* ) */ * 2)"
    let nested = "nested=\(part)\n"
    print(nested)
    print(r"raw\(nope) ")
${raw}
    print("""
two
lines\n""")
    print("\u{1f98a}\x20\\(text)")
    if '\x73' != 's' || '\u{1f98a}' != '🦊':
        return 2
    return 0
`;
const expected = '1-2\nnested=xabc 10\nraw\\(nope) back\\(tick)\ntwo\nlines\n🦊 \\(text)';
writeFileSync(file, code);
for (const flag of ['-O0', '-O3']) {
  assert.equal(evaluate(stage2, ['run', flag, file]), expected);
}
// Tetra also permits borrowing a nested result directly until the outer call completes.
const inline = code.replace('\\(part)', '\\("x\\(inner) \\((4 + 1) /* ) */ * 2)")');
assert.notEqual(inline, code);
writeFileSync(file, inline);
assert.equal(evaluate(stage2, ['run', file]), expected);
writeFileSync(file, evaluate(stage2, ['fmt', file]) + '\n');
assert.equal(evaluate(stage2, ['run', file]), expected);

const callbacks = String.raw`func apply<T, U>(x: T, work: fn(T) -> U) -> U:
    return work(x)

func run(work: fn() -> Int) -> Int:
    return work()

func fold(add: Int = 4, work: fn(Int) -> Int) -> Int:
    return work(add)

func main() -> Int:
    let offset = 6
    let first = run { offset }
    let second = fold { it + first }
    let greater = apply(second) { it > 9 }
    let text = apply(first) { "ok" }
    let next = apply(2) { (it + 1) as i64 }
    if !greater || text != "ok" || next != 3i64:
        return 1
    return apply(1) { fold(2) { it + 1 } } - 3
`;
writeFileSync(file, callbacks);
assert.equal(evaluate(stage2, ['run', '-O3', file]), '');

for (const [expression, pattern] of [
  [String.raw`"\()"`, /empty string interpolation/],
  [String.raw`"\(1 2)"`, /unexpected token in string interpolation/],
  [String.raw`"\(3"`, /interpolation/],
  [String.raw`"\(Part(number: 2))"`, /requires Display/],
  [String.raw`"\u{d800}"`, /escape/],
  [String.raw`"\xzz"`, /escape/],
  ['run { "wrong" }', /type mismatch/],
  ['run { 1 2 }', /}/],
  ['bad { 7 }', /function parameter/],
  ['two { it }', /at most one/],
  ['run { it }', /unknown identifier/],
  ['run\n        { 42 }', /inconsistent indentation/],
]) {
  const prefix = callbacks.slice(0, callbacks.indexOf('func main'));
  writeFileSync(file, 'struct Part:\n    number: Int\n\n' + prefix + `
func two(f: fn(Int, Int) -> Int) -> Int:
    return f(1, 2)
func bad(x: Int) -> Int:
    return x
func main() -> Int
uses alloc, io, mem:
    let value = ${expression}
    return 0
`);
  assert.match(evaluate(stage2, ['check', file], false), pattern);
}
writeFileSync(file, 'func main() -> Int\nuses io:\n    print("\\(1)")\n    return 0\n');
assert.match(evaluate(stage2, ['check', file], false), /missing uses/);
console.log('Literal decoding, Display order, nested interpolation and trailing callbacks passed.');
