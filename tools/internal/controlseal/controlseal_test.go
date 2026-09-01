package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

func testDigest(label string) [32]byte { return sha256.Sum256([]byte(label)) }

func testMemrtReceipt() []byte {
	raw := make([]byte, 160)
	binary.LittleEndian.PutUint32(raw[0:4], 1)
	binary.LittleEndian.PutUint32(raw[4:8], 160)
	binary.LittleEndian.PutUint64(raw[8:16], 1)
	binary.LittleEndian.PutUint64(raw[16:24], 1)
	binary.LittleEndian.PutUint64(raw[24:32], 0x0000_0000_0001_000c)
	binary.LittleEndian.PutUint64(raw[32:40], 0x1000_0000)
	binary.LittleEndian.PutUint64(raw[40:48], 4096)
	binary.LittleEndian.PutUint32(raw[48:52], 15)
	binary.LittleEndian.PutUint64(raw[56:64], 2)
	for index, offset := range []int{64, 96, 128} {
		digest := testDigest(fmt.Sprintf("extent-%d", index))
		copy(raw[offset:offset+32], digest[:])
	}
	return raw
}

func testTraceReceipt(role uint32, attempt [32]byte) []byte {
	raw := make([]byte, 512)
	copy(
		raw[:16],
		[]byte{'T', 'E', 'T', 'R', 'A', 'T', 'R', 'A', 'C', 'E', 'I', 'S', 'O', 'V', '1', 0},
	)
	binary.LittleEndian.PutUint32(raw[16:20], 512)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], role)
	binary.LittleEndian.PutUint32(raw[28:32], 31)
	copy(raw[32:64], attempt[:])
	for offset := 64; offset < 352; offset += 32 {
		digest := testDigest(fmt.Sprintf("trace-%d-%d", role, offset))
		copy(raw[offset:offset+32], digest[:])
	}
	binary.LittleEndian.PutUint64(raw[384:392], uint64(100+role))
	binary.LittleEndian.PutUint64(raw[392:400], 1)
	binary.LittleEndian.PutUint32(raw[400:404], 1)
	binary.LittleEndian.PutUint32(raw[412:416], 1)
	hasher := sha256.New()
	hasher.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	hasher.Write(raw)
	copy(raw[352:384], hasher.Sum(nil))
	return raw
}

func testTracePair() []byte {
	attempt := testDigest("trace-attempt")
	return append(testTraceReceipt(5, attempt), testTraceReceipt(6, attempt)...)
}

func TestCSE3003CredentialPacketRequiresOneKernelCredential(t *testing.T) {
	want := PeerIdentity{PID: 100, UID: 1000, GID: 1000}
	valid := PacketObservation{
		PayloadBytes: 512, RightsCount: 7, Credentials: []PeerIdentity{want},
		ReceiveFlags: MessageCmsgCloexec,
	}
	if err := ValidateCredentialledPacket(valid, want, 512, 7); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PacketObservation){
		"missing":   func(value *PacketObservation) { value.Credentials = nil },
		"duplicate": func(value *PacketObservation) { value.Credentials = append(value.Credentials, want) },
		"peek":      func(value *PacketObservation) { value.ReceiveFlags |= MessagePeek },
		"truncated": func(value *PacketObservation) { value.MessageFlags |= MessageCtrunc },
		"rights":    func(value *PacketObservation) { value.RightsCount-- },
	} {
		t.Run(name, func(t *testing.T) {
			value := valid
			value.Credentials = append([]PeerIdentity(nil), valid.Credentials...)
			mutate(&value)
			if err := ValidateCredentialledPacket(value, want, 512, 7); FailureCode(
				err,
			) != "CSE3003" {
				t.Fatalf("failure = %v", err)
			}
		})
	}
}

func TestCapabilityTableRejectsDuplicateOrdinalAndTarget(t *testing.T) {
	rows := CanonicalCapabilityTableV3()
	if err := ValidateCapabilityTableV3(rows); err != nil {
		t.Fatal(err)
	}
	mutated := append([]CapabilityRowV3(nil), rows...)
	mutated[1].TargetFD = mutated[0].TargetFD
	if err := ValidateCapabilityTableV3(mutated); FailureCode(err) != "CSE3002" {
		t.Fatalf("failure = %v", err)
	}
}

func TestPreadPlanRejectsRetryShortReadAndRevocationLoss(t *testing.T) {
	plan, err := PreadPlanV3(0x1000_0000, 0x1000_2000, 0x2000_0000, 0x4000_0000)
	if err != nil {
		t.Fatal(err)
	}
	observations := make([]PreadObservationV3, len(plan))
	for index, row := range plan {
		observations[index] = PreadObservationV3{
			CallsiteID: row.CallsiteID, FD: 201, Offset: row.Offset,
			Requested: row.Length, Read: row.Length, Attempts: 1, OldMMRevokedBit33: true,
		}
	}
	if err := ValidatePreadObservationsV3(plan, observations); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PreadObservationV3){
		"retry":      func(value *PreadObservationV3) { value.Attempts = 2 },
		"short":      func(value *PreadObservationV3) { value.Read-- },
		"revocation": func(value *PreadObservationV3) { value.OldMMRevokedBit33 = false },
	} {
		t.Run(name, func(t *testing.T) {
			copyOf := append([]PreadObservationV3(nil), observations...)
			mutate(&copyOf[5])
			if err := ValidatePreadObservationsV3(plan, copyOf); FailureCode(err) != "CSE3005" {
				t.Fatalf("failure = %v", err)
			}
		})
	}
}

func testSnapshotInput() SnapshotInputV1 {
	objects := [9][]byte{
		[]byte("maps-one\n"), []byte("maps-one\n"), testMemrtReceipt(),
		bytes.Repeat([]byte{1}, 4096), bytes.Repeat([]byte{2}, 4096),
		bytes.Repeat([]byte{3}, 528384), bytes.Repeat([]byte{1}, 4096),
		bytes.Repeat([]byte{2}, 4096), bytes.Repeat([]byte{3}, 528384),
	}
	return SnapshotInputV1{
		AttemptBindingSHA256:  testDigest("attempt"),
		ExecutionGenerationID: testDigest("generation"),
		ActivationSHA256:      testDigest("activation"),
		CaptureContractSHA256: testDigest("contract"),
		CandidateELFSHA256:    testDigest("candidate-elf"),
		Objects:               objects,
	}
}

func TestSealSnapshotContainerAndRawBundleV2ExactLayout(t *testing.T) {
	snapshot, err := BuildSnapshotContainerV1(testSnapshotInput())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot) != SnapshotContainerBytesV1 || string(snapshot[:8]) != "T4CSSNP1" {
		t.Fatalf("snapshot shape = %d/%q", len(snapshot), snapshot[:8])
	}
	if err := ValidateSnapshotContainerV1(snapshot); err != nil {
		t.Fatal(err)
	}
	input := RawBundleInputV2{
		SnapshotContainer:     snapshot,
		TraceReceiptPair:      testTracePair(),
		LaunchReceipt:         []byte("{\"schema\":\"L2\"}"),
		SnapshotReceipt:       []byte("{\"schema\":\"S3\"}"),
		ExitReceipt:           []byte("{\"schema\":\"E\"}"),
		CaptureReceipt:        []byte("{\"schema\":\"X3\"}"),
		AttemptBindingSHA256:  testDigest("attempt"),
		ExecutionGenerationID: testDigest("generation"),
		CaptureContractSHA256: testDigest("contract"),
	}
	bundle, root, err := BuildRawBundleV2(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle) != RawBundleBytesV2 || string(bundle[:8]) != "T4CSRAW2" ||
		binary.LittleEndian.Uint32(bundle[24:28]) != 14 {
		t.Fatalf(
			"raw bundle shape = %d/%q/%d",
			len(bundle),
			bundle[:8],
			binary.LittleEndian.Uint32(bundle[24:28]),
		)
	}
	if got, err := ValidateRawBundleV2(bundle); err != nil || got != root {
		t.Fatalf("raw bundle round trip: %x, %v", got, err)
	}
	for name, offset := range map[string]int{
		"row": 512, "padding": 4095, "payload": 3_444_736,
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), bundle...)
			mutated[offset] ^= 1
			if _, err := ValidateRawBundleV2(mutated); FailureCode(err) != "CSE3007" {
				t.Fatalf("failure = %v", err)
			}
		})
	}
}

func TestSealVerdictRejectsOldSchemaRestampAndPublication(t *testing.T) {
	valid := VerdictSummaryV3{
		Schema: "tetra.v1.control-seal-domain-verdict.v3", ProtocolABI: 3,
		Verdict: "PASS", FailureCode: "NONE", TechnicalPromotionEligible: true,
		ExternalPublicationAuthorized: false,
	}
	if err := ValidateVerdictSummaryV3(valid); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		mutate func(*VerdictSummaryV3)
		code   string
	}{
		"old-schema": {func(value *VerdictSummaryV3) {
			value.Schema = "tetra.v1.control-seal-domain-verdict.v2"
		}, "CSE3009"},
		"failure": {func(value *VerdictSummaryV3) {
			value.FailureCode = "CSE3009"
		}, "CSE3009"},
		"publish": {func(value *VerdictSummaryV3) {
			value.ExternalPublicationAuthorized = true
		}, "CSE3010"},
	} {
		t.Run(name, func(t *testing.T) {
			value := valid
			test.mutate(&value)
			if err := ValidateVerdictSummaryV3(value); FailureCode(err) != test.code {
				t.Fatalf("failure = %v", err)
			}
		})
	}
}
