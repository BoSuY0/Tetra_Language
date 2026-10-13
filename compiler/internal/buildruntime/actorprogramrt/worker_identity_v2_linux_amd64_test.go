//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/runtimeabi"
)

const workerFixtureTLSV2 = uint64(0x800000)
const workerFixtureGlobalV2 = uint64(0x10000000)

type workerFixtureV2 struct {
	tls, global, rows []byte
	physical          uint64
	fs, r15           uint64
}

func newWorkerFixtureV2(physical uint64) workerFixtureV2 {
	fixture := workerFixtureV2{
		tls:      bytes.Repeat([]byte{0xa5}, 512),
		global:   make([]byte, runtimeabi.KernelRuntimeGlobalHeaderBytesV1),
		rows:     make([]byte, 2*runtimeabi.MaximumCPUWorkersV1*192),
		physical: physical,
		fs:       workerFixtureTLSV2,
		r15: workerFixtureGlobalV2 +
			runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1 + (physical-1)*192,
	}
	put := func(raw []byte, at int, value uint64) {
		binary.LittleEndian.PutUint64(raw[at:at+8], value)
	}
	put(fixture.global, 0, 2)
	put(fixture.global, 8, runtimeabi.MaximumCPUWorkersV1)
	binding := fixture.binding()
	local := fixture.local()
	kind := uint64(runtimeabi.WorkerKindHelperCPUV1)
	if physical == 1 {
		kind = uint64(runtimeabi.WorkerKindMainCPUV1)
	}
	bindingAddress := fixture.r15 - runtimeabi.KernelRuntimeGlobalWorkerBindingArenaBytesV1
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, 192<<32 | 1}, {8, kind<<32 | 4}, {24, physical}, {32, physical},
		{40, fixture.fs}, {48, fixture.fs + 64}, {56, fixture.r15},
		{64, runtimeabi.MemoryProcessRootDomainHandleV2}, {72, 1},
		{176, physical<<32 | 1},
	} {
		put(binding, field.at, field.value)
	}
	for _, digest := range []struct {
		at    int
		value [32]byte
	}{
		{80, runtimeabi.MemoryRuntimeV2FullProviderDigest()},
		{112, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1()},
		{144, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
	} {
		copy(binding[digest.at:digest.at+32], digest.value[:])
	}
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, fixture.r15}, {8, workerFixtureGlobalV2}, {16, bindingAddress},
		{24, physical}, {56, fixture.fs + 64}, {64, 1}, {80, 192},
		{88, runtimeabi.MemoryProcessRootDomainHandleV2},
	} {
		put(local, field.at, field.value)
	}
	binary.LittleEndian.PutUint32(local[76:80], 1)
	put(fixture.tls, 0, fixture.fs)
	put(fixture.tls, 8, fixture.fs+64)
	put(fixture.tls, 16, physical)
	put(fixture.tls, 32, fixture.r15)
	// FS24,40,48,56 and the private tail stay poisoned. This fixture checks
	// only the public Kernel identity. It is not an attached Memory worker.
	return fixture
}

func (f workerFixtureV2) binding() []byte {
	offset := int(f.physical-1) * 192
	return f.rows[offset : offset+192]
}

func (f workerFixtureV2) local() []byte {
	offset := runtimeabi.KernelRuntimeGlobalWorkerBindingArenaBytesV1 +
		int(f.physical-1)*192
	return f.rows[offset : offset+192]
}

func TestWorkerIdentityV2NativeAcceptsPublishedTuple(t *testing.T) {
	code, err := BuildWorkerIdentityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildWorkerIdentityCheckV2()
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("worker helper is not deterministic: %v", err)
	}
	for _, physical := range []uint64{1, 2, 32, 64} {
		for _, maintenance := range []uint32{0, 2} {
			t.Run(fmt.Sprintf("worker_%d_flags_%d", physical, maintenance), func(t *testing.T) {
				fixture := newWorkerFixtureV2(physical)
				binary.LittleEndian.PutUint32(fixture.local()[72:76], maintenance)
				binary.LittleEndian.PutUint64(fixture.local()[64:72], 1<<32+7)
				runWorkerFixtureV2(t, code, fixture, true)
			})
		}
	}
}

func TestWorkerIdentityV2NativeRejectsSubstitutions(t *testing.T) {
	code, err := BuildWorkerIdentityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	type mutation struct {
		target string
		offset int
		width  int
		value  uint64
	}
	mutations := []mutation{
		{"r15", 0, 0, 0}, {"r15", 0, 0, 1},
		{"r15", 0, 0, math.MaxUint64 &^ 63},
		{"fs", 0, 0, 0}, {"fs", 0, 0, workerFixtureTLSV2 + 1},
		{"tls", 0, 8, workerFixtureTLSV2 + 512},
		{"tls", 8, 8, 0}, {"tls", 16, 8, 65}, {"tls", 32, 8, 0},
		{"binding", 0, 4, 2}, {"binding", 4, 4, 191},
		{"binding", 8, 4, 3}, {"binding", 12, 4, 0},
		{"binding", 16, 8, 1}, {"binding", 24, 8, 65},
		{"binding", 32, 8, 1<<32 + 1}, {"binding", 40, 8, 0},
		{"binding", 48, 8, 0}, {"binding", 56, 8, 0},
		{"binding", 64, 8, 0}, {"binding", 72, 8, 0},
		{"binding", 176, 8, 0}, {"binding", 184, 8, 1},
		{"local", 0, 8, 0}, {"local", 8, 8, workerFixtureGlobalV2 + 64},
		{"local", 16, 8, 0}, {"local", 24, 8, 0}, {"local", 24, 8, 65},
		{"local", 24, 8, 1<<32 + 1}, {"local", 56, 8, 0},
		{"local", 64, 8, 0}, {"local", 64, 8, math.MaxUint64},
		{"local", 72, 4, 1}, {"local", 72, 4, 4}, {"local", 72, 4, 8},
		{"local", 76, 4, 2}, {"local", 80, 4, 191}, {"local", 84, 4, 1},
		{"local", 88, 8, 0}, {"local", 132, 4, 1},
		{"global", 0, 4, 1}, {"global", 0, 4, 3},
		{"global", 8, 4, 0}, {"global", 8, 4, 65},
	}
	for _, base := range []int{80, 112, 144} {
		for word := 0; word < 4; word++ {
			mutations = append(mutations, mutation{"binding", base + word*8, 8, 0})
		}
	}
	for _, physical := range []uint64{1, 64} {
		for _, mutate := range mutations {
			name := fmt.Sprintf("worker_%d_%s_%d_%d", physical,
				mutate.target, mutate.offset, mutate.value)
			t.Run(name, func(t *testing.T) {
				fixture := newWorkerFixtureV2(physical)
				var raw []byte
				switch mutate.target {
				case "r15":
					fixture.r15 = mutate.value
				case "fs":
					fixture.fs = mutate.value
				case "tls":
					raw = fixture.tls
				case "binding":
					raw = fixture.binding()
				case "local":
					raw = fixture.local()
				case "global":
					raw = fixture.global
				}
				if mutate.width == 8 {
					old := binary.LittleEndian.Uint64(raw[mutate.offset : mutate.offset+8])
					if old == mutate.value {
						t.Fatal("mutation does not change the fixture")
					}
					binary.LittleEndian.PutUint64(raw[mutate.offset:mutate.offset+8], mutate.value)
				} else if mutate.width == 4 {
					old := binary.LittleEndian.Uint32(raw[mutate.offset : mutate.offset+4])
					if old == uint32(mutate.value) {
						t.Fatal("mutation does not change the fixture")
					}
					binary.LittleEndian.PutUint32(raw[mutate.offset:mutate.offset+4], uint32(mutate.value))
				}
				runWorkerFixtureV2(t, code, fixture, false)
			})
		}
	}
}

func TestWorkerIdentityV2NativeChecksActualFSAndRowGeometry(t *testing.T) {
	code, err := BuildWorkerIdentityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, physical := range []uint64{1, 64} {
		t.Run(fmt.Sprintf("forged_FS_self_and_binding_%d", physical), func(t *testing.T) {
			fixture := newWorkerFixtureV2(physical)
			fake := workerFixtureTLSV2 + 512
			binary.LittleEndian.PutUint64(fixture.tls[0:8], fake)
			binary.LittleEndian.PutUint64(fixture.binding()[40:48], fake)
			runWorkerFixtureV2(t, code, fixture, false)
		})
		t.Run(fmt.Sprintf("aliased_binding_%d", physical), func(t *testing.T) {
			fixture := newWorkerFixtureV2(physical)
			binding := fixture.r15 - runtimeabi.KernelRuntimeGlobalWorkerBindingArenaBytesV1
			binary.LittleEndian.PutUint64(fixture.local()[16:24], binding+64)
			runWorkerFixtureV2(t, code, fixture, false)
		})
		t.Run(fmt.Sprintf("wrong_kind_%d", physical), func(t *testing.T) {
			fixture := newWorkerFixtureV2(physical)
			kind := uint32(1)
			if physical == 1 {
				kind = 2
			}
			binary.LittleEndian.PutUint32(fixture.binding()[12:16], kind)
			runWorkerFixtureV2(t, code, fixture, false)
		})
	}
	fixture := newWorkerFixtureV2(64)
	binary.LittleEndian.PutUint32(fixture.global[8:12], 63)
	runWorkerFixtureV2(t, code, fixture, false)
}

func runWorkerFixtureV2(t *testing.T, helper []byte, fixture workerFixtureV2, valid bool) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.imm32(regAX, 158)
	e.imm32(regDI, 0x1002) // fixture ARCH_SET_FS in this isolated child only
	e.imm64(regSI, fixture.fs)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x1234567811000000+uint64(reg))
	}
	e.imm64(workerRegisterV2, fixture.r15)
	e.branch("worker", 0xe8)
	e.register(0x89, false, regDI, regAX)
	e.mov(regDX, regAX)
	e.emit(0x48, 0xc1, 0xea, 0x20)
	e.register(0x85, true, regDX, regDX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.cmp(regSP, 3)
	e.branch("probe_failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(regAX, 0x1234567811000000+uint64(reg))
		e.cmp(reg, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	e.imm64(regAX, fixture.r15)
	e.cmp(workerRegisterV2, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.emit(0x9c, 0x58)
	e.arithmetic(4, regAX, 1<<10)
	e.branch("probe_failure", 0x0f, 0x85)
	e.mov(12, regDI) // retain helper status after checking R12 preservation
	e.arithmetic(5, regSP, 16)
	e.imm32(regAX, 158)
	e.imm32(regDI, 0x1003)
	e.mov(regSI, regSP)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.load(regAX, regSP, 0)
	e.imm64(regDX, fixture.fs)
	e.cmp(regAX, regDX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.arithmetic(0, regSP, 16)
	e.mov(regDI, 12)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("probe_failure")
	e.imm32(regDI, 99)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("worker")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{workerFixtureTLSV2, fixture.tls},
		{workerFixtureGlobalV2, fixture.global},
		{workerFixtureGlobalV2 + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
			fixture.rows},
	})
	path := filepath.Join(t.TempDir(), "worker")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("worker identity probe timed out: %v", ctx.Err())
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
	if status != want || len(output) != 0 {
		t.Fatalf("worker identity status %d, want %d; output %q", status, want, output)
	}
}
