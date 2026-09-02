//go:build linux && amd64

package controlseal

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestCSE3002BootstrapCapabilityResourceMaterializationV14UsesKernelObjects(t *testing.T) {
	child := exec.Command(os.Args[0], "-test.run=^TestBootstrapResourceV14Helper$")
	child.Env = append(os.Environ(), "TETRA_BOOTSTRAP_RESOURCE_HELPER=1")
	childInput, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = childInput.Close()
		_ = child.Wait()
	})

	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v14")
	contractRaw := captureContractV14RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV14(contractRaw)
	if err != nil {
		t.Fatal(err)
	}
	closure := RuntimeInputClosureV14{
		Contract: contract,
		Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
	}
	identity := contract.ExecutionIdentityV1()
	ready := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             identity.AttemptBindingSHA256,
		CaptureReadySHA256:               bootstrapResourceTestDigest("live-ready"),
		ControllerReauthenticationSHA256: bootstrapResourceTestDigest("live-reauthentication"),
	}
	readySentNS, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	starttime := bootstrapResourceProcStarttimeV14(t, child.Process.Pid)
	result, err := MaterializeBootstrapResourcesV14(
		BootstrapResourceMaterializationInputV14{
			Closure:                      closure,
			ReadyAccepted:                ready,
			ReadyAcceptedSentMonotonicNS: readySentNS,
			CandidateTGID:                uint32(child.Process.Pid),
			CandidateStarttime:           starttime,
			CandidateIdentitySHA256:      bootstrapResourceTestDigest("live-candidate"),
			WorkerIdentitySHA256:         bootstrapResourceTestDigest("live-worker"),
			CandidateTraceReceiptSHA256:  bootstrapResourceTestDigest("live-candidate-trace"),
			WorkerTraceReceiptSHA256:     bootstrapResourceTestDigest("live-worker-trace"),
			TraceReceiptPairSHA256:       bootstrapResourceTestDigest("live-trace-pair"),
			TerminalDeadlineMonotonicNS:  readySentNS + 60_000_000_000,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = result.Close()
		}
	})

	candidateELF, _ := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, _ := contract.Digest("rtm_link_evidence_sha256")
	if err := ValidateControlSealBootstrapResourceClosureV1(
		result.Receipt,
		result.Envelope,
		candidateELF,
		rtmLinkEvidence,
	); err != nil {
		t.Fatal(err)
	}
	if result.Receipt.ReadyAcceptedSentMonotonicNS != readySentNS ||
		result.Receipt.OrderedRawObjectCreationMonotonicNS[0] <= readySentNS {
		t.Fatal("resource creation did not occur strictly after ReadyAccepted")
	}
	if len(result.CandidateRights) != 3 || len(result.WorkerRights) != 6 {
		t.Fatalf("right counts = %d/%d", len(result.CandidateRights), len(result.WorkerRights))
	}
	candidateReceiptStat := bootstrapResourceFDStatV14(t, result.CandidateRights[0])
	workerReceiptStat := bootstrapResourceFDStatV14(t, result.WorkerRights[0])
	if candidateReceiptStat.Dev != workerReceiptStat.Dev ||
		candidateReceiptStat.Ino != workerReceiptStat.Ino {
		t.Fatal("receipt writer and reader do not reference one raw memfd")
	}
	if bootstrapResourceFDAccessV14(t, result.CandidateRights[0]) != syscall.O_RDWR ||
		bootstrapResourceFDAccessV14(t, result.WorkerRights[0]) != syscall.O_RDONLY {
		t.Fatal("receipt descriptions do not have distinct writer/reader access")
	}
	if got := bootstrapResourcePreadAllV14(t, result.WorkerRights[1]); !bytes.Equal(
		got,
		inputs.CandidateELF,
	) {
		t.Fatal("immutable candidate ELF copy differs from C14 bytes")
	}
	if got := bootstrapResourcePreadAllV14(t, result.WorkerRights[2]); !bytes.Equal(
		got,
		inputs.RTMLinkEvidence,
	) {
		t.Fatal("immutable RTM link-evidence copy differs from C14 bytes")
	}
	for _, fd := range []int{result.WorkerRights[1], result.WorkerRights[2]} {
		if seals, sealErr := fcntlGetV6(fd, runtimeInputFGetSealsV8); sealErr != nil ||
			seals != runtimeInputRequiredSealsV8 {
			t.Fatalf("immutable copy seals = %d, %v", seals, sealErr)
		}
	}

	owned := result.OwnedFDs()
	if err := result.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	for _, fd := range owned {
		var stat syscall.Stat_t
		if err := syscall.Fstat(fd, &stat); err != syscall.EBADF {
			t.Fatalf("fd %d survived Close: %v", fd, err)
		}
	}

	before := bootstrapResourceOpenFDCountV14(t)
	bad := BootstrapResourceMaterializationInputV14{
		Closure:                      closure,
		ReadyAccepted:                ready,
		ReadyAcceptedSentMonotonicNS: ^uint64(0),
		CandidateTGID:                uint32(child.Process.Pid),
		CandidateStarttime:           starttime,
		CandidateIdentitySHA256:      bootstrapResourceTestDigest("live-candidate"),
		WorkerIdentitySHA256:         bootstrapResourceTestDigest("live-worker"),
		CandidateTraceReceiptSHA256:  bootstrapResourceTestDigest("live-candidate-trace"),
		WorkerTraceReceiptSHA256:     bootstrapResourceTestDigest("live-worker-trace"),
		TraceReceiptPairSHA256:       bootstrapResourceTestDigest("live-trace-pair"),
		TerminalDeadlineMonotonicNS:  readySentNS + 60_000_000_000,
	}
	if _, err := MaterializeBootstrapResourcesV14(bad); FailureCode(err) != "CSE3002" {
		t.Fatalf("future ReadyAccepted failure = %v, want CSE3002", err)
	}
	if after := bootstrapResourceOpenFDCountV14(t); after != before {
		t.Fatalf("failed materialization leaked fds: %d -> %d", before, after)
	}
	bad.ReadyAcceptedSentMonotonicNS = readySentNS
	bad.CandidateStarttime++
	if _, err := MaterializeBootstrapResourcesV14(bad); FailureCode(err) != "CSE3002" {
		t.Fatalf("candidate starttime failure = %v, want CSE3002", err)
	}
	if after := bootstrapResourceOpenFDCountV14(t); after != before {
		t.Fatalf("rollback leaked fds: %d -> %d", before, after)
	}
}

func TestBootstrapResourceV14Helper(t *testing.T) {
	if os.Getenv("TETRA_BOOTSTRAP_RESOURCE_HELPER") != "1" {
		return
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	os.Exit(0)
}

func bootstrapResourceProcStarttimeV14(t *testing.T, pid int) uint64 {
	t.Helper()
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	closing := strings.LastIndexByte(string(raw), ')')
	if closing < 0 {
		t.Fatal("proc stat command terminator is absent")
	}
	fields := strings.Fields(string(raw[closing+1:]))
	if len(fields) <= 19 {
		t.Fatal("proc stat is short")
	}
	value, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || value == 0 {
		t.Fatalf("proc starttime = %q, %v", fields[19], err)
	}
	return value
}

func bootstrapResourceFDStatV14(t *testing.T, fd int) syscall.Stat_t {
	t.Helper()
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		t.Fatal(err)
	}
	return stat
}

func bootstrapResourceFDAccessV14(t *testing.T, fd int) int {
	t.Helper()
	flags, err := fcntlGetV6(fd, syscall.F_GETFL)
	if err != nil {
		t.Fatal(err)
	}
	return int(flags) & syscall.O_ACCMODE
}

func bootstrapResourcePreadAllV14(t *testing.T, fd int) []byte {
	t.Helper()
	stat := bootstrapResourceFDStatV14(t, fd)
	if stat.Size < 1 {
		t.Fatal("immutable object is empty")
	}
	raw := make([]byte, int(stat.Size))
	if err := preadFullV6(fd, raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func bootstrapResourceOpenFDCountV14(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}
