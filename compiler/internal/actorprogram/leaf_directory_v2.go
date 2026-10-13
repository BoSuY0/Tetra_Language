package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
)

const LeafDirectoryHeaderBytesV2 = 128
const LeafDirectoryRowBytesV2 = 192
const LeafMaxOwnedCodeBytesV2 = 65_536
const LeafMaxSectionBytesV2 = 268_435_456
const LeafDirectoryContentDomainV2 = "" +
	"tetra.actor-task-program-leaf-directory.byte-bound.linux-x64.v2\x00"

// These distinct types prevent implicit predecessor/successor payload mixing.
// Code and relocation digests are data, not proof of compiler origin or valid
// outgoing edges. The linker must establish that provenance independently.
type LeafCodeV2 LeafCodeV1
type LeafDirectoryRowV2 LeafDirectoryRowV1

type LeafDirectoryV2 struct {
	Bytes  []byte
	Code   []byte
	Digest DigestV1
	Rows   []LeafDirectoryRowV2
}

func (d LeafDirectoryV2) Clone() LeafDirectoryV2 {
	d.Bytes = append([]byte(nil), d.Bytes...)
	d.Code = append([]byte(nil), d.Code...)
	d.Rows = append([]LeafDirectoryRowV2(nil), d.Rows...)
	return d
}

func (d LeafDirectoryV2) Row(id uint32) (LeafDirectoryRowV2, bool) {
	i := sort.Search(len(d.Rows), func(i int) bool { return d.Rows[i].EntryID >= id })
	if i == len(d.Rows) || d.Rows[i].EntryID != id {
		return LeafDirectoryRowV2{}, false
	}
	return d.Rows[i], true
}

// BuildLeafDirectoryV2 binds complete leaf bytes to the query-enabled v3 ABIs.
// It does not inject leaves, validate source semantics or issue a link permit.
func BuildLeafDirectoryV2(
	registry RegistryV1, leafAddress, registryAddress uint64, leaves []LeafCodeV2,
) (LeafDirectoryV2, error) {
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return LeafDirectoryV2{}, err
	}
	if len(leaves) != len(parsed.Rows) {
		return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: leaf count mismatch")
	}
	ordered := append([]LeafCodeV2(nil), leaves...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].EntryID < ordered[j].EntryID })
	var code []byte
	raw := make([]byte, LeafDirectoryHeaderBytesV2+len(ordered)*LeafDirectoryRowBytesV2)
	copy(raw, "TATPLD2\x00")
	binary.LittleEndian.PutUint32(raw[8:], 2)
	binary.LittleEndian.PutUint32(raw[12:], LeafDirectoryHeaderBytesV2)
	binary.LittleEndian.PutUint32(raw[16:], LeafDirectoryRowBytesV2)
	binary.LittleEndian.PutUint32(raw[20:], uint32(len(ordered)))
	binary.LittleEndian.PutUint32(raw[24:], parsed.Header.ActorRowCount)
	binary.LittleEndian.PutUint32(raw[28:], parsed.Header.TaskRowCount)
	binary.LittleEndian.PutUint32(raw[40:], TargetIDV1)
	for i, leaf := range ordered {
		row := parsed.Rows[i]
		if leaf.EntryID != row.EntryID || len(leaf.Code) < 7 ||
			len(leaf.Code) > LeafMaxOwnedCodeBytesV2 || zeroDigestV1(leaf.RelocationManifestDigest) {
			return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: row %d identity or extent", i)
		}
		abi, err := leafCallABIDigestV3(row.Kind)
		if err != nil {
			return LeafDirectoryV2{}, err
		}
		aligned := alignUp16V2(len(leaf.Code))
		at := LeafDirectoryHeaderBytesV2 + i*LeafDirectoryRowBytesV2
		encoded := raw[at:][:LeafDirectoryRowBytesV2]
		binary.LittleEndian.PutUint32(encoded, row.EntryID)
		binary.LittleEndian.PutUint16(encoded[4:], uint16(row.Kind))
		binary.LittleEndian.PutUint16(encoded[6:], row.SpawnOperation)
		binary.LittleEndian.PutUint64(encoded[8:], uint64(len(code)))
		binary.LittleEndian.PutUint32(encoded[16:], uint32(len(leaf.Code)))
		binary.LittleEndian.PutUint32(encoded[20:], uint32(aligned))
		copy(encoded[32:64], row.RowDigest[:])
		copy(encoded[64:96], row.EntrySymbolDigest[:])
		copy(encoded[96:128], abi[:])
		digest := sha256.Sum256(leaf.Code)
		copy(encoded[128:160], digest[:])
		copy(encoded[160:192], leaf.RelocationManifestDigest[:])
		code = append(code, leaf.Code...)
		for pad := len(leaf.Code); pad < aligned; pad++ {
			code = append(code, 0x90)
		}
	}
	binary.LittleEndian.PutUint64(raw[32:], uint64(len(code)))
	digest := digestWithDomainV1(sha256.Sum256, LeafDirectoryContentDomainV2, raw)
	copy(raw[48:80], digest[:])
	return ParseLeafDirectoryV2(raw, code, parsed, leafAddress, registryAddress)
}

// ParseLeafDirectoryV2 validates payloads and exact final-address row LEAs.
// Registry metadata is rederived from canonical bytes, never trusted as a cache.
func ParseLeafDirectoryV2(
	raw, code []byte, registry RegistryV1, leafAddress, registryAddress uint64,
) (LeafDirectoryV2, error) {
	parsed, err := validatedDispatchRegistryV2(registry)
	if err != nil {
		return LeafDirectoryV2{}, err
	}
	if err := validateLeafPlacementV2(
		leafAddress, registryAddress, len(code), len(parsed.bytes),
	); err != nil {
		return LeafDirectoryV2{}, err
	}
	wantBytes := LeafDirectoryHeaderBytesV2 + len(parsed.Rows)*LeafDirectoryRowBytesV2
	if len(raw) != wantBytes || string(raw[:8]) != "TATPLD2\x00" ||
		binary.LittleEndian.Uint32(raw[8:]) != 2 ||
		binary.LittleEndian.Uint32(raw[12:]) != LeafDirectoryHeaderBytesV2 ||
		binary.LittleEndian.Uint32(raw[16:]) != LeafDirectoryRowBytesV2 ||
		binary.LittleEndian.Uint32(raw[20:]) != uint32(len(parsed.Rows)) ||
		binary.LittleEndian.Uint32(raw[24:]) != parsed.Header.ActorRowCount ||
		binary.LittleEndian.Uint32(raw[28:]) != parsed.Header.TaskRowCount ||
		binary.LittleEndian.Uint64(raw[32:]) != uint64(len(code)) ||
		binary.LittleEndian.Uint32(raw[40:]) != TargetIDV1 ||
		!allZeroV1(raw[44:48]) || !allZeroV1(raw[80:128]) {
		return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: header mismatch")
	}
	preimage := append([]byte(nil), raw...)
	zeroBytesV1(preimage[48:80])
	digest := digestWithDomainV1(sha256.Sum256, LeafDirectoryContentDomainV2, preimage)
	if !bytes.Equal(raw[48:80], digest[:]) {
		return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: directory digest mismatch")
	}
	rows := make([]LeafDirectoryRowV2, len(parsed.Rows))
	var previousEnd uint64
	for i, registryRow := range parsed.Rows {
		at := LeafDirectoryHeaderBytesV2 + i*LeafDirectoryRowBytesV2
		encoded := raw[at:][:LeafDirectoryRowBytesV2]
		row := LeafDirectoryRowV2{
			EntryID:          binary.LittleEndian.Uint32(encoded),
			EntryKind:        EntryKindV1(binary.LittleEndian.Uint16(encoded[4:])),
			SpawnOperation:   binary.LittleEndian.Uint16(encoded[6:]),
			LeafOffset:       binary.LittleEndian.Uint64(encoded[8:]),
			LeafBytes:        binary.LittleEndian.Uint32(encoded[16:]),
			AlignedLeafBytes: binary.LittleEndian.Uint32(encoded[20:]),
		}
		copy(row.RowDigest[:], encoded[32:64])
		copy(row.EntrySymbolDigest[:], encoded[64:96])
		copy(row.LeafCallABIDigest[:], encoded[96:128])
		copy(row.FinalCodeDigest[:], encoded[128:160])
		copy(row.RelocationManifestDigest[:], encoded[160:192])
		abi, err := leafCallABIDigestV3(registryRow.Kind)
		if err != nil {
			return LeafDirectoryV2{}, err
		}
		if row.EntryID != registryRow.EntryID || row.EntryKind != registryRow.Kind ||
			row.SpawnOperation != registryRow.SpawnOperation || row.LeafOffset != previousEnd ||
			row.LeafBytes < 7 || row.LeafBytes > LeafMaxOwnedCodeBytesV2 ||
			row.AlignedLeafBytes != uint32(alignUp16V2(int(row.LeafBytes))) ||
			!allZeroV1(encoded[24:32]) || row.RowDigest != registryRow.RowDigest ||
			row.EntrySymbolDigest != registryRow.EntrySymbolDigest || row.LeafCallABIDigest != abi ||
			zeroDigestV1(row.FinalCodeDigest) || zeroDigestV1(row.RelocationManifestDigest) {
			return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: row %d mismatch", i)
		}
		end, ok := checkedAddU64V2(row.LeafOffset, uint64(row.AlignedLeafBytes))
		if !ok || end > uint64(len(code)) {
			return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: row %d extent overflow", i)
		}
		ownedEnd := row.LeafOffset + uint64(row.LeafBytes)
		owned := code[row.LeafOffset:ownedEnd]
		if sha256.Sum256(owned) != row.FinalCodeDigest ||
			!allByteV2(code[ownedEnd:end], 0x90) {
			return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: row %d Code or padding", i)
		}
		if err := validateLeafPrefixV1(owned, leafAddress, row.LeafOffset,
			registryAddress, uint64(HeaderBytesV1+i*RowBytesV1)); err != nil {
			return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: row %d: %w", i, err)
		}
		rows[i], previousEnd = row, end
	}
	if previousEnd != uint64(len(code)) {
		return LeafDirectoryV2{}, fmt.Errorf("P68 leaf v2: unowned Code tail")
	}
	return LeafDirectoryV2{
		Bytes: append([]byte(nil), raw...), Code: append([]byte(nil), code...),
		Digest: digest, Rows: rows,
	}, nil
}

func validateLeafPlacementV2(leaf, registry uint64, codeBytes, registryBytes int) error {
	leafEnd, leafOK := checkedAddU64V2(leaf, uint64(codeBytes))
	registryEnd, registryOK := checkedAddU64V2(registry, uint64(registryBytes))
	if leaf == 0 || registry == 0 || leaf%16 != 0 || registry%64 != 0 ||
		codeBytes < 0 || codeBytes > LeafMaxSectionBytesV2 || !leafOK || !registryOK ||
		(codeBytes != 0 && leaf < registryEnd && registry < leafEnd) {
		return fmt.Errorf("P68 leaf v2: invalid or overlapping final extents")
	}
	return nil
}

func leafCallABIDigestV3(kind EntryKindV1) (DigestV1, error) {
	switch kind {
	case EntryKindActorV1:
		return DispatchRoleCallABIDigestV3(DispatchRoleActorLeafV3)
	case EntryKindTaskV1:
		return DispatchRoleCallABIDigestV3(DispatchRoleTaskLeafV3)
	default:
		return DigestV1{}, fmt.Errorf("P68 leaf v2: invalid kind %d", kind)
	}
}
