import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, nativeSeed, stage0, stage2, work } from './cli.mjs';

const file = join(mkdtempSync(join(work, 'patterns-')), 'main.t4');

const types = `enum Item:
    case one(Int)
    case pair(Int, Int)
    case ended
    case letter(char, Bool, f32)

enum Parcel:
    case item(Item)
    case point((Int, Int))
    case optional(Int?)
    case empty
`;
const program = types + `
var visits: Int

func score(p: Parcel) -> Int:
    visits += 1
    return match p:
    case Parcel.point((1, a) | (a, 1)) if a > 0:
        a
    case Parcel.item(Item.pair(2, n) | Item.one(n)) if n != 0:
        n + 3
    case Parcel.optional(none) | Parcel.item(Item.ended):
        7
    case Parcel.item(Item.letter('α'..='ω', true, 1.5)):
        9
    case Parcel.optional(some(-2..=3)):
        11
    case _:
        0

func tuple_case(p: (Int, (Int, Bool))) -> Int:
    return match p:
    case (1, (a, true)) | (a, (2, false)) if a > 0:
        a
    case _:
        0

func measured(x: f64) -> Int:
    return match x:
    case -1.5 | 1.5:
        1
    case _:
        0

func overlap(x: Int) -> Int:
    return match x:
    case 2..<5:
        1
    case 3 | 5:
        2
    case 7..<7:
        3
    case _:
        0

func update() -> Int:
    defer:
        for i in 0..<8:
            if i == 1:
                continue
            if i == 5:
                break
            visits += 1
    return visits

func main() -> Int:
    if score(Parcel.point((1, 4))) != 4 || score(Parcel.point((5, 1))) != 5:
        return 1
    if score(Parcel.item(Item.pair(2, 4))) != 7 || score(Parcel.item(Item.one(3))) != 6:
        return 2
    if score(Parcel.optional(none)) != 7 || score(Parcel.empty) != 0:
        return 3
    if score(Parcel.item(Item.letter('β', true, 1.5f32))) != 9:
        return 4
    if score(Parcel.item(Item.letter('λ', false, 1.5f32))) != 0:
        return 5
    if score(Parcel.optional(-2)) != 11 || score(Parcel.item(Item.one(0))) != 0:
        return 6
    if tuple_case((1, (8, true))) != 8 || tuple_case((6, (2, false))) != 6:
        return 7
    if measured(-1.5) != 1 || measured(0.0) != 0:
        return 8
    if overlap(3) != 1 || overlap(5) != 2 || overlap(7) != 0:
        return 9
    if update() != 10 || visits != 14:
        return 10
    return 0
`;
writeFileSync(file, program);
for (const cc of [stage0, stage2]) {
  evaluate(cc, ['check', file]);
  for (const tier of ['-O0', '-O3']) evaluate(cc, ['run', tier, file]);
}

// Go misclassifies 4294967295 here. Verify the full width of both bounds,
// including the exclusive upper endpoint, independently of that result.
writeFileSync(file, `func classify(x: u64) -> Int:
    return match x:
    case 4294967296u64..<18446744073709551615u64:
        1
    case 18446744073709551615u64:
        2
    case _:
        0

func main() -> Int:
    if classify(4294967295u64) != 0 || classify(4294967296u64) != 1:
        return 1
    if classify(18446744073709551614u64) != 1 || classify(18446744073709551615u64) != 2:
        return 2
    return 0
`);
evaluate(stage0, ['check', file]);
for (const tier of ['-O0', '-O3']) evaluate(stage2, ['run', tier, file]);

function reject(source, diagnostic) {
  writeFileSync(file, types + source + '\nfunc main() -> Int:\n    return 0\n');
  evaluate(stage0, ['check', file], false);
  assert.match(evaluate(stage2, ['check', file], false), diagnostic);
}
for (const [type, pattern, message] of [
  ['Item', 'Item.one(x)', /duplicate local/],
  ['Item', 'Item.pair(a, a)', /duplicate local/],
  ['Item', 'Item.one(n) | Item.pair(a, _)', /same names and types/],
  ['Item', 'Item.one(n) | Item.ended', /same names and types/],
  ['Item', 'Item.one(n) | Item.letter(n, _, _)', /same names and types/],
  ['Parcel', 'Parcel.point((a, a))', /duplicate local/],
  ['(String, Int)', '(text, n)', /plain value/],
  ['(Int, Int)', '(1, 2, 3)', /expected/],
  ['u64', '1', /type mismatch/],
  ['Int', '1..=true', /range bound/],
  ['Int', '_ if false', /default must be last/],
  ['f64', '1.0..=2.0', /range pattern/],
]) {
  reject(`func fail_case(x: ${type}) -> Int:
    return match x:
    case ${pattern}:
        1
    case _:
        0`, message);
}
reject(`func fail_case(x: Int) -> Int:
    match x:
    return 1`, /expected a match case/);
reject(`func fail_case(x: Int) -> Int:
    for i in 0..<x:
        defer:
            break
    return 1`, /loop control outside loop/);
reject(`func fail_case(x: u32) -> Int:
    if x:
        return 1
    return 0`, /condition/);
const siblings = `func fail_case(flag: Bool) -> Int:
    if flag:
        let n = 1
    else:
        let n = 2
    return 0`;
// Go reserves a local for the function. Native also accepts two
// same-typed bindings in disjoint blocks (see lifetimes.mjs).
writeFileSync(file, siblings + '\nfunc main() -> Int:\n    return fail_case(false)\n');
evaluate(stage0, ['check', file], nativeSeed);
evaluate(stage2, ['run', '-O3', file]);
reject(siblings.replace('n = 2', 'n = true'), /duplicate local/);
reject(siblings.replace('if flag:', 'let n = 3\n    if flag:'), /duplicate local/);
reject(`func fail_case(n: Int) -> Int:
    for n in 1..=2:
        return n
    return 0`, /duplicate local/);
reject(`func fail_case(x: Int?) -> Int:
    if let some(1) = x:
        return 1
    return 0`, /optional binding/);
console.log('Nested patterns, typed alternatives, ranges and defer control passed.');
