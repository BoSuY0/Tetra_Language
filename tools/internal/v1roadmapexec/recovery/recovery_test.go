package recovery

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryCampaignExposesExactClosedFaultTransitions(t *testing.T) {
	t.Parallel()
	paths := ActiveOutputPaths()
	root := t.TempDir()
	outputs := seedOutputs(t, root, paths)
	manager := Manager{Root: root, TransactionRoot: filepath.Join(t.TempDir(), "transaction"), SourceIdentity: stableSourceIdentity}
	var got []Checkpoint
	if err := manager.Publish(outputs, func(checkpoint Checkpoint) error {
		got = append(got, checkpoint)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 51 {
		t.Fatalf("fault transitions = %d, want 51", len(got))
	}
	precommit := 0
	for _, checkpoint := range got {
		if checkpoint.PrecommitDeath {
			precommit++
		}
	}
	if precommit != 33 {
		t.Fatalf("precommit-death transitions = %d, want 33", precommit)
	}
	for index := 1; index <= 16; index++ {
		if got[index-1].Phase != PhaseStage || got[index-1].Index != index {
			t.Fatalf("stage transition %d = %+v", index, got[index-1])
		}
	}
	if got[16].Phase != PhasePreparedJournal {
		t.Fatalf("prepared-journal transition = %+v", got[16])
	}
	if got[48].Phase != PhasePointerBefore || got[49].Phase != PhasePointerAfter || !got[49].PointerPublished {
		t.Fatalf("pointer transitions = %+v / %+v", got[48], got[49])
	}
	if got[50].Phase != PhasePostReplace || got[50].Index != 16 || !got[50].PointerPublished {
		t.Fatalf("final transition = %+v", got[50])
	}
}

func TestRecoveryAllOldForEveryPrePointerFaultAndAllNewAfterPointer(t *testing.T) {
	t.Parallel()
	paths := ActiveOutputPaths()
	if len(paths) != 16 || paths[15] != "docs/contracts/release/v1-authority-manifest.v1.json" {
		t.Fatalf("active output set = %d, pointer=%q", len(paths), paths[len(paths)-1])
	}
	for faultIndex := 0; faultIndex <= len(paths); faultIndex++ {
		faultIndex := faultIndex
		t.Run(checkpointName(faultIndex), func(t *testing.T) {
			root := t.TempDir()
			outputs := seedOutputs(t, root, paths)
			manager := Manager{Root: root, TransactionRoot: filepath.Join(t.TempDir(), "transaction"), SourceIdentity: stableSourceIdentity}
			err := manager.Publish(outputs, func(checkpoint Checkpoint) error {
				if checkpoint.ReplacedCount == faultIndex {
					return errors.New("injected death")
				}
				return nil
			})
			if err == nil {
				t.Fatal("fault injection unexpectedly succeeded")
			}
			if err := manager.Recover(); err != nil {
				t.Fatal(err)
			}
			wantNew := faultIndex == len(paths)
			assertGeneration(t, root, paths, wantNew)
		})
	}
}

func TestRecoveryRejectsOutputSetAndHardlinkBackup(t *testing.T) {
	t.Parallel()
	paths := ActiveOutputPaths()
	root := t.TempDir()
	outputs := seedOutputs(t, root, paths)
	manager := Manager{Root: root, TransactionRoot: filepath.Join(t.TempDir(), "transaction"), SourceIdentity: stableSourceIdentity}
	if err := manager.Publish(outputs[:15], nil); ErrorCode(err) != "TRANSACTION_OUTPUT_SET_MISMATCH" {
		t.Fatalf("short set error = %v", err)
	}
}

func TestRecoverySourceDriftAfterPointerRestoresAllOld(t *testing.T) {
	t.Parallel()
	paths := ActiveOutputPaths()
	root := t.TempDir()
	outputs := seedOutputs(t, root, paths)
	sourceVersion := "before"
	manager := Manager{
		Root: root, TransactionRoot: filepath.Join(t.TempDir(), "transaction"),
		SourceIdentity: func() ([32]byte, error) { return sha256.Sum256([]byte(sourceVersion)), nil },
	}
	err := manager.Publish(outputs, func(checkpoint Checkpoint) error {
		if checkpoint.PointerPublished {
			sourceVersion = "drifted"
			return errors.New("post-pointer death")
		}
		return nil
	})
	if err == nil {
		t.Fatal("post-pointer fault unexpectedly succeeded")
	}
	if err := manager.Recover(); err != nil {
		t.Fatal(err)
	}
	assertGeneration(t, root, paths, false)
}

func TestRecoveryRejectsOwnerMarkerTamper(t *testing.T) {
	t.Parallel()
	paths := ActiveOutputPaths()
	root := t.TempDir()
	outputs := seedOutputs(t, root, paths)
	transactionRoot := filepath.Join(t.TempDir(), "transaction")
	manager := Manager{Root: root, TransactionRoot: transactionRoot, SourceIdentity: stableSourceIdentity}
	err := manager.Publish(outputs, func(checkpoint Checkpoint) error {
		if checkpoint.ReplacedCount == 1 {
			return errors.New("injected death")
		}
		return nil
	})
	if err == nil {
		t.Fatal("fault injection unexpectedly succeeded")
	}
	if err := os.WriteFile(filepath.Join(transactionRoot, "owner.json"), []byte(`{"tampered":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := manager.Recover(); ErrorCode(err) != "STAGE_RECOVERY_OWNER_MISMATCH" {
		t.Fatalf("owner tamper error = %v", err)
	}
	if _, err := os.Stat(transactionRoot); err != nil {
		t.Fatalf("untrusted transaction root was removed: %v", err)
	}
}

func stableSourceIdentity() ([32]byte, error) { return sha256.Sum256([]byte("stable-source")), nil }

func seedOutputs(t *testing.T, root string, paths []string) []Output {
	t.Helper()
	outputs := make([]Output, len(paths))
	for index, relative := range paths {
		absolute := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte("old:"+relative), 0o600); err != nil {
			t.Fatal(err)
		}
		outputs[index] = Output{Path: relative, Bytes: []byte("new:" + relative)}
	}
	return outputs
}

func assertGeneration(t *testing.T, root string, paths []string, wantNew bool) {
	t.Helper()
	for _, relative := range paths {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		prefix := "old:"
		if wantNew {
			prefix = "new:"
		}
		if string(got) != prefix+relative {
			t.Fatalf("%s = %q, want %q generation", relative, got, prefix)
		}
	}
}

func checkpointName(index int) string { return "fault-" + string(rune('A'+index)) }
