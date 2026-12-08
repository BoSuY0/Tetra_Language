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
	startupPublicationActorAddressV2      = uint64(0xa0000000)
	startupPublicationTicketAddressV2     = uint64(0xb0000000)
	startupPublicationLocatorAddressV2    = uint64(0xc0000000)
	startupPublicationDescriptorAddressV2 = uint64(0x90000000)
)

type startupPublicationFixtureV2 struct {
	authority       startupFixtureV2
	payload         startupPayloadFixtureV2
	descriptor      []byte
	descriptorInput uint64
}

func newStartupPublicationFixtureV2(t *testing.T) startupPublicationFixtureV2 {
	t.Helper()
	authority := newStartupFixtureV2(t)
	authority.actorAddress = startupPublicationActorAddressV2
	authority.ticketAddress = startupPublicationTicketAddressV2
	authority.locatorAddress = startupPublicationLocatorAddressV2
	binary.LittleEndian.PutUint64(authority.root[12432:12440], authority.actorAddress)
	payload := newStartupPayloadFixtureV2(t)
	descriptor := make([]byte, startupPublicationDescriptorBytesV2)
	binary.LittleEndian.PutUint32(descriptor[0:4], 2)
	binary.LittleEndian.PutUint32(descriptor[4:8], startupPublicationDescriptorBytesV2)
	binary.LittleEndian.PutUint32(descriptor[8:12], actorprogram.TargetIDV1)
	binary.LittleEndian.PutUint64(descriptor[16:24], payload.provider.codeBase)
	binary.LittleEndian.PutUint64(descriptor[24:32], uint64(len(payload.provider.code)))
	binary.LittleEndian.PutUint64(descriptor[32:40], payload.leaf.codeBase)
	binary.LittleEndian.PutUint64(descriptor[40:48], uint64(len(payload.leaf.code)))
	copy(descriptor[startupPublicationTemplateOffsetV2:],
		payload.page[:actorprogram.RuntimeLocatorBytesV2])
	for _, offset := range []int{16, 40, 160, 688, 696, 704, 712} {
		binary.LittleEndian.PutUint64(
			descriptor[startupPublicationTemplateOffsetV2+offset:], 0)
	}
	return startupPublicationFixtureV2{authority: authority, payload: payload,
		descriptor:      descriptor,
		descriptorInput: startupPublicationDescriptorAddressV2}
}

func TestStartupLocatorPublicationV2NativeSealsExactPage(t *testing.T) {
	code, err := BuildStartupLocatorPublicationV2()
	if err != nil {
		t.Fatal(err)
	}
	again, err := BuildStartupLocatorPublicationV2()
	if err != nil || !bytes.Equal(code, again) {
		t.Fatalf("publication Code is not deterministic: %v", err)
	}
	if len(code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		t.Fatalf("publication owned Code exceeds limit: %d", len(code))
	}
	t.Logf("publication owned Code=%d frame=%d", len(code), startupPublicationFrameV2)
	fixture := newStartupPublicationFixtureV2(t)
	page := runStartupPublicationNativeV2(t, code, fixture, true, "page")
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

func TestStartupLocatorPublicationV2NativeReadOnlyNoExecute(t *testing.T) {
	code, err := BuildStartupLocatorPublicationV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"write_fault", "execute_fault"} {
		t.Run(mode, func(t *testing.T) {
			runStartupPublicationNativeV2(t, code,
				newStartupPublicationFixtureV2(t), true, mode)
		})
	}
}

func TestStartupLocatorPublicationV2RejectsDescriptorAndPayload(t *testing.T) {
	code, err := BuildStartupLocatorPublicationV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*startupPublicationFixtureV2)
	}{
		{"descriptor_null_before_read", func(f *startupPublicationFixtureV2) {
			f.descriptorInput = 0
		}},
		{"descriptor_unaligned_before_read", func(f *startupPublicationFixtureV2) {
			f.descriptorInput++
		}},
		{"descriptor_overflow_before_read", func(f *startupPublicationFixtureV2) {
			f.descriptorInput = ^uint64(0) &^ 63
		}},
		{"descriptor_overlaps_root", func(f *startupPublicationFixtureV2) {
			f.descriptorInput = f.authority.rootAddress
		}},
		{"descriptor_header", func(f *startupPublicationFixtureV2) {
			f.descriptor[0] ^= 1
		}},
		{"descriptor_flags", func(f *startupPublicationFixtureV2) {
			f.descriptor[12] = 1
		}},
		{"descriptor_reserved", func(f *startupPublicationFixtureV2) {
			f.descriptor[48] = 1
		}},
		{"template_actor_base", func(f *startupPublicationFixtureV2) {
			f.descriptor[startupPublicationTemplateOffsetV2+16] = 1
		}},
		{"template_actor_generation", func(f *startupPublicationFixtureV2) {
			f.descriptor[startupPublicationTemplateOffsetV2+40] = 1
		}},
		{"template_ticket_capability", func(f *startupPublicationFixtureV2) {
			f.descriptor[startupPublicationTemplateOffsetV2+160] = 1
		}},
		{"template_self_digest", func(f *startupPublicationFixtureV2) {
			f.descriptor[startupPublicationTemplateOffsetV2+688] = 1
		}},
		{"bad_locator_schema", func(f *startupPublicationFixtureV2) {
			f.descriptor[startupPublicationTemplateOffsetV2+4] ^= 1
		}},
		{"bad_registry_join", func(f *startupPublicationFixtureV2) {
			f.payload.leaf.registry[128] ^= 1
		}},
		{"bad_provider_join", func(f *startupPublicationFixtureV2) {
			f.payload.provider.code[0] ^= 1
		}},
		{"bad_leaf_join", func(f *startupPublicationFixtureV2) {
			f.payload.leaf.code[0] ^= 1
		}},
		{"current_linker_actor_absent", func(f *startupPublicationFixtureV2) {
			setStartupFixtureProfileMasksV2(&f.authority, 0x0e, 0x1c)
			binary.LittleEndian.PutUint64(f.authority.root[12184:12192], 0x0e)
			binary.LittleEndian.PutUint64(f.authority.root[12192:12200], 0x1c)
			binary.LittleEndian.PutUint64(f.authority.root[12312:12320], 0x0e)
			clearStartupFixtureActorEntryV2(&f.authority)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newStartupPublicationFixtureV2(t)
			test.mutate(&fixture)
			runStartupPublicationNativeV2(t, code, fixture, false, "")
		})
	}
}

// An expected protection fault must not wait on the host's core dump handler.
func emitStartupProbeNoCoreDump(e *nativeEmitterV2) {
	e.imm32(regAX, syscall.SYS_PRCTL)
	e.imm32(regDI, 4) // PR_SET_DUMPABLE
	e.imm32(regSI, 0)
	e.emit(0x0f, 0x05)
	e.register(0x85, true, regAX, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
}

func runStartupPublicationNativeV2(t *testing.T, helper []byte,
	fixture startupPublicationFixtureV2, valid bool, mode string) []byte {
	t.Helper()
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
	e.mov(3, regSP)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(reg, 0x6384000011000000+uint64(reg))
	}
	e.imm64(15, fixture.authority.worker.r15)
	e.imm64(regDI, fixture.authority.rootAddress)
	e.imm64(regSI, fixture.authority.ticketAddress)
	e.imm64(regDX, fixture.authority.locatorAddress)
	e.imm64(regCX, fixture.authority.profileAddress)
	e.imm64(regR8, fixture.descriptorInput)
	e.emit(0xfd) // std; publication must clear DF at entry
	e.branch("publication", 0xe8)
	e.mov(regDI, regAX)
	e.imm32(regAX, 0)
	if !valid {
		e.imm32(regAX, 1)
	}
	e.cmp(regDI, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.imm64(regAX, fixture.authority.locatorAddress)
	if !valid {
		e.imm32(regAX, 0)
	}
	e.cmp(regDX, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	e.register(0x85, true, regR8, regR8)
	e.branch("probe_failure", 0x0f, 0x85)
	e.emit(0x9c, 0x58) // pushfq; pop rax
	e.arithmetic(4, regAX, 1<<10)
	e.branch("probe_failure", 0x0f, 0x85)
	e.cmp(regSP, 3)
	e.branch("probe_failure", 0x0f, 0x85)
	for _, reg := range []int{regBP, 12, 13, 14} {
		e.imm64(regAX, 0x6384000011000000+uint64(reg))
		e.cmp(reg, regAX)
		e.branch("probe_failure", 0x0f, 0x85)
	}
	e.imm64(regAX, fixture.authority.worker.r15)
	e.cmp(15, regAX)
	e.branch("probe_failure", 0x0f, 0x85)
	if valid {
		if mode == "page" {
			e.imm32(regAX, 1)
			e.imm32(regDI, 1)
			e.imm64(regSI, fixture.authority.locatorAddress)
			e.imm32(regDX, actorprogram.RuntimeLocatorPageBytesV2)
			e.emit(0x0f, 0x05)
			e.imm32(regCX, actorprogram.RuntimeLocatorPageBytesV2)
			e.cmp(regAX, regCX)
			e.branch("probe_failure", 0x0f, 0x85)
		} else {
			e.imm32(regAX, 1)
			e.imm32(regDI, 1)
			e.imm64(regSI, startupPublicationDescriptorAddressV2)
			e.imm32(regDX, 1)
			e.emit(0x0f, 0x05)
			e.imm32(regCX, 1)
			e.cmp(regAX, regCX)
			e.branch("probe_failure", 0x0f, 0x85)
			emitStartupProbeNoCoreDump(e)
			if mode == "write_fault" {
				e.imm64(regR8, fixture.authority.locatorAddress)
				e.imm32(regAX, 1)
				e.store(regR8, 0, regAX)
			} else if mode == "execute_fault" {
				e.imm64(regAX, fixture.authority.locatorAddress)
				e.emit(0xff, 0xd0) // call rax, test-only execute probe
			}
			e.branch("probe_failure", 0xe9)
		}
	}
	e.imm32(regDI, 0)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("probe_failure")
	e.imm32(regDI, 99)
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("publication")
	e.code = append(e.code, helper...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{workerFixtureTLSV2, fixture.authority.worker.tls},
		{workerFixtureGlobalV2, fixture.authority.worker.global},
		{workerFixtureGlobalV2 + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
			fixture.authority.worker.rows},
		{fixture.authority.rootAddress, fixture.authority.root},
		{fixture.authority.actorAddress, fixture.authority.actor},
		{fixture.authority.ticketAddress, fixture.authority.ticket},
		{fixture.authority.locatorAddress, fixture.authority.locator},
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
	})
	for index := 0; index < int(binary.LittleEndian.Uint16(image[56:58])); index++ {
		ph := image[64+index*56:][:56]
		base := binary.LittleEndian.Uint64(ph[16:24])
		switch base {
		case fixture.authority.rootAddress, fixture.authority.authorityAddress:
			binary.LittleEndian.PutUint32(ph[4:8], 6) // RW/NX
		case fixture.authority.locatorAddress, fixture.authority.ticketAddress:
			// The sealed page and ticket arena must be private anonymous, so
			// the helper's MADV_WIPEONFORK no-writable-alias proof accepts them.
			binary.LittleEndian.PutUint32(ph[4:8], 6)   // RW/NX
			binary.LittleEndian.PutUint64(ph[32:40], 0) // p_filesz 0: anonymous
		}
	}
	path := filepath.Join(t.TempDir(), "startup-publication")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("publication child timeout: %v", ctx.Err())
	}
	if valid && mode != "page" {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("protection child did not fault: %v", err)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGSEGV || status.CoreDump() ||
			!bytes.Equal(output, []byte{2}) {
			t.Fatalf("protection result %v, output %x", status, output)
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
	if status != 0 || (!valid && len(output) != 0) ||
		(valid && mode == "page" && len(output) != actorprogram.RuntimeLocatorPageBytesV2) {
		t.Fatalf("publication status %d, output bytes %d, error %v", status, len(output), err)
	}
	return output
}
