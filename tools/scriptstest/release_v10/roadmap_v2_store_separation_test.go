package release_v10

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"tetra_language/tools/internal/roadmapschemastore"

	"tetra_language/tools/internal/releasefixture"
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

func TestRoadmapHistoricalV1ReconstructsCanonicalCASStore(t *testing.T) {
	t.Parallel()
	rootPath, raw := releasefixture.RoadmapStore(t)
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
	sourceRoot := releasefixture.Root(t, "roadmap")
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
		temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
			temporaryRoot, temporaryRaw := releasefixture.RoadmapStore(t)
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
	temporaryRoot, raw := releasefixture.RoadmapStore(t)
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
	rootPath := releasefixture.Root(t, "roadmap")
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
	rootPath := releasefixture.Root(t, "roadmap")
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
