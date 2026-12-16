// Compare typed kernels and exercise the signed wire decoder on real programs.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { generateKeyPairSync, sign } from 'node:crypto';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'render-'));
const smoke = 'packages/tetra-surface/tests/web_adapter_smoke.t4';
const draw = 'packages/tetra-surface/lib/engine/draw_batch.t4';
const glass = 'packages/tetra-ui/lib/ui/liquid_glass.t4';
const program = join(root, 'program.t4');
const reference = (compiler, src, name, args = []) => {
  const file = join(root, name);
  evaluate(compiler, ['build', '--emit=render-ir', ...args, '-o', file, src]);
  return readFileSync(file, 'utf8');
};
for (const [i, [file, ...args]] of [
  [draw], [glass], [smoke, '--shader-gpu', '--shader-pixel-format=rgba8unorm'],
  [glass, '--shader-entry', 'capture'],
].entries()) {
  const foreign = reference(stage0, file, 'reference-' + i, args);
  assert.equal(reference(stage2, file, 'native-' + i, args), foreign);
}

const rejected = join(root, 'rejected');
const header = '@shader(fragment)\nfunc shade(x: f32) -> vec4:\n';
for (const [body, pattern] of [
  ['return print(x)', /pure shader/],
  ['let a = vec2(1)\n    return vec4(a.z)', /component/],
  ['return vec4(0.0f64)', /require f32/],
  ['if x > 0:\n        return vec4(fwidth(x))\n    return vec4(0)', /uniform fragment/],
  ['if x > 0:\n        let a = vec4(0)\n    return a', /unknown shader value/],
  ['if x > 0:\n        return vec4(1)', /paths return/],
  ['var v = vec4(0)\n    return v', /immutable/],
]) {
  writeFileSync(program, header + '    ' + body + '\n');
  const args = ['build', '--emit=render-ir', '-o', rejected, program];
  assert.match(evaluate(stage2, args, false), pattern);
  assert.equal(existsSync(rejected), false);
}

const src = readFileSync(smoke, 'utf8');
const parts = [draw, glass].map(path => {
  const input = readFileSync(path, 'utf8');
  return input.slice(input.indexOf('@shader('));
});
parts.push(src.slice(src.indexOf('@shader('), src.indexOf('func packet(')));
parts.push(`@shader(compute)
func divide(
    @builtin(global_id) id: vec3<u32>,
    @binding(0, 0) numbers: storage<i32>,
    @binding(0, 1) result: storage<i32>
) -> void:
    let n = numbers[id.x]
    result[id.z] = n / (id.y as i32) + (n as f32) as i32

func main() -> Int:
    return 0
`);
writeFileSync(program, parts.join('\n'));
const section = file => {
  const wasm = new WebAssembly.Module(readFileSync(file));
  const [raw] = WebAssembly.Module.customSections(wasm, 'tetra.wgsl.v1');
  return JSON.parse(new TextDecoder().decode(raw));
};
const web = [stage0, stage2].map((compiler, i) => {
  const file = join(root, 'shader-' + i + '.wasm');
  evaluate(compiler, ['build', '--target', 'wasm32-web', '-o', file, program]);
  return section(file);
});
assert.equal(web[0].length, 13);
const shaderOptions = ['--shader-pixel-format', 'rgba8unorm'];
const spvArgs = ['build', '--emit=spirv', ...shaderOptions, '-o', rejected];
assert.match(evaluate(stage2, [...spvArgs, program], false), /--shader-entry/);
assert.match(evaluate(stage2, [...spvArgs, '--shader-gpu=false', program], false), /pure/);
assert(!existsSync(rejected));
let validated = 0;
for (const [i, entry] of web[0].entries()) {
  assert.equal(web[1][i]?.Name, entry.Name);
  assert.deepEqual(web[1][i], entry, entry.Name);
  const spirv = [stage0, stage2].map((exe, j) => {
    const file = join(root, `kernel-${i}-${j}.spv`);
    evaluate(exe, ['build', '--emit=spirv', ...shaderOptions, '--shader-entry',
      entry.Name, '-o', file, program]);
    return readFileSync(file);
  });
  assert.deepEqual(spirv[0], spirv[1], entry.Name);
  const source = [stage0, stage2].map((exe, j) => {
    const file = join(root, `kernel-${i}-${j}.c`);
    evaluate(exe, ['build', '--emit=shader-c', ...shaderOptions, '--shader-gpu',
      '--shader-entry', entry.Name, '-o', file, program]);
    return readFileSync(file);
  });
  assert.deepEqual(source[0], source[1], entry.Name);
  assert.equal(spirv[1].readUInt32LE(0), 0x07230203);
  const check = spawnSync('spirv-val', ['--target-env', 'vulkan1.1', '-'], {
    input: spirv[1], timeout: 5000
  });
  if (check.error?.code !== 'ENOENT') {
    assert.ifError(check.error);
    assert.equal(check.status, 0, check.stderr.toString());
    validated++;
  }
}
console.log(`SPIR-V: ${web[0].length} matching kernels; ${validated} checked by spirv-val`);
const objects = ['screen', 'tint', 'divide'].map(name => {
  const obj = join(root, name + '.o');
  const source = name === 'tint' ? 'testdata/selfhost/color.t4' : program;
  evaluate(stage2, ['build', '--emit=shader-obj', ...shaderOptions, '--shader-gpu',
    '--shader-entry', name, '-o', obj, source]);
  return obj;
});
const executable = join(root, 'host');
evaluate('cc', ['-std=c11', '-I.', 'testdata/selfhost/shaders.c', ...objects,
  '-lm', '-o', executable]);
evaluate(executable, []);
console.log('CPU raster: matching C11 and executed vertex, fragment and compute objects.');
const webLoader = await import(pathToFileURL(join(root, 'shader-1.mjs')));
const module = new WebAssembly.Module(readFileSync(join(root, 'shader-1.wasm')));
assert.deepEqual(webLoader.readTetraWGSL(module), web[1]);
assert.equal(new WebAssembly.Instance(module).exports.tetra_main(), 0);
const end = src.indexOf('@shader(fragment)\nfunc glass');
const kernels = src.slice(src.indexOf('@shader(vertex)'), end);
writeFileSync(program, kernels + '\nfunc main() -> Int:\n    return 0\n');
for (const [i, tool] of [stage0, stage2].entries()) {
  const bundle = join(root, 'portable-' + i + '.tdx');
  evaluate(tool, ['build', '--emit=todex', '-o', bundle, program]);
  const exe = join(root, 'linux-' + i);
  evaluate(stage2, ['materialize', '--target', 'linux-x64', '-o', exe, bundle]);
  evaluate(exe, []);
  const wasm = join(root, 'web-' + i + '.wasm');
  evaluate(stage2, ['materialize', '--target', 'wasm32-web', '-o', wasm, bundle]);
  const app = new WebAssembly.Instance(new WebAssembly.Module(readFileSync(wasm)));
  assert.equal(app.exports.tetra_main(), 0);
  if (i === 0) continue;
  const materialize = (compiler, mode, target = 'linux-x64') => {
    const name = (compiler === stage0 ? 'ref-' : 'out-') + target + '-' + mode;
    const output = join(root, name + (target === 'wasm32-web' ? '.wasm' : ''));
    evaluate(compiler, ['materialize', '--target', target, '--render=' + mode, '-o',
      output, bundle]);
    if (target === 'linux-x64') evaluate(output, []);
    return output;
  };
  const render = path => JSON.parse(readFileSync(path + '.render/render.json', 'utf8'));
  for (const mode of ['spirv', 'cpu']) {
    const oracle = materialize(stage0, mode);
    const actual = materialize(stage2, mode);
    const graph = render(actual);
    assert.deepEqual(graph, render(oracle));
    assert.equal(graph.backend, mode);
    assert.ok(Object.keys(graph.kernels).length > 1);
    for (const name of Object.values(graph.kernels)) {
      const file = actual + '.render/' + name;
      if (mode === 'spirv') {
        assert.deepEqual(readFileSync(file), readFileSync(oracle + '.render/' + name));
      } else {
        assert.match(evaluate('readelf', ['-h', file]), /REL \(Relocatable/);
      }
    }
  }
  assert.deepEqual(render(exe), render(materialize(stage2, 'vulkan')));
  assert.ok(!existsSync(materialize(stage2, 'none') + '.render'));
  const plain = new WebAssembly.Module(readFileSync(materialize(stage2, 'none', 'wasm32-web')));
  assert.equal(WebAssembly.Module.customSections(plain, 'tetra.wgsl.v1').length, 0);
  assert.ok(section(wasm).length > 1);
  const wrong = ['materialize', '--target=wasm32-web', '--render=cpu', '-o', rejected, bundle];
  assert.match(evaluate(stage2, wrong, false), /compatible host target/);
  assert.ok(!existsSync(rejected));
  writeFileSync(rejected + '.render', 'kept');
  assert.match(evaluate(stage2, ['materialize', bundle, '-o', rejected], false), /render output/);
  assert.equal(readFileSync(rejected + '.render', 'utf8'), 'kept');
  assert.ok(!existsSync(rejected));
  // Preserve the signature contract while corrupting the IR's storage index.
  const payload = readFileSync(bundle).subarray(41, -64);
  const marker = Buffer.from([5, ...Buffer.from('store'), 0, 0, 2]);
  const offset = payload.indexOf(marker);
  assert.ok(offset >= 0);
  const changed = Buffer.from(payload);
  changed[offset + marker.length] = 0;
  const { publicKey, privateKey } = generateKeyPairSync('ed25519');
  const bytes = Buffer.concat([
    Buffer.from('TETRATDX\x01'), publicKey.export({ format: 'der', type: 'spki' }).subarray(-32),
    changed
  ]);
  const bad = join(root, 'invalid.tdx');
  writeFileSync(bad, Buffer.concat([bytes, sign(null, bytes, privateKey)]));
  const result = evaluate(stage2, ['materialize', '-o', rejected, bad], false);
  assert.match(result, /expected an earlier shader value/);
  assert.equal(existsSync(rejected), false);
}
console.log('RenderIR: matching kernels, resource checks and signed graphs passed.');
