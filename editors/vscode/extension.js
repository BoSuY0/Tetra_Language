const { execFile } = require('node:child_process');
const fs = require('node:fs');
const { promisify } = require('node:util');
const path = require('node:path');

const exec = promisify(execFile);
let client;

async function activate(context) {
  const vscode = require('vscode');
  const { LanguageClient } = require('vscode-languageclient/node');
  return activateWith(context, vscode, LanguageClient, exec);
}

async function activateWith(context, vscode, LanguageClient, runFile) {
  const executable = () => vscode.workspace.getConfiguration('tetra').get('executable', 'tetra');
  const selector = [{ scheme: 'file', language: 'tetra' }];
  const command = { command: executable(), args: ['lsp', '--stdio'] };
  const watcher = vscode.workspace.createFileSystemWatcher('**/{*.t4,*.tetra,Tetra.workspace}');
  context.subscriptions.push(watcher);
  client = new LanguageClient('tetra', 'Tetra Language Server', command, {
    documentSelector: selector,
    synchronize: { fileEvents: watcher },
    middleware: {
      async provideDocumentFormattingEdits(document, options, token, next) {
        if (/^(Capsule\.t4|Tetra\.(workspace|capsule))$/.test(path.basename(document.fileName)) ||
            document.fileName.endsWith('.t4i')) {
          return [];
        }
        // The CLI reads a path. The server formats the current unsaved buffer.
        if (document.isDirty) return next(document, options, token);
        const { stdout } = await runFile(executable(), ['fmt', document.fileName], {
          maxBuffer: 16 * 1024 * 1024,
        });
        if (token.isCancellationRequested || stdout === document.getText()) return [];
        const range = new vscode.Range(document.positionAt(0),
          document.positionAt(document.getText().length));
        return [vscode.TextEdit.replace(range, stdout)];
      },
    },
  });
  for (const [id, adapter] of [['tetra.debugLLDB', 'lldb'], ['tetra.debugCpp', 'cppdbg']]) {
    context.subscriptions.push(vscode.commands.registerCommand(id, async () => {
      const editor = vscode.window.activeTextEditor;
      const folder = editor && vscode.workspace.getWorkspaceFolder(editor.document.uri);
      if (!folder) {
        vscode.window.showErrorMessage('Open a Tetra project folder to debug it.');
        return;
      }
      try {
        if (!await vscode.workspace.saveAll(false)) return;
        const { base, input } = buildLocation(editor.document.fileName, folder.uri.fsPath);
        const program = path.join(base, '.tetra_cache', 'vscode', 'debug');
        await runFile(executable(), ['build', '--target', 'linux-x64', '-g', '-o', program, input], {
          cwd: base,
        });
        const config = { type: adapter, request: 'launch', name: 'Debug Tetra', program, cwd: base };
        if (adapter === 'cppdbg') config.MIMode = 'gdb';
        await vscode.debug.startDebugging(folder, config);
      } catch (error) {
        vscode.window.showErrorMessage(`Tetra debug build failed: ${error.stderr || error.message}`);
      }
    }));
  }
  await client.start();
}

function buildLocation(source, workspace) {
  for (let dir = path.dirname(source);; dir = path.dirname(dir)) {
    const rel = path.relative(workspace, dir);
    if (path.isAbsolute(rel) || rel === '..' || rel.startsWith('..' + path.sep)) break;
    if (['Capsule.t4', 'Tetra.capsule'].some(name => fs.existsSync(path.join(dir, name)))) {
      return { base: dir, input: dir };
    }
    if (dir === workspace || dir === path.dirname(dir)) break;
  }
  return { base: workspace, input: source };
}

async function deactivate() {
  if (client) await client.stop();
}

module.exports = { activate, deactivate, activateWith };
