import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";

const [, , modulePath, expected = "", shader] = process.argv;
const module = new WebAssembly.Module(readFileSync(modulePath));
let text = "";
const decoder = new TextDecoder("utf-8", { fatal: true });
assert(!WebAssembly.Module.imports(module).some(i => i.module.startsWith("wasi")));
const { exports: app } = new WebAssembly.Instance(module, {
  "tetra_web_v0.4.0": {
    console_log(ptr, length) {
      const memory = app.memory.buffer;
      assert(ptr >= 0 && length >= 0 && ptr + length <= memory.byteLength);
      text += decoder.decode(new Uint8Array(memory, ptr, length), { stream: true });
    },
    panic(code) { assert.fail("unexpected browser panic: " + code); },
  },
  "tetra.runtime": {
    scalar_trap_v1(code) { assert.fail("unexpected scalar trap: " + code); },
  },
});
const initial = app.__tetra_heap_cursor.value;
assert.equal(app.tetra_main(), 0);
text += decoder.decode();
assert.equal(app.__tetra_heap_cursor.value, initial);
assert.equal(text.trimEnd(), expected);
if (shader === "green") {
  assert.deepEqual(app.green(), [0, 1, 0, 1]);
} else if (shader === "tint") {
  assert.deepEqual(app.tint(0.5, 0.25), [0.5, 0.25, 0.125, 1]);
  assert.deepEqual(app.tint(1, 0), [1, 0, 0, 1]);
}
