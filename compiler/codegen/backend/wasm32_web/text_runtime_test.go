package wasm32_web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextRuntimeModuleHasPinnedProvenance(t *testing.T) {
	first := TextRuntimeModule()
	second := TextRuntimeModule()
	if len(first) == 0 || !bytes.Equal(first, second) {
		t.Fatalf("Surface v2 Web text runtime must be non-empty and deterministic")
	}
	if len(first) < 8 || !bytes.Equal(first[:4], []byte{'\x00', 'a', 's', 'm'}) {
		t.Fatalf("Surface v2 Web text runtime is not a WebAssembly module")
	}
	digest := sha256.Sum256(first)
	if got := hex.EncodeToString(digest[:]); got != TextRuntimeWASMSHA256() {
		t.Fatalf("Surface v2 Web text runtime SHA-256 = %s, want %s", got, TextRuntimeWASMSHA256())
	}
	if len(TextRuntimeSourceSHA256()) != 64 {
		t.Fatalf("Surface v2 Web text source SHA-256 = %q", TextRuntimeSourceSHA256())
	}
}

func TestTextRuntimeModulePins64MiBMaximumMemory(t *testing.T) {
	payload := wasmSection(t, TextRuntimeModule(), 5)
	if payload == nil {
		t.Fatal("Surface v2 Web text runtime is missing its memory section")
	}
	pos := 0
	if count := readULEBForTest(t, payload, &pos); count != 1 {
		t.Fatalf("Surface v2 Web text runtime memory count = %d, want 1", count)
	}
	if pos >= len(payload) {
		t.Fatal("Surface v2 Web text runtime has truncated memory limits")
	}
	flags := payload[pos]
	pos++
	if flags != 0x01 {
		t.Fatalf("Surface v2 Web text runtime memory flags = 0x%x, want min+max", flags)
	}
	minimum := readULEBForTest(t, payload, &pos)
	maximum := readULEBForTest(t, payload, &pos)
	if minimum > maximum {
		t.Fatalf("Surface v2 Web text runtime memory minimum %d exceeds maximum %d pages", minimum, maximum)
	}
	if maximum != 64*1024*1024/wasmPageSize {
		t.Fatalf("Surface v2 Web support runtime memory maximum = %d pages, want 64 MiB", maximum)
	}
}

func TestTextRuntimeModuleShapesAndRastersPinnedFontInRealWASM(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping real Surface v2 Web text runtime execution")
	}
	fontPath := filepath.Join("..", "..", "..", "testdata", "surface2", "fonts", "NotoSansTest-Regular.ttf")
	font, err := os.ReadFile(fontPath)
	if err != nil {
		t.Fatalf("read pinned Surface v2 test font: %v", err)
	}
	arabicFontPath := filepath.Join("..", "..", "..", "..", "assets", "surface", "fonts", "packs", "NotoSansArabic-UI.ttf")
	arabicFont, err := os.ReadFile(arabicFontPath)
	if err != nil {
		t.Fatalf("read pinned Surface v2 Arabic font pack: %v", err)
	}

	tmp := t.TempDir()
	wasmPath := filepath.Join(tmp, "surface-v2-text.wasm")
	if err := os.WriteFile(wasmPath, TextRuntimeModule(), 0o600); err != nil {
		t.Fatalf("write Surface v2 Web text runtime: %v", err)
	}
	fontCopy := filepath.Join(tmp, "font.ttf")
	if err := os.WriteFile(fontCopy, font, 0o600); err != nil {
		t.Fatalf("write pinned Surface v2 test font: %v", err)
	}
	arabicFontCopy := filepath.Join(tmp, "arabic-font.ttf")
	if err := os.WriteFile(arabicFontCopy, arabicFont, 0o600); err != nil {
		t.Fatalf("write pinned Surface v2 Arabic font pack: %v", err)
	}
	scriptPath := filepath.Join(tmp, "run.mjs")
	script := `
import fs from "node:fs";
const wasm = fs.readFileSync(process.argv[2]);
const font = fs.readFileSync(process.argv[3]);
const arabicFont = fs.readFileSync(process.argv[4]);
const runtimeRef = { instance: null };
const wasi = {
  environ_sizes_get(countPtr, sizePtr) {
    const view = new DataView(runtimeRef.instance.exports.memory.buffer);
    view.setUint32(countPtr >>> 0, 0, true);
    view.setUint32(sizePtr >>> 0, 0, true);
    return 0;
  },
  environ_get() { return 0; },
  fd_close() { return 8; },
  fd_fdstat_get() { return 8; },
  fd_fdstat_set_flags() { return 8; },
  fd_prestat_get() { return 8; },
  fd_prestat_dir_name() { return 8; },
  fd_read() { return 8; },
  fd_seek() { return 8; },
  fd_write() { return 8; },
  path_open() { return 8; },
  proc_exit(code) { throw new Error("unexpected WASI proc_exit " + code); },
};
const result = await WebAssembly.instantiate(wasm, { wasi_snapshot_preview1: wasi });
runtimeRef.instance = result.instance;
const { instance } = result;
const e = instance.exports;
if (!(e.memory instanceof WebAssembly.Memory)) throw new Error("missing memory");
if ((e.__tetra_surface_v2_text_capabilities() | 0) !== 7) throw new Error("capabilities");
if (typeof e.__tetra_surface_v2_allocation_snapshot !== "function") throw new Error("allocation snapshot export");
if ((e.__tetra_surface_v2_asset_capabilities() | 0) !== 15) throw new Error("asset capabilities");
const alloc = (n) => e.__tetra_surface_v2_text_alloc(n) >>> 0;
const snapshotPtr = alloc(4 * 4);
new DataView(e.memory.buffer).setInt32(snapshotPtr, 77, true);
if ((e.__tetra_surface_v2_allocation_snapshot(snapshotPtr, 3) | 0) !== 4 ||
    new DataView(e.memory.buffer).getInt32(snapshotPtr, true) !== 77) {
  throw new Error("short allocation snapshot mutated output");
}
const hostileFirst = alloc(24 * 1024 * 1024);
if (hostileFirst === 0) throw new Error("first bounded bridge allocation failed");
const hostileAggregate = alloc(17 * 1024 * 1024);
if (hostileAggregate !== 0) throw new Error("aggregate bridge budget was not enforced");
const hostileSingle = alloc(40 * 1024 * 1024 + 1);
if (hostileSingle !== 0) throw new Error("single bridge budget was not enforced");
e.__tetra_surface_v2_text_free(hostileFirst);
const afterFree = alloc(32 * 1024 * 1024);
if (afterFree === 0) throw new Error("bridge budget was not released deterministically");
e.__tetra_surface_v2_text_free(afterFree);
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAF0lEQVQI1wXBAQEAAACCIKb33EAkQ8EBOtwFfL5ifzgAAAAASUVORK5CYII=", "base64");
const pngPtr = alloc(png.length);
const assetPixelsPtr = alloc(16);
const assetInfoPtr = alloc(6 * 4);
const assetRequiredPtr = alloc(4);
const assetHashPtr = alloc(8 * 4);
new Uint8Array(e.memory.buffer, pngPtr, png.length).set(png);
if ((e.__tetra_surface_v2_asset_sha256(pngPtr, png.length, assetHashPtr, 8) | 0) !== 0) throw new Error("asset SHA-256 failed");
const assetStatus = e.__tetra_surface_v2_asset_decode(pngPtr, png.length, 1, 4096, 64, 64, 4096, 25, assetPixelsPtr, 16, assetInfoPtr, 6, assetRequiredPtr, 1) | 0;
const assetInfo = new Int32Array(e.memory.buffer, assetInfoPtr, 6);
const assetPixels = new Uint8Array(e.memory.buffer, assetPixelsPtr, 16);
if (assetStatus !== 0 || assetInfo[0] !== 2 || assetInfo[1] !== 2 || assetInfo[2] !== 16 || assetPixels[0] !== 0 || assetPixels[2] !== 255 || assetPixels[3] !== 255) {
  throw new Error("asset PNG decode=" + assetStatus + "/" + Array.from(assetInfo) + "/" + Array.from(assetPixels));
}
e.__tetra_surface_v2_text_free(assetHashPtr);
e.__tetra_surface_v2_text_free(assetRequiredPtr);
e.__tetra_surface_v2_text_free(assetInfoPtr);
e.__tetra_surface_v2_text_free(assetPixelsPtr);
e.__tetra_surface_v2_text_free(pngPtr);
const decodePinnedAsset = (encoded, format, name) => {
  const encodedPtr = alloc(encoded.length);
  const pixelsPtr = alloc(16);
  const infoPtr = alloc(6 * 4);
  const requiredPtr = alloc(4);
  new Uint8Array(e.memory.buffer, encodedPtr, encoded.length).set(encoded);
  const status = e.__tetra_surface_v2_asset_decode(encodedPtr, encoded.length, format, 4096, 64, 64, 4096, 25, pixelsPtr, 16, infoPtr, 6, requiredPtr, 1) | 0;
  const info = Array.from(new Int32Array(e.memory.buffer, infoPtr, 6));
  e.__tetra_surface_v2_text_free(requiredPtr);
  e.__tetra_surface_v2_text_free(infoPtr);
  e.__tetra_surface_v2_text_free(pixelsPtr);
  e.__tetra_surface_v2_text_free(encodedPtr);
  if (status !== 0 || info[0] !== 2 || info[1] !== 2 || info[2] !== 16) {
    throw new Error(name + " decode=" + status + "/" + info);
  }
};
decodePinnedAsset(Buffer.from("/9j/2wCEAAMCAgMCAgMDAwMEAwMEBQgFBQQEBQoHBwYIDAoMDAsKCwsNDhIQDQ4RDgsLEBYQERMUFRUVDA8XGBYUGBIUFRQBAwQEBQQFCQUFCRQNCw0UFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFP/AABEIAAIAAgMBIgACEQEDEQH/xAGiAAABBQEBAQEBAQAAAAAAAAAAAQIDBAUGBwgJCgsQAAIBAwMCBAMFBQQEAAABfQECAwAEEQUSITFBBhNRYQcicRQygZGhCCNCscEVUtHwJDNicoIJChYXGBkaJSYnKCkqNDU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6g4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2drh4uPk5ebn6Onq8fLz9PX29/j5+gEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcICQoLEQACAQIEBAMEBwUEBAABAncAAQIDEQQFITEGEkFRB2FxEyIygQgUQpGhscEJIzNS8BVictEKFiQ04SXxFxgZGiYnKCkqNTY3ODk6Q0RFRkdISUpTVFVWV1hZWmNkZWZnaGlqc3R1dnd4eXqCg4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2dri4+Tl5ufo6ery8/T19vf4+fr/2gAMAwEAAhEDEQA/APzhu/i/48s7ua3t/G3iKCCJ2jjij1adVRQcBQA+AAOMVF/wuj4g/wDQ9+Jv/Bxcf/F1y2qf8hO7/wCuz/8AoRqtW2a5fg1mGISox+OX2V/M/I81Zfg6i550YtvVtxV2/uP/2Q==", "base64"), 2, "JPEG");
decodePinnedAsset(Buffer.from("UklGRi4AAABXRUJQVlA4TCEAAAAvAUAAEB8w/wKCIv9HExAU+T+agKDouuUCeGfCOkT0PwIA", "base64"), 3, "WebP");
const fontPtr = alloc(font.length);
const text = new Uint8Array([0xe0, 0xb9, 0xb0]);
const textPtr = alloc(text.length);
const shapePtr = alloc(6 * 4 * 8);
const requiredPtr = alloc(4);
const handlePtr = alloc(4);
const builtinHandlePtr = alloc(4);
const builtinSecondPtr = alloc(4);
const invalidPackPtr = alloc(4);
new DataView(e.memory.buffer).setInt32(invalidPackPtr, 777, true);
if ((e.__tetra_surface_v2_register_font_pack(99, invalidPackPtr) | 0) !== 1 ||
    new DataView(e.memory.buffer).getInt32(invalidPackPtr, true) !== 777) {
  throw new Error("invalid builtin pack mutated output");
}
if ((e.__tetra_surface_v2_register_font_pack(1, builtinHandlePtr) | 0) !== 0 ||
    (e.__tetra_surface_v2_register_font_pack(1, builtinSecondPtr) | 0) !== 0) {
  throw new Error("builtin base pack registration failed");
}
const builtinHandle = new DataView(e.memory.buffer).getInt32(builtinHandlePtr, true);
const builtinSecond = new DataView(e.memory.buffer).getInt32(builtinSecondPtr, true);
if (builtinHandle <= 0 || builtinSecond !== builtinHandle) throw new Error("builtin pack refcount handle mismatch");
const ukrainian = new TextEncoder().encode("Привіт");
const ukrainianPtr = alloc(ukrainian.length);
new Uint8Array(e.memory.buffer, ukrainianPtr, ukrainian.length).set(ukrainian);
const builtinStyle = (1 << 20) | (18 * 64);
const builtinShape = e.__tetra_surface_v2_shape_utf8(builtinHandle, ukrainianPtr, ukrainian.length, builtinStyle, shapePtr, 6 * 8, requiredPtr, 0) | 0;
const builtinRequired = new DataView(e.memory.buffer).getInt32(requiredPtr, true);
if (builtinShape !== 0 || builtinRequired <= 0 || builtinRequired % 6 !== 0) throw new Error("builtin Ukrainian shape failed");
const builtinGlyphs = new Int32Array(e.memory.buffer, shapePtr, builtinRequired);
for (let offset = 0; offset < builtinRequired; offset += 6) {
  if (builtinGlyphs[offset] === 0) throw new Error("builtin Ukrainian missing glyph");
}
if ((e.__tetra_surface_v2_release_font(builtinHandle) | 0) !== 0 ||
    (e.__tetra_surface_v2_shape_utf8(builtinSecond, ukrainianPtr, ukrainian.length, builtinStyle, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 0 ||
    (e.__tetra_surface_v2_release_font(builtinSecond) | 0) !== 0 ||
    (e.__tetra_surface_v2_shape_utf8(builtinSecond, ukrainianPtr, ukrainian.length, builtinStyle, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 5) {
  throw new Error("builtin pack refcount/stale lifecycle failed");
}
new Uint8Array(e.memory.buffer, fontPtr, font.length).set(font);
new Uint8Array(e.memory.buffer, textPtr, text.length).set(text);
const registered = e.__tetra_surface_v2_register_font(fontPtr, font.length, 0, 0, handlePtr) | 0;
if (registered !== 0) throw new Error("register status=" + registered);
const handle = new DataView(e.memory.buffer).getInt32(handlePtr, true);
if (handle <= 0) throw new Error("invalid font handle=" + handle);
e.__tetra_surface_v2_text_free(fontPtr);

const style = (1 << 20) | (16 * 64);
const shapeStatus = e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, style, shapePtr, 6 * 8, requiredPtr, 0) | 0;
if (shapeStatus !== 0) throw new Error("HarfBuzz status=" + shapeStatus);
const requiredWords = new DataView(e.memory.buffer).getInt32(requiredPtr, true);
if (requiredWords !== 6) throw new Error("HarfBuzz required words=" + requiredWords);
const shaped = new Int32Array(e.memory.buffer, shapePtr, requiredWords);
if (shaped[0] === 0 || shaped[1] !== 0 || shaped[2] <= 0) {
  throw new Error("HarfBuzz output=" + Array.from(shaped));
}
new DataView(e.memory.buffer).setInt32(requiredPtr, -1, true);
const capacityStatus = e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, style, 0, 0, requiredPtr, 0) | 0;
if (capacityStatus !== 4 || new DataView(e.memory.buffer).getInt32(requiredPtr, true) !== 6) {
  throw new Error("shape capacity status/required=" + capacityStatus + "/" + new DataView(e.memory.buffer).getInt32(requiredPtr, true));
}
const invalidTextPtr = alloc(2);
new Uint8Array(e.memory.buffer, invalidTextPtr, 2).set([0xc0, 0x80]);
if ((e.__tetra_surface_v2_shape_utf8(handle, invalidTextPtr, 2, style, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 2) {
  throw new Error("invalid UTF-8 was accepted");
}
if ((e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, (3 << 20) | (16 * 64), shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 3) {
  throw new Error("invalid direction was accepted");
}
if ((e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, 1 << 22, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 1) {
  throw new Error("unknown style bits were accepted");
}
new DataView(e.memory.buffer).setInt32(requiredPtr, -1, true);
if ((e.__tetra_surface_v2_shape_utf8(handle, textPtr, 0, style, 0, 0, requiredPtr, 0) | 0) !== 0 ||
    new DataView(e.memory.buffer).getInt32(requiredPtr, true) !== 0) {
  throw new Error("empty UTF-8 did not produce OK/required=0");
}
const metricsPtr = alloc(8 * 4);
const pixelsPtr = alloc(4096);
const rasterStatus = e.__tetra_surface_v2_raster_glyph(handle, shaped[0], 16 * 64, pixelsPtr, 4096, metricsPtr, 8, requiredPtr) | 0;
if (rasterStatus !== 0) throw new Error("FreeType status=" + rasterStatus);
const raster = new DataView(e.memory.buffer).getInt32(requiredPtr, true);
if (raster <= 0) throw new Error("FreeType required=" + raster);
const metrics = new Int32Array(e.memory.buffer, metricsPtr, 8);
if (metrics[0] <= 0 || metrics[1] <= 0 || metrics[7] !== raster) throw new Error("FreeType metrics=" + Array.from(metrics));
new DataView(e.memory.buffer).setInt32(requiredPtr, -1, true);
const rasterCapacity = e.__tetra_surface_v2_raster_glyph(handle, shaped[0], 16 * 64, 0, 0, metricsPtr, 8, requiredPtr) | 0;
if (rasterCapacity !== 4 || new DataView(e.memory.buffer).getInt32(requiredPtr, true) !== raster) {
  throw new Error("raster capacity status/required=" + rasterCapacity + "/" + new DataView(e.memory.buffer).getInt32(requiredPtr, true));
}
for (let warm = 0; warm < 8; warm++) {
  if ((e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, style, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 0 ||
      (e.__tetra_surface_v2_raster_glyph(handle, shaped[0], 16 * 64, pixelsPtr, 4096, metricsPtr, 8, requiredPtr) | 0) !== 0) {
    throw new Error("allocation warm-up failed");
  }
}
if ((e.__tetra_surface_v2_allocation_snapshot(snapshotPtr, 4) | 0) !== 0) throw new Error("allocation snapshot before");
const allocationBefore = Array.from(new Int32Array(e.memory.buffer, snapshotPtr, 4));
if ((e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, style, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 0) throw new Error("measured shape failed");
if ((e.__tetra_surface_v2_allocation_snapshot(snapshotPtr, 4) | 0) !== 0) throw new Error("allocation snapshot after shape");
const allocationAfterShape = Array.from(new Int32Array(e.memory.buffer, snapshotPtr, 4));
if ((e.__tetra_surface_v2_raster_glyph(handle, shaped[0], 16 * 64, pixelsPtr, 4096, metricsPtr, 8, requiredPtr) | 0) !== 0) throw new Error("measured raster failed");
if ((e.__tetra_surface_v2_allocation_snapshot(snapshotPtr, 4) | 0) !== 0) throw new Error("allocation snapshot after");
const allocationAfter = Array.from(new Int32Array(e.memory.buffer, snapshotPtr, 4));
const allocationCountDelta = allocationAfter[0] - allocationBefore[0];
const allocationByteDelta = allocationAfter[1] - allocationBefore[1];
if (allocationCountDelta > 4 || allocationByteDelta > 16384) {
  throw new Error("post-warm allocation delta=" + allocationCountDelta + "/" + allocationByteDelta + " before=" + allocationBefore + " shape=" + allocationAfterShape + " after=" + allocationAfter);
}
if ((e.__tetra_surface_v2_release_font(handle) | 0) !== 0) throw new Error("release failed");
if ((e.__tetra_surface_v2_shape_utf8(handle, textPtr, text.length, style, shapePtr, 6 * 8, requiredPtr, 0) | 0) !== 5) {
  throw new Error("stale font handle was accepted");
}
if ((e.__tetra_surface_v2_release_font(handle) | 0) !== 5) throw new Error("stale release was accepted");
const arabicFontPtr = alloc(arabicFont.length);
const arabicHandlePtr = alloc(4);
new Uint8Array(e.memory.buffer, arabicFontPtr, arabicFont.length).set(arabicFont);
if ((e.__tetra_surface_v2_register_font(arabicFontPtr, arabicFont.length, 0, 0, arabicHandlePtr) | 0) !== 0) {
  throw new Error("Arabic pack registration failed");
}
const arabicHandle = new DataView(e.memory.buffer).getInt32(arabicHandlePtr, true);
const arabic = new Uint8Array([0xd8, 0xb3, 0xd9, 0x84, 0xd8, 0xa7, 0xd9, 0x85]);
const arabicPtr = alloc(arabic.length);
new Uint8Array(e.memory.buffer, arabicPtr, arabic.length).set(arabic);
const arabicShapeStatus = e.__tetra_surface_v2_shape_utf8(arabicHandle, arabicPtr, arabic.length, (2 << 20) | (16 * 64), shapePtr, 6 * 8, requiredPtr, 0) | 0;
const arabicRequired = new DataView(e.memory.buffer).getInt32(requiredPtr, true);
if (arabicShapeStatus !== 0 || arabicRequired <= 0 || arabicRequired > 6 * 8 || arabicRequired % 6 !== 0) {
  throw new Error("Arabic pack shape status/required=" + arabicShapeStatus + "/" + arabicRequired);
}
const arabicGlyphs = new Int32Array(e.memory.buffer, shapePtr, arabicRequired);
for (let offset = 0; offset < arabicRequired; offset += 6) {
  if (arabicGlyphs[offset] === 0) throw new Error("Arabic pack produced missing glyph=" + Array.from(arabicGlyphs));
}
if ((e.__tetra_surface_v2_release_font(arabicHandle) | 0) !== 0) throw new Error("Arabic pack release failed");
e.__tetra_surface_v2_text_free(arabicPtr);
e.__tetra_surface_v2_text_free(arabicHandlePtr);
e.__tetra_surface_v2_text_free(arabicFontPtr);
e.__tetra_surface_v2_text_free(pixelsPtr);
e.__tetra_surface_v2_text_free(metricsPtr);
e.__tetra_surface_v2_text_free(invalidTextPtr);
e.__tetra_surface_v2_text_free(handlePtr);
e.__tetra_surface_v2_text_free(invalidPackPtr);
e.__tetra_surface_v2_text_free(builtinSecondPtr);
e.__tetra_surface_v2_text_free(builtinHandlePtr);
e.__tetra_surface_v2_text_free(ukrainianPtr);
e.__tetra_surface_v2_text_free(requiredPtr);
e.__tetra_surface_v2_text_free(shapePtr);
e.__tetra_surface_v2_text_free(textPtr);
e.__tetra_surface_v2_text_free(snapshotPtr);
if (e.memory.buffer.byteLength > 64 * 1024 * 1024) throw new Error("support runtime exceeded 64 MiB");
console.log("surface-v2-web-text-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write Surface v2 Web text runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath, wasmPath, fontCopy, arabicFontCopy).CombinedOutput()
	if err != nil {
		t.Fatalf("execute Surface v2 Web text runtime: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-v2-web-text-ok") {
		t.Fatalf("Surface v2 Web text runtime output = %q", out)
	}
}
