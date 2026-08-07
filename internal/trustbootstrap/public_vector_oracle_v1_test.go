package trustbootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestPublicVectorValidatesFrozenFixture(t *testing.T) {
	fixture, err := LoadPublicFixture(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if fixture.PublicBundleDigest != "f7a4b007186de791a02fb7e3417a4cadb78ab63607276f09b76bde3946809114" {
		t.Fatalf("public digest = %s", fixture.PublicBundleDigest)
	}
	if fixture.CertificateVerifyMessageBytes != 130 {
		t.Fatalf("CertificateVerify bytes = %d", fixture.CertificateVerifyMessageBytes)
	}
}

func TestPublicVectorRejectsReadableBytesAndMutations(t *testing.T) {
	path := filepath.Join(
		repositoryRoot(t),
		"docs/contracts/security/node-tls-credential-public-vector.v1.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCanonicalPublicProjection(raw); err == nil {
		t.Fatal("readable non-JCS projection was accepted by strict product parser")
	}
	canonical, err := LoadCanonicalFixtureFile(path, FrozenProjectionFixture)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func([]byte) []byte{
		"bom": func(value []byte) []byte {
			return append([]byte{0xef, 0xbb, 0xbf}, value...)
		},
		"carriage-return": func(value []byte) []byte {
			return append(append([]byte(nil), value...), '\r')
		},
		"wrong-magic": func(value []byte) []byte {
			return []byte(replaceOnce(string(value), `"T4TLSP01"`, `"T4TLSC01"`))
		},
		"seed-field": func(value []byte) []byte {
			return []byte(replaceOnce(string(value), `{"authority_epoch"`, `{"credential_seed":"00","authority_epoch"`))
		},
		"proof": func(value []byte) []byte {
			return []byte(replaceOnce(string(value), `"proof_of_possession_ed25519_base64":"8`, `"proof_of_possession_ed25519_base64":"9`))
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseCanonicalPublicProjection(mutate(canonical)); err == nil {
				t.Fatal("mutated projection was accepted")
			}
		})
	}
}

func replaceOnce(value, old, replacement string) string {
	if value == "" || old == "" {
		return value
	}
	for index := 0; index+len(old) <= len(value); index++ {
		if value[index:index+len(old)] == old {
			return value[:index] + replacement + value[index+len(old):]
		}
	}
	return value
}
