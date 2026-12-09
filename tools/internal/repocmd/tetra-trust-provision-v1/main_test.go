//go:build linux && amd64

package command

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"tetra_language/internal/trustbootstrap"
)

func TestProvisionInstallRecover(t *testing.T) {
	directory := t.TempDir()
	fd, err := syscall.Open(directory, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	state := trustbootstrap.AnchorState{
		Kind: trustbootstrap.AnchorCluster, SlotIndex: 0, StateGeneration: 1,
		BootstrapEpoch: 1, BootstrapJCSSHA256: testDigest(1),
		DomainBindingSHA256: testDigest(3),
	}
	envelope := []byte("public-bootstrap-envelope")
	state.BootstrapEnvelopeSHA256 = sha256.Sum256(envelope)
	if err := trustbootstrap.InstallBootstrapTransactionForTest(fd, envelope, state); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(filepath.Join(directory, "bootstrap.v1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(installed) != string(envelope) {
		t.Fatal("installed bootstrap differs")
	}
	stateRaw, err := os.ReadFile(filepath.Join(directory, "anchor-state.v1"))
	if err != nil {
		t.Fatal(err)
	}
	selected, err := trustbootstrap.SelectAnchorState(stateRaw, trustbootstrap.AnchorCluster)
	if err != nil {
		t.Fatal(err)
	}
	if selected.StateGeneration != 1 {
		t.Fatal("wrong installed state generation")
	}
	next := state
	next.SlotIndex = 1
	next.StateGeneration = 2
	next.BootstrapEpoch = 2
	next.PreviousJCSSHA256 = state.BootstrapJCSSHA256
	next.BootstrapJCSSHA256 = testDigest(4)
	nextEnvelope := []byte("successor-public-bootstrap-envelope")
	next.BootstrapEnvelopeSHA256 = sha256.Sum256(nextEnvelope)
	stage := filepath.Join(directory, ".bootstrap.v1.stage")
	if err := os.WriteFile(stage, nextEnvelope, 0444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stage, 0444); err != nil {
		t.Fatal(err)
	}
	nextSlot, err := trustbootstrap.EncodeAnchorSlot(next)
	if err != nil {
		t.Fatal(err)
	}
	stateFile, err := os.OpenFile(
		filepath.Join(directory, "anchor-state.v1"), os.O_WRONLY, 0600,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stateFile.WriteAt(nextSlot, trustbootstrap.AnchorSlotBytes); err != nil {
		stateFile.Close()
		t.Fatal(err)
	}
	if err := stateFile.Close(); err != nil {
		t.Fatal(err)
	}
	if err := trustbootstrap.InstallBootstrapTransactionForTest(fd, nextEnvelope, next); err != nil {
		t.Fatal(err)
	}
	recovered, err := os.ReadFile(filepath.Join(directory, "bootstrap.v1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(recovered) != string(nextEnvelope) {
		t.Fatal("state-ahead recovery did not finish bootstrap rename")
	}
}

func testDigest(value byte) [32]byte {
	var digest [32]byte
	for index := range digest {
		digest[index] = value
	}
	return digest
}
