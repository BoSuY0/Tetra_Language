import assert from 'node:assert/strict';
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync }
  from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const sandbox = mkdtempSync(join(work, 'scopes-'));
const root = 'testdata/selfhost';
const source = name => readFileSync(join(root, name, 'main.t4'), 'utf8');
const capsule = name => readFileSync(join(root, name, 'Capsule.t4'), 'utf8');
const run = path => evaluate(stage2, ['run', '-I', '.', path]);
const reject = (path, expected) => {
  const out = join(sandbox, 'unexpected');
  const args = ['build', '-I', '.', path, '-o', out];
  assert.match(evaluate(stage2, args, false), expected);
  assert.ok(!existsSync(out));
};

assert.equal(run(join(root, 'scoped')), 'checked scopes');
assert.equal(run(join(root, 'environment')), 'checked environment');
// Compile the real resolver but never run a name lookup.
evaluate(stage2, ['build', '-I', '.', join(root, 'resolver'), '-o', join(sandbox, 'dns')]);
for (const [name, original, replacement, diagnostic] of [
  ['scoped', '/selfhost/scoped/', '/selfhost2/scoped/', /fs.read/],
  ['scoped', '/selfhost/scoped/', '/selfhost/../', /fs.read/],
  ['scoped', '443', '444', /net.connect/],
  ['scoped', '443', '442 + 1', /literal host and port/],
  ['environment', '.env("TETRA_SAMPLE"', '.env("TETRA_OTHER"', /env.read/],
  ['environment', 'set_env("TETRA_SAMPLE"', 'set_env("TETRA_OTHER"', /env.write/],
  ['resolver', '443', '444', /net.connect/],
  ['resolver', 'api.example.com', 'api.example.org', /net.connect/],
]) {
  const text = source(name).replace(original, replacement);
  assert.notEqual(text, source(name));
  writeFileSync(join(sandbox, 'main.t4'), text);
  writeFileSync(join(sandbox, 'Capsule.t4'), capsule(name));
  reject(sandbox, diagnostic);
}

writeFileSync(join(sandbox, 'main.t4'), source('scoped'));
for (const scope of ['env.read("*")', 'net.connect("*:80")', 'fs.read("./data/../etc")',
                     'net.connect("api.example.com:65536")', 'ffi.allow("*")']) {
  writeFileSync(join(sandbox, 'Capsule.t4'), capsule('scoped') + '        ' + scope + '\n');
  reject(sandbox, /invalid Capsule scope/);
}

const shop = 'examples/econet/shop_mesh';
copyFileSync(join(shop, 'Tetra.workspace'), join(sandbox, 'Tetra.workspace'));
for (const name of ['auth', 'inventory', 'billing', 'gateway']) {
  mkdirSync(join(sandbox, name));
  for (const file of [name + '.t4', 'Capsule.t4']) {
    copyFileSync(join(shop, name, file), join(sandbox, name, file));
  }
}
const auth = join(sandbox, 'auth');
const gateway = join(sandbox, 'gateway');
const manifest = join(auth, 'Capsule.t4');
const config = readFileSync(manifest, 'utf8');
const pin = () => evaluate(stage2, ['eco', 'pin', auth]);
const reference = () =>
  evaluate(stage0, ['eco', 'commit', '--root', auth, '-m', 'permissions']).split(' ')[1];
writeFileSync(manifest, config + [
  '        net.connect("API.Example.com:443")',
  '        env.read("PORT")',
  '        fs.read("./logs")',
  '        fs.read("./data")',
].join('\n') + '\n');
assert.equal(pin(), reference());
reject(gateway, /scope exceeds root/);
writeFileSync(manifest, config.replace('ffi.deny', 'io'));
const next = pin();
assert.equal(next, reference());
const file = join(auth, 'auth.t4');
const body = readFileSync(file, 'utf8').replace('return 1', 'unsafe:\n                return 1');
writeFileSync(file, body);
const rootFile = join(gateway, 'Capsule.t4');
const original = readFileSync(rootFile, 'utf8').replace(/sha256:\w+/, next);
writeFileSync(rootFile, original.replace('ffi.deny', 'io'));
reject(gateway, /foreign access denied/);
writeFileSync(rootFile, original.replace('ffi.deny', 'io\n        ffi.allow("tetra://auth")'));
assert.equal(run(gateway), '');
console.log('Scoped I/O, normalized service pins and root delegation passed.');
