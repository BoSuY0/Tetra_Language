package compiler

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestLinuxX64IncrementalSessionSelectsReleasingAllocatorForHeap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 allocator")
	}
	dir := t.TempDir()
	entry, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	const source = `func bytes(n: Int) -> []u8 uses alloc, mem:
    return core.make_u8(n)

func main() -> Int uses alloc, mem:
    var data: []u8 = bytes(4096)
    data[0] = 42u8
    let value: Int = data[0] as Int
    drop(data)
    return value
`
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, policy := range []MemoryRuntimePolicy{MemoryRuntimeAuto, MemoryRuntimeV2} {
		session := NewIncrementalBuildSession()
		stats, err := session.BuildFileWithStatsOpt(entry, output, "linux-x64", BuildOptions{
			Jobs: 1, MemoryRuntimePolicy: policy,
		})
		if err != nil {
			t.Fatalf("policy %v: %v", policy, err)
		}
		selection := stats.MemoryRuntimeSelection
		if selection == nil || selection.SelectedRoute != "v2" {
			t.Fatalf("policy %v did not select global: %v", policy, selection)
		}
		if stdout, exit := testkit.RunBinary(t, output); exit != 42 || stdout != "" {
			t.Fatalf("policy %v: native exit = %d, output = %q", policy, exit, stdout)
		}
	}
}

func TestWASMWebIncrementalSessionReusesOnlyVerifiedUnchangedSlices(t *testing.T) {
	t.Parallel()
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

func TestLinuxX64IncrementalSessionRechecksChangedBodiesAndReusesDependencies(
	t *testing.T,
) {
	t.Parallel()
	tmp := t.TempDir()
	enginePath := filepath.Join(tmp, "engine", "render.tetra")
	entryPath := filepath.Join(tmp, "app", "main.tetra")
	if err := os.MkdirAll(filepath.Dir(enginePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(entryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		enginePath,
		[]byte("module engine.render\nfunc value() -> Int:\n    return 41\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	writeEntry := func(delta int) {
		t.Helper()
		source := "module app.main\nimport engine.render as render\n" +
			"func main() -> Int:\n    return render.value() + " +
			string(rune('0'+delta)) + "\n"
		if err := os.WriteFile(entryPath, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	session := NewIncrementalBuildSession()
	writeEntry(1)
	firstPath := filepath.Join(tmp, "first")
	if _, err := session.BuildFileWithStatsOpt(
		entryPath,
		firstPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatal(err)
	}
	if stdout, exitCode := testkit.RunBinary(t, firstPath); stdout != "" || exitCode != 42 {
		t.Fatalf("cold incremental binary: stdout=%q exit=%d", stdout, exitCode)
	}

	writeEntry(2)
	changedPath := filepath.Join(tmp, "changed")
	changed, err := session.BuildFileWithStatsOpt(
		entryPath,
		changedPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if stdout, exitCode := testkit.RunBinary(t, changedPath); stdout != "" || exitCode != 43 {
		t.Fatalf("changed incremental binary: stdout=%q exit=%d", stdout, exitCode)
	}
	if len(changed.CacheHits) == 0 {
		t.Fatalf("changed incremental build did not reuse a dependency object: %#v", changed)
	}

	if err := os.WriteFile(
		entryPath,
		[]byte("module app.main\nimport engine.render as render\n"+
			"func main() -> Int:\n    return render.missing()\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	rejectedPath := filepath.Join(tmp, "rejected")
	if err := os.WriteFile(rejectedPath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := session.BuildFileWithStatsOpt(
		entryPath,
		rejectedPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	); err == nil {
		t.Fatal("invalid changed function body was accepted from the native cache")
	}
	if raw, err := os.ReadFile(rejectedPath); err != nil || string(raw) != "keep" {
		t.Fatalf("rejected incremental body replaced output: %q %v", raw, err)
	}

	if err := os.WriteFile(
		entryPath,
		[]byte("module app.main\nimport engine.render as render\n"+
			"pub func marker() -> Int:\n    return 1\n"+
			"func main() -> Int:\n    return render.value() + 2\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	appInterfacePath := filepath.Join(tmp, "app-interface-change")
	appInterfaceChanged, err := session.BuildFileWithStatsOpt(
		entryPath,
		appInterfacePath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(appInterfaceChanged.CompiledModules) != 1 ||
		appInterfaceChanged.CompiledModules[0] != "app.main" ||
		len(appInterfaceChanged.CacheHits) != 1 ||
		appInterfaceChanged.CacheHits[0] != "engine.render" {
		t.Fatalf(
			"root interface drift invalidated an imported dependency: %#v",
			appInterfaceChanged,
		)
	}
	if stdout, exitCode := testkit.RunBinary(t, appInterfacePath); stdout != "" || exitCode != 43 {
		t.Fatalf("root interface binary: stdout=%q exit=%d", stdout, exitCode)
	}

	if err := os.WriteFile(
		enginePath,
		[]byte("module engine.render\nfunc value(extra: Int) -> Int:\n"+
			"    return 41 + extra\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		entryPath,
		[]byte("module app.main\nimport engine.render as render\n"+
			"pub func marker() -> Int:\n    return 1\n"+
			"func main() -> Int:\n    return render.value(0) + 2\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	dependencyInterfacePath := filepath.Join(tmp, "dependency-interface-change")
	dependencyInterfaceChanged, err := session.BuildFileWithStatsOpt(
		entryPath,
		dependencyInterfacePath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(dependencyInterfaceChanged.CompiledModules) != 2 ||
		len(dependencyInterfaceChanged.CacheHits) != 0 {
		t.Fatalf(
			"dependency interface drift did not invalidate its importer: %#v",
			dependencyInterfaceChanged,
		)
	}
	if stdout, exitCode := testkit.RunBinary(
		t,
		dependencyInterfacePath,
	); stdout != "" || exitCode != 43 {
		t.Fatalf("dependency interface binary: stdout=%q exit=%d", stdout, exitCode)
	}
}
