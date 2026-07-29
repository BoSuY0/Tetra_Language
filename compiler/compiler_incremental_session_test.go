package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWASMWebIncrementalSessionReusesOnlyVerifiedUnchangedSlices(t *testing.T) {
	tmp := t.TempDir()
	enginePath := filepath.Join(tmp, "engine", "render.tetra")
	entryPath := filepath.Join(tmp, "app", "main.tetra")
	if err := os.MkdirAll(filepath.Dir(enginePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(entryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(enginePath, []byte("module engine.render\nfunc value() -> Int:\n    return 41\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeEntry := func(delta int) {
		t.Helper()
		source := "module app.main\nimport engine.render as render\nfunc main() -> Int:\n    return render.value() + " + string(rune('0'+delta)) + "\n"
		if err := os.WriteFile(entryPath, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeEntry(1)

	session := NewIncrementalBuildSession()
	firstPath := filepath.Join(tmp, "first.wasm")
	first, err := session.BuildFileWithStatsOpt(entryPath, firstPath, "wasm32-web", BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.CompiledModules) != 2 || len(first.CacheHits) != 0 {
		t.Fatalf("cold session stats = %#v", first)
	}

	unchangedPath := filepath.Join(tmp, "unchanged.wasm")
	unchanged, err := session.BuildFileWithStatsOpt(entryPath, unchangedPath, "wasm32-web", BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(unchanged.CompiledModules) != 0 || len(unchanged.CacheHits) != 2 || unchanged.PhaseDurationsMS["memory"] != 0 || unchanged.PhaseDurationsMS["lower"] != 0 {
		t.Fatalf("unchanged session did not reuse verified world = %#v", unchanged)
	}
	firstBytes, err := os.ReadFile(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	unchangedBytes, err := os.ReadFile(unchangedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(unchangedBytes) {
		t.Fatal("unchanged incremental generation is not byte-identical")
	}

	writeEntry(2)
	changedPath := filepath.Join(tmp, "changed.wasm")
	changed, err := session.BuildFileWithStatsOpt(entryPath, changedPath, "wasm32-web", BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.CompiledModules) != 1 || changed.CompiledModules[0] != "app.main" || len(changed.CacheHits) != 1 || changed.CacheHits[0] != "engine.render" {
		t.Fatalf("body-only invalidation stats = %#v", changed)
	}
	changedBytes, err := os.ReadFile(changedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) == string(changedBytes) {
		t.Fatal("changed source reused a stale Web generation")
	}

	if err := os.WriteFile(entryPath, []byte("module app.main\nimport engine.render as render\nfunc main() -> Int:\n    return render.missing()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rejectedPath := filepath.Join(tmp, "rejected.wasm")
	if err := os.WriteFile(rejectedPath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := session.BuildFileWithStatsOpt(entryPath, rejectedPath, "wasm32-web", BuildOptions{Jobs: 1}); err == nil {
		t.Fatal("invalid changed function body was accepted from the checked-function cache")
	}
	if raw, err := os.ReadFile(rejectedPath); err != nil || string(raw) != "keep" {
		t.Fatalf("rejected incremental body replaced output: %q %v", raw, err)
	}
	writeEntry(2)

	if err := os.WriteFile(enginePath, []byte("module engine.render\nfunc value(extra: Int) -> Int:\n    return 41 + extra\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entryPath, []byte("module app.main\nimport engine.render as render\nfunc main() -> Int:\n    return render.value(0) + 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	interfacePath := filepath.Join(tmp, "interface-change.wasm")
	interfaceChanged, err := session.BuildFileWithStatsOpt(entryPath, interfacePath, "wasm32-web", BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(interfaceChanged.CompiledModules) != 2 || len(interfaceChanged.CacheHits) != 0 {
		t.Fatalf("public interface drift did not invalidate the verified world: %#v", interfaceChanged)
	}
}
