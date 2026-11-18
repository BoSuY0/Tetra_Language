package full

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"tetra_language/tools/internal/verify/proof"
)

func TestAuditDisableSurvivesRestartAndMarksReceipts(t *testing.T) {
	dir := t.TempDir()
	store := AuditStore{Dir: dir}
	for run, rules := range map[string][]proof.Rule{
		"one": {proof.EqualOutput}, "two": {proof.EqualOutput, proof.Unreached},
		"other": {proof.Unreached},
	} {
		if err := store.RegisterUse(run, rules); err != nil {
			t.Fatal(err)
		}
	}
	regression := AuditRegression{Rule: proof.EqualOutput, RunID: "audit-1", AnchorID: "cold-1",
		TestID: "pkg/TestSeeded", Seed: 17, Detail: "fresh execution failed"}
	if err := store.Disable(regression); err != nil {
		t.Fatal(err)
	}
	store = AuditStore{Dir: dir}
	disabled, err := store.Disabled()
	if err != nil || !disabled[proof.EqualOutput] || disabled[proof.Unreached] {
		t.Fatalf("disabled set: %v, %v", disabled, err)
	}
	for _, run := range []string{"one", "two"} {
		marked, err := store.Affected(run)
		if err != nil || !reflect.DeepEqual(marked, []proof.Rule{proof.EqualOutput}) {
			t.Fatalf("marked %s: %v, %v", run, marked, err)
		}
	}
	if marked, err := store.Affected("other"); err != nil || len(marked) != 0 {
		t.Fatalf("unaffected receipt: %v, %v", marked, err)
	}
	if err := store.RegisterUse("late", []proof.Rule{proof.EqualOutput}); err == nil {
		t.Fatal("disabled rule was accepted after restart")
	}
	if err := store.RegisterUse("one", []proof.Rule{proof.Unreached}); err == nil {
		t.Fatal("new proof use hid a disabled rule already registered for the receipt")
	}
	data, err := os.ReadFile(filepath.Join(dir, "audit-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state auditState
	if err := json.Unmarshal(data, &state); err != nil || len(state.Regressions) != 1 ||
		state.Regressions[0].TestID != regression.TestID || state.Regressions[0].Time.IsZero() {
		t.Fatalf("regression was not persisted: %+v, %v", state.Regressions, err)
	}
}

func TestAuditDisableSerializesConcurrentReceiptUse(t *testing.T) {
	store := AuditStore{Dir: t.TempDir()}
	const count = 24
	var wg sync.WaitGroup
	started := make(chan struct{})
	registered := make([]bool, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-started
			registered[index] = store.RegisterUse(fmt.Sprint(index), []proof.Rule{proof.EqualOutput}) == nil
		}(i)
	}
	close(started)
	err := store.Disable(AuditRegression{Rule: proof.EqualOutput, RunID: "audit", AnchorID: "cold",
		TestID: "test", Detail: "mismatch"})
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	for i, used := range registered {
		marked, err := store.Affected(fmt.Sprint(i))
		if err != nil || used != (len(marked) == 1 && marked[0] == proof.EqualOutput) {
			t.Fatalf("run %d registered=%t marked=%v err=%v", i, used, marked, err)
		}
	}
}

func TestAuditStateCorruptionFailsClosed(t *testing.T) {
	for _, contents := range []string{
		"{broken",
		`{"schema":"tetra.verify.audit-state.v1","uses":{},"affected_receipts":{}}`,
		`{"schema":"tetra.verify.audit-state.v1","uses":{},"affected_receipts":{},` +
			`"disabled":{"N3 equal output":true}}`,
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "audit-state.json")
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		store := AuditStore{Dir: dir}
		if _, err := store.Disabled(); err == nil {
			t.Fatal("corrupt state was treated as an empty disabled set")
		}
		if err := store.RegisterUse("one", []proof.Rule{proof.EqualOutput}); err == nil {
			t.Fatal("corrupt state accepted a proof")
		}
	}
}
