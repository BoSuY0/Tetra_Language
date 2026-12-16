import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const compiler = process.argv[2];
const uri = 'file:///untitled/editor.t4';
const other = 'file:///untitled/другий.t4';
const bad = readFileSync('testdata/selfhost/invalid_bound.t4', 'utf8');
const good = bad.replace('positive(0)', 'positive(1)');
const pos = (line, character) => ({ line, character });
const range = { start: pos(6, 20), end: pos(6, 21) };
const textDocument = { uri };
const input = [];
function frame(body) {
  input.push('Content-Length: ' + Buffer.byteLength(body) + '\r\n\r\n', body);
}
function send(method, params, id) {
  frame(JSON.stringify({ jsonrpc: '2.0', method, params, id }));
}
function open(uri, text) {
  send('textDocument/didOpen', {
    textDocument: { uri, version: 1, languageId: 'tetra', text }
  });
}
function change(version, text) {
  send('textDocument/didChange', {
    textDocument: { uri, version }, contentChanges: [{ text }]
  });
}
function actions(id, diagnostics) {
  send('textDocument/codeAction', { textDocument, range, context: { diagnostics } }, id);
}
send('initialize', {}, 0);
send('initialized', {});
frame('{"bad"');
open(uri, bad);
actions('fix', []);
actions('stale', [{ range, message: 'not from the compiler' }]);
const line = '    print("🌎" + missing)';
open(other, 'module second\nfunc main() -> Int\nuses io:\n' + line + '\n');
change(2, good);
change(1, bad);
const target = { textDocument, position: pos(6, 15) };
send('textDocument/definition', target, 3);
send('textDocument/hover', target, 4);
actions('clean', []);
send('textDocument/didClose', { textDocument: { uri: other } });
change(3, bad.replace('positive(0)', 'positive(-2)'));
actions('negative', []);
send('textDocument/didClose', { textDocument });
send('textDocument/definition', target, 5);
const fixture = 'testdata/selfhost/buffer.t4';
open(pathToFileURL(fixture).href, readFileSync(fixture, 'utf8'));
send('shutdown', null, 6);
send('exit');

function exchange() {
  const run = spawnSync(compiler, ['lsp', '--stdio'], {
    input: input.join(''), env: { PATH: process.argv[3] }, timeout: 12000
  });
  assert.ifError(run.error);
  assert.equal(run.status, 0, run.stderr.toString() + run.stdout.toString());
  const responses = [];
  let bytes = run.stdout;
  while (bytes.length) {
    const end = bytes.indexOf('\r\n\r\n');
    assert.ok(end > 0);
    const header = bytes.subarray(0, end).toString();
    const n = Number(/^Content-Length: (\d+)$/.exec(header)[1]);
    const body = bytes.subarray(end + 4, end + 4 + n);
    assert.equal(body.length, n);
    const reply = JSON.parse(body);
    assert.equal(reply.jsonrpc, '2.0');
    responses.push(reply);
    bytes = bytes.subarray(end + 4 + n);
  }
  input.length = 0;
  return responses;
}
let responses = exchange();
const result = id => responses.find(x => x.id === id).result;
const error = id => responses.find(x => x.id === id).error.code;
const reports = responses.filter(x => x.method === 'textDocument/publishDiagnostics');
assert.equal(result(0).capabilities.positionEncoding, 'utf-16');
assert.equal(error(null), -32700);
assert.equal(reports.length, 7, JSON.stringify(reports));
const diagnostic = reports[0].params.diagnostics[0];
assert.deepEqual(diagnostic.range, range);
assert.match(diagnostic.message, /where contract/);
assert.deepEqual(result('fix')[0].edit.changes[uri], [{ range, newText: '1' }]);
assert.deepEqual(result('stale'), []);
assert.equal(reports[1].params.uri, other);
assert.equal(reports[1].params.diagnostics[0].range.start.character, line.indexOf('missing'));
assert.equal(reports[2].params.version, 2);
assert.deepEqual(reports[2].params.diagnostics, []);
assert.deepEqual(result(3), [{ uri, range: { start: pos(2, 5), end: pos(2, 13) } }]);
assert.deepEqual(result(4).contents, { kind: 'markdown', value: '    ' + good.split('\n')[2] });
assert.deepEqual(result('clean'), []);
assert.deepEqual(reports[3].params.diagnostics, []);
assert.equal(reports[4].params.version, 3);
assert.deepEqual(result('negative')[0].edit.changes[uri], [
  { range: { ...range, end: pos(6, 22) }, newText: '1' }
]);
assert.deepEqual(reports[5].params.diagnostics, []);
assert.equal(error(5), -32602);
assert.deepEqual(reports[6].params.diagnostics, []);
assert.equal(result(6), null);
assert.equal(responses.length, 17);

// Replay the same editor session used by the Go server, including unsaved edits.
const transcript = 'cli/internal/cmd/testdata/lsp/full_session.jsonl';
const messages = readFileSync(transcript, 'utf8').trim().split('\n').map(x => JSON.parse(x));
for (const msg of messages) frame(JSON.stringify(msg));
responses = exchange();
assert.equal(responses.filter(x => x.error).length, 0, JSON.stringify(responses));
const updates = responses.filter(x => x.method === 'textDocument/publishDiagnostics');
assert.equal(updates.length, 2);
assert.deepEqual(updates[0].params.diagnostics, []);
const file = messages[1].params.textDocument;
const expected = { start: pos(0, 6), end: pos(0, 12) };
const origin = { uri: file.uri, range: expected };
const occurrence = { uri: file.uri, range: { start: pos(3, 9), end: pos(3, 15) } };
assert.equal(result(2)[0].name, 'answer');
assert.deepEqual(result(2)[0].selectionRange, expected);
assert.match(result(3).contents.value, /const answer:/);
assert.ok(result(4).some(x => x.label === 'answer'));
assert.deepEqual(result(5), [origin]);
assert.deepEqual(result(6), [origin, occurrence]);
assert.deepEqual(result(7).changes[file.uri], [
  { range: expected, newText: 'value' }, { range: occurrence.range, newText: 'value' }
]);
assert.equal(result(8)[0].newText, file.text.replace('  return', '    return'));
const issue = updates[1].params.diagnostics[0];
assert.equal(issue.message, "function 'main' uses effect 'io' but does not declare it");
assert.equal(issue.code, 'TETRA2001');
const action = result(9)[0];
assert.equal(action.title, 'Add uses io to function main');
const edit = action.edit.changes[file.uri][0];
assert.deepEqual(edit.range.start, edit.range.end);
const changed = messages.find(x => x.method === 'textDocument/didChange');
const lines = changed.params.contentChanges[0].text.split('\n');
const { line: row, character: column } = edit.range.start;
const header = lines[row];
lines[row] = header.slice(0, column) + edit.newText + header.slice(column);
if (process.argv[4]) writeFileSync(process.argv[4], lines.join('\n'), { flag: 'wx' });
assert.equal(result(10), null);
console.log('Native LSP transcript, UTF-16, live edits and name resolution passed.');
