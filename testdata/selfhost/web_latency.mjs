// Validator fixtures, not observations or release performance claims.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {existsSync, mkdtempSync, readFileSync, writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {evaluate, stage0, stage2, work} from './cli.mjs';

const dir = mkdtempSync(join(work, 'latency-'));
const file = name => join(dir, name);
const sha = value => createHash('sha256').update(value).digest('hex');
const json = (path, data) => writeFileSync(file(path), JSON.stringify(data) + '\n');
const names = Array.from({length: 30}, (_, k) => 'trace-' + (30 - k) + '.json');
function fixture(i) {
  return {
    schema: 'tetra.surface.web-runner-trace.v1', stage: 'complete', exit_code: 0,
    artifact_identity: {
      package_sha256: sha('package'), wasm_sha256: sha('wasm'), loader_sha256: sha('loader'),
      support_sha256: sha('support'), runner_sha256: sha('runner'),
    },
    environment_identity: {
      runtime: 'node-browser-harness', runtime_version: process.version,
      platform: process.platform, arch: process.arch, cpu_info_sha256: sha('cpu'),
    },
    workload_identity: {
      run_index: i, workload_id: 'studio-64x48', dataset_sha256: sha('data'),
      font_sha256: sha('font'), width: 64, height: 48, release_mode: true,
    },
    timings_ms: {
      bootstrap: i === 30 ? 500 : 80.125 + i / 10, initial_present: 30.75,
      interaction_step: 2e-7, interaction_present: 3.141592653589793,
    },
    frame_metrics: Array.from({length: 20}, (_, j) => ({
      flags: 5, frameBuildMicros: 2000 + j + i, rasterMicros: j === 19 ? 40000 : 1500,
      inputTimestampMS: 1000, inputSerial: j + 1,
      presentedTimestampMS: 1000.25 + j, inputToPresentMS: 0.25 + j,
    })),
  };
}
const source = {schema: 'tetra.surface2.performance.web-latency-manifest.v1', traces: names};
json('input.json', source);
for (let i = 1; i <= 30; i++) json('trace-' + i + '.json', fixture(i));
function check(cc, name, ok = true) {
  const out = file(name + '.json');
  const args = ['surface', 'measure', 'web-latency',
    '--manifest', file('input.json'), '--out', out];
  const result = evaluate(cc, args, ok);
  assert.equal(existsSync(out), ok, result);
  return ok ? readFileSync(out, 'utf8') : result;
}
const actual = check(stage2, 'summary');
assert.equal(actual, check(stage0, 'control'));
const summary = JSON.parse(actual);
assert.equal(summary.cold_meaningful_p95_ms, 113.775);
assert.equal(summary.input_to_present_p95_ms, 19.25);
assert.equal(summary.frame_build_raster_p95_ms, 3.547);
for (const change of [
  x => { x.workload_identity.run_index = 2; },
  x => { x.workload_identity.width++; },
  x => { x.environment_identity.cpu_info_sha256 = sha('changed'); },
  x => { x.timings_ms.initial_present = 200; },
  x => { x.timings_ms.bootstrap = 0; },
  x => { x.artifact_identity.runner_sha256 = sha('changed'); },
  x => { x.frame_metrics[0].flags = 8; },
  x => { x.frame_metrics[0].inputToPresentMS += 0.51; },
  x => { x.frame_metrics[0].inputTimestampMS = 0; },
  x => { x.frame_metrics[0].extra = true; },
  x => { x.stage = 'created'; },
  x => { x.extra = true; },
]) {
  const changed = fixture(1);
  change(changed);
  json('trace-1.json', changed);
  check(stage2, 'rejected', false);
}
// The live harness adds profiles and allocation data. An uncorrelated
// frame has a -1 sentinel; it must never count as a latency observation.
const full = fixture(1);
full.profiles = [];
full.timings_ms.close_step = 0.1;
full.frame_metrics.push({
  handle: 1, generation: 21, workerWakeups: 0, allocatedBytes: 0, allocationCount: 0,
  flags: 0, frameBuildMicros: 0, rasterMicros: 0, inputTimestampMS: 0, inputSerial: 0,
  presentedTimestampMS: 1021, inputToPresentMS: -1,
});
json('trace-1.json', full);
check(stage2, 'current');
source.traces[0] = '../outside.json';
json('input.json', source);
check(stage2, 'outside', false);
console.log('Web timing correlation, stable identities, per-run and cross-run p95 passed.');
