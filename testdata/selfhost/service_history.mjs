import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import {
  copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const example = 'examples/econet/shop_mesh';
const services = ['auth', 'billing', 'inventory', 'gateway'];
const sha = data => createHash('sha256').update(data).digest('hex');
const eco = (exe, dir, op, args, ok = true) =>
  evaluate(exe, ['eco', op, '--root', dir, ...args], ok);

function mesh() {
  const root = mkdtempSync(join(work, 'mesh-history-'));
  copyFileSync(join(example, 'Tetra.workspace'), join(root, 'Tetra.workspace'));
  for (const name of services) {
    mkdirSync(join(root, name));
    for (const file of [name + '.t4', 'Capsule.t4']) {
      copyFileSync(join(example, name, file), join(root, name, file));
    }
  }
  return root;
}

function commit(exe, dir, message) {
  const [id, pin] = eco(exe, dir, 'commit', ['-m', message]).split(' ');
  const object = key => {
    assert.match(key, /^[a-f0-9]{64}$/);
    const bytes = readFileSync(join(dir, '.tetra/eco/objects', key));
    assert.equal(sha(bytes), key);
    return bytes;
  };
  const entry = JSON.parse(object(id));
  const tdx = object(entry.Todex);
  assert.deepEqual(tdx.subarray(9, 41), Buffer.from(entry.Author, 'base64'));
  return { id, pin, entry, api: object(entry.Interface), tdx };
}

function exchange(dir, local, ref) {
  assert.equal(local.pin, ref.pin);
  assert.deepEqual(local.entry.Contract, ref.entry.Contract);
  assert.deepEqual(local.api, ref.api);
  assert.deepEqual(local.tdx.subarray(41, -64), ref.tdx.subarray(41, -64));
  assert.equal(eco(stage0, dir, 'log', []), eco(stage2, dir, 'log', []));
  for (const [reader, producer] of [[stage0, local], [stage2, ref]]) {
    const path = join(dir, producer.id + '.tdx');
    writeFileSync(path, producer.tdx);
    const key = 'sha256:' + sha(producer.tdx.subarray(9, 41));
    evaluate(reader, ['run', '--trust-signer', key, path]);
  }
}

// The definition tree and direct parser must end the branch on the same token.
// In a verified image the token positions do not refer to contiguous source.
function continued(exe) {
  const project = join(mesh(), 'auth');
  const input = join(project, 'auth.t4');
  const source = readFileSync(input, 'utf8');
  const edited = source
    .replace('if customer == 42:', 'if customer >= 0 &&\n           customer == 42:')
    .replace('        return 0', '          return 0');
  assert.notEqual(edited, source);
  writeFileSync(input, edited);
  return { project, image: commit(exe, project, 'continued condition') };
}
const referenceFlow = continued(stage0);
const nativeFlow = continued(stage2);
exchange(nativeFlow.project, nativeFlow.image, referenceFlow.image);

const base = mesh();
const current = mesh();
let initial;
for (const name of services) {
  const dir = join(current, name);
  const ref = commit(stage0, join(base, name), 'first');
  const local = commit(stage2, dir, 'first');
  if (name === 'auth') initial = local;
  exchange(dir, local, ref);
  for (const exe of [stage0, stage2]) evaluate(exe, ['interface', dir], false);
  if (name !== 'gateway') {
    const input = join(dir, name + '.t4');
    assert.equal(evaluate(stage2, ['interface', input]), evaluate(stage0, ['interface', input]));
  }
}

const dir = join(current, 'auth');
const manifest = join(dir, 'Capsule.t4');
const config = readFileSync(manifest, 'utf8');
const scope = path => writeFileSync(manifest, config + '        fs.read("' + path + '")\n');
const step = (op, ...args) => eco(stage2, dir, op, args);
step('branch', 'data');
scope('./data');
const read = commit(stage2, dir, 'read data');
assert.equal(read.entry.Author, initial.entry.Author);
assert.deepEqual(read.tdx, initial.tdx);
assert.notEqual(read.pin, initial.pin);
const standalone = join(dir, 'standalone.tdx');
for (const exe of [stage0, stage2]) {
  const error = eco(exe, dir, 'diff', [initial.id, read.id], false);
  assert.match(error, /allow escalation: fs.read\("\.\/data"\)/);
  evaluate(exe, ['build', '--emit=todex', '-o', standalone, dir], false);
  assert.ok(!existsSync(standalone));
}
scope('./data/store');
const narrow = commit(stage2, dir, 'narrow');
assert.equal(step('diff', read.id, narrow.id), eco(stage0, dir, 'diff', [read.id, narrow.id]));
step('branch', 'main');
assert.match(eco(stage2, dir, 'merge', ['data'], false), /unsafe merge/);
assert.equal(step('log'), eco(stage0, dir, 'log', ['main']));
writeFileSync(manifest, config);
evaluate(stage2, ['check', join(current, 'gateway')]);

// Signed history must record incompatible schema changes so reviewers can
// reject them. Recording such a revision must not enable it on the wire.
const billing = join(current, 'billing');
const source = join(billing, 'billing.t4');
const grants = join(billing, 'Capsule.t4');
const original = readFileSync(source, 'utf8');
const settings = readFileSync(grants, 'utf8');
const edit = (op, ...args) => eco(stage2, billing, op, args);
const incompatible = reason => {
  for (const exe of [stage0, stage2]) {
    assert.match(eco(exe, billing, 'diff', ['main', 'unsafe'], false), reason);
  }
};
const extra = '    func tax(price: Int) -> Int:\n        return price / 3\n\nfunc main()';
edit('branch', 'extension');
writeFileSync(source, original.replace('func main()', extra));
const extension = commit(stage2, billing, 'add method');
assert.match(edit('diff', 'main', 'extension'), /extension: billing.tax/);
edit('branch', 'unsafe', 'main');
writeFileSync(source, original);
writeFileSync(grants, settings + '        io\n');
commit(stage2, billing, 'allow io');
incompatible(/allow escalation: io/);
writeFileSync(source, original.replace('Invoice) -> Int:', 'Invoice) -> Int\n    uses io:')
  .replace('main() -> Int:', 'main() -> Int\nuses io:'));
commit(stage2, billing, 'use io');
incompatible(/effect escalation: billing.charge io/);
writeFileSync(grants, settings);
const wide = original.replace('pub price: Int', 'pub price: i64')
  .replace('invoice.price', '(invoice.price as Int)');
writeFileSync(source, wide);
const changed = commit(stage2, billing, 'new layout');
incompatible(/breaking: struct Invoice/);
const prior = join(base, 'billing');
writeFileSync(join(prior, 'billing.t4'), wide);
const reference = commit(stage0, prior, 'new layout');
assert.deepEqual(changed.entry.Contract, reference.entry.Contract);
assert.deepEqual(changed.api, reference.api);
for (const exe of [stage0, stage2]) {
  assert.match(evaluate(exe, ['check', join(current, 'gateway')], false), /incompatible wire/);
}
const edges = join(current, 'gateway', 'Capsule.t4');
const pins = readFileSync(edges, 'utf8');
writeFileSync(edges, pins.replace(/(tetra:\/\/billing \S+ )sha256:\w+/, '$1' + changed.pin));
evaluate(stage2, ['check', join(current, 'gateway')]);
const transport = join(current, 'transport');
const build = ['build', '--topology=local', '-I', '.', '-o', transport, join(current, 'gateway')];
assert.match(evaluate(stage2, build, false), /wire records require public Int fields/);
assert.ok(!existsSync(transport));
writeFileSync(edges, pins);
edit('branch', 'main');
assert.match(eco(stage2, billing, 'merge', ['unsafe'], false), /unsafe merge/);
writeFileSync(source, original);
const parent = commit(stage2, billing, 'another parent');
assert.match(eco(stage2, billing, 'merge', ['extension'], false), /diverged/);
writeFileSync(source, original.replace('func main()', extra));
const merged = edit('merge', '--resolved', 'extension');
const row = JSON.parse(readFileSync(join(billing, '.tetra/eco/objects', merged)));
assert.deepEqual(row.Parents, [parent.id, extension.id]);
assert.equal(edit('log'), eco(stage0, billing, 'log', []));
console.log('Signed service graph, cross-execution, scoped history and merge safety passed.');
