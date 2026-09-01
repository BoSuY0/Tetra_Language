package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/seccompc"
)

func TestCSE3007ProjectControlSealArchiveCLIIsDescriptorOnly(t *testing.T) {
	for _, arguments := range [][]string{
		{"policy-template", "--output", "template.json"},
		{"policy-template", "--output-fd", "4"},
		{"policy-template", "--output-fd", "3", "extra"},
		{"raw-bundle", "--raw-evidence", "bundle.bin", "--output-fd", "4"},
	} {
		if _, err := parseProjectCLI(arguments); err == nil {
			t.Fatalf("arguments passed: %q", arguments)
		}
	}
}

func TestTerminalControlSealCallsiteManifestBindsExactELFAndCompiler(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	templatePath := filepath.Join(
		root, "docs", "contracts", "release",
		"control-seal-seccomp-policy-template.v3.json",
	)
	schemaPath := filepath.Join(
		root, "docs", "contracts", "release",
		"seccomp-policy-template.v3.schema.json",
	)
	const elfLocator = "tools/scriptstest/release_v10/testdata/" +
		"control_seal_v3_runtime/control-seal-callsites.elf"
	templateRaw, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	schemaRaw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	elfRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(elfLocator)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := projectCallsiteManifest(templateRaw, schemaRaw, elfRaw, elfLocator)
	if err != nil {
		t.Fatal(err)
	}
	manifest, canonical, err := seccompc.ParseCallsiteManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	template, _, err := seccompc.ParseTemplate(templateRaw)
	if err != nil {
		t.Fatal(err)
	}
	schemaSHA := sha256.Sum256(schemaRaw)
	bundle, err := seccompc.Compile(
		templateRaw,
		seccompc.CompileOptions{SchemaSHA256: schemaSHA},
	)
	if err != nil {
		t.Fatal(err)
	}
	elfSHA := sha256.Sum256(elfRaw)
	if !bytes.Equal(raw, canonical) ||
		manifest.CompilerProjectionSHA256 != hex.EncodeToString(bundle.ProjectionSHA256[:]) {
		t.Fatal("callsite manifest compiler projection drifted")
	}
	callsiteCount := 0
	for _, role := range manifest.Roles {
		callsiteCount += len(role.Callsites)
		if role.ELFOwner.Path != elfLocator ||
			role.ELFOwner.SHA256 != hex.EncodeToString(elfSHA[:]) {
			t.Fatalf("ELF owner drifted for role %s", role.Role)
		}
	}
	activeCount := 0
	for _, callsite := range template.Callsites {
		if callsite.Role == "CANDIDATE" ||
			callsite.Role == "WORKER" ||
			callsite.Role == "CONTROLLER" {
			activeCount++
		}
	}
	if callsiteCount != activeCount {
		t.Fatalf("manifest callsites = %d, want %d", callsiteCount, activeCount)
	}
}

func TestTerminalControlSealCallsiteAssemblyHasOneExactSyscallPerSymbol(t *testing.T) {
	var output bytes.Buffer
	if err := projectCallsiteAssembly(&output); err != nil {
		t.Fatal(err)
	}
	template, _, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	assembly := output.String()
	for _, callsite := range template.Callsites {
		block := ".hidden " + callsite.Symbol + "\n" +
			".type " + callsite.Symbol + ", @function\n" +
			callsite.Symbol + ":\n"
		if strings.Count(assembly, block) != 1 {
			t.Fatalf("assembly symbol %q is absent or duplicated", callsite.Symbol)
		}
	}
	if got := strings.Count(assembly, "\n\tsyscall\n"); got != len(template.Callsites)+1 {
		t.Fatalf("syscall opcode count = %d, want %d", got, len(template.Callsites)+1)
	}
}

func TestTerminalControlSealProjectArchivePolicyTemplateIsCanonical(t *testing.T) {
	var output bytes.Buffer
	if err := projectPolicyTemplate(&output); err != nil {
		t.Fatal(err)
	}
	template, canonical, err := seccompc.ParseTemplate(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(canonical, output.Bytes()) ||
		template.Schema != seccompc.TemplateSchema ||
		len(template.Programs) != seccompc.ProgramCount {
		t.Fatal("projected policy template identity drifted")
	}
}
