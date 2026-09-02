package nativebootstrapverify

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestValidateRecipeAcceptsActiveV62Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v48.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	recipe, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !authority.active || authority.decisionID != activeDecisionID {
		t.Fatalf("authority = %#v", authority)
	}
	if integerValue(recipe, "command_row_count") != 33 {
		t.Fatal("active executable topology cardinality differs")
	}
}

func TestValidateRecipeAcceptsHistoricalV27Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v13.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v27DecisionID || authority.executableVersion != 13 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestValidateRecipeAcceptsHistoricalV28ThroughV61Topologies(t *testing.T) {
	for _, fixture := range []struct {
		version, decision string
		executableVersion uint8
	}{
		{"14", v28DecisionID, 14},
		{"15", v29DecisionID, 15},
		{"16", v30DecisionID, 16},
		{"17", v31DecisionID, 17},
		{"18", v32DecisionID, 18},
		{"19", v33DecisionID, 19},
		{"20", v34DecisionID, 20},
		{"21", v35DecisionID, 21},
		{"22", v36DecisionID, 22},
		{"23", v37DecisionID, 23},
		{"24", v38DecisionID, 24},
		{"25", v39DecisionID, 25},
		{"26", v40DecisionID, 26},
		{"27", v41DecisionID, 27},
		{"28", v42DecisionID, 28},
		{"29", v43DecisionID, 29},
		{"30", v44DecisionID, 30},
		{"31", v45DecisionID, 31},
		{"32", v46DecisionID, 32},
		{"33", v47DecisionID, 33},
		{"34", v48DecisionID, 34},
		{"35", v49DecisionID, 35},
		{"36", v50DecisionID, 36},
		{"37", v51DecisionID, 37},
		{"38", v52DecisionID, 38},
		{"39", v53DecisionID, 39},
		{"40", v54DecisionID, 40},
		{"41", v55DecisionID, 41},
		{"42", v56DecisionID, 42},
		{"43", v57DecisionID, 43},
		{"44", v58DecisionID, 44},
		{"45", v59DecisionID, 45},
		{"46", v60DecisionID, 46},
		{"47", v61DecisionID, 47},
	} {
		raw, err := os.ReadFile(filepath.Join(
			"..", "..", "..", "docs", "release", "v1_0",
			"native-bootstrap-recipe.v"+fixture.version+".json",
		))
		if err != nil {
			t.Fatal(err)
		}
		_, _, authority, err := validateRecipe(raw)
		if err != nil {
			t.Fatalf("V%s: %v", fixture.version, err)
		}
		if authority.active || authority.decisionID != fixture.decision ||
			authority.executableVersion != fixture.executableVersion {
			t.Fatalf("V%s authority = %#v", fixture.version, authority)
		}
	}
}

func TestValidateRecipeAcceptsHistoricalV26Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v12.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v26DecisionID || authority.executableVersion != 12 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestDynamicPEP740DigestEvidenceNormalizesBothInclusionProofs(t *testing.T) {
	fixture := func(name, expectedCore string) ([]byte, []byte, map[string]any) {
		raw, err := os.ReadFile(filepath.Join(
			"..", "..", "cmd", "capture-native-bootstrap-sources", "testdata", name,
		))
		if err != nil {
			t.Fatal(err)
		}
		if digest, err := pep740StableCoreSHA256(raw); err != nil || digest != expectedCore {
			t.Fatalf("%s stable core = %s, %v", name, digest, err)
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var document map[string]any
		if err := decoder.Decode(&document); err != nil {
			t.Fatal(err)
		}
		entry := document["attestation_bundles"].([]any)[0].(map[string]any)["attestations"].([]any)[0].(map[string]any)["verification_material"].(map[string]any)["transparency_entries"].([]any)[0].(map[string]any)
		entry["inclusionProof"].(map[string]any)["checkpoint"].(map[string]any)["envelope"] = "different verified checkpoint for " + name
		mutated := mustCanonical(document)
		if digest, err := pep740StableCoreSHA256(mutated); err != nil || digest != expectedCore {
			t.Fatalf("%s dynamic proof changed stable core = %s, %v", name, digest, err)
		}
		return raw, mutated, document
	}

	markupSafe, mutatedMarkupSafe, markupSafeDocument := fixture(
		"markupsafe-3.0.3.provenance.json", markupSafePEP740CoreSHA,
	)
	packaging, mutatedPackaging, _ := fixture(
		"packaging-26.2.provenance.json", packagingPEP740CoreSHA,
	)

	makeEvidence := func(payloads map[string][]byte) ([]byte, error) {
		rows := make([]any, 0, len(payloads))
		bindings := make(map[string]map[string]any, len(payloads))
		for core, payload := range payloads {
			digest := digestBytes(payload)
			path := "sha256/" + digest[:2] + "/" + digest
			row := map[string]any{
				"ordinal": len(rows), "role": "SOURCE_OBJECT", "path": path,
				"bytes": len(payload), "sha256": digest, "object_id": digest,
			}
			row["row_id"] = objectID("tetra.release.source-digest-row.v1", row, "row_id")
			rows = append(rows, row)
			bindings[core] = map[string]any{"path": path}
		}
		set := map[string]any{
			"schema":      "https://tetra-lang.org/schemas/release/source-digest-set.v1.schema.json",
			"decision_id": activeDecisionID, "rust_signature": map[string]any{},
			"row_count": len(rows), "rows": rows,
			"ordered_rows_sha256": orderedDigest("tetra.release.source-digest-set.v1.ordered-rows", rows),
		}
		set["set_id"] = objectID("tetra.release.source-digest-set.v1", set, "set_id")
		return normalizedDigestEvidence(set, bindings)
	}
	first, err := makeEvidence(map[string][]byte{
		markupSafePEP740CoreSHA: markupSafe,
		packagingPEP740CoreSHA:  packaging,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := makeEvidence(map[string][]byte{
		markupSafePEP740CoreSHA: mutatedMarkupSafe,
		packagingPEP740CoreSHA:  mutatedPackaging,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("dynamic inclusion proofs changed normalized digest evidence")
	}
	markupSafeDocument["attestation_bundles"].([]any)[0].(map[string]any)["publisher"].(map[string]any)["repository"] = "attacker/repository"
	if digest, err := pep740StableCoreSHA256(mustCanonical(markupSafeDocument)); err != nil || digest == markupSafePEP740CoreSHA {
		t.Fatalf("publisher mutation retained stable core = %s, %v", digest, err)
	}
}

func TestValidateRecipeAcceptsHistoricalV25Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v11.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v25DecisionID || authority.executableVersion != 11 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestValidateRecipeAcceptsHistoricalV23Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v9.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v23DecisionID || authority.executableVersion != 9 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestValidateRecipeAcceptsHistoricalV22Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v8.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v22DecisionID || authority.executableVersion != 8 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestValidateRecipeAcceptsHistoricalV21Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v7.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v21DecisionID || authority.executableVersion != 7 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestValidateRecipeAcceptsHistoricalV20Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v6.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v20DecisionID || authority.executableVersion != 6 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

func TestValidateRecipeAcceptsHistoricalV18Topology(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"native-bootstrap-recipe.v5.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	_, _, authority, err := validateRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if authority.active || authority.decisionID != v18DecisionID || authority.executableVersion != 5 {
		t.Fatalf("historical authority = %#v", authority)
	}
}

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

func fixtureRawDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func fixtureXZ(t *testing.T, encoded string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return raw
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
	authPayload := []byte("sigstore-trusted-root\n")
	authDigest := fixtureRawDigest(authPayload)
	auth := identified("tetra.release.authentication-object.v1", map[string]any{
		"ordinal": 0, "object_id": "AUTH-SIGSTORE-ROOT", "kind": "TRUST_ROOT",
		"origin": "https://example.invalid", "path": "/root.json", "bytes": len(authPayload),
		"sha256": authDigest, "authority_role": "SIGSTORE_ROOT_AUTHORITY",
		"signer_fingerprint": "", "verification_profile": "SIGSTORE_V1",
	}, "row_id")

	debPayload := []byte("debian-package\n")
	debDigest := fixtureRawDigest(debPayload)
	debAll := fixtureXZ(t, "/Td6WFoAAATm1rRGBMBhmwEhARYAAAAAAAAAAJiSL7LgAJoAWV0AKBhIZtvaMIX+FuGwWGwKhLVRZ5ooFtybzIav2FA7EtgM7cyO6Z3QFbtjsUNXOSTfA76XpaiHWF0CxJ7Rc/hVaOqjSH1f8qnur2BmZHuaQN46HrV03MLDAAAAAAAAGqmAIUe26q0AAX2bAQAAAKa7g2qxxGf7AgAAAAAEWVo=")
	debAMD64 := fixtureXZ(t, "/Td6WFoAAATm1rRGBMCbAaABIQEWAAAAAAAAACuS0X/gAJ8Ak10AKBhIZtvaMIX+Fu6oLZ/4Oa1ztcCA1+Iz5Vp+IFSm+y3VjVH1emOi3TQcW3ZkOBRVYps8e6eOo4WQ9pys7QU4EXpCR2twQgOLl2NTvDq6c5uA8WPfZz0NC+ubtmuvjIY49ANs+DhwpSkAWuYZO4/ROIL82ONbIkDQPH6MJLDNfFYp6EfgiaOktD+PetyhZLr6zwAAAABL/4IvWKad6gABtwGgAQAAkq1TtbHEZ/sCAAAAAARZWg==")
	debSources := fixtureXZ(t, "/Td6WFoAAATm1rRGBMBimAEhARYAAAAAAAAAAI3bhHPgAJcAWl0AKBhIZtvaMIX+FuvjshlzsnjuCTy7ULM9pK3+Zkj86AgKqIvt5UrjAIxI5eHGLBmLtB+XR7X3YA5ANZLgXtcPxmRVinLB2I4eYMneugzmLvul0ykZnOWjyLYAAAAAk3X0/zWJsVAAAX6YAQAAANizt6uxxGf7AgAAAAAEWVo=")
	liveRepository := fixtureTar(t, map[string][]byte{"steps/manifest": []byte("build: gcc-10.5.0\n")})
	gitRepository := fixtureTar(t, map[string][]byte{"README": []byte("tetra\n")})
	gitTree, err := gitTreeSHA1(gitRepository)
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.Repeat("b", 40)
	normalized, err := normalizeGitArchive(gitRepository, gitTree, "fixture/", commit, 946684800)
	if err != nil {
		t.Fatal(err)
	}
	normalizedDigest := fixtureRawDigest(normalized)
	tag := strings.Repeat("a", 40)
	rootPayloads := []struct {
		id, filename string
		raw          []byte
		git          bool
	}{
		{"DEB-ALL", "Packages-all", debAll, false},
		{"DEB-AMD64", "Packages-amd64", debAMD64, false},
		{"DEB-SOURCES", "Sources", debSources, false},
		{"LIVE-REPO", "live-bootstrap.tar", liveRepository, false},
		{"GIT-REPO", "git-repository.tar", gitRepository, true},
	}
	literalRows := make([]any, len(rootPayloads))
	objectBytes := map[string][]byte{authDigest: authPayload}
	for ordinal, item := range rootPayloads {
		digest := fixtureRawDigest(item.raw)
		objectBytes[digest] = item.raw
		row := map[string]any{
			"ordinal": ordinal, "source_id": item.id, "kind": "ARCHIVE", "project": "fixture",
			"version": "1", "filename": item.filename, "initial_origin": "https://example.invalid",
			"initial_path": "/" + item.filename, "redirect_count": 0, "redirects": []any{},
			"terminal_host": "example.invalid", "terminal_path": "/" + item.filename,
			"expected_size": len(item.raw), "sha256": digest,
			"authentication_mode": "SIGSTORE_BUNDLE_V1", "authentication_object_count": 1,
			"authentication_objects": []any{auth}, "index_origin": "", "index_path": "",
			"selected_row_size": nil, "selected_row_sha256": nil,
			"vcs_repository": "", "vcs_ref": "", "tag_object": "", "peeled_commit": "", "tree": "",
			"verification_level": "AUDIT_BYTES_VERIFIED", "direct_consumer_count": 1,
			"direct_consumers": []any{"V1-000H"}, "invalidation_descendant_count": 1,
			"invalidation_descendants": []any{"V1-000H"},
		}
		if item.git {
			row["vcs_repository"] = "https://example.invalid/repository.git"
			row["vcs_ref"], row["tag_object"], row["peeled_commit"], row["tree"] = "refs/tags/v1", tag, commit, gitTree
		}
		literalRows[ordinal] = identified("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
	}
	ruleParameters := [][]any{
		{"binary_all_source_id=DEB-ALL", "binary_amd64_source_id=DEB-AMD64", "sources_source_id=DEB-SOURCES", "snapshot_origin=https://snapshot.debian.org", "snapshot_prefix=/archive/debian/20260715T000000Z", "root_packages=root"},
		{"repository_source_id=LIVE-REPO", "manifest_path=steps/manifest", "steps_root=steps", "cut_step=gcc-10.5.0", "mirror_origin=https://live-bootstrap.stikonas.eu", "mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1"},
		{"repository_source_id=GIT-REPO", "tag_ref=refs/tags/v1", "tag_object=" + tag, "tag_target=" + commit, "commit=" + commit, "commit_time_unix=946684800", "tree=" + gitTree, "prefix=fixture/", "output_source_id=SL-FIXTURE-NORMALIZED", "output_sha256=" + normalizedDigest, "project=fixture", "version=1"},
	}
	ruleRoots := [][]any{{"DEB-ALL", "DEB-AMD64", "DEB-SOURCES"}, {"LIVE-REPO"}, {"GIT-REPO"}}
	rules := []any{}
	for ordinal, kind := range []string{
		"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1",
		"LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1",
		"NORMALIZED_GIT_ARCHIVE_V1",
	} {
		rules = append(rules, identified("tetra.release.source-derivation-rule.v1", map[string]any{
			"ordinal": ordinal, "kind": kind, "root_source_id_count": len(ruleRoots[ordinal]),
			"root_source_ids": ruleRoots[ordinal], "parameter_count": len(ruleParameters[ordinal]),
			"parameters": ruleParameters[ordinal], "maximum_output_rows": 2,
			"direct_consumer_count": 1, "direct_consumers": []any{"V1-000H"},
			"invalidation_descendant_count": 1, "invalidation_descendants": []any{"V1-000H"},
		}, "row_id"))
	}
	plan := identified("tetra.release.native-bootstrap-acquisition-plan.v1", map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/native-bootstrap-acquisition-plan.v1.schema.json",
		"decision_id": decisionID, "generation": 1, "literal_row_count": len(literalRows),
		"literal_rows":                literalRows,
		"ordered_literal_rows_sha256": fixtureOrdered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", literalRows),
		"derivation_rule_count":       3, "derivation_rules": rules,
		"ordered_derivation_rules_sha256": fixtureOrdered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", rules),
		"limits":                          map[string]any{}, "nonclaims": map[string]any{},
	}, "plan_id")

	debianRule := rules[0].(map[string]any)
	gitRule := rules[2].(map[string]any)
	debianRow := replaySourceRow(replayProjection{
		rule: debianRule,
		roots: []map[string]any{
			literalRows[0].(map[string]any), literalRows[1].(map[string]any), literalRows[2].(map[string]any),
		},
		sourceID: replaySourceID("SL-DEBIAN-BINARY", "root-1-amd64", debDigest),
		kind:     "DEBIAN_BINARY_PACKAGE", project: "root", version: "1", filename: "root_1_amd64.deb",
		origin: "https://snapshot.debian.org", urlPath: "/archive/debian/20260715T000000Z/pool/root_1_amd64.deb",
		terminalHost: "snapshot.debian.org", sha256: debDigest, expectedBytes: fixtureUint(uint64(len(debPayload))),
		indexOrigin: "https://example.invalid", indexPath: "/Packages-amd64",
	}, len(literalRows), uint64(len(debPayload)))
	gitRow := replaySourceRow(replayProjection{
		rule: gitRule, roots: []map[string]any{literalRows[4].(map[string]any)},
		sourceID: "SL-FIXTURE-NORMALIZED", kind: "NORMALIZED_GIT_ARCHIVE", project: "fixture", version: "1",
		filename: "fixture.tar", origin: "https://example.invalid", urlPath: "/git-repository.tar",
		terminalHost: "example.invalid", sha256: normalizedDigest, expectedBytes: fixtureUint(uint64(len(normalized))),
		vcsRepository: "https://example.invalid/repository.git", vcsRef: commit, tagObject: tag, commit: commit, tree: gitTree,
	}, len(literalRows)+1, uint64(len(normalized)))
	lockRows := append(append([]any(nil), literalRows...), debianRow, gitRow)
	objectBytes[debDigest], objectBytes[normalizedDigest] = debPayload, normalized
	lock := identified("tetra.release.native-bootstrap-source-lock.v2", map[string]any{
		"schema":         "https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json",
		"schema_version": 2, "decision_id": decisionID, "generation": 1,
		"row_count": len(lockRows), "rows": lockRows,
		"ordered_rows_sha256":  fixtureOrdered("tetra.release.native-bootstrap-source-lock.v2.ordered-rows", lockRows),
		"historical_row_count": 0, "historical_rows": []any{},
		"historical_rows_sha256": fixtureOrdered("tetra.release.native-bootstrap-source-lock.v2.historical-rows", []any{}),
		"limits":                 map[string]any{}, "nonclaims": map[string]any{},
	}, "lock_id")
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
		digests := make([]string, 0, len(objectBytes))
		for digest := range objectBytes {
			digests = append(digests, digest)
		}
		sort.Strings(digests)
		objects := make([]any, 0, len(digests))
		bindings := make(map[string]map[string]any, len(digests))
		for _, digest := range digests {
			payload := objectBytes[digest]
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
			bindings[digest] = binding
			objects = append(objects, binding)
		}
		cas := identified("tetra.release.source-cas.v1", map[string]any{
			"schema": "https://tetra-lang.org/schemas/release/source-cas.v1.schema.json", "site": site,
			"object_count": len(objects), "objects": objects,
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
		captureRows := make([]any, len(lockRows))
		for ordinal, rawRow := range lockRows {
			sourceRow := rawRow.(map[string]any)
			captureRows[ordinal] = identified("tetra.release.capture-source-row.v1", map[string]any{
				"ordinal": ordinal, "source_lock_row": sourceRow, "object_binding": bindings[stringValue(sourceRow, "sha256")],
				"authentication_result": "PASS", "extraction_manifest": nil,
				"verification_level": "AUDIT_BYTES_VERIFIED",
			}, "row_id")
		}
		transport := identified("tetra.release.transport-observation-row.v1", map[string]any{
			"ordinal": 0, "source_id": "DEB-ALL", "attempt": 1,
			"dns_name": "example.invalid", "cname_count": 0, "cnames": []any{},
			"answer_count": 1, "answers": []any{"192.0.2.1"}, "selected_address": "192.0.2.1",
			"peer_address": "192.0.2.1", "tls_version": "TLS1.3",
			"tls_peer_spki_sha256": fixtureDigest(site + "-spki"), "http_status": 200,
			"redirect_ordinal": 0, "received_bytes": len(debAll), "received_sha256": fixtureRawDigest(debAll),
		}, "row_id")
		digestRows := make([]any, len(objects))
		for ordinal, rawBinding := range objects {
			binding := rawBinding.(map[string]any)
			digestRows[ordinal] = identified("tetra.release.source-digest-row.v1", map[string]any{
				"ordinal": ordinal, "role": "SOURCE_OBJECT", "path": binding["path"],
				"bytes": binding["bytes"], "sha256": binding["sha256"], "object_id": binding["object_id"],
			}, "row_id")
		}
		digestSet := identified("tetra.release.source-digest-set.v1", map[string]any{
			"schema":      "https://tetra-lang.org/schemas/release/source-digest-set.v1.schema.json",
			"decision_id": decisionID, "rust_signature": auth, "row_count": len(digestRows), "rows": digestRows,
			"ordered_rows_sha256": fixtureOrdered("tetra.release.source-digest-set.v1.ordered-rows", digestRows),
		}, "set_id")
		receipt := identified("tetra.release.capture-receipt.v2", map[string]any{
			"schema":      "https://tetra-lang.org/schemas/release/capture-receipt.v2.schema.json",
			"decision_id": decisionID, "site": site, "generation": 1, "recipe": recipe,
			"command_registry": recipe["command_registry"], "source_row_count": len(captureRows),
			"source_rows": captureRows, "transport_row_count": 1, "transport_rows": []any{transport},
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

func fixtureUint(value uint64) *uint64 { return &value }

func fixtureTar(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	for _, name := range names {
		raw := files[name]
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(raw)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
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

func TestReplayDerivedDebianSnapshotRedirectRejectsUnboundedPaths(t *testing.T) {
	projection := replayProjection{
		urlPath: "/archive/debian/20260715T000000Z/pool/main/b/bash/bash_5.2.15-2+b13_amd64.deb",
	}
	candidate := func(destinationHost, destinationPath string) map[string]any {
		redirect := identified("tetra.release.source-redirect-row.v1", map[string]any{
			"ordinal": 0, "status": 302, "source_host": "snapshot.debian.org",
			"destination_host": destinationHost, "destination_path": destinationPath,
		}, "row_id")
		return map[string]any{
			"redirect_count": 1, "redirects": []any{redirect},
			"terminal_host": "snapshot.debian.org", "terminal_path": destinationPath,
		}
	}
	valid := "/file/c3d560d63523ba240e565376b57724de72e89e6b/bash_5.2.15-2%2Bb13_amd64.deb"
	if _, _, err := replayDerivedDebianSnapshotRedirect(
		projection, candidate("snapshot.debian.org", valid),
	); err != nil {
		t.Fatal(err)
	}
	for name, row := range map[string]map[string]any{
		"host":           candidate("example.invalid", valid),
		"short-object":   candidate("snapshot.debian.org", "/file/c3d560d63523ba240e565376b57724de72e89e6/bash_5.2.15-2%2Bb13_amd64.deb"),
		"wrong-basename": candidate("snapshot.debian.org", "/file/c3d560d63523ba240e565376b57724de72e89e6b/other.deb"),
		"encoded-slash":  candidate("snapshot.debian.org", "/file/c3d560d63523ba240e565376b57724de72e89e6b/bash%2Fbash_5.2.15-2%2Bb13_amd64.deb"),
	} {
		if _, _, err := replayDerivedDebianSnapshotRedirect(projection, row); err == nil {
			t.Fatalf("accepted %s redirect mutation", name)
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

func TestVerifyRejectsByteIdenticalFabricatedDerivedExpansionAtBothSites(t *testing.T) {
	fixture := newPairFixture(t)
	mutate := func(raw []byte) []byte {
		var receipt map[string]any
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		candidate := receipt["candidate_source_lock"].(map[string]any)
		rows := candidate["rows"].([]any)
		derived := rows[5].(map[string]any)
		derived["project"] = "fabricated"
		derived["row_id"] = fixtureIdentity("tetra.release.native-bootstrap-source-row.v2", derived, "row_id")
		candidate["ordered_rows_sha256"] = fixtureOrdered("tetra.release.native-bootstrap-source-lock.v2.ordered-rows", rows)
		candidate["lock_id"] = fixtureIdentity("tetra.release.native-bootstrap-source-lock.v2", candidate, "lock_id")
		captureRows := receipt["source_rows"].([]any)
		capture := captureRows[5].(map[string]any)
		capture["source_lock_row"] = derived
		capture["row_id"] = fixtureIdentity("tetra.release.capture-source-row.v1", capture, "row_id")
		receipt["receipt_id"] = fixtureIdentity("tetra.release.capture-receipt.v2", receipt, "receipt_id")
		return fixtureCanonical(t, receipt)
	}
	_, err := Verify(Inputs{
		IntelReceipt: mutate(fixture.intelReceipt), AMDReceipt: mutate(fixture.amdReceipt),
		Recipe: fixture.recipe, IntelCASFD: int(fixture.intelRoot.Fd()), AMDCASFD: int(fixture.amdRoot.Fd()),
	})
	if err == nil || !strings.Contains(err.Error(), "CAPTURE_PLAN_EXPANSION_MISMATCH") ||
		!strings.Contains(err.Error(), "differs from replay") {
		t.Fatalf("fabricated expansion error = %v", err)
	}
}
