// Check both native formats independently of the bootstrap writer.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";

const [windows, intel, arm] = process.argv.slice(2);
const inspect = (tool, ...args) => execFileSync(tool, args, { encoding: "utf8" });
const pe = inspect("llvm-readobj", "--coff-imports", "--file-headers", "--sections", windows);
for (const marker of ["COFF-x86-64", "DYNAMIC_BASE", "NX_COMPAT", "GetStdHandle",
                      "ExitProcess", "WriteFile", ".bss", ".text"]) {
  assert.ok(pe.includes(marker), marker);
}
for (const section of pe.split("Section {").slice(1)) {
  assert.ok(!section.includes("MEM_WRITE") || !section.includes("MEM_EXECUTE"));
}
function checkMach(mac, cpu, alignment) {
  const info = inspect("llvm-objdump", "--macho", "--dyld-info", mac);
  for (const name of ["_write", "_exit"]) assert.ok(info.includes("libSystem " + name));

  const raw = readFileSync(mac);
  const le = (at) => raw.readUInt32LE(at);
  const be = (at) => raw.readUInt32BE(at);
  assert.equal(le(0), 0xfeedfacf);
  assert.equal(le(4), cpu);
  assert.ok(le(24) & 0x200000);
  let signature;
  let entry;
  let code;
  let at = 32;
  for (let i = 0; i < le(16); i++) {
    if (le(at) === 0x19) {
      for (const field of [24, 32, 40]) assert.equal(le(at + field) % alignment, 0);
      const prot = le(at + 60);
      assert.notEqual(prot & 6, 6);
      if (prot === 5) code = le(at + 48);
    }
    if (le(at) === 0x80000028) entry = le(at + 8);
    if (le(at) === 0x1d) {
      signature = le(at + 8);
      assert.equal(signature + le(at + 12), raw.length);
    }
    at += le(at + 4);
  }
  assert.equal(at, 32 + le(20));
  assert.equal(entry, alignment);
  assert.ok(entry >= at && entry < code && code <= signature);
  assert.equal(be(signature), 0xfade0cc0);
  const dir = signature + be(signature + 16);
  assert.equal(be(dir), 0xfade0c02);
  assert.equal(be(dir + 32), signature);
  assert.equal(be(dir + 76), code);
  const pages = Math.ceil(signature / 4096);
  assert.equal(be(dir + 28), pages);
  const hashes = dir + be(dir + 16);
  for (let i = 0; i < pages; i++) {
    const chunk = raw.subarray(4096 * i, Math.min(4096 * (i + 1), signature));
    const digest = createHash("sha256").update(chunk).digest();
    assert.deepEqual(raw.subarray(hashes + i * 32, hashes + i * 32 + 32), digest);
  }
}
checkMach(intel, 0x1000007, 4096);
checkMach(arm, 0x100000c, 16384);
