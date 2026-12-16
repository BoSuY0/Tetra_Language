// Inline metadata narrows an effects group; it never grants host permissions.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'capabilities-'));
const file = join(dir, 'main.t4');
const out = join(dir, 'rejected');
const permit = 'capsule App:\n    permissions.mem: true\n';
const main = `func main() -> Int
uses effects.cap.mem:
    unsafe:
        let mem = core.cap_mem()
    return 0
`;
const reason = /requires capsule permission 'capsule.mem'/;
const expose = (ty, name = 'receive') =>
  `@export("${name}")
func receive(value: ${ty}) -> Int:
    return 0

func main() -> Int:
    return 0
`;
const rejected = [
  [expose('cap.mem'), /capability token/],
  [expose('actor'), /opaque runtime handle/],
  [expose('island'), /island handle/],
  [expose('Int?'), /optional tags/],
  [expose('consume Int'), /ownership marker/],
  [expose('Int', '__tetra_private'), /reserved internal runtime/],
  ['repr(C) struct Nested:\n    token: cap.io\n\n' + expose('Nested'), /capability token/],
  [main, reason],
  [permit.replace('true', 'false') + main, reason],
  [permit.replace('true', '"true"') + main, reason],
  [permit.replace('mem', 'io') + main, reason],
  [main.replace('uses ', 'uses capsule.mem, '), reason],
  [permit + '    permissions.mem: false\n' + main, /duplicate capsule metadata/],
  [permit.replace('permissions', 'Permissions') + main, /invalid capsule metadata/],
  [permit.replace('true', 'grant()') + main, /must be a literal/],
  [permit + main.replace('cap.mem', 'cap.io').replace('cap_mem', 'cap_io'),
    /requires capsule permission 'capsule.io'/],
  [permit + main.replace('effects.cap.mem', 'capsule.mem'), /missing uses effect/],
  [permit + main.replace('core.cap_mem()', 'core.atomic_store_i32_acquire()'),
    /invalid atomic operation/],
  [permit + main.replace('core.cap_mem()', 'core.atomic_load_i32_release()'),
    /invalid atomic operation/],
  [permit + main.replace('core.cap_mem()', 'core.atomic_fence_wrong()'),
    /invalid atomic operation/],
];
for (const [source, expected] of rejected) {
  writeFileSync(file, source);
  for (const args of [['check'], ['build', '-O3', '-o', out]]) {
    assert.match(evaluate(stage2, [...args, file], false), expected);
    assert.equal(existsSync(out), false);
  }
}
for (const source of [permit + main, main + '\n' + permit, main.replace('uses ', 'uses mem, ')]) {
  writeFileSync(file, source);
  evaluate(stage2, ['run', '-O3', file]);
}
console.log('Inline permissions, exports, attenuation and invalid atomic operations checked.');
