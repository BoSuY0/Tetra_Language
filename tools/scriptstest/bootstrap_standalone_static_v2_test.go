package scriptstest

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStandaloneStaticHostV2DormantWrapperRefusesBeforeGoOrPublication(t *testing.T) {
	source := filepath.Join(repoRoot(t), "scripts", "dev", "bootstrap-standalone-static-v2.sh")
	contents, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"__PENDING_REVIEWED_V2_GO_SHA256__",
		"__PENDING_REVIEWED_V2_JSON_SHA256__",
		"run_go run -mod=readonly -buildvcs=false -overlay=",
		"./compiler/cmd/validate-standalone-static-host-v2",
	} {
		if !bytes.Contains(contents, []byte(required)) {
			t.Fatalf("dormant wrapper lost %q", required)
		}
	}
	if output, err := exec.Command("/usr/bin/bash", "-n", source).CombinedOutput(); err != nil {
		t.Fatalf("wrapper syntax: %v: %s", err, output)
	}
	fixture := t.TempDir()
	script := filepath.Join(fixture, "scripts", "dev", "bootstrap-standalone-static-v2.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(fixture, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, contents, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tetra", "t"} {
		if err := os.WriteFile(
			filepath.Join(fixture, name),
			[]byte("existing "+name),
			0o700,
		); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("/usr/bin/bash", script)
	command.Env = []string{
		"PATH=" + filepath.Join(fixture, "hostile-bin"),
		"GOWORK=/malicious/workspace", "GOFLAGS=-modfile=/malicious/go.mod",
		"GOPROXY=https://unapproved.example", "HOME=" + fixture,
	}
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "reviewed pair pins are not installed") {
		t.Fatalf("wrapper did not fail closed before Go: %v: %s", err, output)
	}
	for _, name := range []string{"tetra", "t"} {
		data, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil || string(data) != "existing "+name {
			t.Fatalf("wrapper changed managed %s before approval: %v: %q", name, err, data)
		}
	}
	entries, err := os.ReadDir(filepath.Join(fixture, ".cache"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("dormant wrapper created a cache or outside artifact: %v: %v", err, entries)
	}
}

func TestStandaloneStaticHostV2SelectedPackageOutputMatchesParser(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 host wrapper parser")
	}
	base, err := os.MkdirTemp(filepath.Join(repoRoot(t), ".cache"), "standalone-host-parser-v2.")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	root := filepath.Join(base, "repo")
	for _, module := range []struct{ path, name string }{
		{"", "tetra_language"},
		{"cli", "tetra_language/cli"},
		{"compiler", "tetra_language/compiler"},
	} {
		location := filepath.Join(root, module.path)
		if err := os.MkdirAll(location, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(location, "go.mod"),
			[]byte("module "+module.name+"\n\ngo 1.26.0\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go.work"),
		[]byte("go 1.26.0\n\nuse (\n\t.\n\t./cli\n\t./compiler\n)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	task := filepath.Join(root, ".cache", "rtm-standalone-host-v2.fixture")
	if err := os.MkdirAll(task, 0o700); err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"cli/cmd/tetra/main.go",
		"compiler/cmd/validate-standalone-static-host-v2/main.go",
	}
	for _, path := range paths {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, directory := range []string{"gocache", "gotmp", "tmp", "gomodcache", "gopath"} {
		if err := os.Mkdir(filepath.Join(task, directory), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	moduleSource := []byte("package x86asm\n")
	modulePackage := filepath.Join(task, "gomodcache/golang.org/x/arch@v0.31.0/x86/x86asm")
	if err := os.MkdirAll(modulePackage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modulePackage, "avx.go"), moduleSource, 0o600); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(task, "gomodcache/cache/download/golang.org/x/arch/@v/v0.31.0.zip")
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o700); err != nil {
		t.Fatal(err)
	}
	archive, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zipWriter := zip.NewWriter(archive)
	member, err := zipWriter.Create("golang.org/x/arch@v0.31.0/x86/x86asm/avx.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write(moduleSource); err != nil {
		t.Fatal(err)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	inventory := filepath.Join(base, "inventory.json")
	records := make([]map[string]string, 0, len(paths))
	for _, path := range paths {
		records = append(records, map[string]string{"path": "repo/" + path, "class": "Repository"})
	}
	inventoryBytes, err := json.Marshal(map[string]any{"inputs": records})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inventory, inventoryBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	scriptBytes, err := os.ReadFile(
		filepath.Join(repoRoot(t), "scripts/dev/bootstrap-standalone-static-v2.sh"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(
		scriptBytes,
		[]byte("run_go list -mod=readonly -overlay=\"$source_view\" -deps -json -buildvcs=false"),
	) {
		t.Fatal("wrapper does not request the JSON output consumed by its package parser")
	}
	anchor := []byte("# A new Go file or embed in a selected package must be rejected")
	start := bytes.Index(scriptBytes, anchor)
	if start < 0 {
		t.Fatal("selected-package parser block is absent")
	}
	start += bytes.Index(scriptBytes[start:], []byte("<<'PY'\n")) + len("<<'PY'\n")
	end := bytes.Index(scriptBytes[start:], []byte("\nPY\n"))
	if end < 0 {
		t.Fatal("selected-package parser terminator is absent")
	}
	parser := string(scriptBytes[start : start+end])
	goBinary := filepath.Join(runtime.GOROOT(), "bin", "go")
	goArgs := []string{"list", "-mod=readonly", "-deps", "-json", "-buildvcs=false",
		"./compiler/cmd/validate-standalone-static-host-v2", "./cli/cmd/tetra"}
	goEnv := []string{
		"PATH=/usr/bin:/bin", "GOWORK=" + filepath.Join(root, "go.work"),
		"GOCACHE=" + filepath.Join(task, "gocache"), "GOTMPDIR=" + filepath.Join(task, "gotmp"),
		"TMPDIR=" + filepath.Join(task, "tmp"), "GOMODCACHE=" + filepath.Join(task, "gomodcache"),
		"GOPATH=" + filepath.Join(task, "gopath"), "GOENV=off", "GOTOOLCHAIN=local",
		"GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0", "GOFLAGS=-p=1",
	}
	goList := func(args []string) []byte {
		t.Helper()
		command := exec.Command(goBinary, args...)
		command.Dir, command.Env = root, goEnv
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("actual Go list failed: %v: %s", err, output)
		}
		return output
	}
	selected := filepath.Join(task, "selected-packages.txt")
	parse := func(output []byte) error {
		t.Helper()
		if err := os.WriteFile(selected, output, 0o600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command(
			"/usr/bin/python3",
			"-c",
			parser,
			root,
			task,
			inventory,
			"compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go",
			runtime.GOROOT(),
		)
		_, err := command.CombinedOutput()
		return err
	}
	listed := goList(goArgs)
	if err := parse(listed); err != nil {
		t.Fatalf("actual -json Go list did not match the wrapper parser: %v", err)
	}
	moduleJSON, err := json.Marshal(map[string]any{
		"ImportPath": "golang.org/x/arch/x86/x86asm", "Name": "x86asm",
		"Dir": modulePackage, "GoFiles": []string{"avx.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	withNestedModule := append(append([]byte(nil), listed...), moduleJSON...)
	if err := parse(withNestedModule); err != nil {
		t.Fatalf("exact module source inside the repository task cache was misclassified: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(modulePackage, "avx.go"),
		[]byte("package x86asm\n// changed\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if err := parse(withNestedModule); err == nil {
		t.Fatal("module source differing from the exact pinned ZIP was accepted")
	}
	if err := os.WriteFile(filepath.Join(modulePackage, "avx.go"), moduleSource, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(modulePackage, "avx.go")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(task, "same-module-bytes.go")
	if err := os.WriteFile(outside, moduleSource, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(modulePackage, "avx.go")); err != nil {
		t.Fatal(err)
	}
	if err := parse(withNestedModule); err == nil {
		t.Fatal("symlinked module source with matching ZIP bytes was accepted")
	}
	wrongPackage := filepath.Join(task, "gomodcache/golang.org/x/arch@v0.31.1/x86/x86asm")
	if err := os.MkdirAll(wrongPackage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wrongPackage, "avx.go"), moduleSource, 0o600); err != nil {
		t.Fatal(err)
	}
	wrongVersionJSON, err := json.Marshal(map[string]any{
		"ImportPath": "golang.org/x/arch/x86/x86asm", "Name": "x86asm",
		"Dir": wrongPackage, "GoFiles": []string{"avx.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := parse(append(append([]byte(nil), listed...), wrongVersionJSON...)); err == nil {
		t.Fatal("unreviewed module version inside the task cache was accepted")
	}
	plain := []string{"list", "-mod=readonly", "-deps", "-buildvcs=false",
		"./compiler/cmd/validate-standalone-static-host-v2", "./cli/cmd/tetra"}
	if err := parse(goList(plain)); err == nil {
		t.Fatal("plain package-name output was accepted by the JSON parser")
	}
}

func TestStandaloneStaticHostV2ExactModuleCacheInventory(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 host module-cache audit")
	}
	base, err := os.MkdirTemp(filepath.Join(repoRoot(t), ".cache"), "standalone-host-modules-v2.")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	task := filepath.Join(base, "task")
	cache := filepath.Join(task, "gomodcache/cache/download")
	xarch := filepath.Join(task, "gomodcache/golang.org/x/arch@v0.31.0")
	inventory := filepath.Join(base, "inventory.json")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	records := make([]map[string]any, 0, 527)
	writeRecord := func(identity string, kind int, destination string, contents []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(contents)
		records = append(records, map[string]any{
			"class": "Module", "path": identity, "kind": kind,
			"bytes": len(contents), "sha256": "sha256:" + hex.EncodeToString(digest[:]),
		})
	}
	escapeModule := func(name string) string {
		var result strings.Builder
		for _, char := range name {
			if 'A' <= char && char <= 'Z' {
				result.WriteByte('!')
				result.WriteRune(char + ('a' - 'A'))
			} else {
				result.WriteRune(char)
			}
		}
		return result.String()
	}
	for index := 0; index < 187; index++ {
		module, version := fmt.Sprintf("example.com/mod%03d", index), "v1.0.0"
		switch index {
		case 0:
			module, version = "golang.org/x/arch", "v0.31.0"
		case 1:
			module, version = "github.com/Microsoft/go-winio", "v0.5.2"
		}
		escaped := escapeModule(module)
		prefix := escaped + "/@v/"
		writeRecord("module/"+module+"@"+version+"/go.mod", 5,
			filepath.Join(cache, filepath.FromSlash(prefix+version+".mod")), []byte("module "+module+"\n"))
		if index < 165 {
			writeRecord("module-cache/"+prefix+version+".info", 8,
				filepath.Join(cache, filepath.FromSlash(prefix+version+".info")), []byte("info\n"))
			writeRecord("module-cache/"+prefix+"list", 9,
				filepath.Join(cache, filepath.FromSlash(prefix+"list")), []byte(version+"\n"))
		}
	}
	if _, err := os.Lstat(
		filepath.Join(cache, "github.com/!microsoft/go-winio/@v/v0.5.2.mod"),
	); err != nil {
		t.Fatalf("uppercase module cache path was not escaped: %v", err)
	}
	sourceNames := []string{
		"avx.go", "avx_tables.go", "decode.go", "gnu.go",
		"inst.go", "intel.go", "plan9x.go", "tables.go",
	}
	var zipBytes bytes.Buffer
	zipWriter := zip.NewWriter(&zipBytes)
	for _, name := range sourceNames {
		relative := "x86/x86asm/" + name
		contents := []byte("package x86asm\n// " + name + "\n")
		member, err := zipWriter.Create("golang.org/x/arch@v0.31.0/" + relative)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write(contents); err != nil {
			t.Fatal(err)
		}
		writeRecord("module/golang.org/x/arch@v0.31.0/"+relative, 1,
			filepath.Join(xarch, filepath.FromSlash(relative)), contents)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	writeRecord("module-cache/golang.org/x/arch/@v/v0.31.0.zip", 10,
		filepath.Join(cache, "golang.org/x/arch/@v/v0.31.0.zip"), zipBytes.Bytes())
	writeRecord("module-cache/golang.org/x/arch/@v/v0.31.0.ziphash", 11,
		filepath.Join(cache, "golang.org/x/arch/@v/v0.31.0.ziphash"), []byte("pinned zip hash\n"))
	if len(records) != 527 {
		t.Fatalf("fixture record extent differs: %d", len(records))
	}

	scriptBytes, err := os.ReadFile(
		filepath.Join(repoRoot(t), "scripts/dev/bootstrap-standalone-static-v2.sh"),
	)
	if err != nil {
		t.Fatal(err)
	}
	anchor := []byte("# The executable validator is compiled only after every module-cache input")
	start := bytes.Index(scriptBytes, anchor)
	if start < 0 {
		t.Fatal("module-cache audit block is absent")
	}
	block := scriptBytes[start:]
	here := bytes.Index(block, []byte("<<'PY'\n"))
	if here < 0 {
		t.Fatal("module-cache audit heredoc is absent")
	}
	block = block[here+len("<<'PY'\n"):]
	end := bytes.Index(block, []byte("\nPY\n"))
	if end < 0 {
		t.Fatal("module-cache audit terminator is absent")
	}
	parser := string(block[:end])
	run := func(input []map[string]any) ([]byte, error) {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"inputs": input})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(inventory, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return exec.Command("/usr/bin/python3", "-c", parser, task, inventory).CombinedOutput()
	}
	if output, err := run(records); err != nil {
		t.Fatalf("exact 187+332+8 module inventory refused: %v: %s", err, output)
	}
	copyRecords := func() []map[string]any {
		copy := make([]map[string]any, len(records))
		for index, record := range records {
			clone := make(map[string]any, len(record))
			for key, value := range record {
				clone[key] = value
			}
			copy[index] = clone
		}
		return copy
	}
	t.Run("duplicate-and-missing-records", func(t *testing.T) {
		if output, err := run(append(copyRecords(), records[0])); err == nil {
			t.Fatalf("duplicate module record accepted: %s", output)
		}
		if output, err := run(copyRecords()[1:]); err == nil {
			t.Fatalf("missing module record accepted: %s", output)
		}
	})
	t.Run("traversal-and-wrong-kind", func(t *testing.T) {
		modified := copyRecords()
		modified[1]["path"] = "module-cache/../unbound.info"
		if output, err := run(modified); err == nil {
			t.Fatalf("traversal record accepted: %s", output)
		}
		modified = copyRecords()
		modified[0]["kind"] = 8
		if output, err := run(modified); err == nil {
			t.Fatalf("wrong module kind accepted: %s", output)
		}
	})
	t.Run("extra-and-missing-cache-files", func(t *testing.T) {
		extra := filepath.Join(cache, "extra.info")
		if err := os.WriteFile(extra, []byte("extra"), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("extra cache file accepted: %s", output)
		}
		if err := os.Remove(extra); err != nil {
			t.Fatal(err)
		}
		missing := filepath.Join(cache, "golang.org/x/arch/@v/v0.31.0.mod")
		original, err := os.ReadFile(missing)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(missing); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("missing cache file accepted: %s", output)
		}
		if err := os.WriteFile(missing, original, 0o600); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("tampered-and-symlinked-cache-files", func(t *testing.T) {
		path := filepath.Join(cache, "golang.org/x/arch/@v/v0.31.0.mod")
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("tampered .mod file accepted: %s", output)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(task, "same-mod-bytes")
		if err := os.WriteFile(outside, original, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("symlinked .mod file accepted: %s", output)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, original, 0o600); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("xarch-source-and-extra-lock", func(t *testing.T) {
		path := filepath.Join(xarch, "x86/x86asm/avx.go")
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("tampered x/arch source accepted: %s", output)
		}
		if err := os.WriteFile(path, original, 0o600); err != nil {
			t.Fatal(err)
		}
		lock := filepath.Join(cache, "extra.lock")
		if err := os.WriteFile(lock, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("unreviewed lock file accepted: %s", output)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("exact-lock-must-be-regular", func(t *testing.T) {
		lock := filepath.Join(cache, "golang.org/x/arch/@v/v0.31.0.lock")
		if err := os.WriteFile(lock, []byte("coordination"), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err != nil {
			t.Fatalf("exact regular coordination lock refused: %v: %s", err, output)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(lock, 0o700); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("directory substituted for exact lock was accepted: %s", output)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(task, "same-lock-bytes")
		if err := os.WriteFile(outside, []byte("coordination"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, lock); err != nil {
			t.Fatal(err)
		}
		if output, err := run(records); err == nil {
			t.Fatalf("symlink substituted for exact lock was accepted: %s", output)
		}
	})
}
