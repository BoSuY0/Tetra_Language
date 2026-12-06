package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"tetra_language/tools/internal/roadmapschemastore"
)

const historicalSchemaStorePath = "docs/contracts/release/archive/" +
	"v1-roadmap-historical-schema-store.v5.json"

type historicalCASPaths struct {
	Members []struct {
		OriginalPath      string `json:"original_path"`
		ArchiveObjectPath string `json:"archive_object_path"`
	} `json:"members"`
	Fixtures []struct {
		OriginalPath      string `json:"original_path"`
		ArchiveObjectPath string `json:"archive_object_path"`
	} `json:"fixtures"`
}

func decodeHistoricalPaths(t *testing.T, raw []byte) historicalCASPaths {
	t.Helper()
	var paths historicalCASPaths
	if err := json.Unmarshal(raw, &paths); err != nil {
		t.Fatalf("decode historical paths: %v", err)
	}
	return paths
}

func materializeRoadmapStoreFixture(t *testing.T) (string, []byte) {
	t.Helper()
	sourceRoot := repoRoot(t)
	destinationRoot := t.TempDir()
	paths := []string{
		"docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json",
		"docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v1.schema.json",
		"docs/contracts/release/v1-roadmap-output-content-registry.v1.schema.json",
		"docs/contracts/release/v1-roadmap-proof-cases.v1.schema.json",
		"docs/contracts/release/v1-roadmap-proof-registry.v1.schema.json",
		"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
		"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json",
		"docs/contracts/release/v1-roadmap-output-content-registry.v2.schema.json",
		"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
		"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v1.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v2.json",
		"docs/contracts/release/v1-roadmap-current-schema-store.v1.json",
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v1.json",
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.json",
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.schema.json",
		"scripts/release/v1_0/build-roadmap-schema-closure-v4.py",
		"scripts/release/v1_0/build-roadmap-schema-closure-v5.py",
		"scripts/release/v1_0/build-roadmap-schema-closure-v3.py",
		"scripts/release/v1_0/roadmap_schema_stores_v2.py",
		"scripts/release/v1_0/build-roadmap-schema-closure-v2.py",
		"scripts/release/v1_0/p74_exact_draft202012_v1.py",
	}
	for _, relative := range paths {
		source := filepath.Join(sourceRoot, filepath.FromSlash(relative))
		destination := filepath.Join(destinationRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatalf("mkdir fixture: %v", err)
		}
		payload, err := os.ReadFile(source)
		if err != nil {
			t.Fatalf("read fixture input: %v", err)
		}
		mode := os.FileMode(0o644)
		if relative == "docs/contracts/release/archive/"+
			"v1-roadmap-historical-capture-receipt.v1.json" {
			mode = 0o444
		} else if relative == "docs/contracts/release/archive/"+
			"v1-roadmap-historical-schema-store.v2.json" {
			mode = 0o600
		}
		if err := os.WriteFile(destination, payload, mode); err != nil {
			t.Fatalf("write fixture input: %v", err)
		}
	}
	ensureTestAuthorityPublicationLock(t, destinationRoot)
	lockPath := filepath.Join(
		destinationRoot,
		filepath.FromSlash(testAuthorityPublicationLockPath),
	)
	if err := os.Chmod(lockPath, 0o644); err != nil {
		t.Fatalf("set historical fixture lock mode: %v", err)
	}
	runBuilder := func(relative string) {
		t.Helper()
		builder := filepath.Join(destinationRoot, filepath.FromSlash(relative))
		command := exec.Command(
			"python3", "-B", builder, "--root", destinationRoot, "--write",
		)
		command.Dir = destinationRoot
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("materialize %s fixture: %v\n%s", relative, err, output)
		}
	}
	runBuilder("scripts/release/v1_0/build-roadmap-schema-closure-v3.py")
	dynamicReceipt := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v2.json",
	)
	dynamicManifest := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v3.json",
	)
	receiptDigest := sha256.Sum256(dynamicReceipt)
	manifestDigest := sha256.Sum256(dynamicManifest)
	v4Path := filepath.Join(
		destinationRoot,
		"scripts/release/v1_0/build-roadmap-schema-closure-v4.py",
	)
	v4Raw, err := os.ReadFile(v4Path)
	if err != nil {
		t.Fatal(err)
	}
	v4Raw = bytes.ReplaceAll(
		v4Raw,
		[]byte("c39900d20a186db74361210e803103ac04e08ff7cb2973011c9b9ed34b53e522"),
		[]byte(hex.EncodeToString(receiptDigest[:])),
	)
	v4Raw = bytes.ReplaceAll(
		v4Raw,
		[]byte("36f91061b0fb0d35f74f3b8f74d7cc1a0347dc51d9e95afe44e2392547aeb2fb"),
		[]byte(hex.EncodeToString(manifestDigest[:])),
	)
	if err := os.WriteFile(v4Path, v4Raw, 0o644); err != nil {
		t.Fatal(err)
	}
	runBuilder("scripts/release/v1_0/build-roadmap-schema-closure-v4.py")
	predecessorReceipt := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v3.json",
	)
	predecessorManifest := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v4.json",
	)
	var predecessorReceiptIdentity struct {
		CaptureReceiptID string `json:"capture_receipt_id"`
	}
	var predecessorManifestIdentity struct {
		StoreID string `json:"store_id"`
	}
	if err := json.Unmarshal(predecessorReceipt, &predecessorReceiptIdentity); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(predecessorManifest, &predecessorManifestIdentity); err != nil {
		t.Fatal(err)
	}
	predecessorReceiptDigest := sha256.Sum256(predecessorReceipt)
	predecessorManifestDigest := sha256.Sum256(predecessorManifest)
	predecessorReceiptSchema := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v3.schema.json",
	)
	predecessorManifestSchema := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v4.schema.json",
	)
	predecessorReceiptSchemaDigest := sha256.Sum256(predecessorReceiptSchema)
	predecessorManifestSchemaDigest := sha256.Sum256(predecessorManifestSchema)
	v5Path := filepath.Join(
		destinationRoot,
		"scripts/release/v1_0/build-roadmap-schema-closure-v5.py",
	)
	v5Raw, err := os.ReadFile(v5Path)
	if err != nil {
		t.Fatal(err)
	}
	replacements := []struct{ oldValue, newValue string }{
		{
			"12b3cccbffae2f016f0371817880ec4d" +
				"a0d8208027be54f23d373888aa31aaa8",
			hex.EncodeToString(predecessorReceiptSchemaDigest[:]),
		},
		{
			"a009a31d26da93955a1f27b4f422b51f" +
				"4fdef9bc2bf4ea3fb3d0a2c5f7dbba48",
			hex.EncodeToString(predecessorReceiptDigest[:]),
		},
		{
			"39f8d06f230a7c3c9a53d1288a089c34" +
				"535ee2828d988a5fbc555b782b2949a1",
			hex.EncodeToString(predecessorManifestSchemaDigest[:]),
		},
		{
			"03f7802446ea9252649268c782fbc1166" +
				"ae20a6c6e973f2a715eecf3e86561a3",
			hex.EncodeToString(predecessorManifestDigest[:]),
		},
		{
			"07f89f92feb3abe4817d3ad12e281336" +
				"9a942040f8cdb71f2fabfa2a4a415c4d",
			predecessorReceiptIdentity.CaptureReceiptID,
		},
		{
			"940029d7cb58eb48b6a45c11746e3fd1d" +
				"a7a09106ef2144c02e43a0827a2ff6b",
			predecessorManifestIdentity.StoreID,
		},
	}
	for _, replacement := range replacements {
		v5Raw = bytes.ReplaceAll(
			v5Raw,
			[]byte(replacement.oldValue),
			[]byte(replacement.newValue),
		)
	}
	if err := os.WriteFile(v5Path, v5Raw, 0o644); err != nil {
		t.Fatal(err)
	}
	v5Digest := sha256.Sum256(v5Raw)
	v5Command := exec.Command(
		"/usr/bin/python3.14", "-I", "-S", "-B", v5Path,
		"--root", destinationRoot,
		"--entrypoint-sha256", hex.EncodeToString(v5Digest[:]), "--write",
	)
	v5Command.Dir = destinationRoot
	if output, err := v5Command.CombinedOutput(); err != nil {
		t.Fatalf("materialize v5 fixture: %v\n%s", err, output)
	}
	raw := roadmapManifest(t, destinationRoot, historicalSchemaStorePath)
	return destinationRoot, raw
}

func TestRoadmapHistoricalV1ReconstructsCanonicalCASStore(t *testing.T) {
	t.Parallel()
	rootPath, raw := materializeRoadmapStoreFixture(t)
	root := openRoadmapRoot(t, rootPath)
	store, err := roadmapschemastore.NewHistoricalV1(
		root, raw, historicalTestAuthority(raw),
	)
	if err != nil {
		t.Fatalf("NewHistoricalV1: %v", err)
	}
	if len(store.StoreID()) != 64 {
		t.Fatalf("StoreID length = %d, want 64", len(store.StoreID()))
	}
	if _, err := store.ValidateFixture(); err != nil {
		t.Fatalf("ValidateFixture: %v", err)
	}
	var memberIdentity struct {
		Members []struct {
			SchemaID string `json:"schema_id"`
		} `json:"members"`
	}
	if err := json.Unmarshal(raw, &memberIdentity); err != nil {
		t.Fatal(err)
	}
	replay, err := store.Replay(memberIdentity.Members[0].SchemaID)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if replay.Schema != "tetra.v1.roadmap.historical-replay-result.v1" ||
		replay.ReplayResult != "PASS" || replay.PromotionEligible || replay.SealEligible {
		t.Fatalf("invalid HistoricalV1 PASS result: %+v", replay)
	}
	if replay.DiagnosticSetSHA256 != testEmptyDiagnosticSetID() {
		t.Fatal("historical PASS diagnostic set is not the empty framed set")
	}
	preimage := map[string]any{
		"schema":                replay.Schema,
		"historical_store_id":   replay.HistoricalStoreID,
		"archive_object_id":     replay.ArchiveObjectID,
		"original_path":         replay.OriginalPath,
		"instance_sha256":       replay.InstanceSHA256,
		"aggregate_schema_id":   replay.AggregateSchemaID,
		"replay_result":         replay.ReplayResult,
		"diagnostic_set_sha256": replay.DiagnosticSetSHA256,
		"promotion_eligible":    replay.PromotionEligible,
		"seal_eligible":         replay.SealEligible,
	}
	if replay.ResultID != testResultObjectID(
		t, "tetra.v1.roadmap.historical-replay-result.v1", preimage,
	) {
		t.Fatal("HistoricalV1 result_id mismatch")
	}
	failed, err := store.Replay("https://tetra.invalid/schema/absent")
	if err == nil || failed != (roadmapschemastore.HistoricalV1ReplayResult{}) {
		t.Fatalf("failed replay returned a result: %+v, %v", failed, err)
	}
	t.Cleanup(func() { _ = store.Close() })
}

func TestRoadmapHistoricalV1HasNoCurrentInstallOrConversionSurface(t *testing.T) {
	type historicalContract interface {
		StoreID() string
		Resolve(string) ([]byte, error)
		Replay(string) (roadmapschemastore.HistoricalV1ReplayResult, error)
		ValidateFixture() ([]byte, error)
		Close() error
	}
	var _ historicalContract = (*roadmapschemastore.HistoricalV1)(nil)
	typed := reflect.TypeOf((*roadmapschemastore.HistoricalV1)(nil))
	for _, forbidden := range []string{"Install", "Promote", "Convert", "Seal"} {
		if _, exists := typed.MethodByName(forbidden); exists {
			t.Fatalf("HistoricalV1 exposes forbidden method %s", forbidden)
		}
	}
}

func TestRoadmapHistoricalV1RejectsMixedGenerationDigestPathCountOrderAndCAS(t *testing.T) {
	t.Parallel()
	sourceRoot := repoRoot(t)
	raw := roadmapManifest(t, sourceRoot, historicalSchemaStorePath)
	ranges := arrayObjectRanges(t, raw, "members")
	firstMember := raw[ranges[0][0]:ranges[0][1]]
	var first struct {
		PayloadSHA256 string `json:"payload_sha256"`
	}
	if err := json.Unmarshal(firstMember, &first); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"mode":       replaceOnce(t, raw, `"mode": "HISTORICAL_V1"`, `"mode": "CURRENT_V2"`),
		"generation": replaceOnce(t, raw, `"generation": 1`, `"generation": 2`),
		"count":      replaceOnce(t, raw, `"fixture_count": 1`, `"fixture_count": 0`),
		"path": replaceOnce(t, raw,
			"v1-roadmap-execution-kernel.v1.schema.json",
			"v1-roadmap-execution-kernel.v2.schema.json"),
		"aggregate identity": replaceOnce(t, raw,
			`"schema_id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel"`,
			`"schema_id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v2"`),
		"digest": replaceOnce(t, raw, first.PayloadSHA256, "0"+first.PayloadSHA256[1:]),
		"order":  swapFirstTwoArrayObjects(t, raw, "members"),
		"member key order": replaceOnce(t, raw,
			"      \"ordinal\": 1,\n"+
				"      \"original_path\": \"docs/contracts/release/"+
				"v1-roadmap-execution-kernel.v1.schema.json\",",
			"      \"original_path\": \"docs/contracts/release/"+
				"v1-roadmap-execution-kernel.v1.schema.json\",\n"+
				"      \"ordinal\": 1,"),
	}
	for name, mutated := range cases {
		t.Run(name, func(t *testing.T) {
			root := openRoadmapRoot(t, sourceRoot)
			if _, err := roadmapschemastore.NewHistoricalV1(
				root, mutated, historicalTestAuthority(mutated),
			); err == nil {
				t.Fatal("mutation accepted")
			}
		})
	}

	t.Run("CAS payload", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		paths := decodeHistoricalPaths(t, temporaryRaw)
		target := filepath.Join(
			temporaryRoot,
			filepath.FromSlash(paths.Members[0].ArchiveObjectPath),
		)
		if err := os.Chmod(target, 0o644); err != nil {
			t.Fatal(err)
		}
		payload, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		payload[0] ^= 1
		if err := os.WriteFile(target, payload, 0o444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, 0o444); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("CAS mutation accepted")
		}
	})

	t.Run("CAS xattr", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		paths := decodeHistoricalPaths(t, temporaryRaw)
		target := filepath.Join(
			temporaryRoot,
			filepath.FromSlash(paths.Members[0].ArchiveObjectPath),
		)
		if err := os.Chmod(target, 0o644); err != nil {
			t.Fatal(err)
		}
		err := syscall.Setxattr(target, "user.p420-substitution", []byte("1"), 0)
		if err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
			t.Skipf("filesystem has no xattr support: %v", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, 0o444); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("CAS xattr mutation accepted")
		}
	})

	t.Run("CAS symlink", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		paths := decodeHistoricalPaths(t, temporaryRaw)
		target := filepath.Join(
			temporaryRoot,
			filepath.FromSlash(paths.Members[0].ArchiveObjectPath),
		)
		retained := target + ".retained"
		if err := os.Rename(target, retained); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(retained, target); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("CAS symlink substitution accepted")
		}
	})

	t.Run("CAS extra hardlink", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		paths := decodeHistoricalPaths(t, temporaryRaw)
		target := filepath.Join(
			temporaryRoot,
			filepath.FromSlash(paths.Members[0].ArchiveObjectPath),
		)
		if err := os.Link(target, target+".alias"); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("CAS extra hardlink accepted")
		}
	})

	t.Run("capture receipt substitution", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		receipt := filepath.Join(
			temporaryRoot,
			"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v3.json",
		)
		payload, err := os.ReadFile(receipt)
		if err != nil {
			t.Fatal(err)
		}
		payload = replaceOnce(t, payload, `"result": "PASS"`, `"result": "FAIL"`)
		if err := os.Chmod(receipt, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(receipt, payload, 0o444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(receipt, 0o444); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("capture receipt substitution accepted")
		}
	})

	t.Run("CAS lock substitution", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		lock := filepath.Join(
			temporaryRoot,
			"docs/contracts/release/archive/roadmap-schema-v1/objects/sha256/"+
				".historical-capture-create.v1.lock",
		)
		if err := os.WriteFile(lock, []byte("foreign\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("CAS lock substitution accepted")
		}
	})

	t.Run("failed candidate substitution", func(t *testing.T) {
		temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
		failed := filepath.Join(
			temporaryRoot,
			"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v4.json",
		)
		payload, err := os.ReadFile(failed)
		if err != nil {
			t.Fatal(err)
		}
		payload = append(payload, '\n')
		if err := os.Chmod(failed, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(failed, payload, 0o444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(failed, 0o444); err != nil {
			t.Fatal(err)
		}
		root := openRoadmapRoot(t, temporaryRoot)
		if _, err := roadmapschemastore.NewHistoricalV1(
			root, temporaryRaw, historicalTestAuthority(temporaryRaw),
		); err == nil {
			t.Fatal("failed candidate substitution accepted")
		}
	})

	for _, mutation := range []string{"content", "mode"} {
		t.Run("controller source "+mutation, func(t *testing.T) {
			temporaryRoot, temporaryRaw := materializeRoadmapStoreFixture(t)
			helper := filepath.Join(
				temporaryRoot,
				"scripts/release/v1_0/roadmap_schema_stores_v2.py",
			)
			if mutation == "content" {
				payload, err := os.ReadFile(helper)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(helper, append(payload, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Chmod(helper, 0o600); err != nil {
				t.Fatal(err)
			}
			root := openRoadmapRoot(t, temporaryRoot)
			if _, err := roadmapschemastore.NewHistoricalV1(
				root, temporaryRaw, historicalTestAuthority(temporaryRaw),
			); err == nil {
				t.Fatal("controller source substitution accepted")
			}
		})
	}
}

func TestRoadmapHistoricalV1RejectsMutableCanonicalSlotSubstitution(t *testing.T) {
	t.Parallel()
	temporaryRoot, raw := materializeRoadmapStoreFixture(t)
	paths := decodeHistoricalPaths(t, raw)
	for _, row := range paths.Members {
		destination := filepath.Join(temporaryRoot, filepath.FromSlash(row.OriginalPath))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte(`{"generation":"v2-substitute"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := openRoadmapRoot(t, temporaryRoot)
	store, err := roadmapschemastore.NewHistoricalV1(
		root, raw, historicalTestAuthority(raw),
	)
	if err == nil {
		_ = store.Close()
		t.Fatal("historical construction accepted mutable live-source substitution")
	}
}

func TestRoadmapSchemaStoreConstructorsAreGenerationDisjoint(t *testing.T) {
	rootPath := repoRoot(t)
	root := openRoadmapRoot(t, rootPath)
	current := roadmapManifest(t, rootPath, currentSchemaStorePath)
	historical := roadmapManifest(t, rootPath, historicalSchemaStorePath)
	if _, err := roadmapschemastore.NewCurrentV2(
		root, historical, currentTestAuthority(historical),
	); err == nil {
		t.Fatal("CurrentV2 accepted HistoricalV1 manifest")
	}
	if _, err := roadmapschemastore.NewHistoricalV1(
		root, current, historicalTestAuthority(current),
	); err == nil {
		t.Fatal("HistoricalV1 accepted CurrentV2 manifest")
	}
	failedCandidateV3 := roadmapManifest(
		t, rootPath,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v3.json",
	)
	if _, err := roadmapschemastore.NewHistoricalV1(
		root, failedCandidateV3, historicalTestAuthority(failedCandidateV3),
	); err == nil {
		t.Fatal("HistoricalV1 accepted superseded v3 failed candidate")
	}
	failedCandidateV2 := roadmapManifest(
		t, rootPath,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.json",
	)
	if _, err := roadmapschemastore.NewHistoricalV1(
		root, failedCandidateV2, historicalTestAuthority(failedCandidateV2),
	); err == nil {
		t.Fatal("HistoricalV1 accepted superseded v2 failed candidate")
	}
}

func TestRoadmapSchemaStoresRejectSelfConsistentForgeOutsideCallerAuthority(t *testing.T) {
	rootPath := repoRoot(t)
	root := openRoadmapRoot(t, rootPath)
	tests := []struct {
		name       string
		path       string
		domain     string
		oldClaim   string
		newClaim   string
		historical bool
	}{
		{
			name: "current", path: currentSchemaStorePath,
			domain:   "tetra.v1.roadmap.current-schema-store.v2",
			oldClaim: "NO_RELEASE_PROMOTION", newClaim: "FORGED_RELEASE_PROMOTION",
		},
		{
			name: "historical", path: historicalSchemaStorePath,
			domain:   "tetra.v1.roadmap.historical-schema-store.v5",
			oldClaim: "NO_RELEASE_PROMOTION", newClaim: "FORGED_RELEASE_PROMOTION",
			historical: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := roadmapManifest(t, rootPath, test.path)
			currentAuthority := currentTestAuthority(raw)
			historicalAuthority := historicalTestAuthority(raw)
			mutated := replaceOnce(t, raw, test.oldClaim, test.newClaim)
			var manifest map[string]any
			if err := json.Unmarshal(mutated, &manifest); err != nil {
				t.Fatal(err)
			}
			oldStoreID, ok := manifest["store_id"].(string)
			if !ok {
				t.Fatal("store_id is absent")
			}
			delete(manifest, "store_id")
			newStoreID := testResultObjectID(t, test.domain, manifest)
			mutated = replaceOnce(t, mutated, oldStoreID, newStoreID)
			if test.historical {
				if _, err := roadmapschemastore.NewHistoricalV1(
					root, mutated, historicalAuthority,
				); err == nil {
					t.Fatal("caller-authority-external historical forge accepted")
				}
				return
			}
			if _, err := roadmapschemastore.NewCurrentV2(
				root, mutated, currentAuthority,
			); err == nil {
				t.Fatal("caller-authority-external current forge accepted")
			}
		})
	}
}
