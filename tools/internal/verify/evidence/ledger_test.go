package evidence

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLedgerAndChildrenFailClosed(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "module.tetra"), []byte("module"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := "./compiler/example/TestA"
	child := Digest([]byte("child"))
	file := Digest([]byte("module"))
	row := fmt.Sprintf(`{"schema":"tetra.test.entry-ledger.v1","test":%q,`+
		`"entry":"Build","input_digest":%q,"env_digest":%q,"reason":"",`+
		`"unrecordable":false,"output_digests":{"executable":%q},`+
		`"build":{"files":[{"class":"image","path":"module.tetra","digest":%q}]}}`+"\n",
		id, file, file, child, file)
	ledger, err := ReadLedger([]byte(row), id, root)
	if err != nil || !ledger.Complete || len(ledger.Modules) != 1 {
		t.Fatalf("ledger = %+v, %v", ledger, err)
	}
	testBinary := Digest([]byte("test"))
	trace := TraceReport{Schema: "tetra.verify.process-trace.v1", Complete: true,
		Executions: []Execution{{PID: 1, Digest: testBinary}, {PID: 2, Digest: child}}}
	if err := KnownChildren(trace, testBinary, ledger); err != nil {
		t.Fatal(err)
	}
	trace.ForksWithoutExec = 1
	if err := KnownChildren(trace, testBinary, ledger); err != nil {
		t.Fatalf("a traced child that did not exec was refused: %v", err)
	}
	trace.ForksWithoutExec = 0
	trace.Executions[1].Digest = Digest([]byte("unlisted"))
	if err := KnownChildren(trace, testBinary, ledger); err == nil {
		t.Fatal("accepted unlisted child")
	}
	if _, err := ReadLedger([]byte(row[:len(row)-1]), id, root); err == nil {
		t.Fatal("accepted incomplete ledger")
	}
	if _, err := ReadLedger([]byte(row), "./other/TestA", root); err == nil {
		t.Fatal("merged same bare name across packages")
	}
	if err := os.WriteFile(filepath.Join(root, "module.tetra"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLedger([]byte(row), id, root); err == nil {
		t.Fatal("accepted changed compiler input")
	}
}

func TestLedgerUnrecordableEntryWithoutInputDigest(t *testing.T) {
	root := t.TempDir()
	id := "./compiler/example/TestA"
	digest := Digest([]byte("environment"))
	for _, test := range []struct {
		name, inputDigest, reason string
		unrecordable, invalid     bool
	}{
		{"unrecordable", "", "entry replay is not implemented", true, false},
		{"recordable without digest", "", "", false, true},
		{"unrecordable without reason", "", "", true, true},
		{"unrecordable with malformed digest", "invalid", "not captured", true, true},
		{"unrecordable with digest", digest, "not captured", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := fmt.Sprintf(`{"schema":"tetra.test.entry-ledger.v1","test":%q,`+
				`"entry":"Parse","input_digest":%q,"env_digest":%q,"reason":%q,`+
				`"unrecordable":%t,"output_digests":{}}`+"\n",
				id, test.inputDigest, digest, test.reason, test.unrecordable)
			ledger, err := ReadLedger([]byte(row), id, root)
			if test.invalid {
				if err == nil {
					t.Fatal("accepted a malformed ledger entry")
				}
				return
			}
			if err != nil || ledger.Complete ||
				ledger.Reason != "compiler entry is unrecordable or lacks a build input list" {
				t.Fatalf("unrecordable ledger = %+v, %v", ledger, err)
			}
		})
	}
}
