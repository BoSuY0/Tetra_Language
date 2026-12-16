import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { join, resolve } from 'node:path';

const [bootstrap, native, scratch] = process.argv.slice(2);
export const stage0 = resolve(bootstrap);
export const nativeSeed = process.env.TETRA_SELFHOST_SEED_TYPE === 'native';
export const stage2 = resolve(native);
export const work = resolve(scratch);

export function evaluate(exe, args, ok = true, input) {
  const env = { XDG_CACHE_HOME: join(work, 'cache'), TMPDIR: work, GOMAXPROCS: '4' };
  env.PATH = exe === stage2 ? join(work, 'empty') : process.env.PATH;
  const r = spawnSync(exe, args, { env, input, encoding: 'utf8', timeout: 24000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  const detail = [args[0], args[1], r.stderr, r.stdout].join(' ');
  if (ok) assert.equal(r.status, 0, detail);
  else assert.notEqual(r.status, 0, detail);
  return ok ? r.stdout.trim() : detail;
}
