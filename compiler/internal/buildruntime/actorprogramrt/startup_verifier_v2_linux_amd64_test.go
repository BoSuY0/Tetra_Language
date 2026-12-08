//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	// The verifier loads the five capabilities through RIP-relative LEAs, like
	// the manifest-bound capability sites it stands in for, so the fixture
	// mappings at 0x20000000..0xc0000000 must all be within signed rel32 of the
	// code. 0x400000 cannot reach 0xc0000000, so this image loads its code at
	// 0x58000000, where every capability and the fatal message are in range.
	startupVerifierImageBaseV2 = uint64(0x58000000)
	startupVerifierCodeBaseV2  = startupVerifierImageBaseV2 + 0x1000
	startupVerifierMessageV2   = uint64(0x58100000)
	startupVerifierNameV2      = uint64(0x58101000)
	// The second shared alias view is installed with MAP_FIXED at an absolute
	// address, so it need not be rel32-reachable.
	startupVerifierAliasLocatorV2 = uint64(0xc8000000)
)

// nativeVerifierELFForTestV2 mirrors nativeSegmentsELFForTestV2 but loads the
// RX code at a configurable base, so the verifier's capability LEAs reach the
// high fixture mappings that a 0x400000 image cannot.
func nativeVerifierELFForTestV2(
	code []byte, base uint64, payloads []nativePayloadForTestV2,
) []byte {
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags  uint32
		offset uint64
		base   uint64
		bytes  uint64
	}
	segments := []segment{{5, 0, base, uint64(len(image))}}
	for _, payload := range payloads {
		offset := ((len(image) + 4095) &^ 4095) + int(payload.base&4095)
		image = append(image, make([]byte, offset-len(image)+len(payload.data))...)
		copy(image[offset:], payload.data)
		segments = append(segments,
			segment{4, uint64(offset), payload.base, uint64(len(payload.data))})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], base+0x1000)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	for index, seg := range segments {
		ph := image[64+index*56:][:56]
		binary.LittleEndian.PutUint32(ph[0:4], 1)
		binary.LittleEndian.PutUint32(ph[4:8], seg.flags)
		binary.LittleEndian.PutUint64(ph[8:16], seg.offset)
		binary.LittleEndian.PutUint64(ph[16:24], seg.base)
		binary.LittleEndian.PutUint64(ph[24:32], seg.base)
		binary.LittleEndian.PutUint64(ph[32:40], seg.bytes)
		binary.LittleEndian.PutUint64(ph[40:48], seg.bytes)
		binary.LittleEndian.PutUint64(ph[48:56], 4096)
	}
	return image
}

func TestStartupVerifierV2NativeSealsAndPublishes(t *testing.T) {
	verifier, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildStartupVerifierV2()
	if err != nil || !bytes.Equal(verifier.Code, again.Code) {
		t.Fatalf("verifier Code is not deterministic: %v", err)
	}
	fixture := newStartupPublicationFixtureV2(t)
	page := runStartupVerifierNativeV2(t, verifier, fixture, "page")
	locator, err := actorprogram.ParseRuntimeLocatorPageV2(page)
	if err != nil {
		t.Fatalf("published page is invalid: %v", err)
	}
	if locator.ActorMappingBase != startupPublicationActorAddressV2 ||
		locator.ActorMappingGeneration != 7 ||
		locator.TicketArenaBase != startupPublicationTicketAddressV2 ||
		locator.ProgramRegistryBase != fixture.payload.leaf.registryBase ||
		locator.ProviderDirectoryBase != fixture.payload.provider.directoryBase ||
		locator.LeafDirectoryBase != fixture.payload.leaf.directoryBase {
		t.Fatalf("published locator carries wrong producer fields: %+v", locator)
	}
}

// The MADV_KEEPONFORK that follows each MADV_WIPEONFORK alias probe must leave
// the sealed page with ordinary fork semantics, so a forked child inherits the
// exact published bytes rather than a wiped page.
func TestStartupVerifierV2NativeKeepsPageAcrossFork(t *testing.T) {
	verifier, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	fixture := newStartupPublicationFixtureV2(t)
	page := runStartupVerifierNativeV2(t, verifier, fixture, "fork")
	if _, err := actorprogram.ParseRuntimeLocatorPageV2(page); err != nil {
		t.Fatalf("forked child saw a non-published page: %v", err)
	}
}

func TestStartupVerifierV2NativeSealIsReadOnly(t *testing.T) {
	verifier, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	runStartupVerifierNativeV2(t, verifier, newStartupPublicationFixtureV2(t), "write_fault")
}

func TestStartupVerifierV2NativeRefusesAndFatals(t *testing.T) {
	verifier, err := BuildStartupVerifierV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{
		"second_call", "masks_0e_1c", "alias_locator_shared_anon",
		"alias_locator_memfd_shared", "alias_locator_memfd_private", "alias_ticket_memfd",
	} {
		t.Run(mode, func(t *testing.T) {
			runStartupVerifierNativeV2(t, verifier, newStartupPublicationFixtureV2(t), mode)
		})
	}
}

// runStartupVerifierNativeV2 executes the STARTUP_VERIFIER body for one mode.
// The five capability LEAs are patched to the fixture mappings and the fatal
// edge to an in-image checker stub, exactly as the linker permit would bind the
// real provider edges. Success modes return the published page; refusal modes
// assert exit 70 with the exact fatal message; the write mode asserts a SIGSEGV.
func runStartupVerifierNativeV2(
	t *testing.T, verifier StartupVerifierCodeV2,
	fixture startupPublicationFixtureV2, mode string,
) []byte {
	t.Helper()
	valid := mode == "page" || mode == "fork" || mode == "write_fault"
	alias := len(mode) >= 6 && mode[:6] == "alias_"
	if mode == "masks_0e_1c" {
		setStartupFixtureProfileMasksV2(&fixture.authority, 0x0e, 0x1c)
		binary.LittleEndian.PutUint64(fixture.authority.root[12184:12192], 0x0e)
		binary.LittleEndian.PutUint64(fixture.authority.root[12192:12200], 0x1c)
		binary.LittleEndian.PutUint64(fixture.authority.root[12312:12320], 0x0e)
		clearStartupFixtureActorEntryV2(&fixture.authority)
	}
	locatorAddress := fixture.authority.locatorAddress
	ticketAddress := fixture.authority.ticketAddress

	e := &nativeEmitterV2{}
	e.imm32(regAX, 158)
	e.imm32(regDI, 0x1002) // arch_prctl(ARCH_SET_FS), child only
	e.imm64(regSI, fixture.authority.worker.fs)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.imm32(regAX, 39) // getpid == main gettid
	e.emit(0x0f, 0x05)
	e.imm64(regR8, fixture.authority.rootAddress)
	e.memory(0x89, false, regAX, regR8, 12200)
	e.imm64(regR8, fixture.authority.authorityAddress)
	e.memory(0x89, false, regAX, regR8, 28)
	if alias {
		emitStartupVerifierAliasSetupV2(e, mode, locatorAddress, ticketAddress)
	}
	e.mov(3, regSP) // stash the entry RSP in a callee-saved register
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x6384000011000000+uint64(reg))
	}
	e.imm64(15, fixture.authority.worker.r15)
	e.emit(0xfd) // std; the verifier must clear DF before the owned SHA copies
	e.branch("verifier", 0xe8)
	// Success return edge: refusal modes never arrive here because the verifier
	// takes its fatal jump inside the call and exits 70.
	e.register(0x85, true, regAX, regAX) // RAX must be exactly zero, high bits too
	e.branch("probe_failure", 0x0f, 0x85)
	e.cmp(regSP, 3)
	e.branch("probe_failure", 0x0f, 0x85)
	e.emit(0x9c, 0x58) // pushfq; pop rax
	e.arithmetic(4, regAX, 1<<10)
	e.branch("probe_failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(regAX, 0x6384000011000000+uint64(reg))
		e.cmp(reg, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	e.imm64(regAX, fixture.authority.worker.r15)
	e.cmp(15, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	switch mode {
	case "page":
		emitStartupVerifierWritePageV2(e, locatorAddress)
	case "fork":
		e.imm32(regAX, 57) // fork
		e.emit(0x0f, 0x05)
		e.register(0x85, true, regAX, regAX)
		e.branch("verifier_fork_child", 0x0f, 0x84)
		e.imm32(regAX, 61) // wait4(-1, NULL, 0, 0) in the parent
		e.imm64(regDI, ^uint64(0))
		e.imm32(regSI, 0)
		e.imm32(regDX, 0)
		e.imm32(10, 0)
		e.emit(0x0f, 0x05)
		e.branch("verifier_exit", 0xe9)
		e.label("verifier_fork_child")
		emitStartupVerifierWritePageV2(e, locatorAddress)
	case "write_fault":
		e.imm32(regAX, 1) // write(1, locator, 1): one readable byte proves the seal
		e.imm32(regDI, 1)
		e.imm64(regSI, locatorAddress)
		e.imm32(regDX, 1)
		e.emit(0x0f, 0x05)
		emitStartupProbeNoCoreDump(e)
		e.imm64(regR8, locatorAddress)
		e.imm32(regAX, 1)
		e.store(regR8, 0, regAX) // store into the sealed page faults
		e.branch("probe_failure", 0xe9)
	case "second_call":
		e.branch("verifier", 0xe8) // the sealed page can never be re-published
		e.branch("probe_failure", 0xe9)
	default:
		e.branch("probe_failure", 0xe9) // alias/masks modes must not reach success
	}
	e.label("verifier_exit")
	e.imm32(regDI, 0)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("probe_failure")
	e.imm32(regDI, 99)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)

	// The fatal checker stands in for the provider's terminal role edge. It
	// confirms the stage the refusal must have reached before exiting 70: a
	// filled, sealed page for every post-fill refusal, or a still-virgin page
	// when the authority mask check refused before any write.
	e.label("fatal_check")
	e.imm64(regCX, locatorAddress)
	e.load(regAX, regCX, 0)
	if mode == "masks_0e_1c" {
		e.register(0x85, true, regAX, regAX) // still virgin: the header is zero
		e.branch("probe_failure", 0x0f, 0x85)
	} else {
		e.imm64(regCX, uint64(actorprogram.RuntimeLocatorBytesV2)<<32|2)
		e.cmp(regAX, regCX) // filled: schema 2 and logical length are published
		e.branch("probe_failure", 0x0f, 0x85)
	}
	e.branch("fatal", 0xe9)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("fatal")
	fatal, err := BuildFatalV2(startupVerifierCodeBaseV2+uint64(len(e.code)), startupVerifierMessageV2)
	if err != nil {
		t.Fatal(err)
	}
	e.code = append(e.code, fatal.Code...)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("verifier")
	verifierStart := len(e.code)
	e.code = append(e.code, verifier.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	for _, relocation := range []struct {
		offset uint32
		target uint64
	}{
		{verifier.RootRel32, fixture.authority.rootAddress},
		{verifier.TicketRel32, ticketAddress},
		{verifier.LocatorRel32, locatorAddress},
		{verifier.ProfileRel32, fixture.authority.profileAddress},
		{verifier.DescriptorRel32, startupPublicationDescriptorAddressV2},
		{verifier.FatalRel32, startupVerifierCodeBaseV2 + uint64(e.labels["fatal_check"])},
	} {
		at := verifierStart + int(relocation.offset)
		delta := int64(relocation.target) - int64(startupVerifierCodeBaseV2+uint64(at)+4)
		if delta < -0x8000_0000 || delta > 0x7fff_ffff {
			t.Fatalf("fixture capability rel32 out of range for %x", relocation.target)
		}
		binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
	}

	image := nativeVerifierELFForTestV2(code, startupVerifierImageBaseV2,
		[]nativePayloadForTestV2{
			{workerFixtureTLSV2, fixture.authority.worker.tls},
			{workerFixtureGlobalV2, fixture.authority.worker.global},
			{workerFixtureGlobalV2 + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
				fixture.authority.worker.rows},
			{fixture.authority.rootAddress, fixture.authority.root},
			{fixture.authority.actorAddress, fixture.authority.actor},
			{ticketAddress, fixture.authority.ticket},
			{locatorAddress, fixture.authority.locator},
			{fixture.authority.profileAddress, fixture.authority.profile},
			{fixture.authority.authorityAddress, fixture.authority.authority},
			{startupPublicationDescriptorAddressV2, fixture.descriptor},
			{fixture.payload.leaf.registryBase, fixture.payload.leaf.registry},
			{fixture.payload.provider.directoryBase, fixture.payload.provider.directory},
			{fixture.payload.leaf.directoryBase, fixture.payload.leaf.directory},
			{fixture.payload.leaf.codeBase, fixture.payload.leaf.code},
			{fixture.payload.provider.codeBase, fixture.payload.provider.code},
			{startupFixtureProofV2, fixture.payload.proof},
			{startupFixtureNoteV2, fixture.payload.note},
			{startupVerifierMessageV2, fatal.Message},
			{startupVerifierNameV2, []byte("tetra\x00")},
		})
	for index := 0; index < int(binary.LittleEndian.Uint16(image[56:58])); index++ {
		ph := image[64+index*56:][:56]
		base := binary.LittleEndian.Uint64(ph[16:24])
		switch base {
		case fixture.authority.rootAddress, fixture.authority.authorityAddress:
			binary.LittleEndian.PutUint32(ph[4:8], 6) // RW/NX
		case locatorAddress, ticketAddress:
			// Private anonymous, so the helper's MADV_WIPEONFORK proof accepts
			// them unless a mode remaps one to a shared or file-backed alias.
			binary.LittleEndian.PutUint32(ph[4:8], 6)
			binary.LittleEndian.PutUint64(ph[32:40], 0) // p_filesz 0: anonymous
		}
	}
	path := filepath.Join(t.TempDir(), "startup-verifier")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("verifier child timeout: %v", ctx.Err())
	}
	if mode == "write_fault" {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("sealed page did not fault: %v", err)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGSEGV || status.CoreDump() ||
			!bytes.Equal(output, []byte{2}) {
			t.Fatalf("seal-write result %v, output %x", status, output)
		}
		return nil
	}
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	if valid {
		if status != 0 || len(output) != actorprogram.RuntimeLocatorPageBytesV2 {
			t.Fatalf("verifier success status %d, output bytes %d, error %v",
				status, len(output), err)
		}
		return output
	}
	if status != 70 || !bytes.Equal(output, fatal.Message) {
		t.Fatalf("verifier refusal status %d, output %q, want 70 and the fatal message",
			status, output)
	}
	return nil
}

func emitStartupVerifierWritePageV2(e *nativeEmitterV2, locatorAddress uint64) {
	e.imm32(regAX, 1) // write(1, locator, 4096); reads are allowed on the R-- page
	e.imm32(regDI, 1)
	e.imm64(regSI, locatorAddress)
	e.imm32(regDX, actorprogram.RuntimeLocatorPageBytesV2)
	e.emit(0x0f, 0x05)
	e.imm32(regCX, actorprogram.RuntimeLocatorPageBytesV2)
	e.cmp(regAX, regCX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.branch("verifier_exit", 0xe9)
}

// emitStartupVerifierAliasSetupV2 installs a genuine writable alias over the
// sealed-page or ticket address before the verifier runs: a shared anonymous
// mapping, a shared memfd mapping (with a real second writable view) or a
// private file-backed memfd mapping. Each leaves a VMA that is not private
// anonymous, so the helper's MADV_WIPEONFORK proof must refuse it.
func emitStartupVerifierAliasSetupV2(
	e *nativeEmitterV2, mode string, locatorAddress, ticketAddress uint64,
) {
	syscall6 := func(number uint32, di, si, dx, r10v, r8v, r9v uint64, wide bool) {
		if wide {
			e.imm64(regDI, di)
		} else {
			e.imm32(regDI, uint32(di))
		}
		e.imm64(regSI, si)
		e.imm64(regDX, dx)
		e.imm64(10, r10v)
		e.imm64(regR8, r8v)
		e.imm32(9, uint32(r9v))
		e.imm32(regAX, number)
		e.emit(0x0f, 0x05)
	}
	expect := func(addr uint64) {
		e.imm64(regCX, addr)
		e.cmp(regAX, regCX)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	const (
		protRW      = 3
		mapShared   = 0x01
		mapPrivate  = 0x02
		mapFixed    = 0x10
		mapAnon     = 0x20
		locatorPage = uint64(actorprogram.RuntimeLocatorPageBytesV2)
		ticketBytes = uint64(1_572_864)
	)
	memfd := func(size uint64) {
		e.imm64(regDI, startupVerifierNameV2) // memfd_create("tetra", 0)
		e.imm32(regSI, 0)
		e.imm32(regAX, 319)
		e.emit(0x0f, 0x05)
		e.register(0x85, true, regAX, regAX)
		e.branch("probe_failure", 0x0f, 0x88) // js: a negative fd is an error
		e.mov(12, regAX)                      // keep the fd in r12 across the maps
		e.mov(regDI, 12)                      // ftruncate(fd, size)
		e.imm64(regSI, size)
		e.imm32(regAX, 77)
		e.emit(0x0f, 0x05)
		e.register(0x85, true, regAX, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	switch mode {
	case "alias_locator_shared_anon":
		syscall6(9, locatorAddress, locatorPage, protRW,
			mapShared|mapFixed|mapAnon, ^uint64(0), 0, true)
		expect(locatorAddress)
	case "alias_locator_memfd_shared":
		memfd(locatorPage)
		e.imm64(regDI, locatorAddress) // shared memfd over the locator page
		e.imm64(regSI, locatorPage)
		e.imm64(regDX, protRW)
		e.imm64(10, mapShared|mapFixed)
		e.mov(regR8, 12)
		e.imm32(9, 0)
		e.imm32(regAX, 9)
		e.emit(0x0f, 0x05)
		expect(locatorAddress)
		e.imm64(regDI, startupVerifierAliasLocatorV2) // a real second writable view
		e.imm64(regSI, locatorPage)
		e.imm64(regDX, protRW)
		e.imm64(10, mapShared|mapFixed)
		e.mov(regR8, 12)
		e.imm32(9, 0)
		e.imm32(regAX, 9)
		e.emit(0x0f, 0x05)
		expect(startupVerifierAliasLocatorV2)
	case "alias_locator_memfd_private":
		memfd(locatorPage)
		e.imm64(regDI, locatorAddress) // private file-backed over the locator page
		e.imm64(regSI, locatorPage)
		e.imm64(regDX, protRW)
		e.imm64(10, mapPrivate|mapFixed)
		e.mov(regR8, 12)
		e.imm32(9, 0)
		e.imm32(regAX, 9)
		e.emit(0x0f, 0x05)
		expect(locatorAddress)
	case "alias_ticket_memfd":
		memfd(ticketBytes)
		e.imm64(regDI, ticketAddress) // shared memfd over the ticket arena
		e.imm64(regSI, ticketBytes)
		e.imm64(regDX, protRW)
		e.imm64(10, mapShared|mapFixed)
		e.mov(regR8, 12)
		e.imm32(9, 0)
		e.imm32(regAX, 9)
		e.emit(0x0f, 0x05)
		expect(ticketAddress)
	}
}
