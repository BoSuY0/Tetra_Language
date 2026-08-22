//go:build linux && amd64

package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCSE3005InitialWStoppedObservationV1HasExactReplayablePreimage(
	t *testing.T,
) {
	observation := InitialWStoppedObservationV1{
		AttemptBindingSHA256:         activationAuthorityDigestV1("attempt"),
		ExecutionGenerationID:        activationAuthorityDigestV1("generation"),
		CandidatePIDFDIdentitySHA256: activationAuthorityDigestV1("candidate"),
		CandidateStarttimeTicks:      123456,
		CandidateTGID:                4321,
		CandidateRealUID:             1000,
		CandidateTaskCount:           1,
		StopObservedMonotonicNS:      987654321,
	}
	got, err := observation.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	var scalars [48]byte
	binary.LittleEndian.PutUint64(scalars[0:8], observation.CandidateStarttimeTicks)
	binary.LittleEndian.PutUint32(scalars[8:12], observation.CandidateTGID)
	binary.LittleEndian.PutUint32(scalars[12:16], observation.CandidateRealUID)
	binary.LittleEndian.PutUint32(scalars[16:20], 3)
	binary.LittleEndian.PutUint32(scalars[20:24], 5)
	binary.LittleEndian.PutUint32(scalars[24:28], 19)
	binary.LittleEndian.PutUint32(scalars[28:32], 0x01000002)
	binary.LittleEndian.PutUint32(scalars[32:36], 1)
	binary.LittleEndian.PutUint64(scalars[36:44], observation.StopObservedMonotonicNS)
	wantHash := sha256.New()
	wantHash.Write([]byte("tetra.control-seal.initial-wstopped-observation.v1\x00"))
	wantHash.Write(observation.AttemptBindingSHA256[:])
	wantHash.Write(observation.ExecutionGenerationID[:])
	wantHash.Write(observation.CandidatePIDFDIdentitySHA256[:])
	wantHash.Write(scalars[:44])
	var want [32]byte
	copy(want[:], wantHash.Sum(nil))
	if got != want {
		t.Fatalf("stop observation digest = %x, want %x", got, want)
	}
	deadline, err := observation.CaptureDeadlineV1()
	if err != nil {
		t.Fatal(err)
	}
	if deadline != observation.StopObservedMonotonicNS+30_000_000_000 {
		t.Fatalf("capture deadline = %d", deadline)
	}
	if err := ValidateInitialWStoppedObservationV1(
		observation,
		got,
		deadline,
	); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(*InitialWStoppedObservationV1){
		"zero attempt": func(value *InitialWStoppedObservationV1) {
			value.AttemptBindingSHA256 = [32]byte{}
		},
		"zero generation": func(value *InitialWStoppedObservationV1) {
			value.ExecutionGenerationID = [32]byte{}
		},
		"zero identity": func(value *InitialWStoppedObservationV1) {
			value.CandidatePIDFDIdentitySHA256 = [32]byte{}
		},
		"zero starttime": func(value *InitialWStoppedObservationV1) {
			value.CandidateStarttimeTicks = 0
		},
		"zero tgid": func(value *InitialWStoppedObservationV1) {
			value.CandidateTGID = 0
		},
		"task count": func(value *InitialWStoppedObservationV1) {
			value.CandidateTaskCount = 2
		},
		"zero time": func(value *InitialWStoppedObservationV1) {
			value.StopObservedMonotonicNS = 0
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := observation
			mutate(&mutated)
			if _, err := mutated.DigestV1(); FailureCode(err) != "CSE3005" {
				t.Fatalf("failure = %v, want CSE3005", err)
			}
		})
	}
	if err := ValidateInitialWStoppedObservationV1(
		observation,
		activationAuthorityDigestV1("substituted-stop"),
		deadline,
	); FailureCode(err) != "CSE3005" {
		t.Fatalf("digest substitution failure = %v", err)
	}
	if err := ValidateInitialWStoppedObservationV1(
		observation,
		got,
		deadline+1,
	); FailureCode(err) != "CSE3005" {
		t.Fatalf("deadline substitution failure = %v", err)
	}
	overflow := observation
	overflow.StopObservedMonotonicNS = ^uint64(0) - 29_000_000_000
	if _, err := overflow.CaptureDeadlineV1(); FailureCode(err) != "CSE3005" {
		t.Fatalf("deadline overflow failure = %v", err)
	}
}

func TestCSE3005SnapshotContainerAuthorityBindingV1HasExactFixedLayoutPreimage(
	t *testing.T,
) {
	record := captureWorkerStartAuthorityFixtureV1()
	got, err := SnapshotContainerAuthorityBindingV1(record)
	if err != nil {
		t.Fatal(err)
	}
	wantHash := sha256.New()
	wantHash.Write(
		[]byte("tetra.control-seal.snapshot-container-authority-binding.v1\x00"),
	)
	for _, digest := range [][32]byte{
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.CandidateIdentitySHA256,
		record.WorkerProcReadySHA256,
		record.ControllerIdentitySHA256,
		record.TraceReceiptPairSHA256,
		record.BootstrapEnvelopeSHA256,
		record.BootstrapCommitSHA256,
		record.ProcBindingSHA256,
		record.ProcTransferSHA256,
		record.ProcAdoptionAckSHA256,
		record.StopObservationSHA256,
		record.CaptureContractSHA256,
	} {
		wantHash.Write(digest[:])
	}
	var header [32]byte
	copy(header[0:8], "T4CSSNP1")
	binary.LittleEndian.PutUint32(header[8:12], 1)
	binary.LittleEndian.PutUint32(header[12:16], 4096)
	binary.LittleEndian.PutUint64(header[16:24], 3_178_496)
	binary.LittleEndian.PutUint32(header[24:28], 9)
	binary.LittleEndian.PutUint32(header[28:32], 64)
	wantHash.Write(header[:])
	rows := [][5]uint64{
		{1, 4_096, 1_048_576, 1, 1_048_576},
		{2, 1_052_672, 1_048_576, 1, 1_048_576},
		{3, 2_101_248, 4_096, 160, 160},
		{4, 2_105_344, 4_096, 4_096, 4_096},
		{5, 2_109_440, 4_096, 4_096, 4_096},
		{6, 2_113_536, 528_384, 528_384, 528_384},
		{7, 2_641_920, 4_096, 4_096, 4_096},
		{8, 2_646_016, 4_096, 4_096, 4_096},
		{9, 2_650_112, 528_384, 528_384, 528_384},
	}
	for _, row := range rows {
		var raw [40]byte
		binary.LittleEndian.PutUint32(raw[0:4], uint32(row[0]))
		binary.LittleEndian.PutUint64(raw[8:16], row[1])
		binary.LittleEndian.PutUint64(raw[16:24], row[2])
		binary.LittleEndian.PutUint64(raw[24:32], row[3])
		binary.LittleEndian.PutUint64(raw[32:40], row[4])
		wantHash.Write(raw[:])
	}
	var want [32]byte
	copy(want[:], wantHash.Sum(nil))
	if got != want {
		t.Fatalf("snapshot authority digest = %x, want %x", got, want)
	}
	record.SnapshotContainerAuthorityBindingSHA256 = got
	if err := ValidateSnapshotContainerAuthorityBindingV1(record); err != nil {
		t.Fatal(err)
	}
	record.ProcTransferSHA256 = activationAuthorityDigestV1("substituted-transfer")
	if err := ValidateSnapshotContainerAuthorityBindingV1(record); FailureCode(err) != "CSE3005" {
		t.Fatalf("activation substitution failure = %v", err)
	}
	record = captureWorkerStartAuthorityFixtureV1()
	record.SnapshotContainerAuthorityBindingSHA256 =
		activationAuthorityDigestV1("substituted-binding")
	if err := ValidateSnapshotContainerAuthorityBindingV1(record); FailureCode(err) != "CSE3005" {
		t.Fatalf("binding substitution failure = %v", err)
	}
}

func TestCSE3005WaitInitialWStoppedPIDFDV1ObservesOneUnconsumedKernelEvent(
	t *testing.T,
) {
	pidfd := -1
	command := exec.Command("/bin/sh", "-c", "kill -STOP $$; exit 0")
	command.SysProcAttr = &syscall.SysProcAttr{PidFD: &pidfd}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	continued := false
	t.Cleanup(func() {
		if !continued {
			_ = command.Process.Signal(syscall.SIGCONT)
		}
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
		if pidfd >= 0 {
			_ = syscall.Close(pidfd)
		}
	})
	waitForStoppedProcessStateV1(t, command.Process.Pid)
	wantUID := uint32(os.Getuid())
	first, err := waitInitialWStoppedPIDFDV1(
		pidfd,
		uint32(command.Process.Pid),
		wantUID,
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := waitInitialWStoppedPIDFDV1(
		pidfd,
		uint32(command.Process.Pid),
		wantUID,
	)
	if err != nil {
		t.Fatal(err)
	}
	if first != second ||
		first.Code != 5 ||
		first.Status != uint32(syscall.SIGSTOP) ||
		first.PID != uint32(command.Process.Pid) ||
		first.UID != wantUID {
		t.Fatalf("WSTOPPED observations drifted: first=%+v second=%+v", first, second)
	}
	if err := command.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	continued = true
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
}

func captureWorkerStartAuthorityFixtureV1() CaptureWorkerStartV3 {
	return CaptureWorkerStartV3{
		AttemptBindingSHA256:       activationAuthorityDigestV1("attempt"),
		ExecutionGenerationID:      activationAuthorityDigestV1("generation"),
		CandidateIdentitySHA256:    activationAuthorityDigestV1("candidate"),
		WorkerProcReadySHA256:      activationAuthorityDigestV1("worker-ready"),
		ControllerIdentitySHA256:   activationAuthorityDigestV1("controller"),
		TraceReceiptPairSHA256:     activationAuthorityDigestV1("trace-pair"),
		BootstrapEnvelopeSHA256:    activationAuthorityDigestV1("envelope"),
		BootstrapCommitSHA256:      activationAuthorityDigestV1("commit"),
		ProcBindingSHA256:          activationAuthorityDigestV1("proc-binding"),
		ProcTransferSHA256:         activationAuthorityDigestV1("proc-transfer"),
		ProcAdoptionAckSHA256:      activationAuthorityDigestV1("adoption-ack"),
		StopObservationSHA256:      activationAuthorityDigestV1("stop"),
		CaptureContractSHA256:      activationAuthorityDigestV1("contract"),
		CaptureDeadlineMonotonicNS: 31_000_000_000,
	}
}

func activationAuthorityDigestV1(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}

func waitForStoppedProcessStateV1(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	path := "/proc/" + strconv.Itoa(pid) + "/status"
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil && bytes.Contains(raw, []byte("State:\tT")) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	raw, _ := os.ReadFile(path)
	t.Fatalf("process did not stop: %s", strings.TrimSpace(string(raw)))
}
