import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  chmodSync, existsSync, linkSync, mkdirSync, mkdtempSync, readFileSync, statSync,
  symlinkSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'format-'));
const file = join(dir, 'main.t4');
const nested = join(dir, 'src');
const other = join(nested, 'lib.tetra');
const hidden = join(dir, '.hidden');
const ignored = join(hidden, 'example.t4');
const raw = 'func main()->Int:\n  let x=1+2  \n  return x-3\n';
const canonical = 'func main() -> Int:\n    let x = 1 + 2\n    return x - 3\n';
mkdirSync(nested);
mkdirSync(hidden);
writeFileSync(ignored, raw);
writeFileSync(join(dir, 'Capsule.t4'), 'capsule Sample:\n    entry "main.t4"\n');
writeFileSync(file, raw);
chmodSync(file, 0o640);
writeFileSync(other, 'module lib\n\nfunc answer()->Int:\n  return 42\n');
symlinkSync(ignored, join(dir, 'link.t4'));
symlinkSync(dir, join(nested, 'alias'));
function cli(...args) {
  return evaluate(stage2, args);
}
function failure(...args) {
  const result = spawnSync(stage2, args, {
    encoding: 'utf8', env: { PATH: '' }, timeout: 8000,
  });
  assert.equal(result.status, 1, JSON.stringify(result));
  assert.equal(result.stdout, '');
  return result.stderr;
}

assert.equal(cli('fmt', file), canonical.trimEnd());
assert.equal(cli('fmt', file), evaluate(stage0, ['fmt', file]));
assert.equal(readFileSync(file, 'utf8'), raw);
// CLI misuse exits 2, distinct from invalid or unformatted source (1).
const empty = mkdtempSync(join(work, 'empty-format-'));
for (const compiler of [stage0, stage2]) {
  for (const [args, message] of [
    [[], 'fmt requires at least one path'],
    [['--write', '-check', file], 'fmt accepts only one of --check or --write'],
    [[dir], 'fmt stdout mode accepts exactly one file'],
    [[empty], 'fmt stdout mode accepts exactly one file'],
  ]) {
    const r = spawnSync(compiler, ['fmt', '--diagnostics=json', ...args], {
      encoding: 'utf8', env: { PATH: '' }, timeout: 8000,
    });
    assert.ifError(r.error);
    assert.equal(r.status, 2, r.stderr);
    assert.equal(r.stdout, '');
    const diag = JSON.parse(r.stderr);
    assert.equal(diag.code, 'TETRA0001');
    assert.equal(diag.severity, 'error');
    assert.equal(diag.message, message);
  }
  assert.equal(evaluate(compiler, ['fmt', '-check', empty]), '');
  assert.equal(evaluate(compiler, ['fmt', '--write=false', '--', file]), canonical.trimEnd());
  assert.equal(readFileSync(file, 'utf8'), raw);
}
const errors = failure('fmt', '--check', dir, nested, file);
assert.deepEqual(errors.trim().split('\n'), [file, other].map(p => p + ': not formatted'));
const diff = JSON.parse(failure('fmt', '--check', '--diagnostics=json', file));
assert.equal(diff.code, 'TETRA_FMT002');
assert.equal(diff.file, file);
assert.equal(diff.line, 1);
assert.equal(diff.column, 12);
assert.match(diff.hint, /--write/);
cli('fmt', '--write', dir);
cli('fmt', '--check', dir);
assert.equal(readFileSync(file, 'utf8'), canonical);
assert.equal(statSync(file).mode & 0o777, 0o640);
assert.equal(readFileSync(ignored, 'utf8'), raw);
assert.match(failure('fmt', '--write', join(dir, 'link.t4')), /regular file/);
assert.equal(existsSync(join(dir, '.tetra-edit.lock')), false);
const before = statSync(file).ino;
cli('fmt', '--write', file);
assert.equal(statSync(file).ino, before);
assert.equal(cli('run', file), '');
assert.match(cli('check', '--interface-only', other), /Checked/);
assert.match(cli('build', '--interface-only', other), /Interface-only/);
assert.match(failure('check', other), /missing main/);
assert.match(failure('check', '--diagnostics=toon', 'testdata/selfhost/invalid_thread.t4'),
  /^code: TETRA2101\nmessage: thread accesses shared mutable global/m);
const lifetime = 'testdata/selfhost/invalid_raw_escape.t4';
const diag = JSON.parse(failure('check', '--diagnostics', 'json', lifetime));
assert.equal(diag.code, 'TETRA2102');
assert.equal(diag.line, 9);
assert.equal(diag.column, 9);
assert.equal(diag.file, lifetime);
assert.equal(diag.severity, 'error');
writeFileSync(file, 'func main() -> Int:\n    print("hello")\n    return 0\n');
assert.equal(JSON.parse(failure('check', '--diagnostics=json', file)).code, 'TETRA2103');
const broken = 'func main() -> Int:\n    return (1\n';
writeFileSync(file, broken);
assert.match(failure('fmt', '--write', file), /unclosed delimiter/);
assert.equal(readFileSync(file, 'utf8'), broken);
for (const expression of ['([123)]', '[{42]}', ')(']) {
  const crossed = 'func main()->Int:\n  return ' + expression + '\n';
  writeFileSync(file, crossed);
  assert.match(failure('fmt', '--write', file), /delimiter/);
  assert.equal(readFileSync(file, 'utf8'), crossed);
}
const sample = join(mkdtempSync(join(work, 'diagnostics-')), 'main.t4');
function rejected(source, code, line, column, pattern) {
  writeFileSync(sample, source);
  const error = JSON.parse(failure('check', '--diagnostics=json', sample));
  assert.equal(error.file, sample);
  assert.equal(error.line, line);
  assert.equal(error.column, column);
  assert.equal(error.code, 'TETRA' + code);
  assert.match(error.message, pattern);
}
rejected(broken, '0001', 3, 1, /^expected \)$/);
rejected(broken.trimEnd(), '0001', 2, 14, /^expected \)$/);
assert.match(failure('check', '--diagnostics=toon', sample),
  /^code: TETRA0001\nmessage: expected \)/);
rejected('import nowhere.missing\n' + canonical, '0001', 1, 8,
  /^cannot open module nowhere\.missing$/);
rejected('func main() -> Int\nuses runtime:\n' +
  '    let task: task.i32 = core.task_spawn_i32("core.recv")\n' +
  '    return core.task_join_i32(task)\n', '2001', 3, 47, /unknown identifier/);
rejected('func main() -> Int\nuses imaginary:\n    return 0\n',
  '2103', 2, 6, /capability|effect/);
rejected('func work() -> Int uses budget budget(6):\n    return 2\n' +
  'func main() -> Int uses budget budget(5):\n    return work()\n',
  '2105', 4, 12, /caller budget/);
rejected('func main() -> Int\nuses budget:\n    return 0\n',
  '2105', 1, 6, /budget clause/);
rejected('func main() -> Int:\n    free(1)\n    return 0\n',
  '2101', 2, 5, /use drop/);
rejected('func edit(a: borrow Int, b: inout Int) -> Int:\n    b = a\n    return 0\n' +
  'func main() -> Int:\n    var a = 0\n    return edit(a, a)\n',
  '2101', 6, 20, /overlapping mutable borrow/);
rejected('func main() -> Int:\n    let f: fn(Int) -> Int = fn(x: Int) -> Int:\n' +
  '        return x\n    return f<Int>(42)\n', '2102', 4, 12, /type arguments/);
// A borrowed view cannot be stored beyond the caller. The backing ownership
// check must not mask the lifetime diagnostic for a global or an inout store.
const entry = '\n\nfunc main() -> Int:\n    return 0\n';
rejected('var saved: []u8\n\nfunc keep(xs: borrow []u8) -> Int:\n' +
  '    saved = xs\n    return 0' + entry, '2102', 4, 5, /global assignment/);
rejected('struct Box:\n    data: []u8\n\nvar saved: Box\n\nfunc keep(xs: borrow []u8) -> Int:\n' +
  '    saved = Box(data: xs)\n    return 0' + entry, '2102', 7, 5, /global assignment/);
rejected('func store(xs: borrow []u8?, out: inout []u8) -> Int:\n' +
  '    if let raw = xs:\n        out = raw\n    return 0' + entry,
  '2102', 3, 9, /inout assignment/);
rejected('func bad(xs: borrow []u8) -> []u8:\n    return xs' + entry,
  '2102', 2, 5, /cannot escape via return/);
rejected('func bad(xs: borrow []u8) -> []u8:\n    return xs.borrow()' + entry,
  '2101', 1, 30, /borrowed slice return requires '-> borrow \[\]u8' or '\.copy\(\)'/);
rejected('func bad(xs: borrow []u16) -> []u16:\n    let ys = xs\n    return ys' + entry,
  '2101', 1, 31, /borrowed slice return requires '-> borrow \[\]u16' or '\.copy\(\)'/);
rejected('func main() -> Int:\n    var n = 0\n    let add: fn() -> Int = fn() -> Int:\n' +
  '        n += 1\n        return n\n    let alias: fn() -> Int = add\n    return alias()\n',
  '2102', 4, 9, /mutable capture requires a direct local typed closure/);
rejected('func main() -> Int\nuses privacy:\n    return 0\n',
  '2104', 1, 6, /privacy clause/);
for (const prefix of ['// ', 'let s = "']) {
  const text = Buffer.from('func main() -> Int:\n    ' + prefix);
  const tail = Buffer.from((prefix.endsWith('"') ? '"' : '') + '\n    return 0\n');
  rejected(Buffer.concat([text, Buffer.of(0xf0, 0x80, 0x80, 0x83), tail]),
    '0001', 2, prefix.length + 5, /invalid UTF-8/);
}
const comments = 'func main()->Int:\n    /* first */ let x = 1 /* a\n      b */ + 2\n' +
  '    return x-3 // last /*\n';
writeFileSync(sample, comments);
cli('fmt', '--write', sample);
const saved = readFileSync(sample, 'utf8');
assert.match(saved, /\/\* first \*\/ let x = 1 \/\* a\n      b \*\/ \+ 2/);
assert.match(saved, /return x - 3 \/\/ last \/\*/);
cli('fmt', '--check', sample);
cli('run', sample);
const sorted = '// doc\nfunc main() -> Int uses mem, io, alloc:\n' +
  '    // retain the radix\n    let x = 0x00001au32\n    return (x as Int) - 26\n';
writeFileSync(sample, sorted);
cli('fmt', '--write', sample);
assert.match(readFileSync(sample, 'utf8'),
  /^\/\/ doc\nfunc main\(\) -> Int\nuses alloc, io, mem:\n    \/\/ retain the radix\n/);
assert.match(readFileSync(sample, 'utf8'), /let x = 0x1au32/);
cli('fmt', '--check', sample);
cli('run', sample);
const annotated = sorted.replace('mem, io', 'mem, /* annotation */ io');
writeFileSync(sample, annotated);
assert.match(failure('fmt', '--write', sample), /cannot reorder annotated effects/);
assert.equal(readFileSync(sample, 'utf8'), annotated);
for (const [guard, pattern] of [
  ['target="linux"', /unknown @cfg key/],
  ['target_os="linux", target_os="windows"', /duplicate @cfg key/],
  ['target_arch=""', /empty @cfg value/],
  ['memory_runtime="v1"', /memory_runtime expects/],
]) {
  const source = '@cfg(' + guard + ')\n' + canonical;
  writeFileSync(sample, source);
  for (const compiler of [stage0, stage2]) {
    assert.match(evaluate(compiler, ['check', sample], false), pattern);
  }
  assert.match(failure('fmt', '--write', sample), pattern);
  assert.equal(readFileSync(sample, 'utf8'), source);
}
const guarded = '@cfg(target_os="windows")\n@export("wrong")\n' +
  'func incompatible() -> Int:\n    return missing\n' +
  '@cfg(target_os="lin\\x75x")\n' + canonical;
writeFileSync(sample, guarded);
for (const compiler of [stage0, stage2]) evaluate(compiler, ['run', sample]);
const braced = 'struct Point { x: Int; y: Int; }\n' +
  'fun main() -> Int { let p = Point(x: 3, y: 5); return p.x + p.y - 8; }\n';
writeFileSync(sample, braced);
const flow = evaluate(stage0, ['fmt', sample]);
assert.equal(cli('fmt', sample), flow);
cli('fmt', '--write', sample);
assert.equal(readFileSync(sample, 'utf8'), flow + '\n');
cli('fmt', '--check', sample);
cli('run', sample);
const bracesAsValues = 'struct Pair<A, B> { a: A; b: B; }\n' +
  'struct Box { values: Pair<Int, Int>; }\n' +
  'func apply(f: fn() -> Int) -> Int {return f();}\n' +
  'func main() -> Int { let x = apply { 42 }; return x - 42; }\n';
writeFileSync(sample, bracesAsValues);
cli('fmt', '--write', sample);
assert.match(readFileSync(sample, 'utf8'), /values: Pair<Int, Int>/);
assert.match(readFileSync(sample, 'utf8'), /apply \{ 42 \}/);
cli('fmt', '--check', sample);
cli('run', sample);
writeFileSync(file, raw);
linkSync(file, join(dir, 'another.t4'));
assert.match(failure('fmt', '--write', file), /single link/);
assert.equal(readFileSync(file, 'utf8'), raw);
console.log('Formatting, atomic writes, interface checks and structured diagnostics passed.');
