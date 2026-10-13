package compiler_test

import (
	"os"
	"path/filepath"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestBuildCacheReuse(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/render.tetra": "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"app/game.tetra": ("module app.game\nimport engine.render as r\nfun main(): i32 {" +
			"\n  return r.add_one(41)\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.render"},
	)
	if len(stats1.CacheHits) != 0 {
		t.Fatalf("unexpected cache hits on first build")
	}

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	if len(stats2.CompiledModules) != 0 {
		t.Fatalf("expected no compiled modules on cache hit")
	}
	testkit.AssertModules(t, stats2.CacheHits, []string{"app.game", "engine.render"})

	updated := "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 2\n}\n"
	renderPath := filepath.Join(tmp, filepath.FromSlash("engine/render.tetra"))
	if err := os.WriteFile(renderPath, []byte(updated), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}

	stats3, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build3: %v", err)
	}
	testkit.AssertModules(t, stats3.CompiledModules, []string{"engine.render"})
	testkit.AssertModules(t, stats3.CacheHits, []string{"app.game"})
}

func TestBuildCacheUnrelatedSignatureChangeDoesNotRebuild(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/render.tetra": "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"engine/audio.tetra":  "module engine.audio\nfun beep(x: i32): i32 {\n  return x\n}\n",
		"app/game.tetra": ("module app.game\nimport engine.render as r\nimport engine.audi" +
			"o as a\nfun main(): i32 {\n  return r.add_one(41)\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.audio", "engine.render"},
	)
	if len(stats1.CacheHits) != 0 {
		t.Fatalf("unexpected cache hits on first build")
	}

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	if len(stats2.CompiledModules) != 0 {
		t.Fatalf("expected no compiled modules on cache hit")
	}
	testkit.AssertModules(
		t,
		stats2.CacheHits,
		[]string{"app.game", "engine.audio", "engine.render"},
	)

	updatedAudio := "module engine.audio\nfun beep(x: i32, y: i32): i32 {\n  return x\n}\n"
	audioPath := filepath.Join(tmp, filepath.FromSlash("engine/audio.tetra"))
	if err := os.WriteFile(audioPath, []byte(updatedAudio), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}

	stats3, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build3: %v", err)
	}
	testkit.AssertModules(t, stats3.CompiledModules, []string{"engine.audio"})
	testkit.AssertModules(t, stats3.CacheHits, []string{"app.game", "engine.render"})
}

func TestBuildCacheAddingUnusedExportDoesNotRebuildConsumer(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/render.tetra": "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"app/game.tetra": ("module app.game\nimport engine.render as r\nfun main(): i32 {" +
			"\n  return r.add_one(41)\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.render"},
	)
	if len(stats1.CacheHits) != 0 {
		t.Fatalf("unexpected cache hits on first build")
	}

	updatedRender := ("module engine.render\nfun add_one(x: i32): i32 {\n  return x +" +
		" 1\n}\nfun add_two(x: i32): i32 {\n  return x + 2\n}\n")
	renderPath := filepath.Join(tmp, filepath.FromSlash("engine/render.tetra"))
	if err := os.WriteFile(renderPath, []byte(updatedRender), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	testkit.AssertModules(t, stats2.CompiledModules, []string{"engine.render"})
	testkit.AssertModules(t, stats2.CacheHits, []string{"app.game"})
}

func TestBuildCacheTransitiveDoesNotRebuildRoot(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/core.tetra": "module engine.core\nfun inc(x: i32): i32 {\n  return x + 1\n}\n",
		"engine/math.tetra": ("module engine.math\nimport engine.core as core\nfun sum2(a: i3" +
			"2, b: i32): i32 {\n  return core.inc(a) + b\n}\n"),
		"app/game.tetra": ("module app.game\nimport engine.math as m\nfun main(): i32 {\n " +
			" return m.sum2(20, 22)\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.core", "engine.math"},
	)
	if len(stats1.CacheHits) != 0 {
		t.Fatalf("unexpected cache hits on first build")
	}

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	if len(stats2.CompiledModules) != 0 {
		t.Fatalf("expected no compiled modules on cache hit")
	}
	testkit.AssertModules(
		t,
		stats2.CacheHits,
		[]string{"app.game", "engine.core", "engine.math"},
	)

	updatedCore := "module engine.core\nfun inc(x: i32, y: i32): i32 {\n  return x + y\n}\n"
	corePath := filepath.Join(tmp, filepath.FromSlash("engine/core.tetra"))
	if err := os.WriteFile(corePath, []byte(updatedCore), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}
	updatedMath := ("module engine.math\nimport engine.core as core\nfun sum2(a: i3" +
		"2, b: i32): i32 {\n  return core.inc(a, 1) + b\n}\n")
	mathPath := filepath.Join(tmp, filepath.FromSlash("engine/math.tetra"))
	if err := os.WriteFile(mathPath, []byte(updatedMath), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}

	stats3, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build3: %v", err)
	}
	testkit.AssertModules(
		t,
		stats3.CompiledModules,
		[]string{"engine.core", "engine.math"},
	)
	testkit.AssertModules(t, stats3.CacheHits, []string{"app.game"})
}

func TestBuildCacheStructDependencyChangeRebuildsConsumer(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/math.tetra": ("module engine.math\nstruct Vec2 { x: i32, y: i32 }\nfun sum(v:" +
			" Vec2): i32 {\n  return v.x + v.y\n}\n"),
		"app/game.tetra": ("module app.game\nimport engine.math as m\nfun accept(v: m.Vec2" +
			"): i32 {\n  return 1\n}\nfun main(): i32 {\n  return 0\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.math"},
	)
	if len(stats1.CacheHits) != 0 {
		t.Fatalf("unexpected cache hits on first build")
	}

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	if len(stats2.CompiledModules) != 0 {
		t.Fatalf("expected no compiled modules on cache hit")
	}
	testkit.AssertModules(t, stats2.CacheHits, []string{"app.game", "engine.math"})

	updatedMath := ("module engine.math\nstruct Vec2 { x: i32, y: i32, z: i32 }\nfu" +
		"n sum(v: Vec2): i32 {\n  return v.x + v.y + v.z\n}\n")
	mathPath := filepath.Join(tmp, filepath.FromSlash("engine/math.tetra"))
	if err := os.WriteFile(mathPath, []byte(updatedMath), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}

	stats3, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build3: %v", err)
	}
	testkit.AssertModules(
		t,
		stats3.CompiledModules,
		[]string{"app.game", "engine.math"},
	)
	if len(stats3.CacheHits) != 0 {
		t.Fatalf("unexpected cache hits after struct change")
	}
}

func TestBuildCacheSliceModuleChangeRebuildsOnlyProducer(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/arr.tetra": ("module engine.arr\nfun sum3(): i32 uses alloc, mem {\n  var xs" +
			": []i32 = make_i32(3)\n  xs[0] = 1\n  xs[1] = 2\n  xs[2] = xs[" +
			"0] + xs[1]\n  return xs[2]\n}\n"),
		"app/game.tetra": ("module app.game\nimport engine.arr as a\nfun main(): i32 uses " +
			"alloc, mem {\n  return a.sum3()\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(t, stats1.CompiledModules, []string{"app.game", "engine.arr"})

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	if len(stats2.CompiledModules) != 0 {
		t.Fatalf("expected no compiled modules on cache hit")
	}
	testkit.AssertModules(t, stats2.CacheHits, []string{"app.game", "engine.arr"})

	updated := ("module engine.arr\nfun sum3(): i32 uses alloc, mem {\n  var xs" +
		": []i32 = make_i32(2)\n  xs[0] = 3\n  xs[1] = 4\n  return xs[0" +
		"] + xs[1]\n}\n")
	arrPath := filepath.Join(tmp, filepath.FromSlash("engine/arr.tetra"))
	if err := os.WriteFile(arrPath, []byte(updated), 0o644); err != nil {
		t.Fatalf("update module: %v", err)
	}

	stats3, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build3: %v", err)
	}
	testkit.AssertModules(t, stats3.CompiledModules, []string{"engine.arr"})
	testkit.AssertModules(t, stats3.CacheHits, []string{"app.game"})
}

func TestBuildCacheCorruptObjectFallsBackToRebuild(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/render.tetra": "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"app/game.tetra": ("module app.game\nimport engine.render as r\nfun main(): i32 {" +
			"\n  return r.add_one(41)\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))
	outPath := filepath.Join(tmp, "out", "app")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats1, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.render"},
	)

	matches, err := filepath.Glob(
		filepath.Join(tmp, ".tetra_cache", "linux-x64", "engine", "render", "*.tobj"),
	)
	if err != nil {
		t.Fatalf("glob cache path: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one engine.render cache object, got %d", len(matches))
	}
	corruptPath := matches[0]
	if err := os.WriteFile(corruptPath, []byte("corrupt object"), 0o644); err != nil {
		t.Fatalf("corrupt cache object: %v", err)
	}

	stats2, err := compiler.BuildFileWithStatsOpt(entry, outPath, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("build2 with corrupt cache: %v", err)
	}
	testkit.AssertModules(t, stats2.CompiledModules, []string{"engine.render"})
	testkit.AssertModules(t, stats2.CacheHits, []string{"app.game"})

	obj, err := compiler.ReadObject(corruptPath)
	if err != nil {
		t.Fatalf("read rebuilt cache object: %v", err)
	}
	if obj.Module != "engine.render" {
		t.Fatalf("rebuilt cache module = %q, want engine.render", obj.Module)
	}
}

func TestBuildCacheTargetChangeInvalidatesObjects(t *testing.T) {
	tmp := t.TempDir()
	files := map[string]string{
		"engine/render.tetra": "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"app/game.tetra": ("module app.game\nimport engine.render as r\nfun main(): i32 {" +
			"\n  return r.add_one(41)\n}\n"),
	}
	writeTestFiles(t, tmp, files)
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.tetra"))

	linuxOut := filepath.Join(tmp, "out", "app-linux")
	if err := os.MkdirAll(filepath.Dir(linuxOut), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	stats1, err := compiler.BuildFileWithStatsOpt(entry, linuxOut, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("linux build1: %v", err)
	}
	testkit.AssertModules(
		t,
		stats1.CompiledModules,
		[]string{"app.game", "engine.render"},
	)

	macosOut := filepath.Join(tmp, "out", "app-macos")
	stats2, err := compiler.BuildFileWithStats(entry, macosOut, "macos-x64")
	if err != nil {
		t.Fatalf("macos build: %v", err)
	}
	testkit.AssertModules(
		t,
		stats2.CompiledModules,
		[]string{"app.game", "engine.render"},
	)
	if len(stats2.CacheHits) != 0 {
		t.Fatalf("unexpected macos cache hits after linux build: %v", stats2.CacheHits)
	}

	stats3, err := compiler.BuildFileWithStatsOpt(entry, linuxOut, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		t.Fatalf("linux build2: %v", err)
	}
	if len(stats3.CompiledModules) != 0 {
		t.Fatalf(
			"expected linux cache hit after target round trip, compiled %v",
			stats3.CompiledModules,
		)
	}
	testkit.AssertModules(t, stats3.CacheHits, []string{"app.game", "engine.render"})
}

func writeTestFiles(t *testing.T, base string, files map[string]string) {
	t.Helper()
	for path, src := range files {
		full := filepath.Join(base, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write source: %v", err)
		}
	}
}
