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
	"tetra_language/compiler/internal/format/tobj"
)

type programRowFixtureV2 struct {
	page, slot, registry []byte
	entry                uint64
	slotAddress          uint64
	rowAddress           uint64
}

func programRegistryForTestV2(t *testing.T, kind actorprogram.EntryKindV1, count int) []byte {
	t.Helper()
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]byte, count)
	operation, mask := actorprogram.SpawnOperationActorV1, actorprogram.BindingMaskActorV1
	if kind == actorprogram.EntryKindTaskV1 {
		operation, mask = actorprogram.SpawnOperationTaskV1, actorprogram.BindingMaskTaskV1
	}
	for index := range rows {
		row := make([]byte, actorprogram.RowBytesV1)
		activationPutV2(row, 0, uint64(kind)<<48|1<<32)
		activationPutV2(row, 8, uint64(operation)<<32|actorprogram.RowBytesV1)
		activationPutV2(row, 16, uint64(tobj.SymbolSectionCodeV1)<<32|uint64(mask))
		for offset := 32; offset <= 256; offset += 32 {
			if (kind == 1 && (offset == 160 || offset == 192)) || (kind == 2 && offset == 224) {
				continue
			}
			digest := sha256.Sum256([]byte(fmt.Sprintf("P61 payload fixture %d/%d", index, offset)))
			copy(row[offset:offset+32], digest[:])
		}
		copy(row[288:320], authority.ActorEntryABIDigest[:])
		copy(row[320:352], authority.ActorSourceAPIDigest[:])
		copy(row[352:384], authority.MemoryCallABIDigest[:])
		key := sha256.Sum256(append([]byte(actorprogram.ProgramKeyDigestDomainV1), row[4:384]...))
		copy(row[384:416], key[:])
		rows[index] = row
	}
	sort.Slice(
		rows,
		func(i, j int) bool { return bytes.Compare(rows[i][384:416], rows[j][384:416]) < 0 },
	)
	raw := make([]byte, 128+count*448)
	copy(raw[:8], actorprogram.RegistryMagicV1)
	activationPutV2(raw, 8, 128<<32|1)
	activationPutV2(raw, 16, uint64(count)<<32|448)
	binary.LittleEndian.PutUint32(raw[24+int(kind-1)*4:], uint32(count))
	activationPutV2(raw, 32, 1)
	activationPutV2(raw, 40, uint64(count)*448)
	copy(raw[80:112], authority.ActorEntryABIDigest[:])
	for index, row := range rows {
		binary.LittleEndian.PutUint32(row[:4], uint32(0x1000+index))
		hash := sha256.Sum256(append([]byte(actorprogram.ProgramRowDigestDomainV1), row[:416]...))
		copy(row[416:448], hash[:])
		copy(raw[128+index*448:], row)
	}
	rehashProgramRegistryV2(raw)
	if _, err := actorprogram.ParseActorTaskProgramRegistryV1(raw); err != nil {
		t.Fatalf("invalid independent registry fixture: %v", err)
	}
	return raw
}

func rehashProgramRegistryV2(raw []byte) {
	zeroLocatorBytesForTestV2(raw[48:80])
	hash := sha256.Sum256(append([]byte(actorprogram.RegistryDigestDomainV1), raw...))
	copy(raw[48:80], hash[:])
}

func newProgramRowFixtureV2(t *testing.T, registry []byte, index int) programRowFixtureV2 {
	t.Helper()
	locator := locatorForTestV2(t)
	locator.ProgramRegistryBytes = uint64(len(registry))
	locator.LeafDirectoryBytes = 128 + uint64((len(registry)-128)/448)*192
	copy(locator.ProgramRegistryDigest[:], registry[48:80])
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	f := programRowFixtureV2{
		page: page, slot: make([]byte, 896), registry: append([]byte(nil), registry...),
		entry: uint64(0x1000 + index), slotAddress: locator.ActorMappingBase + 4095*896,
		rowAddress: locator.ProgramRegistryBase + 128 + uint64(index)*448,
	}
	if 128+index*448 < len(registry) {
		row := registry[128+index*448:][:448]
		activationPutV2(f.slot, 216, f.entry)
		activationPutV2(f.slot, 280, uint64(binary.LittleEndian.Uint16(row[6:8])-1))
		copy(f.slot[400:432], row[416:448])
	}
	return f
}

func programRowCodeForTestV2(t *testing.T, kind actorprogram.EntryKindV1) []byte {
	t.Helper()
	code, err := BuildProgramRowCheckV2(kind)
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildProgramRowCheckV2(kind)
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("nondeterministic row helper: %v", err)
	}
	return code
}

func TestProgramRowV2NativeAcceptsDenseRegistryEdges(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		code := programRowCodeForTestV2(t, kind)
		for _, count := range []int{1, 2, 4096} {
			registry := programRegistryForTestV2(t, kind, count)
			for _, index := range []int{0, count / 2, count - 1} {
				t.Run(fmt.Sprintf("kind%d_count%d_row%d", kind, count, index), func(t *testing.T) {
					runProgramRowNativeV2(t, code, newProgramRowFixtureV2(t, registry, index), true)
				})
			}
		}
	}
}

func TestProgramRowV2NativeRejectsEachHeaderAndSelectedRowWord(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		code := programRowCodeForTestV2(t, kind)
		registry := programRegistryForTestV2(t, kind, 2)
		for offset := 0; offset < 128+448; offset += 8 {
			t.Run(fmt.Sprintf("kind%d_offset%d", kind, offset), func(t *testing.T) {
				f := newProgramRowFixtureV2(t, registry, 0)
				f.registry[offset] ^= 1
				runProgramRowNativeV2(t, code, f, false)
			})
		}
	}
}

func TestProgramRowV2NativeRejectsRehashedSchemaAndAuthority(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		code := programRowCodeForTestV2(t, kind)
		registry := programRegistryForTestV2(t, kind, 1)
		for _, offset := range []int{0, 4, 6, 8, 12, 14, 16, 20, 24, 28,
			288, 296, 304, 312, 320, 328, 336, 344, 352, 360, 368, 376} {
			t.Run(fmt.Sprintf("kind%d_offset%d", kind, offset), func(t *testing.T) {
				f := newProgramRowFixtureV2(t, registry, 0)
				row := f.registry[128:]
				row[offset] ^= 1
				rehashProgramFixtureRowV2(f)
				runProgramRowNativeV2(t, code, f, false)
			})
		}
		for _, offset := range []int{32, 64, 96, 128, 160, 192, 224, 256} {
			t.Run(fmt.Sprintf("kind%d_descriptor%d", kind, offset), func(t *testing.T) {
				f := newProgramRowFixtureV2(t, registry, 0)
				field := f.registry[128+offset:][:32]
				if bytes.Equal(field, make([]byte, 32)) {
					field[0] = 1
				} else {
					zeroLocatorBytesForTestV2(field)
				}
				rehashProgramFixtureRowV2(f)
				runProgramRowNativeV2(t, code, f, false)
			})
		}
	}
}

func rehashProgramFixtureRowV2(f programRowFixtureV2) {
	row := f.registry[128:][:448]
	key := sha256.Sum256(append([]byte(actorprogram.ProgramKeyDigestDomainV1), row[4:384]...))
	copy(row[384:416], key[:])
	hash := sha256.Sum256(append([]byte(actorprogram.ProgramRowDigestDomainV1), row[:416]...))
	copy(row[416:448], hash[:])
	copy(f.slot[400:432], hash[:])
	rehashProgramRegistryV2(f.registry)
	copy(f.page[304:336], f.registry[48:80])
	rehashLocatorForTestV2(f.page)
}

func TestProgramRowV2NativeRejectsInputAndBoundsBeforeRowRead(t *testing.T) {
	code := programRowCodeForTestV2(t, 1)
	registry := programRegistryForTestV2(t, 1, 1)
	for _, entry := range []uint64{0, 0xfff, 0x1001, 0x2000, 1<<32 | 0x1000, math.MaxUint64} {
		f := newProgramRowFixtureV2(t, registry, 0)
		f.entry = entry
		runProgramRowNativeV2(t, code, f, false)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{288, 0}, {288, 1}, {288, math.MaxUint64 &^ 63},
		{296, 0}, {296, 127}, {296, 128}, {296, 128 + 447},
		{296, actorprogram.MaxRegistryExtentBytesV1 + 448}, {296, math.MaxUint64},
	} {
		f := newProgramRowFixtureV2(t, registry, 0)
		activationPutV2(f.page, field.offset, field.value)
		runProgramRowNativeV2(t, code, f, false)
	}
	f := newProgramRowFixtureV2(t, programRegistryForTestV2(t, 1, 0), 0)
	runProgramRowNativeV2(t, code, f, false)
}

func TestProgramRowV2NativeRejectsSlotSubstitution(t *testing.T) {
	code := programRowCodeForTestV2(t, 1)
	registry := programRegistryForTestV2(t, 1, 2)
	for _, offset := range []int{216, 280, 284, 400, 408, 416, 424} {
		f := newProgramRowFixtureV2(t, registry, 0)
		f.slot[offset] ^= 1
		runProgramRowNativeV2(t, code, f, false)
	}
	f := newProgramRowFixtureV2(t, registry, 0)
	copy(f.slot[400:432], registry[128+448+416:][:32])
	runProgramRowNativeV2(t, code, f, false)
	f = newProgramRowFixtureV2(t, programRegistryForTestV2(t, 2, 1), 0)
	runProgramRowNativeV2(t, code, f, false)
}

func TestProgramRowV2RequiresStartupAuthenticationOfOtherRows(t *testing.T) {
	code := programRowCodeForTestV2(t, 1)
	f := newProgramRowFixtureV2(t, programRegistryForTestV2(t, 1, 2), 0)
	f.registry[128+448+96] ^= 1
	if _, err := actorprogram.ParseActorTaskProgramRegistryV1(f.registry); err == nil {
		t.Fatal("whole-registry oracle accepted an unselected corrupt row")
	}
	// The selected-row check intentionally cannot replace startup's whole-image
	// digest, all-row checks, immutable mappings and source/leaf binding proofs.
	runProgramRowNativeV2(t, code, f, true)
}

func TestProgramRowV2RejectsUnknownKind(t *testing.T) {
	for _, kind := range []actorprogram.EntryKindV1{0, 3, math.MaxUint16} {
		if code, err := BuildProgramRowCheckV2(kind); err == nil || code != nil {
			t.Fatalf("accepted unknown kind %d", kind)
		}
	}
}

func runProgramRowNativeV2(t *testing.T, helper []byte, f programRowFixtureV2, valid bool) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(regDI, activationFixtureLocatorV2)
	e.imm64(regAX, f.entry)
	e.imm64(10, f.slotAddress)
	e.branch("helper", 0xe8)
	outputs := []struct {
		reg   int
		value uint64
	}{{regAX, 0}, {10, 0}, {11, 0}}
	if valid {
		outputs[0].value, outputs[1].value, outputs[2].value = f.entry, f.slotAddress, f.rowAddress
	}
	for _, output := range outputs {
		e.imm64(regCX, output.value)
		e.cmp(output.reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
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
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{activationFixtureLocatorV2, f.page}, {f.slotAddress, f.slot},
		{0x30000000, f.registry},
	})
	path := filepath.Join(t.TempDir(), "program-row")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil || err != nil || len(output) != 0 {
		t.Fatalf("native row valid=%v timeout=%v error=%v output=%q", valid, ctx.Err(), err, output)
	}
}
