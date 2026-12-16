// Exercise the public command grammar before any project or account lookup.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work } from './cli.mjs';

const commands = [
  'version', 'targets', 'features', 'formats', 'new', 'project', 'workspace', 'interface',
  'doctor', 'actor-net', 'net', 'check', 'prove', 'build', 'materialize', 'run', 'smoke',
  'surface', 'fmt', 'test', 'bench', 'doc', 'inspect', 'clean', 'eco', 'add', 'remove',
  'update', 'lsp',
];
const groups = {
  new: 'app lib workspace driver-linux driver-freestanding surface-app',
  'actor-net': 'node',
  net: 'up status trace call deploy',
  inspect: 'symbols',
  workspace: 'init add remove list check graph sync build test run',
  project: 'info sync deps',
  'project deps': 'list check add remove',
  eco: 'verify pack unpack artifacts seed needmap vault trust materialize login publish download ' +
    'tetrahub pin commit branch diff merge log push pull mirror',
  'eco artifacts': 'build check',
  'eco vault': 'add list verify',
  'eco seed': 'import export',
  'eco trust': 'snapshot',
  'eco tetrahub': 'serve publish download mirror fetch',
  surface: 'check run dev inspect migrate provenance golden measure compile-svg',
  'surface golden': 'capture approve compare',
  'surface measure': 'soak freeze-pairs compare web-latency',
};
const cwd = mkdtempSync(join(work, 'usage-'));
const env = { PATH: '', TMPDIR: cwd, XDG_CACHE_HOME: cwd, GOMAXPROCS: '2' };
function invoke(exe, args) {
  const r = spawnSync(exe, args, { cwd, env, timeout: 6000, encoding: 'utf8' });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.ok((r.stdout + r.stderr).trim(), args.join(' '));
  return r;
}
const channels = r => [r.status, Boolean(r.stdout), Boolean(r.stderr)];
function compare(args, expected) {
  const label = args.join(' ');
  const reference = invoke(stage0, args);
  const actual = invoke(stage2, args);
  assert.deepEqual(channels(actual), channels(reference), label + ': ' + actual.stderr);
  if (expected !== undefined) assert.equal(actual.status, expected, label);
  if (actual.status === 0) {
    const usage = actual.stdout + actual.stderr;
    assert.match(usage, /usage/i, label);
    // Go lists -name; the native seed also prints --name. Compare the actual names.
    const flags = new Set(Array.from(usage.matchAll(/(?:^|[\s[|])--?([\w-]+)/g), m => m[1]));
    const listed = /^  --?(\w[\w-]*)(?=[ \t=]|$)/gm;
    for (const m of (reference.stdout + reference.stderr).matchAll(listed)) {
      assert.ok(flags.has(m[1]), label + ' missing option: ' + m[1]);
    }
  }
  return actual;
}

assert.equal(new Set(commands).size, 29);
for (const option of ['-h', '--help']) {
  const overview = compare([option], 0).stdout.split(/\s+/);
  for (const name of commands) {
    assert.ok(overview.includes(name), name);
    const r = compare([name, option], 0);
    assert.ok((r.stdout + r.stderr).includes(name), name);
    if (name === 'eco') assert.match(r.stdout, /eco verify --lock/);
    if (name === 'add') assert.match(r.stderr, /--git/);
  }
  const bad = compare(['not-a-command', option], 2);
  assert.match(bad.stderr, /unknown command "not-a-command"/);
}
for (const name of commands) {
  // prove takes exactly one path. A leading dash does not make it a switch.
  const bad = compare([name, '--definitely-invalid'], name === 'prove' ? 1 : 2);
  assert.equal(bad.stdout, '', name);
}
for (const args of [[], ['not-a-command'], ['add'], ['remove'], ['update', 'id'],
  ['add', 'bad/id/'], ['remove', 'bad/id/'], ['add', 'library@not-semver']]) {
  compare(args, 2);
}

let nested = 0;
for (const [group, names] of Object.entries(groups)) {
  for (const name of names.split(' ')) {
    const args = [...group.split(' '), name, '--help'];
    if (group === 'workspace' && name === 'init') {
      // Go creates a directory named "--help". Native help must be read-only.
      const r = invoke(stage2, args);
      assert.equal(r.status, 0);
      assert.match(r.stdout, /usage: tetra workspace init/);
    } else {
      const r = compare(args);
      if (group === 'eco' && name === 'verify') assert.match(r.stderr, /Usage of eco verify:/);
      if (group === 'surface measure' && name === 'web-latency') {
        assert.match(r.stderr, /30 Web runner traces/);
      }
    }
    nested++;
  }
}
assert.equal(nested, 81);
assert.deepEqual(readdirSync(cwd), []);
console.log('Usage and exit codes: 29 commands, 81 subcommand paths, no files created.');
