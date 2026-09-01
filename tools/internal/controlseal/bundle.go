package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	SnapshotContainerBytesV1 = 3_178_496
	RawBundleBytesV2         = 3_510_272

	snapshotHeaderBytesV1 = 4096
	snapshotRowBytesV1    = 64
	snapshotRowCountV1    = 9

	rawBundleHeaderBytesV2 = 4096
	rawBundleRowBytesV2    = 96
	rawBundleRowCountV2    = 14
	rawBundleIndexOffsetV2 = 512
	rawBundleJSONSlotV2    = 65_536
)

type SnapshotInputV1 struct {
	AttemptBindingSHA256  [32]byte
	ExecutionGenerationID [32]byte
	ActivationSHA256      [32]byte
	CaptureContractSHA256 [32]byte
	CandidateELFSHA256    [32]byte
	Objects               [snapshotRowCountV1][]byte
}

type snapshotRowV1 struct {
	Kind    uint32
	Offset  uint64
	Slot    uint64
	Logical uint64
	Digest  [32]byte
}

var snapshotLayoutV1 = [...]struct {
	kind    uint32
	offset  uint64
	slot    uint64
	minimum uint64
	maximum uint64
}{
	{1, 4_096, 1_048_576, 1, 1_048_576},
	{2, 1_052_672, 1_048_576, 1, 1_048_576},
	{3, 2_101_248, 4_096, 160, 160},
	{4, 2_105_344, 4_096, 4_096, 4_096},
	{5, 2_109_440, 4_096, 4_096, 4_096},
	{6, 2_113_536, 528_384, 528_384, 528_384},
	{7, 2_641_920, 4_096, 4_096, 4_096},
	{8, 2_646_016, 4_096, 4_096, 4_096},
	{9, 2_650_112, 528_384, 528_384, 528_384},
}

type snapshotFactsV1 struct {
	AttemptBindingSHA256  [32]byte
	ExecutionGenerationID [32]byte
	ActivationSHA256      [32]byte
	CaptureContractSHA256 [32]byte
	CandidateELFSHA256    [32]byte
	Rows                  [snapshotRowCountV1]snapshotRowV1
	Digest                [32]byte
}

func digestIsZero(value [32]byte) bool {
	return value == ([32]byte{})
}

func digestAt(raw []byte, offset int) (value [32]byte) {
	copy(value[:], raw[offset:offset+32])
	return value
}

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func validateRawMemrtReceiptV1(raw []byte) error {
	if len(raw) != 160 ||
		binary.LittleEndian.Uint32(raw[0:4]) != 1 ||
		binary.LittleEndian.Uint32(raw[4:8]) != 160 ||
		binary.LittleEndian.Uint64(raw[8:16]) != 1 ||
		binary.LittleEndian.Uint64(raw[16:24]) != 1 ||
		binary.LittleEndian.Uint64(raw[24:32]) != 0x0000_0000_0001_000c ||
		binary.LittleEndian.Uint64(raw[32:40]) == 0 ||
		binary.LittleEndian.Uint64(raw[32:40])%4096 != 0 ||
		binary.LittleEndian.Uint64(raw[40:48]) != 4096 ||
		binary.LittleEndian.Uint32(raw[48:52]) != 15 ||
		binary.LittleEndian.Uint32(raw[52:56]) != 0 ||
		binary.LittleEndian.Uint64(raw[56:64]) == 0 ||
		binary.LittleEndian.Uint64(raw[56:64])&1 != 0 {
		return failure("CSE3008", "raw memrt receipt scalar or fixed bytes mismatch")
	}
	for _, offset := range []int{64, 96, 128} {
		if digestIsZero(digestAt(raw, offset)) {
			return failure("CSE3008", "raw memrt receipt has a zero extent digest")
		}
	}
	return nil
}

func validateSnapshotInputV1(input SnapshotInputV1) error {
	for _, digest := range [][32]byte{
		input.AttemptBindingSHA256,
		input.ExecutionGenerationID,
		input.ActivationSHA256,
		input.CaptureContractSHA256,
		input.CandidateELFSHA256,
	} {
		if digestIsZero(digest) {
			return failure("CSE3008", "snapshot authority digest is zero")
		}
	}
	for index, object := range input.Objects {
		layout := snapshotLayoutV1[index]
		if uint64(len(object)) < layout.minimum || uint64(len(object)) > layout.maximum {
			return failure("CSE3008", "snapshot object %d has %d bytes", index, len(object))
		}
	}
	if !bytes.Equal(input.Objects[0], input.Objects[1]) ||
		!bytes.Equal(input.Objects[3], input.Objects[6]) ||
		!bytes.Equal(input.Objects[4], input.Objects[7]) ||
		!bytes.Equal(input.Objects[5], input.Objects[8]) {
		return failure("CSE3008", "two-pass maps or terminal extents differ")
	}
	if err := validateRawMemrtReceiptV1(input.Objects[2]); err != nil {
		return err
	}
	return nil
}

// BuildSnapshotContainerV1 materializes the fixed 3,178,496-byte container.
func BuildSnapshotContainerV1(input SnapshotInputV1) ([]byte, error) {
	if err := validateSnapshotInputV1(input); err != nil {
		return nil, err
	}
	raw := make([]byte, SnapshotContainerBytesV1)
	copy(raw[0:8], "T4CSSNP1")
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], snapshotHeaderBytesV1)
	binary.LittleEndian.PutUint64(raw[16:24], SnapshotContainerBytesV1)
	binary.LittleEndian.PutUint32(raw[24:28], snapshotRowCountV1)
	binary.LittleEndian.PutUint32(raw[28:32], snapshotRowBytesV1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{32, input.AttemptBindingSHA256},
		{64, input.ExecutionGenerationID},
		{96, input.ActivationSHA256},
		{128, input.CaptureContractSHA256},
		{160, input.CandidateELFSHA256},
	} {
		copy(raw[item.offset:item.offset+32], item.value[:])
	}
	for index, object := range input.Objects {
		layout := snapshotLayoutV1[index]
		copy(raw[layout.offset:layout.offset+uint64(len(object))], object)
		rowOffset := 256 + index*snapshotRowBytesV1
		binary.LittleEndian.PutUint32(raw[rowOffset:rowOffset+4], layout.kind)
		binary.LittleEndian.PutUint64(raw[rowOffset+8:rowOffset+16], layout.offset)
		binary.LittleEndian.PutUint64(raw[rowOffset+16:rowOffset+24], layout.slot)
		binary.LittleEndian.PutUint64(raw[rowOffset+24:rowOffset+32], uint64(len(object)))
		digest := sha256.Sum256(object)
		copy(raw[rowOffset+32:rowOffset+64], digest[:])
	}
	return raw, nil
}

func parseSnapshotContainerV1(raw []byte) (snapshotFactsV1, error) {
	if len(raw) != SnapshotContainerBytesV1 ||
		string(raw[0:8]) != "T4CSSNP1" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != snapshotHeaderBytesV1 ||
		binary.LittleEndian.Uint64(raw[16:24]) != SnapshotContainerBytesV1 ||
		binary.LittleEndian.Uint32(raw[24:28]) != snapshotRowCountV1 ||
		binary.LittleEndian.Uint32(raw[28:32]) != snapshotRowBytesV1 ||
		!allZero(raw[192:256]) ||
		!allZero(raw[832:4096]) {
		return snapshotFactsV1{}, failure("CSE3008", "snapshot header or reserved bytes mismatch")
	}
	facts := snapshotFactsV1{
		AttemptBindingSHA256:  digestAt(raw, 32),
		ExecutionGenerationID: digestAt(raw, 64),
		ActivationSHA256:      digestAt(raw, 96),
		CaptureContractSHA256: digestAt(raw, 128),
		CandidateELFSHA256:    digestAt(raw, 160),
		Digest:                sha256.Sum256(raw),
	}
	for _, digest := range [][32]byte{
		facts.AttemptBindingSHA256,
		facts.ExecutionGenerationID,
		facts.ActivationSHA256,
		facts.CaptureContractSHA256,
		facts.CandidateELFSHA256,
	} {
		if digestIsZero(digest) {
			return snapshotFactsV1{}, failure("CSE3008", "snapshot authority digest is zero")
		}
	}
	for index, layout := range snapshotLayoutV1 {
		rowOffset := 256 + index*snapshotRowBytesV1
		row := snapshotRowV1{
			Kind:    binary.LittleEndian.Uint32(raw[rowOffset : rowOffset+4]),
			Offset:  binary.LittleEndian.Uint64(raw[rowOffset+8 : rowOffset+16]),
			Slot:    binary.LittleEndian.Uint64(raw[rowOffset+16 : rowOffset+24]),
			Logical: binary.LittleEndian.Uint64(raw[rowOffset+24 : rowOffset+32]),
			Digest:  digestAt(raw, rowOffset+32),
		}
		if row.Kind != layout.kind ||
			binary.LittleEndian.Uint32(raw[rowOffset+4:rowOffset+8]) != 0 ||
			row.Offset != layout.offset ||
			row.Slot != layout.slot ||
			row.Logical < layout.minimum ||
			row.Logical > layout.maximum ||
			row.Offset+row.Slot > uint64(len(raw)) {
			return snapshotFactsV1{}, failure("CSE3008", "snapshot row %d layout drifted", index)
		}
		payload := raw[row.Offset : row.Offset+row.Logical]
		if sha256.Sum256(payload) != row.Digest ||
			!allZero(raw[row.Offset+row.Logical:row.Offset+row.Slot]) {
			return snapshotFactsV1{}, failure(
				"CSE3008",
				"snapshot row %d digest or padding mismatch",
				index,
			)
		}
		facts.Rows[index] = row
	}
	if !bytes.Equal(raw[facts.Rows[0].Offset:facts.Rows[0].Offset+facts.Rows[0].Logical],
		raw[facts.Rows[1].Offset:facts.Rows[1].Offset+facts.Rows[1].Logical]) ||
		!bytes.Equal(raw[facts.Rows[3].Offset:facts.Rows[3].Offset+facts.Rows[3].Logical],
			raw[facts.Rows[6].Offset:facts.Rows[6].Offset+facts.Rows[6].Logical]) ||
		!bytes.Equal(raw[facts.Rows[4].Offset:facts.Rows[4].Offset+facts.Rows[4].Logical],
			raw[facts.Rows[7].Offset:facts.Rows[7].Offset+facts.Rows[7].Logical]) ||
		!bytes.Equal(raw[facts.Rows[5].Offset:facts.Rows[5].Offset+facts.Rows[5].Logical],
			raw[facts.Rows[8].Offset:facts.Rows[8].Offset+facts.Rows[8].Logical]) {
		return snapshotFactsV1{}, failure("CSE3008", "snapshot two-pass equality edge failed")
	}
	receipt := raw[facts.Rows[2].Offset : facts.Rows[2].Offset+facts.Rows[2].Logical]
	if err := validateRawMemrtReceiptV1(receipt); err != nil {
		return snapshotFactsV1{}, err
	}
	return facts, nil
}

func ValidateSnapshotContainerV1(raw []byte) error {
	_, err := parseSnapshotContainerV1(raw)
	return err
}

type RawBundleInputV2 struct {
	SnapshotContainer     []byte
	TraceReceiptPair      []byte
	LaunchReceipt         []byte
	SnapshotReceipt       []byte
	ExitReceipt           []byte
	CaptureReceipt        []byte
	AttemptBindingSHA256  [32]byte
	ExecutionGenerationID [32]byte
	CaptureContractSHA256 [32]byte
}

type rawBundleRowV2 struct {
	Name     string
	Kind     uint32
	Encoding uint32
	Offset   uint64
	Slot     uint64
	Logical  uint64
	Content  [32]byte
	Type     [32]byte
}

var rawBundleLayoutV2 = [...]struct {
	name     string
	kind     uint32
	encoding uint32
	offset   uint64
	slot     uint64
}{
	{"TRACE", 1, 1, 3_182_592, 65_536},
	{"L", 2, 2, 3_248_128, 65_536},
	{"M", 3, 1, 2_105_344, 4_096},
	{"S", 4, 2, 3_313_664, 65_536},
	{"E", 5, 2, 3_379_200, 65_536},
	{"X", 6, 2, 3_444_736, 65_536},
	{"MAPS1", 7, 3, 8_192, 1_048_576},
	{"MAPS2", 8, 3, 1_056_768, 1_048_576},
	{"CONTROL1", 9, 1, 2_109_440, 4_096},
	{"EVIDENCE1", 10, 1, 2_113_536, 4_096},
	{"PLAN1", 11, 1, 2_117_632, 528_384},
	{"CONTROL2", 12, 1, 2_646_016, 4_096},
	{"EVIDENCE2", 13, 1, 2_650_112, 4_096},
	{"PLAN2", 14, 1, 2_654_208, 528_384},
}

func rawBundleTypeDigestV2(name string) [32]byte {
	return sha256.Sum256(append(
		[]byte("tetra.control-seal.raw-object-type.v2\x00"),
		[]byte(name)...,
	))
}

func rawBundleLayoutDigestV2() [32]byte {
	preimage := make([]byte, 0, 128+len(rawBundleLayoutV2)*32)
	preimage = append(preimage, []byte("tetra.control-seal.raw-bundle-layout.v2\x00")...)
	preimage = append(preimage, []byte("T4CSRAW2")...)
	var fixed [40]byte
	binary.LittleEndian.PutUint32(fixed[0:4], 2)
	binary.LittleEndian.PutUint32(fixed[4:8], rawBundleHeaderBytesV2)
	binary.LittleEndian.PutUint64(fixed[8:16], RawBundleBytesV2)
	binary.LittleEndian.PutUint32(fixed[16:20], rawBundleRowCountV2)
	binary.LittleEndian.PutUint32(fixed[20:24], rawBundleRowBytesV2)
	binary.LittleEndian.PutUint32(fixed[24:28], rawBundleIndexOffsetV2)
	binary.LittleEndian.PutUint32(fixed[28:32], 15)
	binary.LittleEndian.PutUint64(fixed[32:40], SnapshotContainerBytesV1)
	preimage = append(preimage, fixed[:]...)
	for _, layout := range rawBundleLayoutV2 {
		var row [32]byte
		binary.LittleEndian.PutUint32(row[0:4], layout.kind)
		binary.LittleEndian.PutUint32(row[4:8], layout.encoding)
		binary.LittleEndian.PutUint64(row[8:16], layout.offset)
		binary.LittleEndian.PutUint64(row[16:24], layout.slot)
		preimage = append(preimage, row[:]...)
	}
	return sha256.Sum256(preimage)
}

func validateTraceReceiptV1(raw []byte) (uint32, [32]byte, error) {
	if len(raw) != 512 ||
		string(raw[:15]) != "TETRATRACEISOV1" ||
		raw[15] != 0 ||
		binary.LittleEndian.Uint32(raw[16:20]) != 512 ||
		binary.LittleEndian.Uint32(raw[20:24]) != 1 ||
		binary.LittleEndian.Uint32(raw[28:32]) != 31 ||
		binary.LittleEndian.Uint64(raw[384:392]) == 0 ||
		binary.LittleEndian.Uint64(raw[392:400]) == 0 ||
		binary.LittleEndian.Uint32(raw[400:404]) != 1 ||
		binary.LittleEndian.Uint32(raw[404:408]) != 0 ||
		binary.LittleEndian.Uint32(raw[408:412]) != 0 ||
		binary.LittleEndian.Uint32(raw[412:416]) != 1 ||
		!allZero(raw[416:512]) {
		return 0, [32]byte{}, failure("CSE3001", "trace receipt fixed bytes mismatch")
	}
	role := binary.LittleEndian.Uint32(raw[24:28])
	if role == 0 {
		return 0, [32]byte{}, failure("CSE3001", "trace receipt role is zero")
	}
	for offset := 32; offset < 352; offset += 32 {
		if digestIsZero(digestAt(raw, offset)) {
			return 0, [32]byte{}, failure("CSE3001", "trace receipt digest is zero")
		}
	}
	preimage := append([]byte(nil), raw...)
	for index := 352; index < 384; index++ {
		preimage[index] = 0
	}
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	_, _ = hasher.Write(preimage)
	if !bytes.Equal(raw[352:384], hasher.Sum(nil)) {
		return 0, [32]byte{}, failure("CSE3001", "trace receipt self digest mismatch")
	}
	return role, digestAt(raw, 32), nil
}

func validateTracePairV1(raw []byte) error {
	if len(raw) != 1024 {
		return failure("CSE3001", "trace receipt pair has %d bytes, want 1024", len(raw))
	}
	leftRole, leftAttempt, err := validateTraceReceiptV1(raw[:512])
	if err != nil {
		return err
	}
	rightRole, rightAttempt, err := validateTraceReceiptV1(raw[512:])
	if err != nil {
		return err
	}
	if leftRole == rightRole || leftAttempt != rightAttempt {
		return failure("CSE3001", "trace receipt pair role or attempt binding mismatch")
	}
	return nil
}

func requireCanonicalReceipt(raw []byte, name string) error {
	if len(raw) == 0 || len(raw) > rawBundleJSONSlotV2 {
		return failure("CSE3009", "%s receipt length is outside 1..65536", name)
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return failure("CSE3009", "%s receipt is not exact RFC 8785 JSON", name)
	}
	return nil
}

func rawBundleRootV2(raw []byte, rows []rawBundleRowV2) [32]byte {
	bundleDigest := sha256.Sum256(raw)
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.control-seal.raw-root.v2\x00"))
	_, _ = hasher.Write(bundleDigest[:])
	var scalars [12]byte
	binary.LittleEndian.PutUint64(scalars[0:8], uint64(len(raw)))
	binary.LittleEndian.PutUint32(scalars[8:12], uint32(len(rows)))
	_, _ = hasher.Write(scalars[:])
	for _, row := range rows {
		_, _ = hasher.Write(row.Content[:])
	}
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}

func buildRawBundleRowsV2(
	raw []byte,
	snapshot snapshotFactsV1,
	input RawBundleInputV2,
) ([]rawBundleRowV2, error) {
	external := map[string][]byte{
		"TRACE": input.TraceReceiptPair,
		"L":     input.LaunchReceipt,
		"S":     input.SnapshotReceipt,
		"E":     input.ExitReceipt,
		"X":     input.CaptureReceipt,
	}
	snapshotRowByName := map[string]int{
		"M": 2, "MAPS1": 0, "MAPS2": 1,
		"CONTROL1": 3, "EVIDENCE1": 4, "PLAN1": 5,
		"CONTROL2": 6, "EVIDENCE2": 7, "PLAN2": 8,
	}
	rows := make([]rawBundleRowV2, len(rawBundleLayoutV2))
	for index, layout := range rawBundleLayoutV2 {
		var payload []byte
		if value, ok := external[layout.name]; ok {
			payload = value
		} else {
			snapshotRow := snapshot.Rows[snapshotRowByName[layout.name]]
			payload = raw[layout.offset : layout.offset+snapshotRow.Logical]
		}
		if len(payload) == 0 || uint64(len(payload)) > layout.slot {
			return nil, failure("CSE3007", "raw object %s has %d bytes", layout.name, len(payload))
		}
		rows[index] = rawBundleRowV2{
			Name:     layout.name,
			Kind:     layout.kind,
			Encoding: layout.encoding,
			Offset:   layout.offset,
			Slot:     layout.slot,
			Logical:  uint64(len(payload)),
			Content:  sha256.Sum256(payload),
			Type:     rawBundleTypeDigestV2(layout.name),
		}
	}
	return rows, nil
}

// BuildRawBundleV2 seals the exact fourteen-object ABI-2 raw bundle.
func BuildRawBundleV2(input RawBundleInputV2) ([]byte, [32]byte, error) {
	snapshot, err := parseSnapshotContainerV1(input.SnapshotContainer)
	if err != nil {
		return nil, [32]byte{}, err
	}
	if input.AttemptBindingSHA256 != snapshot.AttemptBindingSHA256 ||
		input.ExecutionGenerationID != snapshot.ExecutionGenerationID ||
		input.CaptureContractSHA256 != snapshot.CaptureContractSHA256 {
		return nil, [32]byte{}, failure(
			"CSE3008",
			"raw bundle authority differs from snapshot authority",
		)
	}
	if err := validateTracePairV1(input.TraceReceiptPair); err != nil {
		return nil, [32]byte{}, err
	}
	for name, raw := range map[string][]byte{
		"L": input.LaunchReceipt,
		"S": input.SnapshotReceipt,
		"E": input.ExitReceipt,
		"X": input.CaptureReceipt,
	} {
		if err := requireCanonicalReceipt(raw, name); err != nil {
			return nil, [32]byte{}, err
		}
	}
	raw := make([]byte, RawBundleBytesV2)
	copy(raw[4096:4096+SnapshotContainerBytesV1], input.SnapshotContainer)
	for _, item := range []struct {
		offset uint64
		value  []byte
	}{
		{3_182_592, input.TraceReceiptPair},
		{3_248_128, input.LaunchReceipt},
		{3_313_664, input.SnapshotReceipt},
		{3_379_200, input.ExitReceipt},
		{3_444_736, input.CaptureReceipt},
	} {
		copy(raw[item.offset:item.offset+uint64(len(item.value))], item.value)
	}
	rows, err := buildRawBundleRowsV2(raw, snapshot, input)
	if err != nil {
		return nil, [32]byte{}, err
	}
	copy(raw[:8], "T4CSRAW2")
	binary.LittleEndian.PutUint32(raw[8:12], 2)
	binary.LittleEndian.PutUint32(raw[12:16], rawBundleHeaderBytesV2)
	binary.LittleEndian.PutUint64(raw[16:24], RawBundleBytesV2)
	binary.LittleEndian.PutUint32(raw[24:28], rawBundleRowCountV2)
	binary.LittleEndian.PutUint32(raw[28:32], rawBundleRowBytesV2)
	binary.LittleEndian.PutUint32(raw[32:36], rawBundleIndexOffsetV2)
	binary.LittleEndian.PutUint32(raw[36:40], 15)
	binary.LittleEndian.PutUint64(raw[40:48], 4096)
	binary.LittleEndian.PutUint64(raw[48:56], SnapshotContainerBytesV1)
	binary.LittleEndian.PutUint64(raw[56:64], rawBundleJSONSlotV2)
	var logical uint64
	for _, row := range rows {
		logical += row.Logical
	}
	binary.LittleEndian.PutUint64(raw[64:72], logical)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{80, input.AttemptBindingSHA256},
		{112, input.ExecutionGenerationID},
		{144, input.CaptureContractSHA256},
		{176, snapshot.Digest},
		{208, rows[0].Content},
		{240, rows[1].Content},
		{272, rows[2].Content},
		{304, rows[3].Content},
		{336, rows[4].Content},
		{368, rows[5].Content},
		{400, rawBundleLayoutDigestV2()},
	} {
		copy(raw[item.offset:item.offset+32], item.value[:])
	}
	for index, row := range rows {
		offset := rawBundleIndexOffsetV2 + index*rawBundleRowBytesV2
		binary.LittleEndian.PutUint32(raw[offset:offset+4], row.Kind)
		binary.LittleEndian.PutUint32(raw[offset+4:offset+8], row.Encoding)
		binary.LittleEndian.PutUint64(raw[offset+8:offset+16], row.Offset)
		binary.LittleEndian.PutUint64(raw[offset+16:offset+24], row.Slot)
		binary.LittleEndian.PutUint64(raw[offset+24:offset+32], row.Logical)
		copy(raw[offset+32:offset+64], row.Content[:])
		copy(raw[offset+64:offset+96], row.Type[:])
	}
	return raw, rawBundleRootV2(raw, rows), nil
}

// ValidateRawBundleV2 independently replays every fixed byte, object digest,
// zero tail, equality edge, trace receipt, and canonical JSON receipt.
func ValidateRawBundleV2(raw []byte) ([32]byte, error) {
	if len(raw) != RawBundleBytesV2 ||
		string(raw[:8]) != "T4CSRAW2" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 2 ||
		binary.LittleEndian.Uint32(raw[12:16]) != rawBundleHeaderBytesV2 ||
		binary.LittleEndian.Uint64(raw[16:24]) != RawBundleBytesV2 ||
		binary.LittleEndian.Uint32(raw[24:28]) != rawBundleRowCountV2 ||
		binary.LittleEndian.Uint32(raw[28:32]) != rawBundleRowBytesV2 ||
		binary.LittleEndian.Uint32(raw[32:36]) != rawBundleIndexOffsetV2 ||
		binary.LittleEndian.Uint32(raw[36:40]) != 15 ||
		binary.LittleEndian.Uint64(raw[40:48]) != 4096 ||
		binary.LittleEndian.Uint64(raw[48:56]) != SnapshotContainerBytesV1 ||
		binary.LittleEndian.Uint64(raw[56:64]) != rawBundleJSONSlotV2 ||
		!allZero(raw[72:80]) ||
		!allZero(raw[432:512]) ||
		!allZero(
			raw[rawBundleIndexOffsetV2+rawBundleRowCountV2*rawBundleRowBytesV2:rawBundleHeaderBytesV2],
		) {
		return [32]byte{}, failure("CSE3007", "raw bundle header or reserved bytes mismatch")
	}
	snapshotRaw := raw[4096 : 4096+SnapshotContainerBytesV1]
	snapshot, err := parseSnapshotContainerV1(snapshotRaw)
	if err != nil {
		return [32]byte{}, failure("CSE3007", "embedded snapshot rejected: %v", err)
	}
	if digestAt(raw, 80) != snapshot.AttemptBindingSHA256 ||
		digestAt(raw, 112) != snapshot.ExecutionGenerationID ||
		digestAt(raw, 144) != snapshot.CaptureContractSHA256 ||
		digestAt(raw, 176) != snapshot.Digest ||
		digestAt(raw, 400) != rawBundleLayoutDigestV2() {
		return [32]byte{}, failure("CSE3008", "raw bundle header equality edge failed")
	}
	rows := make([]rawBundleRowV2, len(rawBundleLayoutV2))
	var logical uint64
	for index, layout := range rawBundleLayoutV2 {
		offset := rawBundleIndexOffsetV2 + index*rawBundleRowBytesV2
		row := rawBundleRowV2{
			Name:     layout.name,
			Kind:     binary.LittleEndian.Uint32(raw[offset : offset+4]),
			Encoding: binary.LittleEndian.Uint32(raw[offset+4 : offset+8]),
			Offset:   binary.LittleEndian.Uint64(raw[offset+8 : offset+16]),
			Slot:     binary.LittleEndian.Uint64(raw[offset+16 : offset+24]),
			Logical:  binary.LittleEndian.Uint64(raw[offset+24 : offset+32]),
			Content:  digestAt(raw, offset+32),
			Type:     digestAt(raw, offset+64),
		}
		if row.Kind != layout.kind ||
			row.Encoding != layout.encoding ||
			row.Offset != layout.offset ||
			row.Slot != layout.slot ||
			row.Logical == 0 ||
			row.Logical > row.Slot ||
			row.Offset+row.Slot > uint64(len(raw)) ||
			row.Type != rawBundleTypeDigestV2(layout.name) {
			return [32]byte{}, failure("CSE3007", "raw bundle row %d layout drifted", index)
		}
		payload := raw[row.Offset : row.Offset+row.Logical]
		if sha256.Sum256(payload) != row.Content ||
			!allZero(raw[row.Offset+row.Logical:row.Offset+row.Slot]) {
			return [32]byte{}, failure(
				"CSE3007",
				"raw bundle row %d digest or padding mismatch",
				index,
			)
		}
		rows[index] = row
		logical += row.Logical
	}
	if logical != binary.LittleEndian.Uint64(raw[64:72]) {
		return [32]byte{}, failure("CSE3007", "raw logical-byte total drifted")
	}
	if rows[0].Logical != 1024 ||
		rows[2].Logical != 160 ||
		rows[6].Logical != snapshot.Rows[0].Logical ||
		rows[7].Logical != snapshot.Rows[1].Logical {
		return [32]byte{}, failure("CSE3007", "raw object logical length drifted")
	}
	if err := validateTracePairV1(raw[rows[0].Offset : rows[0].Offset+rows[0].Logical]); err != nil {
		return [32]byte{}, err
	}
	for _, index := range []int{1, 3, 4, 5} {
		if err := requireCanonicalReceipt(
			raw[rows[index].Offset:rows[index].Offset+rows[index].Logical],
			rows[index].Name,
		); err != nil {
			return [32]byte{}, err
		}
	}
	for index, headerOffset := range []int{208, 240, 272, 304, 336, 368} {
		if digestAt(raw, headerOffset) != rows[index].Content {
			return [32]byte{}, failure(
				"CSE3008",
				"raw object %s header digest mismatch",
				rows[index].Name,
			)
		}
	}
	return rawBundleRootV2(raw, rows), nil
}

func DescribeRawBundleV2(raw []byte) (string, error) {
	root, err := ValidateRawBundleV2(raw)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"T4CSRAW2 bytes=%d objects=%d root=%x",
		len(raw),
		rawBundleRowCountV2,
		root,
	), nil
}
