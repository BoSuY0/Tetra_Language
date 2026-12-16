// Rebuild only unmodified generated files. Never follow an output link or
// replace a source, a hand-edited companion or an unrelated executable.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  chmodSync, existsSync, linkSync, mkdtempSync, readFileSync, readdirSync,
  statSync, symlinkSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'publish-'));
const path = name => join(root, name);
const source = path('sample.t4');
const app = path('app');
const bundle = path('test.tdx');
const web = path('web.wasm');
const code = n => `module sample
func main() -> Int
uses io:
    print("value ${n}")
    return ${n}
`;
const env = { PATH: '', XDG_CACHE_HOME: path('cache'), TMPDIR: root };

function exec(args, status = 0, binary = stage2) {
  const r = spawnSync(binary, args, { env, cwd: root, encoding: 'utf8', timeout: 5000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null, args.join(' '));
  assert.equal(r.status, status, args.join(' ') + '\n' + r.stderr);
  return r;
}

writeFileSync(source, code(4));
const run = ['run', '-g', '-o', app, source];
assert.equal(exec(run, 4).stdout, 'value 4');
assert.ok(readFileSync(app + '.debug').includes(Buffer.from('.debug_line')));
assert.equal(exec([], 4, app).stdout, 'value 4');
const first = readFileSync(app);
writeFileSync(source, code(7));
assert.equal(exec(run, 7).stdout, 'value 7');
assert.notDeepEqual(readFileSync(app), first);
assert.equal(exec([], 7, app).stdout, 'value 7');
writeFileSync(source, 'module bad\nfunc main(\n');
exec(run, 1);
assert.equal(exec([], 7, app).stdout, 'value 7');

writeFileSync(source, code(0));
const build = ['build', '--memory-runtime-v2=false', source];
exec(build);
assert.match(exec([...build, '--allocator=arena'], 2).stderr, /conflicting allocator/);
for (const cli of [stage0, stage2]) {
  const invalid = ['build', '--memory-runtime-v2=false', '--allocator=arena', source];
  assert.match(exec(invalid, 2, cli).stderr, /allocator/);
}
assert.equal(exec([], 0, app).stdout, 'value 0');
exec(['build', '--legacy-memory-runtime=false', source]);
const wasi = ['run', '--target=wasm32-wasi', '-o', path('wasi.wasm'), source];
assert.equal(exec(wasi).stdout, 'value 0');
assert.ok(WebAssembly.validate(readFileSync(path('wasi.wasm'))));
const webBuild = ['build', '--target=wasm32-web', '-o', web, source];
exec(webBuild);
writeFileSync(source, code(8));
exec(webBuild);
const wasm = readFileSync(web);
assert.ok(WebAssembly.validate(wasm));
writeFileSync(path('web.mjs'), 'edited');
writeFileSync(source, code(9));
assert.match(exec(webBuild, 1).stderr, /companion/);
assert.deepEqual(readFileSync(web), wasm);
assert.equal(readFileSync(path('web.mjs'), 'utf8'), 'edited');

exec(['build', '--emit=todex', '-o', bundle, source]);
const signed = readFileSync(bundle);
for (const cli of [stage0, stage2]) {
  assert.match(exec(['materialize', bundle], 2, cli).stderr, /-o/);
  assert.match(exec(['materialize', '-o', bundle, bundle], 2, cli).stderr, /differ/);
}
assert.deepEqual(readFileSync(bundle), signed);
assert.equal(exec(['run', bundle], 9).stdout, 'value 9');

const another = path('another');
const rebuild = file => [...build, '-o', file];
symlinkSync(app, another);
exec(rebuild(another), 1);
linkSync(app, path('alias'));
exec(rebuild(app), 1);
assert.equal(exec([], 0, app).stdout, 'value 0');
exec(rebuild(source), 1);
assert.equal(readFileSync(source, 'utf8'), code(9));
const edited = path('edited');
exec(rebuild(edited));
const saved = statSync(edited).mode;
chmodSync(edited, 0o400);
exec(rebuild(edited), 1);
chmodSync(edited, saved);
const bytes = readFileSync(edited);
bytes[bytes.length - 1] ^= 1;
writeFileSync(edited, bytes);
exec(rebuild(edited), 1);
assert.deepEqual(readFileSync(edited), bytes);
assert.ok(!readdirSync(root).some(name => name.startsWith('.tetra-edit-')));
assert.ok(!existsSync(path('.debug')));
