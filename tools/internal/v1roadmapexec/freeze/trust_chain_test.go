package freeze

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTrustInputsBundleAndPointerLifecycle(t *testing.T) {
	t.Parallel()
	inputs, err := FinalizeTrustInputs("1", []TrustInputV1{
		{SequenceU64: "1", Locator: trustInputOrder[0].Locator, Kind: trustInputOrder[0].Kind, SHA256: strings.Repeat("11", 32)},
		{SequenceU64: "2", Locator: trustInputOrder[1].Locator, Kind: trustInputOrder[1].Kind, SHA256: strings.Repeat("22", 32)},
		{SequenceU64: "3", Locator: trustInputOrder[2].Locator, Kind: trustInputOrder[2].Kind, SHA256: strings.Repeat("33", 32)},
		{SequenceU64: "4", Locator: trustInputOrder[3].Locator, Kind: trustInputOrder[3].Kind, SHA256: strings.Repeat("44", 32)},
		{SequenceU64: "5", Locator: trustInputOrder[4].Locator, Kind: trustInputOrder[4].Kind, SHA256: strings.Repeat("55", 32)},
		{SequenceU64: "6", Locator: trustInputOrder[5].Locator, Kind: trustInputOrder[5].Kind, SHA256: strings.Repeat("66", 32)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTrustInputs(inputs); err != nil {
		t.Fatalf("trust inputs rejected: %v", err)
	}
	inputsDigest := strings.Repeat("77", 32)
	bundle, err := FinalizeTrustBundle("1", strings.Repeat("a", 40), inputsDigest, inputs.TrustInputRootSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTrustBundle(inputs, inputsDigest, bundle); err != nil {
		t.Fatalf("trust bundle rejected: %v", err)
	}
	receipt, err := ReleaseTrustReady(inputs, bundle, strings.Repeat("88", 32), strings.Repeat("99", 32))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.BoundaryState != TrustReady || !receipt.ProductDispatchEnabled || receipt.ReleaseSequenceU64 != "1" || receipt.AcquireSequenceU64 != "2" {
		t.Fatalf("unexpected pointer receipt: %#v", receipt)
	}
	if err := ValidateAcquire(inputs, inputsDigest, bundle, strings.Repeat("99", 32), receipt); err != nil {
		t.Fatalf("acquire rejected: %v", err)
	}

	mutated := bundle
	mutated.TrustInputRootSHA256 = strings.Repeat("aa", 32)
	if err := ValidateAcquire(inputs, inputsDigest, mutated, strings.Repeat("99", 32), receipt); err == nil {
		t.Fatal("mutated bundle input root was accepted")
	}
	mutatedInputs := inputs
	mutatedInputs.Entries = append([]TrustInputV1(nil), inputs.Entries...)
	mutatedInputs.Entries[0].SHA256 = strings.Repeat("bb", 32)
	if err := ValidateAcquire(mutatedInputs, inputsDigest, bundle, strings.Repeat("99", 32), receipt); err == nil {
		t.Fatal("mutated transitive input was accepted")
	}
}

func TestTrustInputsRejectDuplicateAndReorderedMembers(t *testing.T) {
	entries := make([]TrustInputV1, len(trustInputOrder))
	for index, input := range trustInputOrder {
		entries[index] = TrustInputV1{
			SequenceU64: string(rune('1' + index)), Locator: input.Locator,
			Kind: input.Kind, SHA256: strings.Repeat(string(rune('1'+index)), 64),
		}
	}
	if _, err := FinalizeTrustInputs("1", entries); err != nil {
		t.Fatalf("valid ordered entries rejected: %v", err)
	}
	duplicated := append([]TrustInputV1(nil), entries...)
	duplicated[1] = duplicated[0]
	if _, err := FinalizeTrustInputs("1", duplicated); err == nil {
		t.Fatal("duplicate trust input was accepted")
	}
	reordered := append([]TrustInputV1(nil), entries...)
	reordered[0], reordered[1] = reordered[1], reordered[0]
	if _, err := FinalizeTrustInputs("1", reordered); err == nil {
		t.Fatal("reordered trust inputs were accepted")
	}
}

func TestBundleSourceCommitComesFromBoundLedger(t *testing.T) {
	repo := t.TempDir()
	commit := strings.Repeat("a", 40)
	ledger, err := finalizeLedger(SourceDigestLedgerV1{
		Schema: ledgerSchema, SourceCommit: commit,
		AuthorityManifestSHA256: strings.Repeat("b", 64),
		OrderedEntryCount:       1,
		Entries: []SourceDigestRowV1{{
			Path: "source.go", Kind: "FILE", DigestRule: "SHA256_BYTES",
			BytesU64: "1", SHA256: strings.Repeat("c", 64),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ledgerPath := filepath.Join(repo, filepath.FromSlash(trustInputOrder[0].Locator))
	if err := os.MkdirAll(filepath.Dir(ledgerPath), 0o700); err != nil {
		t.Fatal(err)
	}
	writeCanonicalFreezeTestFile(t, ledgerPath, ledger)
	inputs := TrustInputsV1{Entries: []TrustInputV1{{Locator: trustInputOrder[0].Locator}}}
	got, err := sourceCommitFromTrustInputs(repo, inputs)
	if err != nil {
		t.Fatal(err)
	}
	if got != commit {
		t.Fatalf("source commit = %s, want %s", got, commit)
	}
	ledger.LedgerRootSHA256 = strings.Repeat("d", 64)
	writeCanonicalFreezeTestFile(t, ledgerPath, ledger)
	if _, err := sourceCommitFromTrustInputs(repo, inputs); err == nil {
		t.Fatal("ledger with a forged root was accepted")
	}
}

func TestPublishTrustReadyPointerIsLastAndAcquireValidatesTransitiveInputs(t *testing.T) {
	repo := t.TempDir()
	verification := filepath.Join(repo, "verification")
	if err := os.MkdirAll(verification, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(relative, body string) string {
		t.Helper()
		path := filepath.Join(repo, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ledgerPath := write(trustInputOrder[0].Locator, "ledger\n")
	capsuleManifestPath := write(trustInputOrder[1].Locator, "capsule-manifest\n")
	reportPath := write(trustInputOrder[2].Locator, "report\n")
	mutationPath := write(trustInputOrder[4].Locator, "mutation\n")
	capsuleRoot := filepath.Join(repo, filepath.FromSlash(trustInputOrder[5].Locator))
	if err := os.MkdirAll(capsuleRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	write(trustInputOrder[5].Locator+"/tool", "tool\n")
	ledgerSHA, _, _ := digestRegularFile(ledgerPath)
	capsuleManifestSHA, _, _ := digestRegularFile(capsuleManifestPath)
	reportSHA, _, _ := digestRegularFile(reportPath)
	mutationSHA, _, _ := digestRegularFile(mutationPath)
	capsuleTreeSHA, _, _ := digestTreeV2(capsuleRoot)
	vectorSHA := strings.Repeat("44", 32)
	inputs, err := FinalizeTrustInputs("1", []TrustInputV1{
		{SequenceU64: "1", Locator: trustInputOrder[0].Locator, Kind: trustInputOrder[0].Kind, SHA256: ledgerSHA},
		{SequenceU64: "2", Locator: trustInputOrder[1].Locator, Kind: trustInputOrder[1].Kind, SHA256: capsuleManifestSHA},
		{SequenceU64: "3", Locator: trustInputOrder[2].Locator, Kind: trustInputOrder[2].Kind, SHA256: reportSHA},
		{SequenceU64: "4", Locator: trustInputOrder[3].Locator, Kind: trustInputOrder[3].Kind, SHA256: vectorSHA},
		{SequenceU64: "5", Locator: trustInputOrder[4].Locator, Kind: trustInputOrder[4].Kind, SHA256: mutationSHA},
		{SequenceU64: "6", Locator: trustInputOrder[5].Locator, Kind: trustInputOrder[5].Kind, SHA256: capsuleTreeSHA},
	})
	if err != nil {
		t.Fatal(err)
	}
	inputsPath := filepath.Join(verification, "inputs.json")
	writeCanonicalFreezeTestFile(t, inputsPath, inputs)
	inputsSHA, _, _ := digestRegularFile(inputsPath)
	bundle, err := FinalizeTrustBundle("1", strings.Repeat("a", 40), inputsSHA, inputs.TrustInputRootSHA256)
	if err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(verification, "bundle.json")
	writeCanonicalFreezeTestFile(t, bundlePath, bundle)
	bundleSHA, _, _ := digestRegularFile(bundlePath)
	sealPath := filepath.Join(verification, "seal.json")
	writeCanonicalFreezeTestFile(t, sealPath, map[string]any{
		"schema": "tetra.v1.bootstrap-proof-seal.v1", "task_id": "WK-EXE-05",
		"vector_sha256": vectorSHA, "seal_root_sha256": strings.Repeat("99", 32),
	})
	outPath := filepath.Join(verification, "freeze-receipt.json")
	wrongTaskSealPath := filepath.Join(verification, "wrong-task-seal.json")
	writeCanonicalFreezeTestFile(t, wrongTaskSealPath, map[string]any{
		"schema": "tetra.v1.bootstrap-proof-seal.v1", "task_id": "WK-EXE-06",
		"vector_sha256": vectorSHA, "seal_root_sha256": strings.Repeat("99", 32),
	})
	if _, err := ReleaseTrustReadyFiles(repo, inputsPath, bundlePath, wrongTaskSealPath, outPath); err == nil {
		t.Fatal("activation accepted a seal that relabelled the predecessor replay")
	}
	if _, err := AcquireTrustReadyFiles(repo, inputsPath, bundlePath, sealPath, outPath); err == nil {
		t.Fatal("dispatch acquired authority before pointer publication")
	}
	receipt, err := ReleaseTrustReadyFiles(repo, inputsPath, bundlePath, sealPath, outPath)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.BootstrapTrustBundleSHA256 != bundleSHA {
		t.Fatalf("bundle digest = %s, want %s", receipt.BootstrapTrustBundleSHA256, bundleSHA)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("activation pointer absent: %v", err)
	}
	if _, err := AcquireTrustReadyFiles(repo, inputsPath, bundlePath, sealPath, outPath); err != nil {
		t.Fatalf("published pointer did not acquire: %v", err)
	}
	lock, err := openActivationLock(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, acquireErr := AcquireTrustReadyFiles(repo, inputsPath, bundlePath, sealPath, outPath)
		done <- acquireErr
	}()
	select {
	case err := <-done:
		t.Fatalf("reader bypassed exclusive publication lock: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		lock.Close()
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("reader failed after writer unlock: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("reader did not resume after writer unlock")
	}
	if err := os.WriteFile(ledgerPath, []byte("drift\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireTrustReadyFiles(repo, inputsPath, bundlePath, sealPath, outPath); err == nil {
		t.Fatal("transitive input drift was accepted")
	}
}

func TestTrustChainRejectsHistoricalPreparedReceiptAndFuturePointerMembers(t *testing.T) {
	inputs, err := FinalizeTrustInputs("1", []TrustInputV1{
		{SequenceU64: "1", Locator: trustInputOrder[0].Locator, Kind: trustInputOrder[0].Kind, SHA256: strings.Repeat("11", 32)},
		{SequenceU64: "2", Locator: trustInputOrder[1].Locator, Kind: trustInputOrder[1].Kind, SHA256: strings.Repeat("22", 32)},
		{SequenceU64: "3", Locator: trustInputOrder[2].Locator, Kind: trustInputOrder[2].Kind, SHA256: strings.Repeat("33", 32)},
		{SequenceU64: "4", Locator: trustInputOrder[3].Locator, Kind: trustInputOrder[3].Kind, SHA256: strings.Repeat("44", 32)},
		{SequenceU64: "5", Locator: trustInputOrder[4].Locator, Kind: trustInputOrder[4].Kind, SHA256: strings.Repeat("55", 32)},
		{SequenceU64: "6", Locator: "freeze-receipt.json", Kind: "FILE", SHA256: strings.Repeat("66", 32)},
	})
	if err == nil || inputs.Schema != "" {
		t.Fatal("future activation pointer entered the trust-input manifest")
	}
	if err := ValidateAcquire(TrustInputsV1{}, "", TrustBundleV2{}, "", FreezeReceiptV2{Schema: "tetra.v1.roadmap-bootstrap-freeze-receipt.v2", BoundaryState: FreezePrepared}); err == nil {
		t.Fatal("historical prepared receipt was accepted as product authority")
	}
}
