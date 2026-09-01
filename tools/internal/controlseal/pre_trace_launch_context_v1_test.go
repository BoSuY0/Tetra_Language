package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func preTraceLaunchContextFixtureV1(role uint32) ControlSealPreTraceLaunchContextV1 {
	sequence := uint64(0)
	if role == TraceRoleWorker {
		sequence = 1
	}
	return ControlSealPreTraceLaunchContextV1{
		ImageRole:                  role,
		Sequence:                   sequence,
		AttemptBindingSHA256:       testDigest("c9-attempt"),
		ExecutionGenerationID:      testDigest("c9-generation"),
		RoleELFSHA256:              testDigest("c9-role-elf-" + string(rune(role))),
		ControllerIdentitySHA256:   testDigest("c9-controller"),
		CaptureContractSHA256:      testDigest("c9-contract"),
		ReceiptSinkPolicySHA256:    testDigest("c9-sink-policy"),
		CaptureReadyCallsiteSHA256: testDigest("c9-ready-callsite"),
	}
}

func TestCSE3001PreTraceLaunchContextV1IsLiteralAndAttemptBound(t *testing.T) {
	candidate := preTraceLaunchContextFixtureV1(TraceRoleCandidate)
	worker := preTraceLaunchContextFixtureV1(TraceRoleWorker)
	candidateWire, err := candidate.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	workerWire, err := worker.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(candidateWire) != ControlSealPreTraceLaunchContextBytesV1 ||
		string(candidateWire[:8]) != "T4CSLCX1" ||
		binary.LittleEndian.Uint32(candidateWire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(candidateWire[12:16]) != 256 ||
		binary.LittleEndian.Uint32(candidateWire[16:20]) != TraceRoleCandidate ||
		binary.LittleEndian.Uint32(candidateWire[20:24]) != 0x0f ||
		binary.LittleEndian.Uint64(candidateWire[24:32]) != 0 {
		t.Fatalf("candidate context fixed bytes drifted: %x", candidateWire[:32])
	}
	if parsed, err := ParseControlSealPreTraceLaunchContextV1(
		candidateWire, TraceRoleCandidate,
	); err != nil || parsed != candidate {
		t.Fatalf("candidate context round trip: %#v, %v", parsed, err)
	}
	if parsed, err := ParseControlSealPreTraceLaunchContextV1(
		workerWire, TraceRoleWorker,
	); err != nil || parsed != worker {
		t.Fatalf("worker context round trip: %#v, %v", parsed, err)
	}
	wantCandidate := sha256.Sum256(append(
		[]byte("tetra.control-seal.pre-trace-launch-context.v1\x00"),
		candidateWire...,
	))
	if got, err := candidate.DigestV1(); err != nil || got != wantCandidate {
		t.Fatalf("candidate context digest = %x, %v", got, err)
	}
	wantPair := sha256.Sum256(append(append(
		[]byte("tetra.control-seal.pre-trace-launch-context-pair.v1\x00"),
		candidateWire...,
	), workerWire...))
	if got, err := ControlSealPreTraceLaunchContextPairDigestV1(
		candidate, worker,
	); err != nil || got != wantPair {
		t.Fatalf("context pair digest = %x, %v", got, err)
	}

	for name, offset := range map[string]int{
		"magic": 0, "role": 16, "flags": 20, "sequence": 24,
		"attempt": 32, "generation": 64, "elf": 96, "controller": 128,
		"contract": 160, "sink": 192, "callsite": 224,
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), candidateWire...)
			mutated[offset] ^= 1
			parsed, err := ParseControlSealPreTraceLaunchContextV1(
				mutated, TraceRoleCandidate,
			)
			if err == nil {
				err = ValidateControlSealPreTraceLaunchContextV1(parsed, candidate)
			}
			if FailureCode(err) != "CSE3001" {
				t.Fatalf("mutation failure = %v, want CSE3001", err)
			}
		})
	}
}

func TestCSE3001ControlSealFinalELFSetV2KeepsOrderedRoleLabels(t *testing.T) {
	candidate := testDigest("candidate-elf-v2")
	worker := testDigest("worker-elf-v2")
	controller := testDigest("controller-elf-v2")
	got, err := ControlSealFinalELFSetSHA256V2(candidate, worker, controller)
	if err != nil {
		t.Fatal(err)
	}
	preimage := []byte("tetra.control-seal.final-elf-set.v2\x00")
	for _, row := range []struct {
		role uint32
		sha  [32]byte
	}{{3, [32]byte{}}, {5, candidate}, {6, worker}, {7, controller}} {
		var encoded [4]byte
		binary.LittleEndian.PutUint32(encoded[:], row.role)
		preimage = append(preimage, encoded[:]...)
		if row.role != 3 {
			preimage = append(preimage, row.sha[:]...)
		}
	}
	want := sha256.Sum256(preimage)
	if got != want {
		t.Fatalf("final ELF set = %x, want %x", got, want)
	}
	swapped, err := ControlSealFinalELFSetSHA256V2(worker, candidate, controller)
	if err != nil || swapped == got {
		t.Fatalf("role substitution was not rejected by identity: %x, %v", swapped, err)
	}
	repeated, err := ControlSealFinalELFSetSHA256V2(candidate, candidate, candidate)
	if err != nil || repeated == ([32]byte{}) {
		t.Fatalf("repeated role image set = %x, %v", repeated, err)
	}
	if _, err := ControlSealFinalELFSetSHA256V2(
		[32]byte{}, worker, controller,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("zero candidate digest failure = %v, want CSE3001", err)
	}
}
