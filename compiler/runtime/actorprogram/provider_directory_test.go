package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

func TestProviderDirectoryV2RoundTripAndVersionIsolation(t *testing.T) {
	inputs := providerPayloadsForTestV2()
	directory, err := BuildProviderDirectoryV2(inputs)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseProviderDirectoryV2(directory.Bytes, directory.Code)
	if err != nil || !reflect.DeepEqual(parsed, directory) {
		t.Fatalf("round trip differs: %v", err)
	}
	preimage := append([]byte(providerDirectoryDomainV2), directory.Bytes...)
	offset := len(providerDirectoryDomainV2) + 40
	zeroBytesV1(preimage[offset : offset+32])
	if sha256.Sum256(preimage) != directory.Digest {
		t.Fatal("self-zeroed directory digest differs")
	}
	if _, err := parseProviderDirectoryV1(directory.Bytes, directory.Code); err == nil {
		t.Fatal("predecessor accepted successor directory")
	}
	old := dispatchProviderFixtureV2(t, 0x4000_0000)
	if _, err := parseProviderDirectoryV2(old.Bytes, old.Code); err == nil {
		t.Fatal("successor accepted predecessor directory")
	}
	for role := ProviderRoleV2(1); role <= ProviderRoleCountV2; role++ {
		row, ok := directory.Row(role)
		_, _, wantABI, err := providerRoleRulesV2(role)
		if !ok || err != nil || row.Role != role || row.CallABIDigest != wantABI {
			t.Fatalf("role %d mapping differs", role)
		}
	}
	for _, role := range []ProviderRoleV2{0, 7, 65535} {
		if _, ok := directory.Row(role); ok {
			t.Fatalf("accepted unknown role %d", role)
		}
	}
	clone := directory.Clone()
	clone.Bytes[0] ^= 1
	clone.Code[0] ^= 1
	clone.Rows[0].CallABIDigest[0] ^= 1
	if bytes.Equal(clone.Bytes, directory.Bytes) || bytes.Equal(clone.Code, directory.Code) ||
		clone.Rows[0] == directory.Rows[0] {
		t.Fatal("Clone shares writable storage")
	}
	inputs[0].Code[0] ^= 1
	if inputs[0].Code[0] == directory.Code[0] {
		t.Fatal("builder retained input Code storage")
	}
}

func TestProviderDirectoryV2RejectsByteMutations(t *testing.T) {
	directory := mustProviderDirectoryForTestV2(t)
	for offset := range directory.Bytes {
		directory.Bytes[offset] ^= 1
		_, err := parseProviderDirectoryV2(directory.Bytes, directory.Code)
		directory.Bytes[offset] ^= 1
		if err == nil {
			t.Fatalf("accepted directory mutation at %d", offset)
		}
	}
	for offset := range directory.Code {
		directory.Code[offset] ^= 1
		_, err := parseProviderDirectoryV2(directory.Bytes, directory.Code)
		directory.Code[offset] ^= 1
		if err == nil {
			t.Fatalf("accepted Code or padding mutation at %d", offset)
		}
	}
	for _, size := range []int{0, 127, 1279, 1281} {
		bad := make([]byte, size)
		copy(bad, directory.Bytes)
		if _, err := parseProviderDirectoryV2(bad, directory.Code); err == nil {
			t.Fatalf("accepted directory extent %d", size)
		}
	}
}

func TestProviderDirectoryV2RejectsRehashedStructuralMutations(t *testing.T) {
	directory := mustProviderDirectoryForTestV2(t)
	offsets := []int{0, 8, 12, 16, 20, 24, 28, 32, 72, 80, 88, 96, 104, 127}
	for row := 0; row < ProviderRoleCountV2; row++ {
		base := ProviderDirectoryHeaderBytesV2 + row*ProviderDirectoryRowBytesV2
		for _, offset := range []int{
			0, 2, 4, 6, 8, 16, 20, 56, 64, 72, 80,
			88, 96, 104, 112, 120, 128, 136, 144, 188,
		} {
			offsets = append(offsets, base+offset)
		}
	}
	for _, offset := range offsets {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			bad := append([]byte(nil), directory.Bytes...)
			bad[offset] ^= 1
			rehashProviderDirectoryForTestV2(bad)
			if _, err := parseProviderDirectoryV2(bad, directory.Code); err == nil {
				t.Fatal("accepted rehashed invalid directory")
			}
		})
	}
	for role := ProviderRoleV1(1); role <= ProviderRoleCountV1; role++ {
		bad := append([]byte(nil), directory.Bytes...)
		_, _, oldABI, err := providerRoleRulesV1(role)
		if err != nil {
			t.Fatal(err)
		}
		base := ProviderDirectoryHeaderBytesV2 + (int(role)-1)*ProviderDirectoryRowBytesV2
		copy(bad[base+56:base+88], oldABI[:])
		rehashProviderDirectoryForTestV2(bad)
		if _, err := parseProviderDirectoryV2(bad, directory.Code); err == nil {
			t.Fatalf("accepted predecessor ABI for role %d", role)
		}
	}
	bad := append([]byte(nil), directory.Bytes...)
	permit := mustDispatchSuccessorDigestV3(t, builtinPermitContractSHA256V1)
	copy(bad[72:104], permit[:])
	rehashProviderDirectoryForTestV2(bad)
	if _, err := parseProviderDirectoryV2(bad, directory.Code); err == nil {
		t.Fatal("accepted predecessor permit")
	}
}

func TestProviderDirectoryV2RejectsInvalidInputs(t *testing.T) {
	for _, count := range []int{0, 5, 7} {
		inputs := providerPayloadsForTestV2()
		if count > len(inputs) {
			inputs = append(inputs, inputs[0])
		}
		if _, err := BuildProviderDirectoryV2(inputs[:count]); err == nil {
			t.Fatalf("accepted %d roles", count)
		}
	}
	for _, mutate := range []func([]ProviderCodeV2){
		func(p []ProviderCodeV2) { p[0].Role = ProviderRoleTaskTrampolineV2 },
		func(p []ProviderCodeV2) { p[0].Code = nil },
		func(p []ProviderCodeV2) { p[0].Code = make([]byte, ProviderMaxOwnedCodeBytesV2+1) },
		func(p []ProviderCodeV2) { p[0].SymbolIdentityDigest = DigestV1{} },
		func(p []ProviderCodeV2) { p[0].EdgeManifestDigest = DigestV1{} },
		func(p []ProviderCodeV2) { p[0].PreInjectionUnitDigest = DigestV1{} },
		func(p []ProviderCodeV2) { p[5].PreInjectionUnitDigest[31] ^= 1 },
	} {
		inputs := providerPayloadsForTestV2()
		mutate(inputs)
		if _, err := BuildProviderDirectoryV2(inputs); err == nil {
			t.Fatal("builder accepted invalid provider")
		}
	}
}

func TestProviderDirectoryV2MaximumExtent(t *testing.T) {
	inputs := providerPayloadsForTestV2()
	for index := range inputs {
		inputs[index].Code = bytes.Repeat([]byte{0xcc}, ProviderMaxOwnedCodeBytesV2)
	}
	directory, err := BuildProviderDirectoryV2(inputs)
	if err != nil || len(directory.Code) != ProviderMaxSectionBytesV2 {
		t.Fatalf("maximum valid extent: bytes=%d error=%v", len(directory.Code), err)
	}
	bad := append([]byte(nil), directory.Bytes...)
	binary.LittleEndian.PutUint64(bad[32:40], uint64(len(directory.Code)+1))
	rehashProviderDirectoryForTestV2(bad)
	if _, err := parseProviderDirectoryV2(bad, append(directory.Code, 0x90)); err == nil {
		t.Fatal("accepted unowned trailing Code")
	}
}

// These are payload fixtures, not executable providers or trusted permits.
func providerPayloadsForTestV2() []ProviderCodeV2 {
	unit := testDigestV1("successor provider fixture")
	inputs := make([]ProviderCodeV2, ProviderRoleCountV2)
	for index := range inputs {
		inputs[index] = ProviderCodeV2{
			Role:                   ProviderRoleV2(index + 1),
			Code:                   []byte{0x31, 0xc0, 0xc3},
			SymbolIdentityDigest:   testDigestV1(fmt.Sprintf("successor role %d", index)),
			PreInjectionUnitDigest: unit,
			EdgeManifestDigest:     testDigestV1(fmt.Sprintf("successor edges %d", index)),
			EdgeCount:              uint32(index + 1),
		}
	}
	return inputs
}

func mustProviderDirectoryForTestV2(t *testing.T) ProviderDirectoryV2 {
	t.Helper()
	directory, err := BuildProviderDirectoryV2(providerPayloadsForTestV2())
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func rehashProviderDirectoryForTestV2(raw []byte) {
	zeroBytesV1(raw[40:72])
	digest := digestWithDomainV1(sha256.Sum256, providerDirectoryDomainV2, raw)
	copy(raw[40:72], digest[:])
}
