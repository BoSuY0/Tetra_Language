package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

const ProtectedTraceHelloBytesV1 = 64

// ProtectedTraceBootstrapInputV8 is the closed C8 launch boundary for the two
// protected endpoints and the live trace authority. The executable source
// descriptors remain owned by the caller.
type ProtectedTraceBootstrapInputV8 struct {
	Closure             RuntimeInputClosureV8
	AuthorityFD         int
	CandidateELFFD      int
	WorkerELFFD         int
	DeadlineMonotonicNS uint64
}

// ProtectedTraceBootstrapResultV8 owns both protected endpoints after their
// exact trace receipts have been authenticated and forwarded. The caller must
// close, join, and reap both endpoints on every later path.
type ProtectedTraceBootstrapResultV8 struct {
	Candidate ProtectedEndpointV1
	Worker    ProtectedEndpointV1

	CandidateHello [ProtectedTraceHelloBytesV1]byte
	WorkerHello    [ProtectedTraceHelloBytesV1]byte

	CandidateProcessIdentitySHA256 [32]byte
	WorkerProcessIdentitySHA256    [32]byte
	Transcript                     TraceAuthorityTranscriptV1
}

type protectedTraceProcessSampleV1 struct {
	PIDNamespaceMajor   uint32
	PIDNamespaceMinor   uint32
	PIDNamespaceInode   uint64
	TGID                uint32
	StarttimeTicks      uint64
	TraceExecGeneration uint64
}

func parseProtectedTraceHelloV1(
	raw []byte,
	wantRole uint32,
	wantAttempt [32]byte,
) ([ProtectedTraceHelloBytesV1]byte, error) {
	var result [ProtectedTraceHelloBytesV1]byte
	if len(raw) != len(result) ||
		(wantRole != TraceRoleCandidate && wantRole != TraceRoleWorker) ||
		digestIsZero(wantAttempt) {
		return result, failure("CSE3001", "protected trace Hello authority is invalid")
	}
	copy(result[:], raw)
	if string(result[0:16]) != "TETRATRACEHELLO1" ||
		binary.LittleEndian.Uint32(result[16:20]) != ProtectedTraceHelloBytesV1 ||
		binary.LittleEndian.Uint32(result[20:24]) != 1 ||
		binary.LittleEndian.Uint32(result[24:28]) != wantRole ||
		binary.LittleEndian.Uint32(result[28:32]) != 7 ||
		!bytes.Equal(result[32:64], wantAttempt[:]) {
		return [ProtectedTraceHelloBytesV1]byte{},
			failure("CSE3001", "protected trace Hello fixed bytes or attempt drifted")
	}
	return result, nil
}

func decodeTraceBootIDV1(raw string) ([16]byte, error) {
	var result [16]byte
	if strings.HasSuffix(raw, "\n") {
		raw = strings.TrimSuffix(raw, "\n")
	}
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' ||
		raw[18] != '-' || raw[23] != '-' || strings.ContainsAny(raw, "\r\n\t ") {
		return result, failure("CSE3001", "protected trace boot identifier is malformed")
	}
	compact := raw[0:8] + raw[9:13] + raw[14:18] + raw[19:23] + raw[24:36]
	decoded, err := hex.DecodeString(compact)
	if err != nil || hex.EncodeToString(decoded) != compact || len(decoded) != len(result) {
		return result, failure("CSE3001", "protected trace boot identifier is not lowercase hexadecimal")
	}
	copy(result[:], decoded)
	if allZero(result[:]) {
		return [16]byte{}, failure("CSE3001", "protected trace boot identifier is zero")
	}
	return result, nil
}

func protectedTraceProcessIdentityV1(
	bootID [16]byte,
	sample protectedTraceProcessSampleV1,
) ([32]byte, error) {
	if allZero(bootID[:]) || sample.PIDNamespaceInode == 0 ||
		sample.TGID == 0 || sample.StarttimeTicks == 0 ||
		sample.TraceExecGeneration == 0 {
		return [32]byte{}, failure("CSE3001", "protected trace process identity is incomplete")
	}
	var scalars [40]byte
	binary.LittleEndian.PutUint32(scalars[0:4], sample.PIDNamespaceMajor)
	binary.LittleEndian.PutUint32(scalars[4:8], sample.PIDNamespaceMinor)
	binary.LittleEndian.PutUint64(scalars[8:16], sample.PIDNamespaceInode)
	binary.LittleEndian.PutUint32(scalars[16:20], sample.TGID)
	// scalars[20:24] is the frozen zero32 field.
	binary.LittleEndian.PutUint64(scalars[24:32], sample.StarttimeTicks)
	binary.LittleEndian.PutUint64(scalars[32:40], sample.TraceExecGeneration)
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.trace-isolation.process-identity.v1\x00"))
	_, _ = hasher.Write(bootID[:])
	_, _ = hasher.Write(scalars[:])
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result, nil
}
