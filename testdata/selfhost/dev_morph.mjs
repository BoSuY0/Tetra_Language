// Validate report interoperability with a synthetic chain. This is not
// rendering evidence. Both compilers must also build the actual application.
import assert from 'node:assert/strict';
import {readFileSync, writeFileSync} from 'node:fs';
import {evaluate, stage0, stage2} from './cli.mjs';
import {create} from './dev_fixture.mjs';

const {entry: source, path} = create();
const hash = n => 'sha256:' + n.toString(16).padStart(64, '0');
const flags = names => Object.fromEntries(names.map(k => [k, true]));
const surface_scope = 'surface-morph-rendered-beauty-linux-web';
const core_primitives = ['Block'];
const commands = ['fill', 'gradient', 'IMAGE-FILL', 'border', 'radius clip', 'shadow',
  'overlay', 'outline', 'text', 'icon'].map((command, i) => {
  const item = {command, source, order: i + 1, source_node_id: 'node-' + i, recipe: 'panel',
    block_id: 2, layer_id: 'main', color: '#181818ff', quality: 'stable', checksum: hash(50 + i)};
  if (i >= 8) Object.assign(item, {
    raster_format: i === 8 ? 'builtin-5x7-alpha-mask-v1' : 'builtin-icon-mask-raster-v1',
    raster_hash: hash(30 + i), raster_width: 5, raster_height: 7, raster_coverage: 32,
  });
  return item;
});
const render_evidence = {
  renderer: 'software-rgba-headless', command_count: commands.length, command_stream_hash: hash(7),
};
const proof = {
  block_scene_hash: hash(5), frame_checksum: hash(60), render_command_stream_hash: hash(7),
};
const signal = {
  schema: 'tetra.surface.morph-rendered-beauty.v1', status: 'pass', target: 'headless',
  scenario_name: 'headless-morph:' + source, surface_scope, core_primitives,
  git_head: '1'.repeat(40), git_commit: '1'.repeat(40), git_dirty: true,
  product_claim: false, final_signoff: false,
  morph_evidence: {
    source, source_sha256: hash(1), capsule_hash: hash(2), token_graph_hash: hash(3),
    token_count: 6,
    token_categories: ['color', 'space', 'radius', 'typography', 'motion', 'assets'],
    recipe_count: 1, recipe_expansion_count: 2, recipe_names: ['panel'],
    resolved_morph_scene_hash: hash(4), block_scene_snapshot_hash: hash(5),
  },
  block_scene_snapshot: {
    schema: 'tetra.surface.block-scene-snapshot.v1', source, surface_scope, core_primitives,
    quality_level: 'rich-renderable-block-scene-v1', recipe_expansion_count: 2,
    compact_props_only: false, node_count: 12, rich_spec_hash: hash(6), block_scene_hash: hash(5),
    spec_coverage: flags([
      'layout', 'paint', 'text', 'image', 'input', 'event', 'state', 'motion', 'accessibility',
    ]),
  },
  render_evidence,
  renderer_stable_proof: {
    schema: 'tetra.surface.renderer-stable-proof.v1', ...proof, pixel_owner: 'surface-renderer',
    renderer_owned: true, bridge_owned_pixels: false, stable_promotion_eligible: true,
    block_first: true, derived_from_render_command_stream: true,
  },
  render_command_stream: {
    schema: 'tetra.surface.render-command-stream.v1', source, surface_scope, commands,
    producer: 'surface', quality_level: 'deterministic-render-command-stream-v1',
    derived_from_block_scene_snapshot: true, source_linked: true, handcrafted_fixture: false,
    block_scene_hash: hash(5), frame_checksum: hash(60), ...render_evidence,
  },
  pixel_evidence: {
    frame_artifact: 'app/frame', golden_artifact: 'app/golden', app_source: source,
    frame_producer: 'app', frame_artifact_sha256: hash(65), golden_artifact_sha256: hash(66),
    golden_checksum: hash(61), morph_recipe_hash: hash(8), precomputed_fixture_frame: false,
    diff_pixels: 1, diff_ratio_milli: 2, max_channel_delta: 1, ...proof,
  },
  negative_guards: flags([
    'metadata_only_rejected',
    'self_golden_rejected',
    'precomputed_frame_rejected',
    'missing_frame_artifact_rejected',
    'no_dom_ui',
    'no_css_runtime',
    'no_react_runtime',
    'no_electron_runtime',
    'no_native_widgets',
    'no_hidden_app_state',
    'non_block_output_rejected',
    'dirty_checkout_production_rejected',
    'unsupported_target_rejected',
    'renderer_owned_stable_proof_required',
  ]),
  nonclaims: [
    'no Electron runtime claim',
    'no React runtime claim',
    'no CSS runtime claim',
    'no DOM-authored UI claim',
    'no GPU renderer production claim',
    'no macOS production claim',
    'no Windows production claim',
  ],
};

const evidence = path('morph.json');
function check(cc, label, input, pass = true) {
  writeFileSync(evidence, JSON.stringify(input));
  const report = path(label + '.json');
  evaluate(cc, ['surface', 'dev', '--source', source, '--out-dir', path(label),
    '--report', report, '--morph-rendered-beauty-report', evidence], pass);
  if (pass) return JSON.parse(readFileSync(report)).morph_to_pixels;
}
const expected = check(stage0, 'control', signal);
const actual = check(stage2, 'native', signal);
assert.equal(actual.pass, true);
assert.equal(actual.render_command_count, 10);
assert.deepEqual(actual, expected);
const edits = [
  d => { d.product_claim = true; },
  d => { d.nonclaims.pop(); },
  d => { d.morph_evidence.recipe_count++; },
  d => { d.negative_guards.no_css_runtime = false; },
  d => { d.block_scene_snapshot.spec_coverage.layout = false; },
  d => { d.renderer_stable_proof.frame_checksum = hash(22); },
  d => { d.render_command_stream.commands[8].raster_coverage = 36; },
  d => { d.render_command_stream.commands[9].marker_only = true; },
  d => { d.render_command_stream.commands[3].source += '.different'; },
  d => { d.render_command_stream.commands[4].order--; },
  d => { d.render_command_stream.commands[1].command = 'fill'; },
  d => { d.render_evidence.command_count++; },
  d => { d.pixel_evidence.golden_checksum = hash(60); },
  d => { d.pixel_evidence.frame_artifact = 'Fixtures\\capture'; },
  d => { d.pixel_evidence.diff_pixels = -1; },
];
for (const [index, change] of edits.entries()) {
  const input = structuredClone(signal);
  change(input);
  check(stage2, 'invalid-' + index, input, false);
}
console.log('Validated Morph evidence chain matches Go. Broken cross-links rejected.');
