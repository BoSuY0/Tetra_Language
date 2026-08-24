package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestControlSealReceiptSealReadbackV2ExactBytesAndAdoption(t *testing.T) {
	record := controlSealReceiptSealReadbackV2Fixture(t)
	raw, err := record.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != ControlSealReceiptSealReadbackBytesV2 ||
		!bytes.Equal(raw[0:8], []byte("T4CSRBR2")) ||
		binary.LittleEndian.Uint32(raw[8:12]) != 2 ||
		binary.LittleEndian.Uint32(raw[12:16]) != 768 ||
		binary.LittleEndian.Uint32(raw[16:20]) != 255 ||
		binary.LittleEndian.Uint32(raw[20:24]) != 1 ||
		!bytes.Equal(raw[344:504], record.RuntimeReceipt[:]) ||
		!bytes.Equal(raw[504:536], record.RuntimeReceiptSHA256[:]) ||
		binary.LittleEndian.Uint64(raw[752:760]) != 0 ||
		int32(binary.LittleEndian.Uint32(raw[760:764])) != 160 ||
		int32(binary.LittleEndian.Uint32(raw[764:768])) != 0 {
		t.Fatalf("readback fixed layout drifted: %x", raw)
	}
	digest, err := record.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	wantDigest := sha256.New()
	_, _ = wantDigest.Write([]byte("tetra.control-seal.receipt-seal-readback.v2\x00"))
	_, _ = wantDigest.Write(raw)
	if !bytes.Equal(digest[:], wantDigest.Sum(nil)) {
		t.Fatalf("readback digest = %x, want %x", digest, wantDigest.Sum(nil))
	}
	parsed, err := ParseControlSealReceiptSealReadbackV2(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed != record {
		t.Fatalf("readback round trip drifted:\n got %#v\nwant %#v", parsed, record)
	}

	adoption := CandidateReceiptSinkAdoptionV2{
		AttemptBindingSHA256:         record.AttemptBindingSHA256,
		ExecutionGenerationID:        record.ExecutionGenerationID,
		PrivateSinkReservationSHA256: record.PrivateSinkReservationSHA256,
		BootstrapCommitSHA256:        record.BootstrapCommitSHA256,
		SinkObjectIdentitySHA256:     record.SinkObjectIdentitySHA256,
		ReceiptSealReadbackSHA256:    digest,
		CandidateProgramSHA256:       controlSealTestDigest("readback-c5-r2"),
		PreDup3FcntlCallsiteSHA256:   controlSealTestDigest("readback-pre-dup3"),
		Dup3CallsiteSHA256:           controlSealTestDigest("readback-dup3"),
		CloseSourceCallsiteSHA256:    controlSealTestDigest("readback-close198"),
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	adoptionDigest, err := adoption.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	wantAdoption := runtimeABIReservationOracle(
		"tetra.control-seal.candidate-receipt-sink-adoption.v2\x00",
		adoption.AttemptBindingSHA256[:],
		adoption.ExecutionGenerationID[:],
		adoption.PrivateSinkReservationSHA256[:],
		adoption.BootstrapCommitSHA256[:],
		adoption.SinkObjectIdentitySHA256[:],
		adoption.ReceiptSealReadbackSHA256[:],
		adoption.CandidateProgramSHA256[:],
		adoption.PreDup3FcntlCallsiteSHA256[:],
		adoption.Dup3CallsiteSHA256[:],
		adoption.CloseSourceCallsiteSHA256[:],
		runtimeABIReservationU32(adoption.SourceFD),
		runtimeABIReservationU32(adoption.TargetFD),
		runtimeABIReservationI32(adoption.ExpectedEBADF),
	)
	if adoptionDigest != wantAdoption {
		t.Fatalf("adoption digest = %x, want %x", adoptionDigest, wantAdoption)
	}
}

func TestControlSealReceiptSealReadbackV2RejectsEveryAuthorityClass(t *testing.T) {
	record := controlSealReceiptSealReadbackV2Fixture(t)
	raw, err := record.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func([]byte){
		"old ABI": func(value []byte) {
			binary.LittleEndian.PutUint32(value[8:12], 1)
		},
		"wrong flags": func(value []byte) {
			binary.LittleEndian.PutUint32(value[16:20], 127)
		},
		"writable monitor": func(value []byte) {
			binary.LittleEndian.PutUint32(value[280+40:280+44], 2)
			binary.LittleEndian.PutUint32(value[536+40:536+44], 2)
		},
		"unstable stat": func(value []byte) {
			value[536] ^= 1
		},
		"wrong size": func(value []byte) {
			binary.LittleEndian.PutUint64(value[280+32:280+40], 159)
			binary.LittleEndian.PutUint64(value[536+32:536+40], 159)
		},
		"wrong seals": func(value []byte) {
			binary.LittleEndian.PutUint32(value[280+48:280+52], 7)
			binary.LittleEndian.PutUint32(value[536+48:536+52], 7)
		},
		"runtime receipt substitution": func(value []byte) {
			value[344] ^= 1
		},
		"zero C7 program": func(value []byte) {
			for index := 216; index < 248; index++ {
				value[index] = 0
			}
		},
		"reversed time": func(value []byte) {
			binary.LittleEndian.PutUint64(value[744:752], 99)
		},
		"partial pread": func(value []byte) {
			binary.LittleEndian.PutUint32(value[760:764], 159)
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), raw...)
			mutate(mutated)
			if _, err := ParseControlSealReceiptSealReadbackV2(mutated); ControlSealFailureCode(
				err,
			) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func controlSealReceiptSealReadbackV2Fixture(
	t *testing.T,
) ControlSealReceiptSealReadbackV2 {
	t.Helper()
	runtimeRecord := MemrtControlSealReceiptV1{
		LifecycleGeneration: 1,
		RootGeneration:      1,
		TerminalControl:     0x0000_0000_0001_000c,
		ControlBase:         0x4000,
		Sequence:            2,
		ControlSHA256:       controlSealTestDigest("readback-control"),
		EvidenceSHA256:      controlSealTestDigest("readback-evidence"),
		PlanExtentSHA256:    controlSealTestDigest("readback-plan"),
	}
	runtimeRaw, err := runtimeRecord.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	stat := ControlSealReceiptMonitorStatV2{
		StDev:       101,
		StIno:       202,
		StMode:      0o100600,
		StUID:       1000,
		StGID:       1000,
		StNlink:     0,
		StSize:      160,
		RawFGetFL:   0,
		RawFGetFD:   1,
		Seals:       15,
		FstatResult: 0,
		FstatErrno:  0,
	}
	record := ControlSealReceiptSealReadbackV2{
		AttemptBindingSHA256:           controlSealTestDigest("readback-attempt"),
		ExecutionGenerationID:          controlSealTestDigest("readback-generation"),
		SinkObjectIdentitySHA256:       controlSealTestDigest("readback-sink"),
		BootstrapCommitSHA256:          controlSealTestDigest("readback-commit"),
		PrivateSinkReservationSHA256:   controlSealTestDigest("readback-reservation"),
		ControllerIdentitySHA256:       controlSealTestDigest("readback-controller"),
		C7R2ProgramSHA256:              controlSealTestDigest("readback-c7-r2"),
		TerminalCallsiteManifestSHA256: controlSealTestDigest("readback-manifest"),
		BeforeStat:                     stat,
		AfterStat:                      stat,
		RuntimeReceiptSHA256:           sha256.Sum256(runtimeRaw),
		Pread64CallsiteSHA256:          controlSealTestDigest("readback-pread"),
		BeforeFstatCallsiteSHA256:      controlSealTestDigest("readback-before-fstat"),
		AfterFstatCallsiteSHA256:       controlSealTestDigest("readback-after-fstat"),
		SealReadbackCallsiteSHA256:     controlSealTestDigest("readback-seals"),
		ObservationStartedNS:           100,
		ReceiptReadNS:                  101,
		ObservationCompletedNS:         102,
	}
	copy(record.RuntimeReceipt[:], runtimeRaw)
	return record
}
