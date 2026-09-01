package runtimeabi

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestControlSealV3ReceiptReadbackBarrierV1ExactIndependentWires(
	t *testing.T,
) {
	signal := runtimeCandidateReceiptSealedFixtureV1()
	signalWire, err := signal.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(signalWire) != ControlSealCandidateReceiptSealedBytesV1 ||
		hex.EncodeToString(signalWire) !=
			"5434435352534c3101000000a00000000f0000000100000000000000000000001111111111111111111111111111111111111111111111111111111111111111222222222222222222222222222222222222222222222222222222222222222233333333333333333333333333333333333333333333333333333333333333334444444444444444444444444444444444444444444444444444444444444444" {
		t.Fatalf("candidate receipt-sealed wire = %x", signalWire)
	}
	parsedSignal, err := ParseCandidateReceiptSealedV1(signalWire)
	if err != nil || parsedSignal != signal {
		t.Fatalf("candidate receipt-sealed parse = %+v, %v", parsedSignal, err)
	}
	signalSHA256, err := signal.DigestV1()
	if err != nil || hex.EncodeToString(signalSHA256[:]) !=
		"9af20327d1505f1b28b25fd0098347c59eca5adeff53cec4f42d56a7683fe3ab" {
		t.Fatalf("candidate receipt-sealed digest = %x, %v", signalSHA256, err)
	}

	accepted := runtimeControllerReceiptReadbackAcceptedFixtureV1()
	acceptedWire, err := accepted.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(acceptedWire) != ControlSealControllerReceiptReadbackAcceptedBytesV1 ||
		hex.EncodeToString(acceptedWire) !=
			"543443535242413101000000a00000000f0000000100000000000000000000001111111111111111111111111111111111111111111111111111111111111111222222222222222222222222222222222222222222222222222222222222222255555555555555555555555555555555555555555555555555555555555555556666666666666666666666666666666666666666666666666666666666666666" {
		t.Fatalf("controller readback-accepted wire = %x", acceptedWire)
	}
	parsedAccepted, err := ParseControllerReceiptReadbackAcceptedV1(acceptedWire)
	if err != nil || parsedAccepted != accepted {
		t.Fatalf("controller readback-accepted parse = %+v, %v", parsedAccepted, err)
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil || hex.EncodeToString(acceptedSHA256[:]) !=
		"e1f4075706faa0c16195014ac44664f9d9aa1e356b8dbb299747d53794fde60c" {
		t.Fatalf("controller readback-accepted digest = %x, %v", acceptedSHA256, err)
	}
}

func TestControlSealV3ReceiptReadbackBarrierV1RejectsFixedAuthorityDrift(
	t *testing.T,
) {
	signalWire, err := runtimeCandidateReceiptSealedFixtureV1().MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	acceptedWire, err := runtimeControllerReceiptReadbackAcceptedFixtureV1().MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		wire  []byte
		parse func([]byte) error
	}{
		"candidate": {
			wire: signalWire,
			parse: func(raw []byte) error {
				_, err := ParseCandidateReceiptSealedV1(raw)
				return err
			},
		},
		"controller": {
			wire: acceptedWire,
			parse: func(raw []byte) error {
				_, err := ParseControllerReceiptReadbackAcceptedV1(raw)
				return err
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutations := [][]byte{
				append([]byte(nil), test.wire[:len(test.wire)-1]...),
				append(append([]byte(nil), test.wire...), 0),
			}
			for _, offset := range []int{0, 8, 12, 16, 20, 24, 32, 64, 96, 128} {
				mutated := append([]byte(nil), test.wire...)
				if offset >= 32 {
					for index := offset; index < offset+32; index++ {
						mutated[index] = 0
					}
				} else {
					mutated[offset] ^= 1
				}
				mutations = append(mutations, mutated)
			}
			for index, mutated := range mutations {
				if bytes.Equal(mutated, test.wire) {
					t.Fatalf("mutation %d did not change the wire", index)
				}
				if err := test.parse(mutated); ControlSealFailureCode(err) != "CSE3004" {
					t.Fatalf("mutation %d failure = %v, want CSE3004", index, err)
				}
			}
		})
	}
}

func runtimeCandidateReceiptSealedFixtureV1() CandidateReceiptSealedV1 {
	return CandidateReceiptSealedV1{
		AttemptBindingSHA256:  runtimeFilledReceiptBarrierDigestV1(0x11),
		ExecutionGenerationID: runtimeFilledReceiptBarrierDigestV1(0x22),
		BootstrapCommitSHA256: runtimeFilledReceiptBarrierDigestV1(0x33),
		RuntimeReceiptSHA256:  runtimeFilledReceiptBarrierDigestV1(0x44),
	}
}

func runtimeControllerReceiptReadbackAcceptedFixtureV1() ControllerReceiptReadbackAcceptedV1 {
	return ControllerReceiptReadbackAcceptedV1{
		AttemptBindingSHA256:         runtimeFilledReceiptBarrierDigestV1(0x11),
		ExecutionGenerationID:        runtimeFilledReceiptBarrierDigestV1(0x22),
		CandidateReceiptSealedSHA256: runtimeFilledReceiptBarrierDigestV1(0x55),
		ReceiptSealReadbackSHA256:    runtimeFilledReceiptBarrierDigestV1(0x66),
	}
}

func runtimeFilledReceiptBarrierDigestV1(value byte) (result [32]byte) {
	for index := range result {
		result[index] = value
	}
	return result
}
