package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

var runtimeReceiptMagic = []byte{
	'T', 'E', 'T', 'R', 'A', 'T', 'R', 'A', 'C', 'E', 'I', 'S', 'O', 'V', '1', 0,
}

var runtimeHelloMagic = []byte("TETRATRACEHELLO1")

type sampledTraceState struct {
	Tgid                uint32
	Threads             uint32
	TracerPID           uint32
	CoreDumping         uint32
	Seccomp             uint32
	SeccompFilters      uint32
	TraceIsolation      uint32
	TraceExecGeneration uint64
	TraceDumpable       uint32
	StarttimeTicks      uint64
	ExecutablePath      string
	ExecutableSHA256    string
	PIDNamespaceMajor   uint32
	PIDNamespaceMinor   uint32
	PIDNamespaceInode   uint64
	BeginNS             uint64
	EndNS               uint64
}

type receiptExpectations struct {
	ImageRole         uint32
	Attempt           [32]byte
	BuildInput        [32]byte
	ExecutableClosure [32]byte
	ELFProperty       [32]byte
	ProcessIdentity   [32]byte
	KernelTranscript  [32]byte
	NegativeSet       [32]byte
	ParentReceipt     [32]byte
	ChildPlan         [32]byte
	SeccompLineage    [32]byte
	StarttimeTicks    uint64
	ExecGeneration    uint64
}

func validateRuntimeHello(value string, role int, attempt [32]byte) error {
	raw, err := decodeHexExact(value, 64, "trace hello")
	if err != nil {
		return err
	}
	if !bytes.Equal(raw[0:16], runtimeHelloMagic) || binary.LittleEndian.Uint32(raw[16:20]) != 64 ||
		binary.LittleEndian.Uint32(
			raw[20:24],
		) != 1 || binary.LittleEndian.Uint32(raw[24:28]) != uint32(role) ||
		binary.LittleEndian.Uint32(raw[28:32]) != 7 || !bytes.Equal(raw[32:64], attempt[:]) {
		return failRuntime("TRACE_HELLO_MISMATCH", fmt.Sprintf("role %d", role))
	}
	return nil
}

func validateRuntimeReceipt(value string, expected receiptExpectations) ([32]byte, error) {
	var zero [32]byte
	raw, err := decodeHexExact(value, 512, "trace receipt")
	if err != nil {
		return zero, err
	}
	if expected.ImageRole < 1 || expected.ImageRole > 6 ||
		!bytes.Equal(
			raw[0:16],
			runtimeReceiptMagic,
		) || binary.LittleEndian.Uint32(raw[16:20]) != 512 ||
		binary.LittleEndian.Uint32(
			raw[20:24],
		) != 1 || binary.LittleEndian.Uint32(raw[24:28]) != expected.ImageRole ||
		binary.LittleEndian.Uint32(raw[28:32]) != 31 {
		return zero, failRuntime("TRACE_RECEIPT_HEADER_MISMATCH", fmt.Sprint(expected.ImageRole))
	}
	digests := []struct {
		Name   string
		Offset int
		Value  [32]byte
	}{
		{"attempt", 32, expected.Attempt},
		{"build input", 64, expected.BuildInput},
		{"executable closure", 96, expected.ExecutableClosure},
		{"ELF property", 128, expected.ELFProperty},
		{"process identity", 160, expected.ProcessIdentity},
		{"kernel transcript", 192, expected.KernelTranscript},
		{"negative set", 224, expected.NegativeSet},
		{"parent receipt", 256, expected.ParentReceipt},
		{"child plan", 288, expected.ChildPlan},
		{"seccomp lineage", 320, expected.SeccompLineage},
	}
	for _, item := range digests {
		if !bytes.Equal(raw[item.Offset:item.Offset+32], item.Value[:]) {
			return zero, failRuntime("TRACE_RECEIPT_DIGEST_MISMATCH", item.Name)
		}
	}
	if binary.LittleEndian.Uint64(raw[384:392]) != expected.StarttimeTicks ||
		binary.LittleEndian.Uint64(
			raw[392:400],
		) != expected.ExecGeneration || expected.ExecGeneration == 0 ||
		binary.LittleEndian.Uint32(
			raw[400:404],
		) != 1 || binary.LittleEndian.Uint32(raw[404:408]) != 0 ||
		binary.LittleEndian.Uint32(
			raw[408:412],
		) != 0 || binary.LittleEndian.Uint32(raw[412:416]) != 1 ||
		!allRuntimeZero(raw[416:512]) {
		return zero, failRuntime("TRACE_RECEIPT_STATE_MISMATCH", fmt.Sprint(expected.ImageRole))
	}
	preimage := append([]byte(nil), raw...)
	clear(preimage[352:384])
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	h.Write(preimage)
	if !bytes.Equal(raw[352:384], h.Sum(nil)) {
		return zero, failRuntime("TRACE_RECEIPT_SELF_HASH_MISMATCH", fmt.Sprint(expected.ImageRole))
	}
	return sha256.Sum256(raw), nil
}

func parseRuntimeStatus(sample runtimeSample) (sampledTraceState, error) {
	state := sampledTraceState{
		ExecutablePath:   sample.ExecutablePath,
		ExecutableSHA256: sample.ExecutableSHA256,
	}
	begin, err := parseFixedHex(sample.BeginNS, 8, "sample begin")
	if err != nil {
		return state, err
	}
	end, err := parseFixedHex(sample.EndNS, 8, "sample end")
	if err != nil || end < begin {
		return state, failRuntime("TRACE_SAMPLE_WINDOW_INVALID", sample.EndNS)
	}
	state.BeginNS, state.EndNS = begin, end
	starttime, err := parseFixedHex(sample.StarttimeTicks, 8, "starttime")
	if err != nil {
		return state, err
	}
	state.StarttimeTicks = starttime
	major, err := parseFixedHex(sample.PIDNamespaceMajor, 4, "pid namespace major")
	if err != nil {
		return state, err
	}
	minor, err := parseFixedHex(sample.PIDNamespaceMinor, 4, "pid namespace minor")
	if err != nil {
		return state, err
	}
	inode, err := parseFixedHex(sample.PIDNamespaceInode, 8, "pid namespace inode")
	if err != nil {
		return state, err
	}
	state.PIDNamespaceMajor, state.PIDNamespaceMinor, state.PIDNamespaceInode = uint32(
		major,
	), uint32(
		minor,
	), inode
	if _, err := decodeHexExact(sample.ExecutableSHA256, 32, "sample executable digest"); err != nil {
		return state, err
	}

	required := map[string]bool{
		"TraceIsolation":      true,
		"TraceExecGeneration": true,
		"TraceDumpable":       true,
		"Tgid":                true,
		"Threads":             true,
		"TracerPid":           true,
		"CoreDumping":         true,
		"Seccomp":             true,
		"Seccomp_filters":     true,
	}
	values := make(map[string]uint64, len(required))
	if !strings.HasSuffix(sample.Status, "\n") || strings.Contains(sample.Status, "\r") {
		return state, failRuntime("TRACE_STATUS_FRAMING_INVALID", "line endings")
	}
	for _, line := range strings.Split(strings.TrimSuffix(sample.Status, "\n"), "\n") {
		name, value, found := strings.Cut(line, ":")
		if !found || !required[name] {
			continue
		}
		if _, duplicate := values[name]; duplicate {
			return state, failRuntime("TRACE_STATUS_ROW_DUPLICATE", name)
		}
		value = strings.TrimSpace(value)
		parsed, parseErr := strconv.ParseUint(value, 10, 64)
		if parseErr != nil {
			return state, failRuntime("TRACE_STATUS_VALUE_INVALID", name)
		}
		values[name] = parsed
	}
	for name := range required {
		if _, present := values[name]; !present {
			return state, failRuntime("TRACE_STATUS_ROW_MISSING", name)
		}
	}
	for name, value := range values {
		if value > uint64(^uint32(0)) && name != "TraceExecGeneration" {
			return state, failRuntime("TRACE_STATUS_VALUE_INVALID", name)
		}
	}
	state.Tgid = uint32(values["Tgid"])
	state.Threads = uint32(values["Threads"])
	state.TracerPID = uint32(values["TracerPid"])
	state.CoreDumping = uint32(values["CoreDumping"])
	state.Seccomp = uint32(values["Seccomp"])
	state.SeccompFilters = uint32(values["Seccomp_filters"])
	state.TraceIsolation = uint32(values["TraceIsolation"])
	state.TraceExecGeneration = values["TraceExecGeneration"]
	state.TraceDumpable = uint32(values["TraceDumpable"])
	return state, nil
}

func sameRuntimeSampleState(left, right sampledTraceState) bool {
	return left.Tgid == right.Tgid && left.Threads == right.Threads &&
		left.TracerPID == right.TracerPID && left.CoreDumping == right.CoreDumping && left.Seccomp == right.Seccomp &&
		left.SeccompFilters == right.SeccompFilters && left.TraceIsolation == right.TraceIsolation &&
		left.TraceExecGeneration == right.TraceExecGeneration && left.TraceDumpable == right.TraceDumpable &&
		left.StarttimeTicks == right.StarttimeTicks && left.ExecutablePath == right.ExecutablePath &&
		left.ExecutableSHA256 == right.ExecutableSHA256 && left.PIDNamespaceMajor == right.PIDNamespaceMajor &&
		left.PIDNamespaceMinor == right.PIDNamespaceMinor && left.PIDNamespaceInode == right.PIDNamespaceInode
}

func runtimeLaunchAttempt(capabilityReceiptSHA string, bootOrdinal, role int) ([32]byte, error) {
	var zero [32]byte
	receipt, err := decodeHexExact(capabilityReceiptSHA, 32, "capability receipt digest")
	if err != nil {
		return zero, err
	}
	if bootOrdinal < 1 || bootOrdinal > 2 || role < 1 || role > 6 {
		return zero, failRuntime(
			"TRACE_LAUNCH_ATTEMPT_INDEX",
			fmt.Sprintf("%d/%d", bootOrdinal, role),
		)
	}
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.launch-attempt.v1\x00"))
	h.Write(receipt)
	var indexes [8]byte
	binary.BigEndian.PutUint32(indexes[0:4], uint32(bootOrdinal))
	binary.BigEndian.PutUint32(indexes[4:8], uint32(role))
	h.Write(indexes[:])
	copy(zero[:], h.Sum(nil))
	return zero, nil
}

func runtimeProcessIdentity(bootID []byte, sample sampledTraceState) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.process-identity.v1\x00"))
	h.Write(bootID)
	var raw [40]byte
	binary.LittleEndian.PutUint32(raw[0:4], sample.PIDNamespaceMajor)
	binary.LittleEndian.PutUint32(raw[4:8], sample.PIDNamespaceMinor)
	binary.LittleEndian.PutUint64(raw[8:16], sample.PIDNamespaceInode)
	binary.LittleEndian.PutUint32(raw[16:20], sample.Tgid)
	// 20..23 are the required zero32 field.
	binary.LittleEndian.PutUint64(raw[24:32], sample.StarttimeTicks)
	binary.LittleEndian.PutUint64(raw[32:40], sample.TraceExecGeneration)
	h.Write(raw[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func digestCanonicalRuntime(value any) ([32]byte, error) {
	var zero [32]byte
	raw, err := canonicalBytes(value)
	if err != nil {
		return zero, err
	}
	return sha256.Sum256(raw), nil
}

func decodeRuntimeUUID(value string) ([]byte, error) {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' ||
		value[23] != '-' {
		return nil, failRuntime("BOOT_ID_INVALID", value)
	}
	compact := strings.ReplaceAll(value, "-", "")
	return decodeHexExact(compact, 16, "boot id")
}

func array32(value string, label string) ([32]byte, error) {
	var result [32]byte
	raw, err := decodeHexExact(value, 32, label)
	if err != nil {
		return result, err
	}
	copy(result[:], raw)
	return result, nil
}

func sha256HexArray(value []byte) [32]byte { return sha256.Sum256(value) }

func hexArray(value [32]byte) string { return hex.EncodeToString(value[:]) }
