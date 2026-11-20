//go:build tetra_swo151_diagnostic

package surface2frame_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

func TestReleaseCounterV2FixturePacketOriginalsCompile(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux x64")
	}

	root := repositoryRoot(t)
	dir := t.TempDir()
	testdata := filepath.Join(root, "internal", "surface2frame", "testdata")
	const counter = "swo84_counter_v2/counter.tetra"
	const receipt = "swo141_counter_receipt/receipt.tetra"
	const entry = "swo142_counter_attempt/attempt.tetra"
	const ownerModule = "module swo142_counter_attempt.attempt\n"
	feature, err := os.ReadFile(filepath.Join(testdata, "swo151_counter_packets/originals.tetra"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(feature, []byte(ownerModule)) {
		t.Fatal("originals must share the private attempt module")
	}
	firstFunction := []byte("\nfunc ")
	declarations, functions, found := bytes.Cut(feature[len(ownerModule):], firstFunction)
	if !found {
		t.Fatal("originals must declare its result before its functions")
	}
	for _, file := range []struct{ source, staged string }{
		{counter, counter},
		{receipt, receipt},
		{entry, entry},
		{"swo143_counter_driver/driver.tetra", "swo142_counter_attempt/attempt.parts/driver.tetra"},
	} {
		raw, err := os.ReadFile(filepath.Join(testdata, file.source))
		if err != nil {
			t.Fatal(err)
		}
		switch file.source {
		case counter:
			main := []byte("\nfunc main() -> Int\n")
			if bytes.Count(raw, main) != 1 {
				t.Fatal("counter fixture no longer has one native entry")
			}
			raw = bytes.Replace(raw, main, []byte("\nfunc native_entry() -> Int\n"), 1)
		case entry:
			globals := []byte("\nvar claimed: Bool = false\n")
			if bytes.Count(raw, globals) != 1 {
				t.Fatal("attempt no longer has its private claim declaration")
			}
			raw = bytes.Replace(raw, globals, bytes.Join([][]byte{declarations, globals}, nil), 1)
			raw = append(raw, firstFunction...)
			raw = append(raw, functions...)
			raw = append(raw, compileFixturePacketOriginalsMain...)
		}
		path := filepath.Join(dir, file.staged)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := compiler.BuildFileWithStatsOpt(
		filepath.Join(dir, entry), filepath.Join(dir, "compile-only"), "linux-x64",
		compiler.BuildOptions{DependencyRoots: []compiler.ModuleRoot{{Root: root}}, Jobs: 1},
	); err != nil {
		t.Fatalf("compile fixture packet originals without launching the driver: %v", err)
	}
}

const compileFixturePacketOriginalsMain = `
func main() -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = runtime.app_init()
    let result: PacketOriginalsResult = drive_packet_attempt(app)
    match result:
        case PacketOriginalsResult.discarded:
            return 31
        case PacketOriginalsResult.complete(win, gen, authored, submitted, events, ordinals):
            return win + gen + authored.len + submitted.len + events.len + ordinals.len
`
