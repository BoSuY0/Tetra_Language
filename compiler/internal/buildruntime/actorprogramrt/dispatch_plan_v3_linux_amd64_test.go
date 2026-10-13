//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
)

const dispatchProbeBaseV3 = uint64(0x800000)
const dispatchProbeProviderV3 = uint64(0xa00000)
const dispatchProbeRegistryV3 = uint64(0x20000000)
const dispatchProbeMessageV3 = uint64(0x30000000)
const dispatchProbeSlotV3 = uint64(0x1234567800)

func TestDispatchPlanV3NativeMixedKinds(t *testing.T) {
	raw := mixedProgramRegistryForTestV2(t)
	registry, err := actorprogram.ParseActorTaskProgramRegistryV1(raw)
	if err != nil {
		t.Fatal(err)
	}
	plan, code, provider, message := nativeDispatchFixtureV3(t, registry)
	for _, row := range registry.Rows {
		for _, kind := range []actorprogram.EntryKindV1{1, 2} {
			t.Run(fmt.Sprintf("kind%d_id%x", kind, row.EntryID), func(t *testing.T) {
				runDispatchProbeV3(t, plan, code, provider, message, raw,
					kind, row.EntryID, kind == row.Kind)
			})
		}
	}
}

func TestDispatchPlanV3NativeTypedLeavesAndFatal(t *testing.T) {
	for _, count := range []int{0, 1, 3, 4096} {
		for _, kind := range []actorprogram.EntryKindV1{1, 2} {
			raw := programRegistryForTestV2(t, kind, count)
			registry, err := actorprogram.ParseActorTaskProgramRegistryV1(raw)
			if err != nil {
				t.Fatal(err)
			}
			plan, code, provider, message := nativeDispatchFixtureV3(t, registry)
			ids := []uint32{0, 0x2000, ^uint32(0)}
			if count > 0 {
				ids = append(ids, 0x1000, uint32(0x1000+count/2), uint32(0x1000+count-1))
			}
			for _, id := range ids {
				for _, dispatchKind := range []actorprogram.EntryKindV1{1, 2} {
					name := fmt.Sprintf("kind%d_count%d_dispatch%d_id%x", kind, count, dispatchKind, id)
					t.Run(name, func(t *testing.T) {
						valid := id >= 0x1000 && id < uint32(0x1000+count) && kind == dispatchKind
						runDispatchProbeV3(t, plan, code, provider, message, raw, dispatchKind, id, valid)
					})
				}
			}
		}
	}
}

func nativeDispatchFixtureV3(t *testing.T, registry actorprogram.RegistryV1) (
	actorprogram.DispatchPlanV3, []byte, []byte, []byte,
) {
	t.Helper()
	sectionBytes := actorprogram.DispatchSectionBytesV2(
		registry.Header.ActorRowCount, registry.Header.TaskRowCount)
	leafBase := dispatchProbeBaseV3 + uint64(sectionBytes)
	leaves := make([]actorprogram.LeafCodeV2, len(registry.Rows))
	for i, row := range registry.Rows {
		code := []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0, 0xb8, 0, 0, 0, 0, 0xc3}
		rel, err := actorprogram.DirectRel32V2(leafBase+uint64(i*16+7),
			dispatchProbeRegistryV3+uint64(128+i*448))
		if err != nil {
			t.Fatal(err)
		}
		binary.LittleEndian.PutUint32(code[3:7], uint32(rel))
		if row.Kind == actorprogram.EntryKindActorV1 {
			binary.LittleEndian.PutUint32(code[8:12], row.EntryID)
		}
		leaves[i] = actorprogram.LeafCodeV2{EntryID: row.EntryID, Code: code,
			RelocationManifestDigest: sha256.Sum256([]byte("test-only leaf relocation provenance")),
		}
	}
	ld, err := actorprogram.BuildLeafDirectoryV2(registry, leafBase, dispatchProbeRegistryV3, leaves)
	if err != nil {
		t.Fatal(err)
	}
	providers := make([]actorprogram.ProviderCodeV2, 6)
	digest := sha256.Sum256([]byte("test-only provider provenance"))
	for i := range providers {
		providers[i] = actorprogram.ProviderCodeV2{
			Role: actorprogram.ProviderRoleV2(i + 1), Code: []byte{0x31, 0xc0, 0xc3},
			SymbolIdentityDigest: digest, PreInjectionUnitDigest: digest, EdgeManifestDigest: digest,
		}
	}
	// Only the exact fatal body executes from this provider fixture. Other roles
	// are placeholders: this is a dispatch-byte test, not startup or link trust.
	fatal, err := BuildFatalV2(dispatchProbeProviderV3+64, dispatchProbeMessageV3)
	if err != nil {
		t.Fatal(err)
	}
	providers[4].Code = fatal.Code
	pd, err := actorprogram.BuildProviderDirectoryV2(providers)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := actorprogram.BuildDispatchPlanV3(registry, actorprogram.DispatchBindingV3{
		DispatchSectionAddress: dispatchProbeBaseV3, RegistryAddress: dispatchProbeRegistryV3,
		ProviderSectionAddress: dispatchProbeProviderV3,
		ProviderDirectoryBytes: pd.Bytes, ProviderSectionBytes: pd.Code,
		LeafSectionAddress: leafBase, LeafDirectoryBytes: ld.Bytes, LeafSectionBytes: ld.Code,
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan, append(append([]byte(nil), plan.Code...), ld.Code...), pd.Code, fatal.Message
}

func runDispatchProbeV3(
	t *testing.T, plan actorprogram.DispatchPlanV3, dispatch, provider, message, registry []byte,
	kind actorprogram.EntryKindV1, id uint32, valid bool,
) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(reg, 0x8877665544330000+uint64(reg))
	}
	e.imm32(regDI, id)
	e.imm64(10, dispatchProbeSlotV3)
	rowAddress := dispatchProbeRegistryV3
	if valid {
		rowAddress += 128 + uint64(id-0x1000)*448
	}
	e.imm64(11, rowAddress)
	slice := plan.ActorSlice
	if kind == actorprogram.EntryKindTaskV1 {
		slice = plan.TaskSlice
	}
	e.emit(0xe8)
	next := uint64(0x401000 + len(e.code) + 4)
	delta, err := actorprogram.DirectRel32V2(next, dispatchProbeBaseV3+uint64(slice.StartOffset))
	if err != nil {
		t.Fatal(err)
	}
	e.u32(uint32(delta))
	if !valid {
		e.branch("failure", 0xe9)
	}
	want := uint64(0)
	if kind == actorprogram.EntryKindActorV1 {
		want = uint64(id)
	}
	for _, output := range []struct {
		reg   int
		value uint64
	}{
		{regAX, want}, {10, dispatchProbeSlotV3}, {11, rowAddress},
	} {
		e.imm64(regCX, output.value)
		e.cmp(output.reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.cmp(regSP, 3)
	e.branch("failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14, 15} {
		e.imm64(regCX, 0x8877665544330000+uint64(reg))
		e.cmp(reg, regCX)
		e.branch("failure", 0x0f, 0x85)
	}
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{dispatchProbeBaseV3, dispatch}, {dispatchProbeProviderV3, provider},
		{dispatchProbeRegistryV3, registry}, {dispatchProbeMessageV3, message},
	})
	for _, index := range []int{1, 2} {
		binary.LittleEndian.PutUint32(image[64+index*56+4:], 5) // R-X Code, never writable
	}
	path := filepath.Join(t.TempDir(), "dispatch-v3")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path).CombinedOutput()
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	wantStatus, wantOutput := 0, []byte(nil)
	if !valid {
		wantStatus, wantOutput = 70, message
	}
	if ctx.Err() != nil || status != wantStatus || !bytes.Equal(out, wantOutput) {
		t.Fatalf("dispatch valid=%v status%d want%d timeout=%v output=%q",
			valid, status, wantStatus, ctx.Err(), out)
	}
}
