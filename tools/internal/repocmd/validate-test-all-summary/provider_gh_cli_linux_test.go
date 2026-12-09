//go:build linux

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func githubCLIFixture(t *testing.T) (
	githubCLIAttestationPolicy, []byte, githubCLIObject, githubCLIObject,
) {
	t.Helper()
	start := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	policy := githubCLIAttestationPolicy{
		githubWitnessPolicy: githubWitnessPolicy{
			SourceRepositoryURI: "https://github.com/test-project/test-repo",
			SourceRef:           "refs/heads/main", SourceSHA: strings.Repeat("a", 40),
			SignerWorkflowURI: "https://github.com/test-observer/observer/.github/workflows/sign.yml@" +
				strings.Repeat("b", 40),
			SignerWorkflowSHA: strings.Repeat("b", 40),
		},
		SourceWorkflowURI: "https://github.com/test-project/test-repo/.github/workflows/test.yml@" +
			"refs/heads/main",
		SourceWorkflowSHA: strings.Repeat("c", 40),
		RepositoryID:      9007199254740999, RunID: 7, RunAttempt: 3,
		StartMS: start.UnixMilli(), CutoffMS: start.Add(time.Minute).UnixMilli(),
	}
	witness := []byte("synthetic witness bytes\n")
	bundle := githubCLIObject{
		"mediaType":            githubCLIBundleMediaType,
		"verificationMaterial": map[string]any{"certificate": map[string]any{"rawBytes": "AA=="}},
		"dsseEnvelope": map[string]any{"payloadType": "application/vnd.in-toto+json",
			"payload": "AA==", "signatures": []any{map[string]any{"sig": "AA=="}}},
	}
	result := githubCLIObject{
		"attestation": map[string]any{
			"bundle_url": "", "initiator": "", "bundle": map[string]any(bundle),
		},
		"verificationResult": map[string]any{
			"mediaType": githubCLIResultMediaType,
			"signature": map[string]any{"certificate": map[string]any{
				"issuer":                     githubWitnessIssuer,
				"certificateIssuer":          "CN=fixture CA",
				"sourceRepositoryIdentifier": "9007199254740999",
				"sourceRepositoryURI":        policy.SourceRepositoryURI,
				"sourceRepositoryRef":        policy.SourceRef,
				"sourceRepositoryDigest":     policy.SourceSHA,
				"buildConfigURI":             policy.SourceWorkflowURI,
				"buildConfigDigest":          policy.SourceWorkflowSHA,
				"subjectAlternativeName":     policy.SignerWorkflowURI,
				"buildSignerURI":             policy.SignerWorkflowURI,
				"buildSignerDigest":          policy.SignerWorkflowSHA,
				"runInvocationURI":           policy.SourceRepositoryURI + "/actions/runs/7/attempts/3",
			}},
			"statement": map[string]any{
				"_type": "https://in-toto.io/Statement/v1", "predicateType": githubWitnessPredicate,
				"subject": []any{map[string]any{
					"name": "witness", "digest": map[string]any{"sha256": providerWitnessDigest(witness)},
				}},
				"predicate": map[string]any{"runInvocationURI": "not-authority", "jobID": "not-authority"},
			},
			"verifiedTimestamps": []any{
				map[string]any{"type": "Tlog", "uri": "https://tlog.example.test",
					"timestamp": start.Add(12 * time.Second).Format(time.RFC3339)},
				map[string]any{"type": "TimestampAuthority", "uri": "https://tsa.example.test",
					"timestamp": start.Add(9 * time.Second).Format(time.RFC3339)},
			},
		},
	}
	return policy, witness, bundle, result
}

func githubCLIFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGitHubCLIVerifiedResultRequiresSignedFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(githubCLIObject)
	}{
		{"valid wire only", nil},
		{"foreign digest", func(doc githubCLIObject) {
			doc.object("statement")["subject"] = []any{map[string]any{
				"digest": map[string]any{"sha256": strings.Repeat("f", 64)},
			}}
		}},
		{"ambiguous subject", func(doc githubCLIObject) {
			doc.object("statement")["subject"] = []any{nil, nil}
		}},
		{"wrong predicate", func(doc githubCLIObject) {
			doc.object("statement")["predicateType"] = "https://slsa.dev/provenance/v0.2"
		}},
		{"key-only signature", func(doc githubCLIObject) {
			doc.object("signature")["publicKeyId"] = "AA=="
		}},
		{"no verified time", func(doc githubCLIObject) {
			delete(doc, "verifiedTimestamps")
			doc.object("statement").object("predicate")["timestamp"] = "2026-01-02T03:04:09Z"
		}},
		{"wrong timestamp type", func(doc githubCLIObject) {
			entry := doc["verifiedTimestamps"].([]any)[0].(map[string]any)
			entry["type"] = "certificateNotBefore"
		}},
		{"late observer", func(doc githubCLIObject) {
			entry := doc["verifiedTimestamps"].([]any)[0].(map[string]any)
			entry["timestamp"] = "2026-01-02T03:05:00.000000001Z"
		}},
		{"stale observer", func(doc githubCLIObject) {
			entry := doc["verifiedTimestamps"].([]any)[0].(map[string]any)
			entry["timestamp"] = "2026-01-02T03:03:59Z"
		}},
		{"old result schema", func(doc githubCLIObject) { doc["mediaType"] = "new-result-type" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy, subject, bundle, row := githubCLIFixture(t)
			if tc.change != nil {
				tc.change(row.object("verificationResult"))
			}
			got, err := normalizeGitHubCLIResult(githubCLIFixtureJSON(t, []any{row}), bundle,
				policy, providerWitnessDigest(subject))
			if tc.change != nil {
				if err == nil || got != (githubWitnessCertificate{}) {
					t.Fatalf("unqualified output normalized: %+v, %v", got, err)
				}
				return
			}
			if err != nil || got.SourceRepositoryID != policy.RepositoryID ||
				got.SubjectSHA256 != providerWitnessDigest(subject) ||
				got.VerifiedAtMS != policy.StartMS+9000 ||
				got.InvocationURI != policy.SourceRepositoryURI+"/actions/runs/7/attempts/3" {
				t.Fatalf("wrong verified-output normalization: %+v, %v", got, err)
			}
		})
	}
	for _, field := range []string{
		"issuer", "sourceRepositoryURI", "sourceRepositoryIdentifier", "sourceRepositoryRef",
		"sourceRepositoryDigest", "buildConfigURI", "buildConfigDigest", "subjectAlternativeName",
		"buildSignerURI", "buildSignerDigest", "runInvocationURI",
	} {
		t.Run("missing or mismatched "+field, func(t *testing.T) {
			policy, subject, bundle, row := githubCLIFixture(t)
			result := row.object("verificationResult")
			cert := result.object("signature").object("certificate")
			predicate := result.object("statement").object("predicate")
			predicate[field] = cert[field]
			cert[field] = "foreign"
			for _, wrong := range []any{"foreign", nil} {
				cert[field] = wrong
				raw := githubCLIFixtureJSON(t, []any{row})
				if got, err := normalizeGitHubCLIResult(raw, bundle, policy,
					providerWitnessDigest(subject)); err == nil || got != (githubWitnessCertificate{}) {
					t.Fatalf("accepted substituted %s: %+v, %v", field, got, err)
				}
			}
		})
	}
}

func TestGitHubCLIRejectsAmbiguousResultAndBundle(t *testing.T) {
	policy, subject, bundle, row := githubCLIFixture(t)
	valid := githubCLIFixtureJSON(t, []any{row})
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"empty", []byte("[]")},
		{"multiple verified results", githubCLIFixtureJSON(t, []any{row, row})},
		{"trailing", append(bytes.Clone(valid), []byte(" []")...)},
		{"duplicate", bytes.Replace(valid, []byte(`"issuer":`), []byte(`"issuer":"other","issuer":`), 1)},
		{"case alias", bytes.Replace(valid, []byte(`"runInvocationURI":`),
			[]byte(`"RunInvocationURI":`), 1)},
		{"foreign echoed bundle", bytes.Replace(valid, []byte(`"payload":"AA=="`),
			[]byte(`"payload":"AQ=="`), 1)},
		{"truncated", valid[:len(valid)-1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := normalizeGitHubCLIResult(tc.raw, bundle, policy,
				providerWitnessDigest(subject)); err == nil || got != (githubWitnessCertificate{}) {
				t.Fatalf("ambiguous output normalized: %+v, %v", got, err)
			}
		})
	}
}

func TestGitHubCLIOfflineTransportUsesPinnedInputsAndExactFlags(t *testing.T) {
	policy, subject, bundle, row := githubCLIFixture(t)
	bundleBytes := append(githubCLIFixtureJSON(t, bundle), '\n')
	trust := []byte(fmt.Sprintf("{\"mediaType\":%q}\n", githubCLIRootMediaType))
	output := githubCLIFixtureJSON(t, []any{row})
	want := []string{
		"attestation", "verify", "./witness", "--hostname=github.com", "--format=json",
		"--digest-alg=sha256", "--bundle=bundle.json", "--custom-trusted-root=trusted_root.jsonl",
		"--repo=test-project/test-repo", "--cert-oidc-issuer=https://token.actions.githubusercontent.com",
		"--predicate-type=https://slsa.dev/provenance/v1", "--source-ref=refs/heads/main",
		"--source-digest=" + strings.Repeat("a", 40),
		"--signer-workflow=github.com/test-observer/observer/.github/workflows/sign.yml@" +
			strings.Repeat("b", 40),
		"--signer-digest=" + strings.Repeat("b", 40),
	}
	scratch := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	fixtures := t.TempDir()
	for name, raw := range map[string][]byte{"witness": subject, "bundle.json": bundleBytes,
		"trusted_root.jsonl": trust, "fake-result.json": output} {
		if err := os.WriteFile(filepath.Join(fixtures, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	shellQuote := func(value string) string {
		return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
	}
	version := "gh version 2.102.1 (2026-10-21)\nhttps://github.com/cli/cli/releases/tag/v2.102.1\n"
	var checks strings.Builder
	fmt.Fprintf(&checks, "test \"$#\" -eq %d\n", len(want))
	for _, arg := range want {
		fmt.Fprintf(&checks, "test \"$1\" = %s\nshift\n", shellQuote(arg))
	}
	for _, name := range []string{"witness", "bundle.json", "trusted_root.jsonl"} {
		fmt.Fprintf(&checks, "/usr/bin/cmp -s %s %s\n", name,
			shellQuote(filepath.Join(fixtures, name)))
	}
	for _, tc := range []struct {
		name, banner, after, wantError string
		change                         func(*githubCLIAttestationVerifier)
	}{
		{"exact transport, synthetic wire", version, "", "", nil},
		{"wrong pinned binary", version, "", "independent pin", func(v *githubCLIAttestationVerifier) {
			v.ExecutableSHA256 = strings.Repeat("0", 64)
		}},
		{"wrong pinned trust configuration", version, "", "independent pin",
			func(v *githubCLIAttestationVerifier) { v.TrustedRootSHA256 = strings.Repeat("0", 64) }},
		{"unterminated root line", version, "", "independent pin", func(v *githubCLIAttestationVerifier) {
			v.TrustedRoot = bytes.TrimSuffix(v.TrustedRoot, []byte("\n"))
			v.TrustedRootSHA256 = providerWitnessDigest(v.TrustedRoot)
		}},
		{"wrong CLI version", strings.ReplaceAll(version, "2.102.1", "2.102.10"), "",
			"unsupported independently pinned GitHub CLI version", nil},
		{"nonzero with JSON", version, "exit 7\n", "offline GitHub attestation verification failed", nil},
		{"overlong stdout", version, "/usr/bin/head -c 16777217 /dev/zero\n",
			"offline GitHub attestation verification failed", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := "#!/bin/sh\nset -eu\n" +
				"test \"$PWD\" = \"$HOME\" && test \"$PWD\" = \"$GH_CONFIG_DIR\"\n" +
				"test -z \"${GH_TOKEN+x}${GITHUB_TOKEN+x}${GH_HOST+x}\"\n" +
				"if test \"$1\" = --version; then printf %s " + shellQuote(tc.banner) +
				"; exit 0; fi\n" +
				checks.String() + "/usr/bin/cat " +
				shellQuote(filepath.Join(fixtures, "fake-result.json")) + "\n" + tc.after
			v := githubCLIAttestationVerifier{
				Scratch: scratch, Executable: []byte(script), TrustedRoot: trust,
				ExecutableSHA256:  providerWitnessDigest([]byte(script)),
				TrustedRootSHA256: providerWitnessDigest(trust),
			}
			if tc.change != nil {
				tc.change(&v)
			}
			if _, ok := any(v).(githubWitnessVerifier); ok {
				t.Fatal("attestation transport must not substitute for independent job custody")
			}
			got, err := v.verifyAttestation(t.Context(), policy, subject, bundleBytes)
			if tc.wantError == "" {
				if err != nil || got.SubjectSHA256 != providerWitnessDigest(subject) {
					t.Fatalf("stub did not exercise documented transport: %+v, %v", got, err)
				}
				multiple := append(bytes.Clone(bundleBytes), bundleBytes...)
				if _, err := v.verifyAttestation(t.Context(), policy, subject, multiple); err == nil {
					t.Fatal("multiple input bundles were accepted")
				}
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				if _, err := v.verifyAttestation(ctx, policy, subject, bundleBytes); err == nil {
					t.Fatal("cancelled verifier returned verified output")
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) ||
				got != (githubWitnessCertificate{}) {
				t.Fatalf("unqualified transport returned verified output: %+v, %v", got, err)
			}
			entries, err := os.ReadDir(scratch)
			if err != nil || len(entries) != 0 {
				t.Fatalf("staged verifier inputs not removed: %v, %v", entries, err)
			}
		})
	}
}
