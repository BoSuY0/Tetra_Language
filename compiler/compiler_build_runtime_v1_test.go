package compiler

import (
	"context"
	debugelf "debug/elf"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/testkit"
)

func TestIslandNativeProductCannotDowngradeRuntimeTrustV2(t *testing.T) {
	t.Parallel()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementIslandBackingV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	object := &Object{Target: "linux-x64", RequirementProfile: &profile,
		Relocs: []tobj.Reloc{{Kind: tobj.RelocImportCallRel32, Name: "libc.so.6:puts"}}}
	for _, ordinary := range []bool{false, true} {
		t.Run(fmt.Sprintf("ordinary-%t", ordinary), func(t *testing.T) {
			err := linkNativeProductV1(filepath.Join(t.TempDir(), "forbidden"),
				nativeBuildTarget{triple: "linux-x64"}, []*Object{object}, "main", ordinary)
			if err == nil || !strings.Contains(err.Error(),
				"dynamic ELF runtime trust image is not permitted") {
				t.Fatalf("Island dynamic downgrade: %v", err)
			}
		})
	}
}

func TestIslandNativeProductRequirementClosureV2(t *testing.T) {
	t.Parallel()
	for _, requirement := range []tobj.ObjectRequirementV1{
		0, tobj.ObjectRequirementUsesMemoryV1,
		tobj.ObjectRequirementKernelMemrtV1, tobj.ObjectRequirementIslandBackingV1,
	} {
		profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirement)
		if err != nil {
			t.Fatal(err)
		}
		objects := []*Object{nil, {}, {RequirementProfile: &profile}}
		if got := objectsRequireIslandBackingV1(objects); got !=
			(requirement == tobj.ObjectRequirementIslandBackingV1 ||
				requirement == tobj.ObjectRequirementKernelMemrtV1) {
			t.Fatalf("Island requirement %#x = %t", requirement, got)
		}
	}
}

func TestIslandNativeProductKernelCompanionCannotDowngradeV2(t *testing.T) {
	t.Parallel()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	object := &Object{Target: "linux-x64", RequirementProfile: &profile,
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocImportCallRel32, Name: "libc.so.6:puts"},
			{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandNewV2Symbol},
		}}
	err = linkNativeProductV1(filepath.Join(t.TempDir(), "forbidden"),
		nativeBuildTarget{triple: "linux-x64"}, []*Object{object}, "main", true)
	if err == nil || !strings.Contains(err.Error(),
		"dynamic ELF runtime trust image is not permitted") {
		t.Fatalf("Kernel Island dynamic downgrade: %v", err)
	}
}

func TestKernelMemrtMaintenanceGeneratedRequirementAxesAreIndependent(t *testing.T) {
	t.Parallel()
	memoryOnly := compilerGeneratedObjectRequirementsV1(false, false, true, false)
	if memoryOnly&tobj.ObjectRequirementKernelMemrtV1 != 0 {
		t.Fatal("memrt-only generated object acquired the Kernel companion capability")
	}

	combined := compilerGeneratedObjectRequirementsV1(false, false, true, true)
	if combined&tobj.ObjectRequirementKernelMemrtV1 == 0 ||
		combined&tobj.ObjectRequirementRuntimeHandle1V1 == 0 {
		t.Fatalf("combined generated requirements = %#x", combined)
	}
}

func TestKernelMemrtDynamicImportStaysOutsideStaticRuntimeTrustProduct(t *testing.T) {
	t.Parallel()
	withoutImport := &tobj.Object{}
	withImport := &tobj.Object{Relocs: []tobj.Reloc{{
		Kind: tobj.RelocImportCallRel32,
		Name: "libvulkan.so.1:vkCreateInstance",
	}}}
	if objectsHaveLinuxDynamicImportsV1([]*Object{nil, withoutImport}) {
		t.Fatal("static object closure was classified as dynamic")
	}
	if !objectsHaveLinuxDynamicImportsV1([]*Object{withoutImport, withImport}) {
		t.Fatal("trusted versioned dynamic import did not select the ordinary Linux product")
	}
}

func TestKernelMemrtDynamicImportCannotDowngradeExplicitRuntimeTrustProduct(t *testing.T) {
	t.Parallel()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		RequirementProfile: &profile,
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocImportCallRel32,
			Name: "libvulkan.so.1:vkCreateInstance",
		}},
	}
	err = linkNativeProductV1(
		filepath.Join(t.TempDir(), "forbidden-runtime-trust-product"),
		nativeBuildTarget{triple: "linux-x64"},
		[]*Object{object},
		"main",
		false,
	)
	if err == nil || !strings.Contains(
		err.Error(),
		"dynamic ELF runtime trust image is not permitted",
	) {
		t.Fatalf("explicit runtime trust dynamic import error = %v", err)
	}
}

func TestKernelMemrtNativeProductUsesSealedRuntimeTrustV1(t *testing.T) {
	t.Parallel()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "kernel-memrt-product",
		RequirementProfile: &profile,
		Code:               []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	objects, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64",
		[]*tobj.Object{mainObject},
		nil,
	)
	if err != nil {
		t.Fatalf("select Kernel/memrt binding: %v", err)
	}
	output := filepath.Join(t.TempDir(), "kernel-memrt-product")
	if err := linkNativeProductV1(
		output,
		nativeBuildTarget{triple: "linux-x64"},
		objects,
		"main",
		false,
	); err != nil {
		t.Fatalf("link Kernel/memrt product: %v", err)
	}
	binary, err := debugelf.Open(output)
	if err != nil {
		t.Fatalf("open Kernel/memrt product: %v", err)
	}
	defer binary.Close()
	for _, name := range []string{
		".bss.tetra.memrt.lifecycle.control",
		".bss.tetra.memrt.lifecycle.evidence",
		".bss.tetra.memrt.plan",
	} {
		section := binary.Section(name)
		if section == nil || section.Type != debugelf.SHT_NOBITS {
			t.Fatalf("Kernel/memrt product section %q = %#v", name, section)
		}
	}
}

func TestKernelMemrtNativeProductPublishesMainWorkerBindingV1(t *testing.T) {
	t.Parallel()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "kernel-memrt-main-worker",
		RequirementProfile: &profile,
		Code:               kernelMemrtMainWorkerProbeV1(t),
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	objects, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64",
		[]*tobj.Object{mainObject},
		nil,
	)
	if err != nil {
		t.Fatalf("select Kernel/memrt binding: %v", err)
	}
	output := filepath.Join(t.TempDir(), "kernel-memrt-main-worker")
	if err := linkNativeProductV1(
		output,
		nativeBuildTarget{triple: "linux-x64"},
		objects,
		"main",
		false,
	); err != nil {
		t.Fatalf("link Kernel/memrt product: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	combined, err := testkit.NativeCombinedOutputContext(ctx, output)
	if ctx.Err() != nil {
		t.Fatalf("Kernel/memrt main worker timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("Kernel/memrt main worker: %v, output %q", err, combined)
	}
}

func kernelMemrtMainWorkerProbeV1(t *testing.T) []byte {
	t.Helper()
	e := &x64.Emitter{}
	fail := make([]int, 0, 96)
	emitUint32 := func(value uint32) {
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], value)
		e.Emit(raw[:]...)
	}

	e.Emit(0x4d, 0x85, 0xff) // test r15,r15
	fail = append(fail, e.JzRel32())
	e.Emit(0x4c, 0x89, 0xf8) // mov rax,r15
	e.Emit(0x4c, 0x39, 0x38) // cmp [rax],r15
	fail = append(fail, e.JnzRel32())
	e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25, 32, 0, 0, 0) // mov rax,fs:32
	e.Emit(0x4c, 0x39, 0xf8)                          // cmp rax,r15
	fail = append(fail, e.JnzRel32())
	e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25, 16, 0, 0, 0) // mov rax,fs:16
	e.Emit(0x48, 0x83, 0xf8, 0x01)                    // cmp rax,1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x49, 0x83, 0x7f, 24, 0x01) // cmp qword [r15+24],1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x49, 0x8b, 0x47, 16) // mov rax,[r15+16]: WorkerBindingV1
	e.Emit(0x48, 0x85, 0xc0)
	fail = append(fail, e.JzRel32())
	e.Emit(0x49, 0x8b, 0x57, 8) // mov rdx,[r15+8]: RuntimeGlobal
	e.Emit(0x48, 0x8d, 0x8a)    // lea rcx,[rdx+main binding row]
	emitUint32(runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax,rcx
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x8d, 0x8a) // lea rcx,[rdx+main WorkerLocal row]
	emitUint32(runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	e.Emit(0x4c, 0x39, 0xf9) // cmp rcx,r15
	fail = append(fail, e.JnzRel32())
	e.Emit(0x83, 0x38, 0x01) // cmp dword [rax],1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x81, 0x78, 4, 192, 0, 0, 0) // cmp dword [rax+4],192
	fail = append(fail, e.JnzRel32())
	e.Emit(0x83, 0x78, 8, 0x04) // cmp dword [rax+8],READY
	fail = append(fail, e.JnzRel32())
	e.Emit(0x83, 0x78, 12, 0x01) // cmp dword [rax+12],MAIN_CPU
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x78, 24, 0x01) // cmp qword [rax+24],physical ID 1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x4c, 0x39, 0x78, 56) // cmp [rax+56],r15
	fail = append(fail, e.JnzRel32())
	e.Emit(0x64, 0x48, 0x8b, 0x14, 0x25, 0, 0, 0, 0) // mov rdx,fs:0
	e.Emit(0x48, 0x39, 0x50, 40)                     // cmp [rax+40],rdx
	fail = append(fail, e.JnzRel32())
	e.Emit(0x64, 0x48, 0x8b, 0x14, 0x25, 8, 0, 0, 0) // mov rdx,fs:8
	e.Emit(0x49, 0x39, 0x57, 56)                     // cmp [r15+56],rdx
	fail = append(fail, e.JnzRel32())
	e.Emit(0x64, 0x48, 0x8b, 0x14, 0x25, 24, 0, 0, 0) // mov rdx,fs:24
	e.Emit(0x49, 0x39, 0x57, 88)                      // cmp [r15+88],rdx
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x39, 0x50, 64) // cmp [rax+64],rdx
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0xb8, 176, 0, 0, 0, 0) // cmp qword [rax+176],0
	fail = append(fail, e.JzRel32())

	// Every inactive row in both fixed 64-row identity arenas remains zero.
	e.Emit(0x48, 0x8d, 0xb8, 192, 0, 0, 0) // lea rdi,[rax+one binding row]
	e.XorEaxEax()
	e.MovEcxImm32((runtimeabi.MaximumCPUWorkersV1 - 1) * runtimeabi.WorkerBindingBytesV1 / 8)
	e.Emit(0xf3, 0x48, 0xaf) // repe scasq
	fail = append(fail, e.JnzRel32())
	e.Emit(0x49, 0x8d, 0xbf, 192, 0, 0, 0) // lea rdi,[r15+one WorkerLocal row]
	e.XorEaxEax()
	e.MovEcxImm32((runtimeabi.MaximumCPUWorkersV1 - 1) * runtimeabi.WorkerLocalBytesV1 / 8)
	e.Emit(0xf3, 0x48, 0xaf) // repe scasq
	fail = append(fail, e.JnzRel32())

	// The combined entry publishes the fixed main WorkerShadow row before any
	// user instruction. WorkerLocal retains its exact row and generation.
	e.Emit(0x49, 0x8b, 0x9f, 176, 0, 0, 0) // mov rbx,[r15+176]
	e.Emit(0x48, 0x85, 0xdb)               // test rbx,rbx
	fail = append(fail, e.JzRel32())
	e.Emit(0x48, 0xf7, 0xc3, 0x3f, 0, 0, 0) // test rbx,63
	fail = append(fail, e.JnzRel32())
	e.Emit(0x49, 0x83, 0xbf, 184, 0, 0, 0, 1) // cmp qword [r15+184],1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x49, 0x8b, 0x57, 8)  // mov rdx,[r15+8]: RuntimeGlobal
	e.Emit(0x48, 0x39, 0x5a, 48) // cmp [rdx+48],rbx
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x81, 0x7a, 56, 0, 0x20, 0, 0) // cmp qword [rdx+56],8192
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x3b, 1) // cmp qword [rbx],worker generation 1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7b, 8, 1) // cmp qword [rbx+8],physical ID 1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x4b, 16) // mov rcx,[rbx+16]: shadow base
	e.Emit(0x48, 0x85, 0xc9)
	fail = append(fail, e.JzRel32())
	e.Emit(0x48, 0xf7, 0xc1, 0xff, 0x0f, 0, 0) // test rcx,4095
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x81, 0x7b, 24, 0, 0, 0x20, 0) // cmp qword [rbx+24],2 MiB
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7b, 32, 0) // cmp qword [rbx+32],saved SSP nonzero
	fail = append(fail, e.JzRel32())
	e.Emit(0x48, 0x83, 0x7b, 40, 0) // restore token absent
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7b, 48, 1) // context generation 1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7b, 56, 3) // ACTIVE_NO_TOKEN
	fail = append(fail, e.JnzRel32())
	e.Emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	e.Emit(0x48, 0x39, 0xc8)             // cmp rax,shadow base
	fail = append(fail, e.JleRel32())
	e.Emit(0x48, 0x8d, 0x91, 0, 0, 0x20, 0) // lea rdx,[rcx+2 MiB]
	e.Emit(0x48, 0x39, 0xd0)                // cmp rax,rdx
	fail = append(fail, e.JaRel32())
	e.Emit(0xa8, 0x07) // test al,7
	fail = append(fail, e.JnzRel32())
	e.Emit(0xfc)                               // cld
	e.Emit(0x48, 0x8d, 0x7b, 64)               // lea rdi,[rbx+64]
	e.Emit(0x31, 0xc0, 0xb9, 0xf8, 0x03, 0, 0) // xor eax,eax; mov ecx,1016
	e.Emit(0xf3, 0x48, 0xaf)                   // repe scasq
	fail = append(fail, e.JnzRel32())

	// The Kernel bootstrap maps and binds the exact REQUEST, ISLAND, and
	// RUNTIME owner arenas before it opens the execution-root Runtime domain.
	e.Emit(0x49, 0x8b, 0x57, 8) // mov rdx,[r15+8]: RuntimeGlobal
	e.Emit(0x48, 0x85, 0xd2)    // test rdx,rdx
	fail = append(fail, e.JzRel32())
	for _, offset := range []byte{72, 80} {
		e.Emit(0x48, 0x83, 0x7a, offset, 0) // nonzero Runtime pair
		fail = append(fail, e.JzRel32())
	}
	e.Emit(0x48, 0x83, 0x7a, 88, 1) // Runtime owner generation 1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7a, 96, 0) // Runtime owner mapping
	fail = append(fail, e.JzRel32())
	e.Emit(0x48, 0x81, 0x7a, 104, 0, 0x10, 0, 0) // 4,096 bytes
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7a, 112, 0) // Request owner mapping
	fail = append(fail, e.JzRel32())
	e.Emit(0x48, 0x81, 0x7a, 120, 0, 0x10, 0x40, 0) // 4,198,400 bytes
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0xba, 128, 0, 0, 0, 0) // Island owner mapping
	fail = append(fail, e.JzRel32())
	e.Emit(0x48, 0x81, 0xba, 136, 0, 0, 0, 0, 0x10, 0x80, 0) // 8,392,704 bytes
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0xba, 144, 0, 0, 0, 0x0e) // directory bits 1,2,3
	fail = append(fail, e.JnzRel32())

	// Runtime owner row zero is the active Kernel execution root. Every other
	// fixed row and the mapping tail remain zero.
	e.Emit(0x48, 0x8b, 0x5a, 96)               // mov rbx,[rdx+96]
	e.Emit(0x48, 0xf7, 0xc3, 0xff, 0x0f, 0, 0) // test rbx,4095
	fail = append(fail, e.JnzRel32())
	e.Emit(0x83, 0x3b, 2) // ACTIVE
	fail = append(fail, e.JnzRel32())
	e.Emit(0x83, 0x7b, 4, 0) // ordinal zero
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7b, 8, 1) // generation 1
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x43, 16) // domain
	e.Emit(0x48, 0x3b, 0x42, 72)
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x43, 24) // authority
	e.Emit(0x48, 0x3b, 0x42, 80)
	fail = append(fail, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x43, 32) // nonzero subsystem digest
	e.Emit(0x48, 0x0b, 0x43, 40)
	e.Emit(0x48, 0x0b, 0x43, 48)
	e.Emit(0x48, 0x0b, 0x43, 56)
	e.Emit(0x48, 0x85, 0xc0)
	fail = append(fail, e.JzRel32())
	// Handles two through five retain their exact ordinal identity while every
	// other byte remains the canonical FREE encoding.
	for ordinal := uint32(1); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		rowOffset := ordinal * runtimeabi.RuntimeDomainOwnerSlotBytesV1
		e.Emit(0x83, 0xbb)
		emitUint32(rowOffset)
		e.Emit(0)
		fail = append(fail, e.JnzRel32())
		e.Emit(0x83, 0xbb)
		emitUint32(rowOffset + 4)
		e.Emit(byte(ordinal))
		fail = append(fail, e.JnzRel32())
		e.Emit(0x48, 0x8d, 0xbb)
		emitUint32(rowOffset + 8)
		e.XorEaxEax()
		e.MovEcxImm32((runtimeabi.RuntimeDomainOwnerSlotBytesV1 - 8) / 8)
		e.Emit(0xf3, 0x48, 0xaf) // repe scasq
		fail = append(fail, e.JnzRel32())
	}
	e.Emit(0x48, 0x8d, 0xbb)
	emitUint32(
		runtimeabi.RuntimeDomainOwnerSlotCountV1 * runtimeabi.RuntimeDomainOwnerSlotBytesV1,
	)
	e.XorEaxEax()
	e.MovEcxImm32(
		(runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 -
			runtimeabi.RuntimeDomainOwnerSlotCountV1*runtimeabi.RuntimeDomainOwnerSlotBytesV1) / 8,
	)
	e.Emit(0xf3, 0x48, 0xaf) // repe scasq
	fail = append(fail, e.JnzRel32())

	emitDynamicOwnerHeaderCheck := func(
		mappingOffset uint32,
		resolverClass byte,
		rowBytes uint32,
		freeNextOffset byte,
		zeroQwords uint32,
	) {
		if mappingOffset < 128 {
			e.Emit(0x48, 0x8b, 0x5a, byte(mappingOffset)) // mov rbx,[rdx+disp8]
		} else {
			e.Emit(0x48, 0x8b, 0x9a)
			e.Emit(byte(mappingOffset), byte(mappingOffset>>8), 0, 0)
		}
		e.Emit(0x48, 0x85, 0xdb) // test rbx,rbx
		fail = append(fail, e.JzRel32())
		e.Emit(0x48, 0xf7, 0xc3, 0xff, 0x0f, 0, 0) // page aligned
		fail = append(fail, e.JnzRel32())
		e.Emit(0x83, 0x3b, 1) // ABI 1
		fail = append(fail, e.JnzRel32())
		e.Emit(0x81, 0x7b, 4, 0, 0x10, 0, 0) // header bytes 4,096
		fail = append(fail, e.JnzRel32())
		e.Emit(0x83, 0x7b, 8, resolverClass)
		fail = append(fail, e.JnzRel32())
		e.Emit(
			0x81,
			0x7b,
			12,
			byte(rowBytes),
			byte(rowBytes>>8),
			byte(rowBytes>>16),
			byte(rowBytes>>24),
		)
		fail = append(fail, e.JnzRel32())
		e.Emit(0x81, 0x7b, 16, 0, 0, 1, 0) // row count 65,536
		fail = append(fail, e.JnzRel32())
		for _, offset := range []byte{20, 24, 28, 32, 36, 40, 44} {
			e.Emit(0x83, 0x7b, offset, 0)
			fail = append(fail, e.JnzRel32())
		}
		e.Emit(0x48, 0x83, 0x7b, 48, 0) // issue sequence zero
		fail = append(fail, e.JnzRel32())
		e.Emit(0x48, 0x83, 0x7b, 56, 1) // arena generation 1
		fail = append(fail, e.JnzRel32())
		e.Emit(0x83, 0x7b, 64, freeNextOffset)
		fail = append(fail, e.JnzRel32())
		e.Emit(0x83, 0x7b, 68, 0)
		fail = append(fail, e.JnzRel32())
		e.Emit(0x48, 0x8b, 0x43, 72) // nonzero layout digest
		e.Emit(0x48, 0x0b, 0x43, 80)
		e.Emit(0x48, 0x0b, 0x43, 88)
		e.Emit(0x48, 0x0b, 0x43, 96)
		e.Emit(0x48, 0x85, 0xc0)
		fail = append(fail, e.JzRel32())
		e.Emit(0xfc)                  // cld
		e.Emit(0x48, 0x8d, 0x7b, 104) // lea rdi,[rbx+104]
		e.XorEaxEax()
		e.MovEcxImm32(zeroQwords)
		e.Emit(0xf3, 0x48, 0xaf) // repe scasq
		fail = append(fail, e.JnzRel32())
	}
	emitDynamicOwnerHeaderCheck(112, 2, 64, 16, 524787)
	emitDynamicOwnerHeaderCheck(128, 3, 128, 96, 1049075)

	e.Emit(0x31, 0xff)                    // xor edi,edi
	e.Emit(0xb8, 60, 0, 0, 0, 0x0f, 0x05) // exit_group(0)
	failAt := len(e.Buf)
	e.MovEdiImm32(117)
	e.Emit(0xb8, 231, 0, 0, 0, 0x0f, 0x05) // exit_group(117)
	for _, at := range fail {
		if err := x64.PatchRel32(e.Buf, at, failAt); err != nil {
			t.Fatalf("patch main-worker probe: %v", err)
		}
	}
	return e.Buf
}
