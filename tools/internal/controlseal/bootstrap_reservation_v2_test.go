package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestCSE3002CandidatePrivateSinkReservationV2IsPrepareTimeOnly(t *testing.T) {
	record := candidatePrivateSinkReservationV2Fixture()
	got, err := record.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	want := bootstrapReservationDigestOracleV2(
		"tetra.control-seal.candidate-private-sink-reservation.v2\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		u32leBootstrapReservationTest(record.PrivateSinkFD),
		i32leBootstrapReservationTest(record.PrePrepareEBADF),
		record.PrePrepareFcntlCallsiteSHA256[:],
	)
	if got != want {
		t.Fatalf("reservation digest = %x, want %x", got, want)
	}

	for name, mutate := range map[string]func(*CandidatePrivateSinkReservationV2){
		"wrong fd": func(value *CandidatePrivateSinkReservationV2) {
			value.PrivateSinkFD = 198
		},
		"missing EBADF": func(value *CandidatePrivateSinkReservationV2) {
			value.PrePrepareEBADF = 0
		},
		"zero attempt": func(value *CandidatePrivateSinkReservationV2) {
			value.AttemptBindingSHA256 = [32]byte{}
		},
		"zero generation": func(value *CandidatePrivateSinkReservationV2) {
			value.ExecutionGenerationID = [32]byte{}
		},
		"zero callsite": func(value *CandidatePrivateSinkReservationV2) {
			value.PrePrepareFcntlCallsiteSHA256 = [32]byte{}
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := record
			mutate(&mutated)
			if _, err := mutated.DigestV2(); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func TestCSE3002CandidateReceiptSinkAdoptionV1BindsPostCommitProof(t *testing.T) {
	record := candidateReceiptSinkAdoptionV1Fixture()
	got, err := record.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	want := bootstrapReservationDigestOracleV2(
		"tetra.control-seal.candidate-receipt-sink-adoption.v1\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		record.PrivateSinkReservationSHA256[:],
		record.BootstrapCommitSHA256[:],
		record.SinkObjectIdentitySHA256[:],
		record.ReceiptSealReadbackSHA256[:],
		record.CandidateProgramSHA256[:],
		record.PreDup3FcntlCallsiteSHA256[:],
		record.Dup3CallsiteSHA256[:],
		record.CloseSourceCallsiteSHA256[:],
		u32leBootstrapReservationTest(record.SourceFD),
		u32leBootstrapReservationTest(record.TargetFD),
		i32leBootstrapReservationTest(record.ExpectedEBADF),
	)
	if got != want {
		t.Fatalf("adoption digest = %x, want %x", got, want)
	}

	for name, mutate := range map[string]func(*CandidateReceiptSinkAdoptionV1){
		"wrong source": func(value *CandidateReceiptSinkAdoptionV1) {
			value.SourceFD = 197
		},
		"wrong target": func(value *CandidateReceiptSinkAdoptionV1) {
			value.TargetFD = 198
		},
		"wrong errno": func(value *CandidateReceiptSinkAdoptionV1) {
			value.ExpectedEBADF = 0
		},
		"missing commit": func(value *CandidateReceiptSinkAdoptionV1) {
			value.BootstrapCommitSHA256 = [32]byte{}
		},
		"missing sink": func(value *CandidateReceiptSinkAdoptionV1) {
			value.SinkObjectIdentitySHA256 = [32]byte{}
		},
		"missing readback": func(value *CandidateReceiptSinkAdoptionV1) {
			value.ReceiptSealReadbackSHA256 = [32]byte{}
		},
		"program substitution": func(value *CandidateReceiptSinkAdoptionV1) {
			value.CandidateProgramSHA256 = [32]byte{}
		},
		"fcntl substitution": func(value *CandidateReceiptSinkAdoptionV1) {
			value.PreDup3FcntlCallsiteSHA256 = [32]byte{}
		},
		"dup3 substitution": func(value *CandidateReceiptSinkAdoptionV1) {
			value.Dup3CallsiteSHA256 = [32]byte{}
		},
		"close substitution": func(value *CandidateReceiptSinkAdoptionV1) {
			value.CloseSourceCallsiteSHA256 = [32]byte{}
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := record
			mutate(&mutated)
			if _, err := mutated.DigestV1(); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func candidatePrivateSinkReservationV2Fixture() CandidatePrivateSinkReservationV2 {
	return CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          bootstrapReservationTestDigest("attempt"),
		ExecutionGenerationID:         bootstrapReservationTestDigest("generation"),
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: bootstrapReservationTestDigest("pre-prepare-fcntl"),
	}
}

func candidateReceiptSinkAdoptionV1Fixture() CandidateReceiptSinkAdoptionV1 {
	return CandidateReceiptSinkAdoptionV1{
		AttemptBindingSHA256:         bootstrapReservationTestDigest("attempt"),
		ExecutionGenerationID:        bootstrapReservationTestDigest("generation"),
		PrivateSinkReservationSHA256: bootstrapReservationTestDigest("reservation"),
		BootstrapCommitSHA256:        bootstrapReservationTestDigest("commit"),
		SinkObjectIdentitySHA256:     bootstrapReservationTestDigest("sink"),
		ReceiptSealReadbackSHA256:    bootstrapReservationTestDigest("readback"),
		CandidateProgramSHA256:       bootstrapReservationTestDigest("c5-r2"),
		PreDup3FcntlCallsiteSHA256:   bootstrapReservationTestDigest("pre-dup3-fcntl"),
		Dup3CallsiteSHA256:           bootstrapReservationTestDigest("dup3"),
		CloseSourceCallsiteSHA256:    bootstrapReservationTestDigest("close198"),
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
}

func bootstrapReservationTestDigest(label string) [32]byte {
	return sha256.Sum256([]byte("control-seal-bootstrap-reservation-v2/" + label))
}

func bootstrapReservationDigestOracleV2(domain string, parts ...[]byte) [32]byte {
	hash := sha256.New()
	_, _ = hash.Write([]byte(domain))
	for _, part := range parts {
		_, _ = hash.Write(part)
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func u32leBootstrapReservationTest(value uint32) []byte {
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], value)
	return encoded[:]
}

func i32leBootstrapReservationTest(value int32) []byte {
	return u32leBootstrapReservationTest(uint32(value))
}
