package remoteclosure

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var remoteFoundationDigestsV1 = map[string]string{
	CausalManifestSchemaPathV1: "96fc225b71be806da1f2e3968afd661035f780ad4d41bc99d1b1e094c1ecc03f",
	FixtureSchemaPathV1:        "f7768f10a18a52620ce8f60138633e305f84578a71fc96149afd5fb665230b9d",
	FixtureDocumentPathV1:      "b5ebf1d192dd1342995ab6f6bd0b9f262afc64d949a17b1f3dc826110c8d083e",
	OutcomeSchemaPathV1:        "fcdd21e85b145360505d92b91613ae7c65ef86442649e9461c46976599c6efdb",
}

func TestRemoteEntryContractFoundation(t *testing.T) {
	root := remoteFoundationRootV1(t)
	for relative, expected := range remoteFoundationDigestsV1 {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(raw)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", relative, actual, expected)
		}
	}

	snapshot, err := CaptureAuthoritySetV1(root, AuthorityPathsV1)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	document, err := VerifyFixtureContractV1(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	positiveRule, positiveFrontend, singleFault := 0, 0, 0
	faultAxes := make(map[string]struct{}, 144)
	for _, fixture := range document.Fixtures {
		switch fixture.Polarity {
		case "POSITIVE":
			if fixture.FaultAxis != "NONE" || fixture.Mutation.Operator != "NONE" ||
				fixture.ExpectedFailureClass != FailureNoneV1 ||
				len(fixture.CoverageObligations) != 1 {
				t.Fatalf("invalid positive fixture %s", fixture.FixtureID)
			}
			if fixture.ProgramCategory == "FRONTEND" {
				positiveFrontend++
			} else {
				positiveRule++
			}
		case "SINGLE_FAULT":
			singleFault++
			if fixture.FaultAxis == "NONE" || fixture.Mutation.Operator == "NONE" ||
				fixture.Mutation.JSONPointer == "" ||
				fixture.ExpectedFailureClass == FailureNoneV1 ||
				fixture.ExpectedFailureClass >= FailureInternalHarnessV1 ||
				len(fixture.CoverageObligations) != 1 ||
				fixture.CoverageObligations[0] != fixture.FaultAxis {
				t.Fatalf("invalid single-fault fixture %s", fixture.FixtureID)
			}
			if _, duplicate := faultAxes[fixture.FaultAxis]; duplicate {
				t.Fatalf("duplicate fault axis %s", fixture.FaultAxis)
			}
			faultAxes[fixture.FaultAxis] = struct{}{}
		default:
			t.Fatalf("invalid fixture polarity %q", fixture.Polarity)
		}
	}
	if len(document.Fixtures) != 357 || positiveRule != 145 ||
		positiveFrontend != 68 || singleFault != 144 || len(faultAxes) != 144 {
		t.Fatalf(
			"fixture closure = total:%d rule:%d frontend:%d faults:%d axes:%d",
			len(document.Fixtures),
			positiveRule,
			positiveFrontend,
			singleFault,
			len(faultAxes),
		)
	}
}

func TestRemoteEntryContractFoundationRejectsMutations(t *testing.T) {
	root := remoteFoundationRootV1(t)
	schemaRaw, err := os.ReadFile(filepath.Join(root, FixtureSchemaPathV1))
	if err != nil {
		t.Fatal(err)
	}
	documentRaw, err := os.ReadFile(filepath.Join(root, FixtureDocumentPathV1))
	if err != nil {
		t.Fatal(err)
	}

	mutations := map[string]func(map[string]any){
		"missing-positive": func(document map[string]any) {
			fixtures := document["fixtures"].([]any)
			document["fixtures"] = fixtures[1:]
		},
		"surplus-field": func(document map[string]any) {
			document["surplus"] = true
		},
		"schema-engine-version": func(document map[string]any) {
			engine := document["schema_engine"].(map[string]any)
			engine["version"] = "v6.0.3"
		},
		"limit-plus-one": func(document map[string]any) {
			limits := document["limits"].(map[string]any)
			limits["one_outcome_bytes"] = float64(FrozenLimitsV1.OneOutcomeBytes + 1)
		},
		"harness-as-semantic-failure": func(document map[string]any) {
			classes := document["failure_classes"].(map[string]any)
			classes["INTERNAL_HARNESS"] = float64(FailureResourceLimitV1)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			var document map[string]any
			if err := DecodeStrictJSONV1(documentRaw, &document); err != nil {
				t.Fatal(err)
			}
			mutate(document)
			mutated, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := CompileAndValidateFixtureDocumentV1(
				schemaRaw,
				mutated,
			); err == nil {
				t.Fatal("fixture mutation was accepted")
			}
		})
	}

	for name, raw := range map[string][]byte{
		"duplicate-key":  []byte(`{"a":1,"a":2}`),
		"trailing-token": []byte(`{"a":1}{"b":2}`),
		"utf8-bom":       append([]byte{0xef, 0xbb, 0xbf}, []byte(`{"a":1}`)...),
		"crlf":           []byte("{\r\n\"a\":1\r\n}"),
	} {
		t.Run(name, func(t *testing.T) {
			var value any
			if err := DecodeStrictJSONV1(raw, &value); err == nil {
				t.Fatal("invalid JSON framing was accepted")
			}
		})
	}

	causalRaw, err := os.ReadFile(filepath.Join(root, CausalManifestSchemaPathV1))
	if err != nil {
		t.Fatal(err)
	}
	var causal map[string]any
	if err := DecodeStrictJSONV1(causalRaw, &causal); err != nil {
		t.Fatal(err)
	}
	causal["$ref"] = "https://example.invalid/remote-schema"
	mutatedCausal, err := json.Marshal(causal)
	if err != nil {
		t.Fatal(err)
	}
	if err := CompileRetainedSchemaV1(mutatedCausal, "urn:mutated"); err == nil {
		t.Fatal("network schema reference was accepted")
	}

	fixtureDigest := sha256.Sum256([]byte("fixture"))
	environmentDigest := sha256.Sum256([]byte("environment"))
	harnessOutcome := OutcomeV1{
		Status:            OutcomeRejectV1,
		Kind:              OutcomeRuleV1,
		FailureClass:      FailureInternalHarnessV1,
		FixtureDigest:     fixtureDigest,
		EnvironmentDigest: environmentDigest,
	}
	if _, err := harnessOutcome.MarshalBinary(); err == nil {
		t.Fatal("internal harness failure was accepted as a semantic outcome")
	}
}

func remoteFoundationRootV1(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}
