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

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	startupFixtureRootV2      = uint64(0x20000000)
	startupFixtureActorV2     = uint64(0x30000000)
	startupFixtureTicketV2    = uint64(0x40000000)
	startupFixtureLocatorV2   = uint64(0x50000000)
	startupFixtureProfileV2   = uint64(0x51000000)
	startupFixtureAuthorityV2 = uint64(0x52000000)
)

type startupFixtureV2 struct {
	worker                                                   workerFixtureV2
	root, actor, ticket, locator, profile, authority         []byte
	rootAddress, actorAddress, ticketAddress, locatorAddress uint64
	profileAddress, authorityAddress                         uint64
}

func newStartupFixtureV2(t *testing.T) startupFixtureV2 {
	t.Helper()
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1)
	if !ok {
		t.Fatal("missing actual Actor typed-owner descriptor")
	}
	f := startupFixtureV2{
		worker: newWorkerFixtureV2(1),
		root:   make([]byte, 16384), actor: make([]byte, 3_670_016),
		ticket: make([]byte, 1_572_864), locator: make([]byte, 4096),
		profile: make([]byte, 256), authority: make([]byte, 4096),
		rootAddress: startupFixtureRootV2, actorAddress: startupFixtureActorV2,
		ticketAddress: startupFixtureTicketV2, locatorAddress: startupFixtureLocatorV2,
		profileAddress:   startupFixtureProfileV2,
		authorityAddress: startupFixtureAuthorityV2,
	}
	put64 := func(raw []byte, at int, value uint64) {
		binary.LittleEndian.PutUint64(raw[at:at+8], value)
	}
	put32 := func(raw []byte, at int, value uint32) {
		binary.LittleEndian.PutUint32(raw[at:at+4], value)
	}
	put64(f.profile, 0, 256<<32|1)
	put64(f.profile, 8, 2)
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{16, startupDigestHexV2(runtimeabi.MemoryRuntimeV2LifecycleBindingDigestHex)},
		{48, runtimeabi.MemoryRuntimeV2FullProviderDigest()},
		{80, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1()},
		{112, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
		{176, startupDigestHexV2(tobj.ObjectContractRegistrySchemaDigestV1)},
		{216, startupDigestHexV2(runtimeabi.MemoryRuntimeV2StatusABIDigestHex)},
	} {
		copy(f.profile[field.offset:field.offset+32], field.digest[:])
	}
	union := sha256.Sum256([]byte("startup capability-union test identity"))
	copy(f.profile[144:176], union[:])
	// This synthetic fixture models a future Actor publisher. The linker
	// maps Actor bound bit 0 to external-present bit 1. Its current producer
	// publishes 0x0e/0x1c, not this required 0x0f/0x1e pair.
	put32(f.profile, 208, startupBoundMaskV2)
	put32(f.profile, 212, startupExternalMaskV2)
	profileDigest := sha256.Sum256(f.profile)
	put64(f.root, 0, 16384<<32|2)
	put64(f.root, 8, 2|0x29<<32)
	put64(f.root, 16, runtimeabi.MemoryProcessRootDomainHandleV2)
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{24, runtimeabi.MemoryRuntimeV2FullProviderDigest()},
		{56, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1()},
		{88, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
	} {
		copy(f.root[field.offset:field.offset+32], field.digest[:])
	}
	put64(f.root, 120, 1)
	put64(f.root, 12016, f.authorityAddress)
	put64(f.root, 12024, 192<<32|256)
	copy(f.root[12152:12184], profileDigest[:])
	put64(f.root, 12184, startupBoundMaskV2)
	put64(f.root, 12192, startupExternalMaskV2)
	put64(f.root, 12208, 1)
	directory := f.root[12288:12992]
	put64(directory, 0, 704<<32|2)
	put64(directory, 8, 1<<32|1)
	put64(directory, 16, 96<<32|6)
	put64(directory, 24, startupBoundMaskV2)
	entry := directory[128:224]
	put64(entry, 0, 1<<32|2)
	put64(entry, 8, uint64(shape.OwnerKindMask)<<32|uint64(shape.ResolverClass))
	put64(entry, 16, f.actorAddress)
	put64(entry, 24, 7)
	put64(entry, 32, uint64(shape.RowBytes)<<32|uint64(shape.ArenaBytes))
	put64(entry, 40, uint64(shape.StateOffset)<<32|uint64(shape.RowCount))
	put64(entry, 48, uint64(shape.DomainOffset)<<32|uint64(shape.GenerationOffset))
	put64(entry, 56, uint64(shape.ResolverProfile)<<32|uint64(shape.AuthorityOffset))
	copy(entry[64:96], shape.LayoutDigest[:])
	put64(f.authority, 0, 1<<16|3)
	put64(f.authority, 8, f.authorityAddress+256)
	put64(f.authority, 16, 192)
	put32(f.authority, 24, 2)
	put64(f.authority, 32, 1)
	put64(f.authority, 40, 1)
	return f
}

func TestStartupAuthorityV2NativeFutureBindingTuple(t *testing.T) {
	code, err := BuildStartupAuthorityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildStartupAuthorityCheckV2()
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("unstable authority helper: %v", err)
	}
	if len(code) > 65536 {
		t.Fatalf("owned helper is %d bytes", len(code))
	}
	t.Logf("startup authority owned bytes: %d", len(code))
	for _, generation := range []uint64{1, 7, 1<<32 + 7, 1<<48 + 7,
		^uint64(0) - 1} {
		t.Run(fmt.Sprint(generation), func(t *testing.T) {
			fixture := newStartupFixtureV2(t)
			binary.LittleEndian.PutUint64(fixture.root[12440:12448], generation)
			runStartupFixtureV2(t, code, fixture, true)
		})
	}
}

func TestStartupAuthorityV2RejectsCurrentProducerTransition(t *testing.T) {
	code, err := BuildStartupAuthorityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	// The linker KernelCombined record publishes bound 0x0e and external
	// 0x1c. The trusted root-configuration step mirrors those two u64 masks;
	// Memory binds REQUEST, ISLAND and RUNTIME only, leaving Actor entry 0
	// EMPTY. Actor addition requires the producer-derived 0x0f/0x1e pair.
	// Each missing stage must independently reject before admission.
	for _, test := range []struct {
		name   string
		mutate func(*startupFixtureV2)
	}{
		{"current_linker_root_directory_actor_absent", func(f *startupFixtureV2) {
			setStartupFixtureProfileMasksV2(f, 0x0e, 0x1c)
			binary.LittleEndian.PutUint64(f.root[12184:12192], 0x0e)
			binary.LittleEndian.PutUint64(f.root[12312:12320], 0x0e)
			clearStartupFixtureActorEntryV2(f)
		}},
		{"linker_actor_ready_root_stale", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12184:12192], 0x0e)
			binary.LittleEndian.PutUint64(f.root[12192:12200], 0x1c)
			binary.LittleEndian.PutUint64(f.root[12312:12320], 0x0e)
			clearStartupFixtureActorEntryV2(f)
		}},
		{"linker_actor_bound_external_stale", func(f *startupFixtureV2) {
			setStartupFixtureProfileMasksV2(f, startupBoundMaskV2, 0x1c)
			binary.LittleEndian.PutUint64(f.root[12192:12200], 0x1c)
		}},
		{"root_actor_ready_directory_stale", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12312:12320], 0x0e)
			clearStartupFixtureActorEntryV2(f)
		}},
		{"root_external_mask_stale", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12192:12200], 0x1c)
		}},
		{"directory_actor_ready_entry_empty", func(f *startupFixtureV2) {
			clearStartupFixtureActorEntryV2(f)
		}},
		{"root_bound_mask_high32", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12184:12192], 1<<32|0x0f)
		}},
		{"root_external_mask_high32", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12192:12200], 1<<32|startupExternalMaskV2)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newStartupFixtureV2(t)
			test.mutate(&fixture)
			runStartupFixtureV2(t, code, fixture, false)
		})
	}
}

func TestStartupAuthorityV2ClearsDirtyDF(t *testing.T) {
	code, err := BuildStartupAuthorityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	runStartupFixtureV2(t, code, newStartupFixtureV2(t), true, true)
	fixture := newStartupFixtureV2(t)
	fixture.root[120] = 2
	runStartupFixtureV2(t, code, fixture, false, true)
}

func setStartupFixtureProfileMasksV2(f *startupFixtureV2, bound, external uint32) {
	binary.LittleEndian.PutUint32(f.profile[208:212], bound)
	binary.LittleEndian.PutUint32(f.profile[212:216], external)
	digest := sha256.Sum256(f.profile)
	copy(f.root[12152:12184], digest[:])
}

func clearStartupFixtureActorEntryV2(f *startupFixtureV2) {
	for at := 12416; at < 12512; at++ {
		f.root[at] = 0
	}
	binary.LittleEndian.PutUint64(f.root[12416:12424], 1<<32)
}

func TestStartupAuthorityV2NativeRejectsSubstitution(t *testing.T) {
	code, err := BuildStartupAuthorityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*startupFixtureV2)
	}{
		{"helper_CPU_is_not_coordinator", func(f *startupFixtureV2) {
			f.worker = newWorkerFixtureV2(2)
		}},
		{"root_generation", func(f *startupFixtureV2) { f.root[120] = 2 }},
		{"root_authority_not_ready", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint32(f.root[12:16], 0x21)
		}},
		{"root_provider", func(f *startupFixtureV2) { f.root[24] ^= 1 }},
		{"root_profile_digest", func(f *startupFixtureV2) { f.root[12152] ^= 1 }},
		{"profile_lifecycle", func(f *startupFixtureV2) { f.profile[16] ^= 1 }},
		{"profile_union", func(f *startupFixtureV2) { f.profile[144] ^= 1 }},
		{"authority_control", func(f *startupFixtureV2) { f.authority[0] = 4 }},
		{"authority_profile", func(f *startupFixtureV2) { f.authority[24] = 1 }},
		{"authority_storage", func(f *startupFixtureV2) { f.authority[8] ^= 1 }},
		{"wrong_actor_mapping", func(f *startupFixtureV2) { f.root[12432] ^= 1 }},
		{"wrong_actor_generation", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12440:12448], 0)
		}},
		{"terminal_actor_generation", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12440:12448], ^uint64(0))
		}},
		{"overflow_actor_mapping", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12432:12440], ^uint64(0)&^4095)
		}},
		{"wrong_actor_shape", func(f *startupFixtureV2) { f.root[12448] ^= 1 }},
		{"missing_actor_class", func(f *startupFixtureV2) { f.root[12312] = 8 }},
		{"nonvirgin_locator", func(f *startupFixtureV2) { f.locator[4095] = 1 }},
		{"overlap_ticket", func(f *startupFixtureV2) {
			f.ticketAddress = f.actorAddress
		}},
		{"root_null_before_read", func(f *startupFixtureV2) { f.rootAddress = 0 }},
		{"root_unaligned_before_read", func(f *startupFixtureV2) { f.rootAddress = 1 }},
		{"root_overflow_before_read", func(f *startupFixtureV2) {
			f.rootAddress = ^uint64(0) &^ 4095
		}},
		{"profile_null_before_read", func(f *startupFixtureV2) { f.profileAddress = 0 }},
		{"locator_overflow_before_read", func(f *startupFixtureV2) {
			f.locatorAddress = ^uint64(0) &^ 4095
		}},
		{"ticket_overflow_before_read", func(f *startupFixtureV2) {
			f.ticketAddress = ^uint64(0) &^ 4095
		}},
		{"authority_overflow_before_read", func(f *startupFixtureV2) {
			binary.LittleEndian.PutUint64(f.root[12016:12024], ^uint64(0)&^63)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newStartupFixtureV2(t)
			test.mutate(&fixture)
			runStartupFixtureV2(t, code, fixture, false)
		})
	}
}

func TestStartupAuthorityV2RequiresProfileOrigin(t *testing.T) {
	code, err := BuildStartupAuthorityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	fixture := newStartupFixtureV2(t)
	fixture.profile[144] ^= 1
	digest := sha256.Sum256(fixture.profile)
	copy(fixture.root[12152:12184], digest[:])
	// Coherent bytes can pass. The RTM profile and union origins must come
	// from the authenticated linker edge, not these payload comparisons.
	runStartupFixtureV2(t, code, fixture, true)
}

func runStartupFixtureV2(
	t *testing.T, helper []byte, fixture startupFixtureV2, valid bool,
	dirtyDF ...bool,
) {
	t.Helper()
	e := &nativeEmitterV2{}
	e.imm32(regAX, 158)
	e.imm32(regDI, 0x1002) // isolated test child, never the caller process
	e.imm64(regSI, fixture.worker.fs)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.imm32(regAX, 39)
	e.emit(0x0f, 0x05)
	e.imm64(regR8, startupFixtureRootV2)
	e.memory(0x89, false, regAX, regR8, 12200)
	e.imm64(regR8, startupFixtureAuthorityV2)
	e.memory(0x89, false, regAX, regR8, 28)
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x6374000011000000+uint64(reg))
	}
	e.imm64(workerRegisterV2, fixture.worker.r15)
	e.imm64(regDI, fixture.rootAddress)
	e.imm64(regSI, fixture.ticketAddress)
	e.imm64(regDX, fixture.locatorAddress)
	e.imm64(regCX, fixture.profileAddress)
	if len(dirtyDF) != 0 && dirtyDF[0] {
		e.emit(0xfd)
	} // std in child
	e.branch("startup", 0xe8)
	e.mov(regDI, regAX)
	if valid {
		e.imm64(regAX, fixture.actorAddress)
		e.cmp(regDX, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
		e.imm64(regAX, binary.LittleEndian.Uint64(fixture.root[12440:12448]))
		e.cmp(regR8, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
	} else {
		e.register(0x85, true, regDX, regDX)
		e.branch("probe_failure", 0x0f, 0x85)
		e.register(0x85, true, regR8, regR8)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	if len(dirtyDF) != 0 && dirtyDF[0] {
		e.emit(0x9c, 0x58) // pushfq; pop rax
		e.arithmetic(4, regAX, 1<<10)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	e.cmp(regSP, 3)
	e.branch("probe_failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(regAX, 0x6374000011000000+uint64(reg))
		e.cmp(reg, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	e.imm64(regAX, fixture.worker.r15)
	e.cmp(workerRegisterV2, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("probe_failure")
	e.imm32(regDI, 99)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("startup")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{workerFixtureTLSV2, fixture.worker.tls},
		{workerFixtureGlobalV2, fixture.worker.global},
		{workerFixtureGlobalV2 + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
			fixture.worker.rows},
		{startupFixtureRootV2, fixture.root},
		{startupFixtureActorV2, fixture.actor},
		{startupFixtureTicketV2, fixture.ticket},
		{startupFixtureLocatorV2, fixture.locator},
		{startupFixtureProfileV2, fixture.profile},
		{startupFixtureAuthorityV2, fixture.authority},
	})
	// Only the test's root and lifecycle-authority mappings need a late TID.
	for _, index := range []int{4, 9} {
		binary.LittleEndian.PutUint32(image[64+index*56+4:], 6)
	}
	path := filepath.Join(t.TempDir(), "startup-authority")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("startup authority timeout: %v", ctx.Err())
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
		t.Fatalf("startup authority status %d, want %d; output %q", status, want, output)
	}
}

func TestStartupAuthorityV2UsesActualProducerContracts(t *testing.T) {
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1)
	if !ok || shape.ArenaBytes != 3_670_016 || shape.RowBytes != 896 ||
		shape.RowCount != 4096 || shape.DomainOffset != 464 ||
		shape.AuthorityOffset != 472 {
		t.Fatalf("Actor producer geometry changed: %+v", shape)
	}
	if runtimeabi.MaximumTicketsV1*runtimeabi.KernelTicketSlotBytesV1 != 1_572_864 {
		t.Fatal("Kernel ticket geometry changed")
	}
	if runtimeabi.ExecutionKernelLayoutDigestBytesV1() == ([32]byte{}) {
		t.Fatal("Kernel layout identity missing")
	}
}
