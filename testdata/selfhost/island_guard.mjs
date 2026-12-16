// Read the program's own named and anonymous mappings before and after the
// two scope exits. No invalid access is needed to verify the protection.
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'islands-guard-'));
function protectedPages(pid) {
  const data = readFileSync('/proc/' + pid + '/smaps', 'utf8');
  let size = 0, rss = 0;
  for (const map of data.split(/(?=^[0-9a-f]+-[0-9a-f]+ )/m)) {
    if (!/^[0-9a-f]+-[0-9a-f]+ ---p +0+ +00:00 +0 *$/m.test(map)) continue;
    size += Number(map.match(/^Size:\s+(\d+) kB/m)[1]);
    rss += Number(map.match(/^Rss:\s+(\d+) kB/m)[1]);
  }
  return {size, rss};
}

async function check(target, debug) {
  const file = join(dir, target + '-' + debug);
  const flags = ['--target', target, '--islands-debug=' + debug, '-O3', '-I', '.'];
  evaluate(stage2, ['build', ...flags, '-o', file, 'testdata/selfhost/island_guard.t4']);
  if (target === 'linux-x32') return;
  if (target === 'linux-x86' && !existsSync('/proc/sys/abi/vsyscall32')) return;
  const child = spawn(file, [], {env: {}, timeout: 5000});
  const closed = once(child, 'close');
  const gate = async () => {
    const [data] = await once(child.stdout, 'data', {signal: AbortSignal.timeout(3000)});
    assert.equal(data.toString(), 'ready');
    const metrics = protectedPages(child.pid);
    child.stdin.write('1');
    return metrics;
  };
  try {
    const initial = await gate();
    const final = await gate();
    assert.deepEqual(await closed, [0, null]);
    assert.equal(final.size - initial.size, debug ? 68 : 0);
    assert.equal(final.rss, initial.rss);
  } finally {
    if (child.exitCode === null) child.kill('SIGKILL');
    await closed;
  }
}

for (const target of ['linux-x64', 'linux-x86', 'linux-x32']) {
  await check(target, false);
  await check(target, true);
}
const debug = ['run', '--islands-debug', '-I', '.'];
const prefix = 'examples/cli/memory/islands/islands_';
function outcome(args, diagnostic = '') {
  const child = spawnSync(stage2, ['run', ...args], {env: {}, encoding: 'utf8', timeout: 5000});
  assert.ifError(child.error);
  assert.equal(child.status, diagnostic ? 70 : 0, args.join(' ') + ': ' + child.stderr);
  assert.equal(child.stdout, '');
  assert.equal(child.stderr, diagnostic ? diagnostic + '\n' : '');
}
const limits = join(dir, 'limits.t4');
for (const mode of ['-O0', '-O3']) {
  for (const option of ['--islands-debug', '--memory-runtime-v2']) {
    outcome([mode, option, prefix + 'overflow.tetra'], 'island_resource_exhausted');
  }
  for (const [capacity, length, why] of [
    [-1, 0, 'island_new_invalid'], [2147483632, 0, 'island_new_invalid'],
    [0, 0, ''], [0, 1, 'island_resource_exhausted'], [64, -1, 'island_resource_exhausted'],
    [9, 5, 'island_resource_exhausted'], [10, 5, ''],
  ]) {
    writeFileSync(limits, `func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner = core.island_new(${capacity})
        let bytes = core.island_make_u16(owner, ${length})
        let count = bytes.len
        drop(owner)
        return count - (${length})
`);
    outcome([mode, '--memory-runtime-v2', limits], why);
  }
  // A large scoped island must not exhaust the frame. Exiting the loop
  // must unmap each one, including the path with an explicit drop.
  writeFileSync(limits, `func main() -> Int uses alloc, islands, mem:
    island(0) as empty:
        let view = core.island_make_u8(empty, 0)
        if view.len != 0:
            return 1
    for i in 0..<32:
        island(8388608) as owner:
            var data = core.island_make_u8(owner, 8388608)
            data[8388607] = 42
            if data[8388607] != 42:
                return 2
            if i % 2 == 0:
                drop(owner)
    return 0
`);
  const large = join(dir, 'large');
  evaluate(stage2, ['build', mode, '--memory-runtime-v2', limits, '-o', large]);
  const run = spawnSync('prlimit', ['--as=33554432', '--', large], {timeout: 5000});
  assert.ifError(run.error);
  assert.equal(run.status, 0, String(run.stderr));
}
assert.match(evaluate(stage2, [...debug, prefix + 'double_free.tetra'], false),
  /cannot use dropped island resource/);
assert.match(evaluate(stage2, [...debug, '--target', 'wasm32-web',
  'testdata/selfhost/islands.t4'], false), /islands-debug requires/);

// Selecting the live sibling is valid (also executed with a 32 MiB limit).
// The same projection must still reject a dependency that was dropped.
const source = readFileSync('testdata/selfhost/island_ownership.t4', 'utf8');
function reject(search, replacement, reason) {
  const file = join(dir, 'lifetime.t4');
  assert.ok(source.includes(search));
  writeFileSync(file, source.replace(search, replacement));
  assert.match(evaluate(stage2, ['check', file], false), reason);
}
reject('pair.left[3]', 'pair.right[3]', /cannot use dropped island/);
reject('return 13', 'return unused.len', /cannot use dropped island/);
reject('return owner\n\nfunc create', `defer:
        drop(owner)
    return owner

func create`, /deferred cleanup/);
reject('drop(prior)', 'let again = reset(prior)\n        let value = a[3]',
  /cannot use consumed value/);
reject('drop(prior)', `let unused = core.island_reset(owner)`, /borrowed view is alive/);
reject('var a = core.island_make_u8(prior, 4)', `let expired = owner
        owner = try create(false)
        var a = core.island_make_u8(expired, 4)`, /cannot use dropped island/);

// An absent payload has no header to close. A present payload must still
// track the original owner, aliases and views across the call boundary.
const wrap = join(dir, 'optional.t4');
function checkWrap(mode, action, reason) {
  writeFileSync(wrap, `func wrap(owner: ${mode}island) -> island?:
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner = core.island_new(64)
        let result: island? = wrap(owner)
        ${action}
        return 0
`);
  assert.match(evaluate(stage2, ['check', wrap], false), reason);
}
checkWrap('', 'drop(result)\n        drop(owner)', /dropped island/);
checkWrap('borrow ', 'drop(result)', /cannot escape/);
checkWrap('consume ', 'drop(owner)', /use after move/);
checkWrap('', 'drop(result)\n        drop(result)', /use after move/);
checkWrap('', `if let active = result:
            let bytes = core.island_make_u8(active, 1)
            drop(result)
            return bytes[0]`, /dropped island/);

// Borrowed allocations inherit the caller's lifetime. They cannot be
// reclassified as independently owned heap fields or escape a closed owner.
for (const [action, reason] of [
  [`let duplicate = Pair(left: owner, right: owner)
        drop(duplicate)`, /more than one field/],
  [`let borrowed = view(owner)
        drop(owner)
        return borrowed[0]`, /dropped island/],
  [`let borrowed = view(owner)
        let packet = Packet(owner: owner, bytes: borrowed)
        drop(packet)`, /island view|borrowed fields/],
  [`let packet = Packet(owner: owner, bytes: core.make_u8(8))
        let moved = forward(packet)
        drop(packet)`, /use after move|consumed/],
]) {
  writeFileSync(wrap, `struct Pair:
    left: island
    right: island
struct Packet:
    owner: island
    bytes: []u8

func view(owner: borrow island) -> borrow []u8 uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(owner, 4)

func forward(packet: consume Packet) -> Packet:
    return packet

func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner = core.island_new(64)
        ${action}
    return 0
`);
  assert.match(evaluate(stage2, ['check', wrap], false), reason);
}
