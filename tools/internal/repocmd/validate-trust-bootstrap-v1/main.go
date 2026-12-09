package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/internal/trustbootstrap"
)

var contractSchemas = map[string]string{
	"cluster-trust-bootstrap.v1.schema.json":          "https://json-schema.org/draft/2020-12/schema",
	"privacy-trust-bootstrap.v1.schema.json":          "https://json-schema.org/draft/2020-12/schema",
	"node-tls-credential-bundle-physical-abi.v1.json": "tetra.security.node-tls-credential-bundle-physical-abi.v1",
	"trust-anchor-state-physical-abi.v1.json":         "tetra.security.trust-anchor-state-physical-abi.v1",
	"trust-bootstrap-profile.v1.json":                 "tetra.security.trust-bootstrap-profile.v1",
	"trust-locator-physical-abi.v1.json":              "tetra.security.trust-locator-physical-abi.v1",
}

var forbiddenSourceFragments = []string{
	"ed25519." + "PrivateKey",
	"ed25519." + "NewKeyFromSeed",
	"ed25519." + "GenerateKey",
	"crypto." + "Signer",
	"x509." + "ParsePKCS8PrivateKey",
	"x509." + "MarshalPKCS8PrivateKey",
	"x509." + "ParsePKCS1PrivateKey",
	"x509." + "MarshalPKCS1PrivateKey",
	"pem." + "Decode",
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("validate-trust-bootstrap-v1", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var contracts, fixtures, sourceScan string
	var forbidPrivateIdentifiers bool
	flags.StringVar(&contracts, "contracts", "", "security contracts directory")
	flags.StringVar(&fixtures, "fixtures", "", "fixture manifest directory")
	flags.StringVar(&sourceScan, "source-scan", "", "Go source directory")
	flags.BoolVar(&forbidPrivateIdentifiers, "forbid-go-private-key-identifiers-v1", false, "reject private-key APIs")
	if err := flags.Parse(arguments); err != nil || flags.NArg() != 0 {
		return errors.New("invalid command arguments")
	}
	if contracts != "" || fixtures != "" {
		if contracts == "" || fixtures == "" || sourceScan != "" || forbidPrivateIdentifiers {
			return errors.New("contracts and fixtures must be supplied together")
		}
		if err := validateContracts(contracts); err != nil {
			return err
		}
		if err := validateFixtures(fixtures); err != nil {
			return err
		}
		_, err := fmt.Fprintln(output, `{"schema":"tetra.security.trust-bootstrap-validation.v1","status":"PASS","contracts":6,"fixtures":4}`)
		return err
	}
	if sourceScan == "" || !forbidPrivateIdentifiers {
		return errors.New("source scan requires --source-scan and --forbid-go-private-key-identifiers-v1")
	}
	if err := validatePublicOnlyGoSource(sourceScan); err != nil {
		return err
	}
	_, err := fmt.Fprintln(output, `{"schema":"tetra.security.trust-bootstrap-source-scan.v1","status":"PASS","private_key_identifiers":0}`)
	return err
}

func validateContracts(directory string) error {
	names := make([]string, 0, len(contractSchemas))
	for name := range contractSchemas {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(directory, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		limits := strictjson.DefaultLimits()
		limits.MaxInputBytes = 64 << 10
		if err := strictjson.Validate(raw, limits); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		var object map[string]json.RawMessage
		if err := strictjson.DecodeExtensible(raw, &object, limits); err != nil {
			return err
		}
		var actual string
		if strings.HasSuffix(name, ".schema.json") {
			if err := strictjson.DecodeExtensible(
				object["$schema"],
				&actual,
				strictjson.DefaultLimits(),
			); err != nil {
				return fmt.Errorf("%s lacks $schema", name)
			}
		} else if err := strictjson.DecodeExtensible(
			object["schema"],
			&actual,
			strictjson.DefaultLimits(),
		); err != nil {
			return fmt.Errorf("%s lacks schema", name)
		}
		if actual != contractSchemas[name] {
			return fmt.Errorf("%s discriminator mismatch", name)
		}
	}
	return nil
}

func validateFixtures(directory string) error {
	manifestPath := filepath.Join(directory, "fixture-manifest.v1.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = 32 << 10
	if err := strictjson.Validate(raw, limits); err != nil {
		return err
	}
	var manifest struct {
		Schema   string `json:"schema"`
		Fixtures []struct {
			Path      string `json:"path"`
			RawBytes  int    `json:"raw_bytes"`
			JCSBytes  int    `json:"jcs_bytes"`
			RawSHA256 string `json:"raw_sha256"`
			JCSSHA256 string `json:"jcs_sha256"`
		} `json:"fixtures"`
		ValidationTime          uint64 `json:"validation_time"`
		FixtureCaseID           uint32 `json:"fixture_case_id"`
		PublicBundleDigest      string `json:"public_bundle_digest"`
		CredentialProfileSHA256 string `json:"credential_profile_sha256"`
		ContainsSecretMaterial  bool   `json:"contains_secret_material"`
	}
	if err := strictjson.Decode(raw, &manifest, limits); err != nil {
		return err
	}
	if manifest.Schema != "tetra.security.trust-bootstrap-fixture-manifest.v1" ||
		len(manifest.Fixtures) != 4 || manifest.ValidationTime != 1767268800 ||
		manifest.FixtureCaseID != 1 || manifest.ContainsSecretMaterial ||
		manifest.PublicBundleDigest != "f7a4b007186de791a02fb7e3417a4cadb78ab63607276f09b76bde3946809114" ||
		manifest.CredentialProfileSHA256 != "cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0" {
		return errors.New("fixture manifest profile mismatch")
	}
	root := filepath.Clean(filepath.Join(directory, "..", "..", "..", ".."))
	seen := make(map[string]struct{}, len(manifest.Fixtures))
	for _, fixture := range manifest.Fixtures {
		if filepath.IsAbs(fixture.Path) || strings.Contains(fixture.Path, "..") {
			return errors.New("fixture path escapes repository")
		}
		if _, found := seen[fixture.Path]; found {
			return errors.New("duplicate fixture manifest path")
		}
		seen[fixture.Path] = struct{}{}
		if _, err := trustbootstrap.LoadCanonicalFixtureFile(
			filepath.Join(root, fixture.Path),
			trustbootstrap.FixtureSpec{
				RawBytes: fixture.RawBytes, JCSBytes: fixture.JCSBytes,
				RawSHA: fixture.RawSHA256, JCSSHA: fixture.JCSSHA256,
			},
		); err != nil {
			return fmt.Errorf("%s: %w", fixture.Path, err)
		}
	}
	fixture, err := trustbootstrap.LoadPublicFixture(root)
	if err != nil {
		return err
	}
	return trustbootstrap.ValidateFrozenCertificateChain(
		fixture.RootCertificateDER,
		fixture.Projection.IntermediateDER,
		fixture.Projection.LeafDER,
		fixture.Projection.ClusterUUID,
		fixture.Projection.NodeID,
		fixture.Context.ValidationTime,
	)
}

func validatePublicOnlyGoSource(directory string) error {
	return filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
			strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, fragment := range forbiddenSourceFragments {
			if bytes.Contains(raw, []byte(fragment)) {
				return fmt.Errorf("%s contains forbidden Go key API %q", path, fragment)
			}
		}
		return nil
	})
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
