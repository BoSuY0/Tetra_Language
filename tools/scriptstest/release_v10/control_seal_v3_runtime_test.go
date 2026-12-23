package release_v10

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/tools/internal/seccompc"

	"tetra_language/tools/internal/releasefixture"
)

const (
	controlSealAssemblySHA256 = "ab1e798c4f27c926bf61e5739ca6b440df2d6c78fd3a5a939f104e7803ccda4e"
	controlSealELFSHA256      = "fc168afaec1c3e07592747082a709c2fa78c1e91b5c204641e33ccd0f684f570"
)

func TestTerminalControlSealCallsiteELFIsExactlyReproducible(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the frozen control-seal callsite ELF targets Linux x86-64")
	}
	root := repoRoot(t)
	temporary := t.TempDir()
	generatedAssembly := filepath.Join(temporary, "control-seal-callsites.S")
	output, err := os.OpenFile(generatedAssembly, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		"go", "run", "-buildvcs=false",
		"./tools/scriptstest/release_v10/testdata/project-control-seal-archive",
		"callsite-assembly", "--output-fd", "3",
	)
	command.Dir = root
	command.Env = os.Environ()
	command.ExtraFiles = []*os.File{output}
	commandOutput, commandErr := command.CombinedOutput()
	closeErr := output.Close()
	if commandErr != nil {
		t.Fatalf("project callsite assembly: %v\n%s", commandErr, commandOutput)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	fixtureRoot := filepath.Join(
		root, "tools", "scriptstest", "release_v10", "testdata",
		"control_seal_v3_runtime",
	)
	assembly := assertControlSealExactFile(
		t,
		generatedAssembly,
		filepath.Join(fixtureRoot, "control-seal-callsites.S"),
		controlSealAssemblySHA256,
	)
	// GNU as versions order alignment NOPs differently. Split the padding
	// explicitly: _start is 11 bytes; subsequent functions are 19 bytes.
	// Keep the original alignment directives and both frozen hashes.
	const align = ".p2align 5\n"
	entry, calls, ok := bytes.Cut(assembly, []byte(".size _start, .-_start\n"))
	if !ok {
		t.Fatal("missing entry point extent")
	}
	padded := append(bytes.Clone(entry), ".size _start, .-_start\n.nops 10\n.nops 11\n"...)
	padded = append(padded, bytes.ReplaceAll(calls, []byte("\n"+align),
		[]byte("\n.nops 2\n.nops 11\n"+align))...)
	input := filepath.Join(temporary, "aligned.S")
	if err := os.WriteFile(input, padded, 0o600); err != nil {
		t.Fatal(err)
	}
	// GNU ld versions place .note.gnu.property differently under their default
	// scripts. Pin the section layout explicitly so the frozen ELF reproduces
	// byte-for-byte across GNU ld 2.42 and newer linkers.
	const linkerScript = `OUTPUT_FORMAT("elf64-x86-64", "elf64-x86-64", "elf64-x86-64")
OUTPUT_ARCH(i386:x86-64)
ENTRY(_start)
SECTIONS
{
  PROVIDE (__executable_start = 0x3ff000);
  . = 0x3ff000 + SIZEOF_HEADERS;
  . = ALIGN(0x1000);
  .text 0x400000 : { *(.text .text.*) }
  . = ALIGN(0x1000);
  .note.gnu.property : { *(.note.gnu.property) }
  . = ALIGN(0x1000);
  _edata = .; PROVIDE (edata = .);
  __bss_start = .;
  _end = .; PROVIDE (end = .);
}
`
	scriptPath := filepath.Join(temporary, "callsites.ld")
	if err := os.WriteFile(scriptPath, []byte(linkerScript), 0o600); err != nil {
		t.Fatal(err)
	}
	generatedELF := filepath.Join(temporary, "control-seal-callsites.elf")
	command = exec.Command(
		"cc", "-nostdlib", "-static", "-no-pie", "-Wl,--build-id=none",
		"-Wa,-mx86-used-note=yes",
		"-Wl,-z,noexecstack", "-Wl,-z,separate-code", "-Wl,-T,"+scriptPath,
		"-o", generatedELF,
		input,
	)
	command.Dir = root
	command.Env = os.Environ()
	if commandOutput, err = command.CombinedOutput(); err != nil {
		t.Fatalf("build callsite ELF: %v\n%s", err, commandOutput)
	}
	assertControlSealExactFile(
		t,
		generatedELF,
		filepath.Join(fixtureRoot, "control-seal-callsites.elf"),
		controlSealELFSHA256,
	)
}

func TestTerminalControlSealProductionManifestResolvesExactPolicies(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	inputs := releasefixture.Root(t, "control")
	templatePath := filepath.Join(
		inputs, "docs", "contracts", "release",
		"control-seal-seccomp-policy-template.v3.json",
	)
	manifestPath := filepath.Join(
		inputs, "docs", "contracts", "release",
		"control-seal-seccomp-callsite-manifest.v1.json",
	)
	schemaPath := filepath.Join(
		inputs, "docs", "contracts", "release",
		"seccomp-policy-template.v3.schema.json",
	)
	templateRaw, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	template, canonicalTemplate, err := seccompc.ParseTemplate(templateRaw)
	if err != nil || !bytes.Equal(templateRaw, canonicalTemplate) {
		t.Fatalf("parse production template: %v", err)
	}
	schemaRaw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := seccompc.Compile(
		templateRaw,
		seccompc.CompileOptions{SchemaSHA256: sha256.Sum256(schemaRaw)},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Programs) != seccompc.ProgramCount {
		t.Fatalf("compiled program count = %d, want %d", len(bundle.Programs), seccompc.ProgramCount)
	}
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	manifest, canonicalManifest, err := seccompc.ParseCallsiteManifest(manifestRaw)
	if err != nil || !bytes.Equal(manifestRaw, canonicalManifest) {
		t.Fatalf("parse production callsite manifest: %v", err)
	}
	if len(manifest.Roles) != 3 {
		t.Fatalf("manifest role count = %d, want 3", len(manifest.Roles))
	}
	temporary := t.TempDir()
	objectDirectory := filepath.Join(temporary, "objects")
	if err := os.Mkdir(objectDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, artifact := range bundle.Programs {
		path := filepath.Join(objectDirectory, artifact.Name+".tscbpf2")
		if err := os.WriteFile(path, artifact.Object, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resolvedDirectory := filepath.Join(temporary, "resolved")
	command := exec.Command(
		"go", "run", "-buildvcs=false",
		"./tools/scriptstest/release_v10/testdata/compile-seccomp-policy", "resolve",
		"--template", templatePath,
		"--callsite-manifest", manifestPath,
		"--object-dir", objectDirectory,
		"--output-dir", resolvedDirectory,
	)
	command.Dir = root
	command.Env = os.Environ()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("resolve production policies: %v\n%s", err, output)
	}
	resolved := []struct {
		file    string
		role    string
		variant uint8
	}{
		{"control-seal-seccomp-candidate-resolved-policy.v3.json", "CANDIDATE", 5},
		{"control-seal-seccomp-worker-resolved-policy.v3.json", "WORKER", 6},
		{"control-seal-seccomp-controller-resolved-policy.v3.json", "CONTROLLER", 7},
	}
	for _, want := range resolved {
		raw, err := os.ReadFile(filepath.Join(resolvedDirectory, want.file))
		if err != nil {
			t.Fatal(err)
		}
		policy, canonical, err := seccompc.ParseResolvedPolicy(raw, template, bundle)
		if err != nil || !bytes.Equal(raw, canonical) {
			t.Fatalf("parse %s: %v", want.file, err)
		}
		if policy.Role != want.role || policy.Variant != want.variant || len(policy.Programs) != 4 {
			t.Fatalf("resolved policy identity drifted for %s", want.file)
		}
	}
}

func assertControlSealExactFile(t *testing.T, gotPath, wantPath, wantSHA string) []byte {
	t.Helper()
	got, err := os.ReadFile(gotPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	gotSHA := fmt.Sprintf("%x", sha256.Sum256(got))
	wantFileSHA := fmt.Sprintf("%x", sha256.Sum256(want))
	if gotSHA != wantSHA || wantFileSHA != wantSHA || !bytes.Equal(got, want) {
		t.Fatalf(
			"reproducibility mismatch: generated=%s fixture=%s expected=%s",
			gotSHA, wantFileSHA, wantSHA,
		)
	}
	return got
}
