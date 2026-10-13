//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
)

const providerFixtureDirectoryV2 = uint64(0x40000000)
const providerFixtureCodeV2 = uint64(0x80000000)

func providerDirectoryFixtureV2(t *testing.T, firstBytes int) directoryNativeFixtureV2 {
	t.Helper()
	sizes := []int{firstBytes, 3, 17, 24, 7, 32}
	return providerDirectoryFixtureSizesV2(t, sizes)
}

func providerDirectoryFixtureSizesV2(
	t *testing.T, sizes []int,
) directoryNativeFixtureV2 {
	t.Helper()
	digest := sha256.Sum256([]byte("fixture provenance only; not authenticated"))
	providers := make([]actorprogram.ProviderCodeV2, len(sizes))
	for index, size := range sizes {
		code := bytes.Repeat([]byte{byte(0x40 + index)}, size)
		providers[index] = actorprogram.ProviderCodeV2{
			Role: actorprogram.ProviderRoleV2(index + 1), Code: code,
			SymbolIdentityDigest: digest, PreInjectionUnitDigest: digest,
			EdgeManifestDigest: digest, EdgeCount: uint32(index),
		}
	}
	directory, err := actorprogram.BuildProviderDirectoryV2(providers)
	if err != nil {
		t.Fatal(err)
	}
	locator := locatorForTestV2(t)
	locator.ProviderDirectoryBase = providerFixtureDirectoryV2
	locator.ProviderDirectoryDigest = directory.Digest
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	return directoryNativeFixtureV2{
		page: page, directory: directory.Bytes, code: directory.Code,
		directoryBase: providerFixtureDirectoryV2, codeBase: providerFixtureCodeV2,
	}
}

func providerCodeForTestV2(t *testing.T) []byte {
	t.Helper()
	code, err := BuildProviderDirectoryCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildProviderDirectoryCheckV2()
	if err != nil || !bytes.Equal(code, again) ||
		len(code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		t.Fatalf("provider helper bytes=%d error=%v", len(code), err)
	}
	return code
}

func rehashProviderFixtureV2(f *directoryNativeFixtureV2) {
	for index := 40; index < 72; index++ {
		f.directory[index] = 0
	}
	digest := sha256.Sum256(append([]byte(providerDirectoryHashDomainV2), f.directory...))
	copy(f.directory[40:72], digest[:])
	copy(f.page[352:384], digest[:])
	rehashLocatorForTestV2(f.page)
}

func TestProviderDirectoryV2NativeAcceptsCanonicalPayloads(t *testing.T) {
	code := providerCodeForTestV2(t)
	for _, firstBytes := range []int{1, 16, 65_536} {
		t.Run(fmt.Sprintf("first_bytes_%d", firstBytes), func(t *testing.T) {
			runDirectoryNativeV2(t, code, providerDirectoryFixtureV2(t, firstBytes), true)
		})
	}
	t.Run("max_section", func(t *testing.T) {
		sizes := []int{65_536, 65_536, 65_536, 65_536, 65_536, 65_536}
		f := providerDirectoryFixtureSizesV2(t, sizes)
		if len(f.code) != actorprogram.ProviderMaxSectionBytesV2 {
			t.Fatalf("max fixture section=%d", len(f.code))
		}
		runDirectoryNativeV2(t, code, f, true)
	})
}

func TestProviderDirectoryV2NativeChecksEveryDirectoryAndCodeWord(t *testing.T) {
	code := providerCodeForTestV2(t)
	base := providerDirectoryFixtureV2(t, 11)
	for offset := 0; offset < len(base.directory); offset += 8 {
		t.Run(fmt.Sprintf("directory_%d", offset), func(t *testing.T) {
			f := providerDirectoryFixtureV2(t, 11)
			f.directory[offset] ^= 1
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	for offset := range base.code {
		t.Run(fmt.Sprintf("code_%d", offset), func(t *testing.T) {
			f := providerDirectoryFixtureV2(t, 11)
			f.code[offset] ^= 1
			runDirectoryNativeV2(t, code, f, false)
		})
	}
}

func TestProviderDirectoryV2NativeRejectsRehashedSchema(t *testing.T) {
	code := providerCodeForTestV2(t)
	for _, offset := range []int{
		0, 8, 12, 16, 20, 24, 28, 32, 72, 104, 112, 120,
	} {
		t.Run(fmt.Sprintf("header_%d", offset), func(t *testing.T) {
			f := providerDirectoryFixtureV2(t, 11)
			f.directory[offset] ^= 1
			rehashProviderFixtureV2(&f)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	for row := 0; row < actorprogram.ProviderRoleCountV2; row++ {
		for _, offset := range []int{0, 2, 4, 6, 8, 16, 20, 56, 88, 120, 188} {
			t.Run(fmt.Sprintf("row_%d_field_%d", row, offset), func(t *testing.T) {
				f := providerDirectoryFixtureV2(t, 11)
				f.directory[128+row*192+offset] ^= 1
				rehashProviderFixtureV2(&f)
				runDirectoryNativeV2(t, code, f, false)
			})
		}
		for _, offset := range []int{24, 152} {
			t.Run(fmt.Sprintf("row_%d_zero_digest_%d", row, offset), func(t *testing.T) {
				f := providerDirectoryFixtureV2(t, 11)
				start := 128 + row*192 + offset
				for i := start; i < start+32; i++ {
					f.directory[i] = 0
				}
				rehashProviderFixtureV2(&f)
				runDirectoryNativeV2(t, code, f, false)
			})
		}
	}
}

func TestProviderDirectoryV2NativeRejectsBoundsAndPadding(t *testing.T) {
	code := providerCodeForTestV2(t)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{336, 0}, {336, 1}, {336, ^uint64(0) &^ 63},
		{344, 0}, {344, 1279}, {344, 1281},
	} {
		t.Run(fmt.Sprintf("locator_%d_%d", field.offset, field.value), func(t *testing.T) {
			f := providerDirectoryFixtureV2(t, 11)
			binary.LittleEndian.PutUint64(f.page[field.offset:], field.value)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	f := providerDirectoryFixtureV2(t, 11)
	f.page[352] ^= 1
	runDirectoryNativeV2(t, code, f, false)
	f = providerDirectoryFixtureV2(t, 11)
	f.code[11] ^= 1 // first inter-role padding byte
	runDirectoryNativeV2(t, code, f, false)
	f = providerDirectoryFixtureV2(t, 11)
	binary.LittleEndian.PutUint64(f.directory[128+192+8:], 15)
	rehashProviderFixtureV2(&f)
	runDirectoryNativeV2(t, code, f, false)
	f = providerDirectoryFixtureV2(t, 11)
	f.code = append(f.code, 0x90)
	runDirectoryNativeV2(t, code, f, false)
	for _, args := range []struct{ base, bytes uint64 }{
		{0, 16}, {1, 16}, {math.MaxUint64 &^ 15, 32},
		{providerFixtureCodeV2, 0},
		{providerFixtureCodeV2, actorprogram.ProviderMaxSectionBytesV2 + 1},
		{providerFixtureDirectoryV2, 112},
	} {
		t.Run(fmt.Sprintf("code_%x_%d", args.base, args.bytes), func(t *testing.T) {
			f := providerDirectoryFixtureV2(t, 11)
			f.overrideCodeArgs = true
			f.callCodeBase, f.callCodeBytes = args.base, args.bytes
			runDirectoryNativeV2(t, code, f, false)
		})
	}
}

func TestProviderDirectoryV2NativeDoesNotClaimProvenance(t *testing.T) {
	code := providerCodeForTestV2(t)
	f := providerDirectoryFixtureV2(t, 11)
	f.code[0] ^= 1
	hash := sha256.Sum256(f.code[:11])
	copy(f.directory[128+120:128+152], hash[:])
	f.directory[128+24] ^= 1
	f.directory[128+152] ^= 1
	binary.LittleEndian.PutUint32(f.directory[128+184:], 999)
	rehashProviderFixtureV2(&f)
	// Self-consistent digests cannot establish compiler, symbol or edge origin.
	runDirectoryNativeV2(t, code, f, true)
}
