//go:build linux && amd64

package testallcapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

const emptyLogSHA = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

type fixture struct {
	ownerDir, reportDir string
	owner, report       *os.Root
	binding             Binding
	plan                []byte
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{ownerDir: t.TempDir(), reportDir: t.TempDir()}
	if err := os.Chmod(f.ownerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"logs", "shadow-capture"} {
		if err := os.Mkdir(filepath.Join(f.reportDir, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	f.owner, err = os.OpenRoot(f.ownerDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.owner.Close() })
	f.report, err = os.OpenRoot(f.reportDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.report.Close() })
	id := testallplan.Identity{CandidateSHA: strings.Repeat("a", 40), CandidateTree: strings.Repeat(
		"b", 40),
		AttemptID: "test-all-fixture-1", Profile: testallplan.FullProfile, Mode: "full"}
	family := testallplan.ChildFamily{
		ID: "merge.linux-native-reports", ParentStep: "repo test script",
		Protocol: "native-suites-only.v1",
		Required: []testallplan.Child{{ID: "x64-abi", ResultMode: testallplan.ChildNativeReport,
			Target: "linux-x64"}},
	}
	family.RevisionSHA256, err = family.Digest()
	if err != nil {
		t.Fatal(err)
	}
	plan := testallplan.NestedPlan{
		Plan: testallplan.Plan{Identity: id, Schema: testallplan.SchemaV3,
			Platform:       testallplan.FullPlatform,
			ContractSHA256: strings.Repeat("c", 64), RequiredSteps: testallplan.FullStepIDs()},
		NestedInventory: testallplan.NestedInventory{Schema: testallplan.NestedInventorySchema,
			Profile: id.Profile, Platform: testallplan.FullPlatform, ApprovedCommit: id.CandidateSHA,
			ApprovedTree: id.CandidateTree, Families: []testallplan.ChildFamily{family},
			Unresolved: []string{"fixture has no resolved dynamic Go roster"}},
	}
	f.plan = encoded(t, plan)
	f.binding = Binding{Identity: id, PlanSHA256: digest(f.plan),
		ContractSHA256: plan.ContractSHA256, Target: plan.Platform}
	return f
}

func encoded(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "   ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n', '\n')
}

func (f fixture) put(t *testing.T, name string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.reportDir, name), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) terminal(t *testing.T, name, step string, code int, kind, mode, log string,
	logBytes []byte,
	fields map[string]any,
) []byte {
	t.Helper()
	record := map[string]any{
		"schema": "tetra.test-all.capture-terminal.v1", "candidate_sha": f.binding.CandidateSHA,
		"candidate_tree": f.binding.CandidateTree, "attempt_id": f.binding.AttemptID,
		"profile": f.binding.Profile,
		"mode":    f.binding.Mode, "plan_sha256": f.binding.PlanSHA256, "step": step, "exit_code": code,
		"kind": kind, "result_mode": mode, "disposition": "required",
		"log": map[string]string{"status": "bound", "path": log, "sha256": digest(logBytes)},
	}
	for k, v := range fields {
		record[k] = v
	}
	raw := encoded(t, record)
	f.put(t, name, raw)
	return raw
}

func (f fixture) create(t *testing.T) *Sink {
	t.Helper()
	s, err := Create(f.owner, f.binding, f.plan)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func (f fixture) sealed(t *testing.T, s *Sink) (finalIndex, []byte) {
	t.Helper()
	hash, err := s.Seal()
	if err != nil {
		t.Fatal(err)
	}
	raw := f.stored(t, IndexName)
	if hash != digest(raw) {
		t.Fatalf("index digest = %q, want %q", hash, digest(raw))
	}
	var index finalIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	return index, raw
}

func (f fixture) stored(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.ownerDir, f.binding.AttemptID, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func findUnit(t *testing.T, index finalIndex, family, id string) indexedUnit {
	t.Helper()
	for _, row := range index.Units {
		if row.Family == family && row.ID == id {
			return row
		}
	}
	t.Fatalf("unit %q/%q not indexed", family, id)
	return indexedUnit{}
}

func TestOriginalIndexJoinsWrapperBytesAndFrozenRoster(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	const name = "shadow-capture/02-terminal.json"
	const log = "logs/02-host-smoke-linux-x64.log"
	const smokeName = "host-smoke.json"
	smoke := []byte(
		"{\n  \"target\":\"linux-x64\",\"host\":\"linux-x64\",\"cases\":[{\"r" +
			"an\":true}],\"diagnostic\":\"\"\n}\n")
	raw := f.terminal(t, name, "host smoke linux-x64", 0, "smoke-terminal", "run", log, nil,
		map[string]any{"target": "linux-x64", "expected_runtime": true,
			"smoke": map[string]string{"status": "bound", "path": smokeName, "sha256": digest(smoke)}})
	f.put(t, log, nil)
	f.put(t, smokeName, smoke)
	if created, err := s.RecordOriginal(f.report, name); !created || err != nil {
		t.Fatalf("first delivery = %t, %v", created, err)
	}
	if created, err := s.RecordOriginal(f.report, name); created || err != nil {
		t.Fatalf("exact redelivery = %t, %v", created, err)
	}
	indexPath := filepath.Join(f.ownerDir, f.binding.AttemptID, IndexName)
	if _, err := os.Stat(indexPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("index exists before seal: %v", err)
	}
	index, sealed := f.sealed(t, s)
	if index.Binding != f.binding || !bytes.Equal(f.stored(t, index.PlanFile), f.plan) ||
		len(index.Units) != len(testallplan.FullStepIDs())+1 || len(index.InventoryGaps) != 1 {
		t.Fatalf("identity or planned roster differs: %#v", index)
	}
	row := findUnit(t, index, "", "host smoke linux-x64")
	if row.ExitCode == nil || *row.ExitCode != 0 || row.Target != "linux-x64" || row.Conflict ||
		row.Log == nil || row.Log.SHA256 != emptyLogSHA || row.Smoke == nil {
		t.Fatalf("wrapper facts differ: %#v", row)
	}
	for _, item := range []struct {
		ref  original
		name string
		raw  []byte
	}{{row.Terminal, name, raw}, {*row.Log, log, nil}, {*row.Smoke, smokeName, smoke}} {
		if item.ref.Name != item.name || item.ref.SHA256 != digest(item.raw) || item.ref.Missing != "" ||
			!bytes.Equal(f.stored(t, item.ref.StoredAs), item.raw) {
			t.Fatalf("original binding differs: %#v", item.ref)
		}
	}
	child := findUnit(t, index, "merge.linux-native-reports", "x64-abi")
	if child.ExitCode != nil || child.Terminal.Missing != "nested-original-not-supported" {
		t.Fatalf("wrapper supplied a nested process result: %#v", child)
	}
	first, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if created, err := s.RecordOriginal(f.report, name); created || err != nil {
		t.Fatalf("exact post-seal redelivery = %t, %v", created, err)
	}
	_, resealed := f.sealed(t, s)
	second, err := os.Stat(indexPath)
	if err != nil || !os.SameFile(first, second) || !bytes.Equal(sealed, resealed) {
		t.Fatalf("repeat seal replaced the published index: %v", err)
	}
}

func TestOriginalIndexRetainsFailureAcrossMissingEvidenceAndReplay(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	const name = "shadow-capture/01-terminal.json"
	const step = "repo test script"
	const log = "logs/01-repo-test-script.log"
	primary := encoded(t, map[string]any{"step": step, "exit_code": 7,
		"attempt_id":    f.binding.AttemptID,
		"candidate_sha": f.binding.CandidateSHA, "candidate_tree": f.binding.CandidateTree,
		"plan_sha256": f.binding.PlanSHA256, "profile": f.binding.Profile, "mode": f.binding.Mode})
	f.put(t, primaryName, primary)
	if created, err := s.RecordOriginal(f.report, primaryName); !created || err != nil {
		t.Fatalf("primary delivery = %t, %v", created, err)
	}
	failure := f.terminal(t, name, step, 7, "go-suite-terminal", "gate", log, []byte("failed\n"), nil)
	if created, err := s.RecordOriginal(f.report, name); !created || err != nil {
		t.Fatalf("failed terminal delivery = %t, %v", created, err)
	}
	f.put(t, log, []byte("changed delivery\n"))
	if created, err := s.RecordOriginal(f.report, name); created || !errors.Is(err, ErrConflict) {
		t.Fatalf("changed log redelivery = %t, %v", created, err)
	}
	f.terminal(t, name, step, 0, "go-suite-terminal", "gate", log, []byte("changed delivery\n"), nil)
	if created, err := s.RecordOriginal(f.report, name); created || !errors.Is(err, ErrConflict) {
		t.Fatalf("success replay = %t, %v", created, err)
	}
	index, first := f.sealed(t, s)
	row := findUnit(t, index, "", step)
	if row.ExitCode == nil || *row.ExitCode != 7 || !row.Conflict || row.Log == nil ||
		row.Log.Missing != "original-not-delivered" || row.Log.StoredAs != "" ||
		!bytes.Equal(f.stored(t, row.Terminal.StoredAs), failure) {
		t.Fatalf("failure was not retained: %#v", row)
	}
	if index.PrimaryFailure.ExitCode == nil || *index.PrimaryFailure.ExitCode != 7 ||
		!bytes.Equal(f.stored(t, index.PrimaryFailure.Terminal.StoredAs), primary) {
		t.Fatalf("sticky primary was not retained: %#v", index.PrimaryFailure)
	}
	f.terminal(t, "shadow-capture/05-terminal.json", "bootstrap", 0, "terminal", "gate",
		"logs/05-bootstrap.log", nil, nil)
	if created, err := s.RecordOriginal(f.report, "shadow-capture/05-terminal.json"); created ||
		!errors.Is(err, ErrSealed) {
		t.Fatalf("late new evidence = %t, %v", created, err)
	}
	_, second := f.sealed(t, s)
	if !bytes.Equal(first, second) {
		t.Fatal("late delivery changed the index")
	}
}

func TestOriginalIndexKeepsStandalonePrimaryAndMarksAbsentTerminals(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	primary := encoded(t, map[string]any{"step": "bootstrap", "exit_code": 3,
		"attempt_id":    f.binding.AttemptID,
		"candidate_sha": f.binding.CandidateSHA, "candidate_tree": f.binding.CandidateTree,
		"plan_sha256": f.binding.PlanSHA256, "profile": f.binding.Profile, "mode": f.binding.Mode})
	f.put(t, primaryName, primary)
	if _, err := s.RecordOriginal(f.report, primaryName); err != nil {
		t.Fatal(err)
	}
	index, _ := f.sealed(t, s)
	wrapper := findUnit(t, index, "", "bootstrap")
	if wrapper.ExitCode != nil || wrapper.Terminal.Missing != "wrapper-terminal-not-delivered" ||
		index.PrimaryFailure.ID != "bootstrap" || index.PrimaryFailure.ExitCode == nil ||
		*index.PrimaryFailure.ExitCode != 3 || !bytes.Equal(f.stored(t,
		index.PrimaryFailure.Terminal.StoredAs), primary) {
		t.Fatalf("loss of wrapper receipt changed sticky primary: row=%#v primary=%#v", wrapper,
			index.PrimaryFailure)
	}
}

func TestOriginalIndexRequiresPrivateOwnerAndIndependentPin(t *testing.T) {
	f := newFixture(t)
	bad := f.binding
	bad.CandidateTree = strings.Repeat("d", 40)
	if _, err := Create(f.owner, bad, f.plan); err == nil {
		t.Fatal("mismatching tree accepted")
	}
	if err := os.Chmod(f.ownerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(f.owner, f.binding, f.plan); err == nil {
		t.Fatal("nonprivate root accepted")
	}
	if err := os.Chmod(f.ownerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := f.create(t)
	if _, err := Create(f.owner, f.binding, f.plan); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate attempt acquired: %v", err)
	}
	f.terminal(t, "shadow-capture/08-terminal.json", "bootstrap", 0, "terminal", "gate",
		"logs/08-bootstrap.log", nil,
		map[string]any{"exit_code": nil})
	if created, err := s.RecordOriginal(f.report, "shadow-capture/08-terminal.json"); created ||
		err == nil {
		t.Fatalf("terminal without code = %t, %v", created, err)
	}
	index, _ := f.sealed(t, s)
	wrapper := findUnit(t, index, "", "bootstrap")
	if wrapper.ExitCode != nil || wrapper.Terminal.Missing != "wrapper-terminal-not-delivered" {
		t.Fatalf("absent code became an observation: %#v", wrapper)
	}
}

func TestOriginalIndexMarksLossInOwnerStoreWithoutDroppingExit(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	const name = "shadow-capture/03-terminal.json"
	const log = "logs/03-bootstrap.log"
	logBytes := []byte("bootstrap failed\n")
	raw := f.terminal(t, name, "bootstrap", 1, "terminal", "gate", log, logBytes, nil)
	f.put(t, log, logBytes)
	if _, err := s.RecordOriginal(f.report, name); err != nil {
		t.Fatal(err)
	}
	storedLog := retained(log, digest(logBytes)).StoredAs
	if err := os.Remove(filepath.Join(f.ownerDir, f.binding.AttemptID, storedLog)); err != nil {
		t.Fatal(err)
	}
	index, _ := f.sealed(t, s)
	row := findUnit(t, index, "", "bootstrap")
	if row.ExitCode == nil || *row.ExitCode != 1 || row.Log == nil ||
		row.Log.Missing != "stored-original-missing" || row.Log.Name != log ||
		row.Log.SHA256 != digest(logBytes) || row.Log.StoredAs != "" ||
		!bytes.Equal(f.stored(t, row.Terminal.StoredAs), raw) {
		t.Fatalf("stored log loss changed the terminal: %#v", row)
	}
}

func TestOriginalIndexPreservesObservedFailureOnStorageConflict(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	const name = "shadow-capture/03-terminal.json"
	const log = "logs/03-bootstrap.log"
	logBytes := []byte("bootstrap failed\n")
	terminal := f.terminal(t, name, "bootstrap", 4, "terminal", "gate", log, logBytes, nil)
	f.put(t, log, logBytes)
	store := filepath.Join(f.ownerDir, f.binding.AttemptID)
	if err := os.WriteFile(filepath.Join(store, "sha256-"+digest(logBytes)), []byte(
		"earlier bytes"), 0o400); err != nil {
		t.Fatal(err)
	}
	if observed, err := s.RecordOriginal(f.report, name); !observed || !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting storage = %t, %v", observed, err)
	}
	index, _ := f.sealed(t, s)
	row := findUnit(t, index, "", "bootstrap")
	if row.ExitCode == nil || *row.ExitCode != 4 || !row.Conflict || row.Log == nil ||
		row.Log.Missing != "stored-digest-mismatch" || row.Log.StoredAs != "" ||
		!bytes.Equal(f.stored(t, row.Terminal.StoredAs), terminal) {
		t.Fatalf("storage failure changed the terminal facts: %#v", row)
	}
}

func TestOriginalIndexRedeliveryKeepsRetainedBytesAfterSourceLoss(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	const name = "shadow-capture/04-terminal.json"
	const log = "logs/04-host-smoke-linux-x64.log"
	const smokeName = "host-smoke.json"
	logBytes := []byte("host smoke failed\n")
	smoke := []byte(`{"target":"linux-x64","host":"linux-x64","cases":[{"ran":true}]}`)
	f.terminal(t, name, "host smoke linux-x64", 5, "smoke-terminal", "run", log, logBytes,
		map[string]any{"target": "linux-x64", "expected_runtime": true,
			"smoke": map[string]string{"status": "bound", "path": smokeName, "sha256": digest(smoke)}})
	f.put(t, log, logBytes)
	f.put(t, smokeName, smoke)
	if observed, err := s.RecordOriginal(f.report, name); !observed || err != nil {
		t.Fatalf("first delivery = %t, %v", observed, err)
	}
	for _, originalName := range []string{log, smokeName} {
		if err := os.Remove(filepath.Join(f.reportDir, originalName)); err != nil {
			t.Fatal(err)
		}
	}
	if observed, err := s.RecordOriginal(f.report, name); observed || err != nil {
		t.Fatalf("same terminal after source loss = %t, %v", observed, err)
	}
	index, _ := f.sealed(t, s)
	row := findUnit(t, index, "", "host smoke linux-x64")
	if row.Conflict || row.ExitCode == nil || *row.ExitCode != 5 || row.Log == nil || row.Smoke ==
		nil ||
		row.Log.Missing != "" || row.Smoke.Missing != "" ||
		!bytes.Equal(f.stored(t, row.Log.StoredAs), logBytes) || !bytes.Equal(f.stored(t,
		row.Smoke.StoredAs), smoke) {
		t.Fatalf("source loss changed retained bytes or the failure: %#v", row)
	}
	f.put(t, log, []byte("different bytes after seal"))
	if observed, err := s.RecordOriginal(f.report, name); observed || !errors.Is(err, ErrConflict) {
		t.Fatalf("different available log after seal = %t, %v", observed, err)
	}
}

func TestOriginalIndexRedeliveryFillsOnlyThePinnedLogGap(t *testing.T) {
	f := newFixture(t)
	s := f.create(t)
	const name = "shadow-capture/03-terminal.json"
	const log = "logs/03-bootstrap.log"
	logBytes := []byte("original failure log\n")
	f.terminal(t, name, "bootstrap", 6, "terminal", "gate", log, logBytes, nil)
	if observed, err := s.RecordOriginal(f.report, name); !observed || err != nil {
		t.Fatalf("first delivery with missing log = %t, %v", observed, err)
	}
	f.put(t, log, []byte("different log\n"))
	if observed, err := s.RecordOriginal(f.report, name); observed || !errors.Is(err, ErrConflict) {
		t.Fatalf("different log bytes = %t, %v", observed, err)
	}
	f.put(t, log, logBytes)
	if observed, err := s.RecordOriginal(f.report, name); observed || err != nil {
		t.Fatalf("exact pinned bytes for the missing log = %t, %v", observed, err)
	}
	index, _ := f.sealed(t, s)
	row := findUnit(t, index, "", "bootstrap")
	if !row.Conflict || row.ExitCode == nil || *row.ExitCode != 6 || row.Log == nil ||
		row.Log.Missing != "" || !bytes.Equal(f.stored(t, row.Log.StoredAs), logBytes) {
		t.Fatalf("redelivery lost the original result or previous conflict: %#v", row)
	}
}

func TestOriginalIndexSealRetryRevalidatesRetainedReferences(t *testing.T) {
	for _, loseLog := range []bool{false, true} {
		caseName := "unchanged"
		if loseLog {
			caseName = "retained-log-lost"
		}
		t.Run(caseName, func(t *testing.T) {
			f := newFixture(t)
			s := f.create(t)
			const name = "shadow-capture/03-terminal.json"
			const log = "logs/03-bootstrap.log"
			logBytes := []byte("bootstrap failed\n")
			f.terminal(t, name, "bootstrap", 4, "terminal", "gate", log, logBytes, nil)
			f.put(t, log, logBytes)
			if _, err := s.RecordOriginal(f.report, name); err != nil {
				t.Fatal(err)
			}
			store := filepath.Join(f.ownerDir, f.binding.AttemptID)
			indexName := filepath.Join(store, IndexName)
			prior := []byte("different prior file\n")
			if err := os.WriteFile(indexName, prior, 0o400); err != nil {
				t.Fatal(err)
			}
			if hash, err := s.Seal(); hash != "" || !errors.Is(err, ErrConflict) {
				t.Fatalf("seal with prior name = %q, %v", hash, err)
			}
			if !bytes.Equal(f.stored(t, IndexName), prior) {
				t.Fatal("failed seal replaced the prior name")
			}
			if err := os.Remove(indexName); err != nil {
				t.Fatal(err)
			}
			if !loseLog {
				index, _ := f.sealed(t, s)
				row := findUnit(t, index, "", "bootstrap")
				if row.ExitCode == nil || *row.ExitCode != 4 || row.Log == nil ||
					!bytes.Equal(f.stored(t, row.Log.StoredAs), logBytes) {
					t.Fatalf("unchanged retry lost a retained original: %#v", row)
				}
				return
			}
			if err := os.Remove(filepath.Join(store, "sha256-"+digest(logBytes))); err != nil {
				t.Fatal(err)
			}
			if hash, err := s.Seal(); hash != "" || err == nil || !strings.Contains(err.Error(),
				"retained evidence changed") {
				t.Fatalf("seal retry with a lost retained log = %q, %v", hash, err)
			}
			if _, err := os.Stat(indexName); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("retry published an index after retained loss: %v", err)
			}
		})
	}
}
