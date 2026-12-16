import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { availableParallelism } from 'node:os';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const input = name => 'testdata/selfhost/' + name + '.t4';
const root = mkdtempSync(join(work, 'actors-'));
function run(name, ...flags) {
  assert.equal(evaluate(stage2, ['run', '-I', '.', ...flags, input(name)]), '');
}
for (const mode of ['-O0', '-O3']) {
  run('worker_pool', mode, '--actor-workers=4', '--actor-limit', '4');
  if (availableParallelism() >= 4) run('worker_pool', mode, '--actor-limit=4');
  run('actor_owner', mode, '--actor-limit=3');
  run('actor_mail', mode, '--actor-limit=4', '--actor-workers=2', '--actor-mailbox-depth=1');
  run('actor_owner', mode, '--actor-workers=3', '--actor-limit=3');
  run('actor_mailbox', mode, '--actor-workers=2', '--actor-mailbox-bytes=4096',
    '--actor-mailbox-depth=43');
  run('futures', mode, '--actor-workers=4');
  for (const sample of ['scoped_jobs', 'stopped_scope']) {
    run(sample, mode, '--actor-workers=3', '--actor-limit=5');
    run(sample, mode, '--target=linux-x86', '--deterministic-clock');
  }
}
run('actor_pressure', '-O3', '--actor-limit=10241', '--actor-workers=4',
  '--actor-mailbox-depth=12288');

// Make each child park before spawning the next one. If a parked child
// and its successor share a dispatcher, the first blocking kernel read
// prevents the parent from receiving all three distinct thread IDs.
if (availableParallelism() >= 4) {
  const fixture = readFileSync(input('worker_pool'), 'utf8');
  const start = '    let sent = core.send_msg(child, arrival[1], release[0])';
  assert.ok(fixture.includes(start) && fixture.includes('    let c = start()'));
  const parked = fixture.replace('uses actors:\n    let child', 'uses actors, io:\n    let child')
    .replace(start, `    while core.actor_status_raw(child).status_code != 3:
        linux.syscall0(24u64)`)
    .replace('    let c = start()', `    let c = start()
    core.send_msg(a, arrival[1], release[0])
    core.send_msg(b, arrival[1], release[0])
    core.send_msg(c, arrival[1], release[0])`);
  const fixturePath = join(root, 'parked.t4');
  writeFileSync(fixturePath, parked);
  evaluate(stage2, ['run', '-I', '.', '-O3', '--actor-limit=4', fixturePath]);
}

const file = join(root, 'bounds.t4');
function check(source, ...flags) {
  writeFileSync(file, 'module bounds\n' + source);
  assert.equal(evaluate(stage2, ['run', '-O3', ...flags, file]), '');
}

// The frozen actor_state sample replies just before returning. A reply does not
// synchronize with exit on another thread. Keep its payload and reap assertions
// and check the actual exit as well, including repeated slot reuse.
const state = readFileSync(input('actor_state'), 'utf8');
const reap = '        if core.actor_reap(worker)';
assert.ok(state.includes(reap));
const observed = state.replace(reap, `        let done = core.actor_wait_until(worker, core.deadline_ms(200))
        match done.status:
        case actor.status.exited_normal:
            if done.reason != 0:
                return 4
        case _:
            return 5
` + reap);
const statePath = join(root, 'actor_state.t4');
writeFileSync(statePath, observed.replace('0..<3:', '0..<2048:'));
for (const options of [[], ['--actor-workers=2']]) {
  assert.equal(evaluate(stage2, ['run', '-O3', ...options, statePath]), '');
}

// New actors are stealable. Their saved stacks must stay on the same thread
// through mailbox, yield and timer waits. Reap cannot wait for a live actor.
const affinity = `
import lib.sys.linux as linux

func worker() -> Int
uses actors, runtime, io:
    let thread = linux.syscall0(186u64)
    let item = core.recv()
    if item != 42 || thread != linux.syscall0(186u64):
        return 10
    var i = 0
    while i < 64:
        if core.yield() != 0 || thread != linux.syscall0(186u64):
            return 11
        i += 1
    if core.sleep_ms(1) != 0 || thread != linux.syscall0(186u64):
        return 12
    return 0

func main() -> Int
uses actors, runtime:
    let a = core.spawn("worker")
    let b = core.spawn("worker")
    let c = core.spawn("worker")
    if core.actor_reap(a) == 0 || core.actor_reap(b) == 0:
        return 1
    if core.send(a, 42) != 42 || core.send(b, 42) != 42 || core.send(c, 42) != 42:
        return 2
    if core.actor_wait(a).reason != 0 || core.actor_wait(b).reason != 0 ||
       core.actor_wait(c).reason != 0:
        return 3
    if core.actor_reap(c) != 0 || core.actor_reap(c) != 0 || core.send(c, 1) != -4:
        return 4
    return 0
`;
check(affinity, '-I', '.');
check(affinity, '-I', '.', '--actor-workers=2');

// Checking unused scheduler calls in an imported library must not install an exit hook.
check(`
import lib.core.actors as actors
func main() -> Int:
    let state: actors.ActorStatus = actors.ActorStatus.ready
    match state:
    case actors.ActorStatus.ready:
        return 0
    case _:
        return 1
`, '-I', '.', '--actor-workers=2');

const wallClock = `func main() -> Int
uses runtime:
    let start = core.time_now_ms()
    if start < 0 || start > 30000:
        return 1
    if core.deadline_ms(-2048) < start:
        return 2
    if core.deadline_ms(2147483647) != 2147483646:
        return 3
    let wait = core.deadline_ms(4)
    if wait < start + 4 || wait > start + 30000:
        return 4
    if core.sleep_ms(3) != 0:
        return 5
    let finish = core.time_now_ms()
    if finish < start + 3 || finish > start + 30000:
        return 6
    return 0`;
check(wallClock);
check(wallClock, '--actor-workers=2');
const logicalClock = wallClock.replace('!= 2147483646', '!= 2147483647');
check(logicalClock, '--deterministic-clock');
check(logicalClock, '--target=linux-x86');

// Two result slots, the case tag and five active payload slots fit.
// Other cases can need different storage columns, not a wider contract.
check(`
enum Failure:
    case flag(Bool)
    case payload(Int, Int, Int, Int, Int)
func worker() -> Int throws Failure:
    throw Failure.payload(2, 3, 5, 7, 11)
func main() -> Int uses runtime:
    let job = core.task_spawn_i32_typed<Failure>("worker")
    return catch core.task_join_i32_typed<Failure>(job):
    case Failure.flag(value):
        1
    case Failure.payload(a, b, c, d, e):
        a + b + c + d + e - 28
`);
writeFileSync(file, `module bounds
struct Pair:
    a: Int
    b: Int
enum Failure:
    case overflow(Pair, Int, Int, Int, Int)
func worker() -> Int throws Failure:
    return 0
func main() -> Int uses runtime:
    let job = core.task_spawn_i32_typed<Failure>("worker")
    return 0
`);
assert.match(evaluate(stage2, ['check', file], false), /typed task supports at most 8 slots/);

// A failed registration cannot pin either backing. Closing one scope
// returns all its loans. Reusing a slot never revives an old ticket.
check(`
import lib.core.capability as capability

func main() -> Int uses alloc, capability, io, mem, tasks:
    var control = core.make_i32(9)
    var extra = core.make_i32(9)
    let bad = core.make_i32(8)
    let data = core.collection_new<Int>(1)
    let other = core.collection_new<Int>(2)
    let memory = capability.mem()
    var old = 0u64
    var n = 0
    unsafe:
        while n < 65537:
            let scope = core.task_scope_open(-1)
            if core.__channel_open_internal<Int>(scope, bad, data, memory) != 0u64:
                return 1
            let a = core.__channel_open_internal<Int>(scope, control, data, memory)
            if a == 0u64 || a == old || core.__channel_control_internal<Int>(a, memory).len != 9:
                return 2
            if core.__channel_open_internal<Int>(scope, extra, data, memory) != 0u64:
                return 3
            let b = core.__channel_open_internal<Int>(scope, extra, other, memory)
            if b == 0u64 || a == b || core.__channel_control_internal<UInt8>(a, memory).len != 0:
                return 4
            control[7] = 2
            if core.task_scope_close(scope) == 0:
                return 5
            extra[7] = 2
            if core.task_scope_close(scope) != 0:
                return 6
            if core.__channel_control_internal<Int>(a, memory).len != 0:
                return 7
            control[7] = 0
            extra[7] = 0
            old = a
            n += 1
    return 0
`, '-I', '.', '--memory-runtime-v2');
check(`
async func echo(n: Int) -> Int:
    return n

async func nested() -> Int:
    return await echo(123)

async func main() -> Int
uses tasks:
    let scope = core.task_scope_open(-1)
    let first = core.start_async(scope, nested())
    let second = core.start_async(scope, echo(321))
    if core.select(first, second) != 1:
        return 1
    let both = core.join_all(first, second)
    if core.select(first, second) != 0:
        return 2
    return core.task_scope_close(scope)
`, '--actor-limit=1', '--deterministic-clock');

check(`
func main() -> Int
uses actors:
    let me = core.self()
    if core.send(me, 1) != 1 || core.send(me, 2) != 2 || core.send(me, 3) != -2:
        return 1
    if core.recv() != 1 || core.send(me, 4) != 4 || core.recv() != 2 || core.recv() != 4:
        return 2
    return 0
`, '--actor-mailbox-depth', '2', '--actor-mailbox-bytes', '4096');

check(`
func child() -> Int:
    return 1

func main() -> Int
uses actors, runtime:
    let first = core.spawn("child")
    if core.actor_wait(first).reason != 1:
        return 1
    var i = 1
    while i < 65535:
        let next = core.spawn("child")
        if next == first || core.actor_wait(next).reason != 1:
            return 2
        i += 1
    if core.send(core.spawn("child"), 9) != -3:
        return 3
    return 0
`, '--actor-limit=2');

function reject(path, flags, reason) {
  const detail = evaluate(stage2, ['run', '-I', '.', ...flags, path], false);
  assert.match(detail, reason);
}
reject(input('invalid_actor_capture'), ['--actor-workers=2'], /shared mutable global/);
reject(input('invalid_async_capture'), ['--actor-workers=2'], /shared mutable global/);
reject(input('threads'), ['--actor-workers=1'], /require standalone parallel Memory workers/);
reject(input('threads'), ['--runtime=selfhost', '--actor-workers=2'], /dedicated workers/);
reject(input('task_contract'), ['--runtime=selfhost'], /does not support typed task handles/);
const compatibility = ['--runtime=selfhost'];
const ping = 'examples/actors/actors_pingpong.tetra';
// Runtime mode cannot silently change the allocator or suspend a normal build.
let canonical;
for (const mode of ['auto', 'builtin', 'selfhost']) {
  assert.equal(evaluate(stage2, ['run', '-O3', '-I', '.', '--runtime=' + mode, ping]), '');
  const path = join(root, mode);
  evaluate(stage2, ['build', '-O2', '--allocator=global', '--actor-workers=2',
    '--runtime=' + mode, '-o', path, ping]);
  const image = readFileSync(path);
  if (canonical) assert.deepEqual(image, canonical);
  canonical = image;
  const child = spawnSync(path, [], { timeout: 5000, killSignal: 'SIGKILL', env: {} });
  assert.ifError(child.error);
  assert.equal(child.status, 0, child.stderr.toString());
}
for (const [source, reason] of [
  ['examples/actors/system_messages/system_monitor_down.tetra', /system-message receive/],
  ['examples/actors/distributed/sender.tetra', /distributed actors/],
  ['examples/actors/tasks/task_group_lifecycle_smoke.tetra', /task groups/],
  ['examples/actors/async/scoped_future_smoke.tetra', /async actors require/],
  [input('execution'), /Tetra Surface/]
]) {
  // Check build rejection without starting a network or display client.
  const command = ['build', ...compatibility, '-o', join(root, 'reject'), source];
  assert.match(evaluate(stage2, command, false), reason);
}
check(`
func child() -> Int:
    return 0
func main() -> Int uses actors:
    let first = core.spawn("child")
    let second = core.spawn("child")
    if first == second:
        return 1
    return 0
`, '--runtime=builtin');
reject(file, compatibility, /at most one spawned actor/);
for (const target of ['linux-x32', 'linux-x86']) {
  evaluate(stage2, ['build', ...compatibility, '--target', target, '-o', join(root, target), file]);
}
// Identical arm widths do not authorize decoding a different message type.
writeFileSync(file, `module bounds
enum Request:
    case data(Int)
enum Reply:
    case data(Int)
func main() -> Int uses actors:
    if core.send_typed(core.self(), Request.data(0)) != 0:
        return 1
    match core.recv_typed<Reply>():
    case Reply.data(n):
        return n
`);
evaluate(stage2, ['build', '-O3', '-o', join(root, 'wrong-type'), file]);
const wrongType = spawnSync(join(root, 'wrong-type'), [], { env: {}, timeout: 3000 });
assert.ifError(wrongType.error);
assert.equal(wrongType.status, 70);
writeFileSync(file, `module bounds
struct Indirect:
    name: String

async func read(x: Indirect) -> Int:
    return x.name.len

func main() -> Int
uses tasks:
    let scope = core.task_scope_open(-1)
    let job = core.start_async(scope, read(Indirect(name: "text")))
    return core.task_scope_close(scope)
`);
reject(file, [], /cannot capture references/);
writeFileSync(file, `module bounds
async func worker() -> Int
uses mem:
    return 0

func main() -> Int
uses mem, tasks:
    let scope = core.task_scope_open(-1)
    let job = core.start_async(scope, worker())
    return core.task_scope_close(scope)
`);
reject(file, [], /task-safe effects/);
reject(input('actors'), ['--actor-workers=65'], /worker count/);
reject(input('actors'), ['--actor-workers=3', '--actor-limit=2'], /exceeds the actor limit/);
reject(input('actors'), ['--actor-mailbox-bytes=4095'], /mailbox budget/);
reject(input('actors'), ['--actor-mailbox-depth=699051'], /mailbox depth/);
reject(input('actors'), ['--actor-limit=65537'], /actor limit/);
reject(input('actors'), ['--actor-workers=2', '--deterministic-clock'], /monotonic clock/);
writeFileSync(file, `module bounds
func worker() -> Int
uses mem, alloc:
    var block = core.make_u8(12)
    drop(block)
    return 0

func main() -> Int
uses actors:
    let child = core.spawn("worker")
    return 0
`);
reject(file, [], /cannot cross actor boundary/);
