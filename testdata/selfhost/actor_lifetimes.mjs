import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'handles-'));
const file = join(dir, 'main.t4');
const out = join(dir, 'rejected');
const declarations = `struct Pair:
    left: task.i32
    right: task.i32

enum Envelope:
    case relay(actor)

enum Greeting:
    case text(String)

func pass(item: task.i32) -> task.i32:
    return item

func wrap(peer: actor) -> Envelope:
    return Envelope.relay(peer)

func accept(value: consume actor) -> Int:
    return 0

func worker() -> Int:
    return 21

func main() -> Int
uses runtime, actors:
`;
const source = body => writeFileSync(file, declarations + body.trimEnd() + '\n');

source(`    let a = core.task_spawn_i32("worker")
    let b = core.task_spawn_i32("worker")
    let c = core.task_spawn_i32("worker")
    if a.value != 1 || a.error != 0 || b.value == a.value:
        return 2
    var pair = Pair(right: b, left: a)
    let old = pair
    pair.left = c
    let left = core.task_join_i32(old.left)
    let right = core.task_join_i32(pair.right)
    let third = core.task_join_i32(pair.left)
    let group = core.task_group_open()
    if group != group:
        return 3
    if left == right:
        let result = core.task_group_close(group)
        if core.task_group_status(group) != 3:
            return 1
        return left + right + third + result - 63
    return core.task_group_close(group) + 1`);
for (const mode of ['-O0', '-O3']) evaluate(stage2, ['run', mode, file]);

for (const [kind, body] of [
  ['ActorRef', 'let copy: ActorRef<Bool> = input'],
  ['Task', 'let copy: Task<Bool> = input'],
  ['SendResult', 'let copy: SendResult<Bool> = input'],
  ['ActorRef', 'let slot = input.value'],
  ['Task', 'let code = input.error'],
]) {
  writeFileSync(file, `func leak(input: ${kind}<Int>) -> Int:
    ${body}
    return 0

func main() -> Int:
    return 0
`);
  assert.match(evaluate(stage2, ['check', file], false), /type mismatch|opaque/);
}

const group = '    var group = core.task_group_open()\n';
writeFileSync(file, `func mixed(ref: ActorRef<Int>, legacy: actor) -> Int:
    return 0

func main() -> Int:
    return 0
`);
assert.match(evaluate(stage2, ['check', file], false), /cannot mix legacy and typed/);

for (const [state, reason] of [
  ['pair: Pair = Pair(left: 1, left: 2)', /duplicate actor state/],
  ['pair: Pair = Pair(left: 1, right: mutable)', /constant initializer/],
  ['peer: actor = 0', /bounded, inline/],
]) {
  writeFileSync(file, `struct Pair:
    left: Int
    right: Int

var mutable: Int = 2

actor Worker:
    var ${state}
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`);
  assert.match(evaluate(stage2, ['check', file], false), reason);
}
const close = '    let result = core.task_group_close(group)\n';
const task = '    let first = core.task_spawn_i32("worker")\n';
const rejected = [
  [`    let monitor = core.actor_monitor(core.self())
    let first = core.actor_demonitor(monitor)
    return first + core.actor_demonitor(monitor)`, /use after move/],
  [`    let text = "hello"
    let message = Greeting.text(text)
    return core.send_typed(core.self(), message)`, /cannot send borrowed view/],
  [group + close + '    return core.task_group_close(group)', /closed resource/],
  [group + `    let maybe: task.group? = group
    if let other = maybe:
        let result = core.task_group_close(group)
        return core.task_group_close(other)
    return 0`, /closed resource/],
  [group + `    while 1:
        let result = core.task_group_close(group)
        break
        group = core.task_group_open()
    let ticket = core.task_spawn_group_i32(group, "worker")
    return core.task_join_i32(ticket)`, /closed resource/],
  [task + `    let other = pass(pass(first))
    let done = core.task_join_i32(other)
    return done + core.task_join_i32(first)`, /joined resource/],
  [task + `    let other = core.task_spawn_i32("worker")
    var pair = Pair(left: first, right: other)
    pair.right = first
    let result = core.task_join_i32(first)
    return core.task_join_i32(pair.right)`, /joined resource/],
  [task + `    let other = first
    defer:
        let result = core.task_join_i32(other)
    return core.task_join_i32(first)`, /deferred cleanup/],
  [`    let peer = core.spawn("worker")
    let envelope = wrap(peer)
    match envelope:
    case Envelope.relay(other):
        let done = accept(peer)
        return core.send(other, 7)
    return 0`, /consumed value/],
  [task + `    if core.time_now_ms() > 0:
        let result = core.task_join_result_i32(first)
    return core.task_join_i32(first)`, /joined resource/],
];
for (const [body, expected] of rejected) {
  source(body);
  for (const args of [['check'], ['build', '-O3', '-o', out]]) {
    assert.match(evaluate(stage2, [...args, file], false), expected);
    assert.equal(existsSync(out), false);
  }
}
const owned = `struct Box:
    data: []u8

enum Message:
    case handoff(island, []i32)
    case box(Box)
    case moved(island)

func main() -> Int
uses actors, alloc, mem, islands:
    unsafe:
`;
const local = `        var region = core.island_new(128)
        let x = core.island_make_i32(region, 2)
`;
for (const [body, error] of [
  [local + `        let m = Message.handoff(region, x)
        let sent = core.send_typed(core.self(), m)
        return x[0]`, /consumed value/],
  [local + `        let other = core.make_i32(8)
        return core.send_typed(core.self(), Message.handoff(region, other))`, /must belong/],
  [local + `        let sent = core.send_typed(core.self(), Message.moved(region))
        return core.send_typed(core.self(), Message.moved(region))`, /consumed value/],
  [`        let box = Box(data: core.make_u8(4))
        let sent = core.send_typed(core.self(), Message.box(box))
        return box.data[1]`, /consumed value/],
  [`        return core.send_typed(core.self(), Message.moved(core.island_new(32)))`,
    /must be a local value/],
  [`        match core.recv_typed<Message>():
        case Message.handoff(owner, data):
            drop(owner)
            return data[1]
        case _:
            return 0`, /dropped island/],
]) {
  writeFileSync(file, owned + body + '\n');
  assert.match(evaluate(stage2, ['check', '--memory-runtime-v2', file], false), error);
}
console.log('Actor and task identities, field replacement, branches and cleanup passed.');
