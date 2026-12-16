import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  existsSync, mkdtempSync, mkdirSync, readFileSync, symlinkSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'surface-'));
function invoke(cc, args, valid = true) {
  return evaluate(cc, ['surface', ...args], valid);
}
const src = join(dir, 'path.svg');
const dest = join(dir, 'geometry.pathblob');
const ref = join(dir, 'baseline.pathblob');
const xml = d => '<svg viewBox="0 0 32 32"><path d="' + d + '"/></svg>';
const compile = ['compile-svg', '--out', dest, src];
for (const svg of [
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M1 2h3v4l-3 0z"/></svg>',
  '<svg viewBox="-2 3 4 5"><path d="M-2 3L2 8"/></svg>',
  xml('M1 1 C2 2 3 3 4 4 s2 2 3 3 Q8 8 9 9 t2 2 A3 4 45 1 0 20 21z'),
  xml('m.5-.5 1e1 0 v2.3e-1 H1.5 c0 0 -1 3 -4 0 z m1 2t2 3t2 3'),
  xml('M0 1 A1 1 0 1 1 1 0 a-1 4 0 0 1 0 0 a0 2 0 0 1 2 4'),
  xml('M0 1 A120.5 21.75 -23.5 1 1 -12.3 11.7 a12 3 45 0 0 2 5'),
  '<!--shape--><svg viewBox="0 0 3 3"><path d="M&#49; 1"></path><path d="M2 2z"/></svg>',
]) {
  writeFileSync(src, svg);
  invoke(stage0, ['compile-svg', '--out', ref, src]);
  invoke(stage2, compile);
  const actual = readFileSync(dest);
  const expected = readFileSync(ref);
  assert.equal(actual.readUInt32LE(0), 0x31425054);
  assert.equal(actual.readInt32LE(28) * 4, actual.length);
  assert.deepEqual(actual, expected, svg);
}
const saved = readFileSync(dest);
for (const bad of [
  '<!DOCTYPE svg>' + xml('M1 2'), '<?xml version="1.0"?>' + xml('M1 2'),
  xml('M1 0').replace('path ', 'path onclick="call()" '),
  xml('M1 0').replace('path ', 'path href="x" '),
  xml('M1 0').replace('svg ', 'svg xmlns="foreign" '),
  xml('M1 0').replace('svg ', 'svg viewBox="0 0 1 1" '),
  xml('M0 0') + xml('M0 1'), xml('M1 2A3 4 5 6 0 7 8'),
  xml('M1e999 0'), xml('M1e 0'), xml('M33554432 0'),
  xml('M0 0L' + '1 1 '.repeat(65535)), xml('M0 0') + ' '.repeat(1048576),
]) {
  writeFileSync(src, bad);
  invoke(stage2, compile, false);
  assert.deepEqual(readFileSync(dest), saved);
}
const tree = join(dir, 'audit');
mkdirSync(join(tree, '.hidden'), {recursive: true});
writeFileSync(join(tree, '.hidden', 'bad.t4'), 'LegacyBlock');
const audit = ['migrate', '--check', tree];
assert.equal(invoke(stage2, audit), 'Surface 2 migration check: clean');
writeFileSync(join(tree, 'a.t4'), '  morph.Capsule\nimport lib.core.block\n');
writeFileSync(join(tree, 'b.JSON'), '"web-canvas"');
writeFileSync(join(tree, 'c.tetra'), 'present_bgra present_rgba LegacyBlock morph.expand_');
const expected = invoke(stage0, audit, false);
assert.match(expected, /6 legacy Surface authoring issue/);
assert.equal(invoke(stage2, audit, false), expected);
assert.equal(invoke(stage2, ['run', 'examples/cli/smoke/basic/hello.tetra']), 'Hello from Tetra!');
const studio = ['check', '-I', '.', '-I', 'packages/tetra-surface', '-I', 'packages/tetra-ui'];
assert.match(invoke(stage2, [...studio, 'examples/apps/tetra_studio']), /^Checked:/);
console.log('Native Surface commands, migration and canonical SVG geometry passed.');

// The scene comes from a real compiled Tetra app. Construct the transport
// envelope independently so a decoder cannot silently ignore a bad section.
const sceneSource = 'testdata/selfhost/scene_packet.t4';
const exe = join(dir, 'scene-producer');
const frameFile = join(dir, 'scene.tsf');
const hostFile = join(dir, 'host.tsh');
const pixels = join(dir, 'frame');
const example = ['build', '-O3', '-I', '.', '-I', 'packages/tetra-surface', sceneSource];
evaluate(stage2, [...example, '-o', exe]);
const frame = execFileSync(exe, {env: {PATH: ''}, timeout: 5000});
writeFileSync(frameFile, frame);
const hashes = data => createHash('sha256').update(data).digest();
const generation = frame.readInt32LE(24);
const bytes = numbers => {
  const buffer = Buffer.alloc(4 * numbers.length);
  numbers.forEach((x, i) => buffer.writeInt32LE(x, i * 4));
  return buffer;
};
const list = bytes([
  843859028, 2, generation, 23, 2, 0, 1145850956, generation, 23, 1, ...Array(7).fill(0),
  11, 12, 13, 14, 15, -16, 64, 128, 256, 512, 0, 0, 0, 0,
]);
const damage = bytes([843924564, 2, generation, 1, 64, 0, 1, 0]);
const metrics = bytes([844383565, 2, generation, 3, 1, 2, 3, 4, 0, 0, 1, 0]);
const parts = [list, Buffer.of(4, 9), damage, metrics, Buffer.alloc(0)];
const header = Buffer.alloc(256);
frame.copy(header, 20, 20, 40);
header.writeInt32LE(843600724, 0);
header.writeInt32LE(2, 4);
header.writeInt32LE(256, 8);
header.writeInt32LE(42, 40);
header.writeInt32LE(5, 44);
let pos = 256;
const body = [header];
parts.forEach((section, i) => {
  header.writeInt32LE(pos, 52 + i * 8);
  header.writeInt32LE(section.length, 56 + i * 8);
  const padding = (-section.length) & 7;
  body.push(section, Buffer.alloc(padding));
  pos += section.length + padding;
});
header.writeInt32LE(pos, 12);
const rgba = Buffer.alloc(8 * 8 * 4, 33);
writeFileSync(pixels, rgba);
[frame.subarray(64), list, rgba].forEach((data, i) => hashes(data).copy(header, 96 + i * 32));
const host = Buffer.concat(body);
writeFileSync(hostFile, host);
const inspect = ['inspect', '--frame-packet', frameFile];
const pair = [...inspect, '--host-packet', hostFile];
for (const opts of [inspect, pair]) {
  const view = invoke(stage2, opts);
  assert.equal(view, invoke(stage0, opts));
  assert.equal(JSON.parse(view).nodes[1].parent_key_lo, 1);
}
const snapshot = join(dir, 'snapshot.json');
invoke(stage2, [...pair, '--out', snapshot]);
const savedReport = readFileSync(snapshot, 'utf8');
assert.equal(savedReport.trim(), invoke(stage0, pair));
const sources = ['provenance', '--source', sceneSource, '--dependencies', src, '--binary', exe,
  '--trace', snapshot, '--frame', pixels, ...pair.slice(1), '--out'];
const proof = join(dir, 'proof.json');
const baseline = join(dir, 'go.json');
invoke(stage0, [...sources, baseline]);
invoke(stage2, [...sources, proof]);
assert.deepEqual(readFileSync(proof), readFileSync(baseline));
const seen = JSON.parse(savedReport);
const node = seen.records.filter(r => r.kind === 'node');
const source = seen.records.find(r => r.kind === 'source-location').word_offset;
for (const [file, data, offset, value] of [
  [frameFile, frame, 4, 3],
  [frameFile, frame, 20, 123],
  [frameFile, frame, 44, 0x40000000],
  [frameFile, frame, 64 + (node[1].word_offset + 3) * 4, node[0].word_offset + 1],
  [frameFile, frame, 64 + (node[1].word_offset + 2) * 4, node[0].words[2]],
  [frameFile, frame, 64 + (source + 4) * 4, 0],
  [frameFile, frame, frame.readInt32LE(48), -1],
  [hostFile, host, 20, 123],
  [hostFile, host, 192, 1],
  [hostFile, host, 256 + 72, 13],
  [hostFile, host, header.readInt32LE(76) + 12, 0],
]) {
  const bad = Buffer.from(data);
  bad.writeInt32LE(value, offset);
  writeFileSync(file, bad);
  invoke(stage2, [...pair, '--out', snapshot], false);
  assert.equal(readFileSync(snapshot, 'utf8'), savedReport);
  writeFileSync(file, data);
}
writeFileSync(pixels, 'different');
invoke(stage2, [...sources, proof], false);
assert.deepEqual(readFileSync(proof), readFileSync(baseline));
console.log('Compiled scene, exact Host snapshot and provenance with invalid inputs passed.');

writeFileSync(pixels, rgba);
const golden = (cc, args, out, ok = true) => invoke(cc, ['golden', ...args, '--out', out], ok);
const candidate = join(dir, 'candidate');
const original = join(dir, 'original');
const approved = join(dir, 'approved');
const reference = join(dir, 'reference');
const capture = ['capture', '--case', 'test/pixels', '--target', 'headless',
  '--frame', pixels, '--provenance', proof, ...pair.slice(1)];
const approve = path => ['approve', '--capture', path, '--reviewer', 'local-test',
  '--approval-id', 'fixture:1', '--expected-frame-sha256', hashes(rgba).toString('hex')];
const compare = (a, b) => ['compare', '--capture', a, '--baseline', b];
assert.equal(golden(stage0, capture, original), golden(stage2, capture, candidate));
assert.equal(golden(stage0, approve(candidate), reference),
  golden(stage2, approve(original), approved));
for (const file of [
  'approval.json', 'capture.json', 'frame.bin', 'frame.packet', 'host.packet', 'provenance.json',
]) {
  assert.deepEqual(readFileSync(join(approved, file)), readFileSync(join(reference, file)));
}
const comparison = (path, ok) => {
  const go = join(dir, ok ? 'go-pass' : 'go-fail');
  const native = join(dir, ok ? 'native-pass' : 'native-fail');
  golden(stage0, compare(path, approved), go, ok);
  golden(stage2, compare(path, reference), native, ok);
  const result = readFileSync(join(native, 'comparison.json'));
  assert.deepEqual(result, readFileSync(join(go, 'comparison.json')));
  const {changed_bytes, max_channel_delta, pass} = JSON.parse(result);
  assert.deepEqual([changed_bytes, max_channel_delta, pass], ok ? [0, 0, true] : [2, 222, false]);
};
comparison(candidate, true);
golden(stage2, capture, original, false);
const invalid = join(dir, 'invalid');
const reject = args => {
  golden(stage2, args, invalid, false);
  assert.equal(existsSync(invalid), false);
};
reject([...approve(candidate).slice(0, -1), '0'.repeat(64)]);
reject(compare(candidate, original));
const link = join(dir, 'linked');
symlinkSync(approved, link);
reject(compare(candidate, link));
const edit = (path, key, value, check) => {
  const raw = readFileSync(path);
  writeFileSync(path, JSON.stringify({...JSON.parse(raw), [key]: value}));
  reject(check);
  writeFileSync(path, raw);
};
edit(join(approved, 'approval.json'), 'frame_sha256', '0'.repeat(64), compare(candidate, approved));
edit(join(candidate, 'capture.json'), 'width_26_6', 88, approve(candidate));
edit(proof, 'extra', true, capture);
edit(proof, 'window_id', 125, capture);
const different = Buffer.from(rgba);
different[0] = 255;
different[different.length - 1] = 0;
writeFileSync(pixels, different);
reject(capture);
hashes(different).copy(header, 160);
writeFileSync(hostFile, Buffer.concat(body));
invoke(stage2, [...sources, proof]);
const changed = join(dir, 'changed');
golden(stage2, capture, changed);
comparison(changed, false);
console.log('Verified golden review, comparison, pixel differences and immutable publication.');
