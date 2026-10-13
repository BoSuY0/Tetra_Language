//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRuntimeLocatorV2NativeAcceptsExactPayloads(t *testing.T) {
	code := locatorCodeForTestV2(t)
	for _, rows := range []uint64{0, 1, 127, 4096} {
		for _, generation := range []uint64{1, 1<<48 + 7, math.MaxUint64 - 1} {
			t.Run(fmt.Sprintf("rows_%d_generation_%d", rows, generation), func(t *testing.T) {
				locator := locatorForTestV2(t)
				locator.ActorMappingGeneration = generation
				locator.ProgramRegistryBytes = actorprogram.HeaderBytesV1 + rows*actorprogram.RowBytesV1
				locator.LeafDirectoryBytes = 128 + rows*192
				page, err := locator.PageBytes()
				if err != nil {
					t.Fatal(err)
				}
				runLocatorNativeForTestV2(t, code, page, 0x800000, true)
			})
		}
	}
}

func TestRuntimeLocatorV2NativeRejectsPageMutations(t *testing.T) {
	code := locatorCodeForTestV2(t)
	page := locatorPageForTestV2(t)
	// Every page word is covered, including the unhashed zero tail.
	for offset := 0; offset < len(page); offset += 8 {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			bad := append([]byte(nil), page...)
			bad[offset] ^= 1
			runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
		})
	}
}

func TestRuntimeLocatorV2NativeAdjacentExtents(t *testing.T) {
	code := locatorCodeForTestV2(t)
	locator := locatorForTestV2(t)
	locator.TicketArenaBase = locator.ActorMappingBase + 3_670_016
	locator.ProviderDirectoryBase = locator.ProgramRegistryBase + locator.ProgramRegistryBytes
	locator.LeafDirectoryBase = locator.ProviderDirectoryBase + 1280
	locator.DispatchProofBase = locator.LeafDirectoryBase + locator.LeafDirectoryBytes
	locator.TargetNoteV3Base = locator.DispatchProofBase + 64
	page, err := locator.PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	runLocatorNativeForTestV2(t, code, page, 0x800000, true)
	for _, offset := range []int{336, 384, 432, 480} {
		bad := append([]byte(nil), page...)
		base := binary.LittleEndian.Uint64(bad[offset : offset+8])
		binary.LittleEndian.PutUint64(bad[offset:offset+8], base-64)
		rehashLocatorForTestV2(bad)
		runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
	}
}

func TestRuntimeLocatorV2NativeRejectsRehashedAuthority(t *testing.T) {
	code := locatorCodeForTestV2(t)
	page := locatorPageForTestV2(t)
	offsets := []int{
		0, 4, 8, 12, 16, 24, 32, 36, 40, 112, 120,
		160, 168, 176, 180, 184, 188, 288, 296, 336, 344,
		384, 392, 432, 440, 480, 488, 784, 831, 832, 4095,
	}
	for _, base := range []int{48, 80, 128, 192, 224, 256, 624, 656, 720, 752} {
		for word := 0; word < 4; word++ {
			offsets = append(offsets, base+word*8)
		}
	}
	for _, offset := range offsets {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			bad := append([]byte(nil), page...)
			bad[offset] ^= 1
			rehashLocatorForTestV2(bad)
			runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
		})
	}
	for _, offset := range []int{304, 352, 400, 448, 496, 528, 560, 592} {
		t.Run(fmt.Sprintf("zero_digest_%d", offset), func(t *testing.T) {
			bad := append([]byte(nil), page...)
			zeroLocatorBytesForTestV2(bad[offset : offset+32])
			rehashLocatorForTestV2(bad)
			runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
		})
	}
	bad := append([]byte(nil), page...)
	bad[80] ^= 1
	bad[656] ^= 1
	rehashLocatorForTestV2(bad)
	runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
}

func TestRuntimeLocatorV2NativeRejectsExtentsAndGenerations(t *testing.T) {
	code := locatorCodeForTestV2(t)
	page := locatorPageForTestV2(t)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{40, 0}, {40, math.MaxUint64}, {112, 2}, {120, 2},
		{296, 127}, {296, 128 + 4097*448}, {296, math.MaxUint64},
		{392, 128}, {392, math.MaxUint64},
	} {
		t.Run(fmt.Sprintf("field_%d_%d", field.offset, field.value), func(t *testing.T) {
			bad := append([]byte(nil), page...)
			binary.LittleEndian.PutUint64(bad[field.offset:field.offset+8], field.value)
			rehashLocatorForTestV2(bad)
			runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
		})
	}
	bases := []int{16, 160, 288, 336, 384, 432, 480}
	for index, left := range bases {
		for _, right := range bases[index+1:] {
			t.Run(fmt.Sprintf("overlap_%d_%d", left, right), func(t *testing.T) {
				bad := append([]byte(nil), page...)
				copy(bad[right:right+8], bad[left:left+8])
				rehashLocatorForTestV2(bad)
				runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
			})
		}
	}
	for _, offset := range bases {
		for _, base := range []uint64{0, math.MaxUint64 &^ 63} {
			t.Run(fmt.Sprintf("base_%d_%d", offset, base), func(t *testing.T) {
				bad := append([]byte(nil), page...)
				if base != 0 && (offset == 16 || offset == 160) {
					base = math.MaxUint64 &^ 4095
				}
				binary.LittleEndian.PutUint64(bad[offset:offset+8], base)
				rehashLocatorForTestV2(bad)
				runLocatorNativeForTestV2(t, code, bad, 0x800000, false)
			})
		}
	}
}

func TestRuntimeLocatorV2NativeRejectsInvalidPointerBeforeRead(t *testing.T) {
	code := locatorCodeForTestV2(t)
	page := locatorPageForTestV2(t)
	for _, pointer := range []uint64{0, 1, 0x800001, math.MaxUint64 &^ 4095} {
		t.Run(fmt.Sprint(pointer), func(t *testing.T) {
			runLocatorNativeForTestV2(t, code, page, pointer, false)
		})
	}
}

func TestRuntimeLocatorV2NativePayloadIsNotProvenance(t *testing.T) {
	code := locatorCodeForTestV2(t)
	page := locatorPageForTestV2(t)
	// Another nonzero registry digest is structurally valid. Neither parser
	// authenticates the named registry bytes or grants a permit.
	page[304] ^= 1
	rehashLocatorForTestV2(page)
	runLocatorNativeForTestV2(t, code, page, 0x800000, true)
}

func locatorCodeForTestV2(t *testing.T) []byte {
	t.Helper()
	code, err := BuildRuntimeLocatorCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildRuntimeLocatorCheckV2()
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("nondeterministic private helper: %v", err)
	}
	return code
}

func locatorForTestV2(t *testing.T) actorprogram.RuntimeLocatorV2 {
	t.Helper()
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		t.Fatal(err)
	}
	runtimeDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok {
		t.Fatal("missing Actor Runtime digest")
	}
	composite, err := hex.DecodeString(runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex)
	if err != nil {
		t.Fatal(err)
	}
	query := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	digest := sha256.Sum256([]byte("payload fixture; not linked runtime authority"))
	locator := actorprogram.RuntimeLocatorV2{
		ActorMappingBase:            0x10000000,
		ActorMappingGeneration:      1,
		IntegratedRuntimeDigest:     runtimeDigest,
		DirectoryControlGeneration:  1,
		ActorEntryControlGeneration: 1,
		TypedOwnerDirectoryLayoutDigest: runtimeabi.
			MemoryRuntimeTypedOwnerDirectoryLayoutDigest(),
		TicketArenaBase:               0x20000000,
		TicketLayoutDigest:            runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
		ActivationDescriptorDigest:    runtimeabi.ActivationDescriptorDigestBytesV1(),
		ExecutionKernelCombinedDigest: runtimeabi.ExecutionKernelCombinedDigestBytesV1(),
		ProgramRegistryBase:           0x30000000,
		ProgramRegistryBytes:          128 + 2*448,
		ProgramRegistryDigest:         digest,
		ProviderDirectoryBase:         0x40000000,
		ProviderDirectoryDigest:       digest,
		LeafDirectoryBase:             0x50000000,
		LeafDirectoryBytes:            128 + 2*192,
		LeafDirectoryDigest:           digest,
		DispatchProofBase:             0x60000000,
		DispatchProofDigest:           digest,
		TargetNoteV3Base:              0x70000000,
		TargetNoteV3Digest:            digest,
		ProviderBoundPlanV3Digest:     digest,
		CapabilityUnionDigest:         digest,
		CallShapeTableDigest:          digest,
		ActorEntryABIDigest:           authority.ActorEntryABIDigest,
		ActorRuntimeIntegratedDigest:  runtimeDigest,
		QueryContractDigest:           query.Digest,
		QueryPhysicalDigest:           query.PhysicalDigest,
	}
	copy(locator.CompositeLayoutDigest[:], composite)
	return locator
}

func locatorPageForTestV2(t *testing.T) []byte {
	t.Helper()
	page, err := locatorForTestV2(t).PageBytes()
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func rehashLocatorForTestV2(page []byte) {
	zeroLocatorBytesForTestV2(page[688:720])
	preimage := append([]byte(actorprogram.RuntimeLocatorContentDomainV2), page[:832]...)
	digest := sha256.Sum256(preimage)
	copy(page[688:720], digest[:])
}

func zeroLocatorBytesForTestV2(raw []byte) {
	for index := range raw {
		raw[index] = 0
	}
}

func runLocatorNativeForTestV2(
	t *testing.T, code, page []byte, pointer uint64, valid bool,
) {
	t.Helper()
	if pointer == 0x800000 {
		_, err := actorprogram.ParseRuntimeLocatorPageV2(page)
		if (err == nil) != valid {
			t.Fatalf("Go payload oracle disagrees with expected validity: %v", err)
		}
	}
	path := filepath.Join(t.TempDir(), "locator")
	if err := os.WriteFile(path, locatorProbeELFForTestV2(t, code, page, pointer), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native locator timed out: %v", ctx.Err())
	}
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	want := 1
	if valid {
		want = 0
	}
	if len(output) != 0 || status != want {
		t.Fatalf("native locator status %d, want %d; output %q", status, want, output)
	}
}

func locatorProbeELFForTestV2(
	t *testing.T, helper, page []byte, pointer uint64,
) []byte {
	t.Helper()
	e := &nativeEmitterV2{}
	e.mov(3, regSP) // RBX records caller RSP.
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x1928374655aa0000+uint64(reg))
	}
	e.imm64(regDI, pointer)
	e.branch("helper", 0xe8)
	e.register(0x89, false, regDI, regAX) // zero-extend returned status
	e.mov(regDX, regAX)
	e.emit(0x48, 0xc1, 0xea, 0x20) // shr rdx,32
	e.register(0x85, true, regDX, regDX)
	e.branch("abi_failure", 0x0f, 0x85)
	e.cmp(regSP, 3)
	e.branch("abi_failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(regAX, 0x1928374655aa0000+uint64(reg))
		e.cmp(reg, regAX)
		e.branch("abi_failure", 0x0f, 0x85)
	}
	e.emit(0x9c, 0x58) // pushfq; pop rax
	e.arithmetic(4, regAX, 1<<10)
	e.branch("abi_failure", 0x0f, 0x85)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("abi_failure")
	e.imm32(regDI, 99)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("helper")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	return nativePayloadELFForTestV2(code, page, 0x800000)
}
