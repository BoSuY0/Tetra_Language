package seccompc

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveManifestRoleBytesUsesExactProvidedELF(t *testing.T) {
	_, templateRaw, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	schemaRaw := readSeccompRuntimeFixture(t,
		"..", "..", "..", "docs", "contracts", "release",
		"seccomp-policy-template.v3.schema.json",
	)
	bundle, err := Compile(templateRaw, CompileOptions{SchemaSHA256: sha256.Sum256(schemaRaw)})
	if err != nil {
		t.Fatal(err)
	}
	template, _, err := ParseTemplate(templateRaw)
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw := readSeccompRuntimeFixture(t,
		"..", "..", "..", "docs", "contracts", "release",
		"control-seal-seccomp-callsite-manifest.v1.json",
	)
	manifest, _, err := ParseCallsiteManifest(manifestRaw)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.CompilerProjectionSHA256 != hex.EncodeToString(bundle.ProjectionSHA256[:]) {
		t.Fatal("production callsite manifest does not bind the current compiler projection")
	}
	elfRaw := readSeccompRuntimeFixture(t,
		"..", "..", "scriptstest", "release_v10", "testdata",
		"control_seal_v3_runtime", "control-seal-callsites.elf",
	)

	for _, role := range manifest.Roles {
		role.ELFOwner.Path = "/forbidden/runtime/path-must-not-be-opened"
		policy, err := ResolveManifestRoleBytes(template, bundle, role, elfRaw)
		if err != nil {
			t.Fatalf("resolve %s: %v", role.Role, err)
		}
		if err := ValidateResolvedPolicy(policy, template, bundle); err != nil {
			t.Fatalf("validate %s: %v", role.Role, err)
		}
		if policy.Role != map[string]string{
			"candidate":  "CANDIDATE",
			"worker":     "WORKER",
			"controller": "CONTROLLER",
		}[role.Role] {
			t.Fatalf("resolved role = %q for %q", policy.Role, role.Role)
		}
	}
}

func TestResolveManifestRoleBytesRejectsELFAndCallsiteSubstitution(t *testing.T) {
	_, templateRaw, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	schemaRaw := readSeccompRuntimeFixture(t,
		"..", "..", "..", "docs", "contracts", "release",
		"seccomp-policy-template.v3.schema.json",
	)
	bundle, err := Compile(templateRaw, CompileOptions{SchemaSHA256: sha256.Sum256(schemaRaw)})
	if err != nil {
		t.Fatal(err)
	}
	template, _, err := ParseTemplate(templateRaw)
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw := readSeccompRuntimeFixture(t,
		"..", "..", "..", "docs", "contracts", "release",
		"control-seal-seccomp-callsite-manifest.v1.json",
	)
	manifest, _, err := ParseCallsiteManifest(manifestRaw)
	if err != nil {
		t.Fatal(err)
	}
	elfRaw := readSeccompRuntimeFixture(t,
		"..", "..", "scriptstest", "release_v10", "testdata",
		"control_seal_v3_runtime", "control-seal-callsites.elf",
	)

	wrongELF := append([]byte(nil), elfRaw...)
	wrongELF[len(wrongELF)-1] ^= 1
	if _, err := ResolveManifestRoleBytes(template, bundle, manifest.Roles[0], wrongELF); err == nil {
		t.Fatal("resolver accepted substituted ELF bytes")
	}

	wrongRole := manifest.Roles[0]
	wrongRole.Callsites = append([]ManifestCallsite(nil), wrongRole.Callsites...)
	wrongRole.Callsites[0].SyscallOffset = "0000000f"
	if _, err := ResolveManifestRoleBytes(template, bundle, wrongRole, elfRaw); err == nil {
		t.Fatal("resolver accepted a substituted callsite offset")
	}
}

func readSeccompRuntimeFixture(t *testing.T, parts ...string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
