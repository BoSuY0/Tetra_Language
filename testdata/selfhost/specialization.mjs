// Exercise open types across nested calls, extension methods and protocol boundaries.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'specialize-'));
for (const dir of ['app', 'math']) mkdirSync(join(root, dir));
const file = join(root, 'app/main.t4');

function run(source) {
  writeFileSync(file, source);
  for (const cc of [stage0, stage2]) {
    evaluate(cc, ['check', file]);
    for (const opt of ['-O0', '-O3']) evaluate(cc, ['run', opt, file]);
  }
}

function invalid(source, reason) {
  writeFileSync(file, source);
  evaluate(stage0, ['check', file], false);
  assert.match(evaluate(stage2, ['check', file], false), reason);
}

const pack = `struct Box<A, B, C, D>:
    value: D
protocol Has:
    type Item
    func get(self: Self) -> Self.Item

impl <A, B, C, D> Box<A, B, C, D>: Has:
    type Item = D
extension <A, B, C, D> Box<A, B, C, D>:
    func get(self: Box<A, B, C, D>) -> D:
        return self.value
    func choose<U>(self: Box<A, B, C, D>, other: U) -> U:
        let item: D = self.value
        return other

func extract<T: Has>(v: T) -> T.Item:
    return T.get(v)

func last<A, B, C, D>(a: A, b: B, c: C, d: D) -> D:
    return d

func main() -> Int:
    let x = Box<Bool, Bool, Bool, Int>(value: 42)
    let y = Box<Bool, Bool, Bool, Bool>(value: true)
    let f: fn(Bool, Bool, Bool, Int) -> Int = last
    if !extract(y) || !x.choose(true):
        return 1
    return f(true, false, extract(y), last(1, x, y, y.choose(extract(x)))) - 42
`;
run(pack);
invalid(pack.replace('type Item = D', 'type Item = Bool'), /protocol result mismatch/);
invalid(pack.replace('last(1, x, y,', 'last<Int, Int, Int, Int>(1, x, y,'), /type mismatch/);

const mapped = `struct Vec:
    x: Int
protocol Mapping:
    func map(self: Self, n: Self.Input) -> Self.Output
    type Input
    type Output
extension Vec:
    func map(self: Vec, n: Int) -> Bool:
        return self.x == n
impl Vec: Mapping:
    type Output = Bool
    type Input = Int
func apply<T: Mapping>(v: T, n: T.Input) -> T.Output:
    let item: T.Input = n
    return T.map(v, item)
func main() -> Int:
    let answer: Bool = apply(Vec(x: 42), 42)
    if answer:
        return 0
    return 1
`;
run(mapped);
invalid(mapped.replace('type Input = Int', 'type Output = Int'), /duplicate associated type/);
invalid(mapped.replace('    type Output = Bool\n', ''), /missing associated type/);
invalid(mapped.replace('type Input = Int', 'type Other = Int'), /unknown associated type/);
invalid(mapped.replace('self: Vec', 'self: borrow Vec'), /protocol parameter mismatch/);

const asyncMethod = `struct Vec:
    x: Int
protocol Reader:
    async func read(self: Vec) -> Int
impl Vec: Reader
extension Vec:
    async func read(self: Vec) -> Int:
        return self.x
func main() -> Int:
    return 0
`;
writeFileSync(file, asyncMethod);
for (const cc of [stage0, stage2]) evaluate(cc, ['check', file]);
invalid(asyncMethod.replace('async func', 'func'), /protocol async marker mismatch/);
invalid(asyncMethod.replaceAll('async func', 'func').replace('read(', 'read<T>('),
        /generic parameter count/);
invalid('func f(x: move Int) -> Int:\n    return x\nfunc main() -> Int:\n    return 0\n',
        /move requires a bare function type parameter/);

writeFileSync(join(root, 'math/core.t4'), `module math.core
pub struct Vec:
    x: Int
pub protocol Reader:
    func read(self: Vec) -> Int
`);
writeFileSync(join(root, 'math/extra.t4'), `module math.extra
import math.core as c
pub extension c.Vec:
    func read(self: c.Vec) -> Int:
        return self.x
`);
run(`module app.main
import math.core as c
import math.extra as e
impl c.Vec: c.Reader
func read<T: c.Reader>(v: T) -> Int:
    return T.read(v)
func main() -> Int:
    let v = c.Vec(x: 42)
    return read(v) - 42
`);
