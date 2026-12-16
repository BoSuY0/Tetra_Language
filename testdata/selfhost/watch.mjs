import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import {
  existsSync, mkdtempSync, readFileSync, renameSync, unlinkSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'run-watch-'));
const path = name => join(dir, name);
const env = { PATH: '', TMPDIR: dir, XDG_CACHE_HOME: path('local'), TETRA_SAMPLE: 'scope' };
const entry = path('main.t4');
const dependency = path('value.t4');
const bundle = path('live.tdx');

function cli(args, status = 0, home = env.XDG_CACHE_HOME, compiler = stage2) {
  const res = spawnSync(compiler, args, {
    env: { ...env, XDG_CACHE_HOME: home }, encoding: 'utf8', timeout: 6000,
  });
  assert.ifError(res.error);
  assert.equal(res.status, status, res.stderr);
  return res.stderr;
}

function save(name, data) {
  writeFileSync(path('new'), data);
  renameSync(path('new'), name);
}

async function watch(args, exercise) {
  const child = spawn(stage2, ['run', '--watch', ...args], { env });
  const closed = once(child, 'close');
  let log = '';
  let cursor = 0;
  let notify = () => {};
  for (const fd of [child.stdout, child.stderr]) {
    fd.setEncoding('utf8').on('data', data => {
      log += data;
      notify();
    });
  }
  function wait(value) {
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(Error('missing ' + value + ': ' + log)), 5000);
      notify = () => {
        const at = log.indexOf(value, cursor);
        if (at < 0) return;
        clearTimeout(timer);
        cursor = at + value.length;
        notify = () => {};
        resolve();
      };
      notify();
    });
  }
  function children() {
    const name = '/proc/' + child.pid + '/task/' + child.pid + '/children';
    return readFileSync(name, 'utf8').trim().split(/\s+/).filter(Boolean);
  }
  try {
    await exercise(wait, children);
    child.kill('SIGINT');
    assert.deepEqual(await closed, [0, null], log);
    return log;
  } finally {
    if (child.exitCode === null) child.kill('SIGKILL');
    await closed;
  }
}

const value = token => `module value
pub func emit() -> Int
uses io:
    print("${token}")
    return 0
`;
save(entry, `module main
import lib.sys.linux as linux
import value as item

func main() -> Int
uses io:
    item.emit()
    linux.syscall0(34u64)
    return 0
`);
save(dependency, value('first image'));
assert.match(cli(['build', '--watch', entry], 2), /requires run/);
assert.match(cli(['build', '--watch', entry], 2, undefined, stage0), /watch/);
const conflict = ['run', '--watch', '--adaptive-opt', bundle];
for (const compiler of [stage0, stage2]) {
  assert.match(cli(conflict, 2, undefined, compiler), /cannot be combined/);
}
assert.match(cli(['run', '--watch', '--target=wasm32-web', entry], 2), /Linux x64/);
let final = '';
const changes = await watch(['-I', '.', '--jobs=2', entry], async (wait, children) => {
  await wait('first image');
  const original = children();
  assert.equal(original.length, 1);
  save(dependency, value('first image'));
  save(dependency, value('first image') + '// comment only\n');
  await wait('watch: unchanged');
  assert.deepEqual(children(), original);
  save(dependency, 'module value\npub func (\n');
  await wait('watch: build failed');
  assert.deepEqual(children(), original);
  save(dependency, value('second image'));
  await wait('second image');
  assert.notDeepEqual(children(), original);
  unlinkSync(dependency);
  await wait('watch: build failed');
  save(dependency, value('third image'));
  await wait('third image');
  final = children()[0];
});
assert.ok(final && !existsSync('/proc/' + final));
assert.equal(changes.match(/watch: started/g).length, 3);

function build(token, name, home) {
  save(entry, `module main
func main() -> Int
uses io:
    print("${token}")
    return 0
`);
  cli(['build', '--emit=todex', entry, '-o', path(name)], 0, home);
  return readFileSync(path(name));
}
const first = build('local one', 'one.tdx');
const second = build('local two', 'two.tdx');
const denied = build('never launched', 'foreign.tdx', path('foreign'));
save(bundle, first);
const signed = await watch([bundle], async wait => {
  await wait('local one');
  save(bundle, denied);
  await wait('untrusted Todex signer');
  await wait('watch: build failed');
  save(bundle, second);
  await wait('local two');
  save(bundle, first);
  await wait('local one');
});
assert.ok(!signed.includes('never launched'));
assert.match(signed, /Todex cache hit/);

// Watching must use the accepted worker's grants. The supervisor did not
// read the Capsule and cannot infer the child's environment from its argv.
save(entry, `module main
import lib.core.os.environment as config
import lib.core.wire as wire
func main() -> Int
uses io, link:
    var bytes = wire.allocate(16)
    let length = config.env("TETRA_SAMPLE", bytes, 0, 16)
    if length == 5 && wire.equals_text(bytes, 0, "scope"):
        print("grant present")
    wire.close(bytes)
    return 0
`);
const run = ['-I', '.', entry];
const isolated = spawnSync(stage2, ['run', ...run], { env, encoding: 'utf8', timeout: 5000 });
assert.ifError(isolated.error);
assert.equal(isolated.status, 0, isolated.stderr);
assert.equal(isolated.stdout, '');
const grants = readFileSync('testdata/selfhost/environment/Capsule.t4', 'utf8');
save(path('Capsule.t4'), grants);
await watch(run, async wait => {
  await wait('grant present');
  save(path('Capsule.t4'), grants.replace('env.read("TETRA_SAMPLE")', ''));
  await wait('missing Capsule permission env.read');
  await wait('watch: build failed');
  save(path('Capsule.t4'), grants);
  await wait('watch: unchanged');
});
