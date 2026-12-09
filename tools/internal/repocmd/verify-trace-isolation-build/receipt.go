package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

const traceIsolationReceiptBytes = 512

var traceIsolationReceiptMagic = []byte{
	'T', 'E', 'T', 'R', 'A', 'T', 'R', 'A', 'C', 'E', 'I', 'S', 'O', 'V', '1', 0,
}

type traceReceiptExpectations struct {
	ImageRole               uint32
	AuthenticatedAttempt    [32]byte
	BuildInputDigest        [32]byte
	ExecutableClosureDigest [32]byte
	ELFPropertyDigest       [32]byte
	ProcessIdentityDigest   [32]byte
	KernelTranscriptDigest  [32]byte
	BootNegativeSetDigest   [32]byte
	ParentReceiptDigest     [32]byte
	ChildLaunchPlanDigest   [32]byte
	SeccompLineageDigest    [32]byte
	StarttimeTicks          uint64
	ExecGeneration          uint64
}

func validateTraceIsolationReceipt(
	receipt []byte,
	expected traceReceiptExpectations,
) ([32]byte, error) {
	var zero [32]byte
	if len(receipt) != traceIsolationReceiptBytes {
		return zero, fmt.Errorf("trace-isolation receipt has %d bytes, want 512", len(receipt))
	}
	if expected.ImageRole < 1 || expected.ImageRole > 6 {
		return zero, errors.New("expected receipt image role is outside the closed role set")
	}
	if !bytes.Equal(receipt[0:16], traceIsolationReceiptMagic) ||
		binary.LittleEndian.Uint32(receipt[16:20]) != traceIsolationReceiptBytes ||
		binary.LittleEndian.Uint32(receipt[20:24]) != 1 ||
		binary.LittleEndian.Uint32(receipt[24:28]) != expected.ImageRole ||
		binary.LittleEndian.Uint32(receipt[28:32]) != 31 {
		return zero, errors.New("trace-isolation receipt fixed header mismatch")
	}
	expectedDigests := []struct {
		name   string
		offset int
		value  *[32]byte
	}{
		{"authenticated launch attempt", 32, &expected.AuthenticatedAttempt},
		{"build input", 64, &expected.BuildInputDigest},
		{"executable closure", 96, &expected.ExecutableClosureDigest},
		{"ELF property", 128, &expected.ELFPropertyDigest},
		{"process identity", 160, &expected.ProcessIdentityDigest},
		{"kernel transcript", 192, &expected.KernelTranscriptDigest},
		{"boot negative set", 224, &expected.BootNegativeSetDigest},
		{"parent receipt", 256, &expected.ParentReceiptDigest},
		{"child launch plan", 288, &expected.ChildLaunchPlanDigest},
		{"resolved seccomp lineage", 320, &expected.SeccompLineageDigest},
	}
	for _, item := range expectedDigests {
		if !bytes.Equal(receipt[item.offset:item.offset+32], item.value[:]) {
			return zero, fmt.Errorf("trace-isolation receipt %s digest mismatch", item.name)
		}
	}
	if binary.LittleEndian.Uint64(receipt[384:392]) != expected.StarttimeTicks ||
		binary.LittleEndian.Uint64(receipt[392:400]) != expected.ExecGeneration ||
		expected.ExecGeneration == 0 ||
		binary.LittleEndian.Uint32(receipt[400:404]) != 1 ||
		binary.LittleEndian.Uint32(receipt[404:408]) != 0 ||
		binary.LittleEndian.Uint32(receipt[408:412]) != 0 ||
		binary.LittleEndian.Uint32(receipt[412:416]) != 1 {
		return zero, errors.New("trace-isolation receipt sampled kernel state mismatch")
	}
	if !allZero(receipt[416:512]) {
		return zero, errors.New("trace-isolation receipt reserved bytes are nonzero")
	}
	selfPreimage := append([]byte(nil), receipt...)
	clear(selfPreimage[352:384])
	selfHash := sha256.New()
	selfHash.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	selfHash.Write(selfPreimage)
	expectedSelf := selfHash.Sum(nil)
	if !bytes.Equal(receipt[352:384], expectedSelf) {
		return zero, errors.New("trace-isolation receipt self digest mismatch")
	}
	return sha256.Sum256(receipt), nil
}
