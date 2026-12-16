// Compare Capsule authority at the point where a source file is selected.
// All inputs, locks and artifacts belong to these isolated test projects.
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, symlinkSync, writeFileSync }
  from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'capsule-scopes-'));
const save = (folder, name, body) => {
  mkdirSync(folder, { recursive: true });
  writeFileSync(join(folder, name), body);
};
const cap = (path, name, grants = [], deps = [], extra = '', source = 'main.t4') => {
  const entry = name === 'App' ? '    entry "' + source + '"\n' : '';
  const field = (what, items) =>
    items.length ? '    ' + what + ':\n' + items.map(x => '        ' + x + '\n').join('') : '';
  save(path, 'Capsule.t4', 'capsule ' + name + ':\n    id "tetra://' + name.toLowerCase() +
    '"\n    version "0.1.0"\n' + entry + extra + field('deps', deps) + field('allow', grants));
};
function probe(path, valid, pattern, run = false) {
  for (const compiler of [stage0, stage2]) {
    const text = evaluate(compiler, ['check', path], valid);
    if (!valid) {
      if (compiler === stage2 && pattern) assert.match(text, pattern);
      const out = join(dir, 'rejected');
      evaluate(compiler, ['build', '-o', out, path], false);
      assert.equal(existsSync(out), false);
    } else if (run) assert.equal(evaluate(compiler, ['run', path]), 'delegated');
  }
}

const main = name => 'module main\nimport ' + name + ' as h\n' +
  'func main() -> Int\nuses io:\n    if h.value() != 17:\n        return 1\n' +
  '    print("delegated")\n    return 0\n';
const helper = name => 'module ' + name + '\npub func value() -> Int:\n' +
  '    unsafe:\n        return 17\n    return 0\n';
const grant = 'ffi.allow("tetra://helper")';
for (const prefix of ['', 'pkgs.']) {
  const app = join(dir, prefix ? 'nested' : 'siblings', 'App');
  const root = prefix ? 'pkgs/helper' : '../helper';
  const pkg = join(app, root);
  const dep = ['tetra://helper 0.1.0 ' + root];
  const name = prefix ? 'pkgs.helper.helper' : 'helper';
  save(pkg, 'helper.t4', helper(name));
  save(app, 'main.t4', main(name));
  cap(pkg, 'Helper');
  cap(app, 'App', ['io'], dep);
  probe(app, false, /ffi.allow/);
  assert.match(evaluate(stage2, ['check', '-I', pkg, app], false), /ffi.allow/);
  cap(app, 'App', ['io', grant], dep);
  probe(app, true, null, true);
  cap(pkg, 'Helper', ['ffi.deny']);
  probe(app, false, /foreign access denied|ffi.allow/);
  cap(pkg, 'Other');
  probe(app, false, /dependency/);
  cap(pkg, 'Helper');
  cap(app, 'App', ['io', grant], [dep[0].replace('0.1.0', '0.2.0')]);
  probe(app, false, /dependency/);
}

const app = join(dir, 'App');
const mid = join(dir, 'Middle');
const leaf = join(dir, 'Leaf');
const bare = 'module main\nfunc main() -> Int:\n    return 0\n';
save(app, 'main.t4', bare);
cap(app, 'App', ['io', 'fs.read("./data")', 'env.read("PORT")'],
  ['tetra://middle 0.1.0 ../Middle']);
cap(mid, 'Middle', ['fs.read("./data/records")'], ['tetra://leaf 0.1.0 ../Leaf']);
cap(leaf, 'Leaf', ['fs.read("./data/records/input")']);
probe(app, true);
for (const value of ['env.read("PORT")', 'fs.read("./data/other")', 'fs.read("./data/records2")',
  'net.connect("example.org:443")', 'ffi.allow("tetra://leaf")']) {
  cap(leaf, 'Leaf', [value]);
  probe(app, false, /dependency/);
}

// Search all roots for a module before falling back to a standard library.
cap(mid, 'Middle');
cap(app, 'App', ['io'], ['tetra://middle 0.1.0 ../Middle']);
save(app, 'main.t4', main('shared'));
const moduleText = 'module shared\npub func value() -> Int:\n    return 17\n';
save(mid, 'shared.tetra', moduleText);
save(app, 'shared.t4', moduleText);
probe(app, false, /duplicate module/);
save(join(app, 'other'), 'main.t4', main('shared'));
cap(app, 'App', ['io'], ['tetra://middle 0.1.0 ../Middle'],
  '    source "other"\n    source "."\n', 'other/main.t4');
probe(app, true, null, true);

const alias = join(dir, 'links');
const nested = join(alias, 'helper');
cap(nested, 'Helper');
cap(alias, 'App', ['io'], ['tetra://helper 0.1.0 helper']);
save(alias, 'main.t4', main('alias'));
save(nested, 'body.t4', helper('alias'));
symlinkSync(join(nested, 'body.t4'), join(alias, 'alias.t4'));
assert.match(evaluate(stage2, ['check', alias], false), /ffi.allow/);

// An outside source is still a valid standalone file. A link is not a
// declaration that its owner is a member of the consumer's graph.
const outer = join(dir, 'standalone');
const guest = join(dir, 'consumer');
cap(guest, 'App');
save(outer, 'main.t4', bare);
const linked = join(guest, 'main.t4');
symlinkSync(join(outer, 'main.t4'), linked);
evaluate(stage2, ['run', join(outer, 'main.t4')]);
for (const input of [guest, linked]) {
  assert.match(evaluate(stage2, ['check', input], false), /outside its Capsule graph/);
  const output = join(dir, 'outside');
  assert.match(evaluate(stage2, ['build', input, '-o', output], false), /outside its Capsule graph/);
  assert.equal(existsSync(output), false);
}

const scopes = [
  'net.connect("[::]:80")',
  'net.connect("[2001:0DB8:0:0:0:0:0:1]:443")',
  'net.connect("[::ffff:127.0.0.1]:8000")',
  'net.connect("[1:2:0:0:3:0:0:4]:500")',
  'ui', 'fs.readWrite.userData',
];
const addresses = join(dir, 'addresses');
save(addresses, 'main.t4', bare);
for (const value of ['[::1::2]:80', '[1:2:3]:80', '[1:2:3:4:5:6:7:8::]:80',
  '[::ffff:256.0.0.1]:80', '[:::]:80', '[::1]:0', '[::1]:65536', '[fe80::1%eth0]:80']) {
  cap(addresses, 'App', ['net.connect("' + value + '")']);
  probe(addresses, false, /invalid Capsule scope/);
}
cap(addresses, 'App', [...scopes, 'net.connect("[2001:db8::1]:443")']);
probe(addresses, false, /duplicate/);
cap(addresses, 'App', scopes);
probe(addresses, true);
evaluate(stage2, ['project', 'sync', addresses]);
const lock = JSON.parse(readFileSync(join(addresses, 'Tetra.lock'), 'utf8'));
assert.deepEqual(lock.capsules[0].permissions, [
  'fs.readWrite.userData', 'net.connect("127.0.0.1:8000")',
  'net.connect("[1:2::3:0:0:4]:500")', 'net.connect("[2001:db8::1]:443")',
  'net.connect("[::]:80")', 'ui',
]);
evaluate(stage0, ['project', 'sync', '--check', addresses]);

// Bind a real call to the normalized authority. Never perform a lookup.
const resolver = join(dir, 'resolver');
const dns = readFileSync('testdata/selfhost/resolver/main.t4', 'utf8');
cap(resolver, 'App', ['io', 'link', 'net.connect("[2001:db8::1]:443")']);
save(resolver, 'main.t4', dns.replace('api.example.com', '[2001:db8:0:0:0:0:0:1]'));
probe(resolver, true);
save(resolver, 'main.t4', dns.replace('api.example.com', '[2001:db8::2]'));
probe(resolver, false, /net.connect/);

// Publishing metadata never conveys filesystem authority.
const metadata = join(dir, 'metadata');
cap(metadata, 'App', ['io', 'capability', 'ui', 'fs.readWrite.userData']);
const input = readFileSync('testdata/selfhost/scoped/main.t4', 'utf8');
save(metadata, 'main.t4', input);
probe(metadata, false, /fs.read/);
console.log('Capsule ownership, delegation, transitive scopes and canonical grants passed.');
