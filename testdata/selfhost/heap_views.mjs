// Exercise ownership joins and aliases with no compiler or library on PATH.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stage2, work, evaluate } from './cli.mjs';

const dir = mkdtempSync(join(work, 'views-'));
const input = join(dir, 'input.t4');
const bad = join(dir, 'rejected');
const preamble = `module input

struct Packet:
    data: []u8

func choose(size: Int) -> Int
uses mem, alloc:
    var bytes = core.make_u8(4)
    bytes[0] = 42
`;
const main = `
func main() -> Int
uses mem, alloc:
    if choose(0) != 42 || choose(1) != 42 || choose(2) != 42:
        return 1
    return 0
`;
function source(body) {
  const lines = body.split('\n').map(line => '    ' + line);
  writeFileSync(input, preamble + lines.join('\n') + '\n' + main);
}
const flags = ['-I', dir, input];
const valid = [
  `let view = bytes.borrow()
bytes = (bytes)
let answer = view[0] as Int
if size == 0:
    bytes = bytes.copy()
defer:
    if size == 1:
        drop(bytes)
    else:
        drop(bytes)
return answer`,
  `if size == 0:
    drop(bytes)
    return 42
let value = bytes[0] as Int
if size == 1:
    drop(bytes)
else:
    let other = bytes
    drop(other)
return value`,
  `let view = bytes.window(0, 2).borrow()
let clone = view.copy()
let next = (bytes)
drop(next)
let value = clone[0] as Int
drop(clone)
return value`,
  `match size:
case 0:
    drop(bytes)
    return 42
case 1:
    let other = bytes
    drop(other)
case _:
    drop(bytes)
return 42`,
];
for (const body of valid) {
  source(body);
  for (const mode of ['-O0', '-O3']) {
    evaluate(stage2, ['run', mode, ...flags]);
  }
}
const rejected = [
  [`let a = bytes.window(0, 1).borrow()
bytes = a
return 0`, /retain a borrow/],
  [`let a = bytes.borrow()
if size == 1:
    bytes = core.make_u8(2)
return a.len`, /use after move/],
  [`var opt: []u8? = bytes
if let old = opt:
    opt = none
    return old.len
return 0`, /use after move/],
  [`defer:
    drop(bytes)
bytes = core.make_u8(2)
return 0`, /scheduled for drop/],
  [`defer:
    if size == 1:
        drop(bytes)
return 0`, /same owner in both branches/],
  ['return core.make_u8(2).len', /ownership target/],
  ['return core.slice_copy_u8(core.make_u8(2))[0] as Int', /ownership target/],
  [`let packet = Packet(data: bytes)
drop(packet.data)
return bytes.len`, /cannot use consumed value/],
  [`let packet = Packet(data: bytes)
let alias = packet
drop(packet)
return alias.data.len`, /cannot use consumed value/],
  [`let p = Packet(data: core.make_u8(4))
drop(p.data)
drop(p)
return 0`, /use after move/],
  [`let p = Packet(data: core.make_u8(4))
if size == 1:
    drop(p.data)
return p.data.len`, /use after move/],
  [`let view = bytes.borrow()
let p = Packet(data: view)
drop(p)
return 0`, /cannot drop a borrowed record/],
  [`let next = bytes
drop(bytes)
return next[0] as Int`, /use after move/],
  [`let alias = bytes.window(0, 1)
drop(alias)
return 0`, /cannot drop a borrowed slice/],
  [`let a = bytes.borrow()
let b = a
drop(bytes)
return b[0] as Int`, /use after move/],
  [`let box = Packet(data: bytes)
drop(bytes)
return box.data.len`, /use after move/],
  [`let view = bytes.borrow()
let box = Packet(data: view)
let alias = box.data
drop(bytes)
return alias.len`, /use after move/],
  [`if size == 1:
    drop(bytes)
return bytes.len`, /use after move/],
  [`var result = core.make_u8(1)
if size == 1:
    let temp = core.make_u8(4)
    result = temp.borrow()
    drop(temp)
return result.len`, /use after move/],
  [`while size == 1:
    drop(bytes)
return 42`, /outer owner in a repeated block/],
];
for (const [body, reason] of rejected) {
  source(body);
  const output = evaluate(stage2, ['build', ...flags, '-o', bad], false);
  assert.match(output, reason);
  assert.equal(existsSync(bad), false);
}
console.log('Heap: moves, branches, borrowed fields, copies and lifetime errors passed.');
