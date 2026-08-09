package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testSupplyChainAuthorityPath   = "docs/architecture/security_supply_chain_v1.md"
	testSupplyChainAuthorityMarker = "schema=tetra.security.supply-chain.v1"
	testSupplyChainAuthoritySHA256 = "255bef33460148396e1790fe215d96c96c60028898e5002dded6fa7d84b0177e"
)

func TestSupplyChainAuthorityExceptionRegistration(t *testing.T) {
	matches := 0
	for _, exception := range canonicalBlockExceptions {
		if exception.Path != testSupplyChainAuthorityPath ||
			exception.Marker != testSupplyChainAuthorityMarker {
			continue
		}
		matches++
		if exception.SHA256 != testSupplyChainAuthoritySHA256 {
			t.Fatalf("SHA-256 = %q, want %q", exception.SHA256,
				testSupplyChainAuthoritySHA256)
		}
	}
	if matches != 1 {
		t.Fatalf("matching authority exceptions = %d, want exactly 1", matches)
	}
}

func TestSupplyChainAuthorityExactBlockMatchesLegacyDiagnostic(t *testing.T) {
	payload := supplyChainAuthorityPayload()
	if got := hashBytes(payload); got != testSupplyChainAuthoritySHA256 {
		t.Fatalf("fixture SHA-256 = %s, want %s", got,
			testSupplyChainAuthoritySHA256)
	}
	violations := runSupplyChainLegacyDiagnostic(
		t,
		testSupplyChainAuthorityPath,
		supplyChainAuthorityDocument(payload),
	)
	if len(violations) != 0 {
		t.Fatalf("exact legacy diagnostic block produced violations: %#v", violations)
	}
}

func TestSupplyChainAuthorityLegacyDiagnosticFailsClosed(t *testing.T) {
	payload := supplyChainAuthorityPayload()
	document := supplyChainAuthorityDocument(payload)
	longLine := supplyChainAuthorityParentLine()

	tests := []struct {
		name     string
		path     string
		content  string
		contains string
	}{
		{
			name:     "wrong path",
			path:     "docs/architecture/security_supply_chain_copy_v1.md",
			content:  document,
			contains: "security_supply_chain_copy_v1.md",
		},
		{
			name: "undeclared marker",
			path: testSupplyChainAuthorityPath,
			content: strings.Replace(
				document,
				testSupplyChainAuthorityMarker,
				"schema=tetra.security.supply-chain.v2",
				1,
			),
			contains: testSupplyChainAuthorityPath,
		},
		{
			name: "changed bytes",
			path: testSupplyChainAuthorityPath,
			content: strings.Replace(
				document,
				"fallback=FORBIDDEN",
				"fallback=ALLOWED",
				1,
			),
			contains: testSupplyChainAuthorityPath,
		},
		{
			name:     "same long line outside block",
			path:     testSupplyChainAuthorityPath,
			content:  document + "\n" + longLine + "\n",
			contains: testSupplyChainAuthorityPath,
		},
		{
			name:     "duplicate block and marker",
			path:     testSupplyChainAuthorityPath,
			content:  document + "\n" + document,
			contains: testSupplyChainAuthorityPath,
		},
		{
			name: "ambiguous closing fence",
			path: testSupplyChainAuthorityPath,
			content: strings.Replace(
				document,
				"\n```\n<!-- END SUPPLY_CHAIN_SECURITY_V1 -->",
				"\n````\n<!-- END SUPPLY_CHAIN_SECURITY_V1 -->",
				1,
			),
			contains: testSupplyChainAuthorityPath,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			violations := runSupplyChainLegacyDiagnostic(
				t,
				test.path,
				test.content,
			)
			if len(violations) == 0 || violations[0].Path != test.path ||
				!strings.Contains(violations[0].Path, test.contains) {
				t.Fatalf("missing fail-closed diagnostic %q: %#v",
					test.contains, violations)
			}
		})
	}
}

func TestSupplyChainAuthorityWrongDigestFailsClosed(t *testing.T) {
	prior := append([]canonicalBlockException(nil), canonicalBlockExceptions...)
	mutated := append([]canonicalBlockException(nil), canonicalBlockExceptions...)
	found := false
	for index := range mutated {
		if mutated[index].Path == testSupplyChainAuthorityPath &&
			mutated[index].Marker == testSupplyChainAuthorityMarker {
			mutated[index].SHA256 = strings.Repeat("0", 64)
			found = true
		}
	}
	if !found {
		t.Fatal("supply-chain authority exception is not registered")
	}
	canonicalBlockExceptions = mutated
	t.Cleanup(func() { canonicalBlockExceptions = prior })

	violations := runSupplyChainLegacyDiagnostic(
		t,
		testSupplyChainAuthorityPath,
		supplyChainAuthorityDocument(supplyChainAuthorityPayload()),
	)
	if len(violations) == 0 {
		t.Fatal("wrong legacy diagnostic digest hid authority rows")
	}
}

func TestGeneration3AuthorityDoesNotUseLegacySupplyChainException(t *testing.T) {
	dir := t.TempDir()
	installStrictAuthorityTestFixture(t, dir)
	writeFile(
		t,
		dir,
		testSupplyChainAuthorityPath,
		supplyChainAuthorityDocument(supplyChainAuthorityPayload()),
	)
	writeFile(
		t,
		dir,
		"docs/architecture/unrelated.md",
		strings.Repeat("u", 101)+"\n",
	)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "docs/architecture",
			"--max", "100", "--strict",
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%q stderr=%q",
			exitCode, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "docs/architecture/unrelated.md:1:") {
		t.Fatalf("unrelated long line was hidden:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), testSupplyChainAuthorityPath+":") {
		t.Fatalf("legacy supply-chain exception survived generation 3:\n%s",
			stderr.String())
	}
}

func runSupplyChainLegacyDiagnostic(
	t *testing.T,
	path string,
	content string,
) []lineViolation {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, path, content)
	violations, _, err := scanFile(
		filepath.Join(dir, filepath.FromSlash(path)), path,
		lineConfig{Max: 100},
	)
	if err != nil {
		t.Fatal(err)
	}
	return violations
}

func supplyChainAuthorityDocument(payload string) string {
	return strings.Join([]string{
		"# Fixture",
		"",
		"<!-- BEGIN SUPPLY_CHAIN_SECURITY_V1 -->",
		"```text",
		payload + "```",
		"<!-- END SUPPLY_CHAIN_SECURITY_V1 -->",
		"",
	}, "\n")
}

func supplyChainAuthorityPayload() string {
	return strings.Join([]string{
		testSupplyChainAuthorityMarker,
		"decision=TD-013-P",
		"implementation_owner=V1-104",
		supplyChainAuthorityParentLine(),
		"parent.BROKER_SUPERVISION.projection_sha256=" +
			"9ad8d6b9aa3a87a36e92fee0dd49c02b85464323284cccea8f93f636395fa479",
		"parent.CONTROL_SEAL_EVIDENCE.projection_sha256=" +
			"6c2177e91cf0b3cb79fad7f7bc5ae4f6df7b5d0d36a0fec9d4c69f02de97519e",
		"parent.RUNTIME_OBJECT_TRUST.projection_sha256=" +
			"d922e050b19b0400fc03592b3410312c67fe4971df665d0f6d89940ea9f2dc26",
		"parent.SECURITY_PRIVACY.projection_sha256=" +
			"0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d",
		"parent.SURFACE_HOST_CAPABILITY.projection_sha256=" +
			"c86cd74e081c2dbec27d2d3e6f2c5a0f2f1298105be6e0158e592e158b069623",
		"parent.TRUST_CREDENTIALS.projection_sha256=" +
			"dc8ec0a6aa6678b45f99d2d38d98bde0b57997137bab2d9bf26f8e6e78d3343e",
		"release_root=DETERMINISTIC_UNSIGNED_SUBJECT_GRAPH",
		"provenance=PORTABLE_IN_TOTO_SLSA_SUBJECT",
		"sbom=CANONICAL_SPDX",
		"signing=KEYLESS_SIGSTORE_GITHUB_OIDC_AFTER_A7_ONLY",
		"installer_trust=PINNED_OFFLINE_ROOT_INDEPENDENT_OF_CANDIDATE",
		"oci=ROOTLESS_REPRODUCIBLE_NO_SHELL_OR_PACKAGE_MANAGER",
		"licenses=MACHINE_CLOSED_POLICY_WITH_EXTERNAL_LEGAL_ROWS_TYPED",
		"toolchain=EXACT_VERSION_ACTION_IMAGE_AND_DIGEST_PINS",
		"retention=CREATE_ONLY_CONTENT_ADDRESSED_NONDESTRUCTIVE_ARCHIVE",
		"dirty_worktree=NONPROMOTABLE",
		"report_reuse=FORBIDDEN_AFTER_ANY_PARENT_OR_PRODUCER_CHANGE",
		"publication=A7_RC_OR_A7_FINAL_HUMAN_GO_NO_GO",
		"credentials=EXTERNAL_HUMAN_GATE",
		"legal_signature=EXTERNAL_HUMAN_GATE",
		"fallback=FORBIDDEN",
		"",
	}, "\n")
}

func supplyChainAuthorityParentLine() string {
	return "parent.BROKER_READINESS.projection_sha256=" +
		"d64e435509b924935f3420b72b92dc9d1b2c5f62eb67559b67eccfd4d7066d02"
}

func hashBytes(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
