// Pin the test entry points independently of the compiler's discovery
// logic. A missed test must fail even when every discovered test passes.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { evaluate, stage2 } from './cli.mjs';

const service = 'examples/services/microservices/';
const capsule = service + 'backend_capsule_source_root_service/';
const surface = 'packages/tetra-surface/';
const modules = [
  'examples/cli/flow/flow_grammar_surface_smoke.tetra',
  'examples/cli/projects/dogfood_cli/src/main.tetra',
  'examples/cli/projects/hello_t4/tests/main_test.t4',
  'examples/cli/smoke/basic/tooling_tests.tetra',
  capsule + 'tests/gateway_routes.tetra',
  capsule + 'tests/policy_clamps.tetra',
  service + 'compiler/pipeline/compiler_test_command_service.tetra',
  service + 'parallel/task_result/parallel_task_test_command_service.tetra',
  ...['relations', 'supervisor', 'task_payload_v1', 'task_scope', 'typed_actor_v1',
    'typed_send_v1'].map(name => 'lib/core/actors/' + name + '.tetra'),
  ...['text_document_v1', 'text_history_v1', 'text_snapshot_v1']
    .map(name => surface + 'lib/core/surface/' + name + '.tetra'),
  ...['surface_prepared_raster_plan', 'surface_render_domain']
    .map(name => surface + 'lib/core/' + name + '.tetra'),
  ...['text', 'spatial', 'graph', 'layout', 'caps']
    .map(name => surface + 'tests/engine_' + name + '_test.t4'),
  ...['frame', 'multipart', 's3', 'sigv4', 'sse', 'text', 'url']
    .map(name => 'packages/tetra-edge/tests/' + name + '_test.t4'),
  ...['config', 'events', 'names', 'router']
    .map(name => 'packages/tetra-service/tests/' + name + '_test.t4'),
  ...['decimal', 'fields', 'money', 'regex', 'text', 'time', 'zone']
    .map(name => 'packages/tetra-types/tests/' + name + '_test.t4'),
];
assert.equal(new Set(modules).size, 42);
const expected = [];
const failures = [];
for (const file of modules) {
  const paths = ['-I', '.'];
  const tested = /^(packages\/[^/]+)\//.exec(file);
  if (tested) paths.push('-I', tested[1]);
  if (file.startsWith(capsule)) paths.push('-I', capsule + 'src');
  const names = [...readFileSync(file, 'utf8').matchAll(/^test "([^"]+)":/gm)].map(m => m[1]);
  assert(names.length, file);
  try {
    const out = evaluate(stage2, ['test', ...paths, file]);
    const passed = [...out.matchAll(/^PASS (.+)$/gm)].map(m => m[1]);
    assert.deepEqual(passed.sort(), names.sort(), file);
    assert(out.endsWith(`Tetra tests: ${names.length}/${names.length} passed`), out);
    for (const name of names) expected.push([file, name]);
    console.log(file, passed.length);
  } catch (error) {
    failures.push(file + ': ' + error.message);
  }
}
assert.equal(failures.length, 0, failures.join('\n'));

// The daily command must find the same tests without hand-supplied import
// roots. A successful exit alone cannot distinguish an empty discovery.
const report = JSON.parse(evaluate(stage2, [
  'test', '--jobs=1', '--report=json', 'lib', 'examples', 'packages',
]));
assert.equal(report.total, expected.length);
assert.equal(report.passed, expected.length);
assert.equal(report.failed, 0);
assert.deepEqual(report.files.map(f => f.filename).sort(), [...modules].sort());
const found = report.results.map(r => {
  assert.equal(r.passed, true);
  assert.equal(r.exit_code, 0);
  return [r.filename, r.name];
});
assert.deepEqual(found.sort(), expected.sort());
console.log(`Tetra modules: ${modules.length} modules, ${expected.length} tests passed.`);
