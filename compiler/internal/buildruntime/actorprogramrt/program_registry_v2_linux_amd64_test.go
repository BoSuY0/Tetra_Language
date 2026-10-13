//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
)

func TestProgramRegistryV2NativeAcceptsCompletePayloads(t *testing.T) {
	code := registryCodeForTestV2(t)
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, count := range []int{0, 1, 2, 4096} {
			t.Run(fmt.Sprintf("kind%d_count%d", kind, count), func(t *testing.T) {
				raw := programRegistryForTestV2(t, kind, count)
				runProgramRegistryNativeV2(t, code, newProgramRowFixtureV2(t, raw, 0), true)
			})
		}
	}
	t.Run("mixed_kinds", func(t *testing.T) {
		raw := mixedProgramRegistryForTestV2(t)
		runProgramRegistryNativeV2(t, code, newProgramRowFixtureV2(t, raw, 0), true)
	})
}

func registryCodeForTestV2(t *testing.T) []byte {
	t.Helper()
	a, err := BuildProgramRegistryCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildProgramRegistryCheckV2()
	if err != nil || !bytes.Equal(a, b) || len(a) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		t.Fatalf("registry constructor: bytes=%d error=%v", len(a), err)
	}
	return a
}

func mixedProgramRegistryForTestV2(t *testing.T) []byte {
	t.Helper()
	a := programRegistryForTestV2(t, 1, 3)
	b := programRegistryForTestV2(t, 2, 3)
	rows := make([][]byte, 0, 6)
	for _, raw := range [][]byte{a, b} {
		for at := 128; at < len(raw); at += 448 {
			rows = append(rows, append([]byte(nil), raw[at:at+448]...))
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return bytes.Compare(rows[i][384:416], rows[j][384:416]) < 0
	})
	raw := append([]byte(nil), a[:128]...)
	activationPutV2(raw, 16, 6<<32|448)
	activationPutV2(raw, 24, 3<<32|3)
	activationPutV2(raw, 40, 6*448)
	for i, row := range rows {
		binary.LittleEndian.PutUint32(row[:4], uint32(0x1000+i))
		rehashRegistryRowForTestV2(row)
		raw = append(raw, row...)
	}
	rehashProgramRegistryV2(raw)
	if _, err := actorprogram.ParseActorTaskProgramRegistryV1(raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func rehashRegistryRowForTestV2(row []byte) {
	key := sha256.Sum256(append([]byte(actorprogram.ProgramKeyDigestDomainV1), row[4:384]...))
	copy(row[384:416], key[:])
	digest := sha256.Sum256(append([]byte(actorprogram.ProgramRowDigestDomainV1), row[:416]...))
	copy(row[416:448], digest[:])
}

func rehashWholeRegistryFixtureV2(f programRowFixtureV2) {
	rehashProgramRegistryV2(f.registry)
	copy(f.page[304:336], f.registry[48:80])
	rehashLocatorForTestV2(f.page)
}

func TestProgramRegistryV2NativeChecksPreviouslyUnselectedRows(t *testing.T) {
	code := registryCodeForTestV2(t)
	raw := mixedProgramRegistryForTestV2(t)
	for offset := 0; offset < len(raw); offset += 8 {
		t.Run(fmt.Sprintf("offset%d", offset), func(t *testing.T) {
			f := newProgramRowFixtureV2(t, raw, 0)
			f.registry[offset] ^= 1
			runProgramRegistryNativeV2(t, code, f, false)
		})
	}
}

func TestProgramRegistryV2NativeRejectsRehashedInvalidRows(t *testing.T) {
	code := registryCodeForTestV2(t)
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		raw := programRegistryForTestV2(t, kind, 2)
		for _, offset := range []int{0, 4, 6, 8, 12, 14, 16, 20, 24, 28,
			288, 296, 304, 312, 320, 328, 336, 344, 352, 360, 368, 376} {
			t.Run(fmt.Sprintf("kind%d_last_row_field%d", kind, offset), func(t *testing.T) {
				f := newProgramRowFixtureV2(t, raw, 0)
				row := f.registry[128+448:]
				row[offset] ^= 1
				rehashRegistryRowForTestV2(row)
				rehashWholeRegistryFixtureV2(f)
				runProgramRegistryNativeV2(t, code, f, false)
			})
		}
		for _, offset := range []int{32, 64, 96, 128, 160, 192, 224, 256} {
			t.Run(fmt.Sprintf("kind%d_last_row_descriptor%d", kind, offset), func(t *testing.T) {
				f := newProgramRowFixtureV2(t, raw, 0)
				row := f.registry[128+448:]
				field := row[offset : offset+32]
				if bytes.Equal(field, make([]byte, 32)) {
					field[0] = 1
				} else {
					zeroLocatorBytesForTestV2(field)
				}
				rehashRegistryRowForTestV2(row)
				rehashWholeRegistryFixtureV2(f)
				runProgramRegistryNativeV2(t, code, f, false)
			})
		}
	}
}

func TestProgramRegistryV2NativeRejectsRehashedHeaderAndOrder(t *testing.T) {
	code := registryCodeForTestV2(t)
	raw := mixedProgramRegistryForTestV2(t)
	for _, offset := range []int{0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40,
		80, 88, 96, 104, 112, 120} {
		t.Run(fmt.Sprintf("header%d", offset), func(t *testing.T) {
			f := newProgramRowFixtureV2(t, raw, 0)
			f.registry[offset] ^= 1
			rehashWholeRegistryFixtureV2(f)
			runProgramRegistryNativeV2(t, code, f, false)
		})
	}
	for _, mode := range []string{"swapped", "duplicate", "wrong_kind_counts", "key", "row_hash"} {
		t.Run(mode, func(t *testing.T) {
			f := newProgramRowFixtureV2(t, raw, 0)
			first, second := f.registry[128:576], f.registry[576:1024]
			switch mode {
			case "swapped":
				old := append([]byte(nil), first...)
				copy(first, second)
				copy(second, old)
			case "duplicate":
				copy(second, first)
				actors, tasks := uint32(0), uint32(0)
				for at := 128; at < len(f.registry); at += 448 {
					if binary.LittleEndian.Uint16(f.registry[at+6:]) == 1 {
						actors++
					} else {
						tasks++
					}
				}
				activationPutV2(f.registry, 24, uint64(tasks)<<32|uint64(actors))
			case "wrong_kind_counts":
				activationPutV2(f.registry, 24, 2<<32|4)
			}
			for i, row := range [][]byte{first, second} {
				binary.LittleEndian.PutUint32(row[:4], uint32(0x1000+i))
				rehashRegistryRowForTestV2(row)
			}
			if mode == "key" {
				second[384] ^= 1
				hash := sha256.Sum256(append([]byte(actorprogram.ProgramRowDigestDomainV1),
					second[:416]...))
				copy(second[416:448], hash[:])
			} else if mode == "row_hash" {
				second[416] ^= 1
			}
			rehashWholeRegistryFixtureV2(f)
			runProgramRegistryNativeV2(t, code, f, false)
		})
	}
}

func TestProgramRegistryV2NativeRejectsBoundsBeforeRead(t *testing.T) {
	code := registryCodeForTestV2(t)
	raw := programRegistryForTestV2(t, 1, 1)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{288, 0}, {288, 1}, {288, math.MaxUint64 &^ 63},
		{296, 0}, {296, 127}, {296, 129}, {296, 575},
		{296, actorprogram.MaxRegistryExtentBytesV1 + 448}, {296, math.MaxUint64},
	} {
		t.Run(fmt.Sprintf("field%d_value%d", field.offset, field.value), func(t *testing.T) {
			f := newProgramRowFixtureV2(t, raw, 0)
			activationPutV2(f.page, field.offset, field.value)
			runProgramRegistryNativeV2(t, code, f, false)
		})
	}
	t.Run("locator_digest", func(t *testing.T) {
		f := newProgramRowFixtureV2(t, raw, 0)
		f.page[304] ^= 1
		runProgramRegistryNativeV2(t, code, f, false)
	})
}

func runProgramRegistryNativeV2(t *testing.T, body []byte, f programRowFixtureV2, valid bool) {
	t.Helper()
	// The Go parser is an independent complete-payload oracle. Locator-only
	// bound mutations intentionally leave that payload valid.
	_, parseErr := actorprogram.ParseActorTaskProgramRegistryV1(f.registry)
	if valid && parseErr != nil {
		t.Fatal(parseErr)
	}
	if !valid && parseErr == nil &&
		binary.LittleEndian.Uint64(f.page[288:]) == 0x30000000 &&
		binary.LittleEndian.Uint64(f.page[296:]) == uint64(len(f.registry)) &&
		bytes.Equal(f.page[304:336], f.registry[48:80]) {
		t.Fatal("negative fixture has neither an invalid payload nor a locator mismatch")
	}
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(regDI, activationFixtureLocatorV2)
	e.emit(0xfd)
	e.branch("helper", 0xe8)
	want := uint64(1)
	if valid {
		want = 0
	}
	e.imm64(regCX, want)
	e.cmp(regAX, regCX)
	e.branch("failure", 0x0f, 0x85)
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(regCX, 0x1928374655aa0000+uint64(reg))
		e.cmp(reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.emit(0x9c, 0x58)
	e.arithmetic(4, regAX, 1<<10)
	e.branch("failure", 0x0f, 0x85)
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("helper")
	e.code = append(e.code, body...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{activationFixtureLocatorV2, f.page}, {0x30000000, f.registry},
	})
	path := filepath.Join(t.TempDir(), "program-registry")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil || err != nil || len(output) != 0 {
		t.Fatalf("native registry valid=%v timeout=%v err=%v output=%q",
			valid, ctx.Err(), err, output)
	}
}
