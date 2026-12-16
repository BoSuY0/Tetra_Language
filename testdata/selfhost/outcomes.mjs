// Check payload shape, tag preservation, argument evaluation and rejection.
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const file = join(mkdtempSync(join(work, 'outcomes-')), 'main.t4');
const common = `struct Value:
    x: Int
    y: Int

var hits: Int

func more() -> Int?:
    hits += 1
    return 27

func choose(x: Int?) -> Int?:
    return x ?? more()

func read(x: Value?, y: Value?) -> Int:
    let pick = x ?? y
    if let point = pick:
        return point.x + point.y
    return -1

func defaults(n: Int = -2147483648, step: Int = 2u8) -> Int:
    if n != -2147483648:
        return -1
    return step

func lookup(n: Int) -> Int throws char:
    if n < 0:
        throw 'α'
    return n

func propagate(n: Int) -> Int throws char:
    return try lookup(n)

func score(n: Int) -> Int:
    return catch propagate(n):
    case 'α':
        42
    case _:
        -1

func main() -> Int:
    let first = choose(42)
    if (first ?? 0) != 42 || hits != 0:
        return 1
    let next = choose(none) ?? none
    if (next ?? 0) != 27 || hits != 1:
        return 2
    let pair: (u64, (i8, Int?)) = (4294967296u64, (-128i8, 5))
    let item = pair.1
    if pair.0 != 4294967296u64 || item.0 != -128i8 || (item.1 ?? 0) != 5:
        return 3
    if defaults() != 2 || defaults(step: 4) != 4:
        return 4
    if score(-1) != 42 || score(1) != 1:
        return 5
    if read(Value(y: 5, x: 2), none) != 7 || read(none, Value(x: 4, y: 3)) != 7:
        return 6
    return read(none, none) + 1
`;
writeFileSync(file, common);
for (const cc of [stage0, stage2]) {
  evaluate(cc, ['check', file]);
  for (const opt of ['-O0', '-O3']) evaluate(cc, ['run', opt, file]);
}

// Go accepts the declarations, but its lowering cannot represent these
// aggregate payloads. Check side effects and the actual selected arm.
writeFileSync(file, `struct Box:
    item: void
    n: Int

enum Event:
    case end(void)

var hits: Int

func notify() -> void:
    hits += 1
    return

func fail() -> Int throws (Int, Bool):
    throw (42, false)

func decode() -> Int:
    return catch fail():
    case (42, true):
        1
    case (42, false):
        0
    case _:
        2

func main() -> Int:
    let pair: (Int, void) = (2, notify())
    let wide: (u64, i8) = (4294967296, -128)
    if wide.0 != 4294967296u64 || wide.1 != -128i8:
        return 5
    let box = Box(item: notify(), n: 1)
    let event = Event.end(notify())
    if hits != 3 || pair.0 != 2 || box.n != 1:
        return 3
    match event:
    case Event.end(done):
        return decode()
    return 4
`);
for (const opt of ['-O0', '-O3']) evaluate(stage2, ['run', opt, file]);

for (const [decl, body, reason] of [
  ['struct R:\n    x: Int\n    x: Bool', '', /duplicate field/],
  ['struct R:\n    x: R?', '', /recursive record/],
  ['enum E:\n    case nested((Int, E))', '', /recursive record/],
  ['func f(x: Int, x: Int) -> Int:\n    return x', '', /duplicate parameter/],
  ['func f(x: Int = 1) -> Int:\n    return x', 'let y = f(2,)', /expected/],
  ['enum E:\n    case end', 'let y = E.end()', /no arguments/],
  ['enum E:\n    case value(u8)', 'let y = E.value(255 + 1)', /range/],
  ['', 'let y: u8? = -1', /range/],
  ['', 'let y = (1, 2).00', /tuple index/],
]) {
  writeFileSync(file, decl + '\nfunc main() -> Int:\n    ' + body + '\n    return 0\n');
  evaluate(stage0, ['check', file], false);
  assert.match(evaluate(stage2, ['check', file], false), reason);
}

console.log('Optional, tuple, default and typed error checks passed.');
