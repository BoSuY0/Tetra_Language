package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestControlSealBootstrapReservationV2AndAdoptionV1AreCausal(t *testing.T) {
	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          controlSealTestDigest("reservation-attempt"),
		ExecutionGenerationID:         controlSealTestDigest("reservation-generation"),
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: controlSealTestDigest("pre-prepare-fcntl"),
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	if reservationSHA256 != runtimeABIReservationOracle(
		"tetra.control-seal.candidate-private-sink-reservation.v2\x00",
		reservation.AttemptBindingSHA256[:],
		reservation.ExecutionGenerationID[:],
		runtimeABIReservationU32(reservation.PrivateSinkFD),
		runtimeABIReservationI32(reservation.PrePrepareEBADF),
		reservation.PrePrepareFcntlCallsiteSHA256[:],
	) {
		t.Fatal("prepare-time reservation digest drifted")
	}

	adoption := CandidateReceiptSinkAdoptionV1{
		AttemptBindingSHA256:         reservation.AttemptBindingSHA256,
		ExecutionGenerationID:        reservation.ExecutionGenerationID,
		PrivateSinkReservationSHA256: reservationSHA256,
		BootstrapCommitSHA256:        controlSealTestDigest("commit"),
		SinkObjectIdentitySHA256:     controlSealTestDigest("sink"),
		ReceiptSealReadbackSHA256:    controlSealTestDigest("readback"),
		CandidateProgramSHA256:       controlSealTestDigest("c5-r2"),
		PreDup3FcntlCallsiteSHA256:   controlSealTestDigest("pre-dup3-fcntl"),
		Dup3CallsiteSHA256:           controlSealTestDigest("dup3"),
		CloseSourceCallsiteSHA256:    controlSealTestDigest("close198"),
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	adoptionSHA256, err := adoption.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	if adoptionSHA256 != runtimeABIReservationOracle(
		"tetra.control-seal.candidate-receipt-sink-adoption.v1\x00",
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
	) {
		t.Fatal("post-COMMIT adoption digest drifted")
	}

	adoption.ReceiptSealReadbackSHA256 = [32]byte{}
	if _, err := adoption.DigestV1(); ControlSealFailureCode(err) != "CSE3002" {
		t.Fatalf("missing readback failure = %v, want CSE3002", err)
	}
	reservation.PrePrepareEBADF = 0
	if _, err := reservation.DigestV2(); ControlSealFailureCode(err) != "CSE3002" {
		t.Fatalf("missing pre-PREPARE observation failure = %v, want CSE3002", err)
	}
}

func runtimeABIReservationOracle(domain string, parts ...[]byte) [32]byte {
	hash := sha256.New()
	_, _ = hash.Write([]byte(domain))
	for _, part := range parts {
		_, _ = hash.Write(part)
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func runtimeABIReservationU32(value uint32) []byte {
	var result [4]byte
	binary.LittleEndian.PutUint32(result[:], value)
	return result[:]
}

func runtimeABIReservationI32(value int32) []byte {
	return runtimeABIReservationU32(uint32(value))
}
