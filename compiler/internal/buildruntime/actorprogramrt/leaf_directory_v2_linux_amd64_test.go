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

const leafFixtureDirectoryV2 = uint64(0x50000000)
const leafFixtureCodeV2 = uint64(0x61000000)
const leafFixtureRegistryV2 = uint64(0x30000000)

func leafDirectoryFixtureV2(
	t *testing.T, raw []byte, firstBytes int,
) directoryNativeFixtureV2 {
	t.Helper()
	return leafDirectoryFixtureAtV2(
		t, raw, firstBytes, leafFixtureCodeV2, leafFixtureRegistryV2,
	)
}

func leafDirectoryFixtureAtV2(
	t *testing.T, raw []byte, firstBytes int, codeBase, registryBase uint64,
) directoryNativeFixtureV2 {
	t.Helper()
	registry, err := actorprogram.ParseActorTaskProgramRegistryV1(raw)
	if err != nil {
		t.Fatal(err)
	}
	leaves := make([]actorprogram.LeafCodeV2, len(registry.Rows))
	offset := 0
	for index, row := range registry.Rows {
		size := 7 + index%5
		if index == 0 && firstBytes != 0 {
			size = firstBytes
		}
		code := bytes.Repeat([]byte{0x90}, size)
		copy(code[:3], []byte{0x4c, 0x8d, 0x1d})
		next := codeBase + uint64(offset+7)
		target := registryBase + uint64(128+index*448)
		rel, err := actorprogram.DirectRel32V2(next, target)
		if err != nil {
			t.Fatal(err)
		}
		binary.LittleEndian.PutUint32(code[3:7], uint32(rel))
		leaves[index] = actorprogram.LeafCodeV2{
			EntryID: row.EntryID, Code: code,
			RelocationManifestDigest: sha256.Sum256([]byte("fixture manifest only")),
		}
		offset += (size + 15) &^ 15
	}
	directory, err := actorprogram.BuildLeafDirectoryV2(
		registry, codeBase, registryBase, leaves,
	)
	if err != nil {
		t.Fatal(err)
	}
	locator := locatorForTestV2(t)
	locator.ProgramRegistryBase = registryBase
	locator.ProgramRegistryBytes = uint64(len(raw))
	copy(locator.ProgramRegistryDigest[:], raw[48:80])
	locator.LeafDirectoryBase = leafFixtureDirectoryV2
	locator.LeafDirectoryBytes = uint64(len(directory.Bytes))
	locator.LeafDirectoryDigest = directory.Digest
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	return directoryNativeFixtureV2{
		page: page, directory: directory.Bytes, code: directory.Code,
		registry:      append([]byte(nil), raw...),
		directoryBase: leafFixtureDirectoryV2, codeBase: codeBase,
		registryBase: registryBase,
	}
}

func leafCodeForTestV2(t *testing.T) []byte {
	t.Helper()
	code, err := BuildLeafDirectoryCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildLeafDirectoryCheckV2()
	if err != nil || !bytes.Equal(code, again) ||
		len(code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		t.Fatalf("leaf helper bytes=%d error=%v", len(code), err)
	}
	return code
}

func rehashLeafFixtureV2(f *directoryNativeFixtureV2) {
	for index := 48; index < 80; index++ {
		f.directory[index] = 0
	}
	digest := sha256.Sum256(append(
		[]byte(actorprogram.LeafDirectoryContentDomainV2), f.directory...))
	copy(f.directory[48:80], digest[:])
	copy(f.page[400:432], digest[:])
	rehashLocatorForTestV2(f.page)
}

func TestLeafDirectoryV2NativeAcceptsCanonicalPayloads(t *testing.T) {
	code := leafCodeForTestV2(t)
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, count := range []int{0, 1, 2, 4096} {
			t.Run(fmt.Sprintf("kind%d_count%d", kind, count), func(t *testing.T) {
				raw := programRegistryForTestV2(t, kind, count)
				runDirectoryNativeV2(t, code, leafDirectoryFixtureV2(t, raw, 0), true)
			})
		}
	}
	t.Run("mixed_kinds", func(t *testing.T) {
		raw := mixedProgramRegistryForTestV2(t)
		runDirectoryNativeV2(t, code, leafDirectoryFixtureV2(t, raw, 0), true)
	})
	t.Run("owned_code_65536", func(t *testing.T) {
		raw := programRegistryForTestV2(t, 1, 1)
		runDirectoryNativeV2(t, code, leafDirectoryFixtureV2(t, raw, 65_536), true)
	})
	t.Run("forward_rel32", func(t *testing.T) {
		raw := programRegistryForTestV2(t, 1, 1)
		f := leafDirectoryFixtureAtV2(t, raw, 7, 0x10400000, 0x90000000)
		runDirectoryNativeV2(t, code, f, true)
	})
}

func TestLeafDirectoryV2NativeChecksEveryDirectoryAndCodeWord(t *testing.T) {
	code := leafCodeForTestV2(t)
	raw := mixedProgramRegistryForTestV2(t)
	base := leafDirectoryFixtureV2(t, raw, 0)
	for offset := 0; offset < len(base.directory); offset += 8 {
		t.Run(fmt.Sprintf("directory_%d", offset), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			f.directory[offset] ^= 1
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	for offset := range base.code {
		t.Run(fmt.Sprintf("code_%d", offset), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			f.code[offset] ^= 1
			runDirectoryNativeV2(t, code, f, false)
		})
	}
}

func TestLeafDirectoryV2NativeRejectsRehashedSchema(t *testing.T) {
	code := leafCodeForTestV2(t)
	raw := mixedProgramRegistryForTestV2(t)
	for _, offset := range []int{
		0, 8, 12, 16, 20, 24, 28, 32, 40, 44, 80, 88, 96, 104, 112, 120,
	} {
		t.Run(fmt.Sprintf("header_%d", offset), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			f.directory[offset] ^= 1
			rehashLeafFixtureV2(&f)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	for row := 0; row < 6; row++ {
		for _, offset := range []int{0, 4, 6, 8, 16, 20, 24, 32, 64, 96, 128} {
			t.Run(fmt.Sprintf("row%d_field%d", row, offset), func(t *testing.T) {
				f := leafDirectoryFixtureV2(t, raw, 0)
				f.directory[128+row*192+offset] ^= 1
				rehashLeafFixtureV2(&f)
				runDirectoryNativeV2(t, code, f, false)
			})
		}
		t.Run(fmt.Sprintf("row%d_zero_manifest", row), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			at := 128 + row*192 + 160
			for index := at; index < at+32; index++ {
				f.directory[index] = 0
			}
			rehashLeafFixtureV2(&f)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
}

func TestLeafDirectoryV2NativeRejectsWrongP61AndFirstLEA(t *testing.T) {
	code := leafCodeForTestV2(t)
	raw := programRegistryForTestV2(t, 1, 1)
	f := leafDirectoryFixtureV2(t, raw, 0)
	f.registry[128+32] ^= 1
	rehashRegistryRowForTestV2(f.registry[128:576])
	rehashProgramRegistryV2(f.registry)
	copy(f.page[304:336], f.registry[48:80])
	rehashLocatorForTestV2(f.page)
	if _, err := actorprogram.ParseActorTaskProgramRegistryV1(f.registry); err != nil {
		t.Fatal(err)
	}
	runDirectoryNativeV2(t, code, f, false)
	for _, offset := range []int{0, 3} {
		t.Run(fmt.Sprintf("lea_byte_%d", offset), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			f.code[offset] ^= 1
			hash := sha256.Sum256(f.code[:7])
			copy(f.directory[128+128:128+160], hash[:])
			rehashLeafFixtureV2(&f)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
}

func TestLeafDirectoryV2NativeRejectsBoundsAndOwnedSizes(t *testing.T) {
	code := leafCodeForTestV2(t)
	raw := programRegistryForTestV2(t, 1, 1)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{288, 0}, {288, 1}, {288, math.MaxUint64 &^ 63},
		{296, 0}, {296, 127}, {296, 575}, {296, math.MaxUint64},
		{384, 0}, {384, 1}, {384, math.MaxUint64 &^ 63},
		{392, 0}, {392, 127}, {392, 319}, {392, 321},
	} {
		t.Run(fmt.Sprintf("locator_%d_%d", field.offset, field.value), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			binary.LittleEndian.PutUint64(f.page[field.offset:], field.value)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	for _, size := range []uint32{0, 6, 65_537} {
		t.Run(fmt.Sprintf("owned_bytes_%d", size), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			binary.LittleEndian.PutUint32(f.directory[128+16:], size)
			rehashLeafFixtureV2(&f)
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	for _, args := range []struct{ base, bytes uint64 }{
		{0, 16}, {1, 16}, {math.MaxUint64 &^ 15, 32},
		{leafFixtureCodeV2, actorprogram.LeafMaxSectionBytesV2 + 1},
		{leafFixtureCodeV2, 0},
		{leafFixtureRegistryV2, 16},
		{leafFixtureDirectoryV2, 16},
	} {
		t.Run(fmt.Sprintf("code_%x_%d", args.base, args.bytes), func(t *testing.T) {
			f := leafDirectoryFixtureV2(t, raw, 0)
			f.overrideCodeArgs = true
			f.callCodeBase, f.callCodeBytes = args.base, args.bytes
			runDirectoryNativeV2(t, code, f, false)
		})
	}
	f := leafDirectoryFixtureV2(t, raw, 0)
	f.codeBase = 0xc0000000 // mapped Code, but P61 row is outside rel32 reach
	runDirectoryNativeV2(t, code, f, false)
}

func TestLeafDirectoryV2NativeDoesNotClaimSourceProvenance(t *testing.T) {
	code := leafCodeForTestV2(t)
	raw := programRegistryForTestV2(t, 1, 1)
	f := leafDirectoryFixtureV2(t, raw, 8)
	f.code[7] ^= 1
	hash := sha256.Sum256(f.code[:8])
	copy(f.directory[128+128:128+160], hash[:])
	f.directory[128+160] ^= 1
	rehashLeafFixtureV2(&f)
	runDirectoryNativeV2(t, code, f, true)
}
