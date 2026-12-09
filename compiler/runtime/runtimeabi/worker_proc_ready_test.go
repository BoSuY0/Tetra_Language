package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestControlSealV3WorkerProcReadyV2ExactWireAndV1Rejection(t *testing.T) {
	ready := WorkerProcReadyV2{
		AttemptBindingSHA256:    controlSealTestDigest("v2-attempt"),
		ExecutionGenerationID:   controlSealTestDigest("v2-generation"),
		WorkerIdentitySHA256:    controlSealTestDigest("v2-worker"),
		ProcExchangeRootSHA256:  controlSealTestDigest("v2-root"),
		AdoptionAckV2SHA256:     controlSealTestDigest("v2-ack"),
		ProcTransferSHA256:      controlSealTestDigest("v2-transfer"),
		ChannelCloseProofSHA256: controlSealTestDigest("v2-close"),
	}
	wire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != ControlSealWorkerProcReadyBytesV2 ||
		!bytes.Equal(wire[:8], []byte("T4CSWPR2")) ||
		binary.LittleEndian.Uint32(wire[8:12]) != 2 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 256 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		controlSealDigestAt(wire, 184) != ready.ProcTransferSHA256 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		t.Fatalf("WorkerProcReadyV2 wire differs: %x", wire)
	}
	if parsed, err := ParseWorkerProcReadyV2(wire); err != nil || parsed != ready {
		t.Fatalf("WorkerProcReadyV2 round trip = %#v, %v", parsed, err)
	}
	preimage := append([]byte("tetra.control-seal.worker-proc-ready.v2\x00"), wire...)
	wantDigest := sha256.Sum256(preimage)
	if got, err := ready.DigestV2(); err != nil || got != wantDigest {
		t.Fatalf("WorkerProcReadyV2 digest = %x, %v; want %x", got, err, wantDigest)
	}
	legacy := WorkerProcReadyV1{
		AttemptBindingSHA256:    ready.AttemptBindingSHA256,
		ExecutionGenerationID:   ready.ExecutionGenerationID,
		WorkerIdentitySHA256:    ready.WorkerIdentitySHA256,
		ProcExchangeRootSHA256:  ready.ProcExchangeRootSHA256,
		AdoptionAckV2SHA256:     ready.AdoptionAckV2SHA256,
		WorkerFilterSHA256:      controlSealTestDigest("v1-filter"),
		ChannelCloseProofSHA256: ready.ChannelCloseProofSHA256,
	}
	legacyWire, err := legacy.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseWorkerProcReadyV2(legacyWire); ControlSealFailureCode(err) != "CSE3004" {
		t.Fatalf("V1 rejection = %v, want CSE3004", err)
	}
}
