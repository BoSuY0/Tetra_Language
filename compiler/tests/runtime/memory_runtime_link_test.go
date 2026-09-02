package compiler_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

func TestLinuxX64BuildLazyLinksMemoryRuntimeFromFinalRelocations(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("memory runtime v1 activation is a linux-x64 claim")
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	if err := os.WriteFile(
		sourcePath,
		[]byte("fun main(): i32 { return 0 }\n"),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}

	withoutPath := filepath.Join(tmp, "without-memrt")
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		withoutPath,
		"linux-x64",
		compiler.BuildOptions{},
	); err != nil {
		t.Fatalf("build zero-memory-runtime program: %v", err)
	}
	withoutBytes, err := os.ReadFile(withoutPath)
	if err != nil {
		t.Fatalf("read zero-memory-runtime program: %v", err)
	}
	if bytes.Contains(withoutBytes, []byte("/proc/self/status")) {
		t.Fatalf("zero-memory-runtime program unexpectedly embeds __memrt payload")
	}

	probePath := filepath.Join(tmp, "memrt-probe.tobj")
	if err := writeRuntimeObjectV8ForTest(probePath, &compiler.Object{
		Target: "linux-x64",
		Module: "memrt.activation.probe",
		Code:   []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []compiler.Symbol{{
			Name: "memrt_activation_probe", Offset: 0,
		}},
		Relocs: []compiler.Reloc{{
			Kind: compiler.RelocCallRel32, At: 1,
			Name: "__tetra_memory_reserve_v1",
		}},
	}); err != nil {
		t.Fatalf("write activation probe: %v", err)
	}

	withPath := filepath.Join(tmp, "with-memrt")
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		withPath,
		"linux-x64",
		compiler.BuildOptions{LinkObjectPaths: []string{probePath}},
	); err != nil {
		t.Fatalf("build relocation-activated memory runtime program: %v", err)
	}
	withBytes, err := os.ReadFile(withPath)
	if err != nil {
		t.Fatalf("read relocation-activated program: %v", err)
	}
	if !bytes.Contains(withBytes, []byte("/proc/self/status")) {
		t.Fatalf("relocation-activated program does not embed __memrt payload")
	}
}

func TestLinuxX64BuildInjectsEmbeddedV2FullProviderForV2MemoryReference(
	t *testing.T,
) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("memory runtime v2 selection is a linux-x64 claim")
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "main.tetra")
	if err := os.WriteFile(
		sourcePath,
		[]byte("fun main(): i32 { return 0 }\n"),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}
	probePath := filepath.Join(tmp, "memrt-v2-probe.tobj")
	if err := writeRuntimeObjectV8ForTest(probePath, &compiler.Object{
		Target: "linux-x64",
		Module: "memrt.v2.activation.probe",
		Code:   []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []compiler.Symbol{{
			Name: "memrt_v2_activation_probe", Offset: 0,
		}},
		Relocs: []compiler.Reloc{{
			Kind: compiler.RelocCallRel32, At: 1,
			Name: "__tetra_memory_allocate_v2",
		}},
	}); err != nil {
		t.Fatalf("write v2 activation probe: %v", err)
	}

	outputPath := filepath.Join(tmp, "with-embedded-v2-provider")
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		compiler.BuildOptions{LinkObjectPaths: []string{probePath}},
	)
	if err != nil {
		t.Fatalf("v2 provider selection: %v", err)
	}
	binary, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read v2-linked binary: %v", err)
	}
	if !bytes.Contains(binary, []byte("/proc/self/status")) {
		t.Fatal("v2-linked binary does not contain embedded full provider")
	}
}
