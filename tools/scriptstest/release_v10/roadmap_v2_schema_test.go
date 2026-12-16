package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tetra_language/tools/internal/roadmapschemastore"

	"tetra_language/tools/internal/releasefixture"
)

const currentSchemaStorePath = "docs/contracts/release/v1-roadmap-current-schema-store.v1.json"

type testCurrentMember struct {
	Path                    string `json:"path"`
	SchemaID                string `json:"schema_id"`
	RootSchemaIdentity      string `json:"root_schema_identity"`
	BytesU64                uint64 `json:"bytes_u64"`
	SHA256                  string `json:"sha256"`
	ResolvedRefSetID        string `json:"resolved_ref_set_id"`
	RetainedDefinitionSetID string `json:"retained_definition_set_id"`
	AdvancedDefinitionSetID string `json:"advanced_definition_set_id"`
}

type testCurrentSemanticInput struct {
	Path           string `json:"path"`
	SchemaIdentity string `json:"schema_identity"`
	BytesU64       uint64 `json:"bytes_u64"`
	SHA256         string `json:"sha256"`
	SemanticID     string `json:"semantic_id"`
}

type testCurrentManifest struct {
	Schema                       string                   `json:"schema"`
	Mode                         string                   `json:"mode"`
	Generation                   uint64                   `json:"generation"`
	MemberCount                  uint64                   `json:"member_count"`
	Members                      []testCurrentMember      `json:"members"`
	JSONResolutionSemanticInput  testCurrentSemanticInput `json:"json_resolution_semantic_input"`
	RetainedDefinitionManifestID string                   `json:"retained_definition_manifest_id"`
	AdvancedDefinitionManifestID string                   `json:"advanced_definition_manifest_id"`
	SourceManifestID             string                   `json:"source_manifest_id"`
	Nonclaims                    []string                 `json:"nonclaims"`
	StoreID                      string                   `json:"store_id"`
}

func openRoadmapRoot(t *testing.T, rootPath string) *os.File {
	t.Helper()
	root, err := os.Open(rootPath)
	if err != nil {
		t.Fatalf("open root: %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func roadmapManifest(t *testing.T, rootPath, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(rootPath, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatalf("read %s: %v", relative, err)
	}
	return raw
}

func materializeCurrentRoadmapStoreFixture(t *testing.T) string {
	t.Helper()
	sourceRoot := releasefixture.Root(t, "roadmap")
	destinationRoot := t.TempDir()
	paths := []string{
		"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
		"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json",
		"docs/contracts/release/v1-roadmap-output-content-registry.v2.schema.json",
		"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
		"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v2.json",
		currentSchemaStorePath,
	}
	for _, relative := range paths {
		source := filepath.Join(sourceRoot, filepath.FromSlash(relative))
		destination := filepath.Join(destinationRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatal(err)
		}
		payload, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, payload, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(destination, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return destinationRoot
}

func replaceOnce(t *testing.T, raw []byte, old, replacement string) []byte {
	t.Helper()
	if bytes.Count(raw, []byte(old)) != 1 {
		t.Fatalf("replacement source count for %q is %d, want 1", old, bytes.Count(raw, []byte(old)))
	}
	return bytes.Replace(raw, []byte(old), []byte(replacement), 1)
}

func mutateHexField(t *testing.T, raw []byte, field string) []byte {
	t.Helper()
	marker := []byte(`"` + field + `": "`)
	start := bytes.Index(raw, marker)
	if start < 0 {
		t.Fatalf("hex field %q is absent", field)
	}
	start += len(marker)
	if start+64 > len(raw) {
		t.Fatalf("hex field %q is truncated", field)
	}
	mutated := append([]byte(nil), raw...)
	if mutated[start] == '0' {
		mutated[start] = '1'
	} else {
		mutated[start] = '0'
	}
	return mutated
}

func arrayObjectRanges(t *testing.T, raw []byte, key string) [][2]int {
	t.Helper()
	needle := []byte(`"` + key + `": [`)
	start := bytes.Index(raw, needle)
	if start < 0 {
		t.Fatalf("array key %q not found", key)
	}
	start += len(needle)
	var ranges [][2]int
	inString := false
	escaped := false
	depth := 0
	objectStart := -1
	for index := start; index < len(raw); index++ {
		character := raw[index]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if character == '\\' {
				escaped = true
			} else if character == '"' {
				inString = false
			}
			continue
		}
		switch character {
		case '"':
			inString = true
		case '{':
			if depth == 0 {
				objectStart = index
			}
			depth++
		case '}':
			depth--
			if depth == 0 && objectStart >= 0 {
				ranges = append(ranges, [2]int{objectStart, index + 1})
				objectStart = -1
			}
		case ']':
			if depth == 0 {
				return ranges
			}
		}
	}
	t.Fatal("unterminated array")
	return nil
}

func swapFirstTwoArrayObjects(t *testing.T, raw []byte, key string) []byte {
	t.Helper()
	ranges := arrayObjectRanges(t, raw, key)
	if len(ranges) < 2 {
		t.Fatalf("array %q has fewer than two object rows", key)
	}
	first, second := ranges[0], ranges[1]
	result := make([]byte, 0, len(raw))
	result = append(result, raw[:first[0]]...)
	result = append(result, raw[second[0]:second[1]]...)
	result = append(result, raw[first[1]:second[0]]...)
	result = append(result, raw[first[0]:first[1]]...)
	result = append(result, raw[second[1]:]...)
	return result
}

func TestRoadmapCurrentV2ReconstructsCanonicalStoreAndClosure(t *testing.T) {
	rootPath := releasefixture.Root(t, "roadmap")
	root := openRoadmapRoot(t, rootPath)
	raw := roadmapManifest(t, rootPath, currentSchemaStorePath)
	store, err := roadmapschemastore.NewCurrentV2(root, raw, currentTestAuthority(raw))
	if err != nil {
		t.Fatalf("NewCurrentV2: %v", err)
	}
	if len(store.StoreID()) != 64 {
		t.Fatalf("StoreID length = %d, want 64", len(store.StoreID()))
	}
	t.Cleanup(func() { _ = store.Close() })
	var manifest struct {
		Members []struct {
			SchemaID string `json:"schema_id"`
		} `json:"members"`
		SemanticInput struct {
			Path string `json:"path"`
		} `json:"json_resolution_semantic_input"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Resolve(manifest.Members[0].SchemaID); err != nil {
		t.Fatalf("typed store did not retain its root descriptor: %v", err)
	}
	result, err := store.Validate(manifest.Members[2].SchemaID, manifest.SemanticInput.Path)
	if err != nil {
		t.Fatalf("CurrentV2 Validate: %v", err)
	}
	if result.Schema != "tetra.v1.roadmap.current-validation-result.v1" ||
		result.Result != "PASS" || !result.PromotionEligible || !result.SealEligible {
		t.Fatalf("invalid CurrentV2 PASS result: %+v", result)
	}
	preimage := map[string]any{
		"schema":                result.Schema,
		"current_store_id":      result.CurrentStoreID,
		"aggregate_schema_id":   result.AggregateSchemaID,
		"instance_path":         result.InstancePath,
		"instance_sha256":       result.InstanceSHA256,
		"validated_semantic_id": result.ValidatedSemanticID,
		"result":                result.Result,
		"promotion_eligible":    result.PromotionEligible,
		"seal_eligible":         result.SealEligible,
	}
	if result.ResultID != testResultObjectID(
		t, "tetra.v1.roadmap.current-validation-result.v1", preimage,
	) {
		t.Fatal("CurrentV2 result_id mismatch")
	}
	validated, err := store.Validate(result.AggregateSchemaID, result.InstancePath)
	if err != nil || validated != result {
		t.Fatalf("CurrentV2 Validate mismatch: %+v, %v", validated, err)
	}
	failed, err := store.Validate(result.AggregateSchemaID, result.InstancePath+".other")
	if err == nil || failed != (roadmapschemastore.CurrentV2ValidationResult{}) {
		t.Fatalf("failed validation returned a result: %+v, %v", failed, err)
	}
}

func testResultObjectID(t *testing.T, domain string, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	hash.Write([]byte(domain))
	hash.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	hash.Write(size[:])
	hash.Write(payload)
	return hex.EncodeToString(hash.Sum(nil))
}

func testEmptyDiagnosticSetID() string {
	preimage := append(
		[]byte("tetra.v1.roadmap.diagnostic-set.v1"),
		0, 0, 0, 0, 0,
	)
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:])
}

func currentTestAuthority(raw []byte) roadmapschemastore.CurrentV2Authority {
	digest := sha256.Sum256(raw)
	authority := roadmapschemastore.CurrentV2Authority{
		ManifestSHA256: hex.EncodeToString(digest[:]),
		StoreID:        "f96246c658109a00a08ccd3b613d11e90b5454b88000565f8c37bc1c2121d56b",
	}
	var manifest struct {
		StoreID string `json:"store_id"`
	}
	if json.Unmarshal(raw, &manifest) == nil && len(manifest.StoreID) == 64 {
		authority.StoreID = manifest.StoreID
	}
	return authority
}

func historicalTestAuthority(raw []byte) roadmapschemastore.HistoricalV1Authority {
	digest := sha256.Sum256(raw)
	authority := roadmapschemastore.HistoricalV1Authority{
		ManifestSHA256:        hex.EncodeToString(digest[:]),
		StoreID:               "4a82ab250300192196681efeef374a9a7f93759dcf47514af691904922fd5e2b",
		ControllerSourceSetID: "d3cce29219032dcfefe1812d8079121ee98270440c4ee29ab69116b90dba8bf6",
		EntrypointSHA256:      "ae3b4df53a7ab3a4ff6ce1cff34316a4816f1772099b05ebac95d562838dd646",
	}
	var manifest struct {
		StoreID               string `json:"store_id"`
		ControllerSourceSetID string `json:"controller_source_set_id"`
		EntrypointSHA256      string `json:"entrypoint_authority_sha256"`
	}
	if json.Unmarshal(raw, &manifest) == nil {
		if len(manifest.StoreID) == 64 {
			authority.StoreID = manifest.StoreID
		}
		if len(manifest.ControllerSourceSetID) == 64 {
			authority.ControllerSourceSetID = manifest.ControllerSourceSetID
		}
		if len(manifest.EntrypointSHA256) == 64 {
			authority.EntrypointSHA256 = manifest.EntrypointSHA256
		}
	}
	return authority
}

func TestRoadmapCurrentV2HasNoHistoricalModeSurface(t *testing.T) {
	type currentContract interface {
		StoreID() string
		Resolve(string) ([]byte, error)
		Close() error
	}
	var _ currentContract = (*roadmapschemastore.CurrentV2)(nil)
	currentType := reflect.TypeOf((*roadmapschemastore.CurrentV2)(nil))
	if _, exists := currentType.MethodByName("Replay"); exists {
		t.Fatal("CurrentV2 exposes historical Replay")
	}
}

func TestRoadmapCurrentV2RejectsMixedGenerationDigestPathCountAndOrder(t *testing.T) {
	rootPath := releasefixture.Root(t, "roadmap")
	raw := roadmapManifest(t, rootPath, currentSchemaStorePath)
	digest := string(raw[bytes.Index(raw, []byte(`"sha256": "`))+11:])
	digest = digest[:64]
	cases := map[string][]byte{
		"mode":       replaceOnce(t, raw, `"mode": "CURRENT_V2"`, `"mode": "HISTORICAL_V1"`),
		"generation": replaceOnce(t, raw, `"generation": 2`, `"generation": 1`),
		"count":      replaceOnce(t, raw, `"member_count": 6`, `"member_count": 5`),
		"path": replaceOnce(t, raw,
			"v1-roadmap-execution-kernel.v2.schema.json",
			"v1-roadmap-execution-kernel.v1.schema.json"),
		"aggregate identity": replaceOnce(t, raw,
			`"schema_id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v2"`,
			`"schema_id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v1"`),
		"digest": replaceOnce(t, raw, digest, "0"+digest[1:]),
		"order":  swapFirstTwoArrayObjects(t, raw, "members"),
		"member key order": replaceOnce(t, raw,
			"      \"path\": \"docs/contracts/release/"+
				"v1-roadmap-execution-kernel.v2.schema.json\",\n"+
				"      \"schema_id\": \"https://tetra.invalid/schema/v1/"+
				"roadmap-execution-kernel.v2\",",
			"      \"schema_id\": \"https://tetra.invalid/schema/v1/"+
				"roadmap-execution-kernel.v2\",\n"+
				"      \"path\": \"docs/contracts/release/"+
				"v1-roadmap-execution-kernel.v2.schema.json\","),
		"retained manifest": mutateHexField(t, raw, "retained_definition_manifest_id"),
		"advanced manifest": mutateHexField(t, raw, "advanced_definition_manifest_id"),
		"source manifest":   mutateHexField(t, raw, "source_manifest_id"),
	}
	for name, mutated := range cases {
		t.Run(name, func(t *testing.T) {
			root := openRoadmapRoot(t, rootPath)
			if _, err := roadmapschemastore.NewCurrentV2(
				root, mutated, currentTestAuthority(mutated),
			); err == nil {
				t.Fatal("mutation accepted")
			}
		})
	}
}

func TestRoadmapCurrentV2RejectsMalformedJSON(t *testing.T) {
	root := openRoadmapRoot(t, releasefixture.Root(t, "roadmap"))
	for name, raw := range map[string][]byte{
		"duplicate": []byte(`{"schema":1,"schema":2}`),
		"bom":       append([]byte{0xef, 0xbb, 0xbf}, []byte(`{}`)...),
		"float":     []byte(`{"generation":2.0}`),
		"trailing":  []byte(`{} {}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := roadmapschemastore.NewCurrentV2(
				root, raw, currentTestAuthority(raw),
			); err == nil {
				t.Fatal("malformed JSON accepted")
			}
		})
	}
}

func TestRoadmapRFC8785GoldenVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/roadmap_rfc8785_vectors.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Schema  string `json:"schema"`
		Vectors []struct {
			Name          string `json:"name"`
			InputJSON     string `json:"input_json"`
			CanonicalJSON string `json:"canonical_json"`
			Reject        bool   `json:"reject"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != "tetra.roadmap.rfc8785-golden-vectors.v1" ||
		len(corpus.Vectors) != 7 {
		t.Fatal("RFC 8785 vector corpus identity/cardinality mismatch")
	}
	for _, vector := range corpus.Vectors {
		t.Run(vector.Name, func(t *testing.T) {
			canonical, err := roadmapschemastore.CanonicalizeRFC8785(
				[]byte(vector.InputJSON),
			)
			if vector.Reject {
				if err == nil {
					t.Fatalf("invalid vector accepted as %q", canonical)
				}
				return
			}
			if err != nil || string(canonical) != vector.CanonicalJSON {
				t.Fatalf("canonical = %q, %v; want %q", canonical, err, vector.CanonicalJSON)
			}
		})
	}
}

func TestRoadmapCurrentV2RejectsSelfConsistentSemanticInvalidInstance(t *testing.T) {
	temporaryRoot := materializeCurrentRoadmapStoreFixture(t)
	instancePath := filepath.Join(
		temporaryRoot,
		filepath.FromSlash("docs/contracts/release/v1-roadmap-json-resolution.v2.json"),
	)
	instanceRaw, err := os.ReadFile(instancePath)
	if err != nil {
		t.Fatal(err)
	}
	var instance map[string]any
	if err := json.Unmarshal(instanceRaw, &instance); err != nil {
		t.Fatal(err)
	}
	instance["schema"] = "tetra.v1.roadmap.json-resolution.v1"
	instanceRaw, err = json.MarshalIndent(instance, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	instanceRaw = append(instanceRaw, '\n')
	if err := os.WriteFile(instancePath, instanceRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	manifestRaw := roadmapManifest(t, temporaryRoot, currentSchemaStorePath)
	var manifest testCurrentManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	instanceSHA := sha256.Sum256(instanceRaw)
	manifest.JSONResolutionSemanticInput.BytesU64 = uint64(len(instanceRaw))
	manifest.JSONResolutionSemanticInput.SHA256 = hex.EncodeToString(instanceSHA[:])
	manifest.JSONResolutionSemanticInput.SemanticID = testResultObjectID(
		t,
		"tetra.roadmap.json-resolution-semantic-input.v2",
		instance,
	)
	sourceRows := make([]map[string]any, 0, len(manifest.Members)+1)
	for _, member := range manifest.Members {
		sourceRows = append(sourceRows, map[string]any{
			"path": member.Path, "sha256": member.SHA256,
		})
	}
	sourceRows = append(sourceRows, map[string]any{
		"path":   manifest.JSONResolutionSemanticInput.Path,
		"sha256": manifest.JSONResolutionSemanticInput.SHA256,
	})
	manifest.SourceManifestID = testResultObjectID(
		t, "tetra.roadmap.current-source-manifest.v2", sourceRows,
	)
	manifest.StoreID = ""
	preimageRaw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var storePreimage map[string]any
	if err := json.Unmarshal(preimageRaw, &storePreimage); err != nil {
		t.Fatal(err)
	}
	delete(storePreimage, "store_id")
	manifest.StoreID = testResultObjectID(
		t, "tetra.v1.roadmap.current-schema-store.v2", storePreimage,
	)
	manifestRaw, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw = append(manifestRaw, '\n')

	root := openRoadmapRoot(t, temporaryRoot)
	store, err := roadmapschemastore.NewCurrentV2(
		root, manifestRaw, currentTestAuthority(manifestRaw),
	)
	if store != nil {
		_ = store.Close()
		t.Fatal("semantic-invalid instance produced a CurrentV2 store")
	}
	var rejection *roadmapschemastore.DraftValidationError
	if !errors.As(err, &rejection) || rejection.Code != "DRAFT_INSTANCE_REJECTED" {
		t.Fatalf("want typed semantic rejection, got %T: %v", err, err)
	}
}

func TestRoadmapCurrentV2DetectsPostConstructionMutableSlotChange(t *testing.T) {
	temporaryRoot := materializeCurrentRoadmapStoreFixture(t)
	raw := roadmapManifest(t, temporaryRoot, currentSchemaStorePath)
	root := openRoadmapRoot(t, temporaryRoot)
	store, err := roadmapschemastore.NewCurrentV2(root, raw, currentTestAuthority(raw))
	if err != nil {
		t.Fatalf("NewCurrentV2: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	var manifest struct {
		Members []struct {
			Path     string `json:"path"`
			SchemaID string `json:"schema_id"`
		} `json:"members"`
		SemanticInput struct {
			Path string `json:"path"`
		} `json:"json_resolution_semantic_input"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	semanticTarget := filepath.Join(
		temporaryRoot, filepath.FromSlash(manifest.SemanticInput.Path),
	)
	semanticPayload, err := os.ReadFile(semanticTarget)
	if err != nil {
		t.Fatal(err)
	}
	semanticPayload[0] ^= 1
	if err := os.WriteFile(semanticTarget, semanticPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	failed, err := store.Validate(manifest.Members[2].SchemaID, manifest.SemanticInput.Path)
	if err == nil || failed != (roadmapschemastore.CurrentV2ValidationResult{}) {
		t.Fatalf("post-construction semantic drift returned result: %+v, %v", failed, err)
	}
	target := filepath.Join(temporaryRoot, filepath.FromSlash(manifest.Members[0].Path))
	payload, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	payload[0] ^= 1
	if err := os.WriteFile(target, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Resolve(manifest.Members[0].SchemaID); err == nil {
		t.Fatal("post-construction mutable current slot change accepted")
	}
}
