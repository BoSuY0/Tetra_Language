#!/usr/bin/env node

import fs from 'node:fs';
import process from 'node:process';
import { WASI } from 'node:wasi';

try {
  const args = process.argv.slice(2);
  const env = Object.create(null);
  const preopens = Object.create(null);
  while (args[0] === '--dir' || args[0] === '--env') {
    const flag = args.shift();
    const value = args.shift();
    if (!value) throw new Error(`${flag} requires a value`);
    if (flag === '--dir') {
      const [host, guest = '.'] = value.split('::');
      if (!host || !guest) throw new Error('--dir requires HOST[::GUEST]');
      preopens[guest] = host;
    } else {
      const end = value.indexOf('=');
      if (end <= 0) throw new Error('--env requires NAME=VALUE');
      env[value.slice(0, end)] = value.slice(end + 1);
    }
  }
  const wasmPath = args[0];
  if (!wasmPath) {
    console.error('usage: wasi_run_module.mjs [--dir HOST[::GUEST]] ' +
      '[--env KEY=VALUE] MODULE [args]');
    process.exit(2);
  }
  const bytes = fs.readFileSync(wasmPath);
  const wasi = new WASI({
    version: 'preview1',
    args,
    env,
    preopens,
  });
  const module = await WebAssembly.compile(bytes);
  const instance = await WebAssembly.instantiate(module, {
    wasi_snapshot_preview1: wasi.wasiImport,
  });
  if (typeof instance.exports._start !== 'function') {
    console.error('wasi module missing _start export');
    process.exit(1);
  }
  const exitCode = wasi.start(instance);
  process.exit((Number(exitCode) || 0) & 0xff);
} catch (err) {
  if (err && typeof err === 'object' && typeof err.code === 'number') {
    const exitCode = Number(err.code) & 0xff;
    process.exit(exitCode);
  }
  console.error(String(err && err.stack ? err.stack : err));
  process.exit(1);
}
