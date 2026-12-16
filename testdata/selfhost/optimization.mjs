// Execute each supported tier on a host that can run it. Require real
// machine instructions, tail correctness and rejected unsupported tiers.
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'optimization-'));
const products = 'testdata/selfhost/products.t4';
const lanes = 'testdata/selfhost/lanes.t4';
const vectors = 'testdata/selfhost/vectors.t4';
let sequence = 0;
function build(source, options, error) {
  const file = join(dir, 'app' + ++sequence);
  const args = ['build', ...options, source, '-o', file];
  if (error) {
    assert.match(evaluate(stage2, args, false), error);
    assert.equal(existsSync(file), false);
    return;
  }
  evaluate(stage2, args);
  assert.equal(evaluate(file, []), '');
  return readFileSync(file);
}
const cpu = readFileSync('/proc/cpuinfo', 'utf8').trim().split(/\n\s*\n/);
const intel = cpu.every(s => /^vendor_id\s*:\s*GenuineIntel$/m.test(s));
const flags = cpu.map(s => new Set(/^flags\s*:\s*(.*)$/m.exec(s)?.[1].split(/\s+/)));
const tiers = [
  ['baseline', [], '660ff4da'],
  ['sse4.1', ['sse4_1'], '660f3840ca'],
  ['avx2', ['avx', 'avx2', 'xsave'], 'c4e27540ca'],
  ['avx512f', ['avx512f'], '62f2754840ca'],
];
const binary = build(products, ['-O2']);
assert.deepEqual(build(products, ['--release', '-O2']), binary);
assert.ok(build(products, ['-Os']).length < build(products, ['-O1']).length);
assert.ok(!build(products, ['-O3', '--soft-float']).includes(Buffer.from(tiers[0][2], 'hex')));
let available = true;
let best;
for (const [name, features, instruction] of tiers) {
  if (name !== 'baseline') {
    available &&= intel && flags.every(f => features.every(k => f.has(k)));
  }
  const options = ['-O3', '--cpu=' + name];
  if (!available) {
    build(products, options, /exceeds host tier|verified Intel/);
    continue;
  }
  best = build(products, options);
  assert.ok(best.includes(Buffer.from(instruction, 'hex')), name + ' dot product');
  build(lanes, options);
  const packed = build(vectors, options);
  assert.ok(packed.includes(Buffer.from('0f58c1', 'hex')), name + ' packed addition');
  assert.ok(packed.includes(Buffer.from('660fd4c1', 'hex')), name + ' wide addition');
  const multiply = { 'sse4.1': '660f3840c1', avx2: 'c4e27d40c1', avx512f: '62f27d4840c1' };
  if (multiply[name]) assert.ok(packed.includes(Buffer.from(multiply[name], 'hex')), name);
}
function digest(file) {
  return 'sha256:' + createHash('sha256').update(readFileSync(file)).digest('hex');
}

function document(path) {
  const raw = readFileSync(path, 'utf8');
  const data = JSON.parse(raw);
  assert.equal(JSON.stringify(data), raw);
  return data;
}

function verify(file) {
  const manifest = document(file + '.tcodegen.json');
  const receipt = document(file + '.tintel-compat.json');
  assert.equal(manifest.schema_version, 'tetra.native_artifact_codegen.v2');
  assert.equal(manifest.artifact_sha256, digest(file));
  assert.match(receipt.host_cpuid_snapshot_sha256, /^sha256:[a-f0-9]{64}$/);
  const { schema_version, artifact_sha256, ...variant } = manifest;
  assert.deepEqual(receipt, {
    schema_version: 'tetra.intel_artifact_compatibility.v2',
    artifact_manifest_schema_version: schema_version,
    ...variant, artifact_sha256,
    artifact_manifest_sha256: digest(file + '.tcodegen.json'),
    host_cpuid_snapshot_sha256: receipt.host_cpuid_snapshot_sha256,
  });
  return { ...variant, host: receipt.host_cpuid_snapshot_sha256 };
}

if (intel) {
  assert.deepEqual(build(products, ['-O3', '--cpu', 'native']), best);
  const sample = join(dir, 'sample.t4');
  writeFileSync(sample, 'module sample\nfunc main() -> Int:\n    return 0\n');
  const variants = ['native'];
  if (flags.every(f => f.has('sse4_1'))) variants.push('sse4.1');
  for (const cpu of variants) {
    const ref = join(dir, 'seed-' + cpu);
    const native = join(dir, 'native-' + cpu);
    const args = ['build', '--cpu', cpu, '-O3', '-o'];
    evaluate(stage0, [...args, ref, sample]);
    evaluate(stage2, [...args, native, sample]);
    assert.deepEqual(verify(native), verify(ref));
    assert.equal(evaluate(native, []), '');
    const before = digest(native);
    const proof = native + '.tintel-compat.json';
    writeFileSync(proof, 'edited');
    assert.match(evaluate(stage2, [...args, native, sample], false), /companion/);
    assert.equal(digest(native), before);
    assert.equal(readFileSync(proof, 'utf8'), 'edited');
  }
  const conflict = join(dir, 'app' + (sequence + 1) + '.tcodegen.json');
  build(sample, ['--cpu=native', '-O3', '--pgo-gen', conflict], /conflicts/);
  assert.equal(existsSync(conflict), false);
}
build(products, ['-O3', '--release'], /conflicting optimization/);
build(products, ['--cpu=avx3'], /unknown CPU tier/);
build(products, ['--target=wasm32-web', '--cpu=native'], /requires a Linux x64/);
const source = join(dir, 'float.t4');
for (const expr of ['simd<i32, 0>()', 'simd<i32, 65>(7)', 'vec3<Int>(1, 2)',
  'vec2<Bool>(true, false)', 'vec2<i8>(128, 0)', 'vec2<i32>(1, 2) + vec3<i32>(1, 2, 3)',
  'vec2<Int>(1, 2).z', 'vec2<f64>(0.0, 1.0) << vec2<f64>(1.0, 2.0)']) {
  writeFileSync(source, 'func main() -> Int:\n    let x = ' + expr + '\n    return 0\n');
  build(source, [], /vector/);
}
writeFileSync(source, 'func main() -> Int:\n    return (4.5 + 2.5) as Int - 7\n');
build(source, ['--no-sse'], /conflict with --no-sse/);
