// Surface ownership is independent of the host call adapter. Use a real
// headless frame and separately exercise rejection on Linux and in Wasm.
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const file = join(mkdtempSync(join(work, 'turns-')), 'main.t4');
const imports = `module main
import lib.core.surface as s
import lib.core.draw as draw
`;
const start = `func main() -> Int
uses alloc, mem, surface:
    let win = s.open("one", 2, 2)
    let handle = win.handle
    let alias = s.Surface(handle: handle, width: 2, height: 2)
    var frame = s.begin_frame(win)
    var ctx = draw.DrawContext(frame: frame)
    var pixels = ctx.frame.pixels
`;
const paths = ['-I', '.', '-I', 'packages/tetra-surface'];
const present =
  'core.surface_present_rgba(handle, pixels, frame.width, frame.height, frame.stride)';
writeFileSync(file, imports + start + `    pixels[0] = 19
    let snapshot = pixels.copy()
    if ${present} != 0 || s.request_redraw(alias) != 0:
        return 1
    var next = s.begin_frame(win)
    next.pixels[0] = snapshot[0]
    if s.present(next) != 0 || snapshot[0] != 19:
        return 2
    drop(snapshot)
    return s.close(alias)
`);
assert.equal(evaluate(stage2, ['run', '-O3', ...paths, file]), '');

// A standalone integer descriptor reports a second close through the
// Linux ABI. Wrapping it in a Surface gives all aliases an owner.
writeFileSync(file, `func main() -> Int
uses surface:
    let handle = core.surface_open("raw", 2, 2)
    let first = core.surface_close(handle)
    let second = core.surface_close(handle)
    if handle < 3 || first != 0 || second == 0:
        return 1
    return 0
`);
evaluate(stage2, ['run', '-O3', ...paths, file]);

function reject(source, reason) {
  writeFileSync(file, imports + source);
  for (const target of ['linux-x64', 'wasm32-web']) {
    const detail = evaluate(stage2, ['check', '--target', target, ...paths, file], false);
    assert.match(detail, reason);
  }
}
const closed = /cannot use (consumed value|closed resource)/;
reject(`func main() -> Int
uses surface:
    let handle = core.surface_open("wrapped", 2, 2)
    let alias = handle
    let win = s.Surface(handle: handle, width: 2, height: 2)
    let status = core.surface_close(alias)
    return s.request_redraw(win)
`, closed);
reject(start + `    let status = s.close(win)
    return s.request_redraw(alias)
`, closed);
reject(start + `    let status = core.surface_close(handle)
    return s.present(ctx.frame)
`, closed);
reject(start + `    let status = ${present}
    pixels[0] = 42
    return status
`, closed);
reject(start + `    let status = s.present(ctx.frame)
    pixels[0] = 42
    return status
`, /cannot use consumed value|use after move/);
reject(`struct Box:
    event: s.Event

func main() -> Int:
    return 0
`, /Surface turn value/);
reject(`func leak(win: borrow s.Surface) -> []u8
uses alloc, mem, surface:
    let frame = s.begin_frame(win)
    return frame.pixels

func main() -> Int:
    return 0
`, /Surface frame pixels/);
reject(`enum Message:
    case window(s.Surface)

func main() -> Int
uses actors:
    let value = core.recv_typed<Message>()
    return 0
`, /cannot cross an actor boundary/);
