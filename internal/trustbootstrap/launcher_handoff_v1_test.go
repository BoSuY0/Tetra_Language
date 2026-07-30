package trustbootstrap

import (
	"bytes"
	"testing"
)

func validHandoffBinding() HandoffBinding {
	return HandoffBinding{
		RootGeneration: 1,
		ObjectBytes:    1232,
		PublicDigest:   filled32(0x31),
		Nonce:          filled32(0x42),
		DeadlineNS:     5_000_000_001,
	}
}

func TestOpaqueHandoffRequiresOp2Op6Op7AndCloseOrder(t *testing.T) {
	machine := NewHandoffMachine()
	binding := validHandoffBinding()
	if err := machine.Apply(ControlRequest{
		Operation:         OperationInstallAuthority,
		RequestGeneration: 1,
		RootGeneration:    1,
		ObjectBytes:       1024,
		ObjectDigest:      filled32(0x11),
		TimeoutNS:         5_000_000_000,
		HasFD:             true,
		CredentialCount:   1,
		RightsCount:       1,
	}, false); err != nil {
		t.Fatal(err)
	}
	if err := machine.Apply(binding.Operation6(), true); err != nil {
		t.Fatal(err)
	}
	if machine.ReadinessBits()&TLSCredentialValid != 0 {
		t.Fatal("credential validity published before sender close confirmation")
	}
	if err := machine.Apply(binding.Operation7(), true); err != nil {
		t.Fatal(err)
	}
	if machine.ReadinessBits()&TLSCredentialValid == 0 {
		t.Fatal("credential validity not published after operation 7")
	}
}

func TestOpaqueHandoffRejectsSubstitutionReplayAndFDCardinality(t *testing.T) {
	for name, mutate := range map[string]func(ControlRequest) ControlRequest{
		"missing-fd": func(value ControlRequest) ControlRequest {
			value.HasFD = false
			value.RightsCount = 0
			return value
		},
		"extra-fd": func(value ControlRequest) ControlRequest {
			value.RightsCount = 2
			return value
		},
		"wrong-nonce": func(value ControlRequest) ControlRequest {
			value.OperationBinding[0] ^= 1
			return value
		},
		"deadline": func(value ControlRequest) ControlRequest {
			value.AbsoluteDeadlineNS++
			return value
		},
	} {
		t.Run(name, func(t *testing.T) {
			machine := NewHandoffMachine()
			if err := machine.Apply(authorityRequest(), false); err != nil {
				t.Fatal(err)
			}
			binding := validHandoffBinding()
			op6 := binding.Operation6()
			if name == "wrong-nonce" || name == "deadline" {
				if err := machine.Apply(op6, true); err != nil {
					t.Fatal(err)
				}
				op7 := mutate(binding.Operation7())
				if err := machine.Apply(op7, true); err == nil {
					t.Fatal("substituted operation 7 was accepted")
				}
				return
			}
			if err := machine.Apply(mutate(op6), true); err == nil {
				t.Fatal("invalid operation 6 was accepted")
			}
		})
	}

	machine := NewHandoffMachine()
	if err := machine.Apply(authorityRequest(), false); err != nil {
		t.Fatal(err)
	}
	op6 := validHandoffBinding().Operation6()
	if err := machine.Apply(op6, true); err != nil {
		t.Fatal(err)
	}
	if err := machine.Apply(op6, true); err == nil {
		t.Fatal("operation 6 replay was accepted")
	}
}

func TestControlRequestCodecIsExact128ByteNetworkABI(t *testing.T) {
	request := validHandoffBinding().Operation6()
	raw, err := EncodeControlRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 128 {
		t.Fatalf("encoded bytes = %d", len(raw))
	}
	decoded, err := DecodeControlRequest(raw)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Operation != request.Operation ||
		decoded.RequestGeneration != request.RequestGeneration ||
		!bytes.Equal(decoded.ObjectDigest[:], request.ObjectDigest[:]) {
		t.Fatal("control request round trip mismatch")
	}
	raw[127] = 1
	if _, err := DecodeControlRequest(raw); err == nil {
		t.Fatal("nonzero reserved byte was accepted")
	}
}

func authorityRequest() ControlRequest {
	return ControlRequest{
		Operation:         OperationInstallAuthority,
		RequestGeneration: 1,
		RootGeneration:    1,
		ObjectBytes:       1024,
		ObjectDigest:      filled32(0x11),
		TimeoutNS:         5_000_000_000,
		HasFD:             true,
		CredentialCount:   1,
		RightsCount:       1,
	}
}

func filled32(value byte) [32]byte {
	var result [32]byte
	for index := range result {
		result[index] = value
	}
	return result
}
