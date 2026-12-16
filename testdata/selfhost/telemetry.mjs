import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, statSync } from 'node:fs';
import { symlinkSync, writeFileSync } from 'node:fs';
import { basename, join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'telemetry-'));
const flags = ['--emit-runtime-heap-telemetry', '--runtime-heap-telemetry-dir', root];
const sample = name => 'testdata/selfhost/' + name + '.t4';
const output = exe => join(root, basename(exe) + '.heap.json');
let n = 0;

function compile(file, args = flags, ok = true) {
  const path = join(root, 'app "quoted" ' + (++n));
  const result = evaluate(stage2, ['build', '-O3', '-I', '.', ...args, file, '-o', path], ok);
  if (ok) {
    assert.equal(existsSync(output(path)), false);
    return path;
  }
  assert.equal(existsSync(path), false);
  return result;
}

function execute(path, status) {
  const r = spawnSync(path, [], { env: {}, cwd: work, encoding: 'utf8', timeout: 5000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status, status, r.stderr);
  return r.stderr;
}

function measure(path, status = 0) {
  assert.equal(execute(path, status), '');
  assert.equal(statSync(output(path)).mode & 0o777, 0o600);
  const data = JSON.parse(readFileSync(output(path), 'utf8'));
  assert.equal(data.schema, 'tetra.runtime.heap_telemetry.v1');
  assert.equal(data.target, 'linux-x64');
  assert.equal(data.method, 'tetra_linux_x64_heap_telemetry_v1');
  assert.equal(data.program, basename(path));
  assert.equal(data.exit_status, status);
  assert.equal(data.heap_total_alloc_bytes, data.bytes_requested);
  assert.equal(data.actor_snapshot_record_count, data.domain_bytes.length - 1);
  assert.ok(data.heap_current_bytes <= data.heap_peak_bytes);
  assert.ok(data.heap_peak_bytes <= data.bytes_requested);
  assert.deepEqual(data.domain_bytes[0], {
    domain_id: 'process', kind: 'process', requested_bytes: data.bytes_requested,
    reserved_bytes: data.bytes_reserved, current_bytes: data.heap_current_bytes,
    peak_bytes: data.heap_peak_bytes,
  });
  return data;
}

const stack = sample('frame_storage');
const plain = compile(stack, []);
execute(plain, 0);
assert.equal(existsSync(output(plain)), false);
assert.ok(!readFileSync(plain).includes('tetra.runtime.heap_telemetry'));
const tracked = compile(stack, flags.concat('--fail-if-heap'));
const empty = measure(tracked);
assert.equal(empty.heap_allocation_count, 0);
assert.equal(empty.heap_peak_bytes, 0);
assert.equal(empty.bytes_reserved, 0);
assert.equal(empty.actor_snapshot_record_count, 0);
const original = readFileSync(output(tracked));
assert.match(execute(tracked, 125), /runtime heap telemetry/);
assert.deepEqual(readFileSync(output(tracked)), original);
const linked = compile(stack);
symlinkSync(output(tracked), output(linked));
assert.match(execute(linked, 125), /runtime heap telemetry/);
assert.deepEqual(readFileSync(output(tracked)), original);

const held = measure(compile(sample('heap_lifetime')));
assert.ok(held.heap_allocation_count > 3000);
assert.ok(held.heap_peak_bytes > 1048576 && held.heap_peak_bytes < 2 * 1048576);
assert.equal(held.heap_current_bytes, 0);
assert.equal(held.bytes_reserved, 0);
const leaf = measure(compile(sample('heap_leaf')));
assert.equal(leaf.heap_allocation_count, 160);
assert.equal(leaf.heap_total_alloc_bytes, 80 * leaf.heap_peak_bytes);
assert.equal(leaf.heap_current_bytes, 0);
assert.equal(leaf.bytes_reserved, 0);

// Six arrays overlap at maximum depth. A sibling takes the place of the
// last one after return, while all ancestors remain charged.
const nested = measure(compile(sample('heap_nested')));
const stride = 131072 + 16;
assert.equal(nested.heap_allocation_count, 64 * 11);
assert.equal(nested.heap_peak_bytes, 6 * stride);
assert.equal(nested.bytes_requested, 64 * 11 * stride);
assert.equal(nested.heap_current_bytes, 0);
assert.equal(nested.bytes_reserved, 0);

// The fixed-size loop uses its own frame. Only a single dynamic allocation
// may remain live across all 96 iterations, including the continue edges.
const loop = measure(compile(sample('heap_iteration')));
assert.equal(loop.heap_allocation_count, 96);
assert.equal(loop.heap_peak_bytes, 1048576 + 95 + 16);
assert.equal(loop.bytes_requested, (1048576 + 16) * 96 + 95 * 48);
assert.equal(loop.heap_current_bytes, 0);
assert.equal(loop.bytes_reserved, 0);

const workers = measure(compile(sample('worker_pool'), flags.concat('--actor-workers=4')));
assert.equal(workers.actor_live_count, 1);
assert.equal(workers.actor_snapshot_record_count, 4);
const actors = workers.domain_bytes.slice(1);
assert.equal(actors.reduce((sum, a) => sum + a.copy_count, 0), 6);
for (const a of actors) {
  assert.equal(a.kind, 'actor');
  assert.match(a.domain_id, /^domain:actor:\d+$/);
  assert.ok(a.peak_bytes > 0 && a.bytes_copied > 0);
  assert.equal(a.current_bytes, a.mailbox_current_bytes + a.stack_live_bytes);
  assert.equal(a.mailbox_current_bytes, 0);
  assert.equal(a.stack_reserved_bytes, a.stack_live_bytes + a.stack_retained_bytes);
}

const src = join(root, 'wave.t4');
// Messages include an accepted copy, a rejected copy and an unread one.
// The scheduler owns snapshots; the sender and receiver own separate text.
writeFileSync(src, `enum Message:
    case line(String)
    case lost

func main() -> Int uses alloc, mem, actors:
    for i in 0..<256:
        if core.send_typed(core.self(), Message.line("ok".copy())) != 0:
            return 1
        if core.send_typed(core.self(), Message.line("overfull".copy())) != -2:
            return 2
        let incoming = core.recv_typed<Message>()
        match incoming:
        case Message.line(text):
            if text.len != 2 || text[0] != 111 || text[1] != 107:
                return 3
        case Message.lost:
            return 4
    return core.send_typed(core.self(), Message.line("unread".copy()))
`);
for (const count of [1, 2]) {
  const data = measure(compile(src, flags.concat('--actor-limit=4', '--actor-mailbox-depth=1',
    '--actor-workers=' + count)));
  assert.ok(data.heap_total_alloc_bytes > data.heap_peak_bytes * 100);
  assert.equal(data.heap_current_bytes, 0);
  assert.equal(data.bytes_reserved, 0);
  const inbox = data.domain_bytes[1];
  assert.equal(inbox.copy_count, 257);
  assert.ok(inbox.mailbox_peak_bytes > 0);
  assert.equal(inbox.mailbox_current_bytes, 0);
}

const thread = `func worker(value: Int) -> Int uses mem:
    return value
func main() -> Int uses alloc, mem, tasks:
    let scope = core.task_scope_open(-1)
`;
writeFileSync(src, thread + `    let first = core.start_thread(scope, worker(41))
    let pending = core.start_thread(scope, worker(42))
    let refused = core.start_thread(scope, worker(43))
    let full = core.join_thread(scope, refused)
    if full.error != 3 || full.value != 0:
        return 1
    let saved = core.join_thread(scope, first)
    for i in 0..<96:
        let next = core.start_thread(scope, worker(i))
        let reply = core.join_thread(scope, next)
        if reply.error != 0 || reply.value != i:
            return 2
    if core.task_scope_close(scope) != 0 || saved.error != 0 || saved.value != 41:
        return 3
    return 0
`);
// The worker limit includes the main thread and two running children.
const tickets = measure(compile(src, flags.concat('--actor-workers=3')));
assert.ok(tickets.heap_total_alloc_bytes > tickets.heap_peak_bytes * 20);
assert.equal(tickets.heap_current_bytes, 0);
for (const file of [sample('heap_workers'), 'examples/cli/stdlib/scoped_channels.tetra',
  'examples/cli/stdlib/scoped_threads.tetra']) {
  assert.equal(measure(compile(file)).heap_current_bytes, 0);
}

// Reusing a block never revives an expired worker or scope identity.
for (const body of [
  `let ticket = core.start_thread(scope, worker(1))
    let joined = core.join_thread(scope, ticket)
    let next = core.start_thread(scope, worker(2))
    let stale = core.join_thread(scope, ticket)
    if stale.error != 3 || stale.value != 0 || core.join_thread(scope, next).value != 2:
        return 1
    return core.task_scope_close(scope)`,
  `let ticket = core.start_thread(scope, worker(1))
    let other = core.task_scope_open(-1)
    let wrong = core.join_thread(other, ticket)
    if wrong.error != 3 || wrong.value != 0 || core.join_thread(scope, ticket).value != 1:
        return 1
    return core.task_scope_close(other) + core.task_scope_close(scope)`,
  `let status = core.task_scope_close(scope)
    let other = core.task_scope_open(-1)
    let invalid = core.start_thread(scope, worker(1))
    if core.join_thread(other, invalid).error != 3 || core.task_scope_close(scope) != 3:
        return 1
    return core.task_scope_close(other)`,
  `let ticket = core.start_thread(scope, worker(9))
    if core.task_scope_cancel(scope) != 0 || core.task_scope_cancel(scope) != 0:
        return 1
    let stopped = core.start_thread(scope, worker(2))
    if core.join_thread(scope, stopped).error != 3 || core.join_thread(scope, ticket).value != 9:
        return 2
    if core.task_scope_close(scope) != 0 || core.task_scope_cancel(scope) != 3:
        return 3
    return core.task_scope_close(scope) - 3`,
  `if core.task_scope_close(scope) != 0:
        return 1
    let expired = core.task_scope_open(0)
    let invalid = core.start_thread(expired, worker(1))
    if core.join_thread(expired, invalid).error != 3 || core.task_scope_close(expired) != 3:
        return 2
    let deadline = 2147483646
    let bounded = core.task_scope_open(deadline)
    let refused = core.start_thread(bounded, worker(2))
    if core.join_thread(bounded, refused).error != 3:
        return 3
    return core.task_scope_close(bounded)`,
]) {
  writeFileSync(src, thread + '    ' + body + '\n');
  assert.equal(measure(compile(src)).heap_current_bytes, 0);
}

const wave = Array.from({ length: 48 }, (_, i) => i);
writeFileSync(src, `func done() -> Int:
    return 0

func main() -> Int
uses actors:
${wave.map(i => '    let p' + i + ' = core.spawn("done")').join('\n')}
${wave.map(i => '    let w' + i + ' = core.actor_wait(p' + i + ')').join('\n')}
    return 7
`);
const done = measure(compile(src), 7);
assert.equal(done.actor_live_count, 1);
assert.equal(done.actor_snapshot_record_count, wave.length + 1);
const sum = key => done.domain_bytes.slice(1).reduce((s, a) => s + a[key], 0);
assert.equal(sum('stack_live_bytes'), 0);
assert.ok(sum('stack_retained_bytes') <= 8 * 131072);
assert.equal(sum('stack_retained_bytes') + sum('stack_released_bytes'), 48 * 131072);

writeFileSync(src, `func fetch(n: Int) -> Int
uses mem, alloc:
    let data = core.make_u8(n)
    return data[n] as Int

func main() -> Int
uses mem, alloc:
    return fetch(8)
`);
assert.equal(measure(compile(src), 70).heap_allocation_count, 1);
assert.match(compile(stack, flags.slice(0, 1), false), /expected.*telemetry/);
assert.match(compile(stack, flags.slice(1), false), /expected.*telemetry/);
assert.match(compile(stack, flags.concat('--target', 'linux-arm64'), false), /Linux x64/);
assert.match(compile(stack, flags.concat('--allocator=arena'), false), /Linux x64/);
assert.match(compile(stack, flags.slice(0, 2).concat(src), false), /existing.*directory/);
console.log('runtime heap telemetry: stack, release, actors, trap and file access passed');
