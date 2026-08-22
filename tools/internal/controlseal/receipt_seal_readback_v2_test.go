package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestCSE3002ReceiptSealReadbackV2RejectsDigestOnlyEvidence(t *testing.T) {
	record := receiptSealReadbackV2Fixture()
	raw, err := record.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != ControlSealReceiptSealReadbackBytesV2 ||
		!bytes.Equal(raw[0:8], []byte("T4CSRBR2")) ||
		!bytes.Equal(raw[344:504], record.RuntimeReceipt[:]) {
		t.Fatalf("readback layout drifted: %x", raw)
	}
	digest, err := record.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.New()
	_, _ = want.Write([]byte("tetra.control-seal.receipt-seal-readback.v2\x00"))
	_, _ = want.Write(raw)
	if !bytes.Equal(digest[:], want.Sum(nil)) {
		t.Fatalf("readback digest = %x, want %x", digest, want.Sum(nil))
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
		CandidateProgramSHA256:       bootstrapReservationTestDigest("v2-c5-r2"),
		PreDup3FcntlCallsiteSHA256:   bootstrapReservationTestDigest("v2-pre-dup3"),
		Dup3CallsiteSHA256:           bootstrapReservationTestDigest("v2-dup3"),
		CloseSourceCallsiteSHA256:    bootstrapReservationTestDigest("v2-close198"),
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	adoptionDigest, err := adoption.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	wantAdoption := bootstrapReservationDigestOracleV2(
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
		u32leBootstrapReservationTest(adoption.SourceFD),
		u32leBootstrapReservationTest(adoption.TargetFD),
		i32leBootstrapReservationTest(adoption.ExpectedEBADF),
	)
	if adoptionDigest != wantAdoption {
		t.Fatalf("adoption digest = %x, want %x", adoptionDigest, wantAdoption)
	}

	for name, mutate := range map[string]func([]byte){
		"old ABI": func(value []byte) {
			binary.LittleEndian.PutUint32(value[8:12], 1)
		},
		"writable monitor": func(value []byte) {
			binary.LittleEndian.PutUint32(value[280+40:280+44], 2)
			binary.LittleEndian.PutUint32(value[536+40:536+44], 2)
		},
		"self-reported stat": func(value []byte) {
			value[536] ^= 1
		},
		"digest-only receipt": func(value []byte) {
			for index := 344; index < 504; index++ {
				value[index] = 0
			}
		},
		"callsite substitution": func(value []byte) {
			for index := 600; index < 632; index++ {
				value[index] = 0
			}
		},
		"partial pread": func(value []byte) {
			binary.LittleEndian.PutUint32(value[760:764], 159)
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), raw...)
			mutate(mutated)
			if _, err := ParseControlSealReceiptSealReadbackV2(mutated); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func receiptSealReadbackV2Fixture() ControlSealReceiptSealReadbackV2 {
	runtimeRaw := controlSealReadbackTestRuntimeReceipt()
	stat := ControlSealReceiptMonitorStatV2{
		StDev:       301,
		StIno:       302,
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
		AttemptBindingSHA256:           bootstrapReservationTestDigest("v2-attempt"),
		ExecutionGenerationID:          bootstrapReservationTestDigest("v2-generation"),
		SinkObjectIdentitySHA256:       bootstrapReservationTestDigest("v2-sink"),
		BootstrapCommitSHA256:          bootstrapReservationTestDigest("v2-commit"),
		PrivateSinkReservationSHA256:   bootstrapReservationTestDigest("v2-reservation"),
		ControllerIdentitySHA256:       bootstrapReservationTestDigest("v2-controller"),
		C7R2ProgramSHA256:              bootstrapReservationTestDigest("v2-c7-r2"),
		TerminalCallsiteManifestSHA256: bootstrapReservationTestDigest("v2-manifest"),
		BeforeStat:                     stat,
		AfterStat:                      stat,
		RuntimeReceiptSHA256:           sha256.Sum256(runtimeRaw[:]),
		Pread64CallsiteSHA256:          bootstrapReservationTestDigest("v2-pread"),
		BeforeFstatCallsiteSHA256:      bootstrapReservationTestDigest("v2-before-fstat"),
		AfterFstatCallsiteSHA256:       bootstrapReservationTestDigest("v2-after-fstat"),
		SealReadbackCallsiteSHA256:     bootstrapReservationTestDigest("v2-seals"),
		ObservationStartedNS:           200,
		ReceiptReadNS:                  201,
		ObservationCompletedNS:         202,
	}
	record.RuntimeReceipt = runtimeRaw
	return record
}

func controlSealReadbackTestRuntimeReceipt() [160]byte {
	var raw [160]byte
	binary.LittleEndian.PutUint32(raw[0:4], 1)
	binary.LittleEndian.PutUint32(raw[4:8], 160)
	binary.LittleEndian.PutUint64(raw[8:16], 1)
	binary.LittleEndian.PutUint64(raw[16:24], 1)
	binary.LittleEndian.PutUint64(raw[24:32], 0x0000_0000_0001_000c)
	binary.LittleEndian.PutUint64(raw[32:40], 0x4000)
	binary.LittleEndian.PutUint64(raw[40:48], 4096)
	binary.LittleEndian.PutUint32(raw[48:52], 15)
	binary.LittleEndian.PutUint64(raw[56:64], 2)
	for offset, label := range map[int]string{
		64:  "v2-runtime-control",
		96:  "v2-runtime-evidence",
		128: "v2-runtime-plan",
	} {
		digest := bootstrapReservationTestDigest(label)
		copy(raw[offset:offset+32], digest[:])
	}
	return raw
}
