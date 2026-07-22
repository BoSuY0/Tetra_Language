package nativebootstrapverify

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func fixtureDigest(value any) string {
	sum := sha256.Sum256(fixtureCanonicalNoTest(value))
	return hex.EncodeToString(sum[:])
}

func fixtureCanonicalNoTest(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}

func fixtureIdentity(domain string, value map[string]any, key string) string {
	body := make(map[string]any, len(value)-1)
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	payload := fixtureCanonicalNoTest(body)
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(domain))
	_, _ = hasher.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	_, _ = hasher.Write(size[:])
	_, _ = hasher.Write(payload)
	return hex.EncodeToString(hasher.Sum(nil))
}

func fixtureOrdered(domain string, rows any) string {
	payload := fixtureCanonicalNoTest(rows)
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(domain))
	_, _ = hasher.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	_, _ = hasher.Write(size[:])
	_, _ = hasher.Write(payload)
	return hex.EncodeToString(hasher.Sum(nil))
}

func identified(domain string, value map[string]any, key string) map[string]any {
	value[key] = fixtureIdentity(domain, value, key)
	return value
}

type pairFixture struct {
	intelReceipt []byte
	amdReceipt   []byte
	recipe       []byte
	intelRoot    *os.File
	amdRoot      *os.File
}

func newPairFixture(t *testing.T) pairFixture {
	t.Helper()
	payload := []byte("authenticated-source\n")
	payloadSHA := sha256.Sum256(payload)
	digest := hex.EncodeToString(payloadSHA[:])
	auth := identified("tetra.release.authentication-object.v1", map[string]any{
		"ordinal": 0, "object_id": "AUTH-SIGSTORE-ROOT", "kind": "TRUST_ROOT",
		"origin": "https://example.invalid", "path": "/root.json", "bytes": len(payload),
		"sha256": digest, "authority_role": "SIGSTORE_ROOT_AUTHORITY",
		"signer_fingerprint": "", "verification_profile": "SIGSTORE_V1",
	}, "row_id")
	row := identified("tetra.release.native-bootstrap-source-row.v2", map[string]any{
		"ordinal": 0, "source_id": "SRC-ONE", "kind": "ARCHIVE", "project": "fixture",
		"version": "1", "filename": "source.tar", "initial_origin": "https://example.invalid",
		"initial_path": "/source.tar", "redirect_count": 0, "redirects": []any{},
		"terminal_host": "example.invalid", "terminal_path": "/source.tar",
		"expected_size": len(payload), "sha256": digest,
		"authentication_mode": "SIGSTORE_BUNDLE_V1", "authentication_object_count": 1,
		"authentication_objects": []any{auth}, "index_origin": "", "index_path": "",
		"selected_row_size": nil, "selected_row_sha256": nil, "vcs_repository": "",
		"vcs_ref": "", "tag_object": "", "peeled_commit": "", "tree": "",
		"verification_level": "AUDIT_BYTES_VERIFIED", "direct_consumer_count": 1,
		"direct_consumers": []any{"V1-000H"}, "invalidation_descendant_count": 1,
		"invalidation_descendants": []any{"V1-000H"},
	}, "row_id")
	lockRows := []any{row}
	lock := identified("tetra.release.native-bootstrap-source-lock.v2", map[string]any{
		"schema":         "https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json",
		"schema_version": 2, "decision_id": decisionID, "generation": 1,
		"row_count": 1, "rows": lockRows,
		"ordered_rows_sha256":  fixtureOrdered("tetra.release.native-bootstrap-source-lock.v2.ordered-rows", lockRows),
		"historical_row_count": 0, "historical_rows": []any{},
		"historical_rows_sha256": fixtureOrdered("tetra.release.native-bootstrap-source-lock.v2.historical-rows", []any{}),
		"limits":                 map[string]any{}, "nonclaims": map[string]any{},
	}, "lock_id")
	rules := []any{}
	for ordinal, kind := range []string{
		"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1",
		"LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1",
		"NORMALIZED_GIT_ARCHIVE_V1",
	} {
		rules = append(rules, identified("tetra.release.source-derivation-rule.v1", map[string]any{
			"ordinal": ordinal, "kind": kind, "root_source_id_count": 1,
			"root_source_ids": []any{"SRC-ONE"}, "parameter_count": 1,
			"parameters": []any{"fixture=true"}, "maximum_output_rows": 1,
			"direct_consumer_count": 1, "direct_consumers": []any{"V1-000H"},
			"invalidation_descendant_count": 1, "invalidation_descendants": []any{"V1-000H"},
		}, "row_id"))
	}
	plan := identified("tetra.release.native-bootstrap-acquisition-plan.v1", map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/native-bootstrap-acquisition-plan.v1.schema.json",
		"decision_id": decisionID, "generation": 1, "literal_row_count": 1,
		"literal_rows":                lockRows,
		"ordered_literal_rows_sha256": fixtureOrdered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", lockRows),
		"derivation_rule_count":       3, "derivation_rules": rules,
		"ordered_derivation_rules_sha256": fixtureOrdered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", rules),
		"limits":                          map[string]any{}, "nonclaims": map[string]any{},
	}, "plan_id")
	registryRows := make([]any, 15)
	for ordinal := range registryRows {
		executableID := "fixture-command"
		if ordinal == 14 {
			executableID = "verify-native-bootstrap-capture"
		}
		registryRows[ordinal] = identified("tetra.release.native-command-source-row.v1", map[string]any{
			"ordinal": ordinal, "executable_id": executableID,
		}, "row_id")
	}
	registry := identified("tetra.release.native-command-source-registry.v1", map[string]any{
		"decision_id": decisionID, "row_count": 15, "rows": registryRows,
	}, "registry_id")
	recipe := identified("tetra.release.native-bootstrap-recipe.v3", map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v3.schema.json",
		"decision_id": decisionID, "generation": 1, "command_registry": registry,
		"acquisition_plan": plan, "patch_set": map[string]any{}, "deterministic_environment": "fixture",
		"phase_c": []any{}, "phase_p": []any{}, "rust_chain": "fixture", "go_chain": []any{},
		"command_row_count": 0, "command_rows": []any{}, "test_row_count": 0, "test_rows": []any{},
		"lane_row_count": 0, "lane_rows": []any{}, "limits": map[string]any{}, "nonclaims": map[string]any{},
	}, "recipe_id")
	recipeRaw := fixtureCanonical(t, recipe)

	makeSite := func(site string) ([]byte, *os.File) {
		root := t.TempDir()
		objectPath := filepath.Join(root, "sha256", digest[:2], digest)
		if err := os.MkdirAll(filepath.Dir(objectPath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(objectPath, payload, 0o600); err != nil {
			t.Fatal(err)
		}
		binding := identified("tetra.release.object-binding.v1", map[string]any{
			"object_kind": "SOURCE_ARCHIVE", "schema": "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json",
			"object_id": digest, "path": "sha256/" + digest[:2] + "/" + digest,
			"bytes": len(payload), "sha256": digest, "rust_signature": auth,
		}, "binding_id")
		objects := []any{binding}
		cas := identified("tetra.release.source-cas.v1", map[string]any{
			"schema": "https://tetra-lang.org/schemas/release/source-cas.v1.schema.json", "site": site,
			"object_count": 1, "objects": objects,
			"ordered_objects_sha256": fixtureOrdered("tetra.release.source-cas.v1.ordered-rows", objects),
			"limits":                 map[string]any{}, "nonclaims": map[string]any{},
		}, "cas_id")
		casRaw := fixtureCanonical(t, cas)
		if err := os.WriteFile(filepath.Join(root, "source-cas.v1.json"), casRaw, 0o600); err != nil {
			t.Fatal(err)
		}
		casBinding := identified("tetra.release.object-binding.v1", map[string]any{
			"object_kind": "SOURCE_CAS", "schema": "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json",
			"object_id": cas["cas_id"], "path": "source-cas.v1.json", "bytes": len(casRaw),
			"sha256": fixtureDigest(cas), "rust_signature": auth,
		}, "binding_id")
		captureRow := identified("tetra.release.capture-source-row.v1", map[string]any{
			"ordinal": 0, "source_lock_row": row, "object_binding": binding,
			"authentication_result": "PASS", "extraction_manifest": nil,
			"verification_level": "AUDIT_BYTES_VERIFIED",
		}, "row_id")
		transport := identified("tetra.release.transport-observation-row.v1", map[string]any{
			"ordinal": 0, "source_id": "SRC-ONE", "attempt": 1,
			"dns_name": "example.invalid", "cname_count": 0, "cnames": []any{},
			"answer_count": 1, "answers": []any{"192.0.2.1"}, "selected_address": "192.0.2.1",
			"peer_address": "192.0.2.1", "tls_version": "TLS1.3",
			"tls_peer_spki_sha256": fixtureDigest(site + "-spki"), "http_status": 200,
			"redirect_ordinal": 0, "received_bytes": len(payload), "received_sha256": digest,
		}, "row_id")
		digestRow := identified("tetra.release.source-digest-row.v1", map[string]any{
			"ordinal": 0, "role": "SOURCE_OBJECT", "path": binding["path"],
			"bytes": len(payload), "sha256": digest, "object_id": digest,
		}, "row_id")
		digestRows := []any{digestRow}
		digestSet := identified("tetra.release.source-digest-set.v1", map[string]any{
			"schema":      "https://tetra-lang.org/schemas/release/source-digest-set.v1.schema.json",
			"decision_id": decisionID, "rust_signature": auth, "row_count": 1, "rows": digestRows,
			"ordered_rows_sha256": fixtureOrdered("tetra.release.source-digest-set.v1.ordered-rows", digestRows),
		}, "set_id")
		receipt := identified("tetra.release.capture-receipt.v2", map[string]any{
			"schema":      "https://tetra-lang.org/schemas/release/capture-receipt.v2.schema.json",
			"decision_id": decisionID, "site": site, "generation": 1, "recipe": recipe,
			"command_registry": recipe["command_registry"], "source_row_count": 1,
			"source_rows": []any{captureRow}, "transport_row_count": 1, "transport_rows": []any{transport},
			"response_set_id": fixtureDigest(site + "-response"), "cas_root": casBinding,
			"candidate_source_lock": lock, "rust_signature": auth, "source_digest_set": digestSet,
			"result": "PASS", "failure": nil, "limits": map[string]any{}, "nonclaims": map[string]any{},
		}, "receipt_id")
		rootFD, err := os.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = rootFD.Close() })
		return fixtureCanonical(t, receipt), rootFD
	}
	intel, intelRoot := makeSite("HOST_I")
	amd, amdRoot := makeSite("HOST_A")
	return pairFixture{intelReceipt: intel, amdReceipt: amd, recipe: recipeRaw, intelRoot: intelRoot, amdRoot: amdRoot}
}

func TestVerifyAuthenticatesEqualDisjointCandidates(t *testing.T) {
	fixture := newPairFixture(t)
	outputs, err := Verify(Inputs{
		IntelReceipt: fixture.intelReceipt, AMDReceipt: fixture.amdReceipt,
		Recipe: fixture.recipe, IntelCASFD: int(fixture.intelRoot.Fd()), AMDCASFD: int(fixture.amdRoot.Fd()),
	})
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]any
	if err := json.Unmarshal(outputs.SourceLock, &lock); err != nil {
		t.Fatal(err)
	}
	rows := lock["rows"].([]any)
	if rows[0].(map[string]any)["verification_level"] != "V1_000A_AUTHENTICATED" {
		t.Fatalf("final row was not authenticated: %#v", rows[0])
	}
	for name, raw := range map[string][]byte{
		"lock": outputs.SourceLock, "matrix": outputs.AuthenticationMatrix,
		"trusted-root": outputs.TrustedRoot, "receipt": outputs.Receipt,
	} {
		if len(raw) == 0 || raw[len(raw)-1] == '\n' {
			t.Fatalf("%s is empty or noncanonical", name)
		}
	}
}

func TestVerifyRejectsAliasedSitesAndCandidateMutation(t *testing.T) {
	fixture := newPairFixture(t)
	var amd map[string]any
	if err := json.Unmarshal(fixture.amdReceipt, &amd); err != nil {
		t.Fatal(err)
	}
	amd["site"] = "HOST_I"
	amd["receipt_id"] = fixtureIdentity("tetra.release.capture-receipt.v2", amd, "receipt_id")
	_, err := Verify(Inputs{
		IntelReceipt: fixture.intelReceipt, AMDReceipt: fixtureCanonical(t, amd), Recipe: fixture.recipe,
		IntelCASFD: int(fixture.intelRoot.Fd()), AMDCASFD: int(fixture.amdRoot.Fd()),
	})
	if err == nil || !strings.Contains(err.Error(), "CAPTURE_SITE_IDENTITY_MISMATCH") {
		t.Fatalf("site alias error = %v", err)
	}

	fixture = newPairFixture(t)
	if err := json.Unmarshal(fixture.amdReceipt, &amd); err != nil {
		t.Fatal(err)
	}
	lock := amd["candidate_source_lock"].(map[string]any)
	lock["generation"] = float64(2)
	lock["lock_id"] = fixtureIdentity("tetra.release.native-bootstrap-source-lock.v2", lock, "lock_id")
	amd["receipt_id"] = fixtureIdentity("tetra.release.capture-receipt.v2", amd, "receipt_id")
	_, err = Verify(Inputs{
		IntelReceipt: fixture.intelReceipt, AMDReceipt: fixtureCanonical(t, amd), Recipe: fixture.recipe,
		IntelCASFD: int(fixture.intelRoot.Fd()), AMDCASFD: int(fixture.amdRoot.Fd()),
	})
	if err == nil || !strings.Contains(err.Error(), "CAPTURE_PLAN_EXPANSION_MISMATCH") {
		t.Fatalf("candidate mutation error = %v", err)
	}
}

func TestVerifyRejectsTamperedDescriptorRelativeCAS(t *testing.T) {
	fixture := newPairFixture(t)
	var intel map[string]any
	if err := json.Unmarshal(fixture.intelReceipt, &intel); err != nil {
		t.Fatal(err)
	}
	binding := intel["source_rows"].([]any)[0].(map[string]any)["object_binding"].(map[string]any)
	rootPath := fixture.intelRoot.Name()
	if err := os.WriteFile(filepath.Join(rootPath, binding["path"].(string)), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Verify(Inputs{
		IntelReceipt: fixture.intelReceipt, AMDReceipt: fixture.amdReceipt, Recipe: fixture.recipe,
		IntelCASFD: int(fixture.intelRoot.Fd()), AMDCASFD: int(fixture.amdRoot.Fd()),
	})
	if err == nil || !strings.Contains(err.Error(), "CAPTURE_CAS_MISMATCH") {
		t.Fatalf("CAS mutation error = %v", err)
	}
}
