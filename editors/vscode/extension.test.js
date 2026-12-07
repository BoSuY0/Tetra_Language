const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const extension = require('./extension');

test('starts the server, formats buffers, and builds the nearest capsule for debugging', async t => {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'tetra-editor-'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  const base = path.join(root, 'member');
  await fs.mkdir(base);
  await fs.writeFile(path.join(base, 'Capsule.t4'), '');
  const source = path.join(base, 'main.t4');
  const doc = { fileName: source, isDirty: false, positionAt: offset => offset,
    getText: () => 'unformatted' };
  const calls = [];
  const commands = {};
  let clientOptions;
  const settings = {
    workspace: {
      getConfiguration: () => ({ get: () => '/custom/tetra' }),
      createFileSystemWatcher: () => ({ dispose() {} }),
      getWorkspaceFolder: () => ({ uri: { fsPath: root } }),
      saveAll: async () => true,
    },
    window: { activeTextEditor: { document: doc }, showErrorMessage: assert.fail },
    debug: { startDebugging: async (_, config) => calls.push(config) },
    commands: { registerCommand: (name, fn) => { commands[name] = fn; } },
    Range: class Range { constructor(start, end) { this.start = start; this.end = end; } },
    TextEdit: { replace: (range, text) => ({ range, text }) },
  };
  class Client {
    constructor(id, name, command, options) {
      calls.push(command);
      clientOptions = options;
    }
    async start() { calls.push('start'); }
    async stop() { calls.push('stop'); }
  }
  const run = async (program, args, options) => {
    calls.push({ program, args, options });
    return { stdout: 'formatted' };
  };
  await extension.activateWith({ subscriptions: [] }, settings, Client, run);
  assert.deepEqual(calls[0], { command: '/custom/tetra', args: ['lsp', '--stdio'] });
  assert.equal(calls[1], 'start');
  const format = clientOptions.middleware.provideDocumentFormattingEdits;
  const edits = await format(doc, {}, {}, assert.fail);
  assert.equal(edits[0].text, 'formatted');
  assert.deepEqual(calls[2].args, ['fmt', source]);
  assert.equal(await format({ ...doc, isDirty: true }, {}, {}, () => 'from LSP'), 'from LSP');
  await commands['tetra.debugLLDB']();
  assert.equal(calls[3].options.cwd, base);
  assert.equal(calls[3].args.at(-1), base);
  assert.ok(calls[3].args.includes('-g'));
  assert.equal(calls[4].type, 'lldb');
  await commands['tetra.debugCpp']();
  assert.equal(calls[6].MIMode, 'gdb');
  await extension.deactivate();
  assert.equal(calls[7], 'stop');
});
