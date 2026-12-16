import {mkdirSync, mkdtempSync, writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {work} from './cli.mjs';

export function create() {
  const dir = mkdtempSync(join(work, 'dev-'));
  const path = (...parts) => join(dir, ...parts);
  for (const folder of ['app', 'design', 'lib/core']) mkdirSync(path(folder), {recursive: true});
  const entry = path('app/main.tetra');
  const token = path('design/tokens.tetra');
  const recipe = path('design/recipes.tetra');
  const accent = 'module design.tokens\nfunc accent() -> Int:\n    return 17\n';
  writeFileSync(token, accent);
  writeFileSync(recipe, 'module design.recipes\nfunc card() -> Int:\n    return 25\n');
  writeFileSync(path('lib/core/scene.t4'), [
    'module lib.core.scene',
    'struct UpdateResult:',
    '    value: Int',
    'struct WindowRuntime:',
    '    nodes: Int',
    'func update_unchanged() -> UpdateResult:',
    '    return UpdateResult(value: 0)',
    'func window_node_count(window: borrow WindowRuntime) -> Int:',
    '    return window.nodes', '',
  ].join('\n'));
  const source = [
    'module app.main',
    'import design.tokens as tokens',
    'import design.recipes as recipes',
    'import lib.core.scene as scene',
    'struct State:',
    '    revision: Int',
    'enum Action:',
    '    case reload',
    '    case increment(Int)',
    'func init() -> State:',
    '    return State(revision: 0)',
    'func update(state: inout State, action: Action) -> scene.UpdateResult:',
    '    return scene.update_unchanged()',
    'func view(state: borrow State, window: inout scene.WindowRuntime) -> Int:',
    '    let count = scene.window_node_count(window)',
    '    return tokens.accent() + recipes.card() + state.revision + count',
    'func main() -> Int:',
    '    let core = tokens.accent()',
    '    return core + recipes.card()', '',
  ].join('\n');
  writeFileSync(entry, source);
  return {entry, dir, token, recipe, path, source, accent};
}
