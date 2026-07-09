package main

import (
	"strings"
	"testing"
)

func TestValidateToolingStdlibReadinessAcceptsProductionEvidence(t *testing.T) {
	evidence := readinessEvidence{
		Features: []byte(("{\n  \"schema\": \"tetra.features.v1\",\n  \"version\": \"v0.4" +
			".0\",\n  \"features\": [\n    {\n      \"id\": \"cli.core\",\n" +
			"      \"name\": \"Core CLI workflows\",\n      \"status\": \"c" +
			"urrent\",\n      \"since\": \"v0.2.0\",\n      \"scope\": \"ch" +
			"eck/build/run/fmt/test/doc/doctor/targets/features/formats/new" +
			"/interface/project/workspace/smoke/eco/clean/version/lsp local" +
			" workflows\",\n      \"stability\": \"production daily-develop" +
			"ment workflows\",\n      \"docs\": [\"docs/spec/policy/cli_con" +
			"tracts.md\"]\n    },\n    {\n      \"id\": \"stdlib.core-curre" +
			"nt\",\n      \"name\": \"Core standard library current profile" +
			"\",\n      \"status\": \"current\",\n      \"since\": \"v0.4.0" +
			"\",\n      \"scope\": \"production lib.core modules for collec" +
			"tions, strings, slices, math, IO, filesystem, networking, asyn" +
			"c, sync, testing, serialization, time, and crypto interfaces\"" +
			",\n      \"stability\": \"production API contracts with bounde" +
			"d host API claims\",\n      \"docs\": [\"docs/spec/standard_li" +
			"brary/stdlib.md\"]\n    },\n    {\n      \"id\": \"stdlib.expe" +
			"rimental-mirrors\",\n      \"name\": \"Experimental standard-l" +
			"ibrary mirrors\",\n      \"status\": \"current\",\n      \"sin" +
			"ce\": \"v0.4.0\",\n      \"scope\": \"compatibility mirrors un" +
			"der lib.experimental.* forward to lib.core.* modules for legac" +
			"y source compatibility\",\n      \"stability\": \"compatibilit" +
			"y bridge only\",\n      \"docs\": [\"docs/spec/standard_librar" +
			"y/stdlib.md\"]\n    }\n  ]\n}")),
		StdlibDocs: []byte(`# Standard Library

Production modules:
- lib.core.collections
- lib.core.strings
- lib.core.slices
- lib.core.math
- lib.core.io
- lib.core.filesystem
- lib.core.networking
- lib.core.async
- lib.core.sync
- lib.core.testing
- lib.core.serialization
- lib.core.time
- lib.core.crypto
`),
		CLIContracts: []byte(`# CLI

Status: current v0.4.0 production tooling contract.

Commands: check build run fmt test doc doctor project workspace lsp.
`),
	}

	if err := validateToolingStdlibReadiness(evidence); err != nil {
		t.Fatalf("validateToolingStdlibReadiness failed: %v", err)
	}
}

func TestValidateToolingStdlibReadinessRejectsTextualLSPMVPClaims(t *testing.T) {
	evidence := readinessEvidence{
		Features: []byte(("{\n  \"schema\": \"tetra.features.v1\",\n  \"version\": \"v0.4" +
			".0\",\n  \"features\": [\n    {\n      \"id\": \"cli.core\",\n" +
			"      \"name\": \"Core CLI workflows\",\n      \"status\": \"c" +
			"urrent\",\n      \"since\": \"v0.2.0\",\n      \"scope\": \"ch" +
			"eck/build/run/fmt/test/doc/doctor/targets/features/formats/new" +
			"/interface/project/workspace/smoke/eco/clean/version/lsp local" +
			" workflows\",\n      \"stability\": \"production daily-develop" +
			"ment workflows\",\n      \"docs\": [\"docs/spec/policy/cli_con" +
			"tracts.md\"]\n    },\n    {\n      \"id\": \"stdlib.core-curre" +
			"nt\",\n      \"name\": \"Core standard library current profile" +
			"\",\n      \"status\": \"current\",\n      \"since\": \"v0.4.0" +
			"\",\n      \"scope\": \"production lib.core modules for collec" +
			"tions, strings, slices, math, IO, filesystem, networking, asyn" +
			"c, sync, testing, serialization, time, and crypto interfaces\"" +
			",\n      \"stability\": \"production API contracts with no pro" +
			"visional host API claims\",\n      \"docs\": [\"docs/spec/stan" +
			"dard_library/stdlib.md\"]\n    },\n    {\n      \"id\": \"stdl" +
			"ib.experimental-mirrors\",\n      \"name\": \"Experimental sta" +
			"ndard-library mirrors\",\n      \"status\": \"current\",\n    " +
			"  \"since\": \"v0.4.0\",\n      \"scope\": \"compatibility mir" +
			"rors under lib.experimental.* forward to lib.core.* modules fo" +
			"r legacy source compatibility\",\n      \"stability\": \"compa" +
			"tibility bridge only\",\n      \"docs\": [\"docs/spec/standard" +
			"_library/stdlib.md\"]\n    }\n  ]\n}")),
		StdlibDocs: []byte(`# Standard Library

Production modules:
- lib.core.collections
- lib.core.strings
- lib.core.slices
- lib.core.math
- lib.core.io
- lib.core.filesystem
- lib.core.networking
- lib.core.async
- lib.core.sync
- lib.core.testing
- lib.core.serialization
- lib.core.time
- lib.core.crypto
`),
		CLIContracts: []byte(`Status: current v0.4.0 production tooling contract.

Commands: check build run fmt test doc doctor project workspace lsp.

Rename support is a single-file textual MVP. Syntax-aware rename is not implemented.
`),
	}

	err := validateToolingStdlibReadiness(evidence)
	if err == nil {
		t.Fatalf("expected LSP MVP readiness failure")
	}
	for _, want := range []string{
		"docs/spec/policy/cli_contracts.md",
		"single-file textual MVP",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want substring %q", err, want)
		}
	}
}

func TestValidateToolingStdlibReadinessRejectsPlaceholderStdlibClaims(t *testing.T) {
	evidence := readinessEvidence{
		Features: []byte(("{\n  \"schema\": \"tetra.features.v1\",\n  \"version\": \"v0.4" +
			".0\",\n  \"features\": [\n    {\n      \"id\": \"cli.core\",\n" +
			"      \"name\": \"Core CLI workflows\",\n      \"status\": \"c" +
			"urrent\",\n      \"since\": \"v0.2.0\",\n      \"scope\": \"ch" +
			"eck/build/run/fmt/test/doc/doctor/targets/features/formats/new" +
			"/interface/project/workspace/smoke/eco/clean/version/lsp local" +
			" workflows\",\n      \"stability\": \"supported in the current" +
			" v0.4.0 local profile\",\n      \"docs\": [\"docs/spec/policy/" +
			"cli_contracts.md\"]\n    },\n    {\n      \"id\": \"stdlib.cor" +
			"e-current\",\n      \"name\": \"Core standard library current " +
			"profile\",\n      \"status\": \"current\",\n      \"since\": " +
			"\"v0.2.0\",\n      \"scope\": \"release-covered lib.core helpe" +
			"r modules with explicit placeholder labels for filesystem, net" +
			"working, and crypto surfaces\",\n      \"stability\": \"curren" +
			"t import paths and smoke coverage; placeholder modules are not" +
			" production host APIs\",\n      \"docs\": [\"docs/spec/standar" +
			"d_library/stdlib.md\"]\n    },\n    {\n      \"id\": \"stdlib." +
			"experimental-mirrors\",\n      \"name\": \"Experimental standa" +
			"rd-library mirrors\",\n      \"status\": \"current\",\n      " +
			"\"since\": \"v0.4.0\",\n      \"scope\": \"production compatib" +
			"ility mirrors under lib.experimental.* forward to lib.core.* m" +
			"odules for legacy source compatibility\",\n      \"stability\"" +
			": \"current compatibility bridge\",\n      \"docs\": [\"docs/s" +
			"pec/standard_library/stdlib.md\"]\n    }\n  ]\n}")),
		StdlibDocs: []byte(
			"lib.core.filesystem is a stable placeholder interface, not a host filesystem implementation.",
		),
		CLIContracts: []byte(
			("Status: future v1 required tooling contract.\ncurrent public p" +
				"rofile for this branch are `v0.3.0`."),
		),
	}

	err := validateToolingStdlibReadiness(evidence)
	if err == nil {
		t.Fatalf("expected placeholder readiness failure")
	}
	for _, want := range []string{
		"stdlib.core-current",
		"placeholder",
		"docs/spec/standard_library/stdlib.md",
		"docs/spec/policy/cli_contracts.md",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want substring %q", err, want)
		}
	}
}
