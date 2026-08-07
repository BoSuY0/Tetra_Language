package broker

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

type trackedCloser struct{ closed bool }

func (c *trackedCloser) Close() error { c.closed = true; return nil }

func fixedHex(digit string) string { return strings.Repeat(digit, 64) }

func TestBrokerPublicationAttemptUsesP45BinaryPreimage(t *testing.T) {
	attempt, err := NewAttempt(ChannelFinal, fixedHex("1"), fixedHex("2"), fixedHex("3"))
	if err != nil {
		t.Fatal(err)
	}
	preimage := append([]byte("tetra-publication-attempt-v1\x00"), byte(1))
	for _, value := range []string{fixedHex("1"), fixedHex("2"), fixedHex("3")} {
		decoded, _ := hex.DecodeString(value)
		preimage = append(preimage, decoded...)
	}
	want := sha256.Sum256(preimage)
	if attempt.ID != hex.EncodeToString(want[:]) || len(preimage) != 126 {
		t.Fatalf("attempt = %s preimage=%d", attempt.ID, len(preimage))
	}
	for _, bad := range []string{"", strings.Repeat("A", 64), strings.Repeat("g", 64), strings.Repeat("1", 62)} {
		if _, err := NewAttempt(ChannelRC, bad, fixedHex("2"), fixedHex("3")); err == nil {
			t.Fatalf("accepted malformed digest %q", bad)
		}
	}
}

func TestBrokerSealedMemfdSecretCannotBeModified(t *testing.T) {
	secretBytes := []byte("wk04-super-secret-token")
	secret, err := NewSealedSecret(secretBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer secret.Close()
	if secret.Name() != "tetra-secret" || strings.Contains(secret.Name(), string(secretBytes)) {
		t.Fatalf("unsafe secret descriptor name %q", secret.Name())
	}
	got, err := secret.ReadAll(128)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(secretBytes) {
		t.Fatalf("secret read mismatch")
	}
	if _, err := secret.file.WriteAt([]byte("x"), 0); err == nil {
		t.Fatal("sealed memfd accepted a write")
	}
	if seals, err := secret.Seals(); err != nil || seals&RequiredSeals != RequiredSeals {
		t.Fatalf("seals=%#x err=%v", seals, err)
	}
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, secret.file.Fd(), syscall.F_GETFD, 0)
	if errno != 0 || flags&syscall.FD_CLOEXEC == 0 {
		t.Fatalf("secret descriptor is inheritable: flags=%#x errno=%v", flags, errno)
	}
	target, err := os.Readlink("/proc/self/fd/" + fmt.Sprint(secret.file.Fd()))
	if err != nil || !strings.Contains(target, "/memfd:tetra-secret (deleted)") {
		t.Fatalf("secret is not an anonymous deleted memfd: %q err=%v", target, err)
	}
	for _, value := range append(os.Args, os.Environ()...) {
		if strings.Contains(value, string(secretBytes)) {
			t.Fatal("secret leaked through argv or environment")
		}
	}
	duplicate, err := secret.Duplicate()
	if err != nil {
		t.Fatal(err)
	}
	adopted, err := AdoptSealedSecret(duplicate, 4096)
	if err != nil {
		_ = duplicate.Close()
		t.Fatal(err)
	}
	defer adopted.Close()
	fromChannel, err := adopted.ReadAll(128)
	if err != nil || string(fromChannel) != string(secretBytes) {
		t.Fatalf("descriptor-channel read=%q err=%v", fromChannel, err)
	}
}

func TestBrokerBindsSequenceAttemptGenerationAndNonce(t *testing.T) {
	registry, err := NewRegistry(CampaignPerProcessNOFILE, ReservedBrokerFDs+ReservedProxyFDs)
	if err != nil {
		t.Fatal(err)
	}
	attempt, _ := NewAttempt(ChannelRC, fixedHex("1"), fixedHex("2"), fixedHex("3"))
	other, _ := NewAttempt(ChannelRC, fixedHex("1"), fixedHex("4"), fixedHex("3"))
	command := exec.Command("/bin/sh", "-c", "sleep 30")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterCandidate(attempt, command.Process.Pid); err != nil {
		t.Fatal(err)
	}
	resource := &trackedCloser{}
	descriptor, err := registry.Register(DescriptorSemanticProxy, attempt.Binding(), resource)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Authorize(descriptor.ID, DescriptorSemanticProxy, attempt.Binding(), 1); err != nil {
		t.Fatal(err)
	}
	if err := registry.Authorize(descriptor.ID, DescriptorSemanticProxy, attempt.Binding(), 1); !IsCode(err, "DESCRIPTOR_SEQUENCE_REPLAY") {
		t.Fatalf("replay error = %v", err)
	}
	if err := registry.Authorize(descriptor.ID, DescriptorSemanticProxy, other.Binding(), 2); !IsCode(err, "DESCRIPTOR_BINDING_MISMATCH") {
		t.Fatalf("cross-attempt error = %v", err)
	}
	if err := registry.Authorize("3", DescriptorSemanticProxy, attempt.Binding(), 2); !IsCode(err, "DESCRIPTOR_UNKNOWN") {
		t.Fatalf("stale numeric fd error = %v", err)
	}
	if err := registry.RevokeAfterDeath(attempt.ID, DeathProof{PID: command.Process.Pid, Waited: false, DescendantsZero: true}); !IsCode(err, "CANDIDATE_DEATH_UNPROVEN") {
		t.Fatalf("premature revoke = %v", err)
	}
	if resource.closed {
		t.Fatal("descriptor closed before complete death proof")
	}
	if err := registry.RevokeAfterDeath(attempt.ID, DeathProof{PID: command.Process.Pid, Waited: true, DescendantsZero: true}); !IsCode(err, "CANDIDATE_DEATH_UNPROVEN") {
		t.Fatalf("live pidfd revoke = %v", err)
	}
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = command.Wait()
	if err := registry.RevokeAfterDeath(attempt.ID, DeathProof{PID: command.Process.Pid, Waited: true, DescendantsZero: true}); err != nil {
		t.Fatal(err)
	}
	if !resource.closed || registry.Usage() != ReservedBrokerFDs+ReservedProxyFDs {
		t.Fatalf("closed=%v usage=%d", resource.closed, registry.Usage())
	}
	if err := registry.Authorize(descriptor.ID, DescriptorSemanticProxy, attempt.Binding(), 2); !IsCode(err, "DESCRIPTOR_REVOKED") {
		t.Fatalf("post-revoke error = %v", err)
	}
}

func TestBrokerRejectsNonceReuseWithinGeneration(t *testing.T) {
	registry, err := NewRegistry(CampaignPerProcessNOFILE, ReservedBrokerFDs+ReservedProxyFDs)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := NewAttempt(ChannelRC, fixedHex("1"), fixedHex("2"), fixedHex("3"))
	second, _ := NewAttempt(ChannelFinal, fixedHex("1"), fixedHex("2"), fixedHex("3"))
	if err := registry.RegisterCandidate(first, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterCandidate(second, os.Getpid()); !IsCode(err, "PUBLICATION_ATTEMPT_NONCE_REUSE") {
		t.Fatalf("nonce reuse error = %v", err)
	}
}

func TestBrokerAccountsExactP44LimitAndRejectsDirectSocket(t *testing.T) {
	registry, err := NewRegistry(CampaignPerProcessNOFILE, ReservedBrokerFDs+ReservedProxyFDs)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := registry.ReserveTransient(CampaignPerProcessNOFILE - registry.Usage())
	if err != nil {
		t.Fatal(err)
	}
	if registry.Usage() != CampaignPerProcessNOFILE {
		t.Fatalf("usage=%d", registry.Usage())
	}
	if _, err := registry.ReserveTransient(1); !IsCode(err, "FD_UPPER_BOUND_EXCEEDED") {
		t.Fatalf("limit+1 error = %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	attempt, _ := NewAttempt(ChannelRC, fixedHex("1"), fixedHex("2"), fixedHex("3"))
	if _, err := registry.Register(DescriptorDirectNetwork, attempt.Binding(), io.NopCloser(strings.NewReader(""))); !IsCode(err, "DIRECT_CANDIDATE_SOCKET_FORBIDDEN") {
		t.Fatalf("direct socket error = %v", err)
	}
}
