// Check the public grammar and the boundary between compiler and program arguments.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work } from './cli.mjs';

const sample = 'module sample\nfunc main() -> Int\nuses io:\n    print("Ω hi\\n")\n    return 17\n';
const program = 'Ω hi\n';

for (const exe of [stage0, stage2]) {
  const cwd = mkdtempSync(join(work, 'commands-'));
  const file = name => join(cwd, name);
  const env = { TMPDIR: cwd, XDG_CACHE_HOME: file('cache'), GOMAXPROCS: '2' };
  env.PATH = exe === stage2 ? '' : process.env.PATH;
  function invoke(args, status, output = '', binary = exe) {
    const r = spawnSync(binary, args, { cwd, env, encoding: 'utf8', timeout: 12000 });
    assert.ifError(r.error);
    const label = [binary, ...args, r.stderr, r.stdout].join(' ');
    assert.equal(r.status, status, label);
    assert.equal(r.stdout, output, label);
    if ([1, 2].includes(status)) assert.ok(r.stderr.trim(), label);
    else assert.equal(r.stderr, '', label);
  }
  writeFileSync(file('sample.t4'), sample);
  writeFileSync(file('arguments.t4'), `module arguments

import lib.core.os as os

func main() -> Int
uses io, mem, alloc:
    var argv = core.make_u8(8192)
    let size = os.args_into(argv) as Int
    let expected = "--help\\x00\\x00-o\\x00two words\\x00"
    var at = 0
    while at < size && argv[at] != 0:
        at += 1
    if size != at + 1 + expected.len:
        return 4
    var i = 0
    while i < expected.len:
        if argv[at + 1 + i] != expected[i]:
            return 5
        i += 1
    return 17
`);
  invoke(['check', '--', 'sample.t4'], 0, 'Checked: sample.t4\n');
  invoke(['build', '-release=0', '--O1', '-target=linux-x64', '--o=out', 'sample.t4'],
    0, 'Built: out\n');
  invoke([], 17, program, file('out'));
  invoke(['build', '--interface-only=True', '-o', 'skip', '--emit=obj', 'sample.t4'],
    0, 'Interface-only build checked: sample.t4\n');
  assert.equal(existsSync(file('skip')), false);
  invoke(['run', 'arguments.t4', '--', '--help', '', '-o', 'two words'], 17);
  assert.equal(existsSync(file('two words')), false);
  for (const flags of [['--bogus'], ['--jobs=x'], ['-O1', '-O3'], ['--debug=maybe'],
    ['--all-targets'], ['--interface-only', '--build-manifest=manifest.json']]) {
    invoke(['build', ...flags, 'sample.t4'], 2);
  }
  invoke(['check', '--emit=exe', 'sample.t4'], 2);
  invoke(['bench', '--abi'], 2);
  invoke(['bench', '--brutal'], 2);
  invoke(['test', '--fuzz', '--atomic-stress'], 2);
  invoke(['test', '--target=wasm32-web', '--atomic-stress'], 2);
  invoke(['build', '--emit=todex', 'sample.t4'], 0, 'sample.tdx\n');
  invoke(['materialize', 'sample.tdx', '-o', 'guest'], 0, 'guest\n');
  invoke([], 17, program, file('guest'));

  mkdirSync(file('app/src'), { recursive: true });
  writeFileSync(file('app/src/sample.t4'), sample);
  writeFileSync(file('app/Capsule.t4'), `manifest "tetra.capsule.v1"
capsule Sample:
    id "tetra://example/sample"
    version "1.0.0"
    entry "src/sample.t4"
    target "linux-x64"
    allow:
        io
`);
  const entry = file('app/src/sample.t4') + '\n';
  for (const arg of ['./app', 'app/src/sample.t4']) {
    invoke(['check', arg], 0, 'Checked: ' + entry);
    invoke(['build', '--interface-only', arg], 0, 'Interface-only build checked: ' + entry);
  }

  if (exe !== stage2) continue;
  // The native driver validates actor options even if the entry uses no actors.
  for (const name of ['build', 'run']) {
    for (const option of ['--actor-workers=100', '--actor-limit=65537', '--actor-workers=-1',
      '--actor-mailbox-bytes=1']) invoke([name, option, 'sample.t4'], 1);
    invoke([name, '--actor-workers=2', '--actor-limit=1', 'sample.t4'], 1);
    invoke([name, '--actor-workers=2', '--deterministic-clock', 'sample.t4'], 1);
  }
  invoke(['check', '--target=linux-x64', 'sample.t4'], 0, 'Checked: sample.t4\n');
  invoke(['materialize', '-Os', 'sample.tdx', '-o', 'small'], 0, 'small\n');
  invoke([], 17, program, file('small'));
  // A retained image is the executable we just built, even with a colliding PATH entry.
  mkdirSync(file('bin'));
  writeFileSync(file('bin/kept'), '#!/bin/sh\nexit 43\n', { mode: 0o700 });
  env.PATH = file('bin');
  invoke(['run', '-o', 'kept', 'sample.t4'], 17, program);
  invoke([], 17, program, file('kept'));
}
console.log('Core flags, diagnostics, selected entries, guest arguments and outputs passed.');
