//go:build !linux

package controlseal

func WriteSealedRawEvidenceOutputFDV1(int, []byte) error {
	return failure("CSE3009", "raw-output sealing requires Linux")
}

func WriteSealedRawEvidenceOutputFDV8(int, CaptureContractV8, []byte) error {
	return failure("CSE3009", "C8 raw-output sealing requires Linux")
}

func WriteSealedRawEvidenceOutputFDV10(int, CaptureContractV10, []byte) error {
	return failure("CSE3009", "C10 raw-output sealing requires Linux")
}

func WriteSealedRawEvidenceOutputFDV11(int, CaptureContractV11, []byte) error {
	return failure("CSE3009", "C11 raw-output sealing requires Linux")
}

func WriteSealedRawEvidenceOutputFDV14(int, CaptureContractV14, []byte) error {
	return failure("CSE3009", "C14 raw-output sealing requires Linux")
}

func WriteSealedRawEvidenceOutputFDV15(int, CaptureContractV15, []byte) error {
	return failure("CSE3009", "C15 raw-output sealing requires Linux")
}

func LoadSealedRawEvidenceOutputFDV1(
	int,
	[32]byte,
) (RawEvidenceOutputEnvelopeV1, error) {
	return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output replay requires Linux")
}

func LoadSealedRawEvidenceOutputFDV8(
	int,
	CaptureContractV8,
) (RawEvidenceOutputEnvelopeV1, error) {
	return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "C8 raw-output replay requires Linux")
}

func LoadSealedRawEvidenceOutputFDV10(
	int,
	CaptureContractV10,
) (RawEvidenceOutputEnvelopeV1, error) {
	return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "C10 raw-output replay requires Linux")
}

func LoadSealedRawEvidenceOutputFDV11(
	int,
	CaptureContractV11,
) (RawEvidenceOutputEnvelopeV1, error) {
	return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "C11 raw-output replay requires Linux")
}

func LoadSealedRawEvidenceOutputFDV14(
	int,
	CaptureContractV14,
) (RawEvidenceOutputEnvelopeV1, error) {
	return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "C14 raw-output replay requires Linux")
}

func LoadSealedRawEvidenceOutputFDV15(
	int,
	CaptureContractV15,
) (RawEvidenceOutputEnvelopeV1, error) {
	return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "C15 raw-output replay requires Linux")
}
