//go:build linux && amd64

package controlseal

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func TestCSE3004LiveReceiptSealReadbackV2UsesExactC7Callsites(t *testing.T) {
	runtimeReceipt := controlSealReadbackTestRuntimeReceipt()
	input, _, cleanup := liveReceiptSealReadbackInputV2(
		t,
		runtimeReceipt[:],
		true,
	)
	defer cleanup()

	record, err := ObserveControlSealReceiptSealReadbackV2(input)
	if err != nil {
		t.Fatalf("observe exact receipt readback: %v", err)
	}
	wantRuntimeSHA256 := sha256.Sum256(runtimeReceipt[:])
	if record.RuntimeReceipt != runtimeReceipt ||
		record.RuntimeReceiptSHA256 != wantRuntimeSHA256 ||
		record.BeforeStat != record.AfterStat ||
		record.BeforeStat.StDev != input.ReceiptSinkRow.StDev ||
		record.BeforeStat.StIno != input.ReceiptSinkRow.StIno ||
		record.BeforeStat.StMode != input.ReceiptSinkRow.StMode ||
		record.BeforeStat.StUID != input.ReceiptSinkRow.StUID ||
		record.BeforeStat.StGID != input.ReceiptSinkRow.StGID ||
		record.BeforeStat.StNlink != input.ReceiptSinkRow.StNlink ||
		record.BeforeStat.RawFGetFL&syscall.O_ACCMODE != syscall.O_RDONLY ||
		record.BeforeStat.RawFGetFL&syscall.O_APPEND != 0 ||
		record.BeforeStat.RawFGetFD != syscall.FD_CLOEXEC ||
		record.BeforeStat.Seals != ControlSealRequiredSealsV1 {
		t.Fatalf("live receipt observation = %#v", record)
	}
	if record.ObservationStartedNS <= input.CandidateReceiptSealedObservation.ReceivedMonotonicNS ||
		record.ReceiptReadNS < record.ObservationStartedNS ||
		record.ObservationCompletedNS < record.ReceiptReadNS {
		t.Fatalf(
			"observation order = signal:%d start:%d read:%d complete:%d",
			input.CandidateReceiptSealedObservation.ReceivedMonotonicNS,
			record.ObservationStartedNS,
			record.ReceiptReadNS,
			record.ObservationCompletedNS,
		)
	}
	if record.BeforeFstatCallsiteSHA256 != input.CallsiteSHA256[0] ||
		record.Pread64CallsiteSHA256 != input.CallsiteSHA256[1] ||
		record.AfterFstatCallsiteSHA256 != input.CallsiteSHA256[2] ||
		record.SealReadbackCallsiteSHA256 != input.CallsiteSHA256[3] {
		t.Fatalf("callsite digest mapping drifted: %#v", record)
	}
	wire, err := record.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal live receipt readback: %v", err)
	}
	parsed, err := ParseControlSealReceiptSealReadbackV2(wire)
	if err != nil || parsed != record {
		t.Fatalf("parse live receipt readback: %#v, %v", parsed, err)
	}
}

func TestCSE3004LiveReceiptSealReadbackV2RejectsInvalidMonitorAndReceipt(t *testing.T) {
	runtimeReceipt := controlSealReadbackTestRuntimeReceipt()
	tests := map[string]func(*ControlSealReceiptSealReadbackInputV2){
		"changed sink row": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.ReceiptSinkRow.StIno++
		},
		"missing commit boundary": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.CandidateCommitSentMonotonicNS = 0
		},
		"commit send order": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.WorkerCommitSentMonotonicNS = input.CandidateCommitSentMonotonicNS
		},
		"signal before candidate commit": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.CandidateReceiptSealedObservation.ReceivedMonotonicNS =
				input.CandidateCommitSentMonotonicNS
		},
		"signal digest": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.CandidateReceiptSealedObservation.SHA256[0] ^= 1
		},
		"signal credential": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.CandidateReceiptSealedObservation.Observation.Credentials[0].PID++
		},
		"zero callsite": func(input *ControlSealReceiptSealReadbackInputV2) {
			input.CallsiteSHA256[2] = [32]byte{}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			input, _, cleanup := liveReceiptSealReadbackInputV2(t, runtimeReceipt[:], true)
			defer cleanup()
			mutate(&input)
			if _, err := ObserveControlSealReceiptSealReadbackV2(input); FailureCode(err) != "CSE3004" {
				t.Fatalf("failure = %v, want CSE3004", err)
			}
		})
	}
	t.Run("writable or same OFD monitor", func(t *testing.T) {
		input, writer, cleanup := liveReceiptSealReadbackInputV2(t, runtimeReceipt[:], true)
		defer cleanup()
		input.ReceiptMonitorFD = writer
		if _, err := ObserveControlSealReceiptSealReadbackV2(input); FailureCode(err) != "CSE3004" {
			t.Fatalf("failure = %v, want CSE3004", err)
		}
	})

	t.Run("unsealed receipt", func(t *testing.T) {
		input, _, cleanup := liveReceiptSealReadbackInputV2(t, runtimeReceipt[:], false)
		defer cleanup()
		if _, err := ObserveControlSealReceiptSealReadbackV2(input); FailureCode(err) != "CSE3004" {
			t.Fatalf("failure = %v, want CSE3004", err)
		}
	})

	t.Run("short receipt", func(t *testing.T) {
		input, _, cleanup := liveReceiptSealReadbackInputV2(t, runtimeReceipt[:159], true)
		defer cleanup()
		if _, err := ObserveControlSealReceiptSealReadbackV2(input); FailureCode(err) != "CSE3004" {
			t.Fatalf("failure = %v, want CSE3004", err)
		}
	})

	t.Run("noncanonical receipt", func(t *testing.T) {
		mutated := runtimeReceipt
		mutated[0] ^= 1
		input, _, cleanup := liveReceiptSealReadbackInputV2(t, mutated[:], true)
		defer cleanup()
		if _, err := ObserveControlSealReceiptSealReadbackV2(input); FailureCode(err) != "CSE3004" {
			t.Fatalf("failure = %v, want CSE3004", err)
		}
	})

	t.Run("monitor without close-on-exec", func(t *testing.T) {
		input, _, cleanup := liveReceiptSealReadbackInputV2(t, runtimeReceipt[:], true)
		defer cleanup()
		if _, err := bootstrapResourceFcntlV14(input.ReceiptMonitorFD, syscall.F_SETFD, 0); err != nil {
			t.Fatalf("clear monitor FD_CLOEXEC: %v", err)
		}
		if _, err := ObserveControlSealReceiptSealReadbackV2(input); FailureCode(err) != "CSE3004" {
			t.Fatalf("failure = %v, want CSE3004", err)
		}
	})
}

func TestCSE3004LiveReceiptSealReadbackV2RawSymbolsAreExact(t *testing.T) {
	addresses := map[uint64]string{}
	for _, callsite := range []struct {
		name    string
		address uintptr
	}{
		{"tetra_c7_receipt_readback_before_fstat", controlSealReceiptReadbackBeforeFstatAddressV2()},
		{"tetra_c7_receipt_readback_pread64", controlSealReceiptReadbackPread64AddressV2()},
		{"tetra_c7_receipt_readback_after_fstat", controlSealReceiptReadbackAfterFstatAddressV2()},
		{"tetra_c7_receipt_readback_get_seals", controlSealReceiptReadbackFcntlAddressV2()},
	} {
		if callsite.address == 0 {
			t.Fatalf("raw callsite symbol %q has a zero address", callsite.name)
		}
		address := uint64(callsite.address)
		if prior, duplicate := addresses[address]; duplicate {
			t.Fatalf("raw callsite symbols %q and %q share one address", prior, callsite.name)
		}
		addresses[address] = callsite.name
		raw := unsafe.Slice((*byte)(unsafe.Pointer(callsite.address)), 19)
		if !bytes.Equal(raw[0:16], bytes.Repeat([]byte{0x90}, 16)) ||
			!bytes.Equal(raw[16:18], []byte{0x0f, 0x05}) || raw[18] != 0xc3 {
			t.Fatalf("raw callsite symbol %q bytes = %x", callsite.name, raw)
		}
	}
}

func TestCSE3004LiveReceiptSealReadbackV2HasOneFixedSequence(t *testing.T) {
	source, err := os.ReadFile("receipt_seal_readback_live_v2_linux_x64.go")
	if err != nil {
		t.Fatalf("read live readback source: %v", err)
	}
	text := string(source)
	ordered := []string{
		"controlSealReceiptReadbackBeforeFstatV2(",
		"controlSealReceiptReadbackFcntlV2(input.ReceiptMonitorFD, syscall.F_GETFL)",
		"controlSealReceiptReadbackFcntlV2(input.ReceiptMonitorFD, syscall.F_GETFD)",
		"controlSealReceiptReadbackPread64V2(",
		"controlSealReceiptReadbackFcntlV2(input.ReceiptMonitorFD, runtimeInputFGetSealsV8)",
		"controlSealReceiptReadbackAfterFstatV2(",
	}
	position := -1
	for _, token := range ordered {
		next := strings.Index(text[position+1:], token)
		if next < 0 {
			t.Fatalf("live readback sequence lacks %q", token)
		}
		position += next + 1
	}
	for _, forbidden := range []string{"syscall.Pread", "syscall.Fstat", "time.Sleep", "MSG_PEEK", "Poll("} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("live readback source contains forbidden alternate %q", forbidden)
		}
	}
	assembly, err := os.ReadFile("receipt_seal_readback_live_v2_linux_x64.s")
	if err != nil {
		t.Fatalf("read live readback assembly: %v", err)
	}
	if count := strings.Count(string(assembly), "SYSCALL"); count != 4 {
		t.Fatalf("fixed raw syscall count = %d, want 4", count)
	}
}

func liveReceiptSealReadbackInputV2(
	t *testing.T,
	runtimeReceipt []byte,
	seal bool,
) (ControlSealReceiptSealReadbackInputV2, int, func()) {
	t.Helper()
	writer, err := bootstrapResourceMemfdCreateV14("tetra-cs-live-readback-test")
	if err != nil {
		t.Fatalf("create receipt memfd: %v", err)
	}
	cleanup := func() { _ = syscall.Close(writer) }
	for offset := 0; offset < len(runtimeReceipt); {
		written, writeErr := syscall.Pwrite(writer, runtimeReceipt[offset:], int64(offset))
		if writeErr != nil || written <= 0 {
			cleanup()
			t.Fatalf("write runtime receipt: %v", writeErr)
		}
		offset += written
	}
	if err := syscall.Fsync(writer); err != nil {
		cleanup()
		t.Fatalf("sync runtime receipt: %v", err)
	}
	if seal {
		if _, err := bootstrapResourceFcntlV14(
			writer,
			bootstrapResourceFAddSealsV14,
			uintptr(ControlSealRequiredSealsV1),
		); err != nil {
			cleanup()
			t.Fatalf("seal runtime receipt: %v", err)
		}
	}
	monitor, err := syscall.Open(
		fmt.Sprintf("/proc/self/fd/%d", writer),
		syscall.O_RDONLY|bootstrapResourceOCloexecV14,
		0,
	)
	if err != nil {
		cleanup()
		t.Fatalf("open read-only receipt monitor: %v", err)
	}
	cleanupBoth := func() {
		_ = syscall.Close(monitor)
		cleanup()
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(writer, &stat); err != nil {
		cleanupBoth()
		t.Fatalf("stat receipt writer: %v", err)
	}
	writerFlags, err := fcntlGetV6(writer, syscall.F_GETFL)
	if err != nil {
		cleanupBoth()
		t.Fatalf("read writer flags: %v", err)
	}
	writerFDFlags, err := fcntlGetV6(writer, syscall.F_GETFD)
	if err != nil {
		cleanupBoth()
		t.Fatalf("read writer descriptor flags: %v", err)
	}
	row := CanonicalControlSealDescriptorRowsV1()[0]
	row.RawFGetFL = uint32(writerFlags)
	row.RawFGetFD = uint32(writerFDFlags)
	row.StMode = uint32(stat.Mode)
	row.StUID = stat.Uid
	row.StGID = stat.Gid
	row.StNlink = uint32(stat.Nlink)
	row.StDev = uint64(stat.Dev)
	row.StIno = uint64(stat.Ino)
	row.ObjectIdentitySHA256 = bootstrapReservationTestDigest("live-readback-object")
	candidateCommitSentNS, err := monotonicNowV1()
	if err != nil {
		cleanupBoth()
		t.Fatalf("sample commit boundary: %v", err)
	}
	workerCommitSentNS := candidateCommitSentNS - 1
	signalReceivedNS, err := monotonicNowV1()
	if err != nil || signalReceivedNS <= candidateCommitSentNS {
		cleanupBoth()
		t.Fatalf("sample candidate signal boundary: %v", err)
	}
	attempt := bootstrapReservationTestDigest("live-readback-attempt")
	generation := bootstrapReservationTestDigest("live-readback-generation")
	commit := bootstrapReservationTestDigest("live-readback-commit")
	runtimeSHA256 := sha256.Sum256(runtimeReceipt)
	signalRecord := CandidateReceiptSealedV1{
		AttemptBindingSHA256:  attempt,
		ExecutionGenerationID: generation,
		BootstrapCommitSHA256: commit,
		RuntimeReceiptSHA256:  runtimeSHA256,
	}
	signalWire, err := signalRecord.MarshalBinary()
	if err != nil {
		cleanupBoth()
		t.Fatalf("marshal candidate signal: %v", err)
	}
	signalSHA256, err := signalRecord.DigestV1()
	if err != nil {
		cleanupBoth()
		t.Fatalf("digest candidate signal: %v", err)
	}
	peer := PeerIdentity{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
	var signalWireArray [ControlSealCandidateReceiptSealedBytesV1]byte
	copy(signalWireArray[:], signalWire)
	return ControlSealReceiptSealReadbackInputV2{
		ReceiptMonitorFD:               monitor,
		ReceiptSinkRow:                 row,
		AttemptBindingSHA256:           attempt,
		ExecutionGenerationID:          generation,
		BootstrapCommitSHA256:          commit,
		PrivateSinkReservationSHA256:   bootstrapReservationTestDigest("live-readback-reservation"),
		ControllerIdentitySHA256:       bootstrapReservationTestDigest("live-readback-controller"),
		C7R2ProgramSHA256:              bootstrapReservationTestDigest("live-readback-c7"),
		TerminalCallsiteManifestSHA256: bootstrapReservationTestDigest("live-readback-manifest"),
		CallsiteSHA256: [4][32]byte{
			bootstrapReservationTestDigest("live-readback-before"),
			bootstrapReservationTestDigest("live-readback-pread"),
			bootstrapReservationTestDigest("live-readback-after"),
			bootstrapReservationTestDigest("live-readback-seals"),
		},
		CandidatePeer: peer,
		CandidateReceiptSealedObservation: CandidateReceiptSealedObservationV1{
			Record: signalRecord,
			Wire:   signalWireArray,
			SHA256: signalSHA256,
			Observation: PacketObservation{
				PayloadBytes: ControlSealCandidateReceiptSealedBytesV1,
				Credentials:  []PeerIdentity{peer},
				ReceiveFlags: MessageCmsgCloexec,
			},
			ReceivedMonotonicNS: signalReceivedNS,
		},
		WorkerCommitSentMonotonicNS:    workerCommitSentNS,
		CandidateCommitSentMonotonicNS: candidateCommitSentNS,
	}, writer, cleanupBoth
}
