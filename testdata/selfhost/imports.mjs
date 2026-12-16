// Import identity must survive re-exports, split files and callback calls.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'imports-'));
for (const dir of ['app', 'math/core.parts', 'lib']) {
  mkdirSync(join(root, dir), { recursive: true });
}
const file = join(root, 'app/main.t4');
const library = join(root, 'math/core.t4');
const main = source => writeFileSync(file, 'module app.main\n' + source + '\n');
const run = cc => {
  evaluate(cc, ['check', file]);
  for (const opt of ['-O0', '-O3']) evaluate(cc, ['run', opt, file]);
};
const reject = (source, reason) => {
  main(source);
  assert.match(evaluate(stage2, ['check', file], false), reason);
};
writeFileSync(library, `module math.core
pub struct Vec:
    x: Int
pub const bias: Int = 2
pub val callback: fn(Int) -> Int = more
pub var change: fn(Int) -> Int = more
pub var state: Int = 4
pub func add(x: Int, y: Int) -> Int:
    return x + y
func hidden() -> Int:
    return 0
`);
writeFileSync(join(root, 'math/core.parts/more.t4'), `module math.core
pub func more(x: Int) -> Int:
    return add(x, bias)
pub func wrapper(x: Int) -> Int:
    return change(x)
`);
writeFileSync(join(root, 'lib/api.t4'), `module lib.api
pub import math.core.{add, Vec, bias, more, wrapper, callback, change, state}
`);
main(`import math.core.{Vec, add}
func main() -> Int:
    let p: Vec = Vec(x: 40)
    return add(p.x, 2) - 42`);
for (const cc of [stage0, stage2]) run(cc);
main(`import math.core.{callback, wrapper}
func apply(f: fn(Int) -> Int, n: Int) -> Int:
    return f(n)
func main() -> Int:
    return apply(callback, 38) + wrapper(0) - 42`);
for (const cc of [stage0, stage2]) run(cc);

main(`import lib.api.{add, more}
func main() -> Int:
    return add(more(38), 2) - 42`);
evaluate(stage0, ['check', file]);
run(stage2);
main(`import lib.api as m
func main() -> Int:
    let p: m.Vec = m.Vec(x: 38)
    return m.callback(p.x) + m.bias - 42`);
run(stage2);

const entry = '\nfunc main() -> Int:\n    return 0';
reject('import math.core.{hidden}' + entry, /private declaration/);
reject('import math.core.{missing}' + entry, /unknown identifier/);
reject('import math.core.{add, add}' + entry, /duplicate import alias/);
reject('import math.core as m\nimport math.core.{add}' + entry, /duplicate import path/);
reject('import math.core as main' + entry, /conflicts with declaration/);
reject('import lib.api.{state}' + entry.replace('0', 'state'), /imported mutable global/);
for (const [line, name] of [['math.core as m', 'm.change'], ['lib.api.{change}', 'change']]) {
  for (const body of [`return ${name}(40)`, `let local = ${name}\n    return local(40)`]) {
    reject(`import ${line}\nfunc main() -> Int:\n    ${body}`, /imported mutable function-typed/);
  }
}
reject('val cb: fn(Int) -> Int = cb' + entry, /uninitialized global function address/);
// Unreachable imports must still pass ownership checks. Exercise both the
// direct import and a second module which only re-exports a different name.
const leaf = join(root, 'lib/leaf.t4');
writeFileSync(join(root, 'lib/wrapper.t4'), 'module lib.wrapper\npub import lib.leaf.{value}\n');
const header = 'module lib.leaf\npub func value() -> Int:\n    return 42\n';
for (const route of ['leaf', 'wrapper']) {
  main('import lib.' + route + ' as api' + entry.replace('0', 'api.value() - 42'));
  writeFileSync(leaf, header + `func hidden(xs: borrow []u8) -> []u8:
    return xs
`);
  for (const cc of [stage0, stage2]) {
    for (const args of [['check'], ['build', '-O0', '-o', join(root, 'bad')]]) {
      assert.match(evaluate(cc, [...args, file], false), /borrow/);
    }
  }
  writeFileSync(leaf, header + `func hidden(xs: borrow []u8) -> borrow []u8:
    return xs
`);
  run(stage2);
}
writeFileSync(library, 'module other.core\npub const value: Int = 1\n');
reject('import math.core as m' + entry, /module name differs from import path/);

main(`const bits: [2]Bool = [true, false]
const words: []isize = [-42isize, 42isize]
const limits: []i64 = [-9223372036854775808i64, 9223372036854775807i64]
const data = [1, 2]
func main() -> Int:
    var local = data
    local[0] = 8
    if local[0] != 8 || data[0] != 1 || !bits[0] || bits[1]:
        return 1
    var clone = limits
    clone[0] = limits[1]
    if clone[0] != 9223372036854775807i64 || limits[0] != -9223372036854775808i64:
        return 2
    unsafe:
        let p = data.ptr
        p.write(7)
        if p.read() != 7 || data[0] != 1:
            return 3
    if words[0] != -42isize || words[1] != 42isize:
        return 4
    return 0`);
run(stage2);
reject('const data: [2]Int = [1]' + entry, /constant array length mismatch/);
reject('const data: []u32 = [-1]' + entry, /constant table element type mismatch/);
reject('const data = [1, 2]' + entry.replace('return 0', 'let p = data.ptr\n    return 0'),
       /pointer requires unsafe/);
reject('const data = [1, 2]' + entry.replace('return 0', 'data[0] = 8\n    return 0'),
       /assignment to read-only binding/);
reject('const data: []Int = [1, 2]' + entry.replace('return 0', 'drop(data)\n    return 0'),
       /cannot move borrowed or global storage/);
reject(`const data: []Int = [1, 2]
func view() -> []Int:
    return data` + entry, /borrowed slice return/);
reject('@inline(never)\nvar n: Int = 1' + entry, /attribute does not apply/);
main(`typealias Count = Int
property n: Count = 40
property initial: Int
func main() -> Int:
    return initial + n - 40`);
for (const cc of [stage0, stage2]) run(cc);
reject('property n: Int = 40' + entry.replace('return 0', 'n += 2\n    return n'),
       /assignment to read-only property/);
reject(`property n: Int
func update(x: inout Int) -> Int:
    x = 2
    return x
func main() -> Int:
    return update(n)`, /inout requires a mutable binding/);
