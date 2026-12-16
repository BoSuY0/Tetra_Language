import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'interfaces-'));
const src = join(root, 'math.core.t4');
const target = join(root, 'math.core.t4i');
const call = (exe, ...args) => evaluate(exe, ['interface', ...args]);
const reject = (exe, ...args) => evaluate(exe, ['interface', ...args], false);
const out = path => ['-o', path, src];
const path = join(root, 'new', 'lib', 'api.t4i');
const source = 'module math.core\n\npub func add(a: Int, b: Int) -> Int:\n    return a + b\n\n' +
  'func hidden() -> Int:\n    return 2\n';
writeFileSync(src, source);
for (const exe of [stage0, stage2]) {
  reject(exe, '--check', ...out(path));
  assert.ok(!existsSync(join(root, 'new')));
  for (const bad of [[], [src, src], ['--unknown', src], ['--check=bad', src], [root]]) {
    reject(exe, ...bad);
  }
}
assert.equal(call(stage0, ...out(target)), 'Wrote interface: ' + target);
assert.equal(call(stage2, ...out(path)), 'Wrote interface: ' + path);
const bytes = readFileSync(target);
assert.deepEqual(readFileSync(path), bytes);
assert.equal(call(stage2, src), bytes.toString().trim());
assert.doesNotMatch(bytes.toString(), /hidden/);
const saved = statSync(path, {bigint: true}).mtimeNs;
writeFileSync(src, source.replace('hidden', 'helper').replace('a + b', 'b + a'));
for (const exe of [stage0, stage2]) {
  assert.equal(call(exe, '--check', src), 'Interface current: ' + target);
  assert.equal(call(exe, '-check=true', ...out(path)), 'Interface current: ' + path);
}
writeFileSync(src, source.replace('b: Int', 'b: Bool').replace('a + b', 'a'));
for (const exe of [stage0, stage2]) {
  assert.match(reject(exe, '--check', ...out(path)), /public API mismatch/);
  const diagnostic = reject(exe, '--diagnostics=json', '--check', src);
  assert.match(diagnostic, /"message":.*public API mismatch/);
}
assert.equal(statSync(path, {bigint: true}).mtimeNs, saved);
assert.deepEqual(readFileSync(path), bytes);
writeFileSync(src, source);
const prefix = '// t4i-hash: sha256:';
const body = bytes.toString().split('\n').slice(1).join('\n').replace('func add', 'func bad');
const forged = prefix + createHash('sha256').update(body).digest('hex') + '\n' + body;
for (const invalid of [body, bytes.toString().replace('func add', 'func bad'), forged, '']) {
  writeFileSync(target, invalid);
  for (const exe of [stage0, stage2]) reject(exe, '--check', src);
  assert.equal(readFileSync(target, 'utf8'), invalid);
}
console.log('Public API generation, visibility, read-only checks, stale and damaged files passed.');

// A declaration may use `return pair` even when the semantic contract
// permutes its borrow sources. Only the .t4i is visible to the consumer.
const producer = join(root, 'producer');
const consumer = join(root, 'consumer');
for (const dir of [join(producer, 'lib'), join(consumer, 'lib'), join(consumer, 'app')]) {
  mkdirSync(dir, {recursive: true});
}
const library = join(producer, 'lib', 'api.t4');
const api = join(consumer, 'lib', 'api.t4i');
const main = join(consumer, 'app', 'main.t4');
const check = ['check', '--interface-only', main];
const input = value => writeFileSync(library, 'module lib.api\n\n' + value.trim() + '\n');
const client = value => writeFileSync(main, 'module app.main\nimport lib.api as a\n\n' + value);
const begin = '// tetra-interface-contracts-v6-begin\n';
const end = '// tetra-interface-contracts-v6-end\n';
function decode(text) {
  const block = text.split(begin)[1].split(end)[0].replaceAll('// ', '');
  return JSON.parse(Buffer.from(block, 'base64url').toString());
}
function encode(text, contract) {
  const data = Buffer.from(JSON.stringify(contract)).toString('base64url');
  const lines = data.match(/.{1,76}/g).map(line => '// ' + line + '\n').join('');
  const source = text.slice(text.indexOf('\n') + 1, text.indexOf(begin));
  const body = source + begin + lines + end;
  return prefix + createHash('sha256').update(body).digest('hex') + '\n' + body;
}
function compare(value) {
  input(value);
  const contents = call(stage2, library) + '\n';
  assert.equal(contents.trim(), call(stage0, library));
  writeFileSync(api, contents);
  client('func main() -> Int:\n    return 0\n');
  for (const exe of [stage0, stage2]) evaluate(exe, check);
  return decode(contents).functions.map(f => f.contract);
}

const [swap] = compare(`
pub struct Pair:
    left: []u8
    right: []u8

pub func swap(pair: borrow Pair) -> borrow Pair:
    return Pair(left: pair.right.borrow(), right: pair.left.borrow())
`);
assert.deepEqual(swap.result.owner_summary.right, [{param_index: 0, param_path: 'left'}]);
function view(field) {
  client(`func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let left: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let right: []u8 = core.island_make_u8(second, 1)
        let pair: a.Pair = a.Pair(left: left, right: right)
        let result: a.Pair = a.swap(pair)
        drop(first)
        return result.${field}[0]
`);
}
view('right');
for (const exe of [stage0, stage2]) {
  assert.match(evaluate(exe, check, false), /consumed value|dropped island/);
}
view('left');
for (const exe of [stage0, stage2]) evaluate(exe, check);
const savedApi = readFileSync(api, 'utf8');
const altered = decode(savedApi);
assert.equal(encode(savedApi, altered), savedApi);
altered.functions[0].contract.result.owner_summary.right[0].param_path = 'right';
writeFileSync(api, encode(savedApi, altered));
assert.match(evaluate(stage2, check, false), /function contract digest mismatch/);

const [, wrapper] = compare(`
pub struct Box:
    task0: task.i32

pub enum Failure:
    case stopped(task.i32)

pub func fail(handle: task.i32) -> Int throws Failure
uses runtime:
    throw Failure.stopped(handle)

pub func wrap(input: Box) -> Int throws Failure
uses runtime:
    let alias: task.i32 = input.task0
    return try fail(alias)
`);
assert.deepEqual(wrapper.throws.resource_summary['$case0.payload0'],
  [{param_index: 0, param_path: 'task0'}]);
client(`func worker() -> Int:
    return 7

func main() -> Int
uses runtime:
    let handle: task.i32 = core.task_spawn_i32("worker")
    let box: a.Box = a.Box(task0: handle)
    return catch a.wrap(box):
    case a.Failure.stopped(other):
        core.task_join_i32(handle) + core.task_join_i32(other)
`);
for (const exe of [stage0, stage2]) {
  assert.match(evaluate(exe, check, false), /joined|consumed value/);
}
const [closure, maker] = compare(`
pub enum Failure:
    case bad

pub enum Choice:
    case some(fn(Int) -> Int throws Failure)
    case missing

pub struct Work:
    choice: Choice

pub func make() -> Work:
    let offset: Int = 3
    return Work(choice: Choice.some(fn(x: Int) -> Int throws Failure:
        return x + offset
    ))
`);
const callback = maker.result.callable.enum_payload_fields['choice#0:0'];
assert.equal(callback.symbol, closure.name);
assert.equal(callback.throws_type, 'lib.api.Failure');
assert.deepEqual(callback.escape_captures, [{name: 'offset', type: 'i32', mutable: false}]);
assert.deepEqual(closure.privacy.result.parameter_sources, [0, 1]);

const [optional] = compare(`
pub struct Buffer:
    bytes: []u8

pub func build(enabled: Bool, owner: island) -> Buffer?
uses alloc, islands, mem:
    var result: Buffer? = none
    if enabled:
        result = Buffer(bytes: core.island_make_u8(owner, 2))
    else:
        result = Buffer(bytes: core.island_make_u8(owner, 2))
    return result
`);
assert.deepEqual(optional.result.region_summary, {'$elem.bytes': 1});
assert.equal(optional.result.release_descriptor.kind, 'concrete');
assert.match(optional.release_lifecycle_unsupported, /aggregate transfer/);
const [identity] = compare(`
pub func identity<T>(value: T) -> T:
    return value
`);
assert.equal(identity.generic_arity, 1);
client('func main() -> Int:\n    return a.identity(17)\n');
for (const exe of [stage0, stage2]) evaluate(exe, check);

// An owned throw needs the matching local release root, in addition
// to a canonical descriptor from the producer.
input(`
pub func fail() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(2)
`);
const failure = call(stage2, library) + '\n';
assert.equal(failure.trim(), call(stage0, library));
writeFileSync(api, failure);
for (const [type, ok] of [['i32', false], ['u8', true]]) {
  client(`func main() -> Int
uses alloc, mem:
    let bytes: []${type} = core.make_${type}(2)
    return 0
`);
  for (const exe of [stage0, stage2]) {
    const output = evaluate(exe, check, ok);
    if (!ok) assert.match(output, /owned throw.*release descriptor/);
  }
}
const stalePool = decode(failure);
stalePool.release_descriptor_pool.descriptors[0].early_release_safe = false;
writeFileSync(api, encode(failure, stalePool));
assert.match(evaluate(stage2, check, false), /release descriptor pool digest mismatch/);
for (const invalid of [
  'pub func store(xs: consume []u8, out: inout []u8) -> Int:\n    out = xs\n    return 0',
  'pub func build(owner: island) -> []u8\nuses alloc, islands, mem:\n' +
  '    let alias: []u8 = core.island_make_u8(owner, 2)\n    return alias',
]) {
  input(invalid);
  for (const exe of [stage0, stage2]) reject(exe, library);
}
console.log('T4I checked projections, typed errors, closures, generics and ownership passed.');
