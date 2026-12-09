package linker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1CombinedInitRejectsCorruptBootstrapRuntimeGlobalNative(
	t *testing.T,
) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-bootstrap-negative",
		RequirementProfile: &profile,
		Code: []byte{
			0x31, 0xff, // xor edi,edi
			0xb8, 60, 0, 0, 0, // mov eax,SYS_exit
			0x0f, 0x05, // syscall
		},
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
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}

	// Corrupt only the generated entry handoff after link closure. The trusted
	// provider must reject the resulting zero RuntimeGlobal identity before it
	// reaches user main.
	var loadOffset [4]byte
	binary.LittleEndian.PutUint32(loadOffset[:], uint32(kernelMemrtEntryRuntimeGlobalV1))
	var storeOffset [4]byte
	binary.LittleEndian.PutUint32(storeOffset[:], uint32(kernelMemrtEntryBootstrapInputV1+16))
	sequence := append([]byte{0x48, 0x8b, 0x84, 0x24}, loadOffset[:]...)
	sequence = append(sequence, 0x48, 0x89, 0x84, 0x24)
	sequence = append(sequence, storeOffset[:]...)
	at := bytes.Index(image.Code, sequence)
	if at < 0 || bytes.Index(image.Code[at+1:], sequence) >= 0 {
		t.Fatalf("combined bootstrap RuntimeGlobal handoff matches at %d", at)
	}
	image.Code[at+12]++ // store at bootstrap offset 145, leaving offset 144 zero

	path := t.TempDir() + "/combined-bootstrap-negative"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("combined bootstrap negative timed out: %v", ctx.Err())
	}
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 70 {
		t.Fatalf("combined bootstrap negative status = %v, output %q", err, output)
	}
	if string(output) != "memrt_lifecycle_control_error\n" {
		t.Fatalf("combined bootstrap negative output = %q", output)
	}
}

func TestRuntimeObjectManifestV1KernelMemrtLifecycleReachesSealedNative(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-lifecycle-positive",
		RequirementProfile: &profile,
		Code:               []byte{0x31, 0xc0, 0xc3}, // xor eax,eax; ret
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
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/combined-lifecycle-positive"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	outputPath := t.TempDir() + "/combined-lifecycle-positive.output"
	outputFile, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	command.Stdout = outputFile
	command.Stderr = outputFile
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	pid := command.Process.Pid
	reaped := false
	t.Cleanup(func() {
		if !reaped {
			_ = command.Process.Kill()
			_ = syscall.Kill(pid, syscall.SIGCONT)
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(pid, &status, 0, nil)
		}
		_ = command.Process.Release()
		_ = outputFile.Close()
	})
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, syscall.WUNTRACED, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGSTOP {
		t.Fatalf("combined lifecycle evidence stop = %v", status)
	}
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	reaped = true
	if err := outputFile.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatalf("combined lifecycle positive timed out: %v", ctx.Err())
	}
	if !status.Exited() || status.ExitStatus() != 0 {
		t.Fatalf("combined lifecycle positive status = %v, output %q", status, output)
	}
}

func TestRuntimeObjectManifestV1KernelMemrtTypedOwnerRejectsNoncanonicalFreeRuntimeRowNative(
	t *testing.T,
) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-runtime-free-row-negative",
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
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	sequence := []byte{
		0xc7, 0x87, 0x44, 0x00, 0x00, 0x00,
		0x01, 0x00, 0x00, 0x00,
	}
	at := bytes.Index(image.Code, sequence)
	if at < 0 || bytes.Index(image.Code[at+1:], sequence) >= 0 {
		t.Fatalf("Runtime ordinal-one initialization matches at %d", at)
	}
	image.Code[at+6] = 2

	path := t.TempDir() + "/combined-runtime-free-row-negative"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("Runtime FREE-row negative timed out: %v", ctx.Err())
	}
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 70 {
		t.Fatalf("Runtime FREE-row negative status = %v, output %q", err, output)
	}
	if string(output) != "memrt_lifecycle_coordinator_error\n" {
		t.Fatalf("Runtime FREE-row negative output = %q", output)
	}
}

func TestRuntimeObjectManifestV1KernelMemrtEntryUsesFinalUnionOwnerDigests(
	t *testing.T,
) {
	image, stub := runtimeTrustKernelMemrtOwnerDigestFixtureV1(t)
	rowCount := int(binary.LittleEndian.Uint32(image.RData[:4]))
	tableBytes := 16 + rowCount*40
	if rowCount <= 0 || tableBytes > len(image.RData) {
		t.Fatalf("combined object-contract table extent = %d rows, %d bytes", rowCount, tableBytes)
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	codeVAddr := int64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	rdataVAddr := int64(elf.LinuxX64BaseVaddr + layout.RDataOffset)
	kinds := [...]tobj.ObjectContractKindV1{
		tobj.ObjectContractRequestOwnerLayoutV1,
		tobj.ObjectContractIslandLayoutV1,
		tobj.ObjectContractRequestOwnerLayoutV1,
		tobj.ObjectContractIslandOwnerLayoutV1,
		tobj.ObjectContractRuntimeOwnerLayoutV1,
	}
	seen := make(map[int]struct{}, len(stub.typedOwnerDigestAt))
	for index, at := range stub.typedOwnerDigestAt {
		if at < 3 || at+4 > len(image.Code) {
			t.Fatalf("owner digest patch %d = %d, want a complete in-range site", index, at)
		}
		if !bytes.Equal(image.Code[at-3:at], []byte{0x48, 0x8d, 0x05}) {
			t.Fatalf("owner digest patch %d has opcode %x", index, image.Code[at-3:at])
		}
		if _, duplicate := seen[at]; duplicate {
			t.Fatalf("owner digest patch %d duplicates offset %d", index, at)
		}
		seen[at] = struct{}{}

		wantOffset := -1
		for row := 0; row < rowCount; row++ {
			offset := 16 + row*40
			if tobj.ObjectContractKindV1(binary.LittleEndian.Uint32(
				image.RData[offset:offset+4],
			)) == kinds[index] {
				wantOffset = offset + 8
				break
			}
		}
		if wantOffset < 0 {
			t.Fatalf("combined object-contract table lacks kind %d", kinds[index])
		}
		displacement := int64(int32(binary.LittleEndian.Uint32(image.Code[at : at+4])))
		target := codeVAddr + int64(at+4) + displacement
		wantTarget := rdataVAddr + int64(wantOffset)
		if target != wantTarget {
			t.Fatalf(
				"owner digest patch %d target = %#x, want sealed kind %d row %#x",
				index,
				target,
				kinds[index],
				wantTarget,
			)
		}
	}
}

func TestRuntimeObjectManifestV1KernelMemrtEntryExitsWholeProcess(t *testing.T) {
	image, stub := runtimeTrustKernelMemrtOwnerDigestFixtureV1(t)
	want := []byte{
		0x48, 0x89, 0xc7, // mov rdi,rax: keep the main result
		0xb8, 0xe7, 0, 0, 0, 0x0f, 0x05, // exit_group(main result)
		0xbf, 70, 0, 0, 0, // fatal exit code
		0xb8, 0xe7, 0, 0, 0, 0x0f, 0x05, // exit_group(70)
	}
	if len(stub.code) > len(image.Code) || !bytes.HasSuffix(image.Code[:len(stub.code)], want) {
		t.Fatal("the linked KernelCombined entry does not terminate the whole process")
	}
}

func TestRuntimeObjectManifestV1KernelMemrtEntryRejectsOwnerDigestSubstitutionNative(
	t *testing.T,
) {
	image, stub := runtimeTrustKernelMemrtOwnerDigestFixtureV1(t)
	at := stub.typedOwnerDigestAt[1]
	if at < 3 || at+4 > len(image.Code) {
		t.Fatalf("Island header digest patch = %d, want a complete in-range site", at)
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	codeVAddr := int64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	rdataVAddr := int64(elf.LinuxX64BaseVaddr + layout.RDataOffset)
	substitute := rdataVAddr +
		int64(image.Lifecycle.ConfigurationRDataOffset) +
		int64(kernelMemrtConfigurationDomainOwnerDigestV1)
	displacement := substitute - (codeVAddr + int64(at+4))
	if displacement < -1<<31 || displacement > 1<<31-1 {
		t.Fatal("substituted owner digest target exceeds disp32")
	}
	binary.LittleEndian.PutUint32(
		image.Code[at:at+4],
		uint32(int32(displacement)),
	)

	path := t.TempDir() + "/combined-owner-digest-substitution"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, runErr := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("owner digest substitution timed out: %v", ctx.Err())
	}
	var exitError *exec.ExitError
	if !errors.As(runErr, &exitError) || exitError.ExitCode() != 70 {
		t.Fatalf("owner digest substitution status = %v, output %q", runErr, output)
	}
	if len(output) != 0 {
		t.Fatalf("owner digest substitution output = %q, want empty", output)
	}
}

func TestRuntimeObjectManifestV1KernelMemrtRejectsExternalOwnerExtentAliasNative(
	t *testing.T,
) {
	image, stub := runtimeTrustKernelMemrtOwnerDigestFixtureV1(t)
	at := stub.shutdownOwnerBaseAt[0]
	if at < 4 || at+4 > len(image.Code) {
		t.Fatalf("Request owner base patch = %d, want a complete in-range site", at)
	}
	if !bytes.Equal(image.Code[at-4:at], []byte{0x48, 0x8b, 0x84, 0x24}) {
		t.Fatalf("Request owner base patch has opcode %x", image.Code[at-4:at])
	}
	binary.LittleEndian.PutUint32(
		image.Code[at:at+4],
		uint32(kernelMemrtEntryIslandOwnerMappingV1),
	)

	path := t.TempDir() + "/combined-external-owner-extent-alias"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	result := runtimeTrustTraceKernelCombinedMprotectV1(
		t,
		path,
		uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2),
	)
	if result.exitCode != 70 || result.signal != 0 {
		t.Fatalf(
			"external owner extent alias status exit=%d signal=%v output=%q",
			result.exitCode,
			result.signal,
			result.output,
		)
	}
	if result.targetMprotectAttempts != 0 {
		t.Fatalf(
			"external owner extent alias reached %d Island mapping downgrade attempts",
			result.targetMprotectAttempts,
		)
	}
	if result.output != "memrt_lifecycle_coordinator_error\n" {
		t.Fatalf("external owner extent alias output = %q", result.output)
	}
}

func TestRuntimeObjectManifestV1KernelMemrtAuthenticatesRetainedIslandTerminalProofNative(
	t *testing.T,
) {
	image := runtimeTrustKernelCombinedRetainedIslandImageV1(t)
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	dataVAddr := uint64(elf.LinuxX64BaseVaddr + layout.DataOffset)
	planVAddr := uint64(elf.LinuxX64BaseVaddr + layout.LifecyclePlanOffset)
	evidenceVAddr := uint64(elf.LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset)

	// memrt publishes its private process root behind a pointer slot at the
	// start of its own Data, followed by the root window and the status path.
	// The successor aligns the root to a page, so the window is that much
	// wider than the predecessor's 64-byte one.
	const memoryRootBytesV1 = 16_384
	const memoryRootAlignmentV1 = runtimeabi.MemoryRuntimeProcessRootAlignmentV1
	const memoryStatusPathOffsetV1 = memoryRootAlignmentV1 - 1 + memoryRootBytesV1
	statusPath := []byte("/proc/self/status\x00")
	statusAt := bytes.Index(image.Data, statusPath)
	if statusAt < memoryStatusPathOffsetV1 ||
		bytes.Index(image.Data[statusAt+1:], statusPath) >= 0 {
		t.Fatalf("combined Memory status path offset = %d", statusAt)
	}
	rootSlotVAddr := dataVAddr + uint64(statusAt-memoryStatusPathOffsetV1)
	if rootSlotVAddr%8 != 0 {
		t.Fatalf("combined retained-Island root slot = %#x", rootSlotVAddr)
	}

	if image.Lifecycle == nil {
		t.Fatal("combined retained-Island image lacks lifecycle metadata")
	}
	configurationAt := int(image.Lifecycle.ConfigurationRDataOffset)
	if configurationAt < 0 || configurationAt+512 > len(image.RData) {
		t.Fatalf("combined retained-Island configuration offset = %d", configurationAt)
	}
	configuration := append([]byte(nil), image.RData[configurationAt:configurationAt+512]...)
	var islandSemanticLayout [32]byte
	copy(islandSemanticLayout[:], configuration[272:304])
	if islandSemanticLayout == [32]byte{} {
		t.Fatal("combined retained-Island semantic layout digest is zero")
	}

	rowCount := int(binary.LittleEndian.Uint32(image.RData[:4]))
	if rowCount <= 0 || 16+rowCount*40 > len(image.RData) {
		t.Fatalf("combined retained-Island object-contract rows = %d", rowCount)
	}
	var islandOwnerLayout [32]byte
	for row := 0; row < rowCount; row++ {
		offset := 16 + row*40
		if tobj.ObjectContractKindV1(binary.LittleEndian.Uint32(
			image.RData[offset:offset+4],
		)) == tobj.ObjectContractIslandOwnerLayoutV1 {
			copy(islandOwnerLayout[:], image.RData[offset+8:offset+40])
			break
		}
	}
	if islandOwnerLayout == [32]byte{} {
		t.Fatal("combined retained-Island owner layout digest is absent")
	}

	path := t.TempDir() + "/combined-retained-island-terminal-proof"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	result := runtimeTrustRunKernelCombinedRetainedIslandV1(
		t,
		path,
		rootSlotVAddr,
		planVAddr,
		evidenceVAddr,
		islandSemanticLayout,
	)
	if result.exitCode != 0 || result.signal != 0 {
		t.Fatalf(
			"combined retained-Island status exit=%d signal=%v output=%q",
			result.exitCode,
			result.signal,
			result.output,
		)
	}
	if !result.mutated || !result.sawEvidenceStop {
		t.Fatalf(
			"combined retained-Island mutation/evidence = %t/%t",
			result.mutated,
			result.sawEvidenceStop,
		)
	}
	if len(result.planPrefix) != 64+runtimeabi.MemoryTeardownPlanEntryBytesV5 ||
		len(result.evidence) != elf.LifecycleEvidenceLogicalV1 {
		t.Fatalf(
			"combined retained-Island plan/evidence bytes = %d/%d",
			len(result.planPrefix),
			len(result.evidence),
		)
	}

	configurationDigest := sha256.Sum256(configuration)
	plan := result.planPrefix
	entryCount := binary.LittleEndian.Uint32(plan[8:12])
	entry := plan[64 : 64+runtimeabi.MemoryTeardownPlanEntryBytesV5]
	if binary.LittleEndian.Uint32(plan[0:4]) != 5 ||
		binary.LittleEndian.Uint32(plan[4:8]) != runtimeabi.MemoryTeardownPlanBytesV5 ||
		entryCount < 3 || entryCount > 4104 ||
		binary.LittleEndian.Uint32(plan[12:16]) != 64+entryCount*128 ||
		binary.LittleEndian.Uint64(plan[16:24]) != 1 ||
		binary.LittleEndian.Uint64(plan[24:32]) != 1 ||
		!bytes.Equal(plan[32:64], configurationDigest[:]) {
		t.Fatalf("combined retained-Island PlanV5 header is invalid: %x", plan[:64])
	}
	if binary.LittleEndian.Uint32(entry[0:4]) != 1 ||
		binary.LittleEndian.Uint32(entry[4:8]) != runtimeabi.MemoryTeardownPlanEntryBytesV5 ||
		binary.LittleEndian.Uint32(entry[8:12]) !=
			uint32(runtimeabi.MemrtTeardownStageRetainedIslandV1) ||
		binary.LittleEndian.Uint32(entry[12:16]) != 0 ||
		binary.LittleEndian.Uint64(entry[16:24]) != result.backingBase ||
		binary.LittleEndian.Uint64(entry[24:32]) != 8192 ||
		binary.LittleEndian.Uint64(entry[32:40]) != 1 ||
		binary.LittleEndian.Uint32(entry[40:44]) !=
			uint32(runtimeabi.MemrtTeardownSourceRetainedIslandV1) ||
		binary.LittleEndian.Uint32(entry[44:48]) != 0 ||
		!bytes.Equal(entry[48:80], configurationDigest[:]) ||
		!bytes.Equal(entry[80:112], islandSemanticLayout[:]) ||
		binary.LittleEndian.Uint64(entry[112:120]) != 1 ||
		binary.LittleEndian.Uint64(entry[120:128]) != 1<<16 {
		t.Fatalf("combined retained-Island PlanV5 entry is invalid: %x", entry)
	}

	childReceiptDigest := sha256.Sum256(entry)
	childPreimage := make([]byte, 65)
	copy(childPreimage, []byte("tetra.memrt.child.v1\x00"))
	binary.LittleEndian.PutUint32(childPreimage[21:25], 4)
	binary.LittleEndian.PutUint32(childPreimage[25:29], 1)
	binary.LittleEndian.PutUint32(
		childPreimage[29:33],
		runtimeabi.MemrtTerminalChildReceiptBytesV1,
	)
	copy(childPreimage[33:65], childReceiptDigest[:])
	childRoot := sha256.Sum256(childPreimage)

	ownerWire := runtimeTrustRetainedIslandOwnerWireV1(
		result.backingBase,
		islandSemanticLayout,
	)
	contentDigest := sha256.Sum256(ownerWire)
	terminalProof := make([]byte, runtimeabi.MemrtExternalOwnerTerminalProofBytesV1)
	binary.LittleEndian.PutUint32(terminalProof[0:4], 1)
	binary.LittleEndian.PutUint32(
		terminalProof[4:8],
		runtimeabi.MemrtExternalOwnerTerminalProofBytesV1,
	)
	binary.LittleEndian.PutUint32(
		terminalProof[8:12],
		uint32(runtimeabi.MemrtExternalOwnerIslandV1),
	)
	binary.LittleEndian.PutUint32(terminalProof[12:16], 1)
	binary.LittleEndian.PutUint64(terminalProof[16:24], 1)
	binary.LittleEndian.PutUint64(terminalProof[24:32], 1)
	binary.LittleEndian.PutUint64(terminalProof[32:40], result.islandOwnerBase)
	binary.LittleEndian.PutUint64(
		terminalProof[40:48],
		uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2),
	)
	copy(terminalProof[48:80], islandOwnerLayout[:])
	copy(terminalProof[80:112], contentDigest[:])
	copy(terminalProof[112:144], childRoot[:])
	copy(terminalProof[144:176], islandSemanticLayout[:])
	binary.LittleEndian.PutUint32(terminalProof[188:192], 1)
	terminalDigest := sha256.Sum256(terminalProof)

	const freezeSetEvidenceOffsetV1 = 128
	const freezeSetIslandReceiptOffsetV1 = 192 + 3*128
	islandReceiptStart := freezeSetEvidenceOffsetV1 + freezeSetIslandReceiptOffsetV1
	islandReceipt := result.evidence[islandReceiptStart : islandReceiptStart+128]
	if binary.LittleEndian.Uint32(islandReceipt[0:4]) != 1 ||
		binary.LittleEndian.Uint32(islandReceipt[4:8]) != 128 ||
		binary.LittleEndian.Uint32(islandReceipt[8:12]) !=
			uint32(runtimeabi.MemrtExternalOwnerIslandV1) ||
		binary.LittleEndian.Uint32(islandReceipt[12:16]) != 1 ||
		binary.LittleEndian.Uint64(islandReceipt[16:24]) != 1 ||
		binary.LittleEndian.Uint64(islandReceipt[24:32]) != 1 ||
		binary.LittleEndian.Uint64(islandReceipt[32:40]) != result.islandOwnerBase ||
		binary.LittleEndian.Uint64(islandReceipt[40:48]) !=
			uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2) ||
		!bytes.Equal(islandReceipt[48:80], islandOwnerLayout[:]) ||
		!bytes.Equal(islandReceipt[80:112], terminalDigest[:]) ||
		binary.LittleEndian.Uint32(islandReceipt[124:128]) != 1 {
		t.Fatalf("combined retained-Island freeze receipt is invalid: %x", islandReceipt)
	}
	assertRuntimeTrustKernelCombinedHandleOneTerminalProofV1(
		t,
		result.evidence,
		configuration,
	)
}

func assertRuntimeTrustKernelCombinedHandleOneTerminalProofV1(
	t *testing.T,
	evidence []byte,
	configuration []byte,
) {
	t.Helper()
	if len(evidence) != elf.LifecycleEvidenceLogicalV1 || len(configuration) != 512 {
		t.Fatalf(
			"combined handle-one evidence/configuration bytes = %d/%d",
			len(evidence),
			len(configuration),
		)
	}
	const freezeSetOffsetV1 = 128
	const freezeSetHeaderBytesV1 = 192
	receiptAt := func(slot int) []byte {
		start := freezeSetOffsetV1 + freezeSetHeaderBytesV1 + slot*128
		return evidence[start : start+128]
	}
	runtimeReceipt := receiptAt(2)
	islandReceipt := receiptAt(3)
	requestReceipt := receiptAt(4)
	if binary.LittleEndian.Uint32(runtimeReceipt[8:12]) !=
		uint32(runtimeabi.MemrtExternalOwnerRuntimeV1) ||
		binary.LittleEndian.Uint32(runtimeReceipt[124:128]) != 1 {
		t.Fatalf("combined Runtime receipt is invalid: %x", runtimeReceipt)
	}
	var upstream runtimeabi.KernelCombinedTerminalProofV1
	upstream.RequestBase = binary.LittleEndian.Uint64(requestReceipt[32:40])
	upstream.IslandBase = binary.LittleEndian.Uint64(islandReceipt[32:40])
	upstream.RuntimeBase = binary.LittleEndian.Uint64(runtimeReceipt[32:40])
	copy(upstream.RequestLayoutDigest[:], requestReceipt[48:80])
	copy(upstream.IslandLayoutDigest[:], islandReceipt[48:80])
	copy(upstream.RuntimeLayoutDigest[:], runtimeReceipt[48:80])
	upstreamDigest, err := upstream.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	var combinedContract [32]byte
	copy(combinedContract[:], configuration[336:368])
	if upstreamDigest == combinedContract {
		t.Fatal("handle-one upstream proof aliases the KERNEL_COMBINED contract digest")
	}

	runtimeOwnerMapping := make([]byte, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2)
	if err := runtimeabi.InitializeRuntimeDomainOwnerFreeRowsV1(runtimeOwnerMapping); err != nil {
		t.Fatal(err)
	}
	runtimeRow := runtimeOwnerMapping[:runtimeabi.RuntimeDomainOwnerSlotBytesV1]
	binary.LittleEndian.PutUint32(
		runtimeRow[0:4],
		uint32(runtimeabi.RuntimeDomainOwnerQuiescingV1),
	)
	binary.LittleEndian.PutUint64(runtimeRow[8:16], 1)
	copy(runtimeRow[32:64], combinedContract[:])
	child, err := runtimeabi.BuildRuntimeHandleTerminalReceiptV1(
		1,
		uint32(tobj.ObjectContractKernelCombinedV1),
		1,
		binary.LittleEndian.Uint64(runtimeReceipt[24:32]),
		runtimeRow,
		upstreamDigest,
	)
	if err != nil {
		t.Fatal(err)
	}
	childRoot, err := runtimeabi.MemrtTerminalChildMerkleRootV1(
		runtimeabi.MemrtExternalOwnerRuntimeV1,
		[]runtimeabi.MemrtTerminalChildReceiptV1{child},
	)
	if err != nil {
		t.Fatal(err)
	}
	var layoutDigest [32]byte
	copy(layoutDigest[:], runtimeReceipt[48:80])
	var semanticDigest [32]byte
	copy(semanticDigest[:], configuration[400:432])
	outer := runtimeabi.MemrtExternalOwnerTerminalProofV1{
		Class:                  runtimeabi.MemrtExternalOwnerRuntimeV1,
		Flags:                  runtimeabi.MemrtTerminalProofReadOnlySealedV1,
		LifecycleGeneration:    1,
		MappingGeneration:      binary.LittleEndian.Uint64(runtimeReceipt[24:32]),
		MappingBase:            binary.LittleEndian.Uint64(runtimeReceipt[32:40]),
		MappingBytes:           binary.LittleEndian.Uint64(runtimeReceipt[40:48]),
		LayoutDigest:           layoutDigest,
		MappingContentDigest:   sha256.Sum256(runtimeOwnerMapping),
		ChildReceiptMerkleRoot: childRoot,
		SemanticContractDigest: semanticDigest,
		ChildReceiptCount:      1,
	}
	outerWire, err := outer.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	outerDigest := sha256.Sum256(outerWire)
	if !bytes.Equal(runtimeReceipt[80:112], outerDigest[:]) {
		t.Fatalf(
			"combined Runtime terminal proof digest = %x, want %x",
			runtimeReceipt[80:112],
			outerDigest,
		)
	}
}

func TestRuntimeObjectManifestV1KernelMemrtAuthenticatesRetiredRequestOwnerTerminalProofNative(
	t *testing.T,
) {
	image := runtimeTrustKernelCombinedRetiredRequestOwnerImageV1(t)
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	dataVAddr := uint64(elf.LinuxX64BaseVaddr + layout.DataOffset)
	evidenceVAddr := uint64(elf.LinuxX64BaseVaddr + layout.LifecycleEvidenceOffset)
	// The successor aligns the private process root to a page: see the
	// retained-Island proof above for the full Data shape.
	const memoryStatusPathOffsetV1 = runtimeabi.MemoryRuntimeProcessRootAlignmentV1 - 1 + 16_384
	statusPath := []byte("/proc/self/status\x00")
	statusAt := bytes.Index(image.Data, statusPath)
	if statusAt < memoryStatusPathOffsetV1 ||
		bytes.Index(image.Data[statusAt+1:], statusPath) >= 0 {
		t.Fatalf("combined retired-Request Memory status path offset = %d", statusAt)
	}
	rootSlotVAddr := dataVAddr + uint64(statusAt-memoryStatusPathOffsetV1)
	if rootSlotVAddr%8 != 0 {
		t.Fatalf("combined retired-Request root slot = %#x", rootSlotVAddr)
	}

	if image.Lifecycle == nil {
		t.Fatal("combined retired-Request image lacks lifecycle metadata")
	}
	configurationAt := int(image.Lifecycle.ConfigurationRDataOffset)
	if configurationAt < 0 || configurationAt+512 > len(image.RData) {
		t.Fatalf("combined retired-Request configuration offset = %d", configurationAt)
	}
	configuration := append([]byte(nil), image.RData[configurationAt:configurationAt+512]...)
	var requestSemanticDigest [32]byte
	copy(requestSemanticDigest[:], configuration[400:432])
	if requestSemanticDigest == [32]byte{} {
		t.Fatal("combined retired-Request semantic digest is zero")
	}

	rowCount := int(binary.LittleEndian.Uint32(image.RData[:4]))
	if rowCount <= 0 || 16+rowCount*40 > len(image.RData) {
		t.Fatalf("combined retired-Request object-contract rows = %d", rowCount)
	}
	var requestOwnerLayout [32]byte
	for row := 0; row < rowCount; row++ {
		offset := 16 + row*40
		if tobj.ObjectContractKindV1(binary.LittleEndian.Uint32(
			image.RData[offset:offset+4],
		)) == tobj.ObjectContractRequestOwnerLayoutV1 {
			copy(requestOwnerLayout[:], image.RData[offset+8:offset+40])
			break
		}
	}
	if requestOwnerLayout == [32]byte{} {
		t.Fatal("combined retired-Request owner layout digest is absent")
	}

	path := t.TempDir() + "/combined-retired-request-terminal-proof"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	result := runtimeTrustRunKernelCombinedRetiredRequestOwnerV1(
		t,
		path,
		rootSlotVAddr,
		evidenceVAddr,
		requestOwnerLayout,
	)
	if result.exitCode != 0 || result.signal != 0 {
		t.Fatalf(
			"combined retired-Request status exit=%d signal=%v output=%q",
			result.exitCode,
			result.signal,
			result.output,
		)
	}
	if !result.mutated || !result.sawEvidenceStop ||
		len(result.evidence) != elf.LifecycleEvidenceLogicalV1 {
		t.Fatalf(
			"combined retired-Request mutation/evidence/bytes = %t/%t/%d",
			result.mutated,
			result.sawEvidenceStop,
			len(result.evidence),
		)
	}

	ownerWire := runtimeTrustRetiredRequestOwnerWireV1(requestOwnerLayout)
	contentDigest := sha256.Sum256(ownerWire)
	terminalProof := make([]byte, runtimeabi.MemrtExternalOwnerTerminalProofBytesV1)
	binary.LittleEndian.PutUint32(terminalProof[0:4], 1)
	binary.LittleEndian.PutUint32(
		terminalProof[4:8],
		runtimeabi.MemrtExternalOwnerTerminalProofBytesV1,
	)
	binary.LittleEndian.PutUint32(
		terminalProof[8:12],
		uint32(runtimeabi.MemrtExternalOwnerRequestV1),
	)
	binary.LittleEndian.PutUint32(terminalProof[12:16], 1)
	binary.LittleEndian.PutUint64(terminalProof[16:24], 1)
	binary.LittleEndian.PutUint64(terminalProof[24:32], 1)
	binary.LittleEndian.PutUint64(terminalProof[32:40], result.requestOwnerBase)
	binary.LittleEndian.PutUint64(
		terminalProof[40:48],
		uint64(runtimeabi.MemoryTypedOwnerRequestMappingBytesV2),
	)
	copy(terminalProof[48:80], requestOwnerLayout[:])
	copy(terminalProof[80:112], contentDigest[:])
	copy(terminalProof[144:176], requestSemanticDigest[:])
	terminalDigest := sha256.Sum256(terminalProof)

	const freezeSetEvidenceOffsetV1 = 128
	const freezeSetRequestReceiptOffsetV1 = 192 + 4*128
	requestReceiptStart := freezeSetEvidenceOffsetV1 + freezeSetRequestReceiptOffsetV1
	requestReceipt := result.evidence[requestReceiptStart : requestReceiptStart+128]
	if binary.LittleEndian.Uint32(requestReceipt[0:4]) != 1 ||
		binary.LittleEndian.Uint32(requestReceipt[4:8]) != 128 ||
		binary.LittleEndian.Uint32(requestReceipt[8:12]) !=
			uint32(runtimeabi.MemrtExternalOwnerRequestV1) ||
		binary.LittleEndian.Uint32(requestReceipt[12:16]) != 1 ||
		binary.LittleEndian.Uint64(requestReceipt[16:24]) != 1 ||
		binary.LittleEndian.Uint64(requestReceipt[24:32]) != 1 ||
		binary.LittleEndian.Uint64(requestReceipt[32:40]) != result.requestOwnerBase ||
		binary.LittleEndian.Uint64(requestReceipt[40:48]) !=
			uint64(runtimeabi.MemoryTypedOwnerRequestMappingBytesV2) ||
		!bytes.Equal(requestReceipt[48:80], requestOwnerLayout[:]) ||
		!bytes.Equal(requestReceipt[80:112], terminalDigest[:]) ||
		binary.LittleEndian.Uint32(requestReceipt[124:128]) != 1 {
		t.Fatalf("combined retired-Request freeze receipt is invalid: %x", requestReceipt)
	}
}

type runtimeTrustKernelCombinedRetiredRequestResultV1 struct {
	exitCode         int
	signal           syscall.Signal
	mutated          bool
	sawEvidenceStop  bool
	requestOwnerBase uint64
	evidence         []byte
	output           string
}

func runtimeTrustKernelCombinedRetiredRequestOwnerImageV1(t *testing.T) *elf.Image {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.MovEaxImm32(uint32(syscall.SYS_GETPID))
	e.Syscall()
	e.Emit(0x89, 0xc7) // mov edi,eax
	e.MovEsiImm32(uint32(syscall.SIGSTOP))
	e.MovEaxImm32(uint32(syscall.SYS_KILL))
	e.Syscall()
	e.TestEaxEax()
	failure := e.JnzRel32()
	e.XorEaxEax()
	e.Emit(0xc3)
	failureAt := len(e.Buf)
	e.MovEaxImm32(1)
	e.Emit(0xc3)
	if err := x64.PatchRel32(e.Buf, failure, failureAt); err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-retired-request-terminal-proof",
		RequirementProfile: &profile,
		Code:               e.Buf,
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
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func runtimeTrustRunKernelCombinedRetiredRequestOwnerV1(
	t *testing.T,
	path string,
	rootSlotVAddr uint64,
	evidenceVAddr uint64,
	requestOwnerLayout [32]byte,
) runtimeTrustKernelCombinedRetiredRequestResultV1 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	outputPath := t.TempDir() + "/output"
	output, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, output, output},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		_ = output.Close()
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() {
		_ = process.Kill()
	})
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
		_ = output.Close()
	}()

	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatalf("combined retired-Request initial wait: %v", err)
	}
	if !status.Stopped() {
		t.Fatalf("combined retired-Request initial ptrace status = %v", status)
	}
	result := runtimeTrustKernelCombinedRetiredRequestResultV1{exitCode: -1}
	resumeSignal := 0
	for {
		if err := syscall.PtraceCont(process.Pid, resumeSignal); err != nil {
			t.Fatalf("combined retired-Request ptrace resume after %v: %v", status, err)
		}
		resumeSignal = 0
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatalf("combined retired-Request ptrace wait: %v", err)
		}
		if status.Exited() {
			result.exitCode = status.ExitStatus()
			finished = true
			break
		}
		if status.Signaled() {
			result.signal = status.Signal()
			finished = true
			break
		}
		if !status.Stopped() {
			t.Fatalf("combined retired-Request ptrace status = %v", status)
		}
		if status.StopSignal() != syscall.SIGSTOP {
			if status.StopSignal() != syscall.SIGTRAP {
				resumeSignal = int(status.StopSignal())
			}
			continue
		}
		if !result.mutated {
			rootSlot := runtimeTrustPtraceReadV1(t, process.Pid, rootSlotVAddr, 8)
			rootVAddr := binary.LittleEndian.Uint64(rootSlot)
			if rootVAddr == 0 || rootVAddr%64 != 0 {
				t.Fatalf("combined retired-Request root = %#x", rootVAddr)
			}
			rootHeader := runtimeTrustPtraceReadV1(t, process.Pid, rootVAddr, 16)
			if binary.LittleEndian.Uint32(rootHeader[0:4]) != 2 ||
				binary.LittleEndian.Uint32(rootHeader[4:8]) != 16_384 ||
				binary.LittleEndian.Uint32(rootHeader[8:12]) != 2 {
				t.Fatalf("combined retired-Request root header is invalid: %x", rootHeader)
			}
			const typedDirectoryOffsetV1 = 12_288
			directory := runtimeTrustPtraceReadV1(
				t,
				process.Pid,
				rootVAddr+typedDirectoryOffsetV1,
				32,
			)
			if binary.LittleEndian.Uint64(directory[8:16]) != 1<<32|1 ||
				binary.LittleEndian.Uint64(directory[24:32]) != 0x0e {
				t.Fatalf("combined retired-Request directory is invalid: %x", directory)
			}
			const requestEntryOffsetV1 = typedDirectoryOffsetV1 + 128 + 1*96
			requestEntry := runtimeTrustPtraceReadV1(
				t,
				process.Pid,
				rootVAddr+requestEntryOffsetV1,
				96,
			)
			if binary.LittleEndian.Uint64(requestEntry[0:8]) != 1<<32|2 ||
				binary.LittleEndian.Uint32(requestEntry[8:12]) != 2 ||
				binary.LittleEndian.Uint32(requestEntry[12:16]) != 0x8 ||
				binary.LittleEndian.Uint64(requestEntry[24:32]) != 1 ||
				binary.LittleEndian.Uint32(requestEntry[32:36]) != 4_194_304 ||
				binary.LittleEndian.Uint32(requestEntry[36:40]) != 64 ||
				binary.LittleEndian.Uint32(requestEntry[40:44]) != 65_536 ||
				binary.LittleEndian.Uint32(requestEntry[44:48]) != 0 ||
				binary.LittleEndian.Uint32(requestEntry[48:52]) != 8 ||
				binary.LittleEndian.Uint32(requestEntry[52:56]) != 48 ||
				binary.LittleEndian.Uint32(requestEntry[56:60]) != 56 ||
				binary.LittleEndian.Uint32(requestEntry[60:64]) != 2 {
				t.Fatalf("combined retired-Request directory entry is invalid: %x", requestEntry)
			}
			rowsBase := binary.LittleEndian.Uint64(requestEntry[16:24])
			if rowsBase < 4096 || rowsBase%4096 != 0 {
				t.Fatalf("combined retired-Request rows base = %#x", rowsBase)
			}
			result.requestOwnerBase = rowsBase - 4096
			ownerWire := runtimeTrustRetiredRequestOwnerWireV1(requestOwnerLayout)
			runtimeTrustPtraceWriteV1(
				t,
				process.Pid,
				result.requestOwnerBase,
				ownerWire[:4096+64],
			)
			result.mutated = true
			continue
		}
		if result.sawEvidenceStop {
			t.Fatal("combined retired-Request observed duplicate evidence stop")
		}
		result.evidence = runtimeTrustPtraceReadV1(
			t,
			process.Pid,
			evidenceVAddr,
			elf.LifecycleEvidenceLogicalV1,
		)
		result.sawEvidenceStop = true
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	outputBytes, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	result.output = string(outputBytes)
	return result
}

func runtimeTrustRetiredRequestOwnerWireV1(layoutDigest [32]byte) []byte {
	wire := make([]byte, runtimeabi.MemoryTypedOwnerRequestMappingBytesV2)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], 4096)
	binary.LittleEndian.PutUint32(wire[8:12], 2)
	binary.LittleEndian.PutUint32(wire[12:16], 64)
	binary.LittleEndian.PutUint32(wire[16:20], 65_536)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	binary.LittleEndian.PutUint32(wire[32:36], 1)
	binary.LittleEndian.PutUint64(wire[48:56], 1)
	binary.LittleEndian.PutUint64(wire[56:64], 1)
	binary.LittleEndian.PutUint32(wire[64:68], 16)
	copy(wire[72:104], layoutDigest[:])
	row := wire[4096 : 4096+64]
	binary.LittleEndian.PutUint32(row[0:4], 4)
	binary.LittleEndian.PutUint64(row[8:16], 1)
	return wire
}

type runtimeTrustKernelCombinedRetainedIslandResultV1 struct {
	exitCode        int
	signal          syscall.Signal
	mutated         bool
	sawEvidenceStop bool
	backingBase     uint64
	islandOwnerBase uint64
	planPrefix      []byte
	evidence        []byte
	output          string
}

func runtimeTrustKernelCombinedRetainedIslandImageV1(t *testing.T) *elf.Image {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.Emit(0x53) // push rbx
	e.MovEaxImm32(uint32(syscall.SYS_MMAP))
	e.MovEdiImm32(0)
	e.MovEsiImm32(8192)
	e.MovEdxImm32(syscall.PROT_READ | syscall.PROT_WRITE)
	e.MovR10dImm32(syscall.MAP_PRIVATE | syscall.MAP_ANON)
	e.MovR8dImm32(^uint32(0))
	e.MovR9dImm32(0)
	e.Syscall()
	e.CmpRaxImm32(-4095)
	failures := []int{e.JaeRel32()}
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	failures = append(failures, e.JnzRel32())
	e.Emit(0x48, 0x89, 0xc3) // mov rbx,rax
	e.MovEaxImm32(uint32(syscall.SYS_GETPID))
	e.Syscall()
	e.Emit(0x89, 0xc7) // mov edi,eax
	e.MovEsiImm32(uint32(syscall.SIGSTOP))
	e.MovEaxImm32(uint32(syscall.SYS_KILL))
	e.Syscall()
	e.TestEaxEax()
	failures = append(failures, e.JnzRel32())
	e.Emit(0x48, 0x89, 0xdf) // mov rdi,rbx
	e.MovEsiImm32(8192)
	e.MovEdxImm32(syscall.PROT_NONE)
	e.MovEaxImm32(uint32(syscall.SYS_MPROTECT))
	e.Syscall()
	e.TestEaxEax()
	failures = append(failures, e.JnzRel32())
	e.XorEaxEax()
	e.Emit(0x5b, 0xc3) // pop rbx; ret
	failureAt := len(e.Buf)
	e.MovEaxImm32(1)
	e.Emit(0x5b, 0xc3) // pop rbx; ret
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			t.Fatal(err)
		}
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-retained-island-terminal-proof",
		RequirementProfile: &profile,
		Code:               e.Buf,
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
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func runtimeTrustRunKernelCombinedRetainedIslandV1(
	t *testing.T,
	path string,
	rootSlotVAddr uint64,
	planVAddr uint64,
	evidenceVAddr uint64,
	islandSemanticLayout [32]byte,
) runtimeTrustKernelCombinedRetainedIslandResultV1 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	outputPath := t.TempDir() + "/output"
	output, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, output, output},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		_ = output.Close()
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() {
		_ = process.Kill()
	})
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
		_ = output.Close()
	}()

	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatalf("combined retained-Island initial wait: %v", err)
	}
	if !status.Stopped() {
		t.Fatalf("combined retained-Island initial ptrace status = %v", status)
	}
	result := runtimeTrustKernelCombinedRetainedIslandResultV1{exitCode: -1}
	resumeSignal := 0
	for {
		if err := syscall.PtraceCont(process.Pid, resumeSignal); err != nil {
			t.Fatalf("combined retained-Island ptrace resume after %v: %v", status, err)
		}
		resumeSignal = 0
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatalf("combined retained-Island ptrace wait: %v", err)
		}
		if status.Exited() {
			result.exitCode = status.ExitStatus()
			finished = true
			break
		}
		if status.Signaled() {
			result.signal = status.Signal()
			finished = true
			break
		}
		if !status.Stopped() {
			t.Fatalf("combined retained-Island ptrace status = %v", status)
		}
		if status.StopSignal() != syscall.SIGSTOP {
			if status.StopSignal() != syscall.SIGTRAP {
				resumeSignal = int(status.StopSignal())
			}
			continue
		}
		if !result.mutated {
			var registers syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
				t.Fatalf("combined retained-Island registers: %v", err)
			}
			result.backingBase = registers.Rbx
			if result.backingBase == 0 || result.backingBase%4096 != 0 {
				t.Fatalf("combined retained-Island backing = %#x", result.backingBase)
			}
			rootSlot := runtimeTrustPtraceReadV1(t, process.Pid, rootSlotVAddr, 8)
			rootVAddr := binary.LittleEndian.Uint64(rootSlot)
			if rootVAddr == 0 || rootVAddr%64 != 0 {
				t.Fatalf("combined retained-Island root = %#x", rootVAddr)
			}
			rootHeader := runtimeTrustPtraceReadV1(t, process.Pid, rootVAddr, 32)
			if binary.LittleEndian.Uint32(rootHeader[0:4]) != 2 ||
				binary.LittleEndian.Uint32(rootHeader[4:8]) != 16_384 ||
				binary.LittleEndian.Uint32(rootHeader[8:12]) != 2 {
				t.Fatalf("combined retained-Island root header is invalid: %x", rootHeader[:16])
			}
			const typedDirectoryOffsetV1 = 12_288
			directory := runtimeTrustPtraceReadV1(
				t,
				process.Pid,
				rootVAddr+typedDirectoryOffsetV1,
				32,
			)
			if binary.LittleEndian.Uint32(directory[0:4]) != 2 ||
				binary.LittleEndian.Uint32(directory[4:8]) != 704 ||
				binary.LittleEndian.Uint64(directory[8:16]) != 1<<32|1 ||
				binary.LittleEndian.Uint32(directory[16:20]) != 6 ||
				binary.LittleEndian.Uint32(directory[20:24]) != 96 ||
				binary.LittleEndian.Uint64(directory[24:32]) != 0x0e {
				t.Fatalf("combined retained-Island directory is invalid: %x", directory)
			}
			const islandEntryOffsetV1 = typedDirectoryOffsetV1 + 128 + 2*96
			islandEntry := runtimeTrustPtraceReadV1(
				t,
				process.Pid,
				rootVAddr+islandEntryOffsetV1,
				96,
			)
			if binary.LittleEndian.Uint64(islandEntry[0:8]) != 1<<32|2 ||
				binary.LittleEndian.Uint32(islandEntry[8:12]) != 3 ||
				binary.LittleEndian.Uint32(islandEntry[12:16]) != 0x10 ||
				binary.LittleEndian.Uint64(islandEntry[24:32]) != 1 ||
				binary.LittleEndian.Uint32(islandEntry[32:36]) != 8_388_608 ||
				binary.LittleEndian.Uint32(islandEntry[36:40]) != 128 ||
				binary.LittleEndian.Uint32(islandEntry[40:44]) != 65_536 ||
				binary.LittleEndian.Uint32(islandEntry[44:48]) != 0 ||
				binary.LittleEndian.Uint32(islandEntry[48:52]) != 8 ||
				binary.LittleEndian.Uint32(islandEntry[52:56]) != 32 ||
				binary.LittleEndian.Uint32(islandEntry[56:60]) != 40 ||
				binary.LittleEndian.Uint32(islandEntry[60:64]) != 3 {
				t.Fatalf("combined retained-Island directory entry is invalid: %x", islandEntry)
			}
			rowsBase := binary.LittleEndian.Uint64(islandEntry[16:24])
			if rowsBase < 4096 || rowsBase%4096 != 0 {
				t.Fatalf("combined retained-Island rows base = %#x", rowsBase)
			}
			result.islandOwnerBase = rowsBase - 4096
			if result.islandOwnerBase == result.backingBase {
				t.Fatalf("combined retained-Island owner aliases backing at %#x", rowsBase)
			}
			ownerWire := runtimeTrustRetainedIslandOwnerWireV1(
				result.backingBase,
				islandSemanticLayout,
			)
			runtimeTrustPtraceWriteV1(
				t,
				process.Pid,
				result.islandOwnerBase,
				ownerWire[:4096+128],
			)
			for _, field := range []struct {
				offset uint64
				value  uint64
			}{
				{13_056, 8192},
				{13_064, 1},
				{13_072, 8192},
				{13_080, 1},
				{13_104, 1},
			} {
				var word [8]byte
				binary.LittleEndian.PutUint64(word[:], field.value)
				runtimeTrustPtraceWriteV1(
					t,
					process.Pid,
					rootVAddr+field.offset,
					word[:],
				)
			}
			result.mutated = true
			continue
		}
		if result.sawEvidenceStop {
			t.Fatal("combined retained-Island observed duplicate evidence stop")
		}
		result.planPrefix = runtimeTrustPtraceReadV1(
			t,
			process.Pid,
			planVAddr,
			64+runtimeabi.MemoryTeardownPlanEntryBytesV5,
		)
		result.evidence = runtimeTrustPtraceReadV1(
			t,
			process.Pid,
			evidenceVAddr,
			elf.LifecycleEvidenceLogicalV1,
		)
		result.sawEvidenceStop = true
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	outputBytes, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	result.output = string(outputBytes)
	return result
}

func runtimeTrustRetainedIslandOwnerWireV1(
	backingBase uint64,
	islandSemanticLayout [32]byte,
) []byte {
	wire := make([]byte, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], 4096)
	binary.LittleEndian.PutUint32(wire[8:12], 3)
	binary.LittleEndian.PutUint32(wire[12:16], 128)
	binary.LittleEndian.PutUint32(wire[16:20], 65_536)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	binary.LittleEndian.PutUint32(wire[40:44], 1)
	binary.LittleEndian.PutUint64(wire[48:56], 1)
	binary.LittleEndian.PutUint64(wire[56:64], 1)
	binary.LittleEndian.PutUint32(wire[64:68], 96)
	copy(wire[72:104], islandSemanticLayout[:])
	row := wire[4096 : 4096+128]
	binary.LittleEndian.PutUint32(row[0:4], 5)
	binary.LittleEndian.PutUint64(row[8:16], 1)
	binary.LittleEndian.PutUint64(row[16:24], 1)
	binary.LittleEndian.PutUint64(row[24:32], 4096)
	binary.LittleEndian.PutUint64(row[48:56], backingBase)
	binary.LittleEndian.PutUint64(row[56:64], 8192)
	binary.LittleEndian.PutUint64(row[64:72], 1<<32|1)
	binary.LittleEndian.PutUint64(row[80:88], 1<<63)
	binary.LittleEndian.PutUint64(row[88:96], 3<<32|4096)
	binary.LittleEndian.PutUint64(row[104:112], 1)
	binary.LittleEndian.PutUint64(row[112:120], 8192)
	return wire
}

func runtimeTrustPtraceReadV1(t *testing.T, pid int, address uint64, size int) []byte {
	t.Helper()
	if size <= 0 || size%8 != 0 || address%8 != 0 {
		t.Fatalf("ptrace read address/size = %#x/%d", address, size)
	}
	result := make([]byte, size)
	for offset := 0; offset < size; offset += 8 {
		count, err := syscall.PtracePeekData(
			pid,
			uintptr(address+uint64(offset)),
			result[offset:offset+8],
		)
		if err != nil || count != 8 {
			t.Fatalf("ptrace read at %#x = %d, %v", address+uint64(offset), count, err)
		}
	}
	return result
}

func runtimeTrustPtraceWriteV1(t *testing.T, pid int, address uint64, value []byte) {
	t.Helper()
	if len(value) == 0 || len(value)%8 != 0 || address%8 != 0 {
		t.Fatalf("ptrace write address/size = %#x/%d", address, len(value))
	}
	for offset := 0; offset < len(value); offset += 8 {
		count, err := syscall.PtracePokeData(
			pid,
			uintptr(address+uint64(offset)),
			value[offset:offset+8],
		)
		if err != nil || count != 8 {
			t.Fatalf("ptrace write at %#x = %d, %v", address+uint64(offset), count, err)
		}
	}
}

type runtimeTrustKernelCombinedMprotectResultV1 struct {
	exitCode               int
	signal                 syscall.Signal
	targetMprotectAttempts int
	output                 string
}

func runtimeTrustTraceKernelCombinedMprotectV1(
	t *testing.T,
	path string,
	targetBytes uint64,
) runtimeTrustKernelCombinedMprotectResultV1 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	outputPath := t.TempDir() + "/output"
	output, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, output, output},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		_ = output.Close()
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() {
		_ = process.Kill()
	})
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
		_ = output.Close()
	}()

	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatalf("external owner extent alias initial wait: %v", err)
	}
	if !status.Stopped() {
		t.Fatalf("external owner extent alias initial ptrace status = %v", status)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatalf("external owner extent alias ptrace options: %v", err)
	}
	result := runtimeTrustKernelCombinedMprotectResultV1{exitCode: -1}
	atEntry := true
	signalToDeliver := 0
	for {
		if err := syscall.PtraceSyscall(process.Pid, signalToDeliver); err != nil {
			t.Fatalf("external owner extent alias ptrace resume after %v: %v", status, err)
		}
		signalToDeliver = 0
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatalf("external owner extent alias ptrace wait: %v", err)
		}
		if status.Exited() {
			result.exitCode = status.ExitStatus()
			finished = true
			break
		}
		if status.Signaled() {
			result.signal = status.Signal()
			finished = true
			break
		}
		if !status.Stopped() {
			t.Fatalf("external owner extent alias ptrace status = %v", status)
		}
		stopSignal := status.StopSignal()
		if int(stopSignal) == int(syscall.SIGTRAP)|0x80 {
			if atEntry {
				var registers syscall.PtraceRegs
				if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
					t.Fatalf("external owner extent alias ptrace get registers: %v", err)
				}
				if registers.Orig_rax == uint64(syscall.SYS_MPROTECT) &&
					registers.Rsi == targetBytes {
					result.targetMprotectAttempts++
				}
			}
			atEntry = !atEntry
			continue
		}
		if stopSignal != syscall.SIGTRAP && stopSignal != syscall.SIGSTOP {
			signalToDeliver = int(stopSignal)
		}
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	outputBytes, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	result.output = string(outputBytes)
	return result
}

func runtimeTrustKernelMemrtOwnerDigestFixtureV1(
	t *testing.T,
) (*elf.Image, runtimeTrustEntryStubV1) {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-owner-digest-fixture",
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
		t.Fatal(err)
	}
	stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64(60, 0)
	if err != nil {
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	if image.Lifecycle == nil {
		t.Fatal("combined image lacks lifecycle metadata")
	}
	return image, stub
}

func TestRuntimeObjectManifestV1KernelMemrtPostRootRetryNative(t *testing.T) {
	path, controlVAddr := runtimeTrustKernelCombinedLifecycleFixtureV1(t)
	for _, test := range []struct {
		name               string
		preFailures        int
		postFailures       int
		targetBytes        uint64
		wantExit           int
		wantAttempts       int
		wantPreRetryCount  uint32
		wantPostRetryCount uint32
		wantEvidenceStop   bool
	}{
		{
			name: "one failure recovers", postFailures: 1, wantExit: 0,
			wantAttempts: 2, wantPostRetryCount: 1, wantEvidenceStop: true,
		},
		{
			name: "island failure recovers", postFailures: 1,
			targetBytes: uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2),
			wantExit:    0, wantAttempts: 2, wantPostRetryCount: 1,
			wantEvidenceStop: true,
		},
		{
			name: "request failure recovers", postFailures: 1,
			targetBytes: uint64(runtimeabi.MemoryTypedOwnerRequestMappingBytesV2),
			wantExit:    0, wantAttempts: 2, wantPostRetryCount: 1,
			wantEvidenceStop: true,
		},
		{
			name: "sixty four failures recover", postFailures: 64, wantExit: 0,
			wantAttempts: 65, wantPostRetryCount: 64, wantEvidenceStop: true,
		},
		{
			name: "sixty fifth failure is fatal", postFailures: 65, wantExit: 70,
			wantAttempts: 65, wantPostRetryCount: 0, wantEvidenceStop: false,
		},
		{
			name:        "combined sixty four failures recover",
			preFailures: 63, postFailures: 1, wantExit: 0,
			wantAttempts: 2, wantPreRetryCount: 63, wantPostRetryCount: 1,
			wantEvidenceStop: true,
		},
		{
			name:        "combined sixty fifth failure is fatal",
			preFailures: 64, postFailures: 1, wantExit: 70,
			wantAttempts: 1, wantEvidenceStop: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			targetBytes := test.targetBytes
			if targetBytes == 0 {
				targetBytes = uint64(runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2)
			}
			result := runtimeTrustRunKernelCombinedPostRootFailuresV1(
				t,
				path,
				controlVAddr,
				test.preFailures,
				test.postFailures,
				targetBytes,
			)
			if result.exitCode != test.wantExit || result.signal != 0 {
				t.Fatalf(
					"combined post-root retry status exit=%d signal=%v stderr=%q",
					result.exitCode,
					result.signal,
					result.stderr,
				)
			}
			if result.preInjected != test.preFailures ||
				result.injected != test.postFailures ||
				result.targetAttempts != test.wantAttempts {
				t.Fatalf(
					"combined post-root retry pre/post/attempts = %d/%d/%d, want %d/%d/%d",
					result.preInjected,
					result.injected,
					result.targetAttempts,
					test.preFailures,
					test.postFailures,
					test.wantAttempts,
				)
			}
			if result.sawEvidenceStop != test.wantEvidenceStop {
				t.Fatalf("combined post-root evidence stop = %t", result.sawEvidenceStop)
			}
			if test.wantEvidenceStop {
				if result.preRetryCount != test.wantPreRetryCount ||
					result.postRetryCount != test.wantPostRetryCount ||
					result.externalCursor != 3 ||
					result.externalState != 4 ||
					result.externalLastErrno != 0 ||
					result.externalUnmapCount != 3 {
					t.Fatalf(
						"combined post-root authority pre/post/cursor/state/errno/unmap = %d/%d/%d/%d/%d/%d",
						result.preRetryCount,
						result.postRetryCount,
						result.externalCursor,
						result.externalState,
						result.externalLastErrno,
						result.externalUnmapCount,
					)
				}
				if result.externalSequence != uint64(14+4*test.postFailures) ||
					result.preDeadline == 0 ||
					result.preDeadline != result.postDeadline ||
					result.lastClock == 0 ||
					result.lastClock >= result.preDeadline {
					t.Fatalf(
						"combined post-root sequence/deadline/last = %d/%d/%d/%d",
						result.externalSequence,
						result.preDeadline,
						result.postDeadline,
						result.lastClock,
					)
				}
				if result.stderr != "" {
					t.Fatalf("combined post-root retry stderr = %q", result.stderr)
				}
			} else if result.stderr != "memrt_lifecycle_coordinator_error\n" {
				t.Fatalf("combined post-root exhaustion stderr = %q", result.stderr)
			}
		})
	}
}

type runtimeTrustKernelCombinedPostRootResultV1 struct {
	exitCode           int
	signal             syscall.Signal
	targetAttempts     int
	preInjected        int
	injected           int
	sawEvidenceStop    bool
	preRetryCount      uint32
	postRetryCount     uint32
	externalCursor     uint32
	externalState      uint32
	externalLastErrno  uint32
	externalUnmapCount uint32
	externalSequence   uint64
	preDeadline        uint64
	postDeadline       uint64
	lastClock          uint64
	stderr             string
}

func runtimeTrustKernelCombinedLifecycleFixtureV1(t *testing.T) (string, uint64) {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-post-root-retry",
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
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	controlVAddr := uint64(elf.LinuxX64BaseVaddr + layout.LifecycleControlOffset)
	path := t.TempDir() + "/combined-post-root-retry"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	return path, controlVAddr
}

func runtimeTrustRunKernelCombinedPostRootFailuresV1(
	t *testing.T,
	path string,
	controlVAddr uint64,
	preFailureCount int,
	postFailureCount int,
	targetBytes uint64,
) runtimeTrustKernelCombinedPostRootResultV1 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	stderrPath := t.TempDir() + "/stderr"
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, os.Stdout, stderr},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		_ = stderr.Close()
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() {
		_ = process.Kill()
	})
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
		_ = stderr.Close()
	}()

	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatalf("combined post-root initial wait: %v", err)
	}
	if !status.Stopped() {
		t.Fatalf("combined post-root initial ptrace status = %v", status)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatalf("combined post-root ptrace options: %v", err)
	}
	result := runtimeTrustKernelCombinedPostRootResultV1{exitCode: -1}
	atEntry := true
	munmapSyscall := false
	targetSyscall := false
	currentSyscall := uint64(0)
	signalToDeliver := 0
	for {
		if err := syscall.PtraceSyscall(process.Pid, signalToDeliver); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				if _, waitErr := syscall.Wait4(process.Pid, &status, 0, nil); waitErr != nil {
					t.Fatalf(
						"combined post-root ptrace terminal wait after %v: %v",
						status,
						waitErr,
					)
				}
				if status.Exited() {
					result.exitCode = status.ExitStatus()
					finished = true
					break
				}
				if status.Signaled() {
					result.signal = status.Signal()
					finished = true
					break
				}
			}
			t.Fatalf("combined post-root ptrace resume after %v: %v", status, err)
		}
		signalToDeliver = 0
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatalf("combined post-root ptrace wait: %v", err)
		}
		if status.Exited() {
			result.exitCode = status.ExitStatus()
			finished = true
			break
		}
		if status.Signaled() {
			result.signal = status.Signal()
			finished = true
			break
		}
		if !status.Stopped() {
			t.Fatalf("combined post-root ptrace status = %v", status)
		}
		stopSignal := status.StopSignal()
		if int(stopSignal) == int(syscall.SIGTRAP)|0x80 {
			var registers syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
				t.Fatalf("combined post-root ptrace get registers: %v", err)
			}
			if atEntry {
				currentSyscall = registers.Orig_rax
				munmapSyscall = currentSyscall == uint64(syscall.SYS_MUNMAP)
				targetSyscall = false
				if munmapSyscall {
					var control [8]byte
					count, peekErr := syscall.PtracePeekData(
						process.Pid,
						uintptr(controlVAddr),
						control[:],
					)
					if peekErr != nil || count != len(control) {
						t.Fatalf(
							"combined post-root control read = %d, %v",
							count,
							peekErr,
						)
					}
					const externalTeardownControlV1 = uint64(1<<16|1<<8) |
						uint64(runtimeabi.KernelMemrtLifecycleExternalTeardownV1)
					targetSyscall = binary.LittleEndian.Uint64(control[:]) ==
						externalTeardownControlV1 && registers.Rsi == targetBytes
				}
				if targetSyscall {
					result.targetAttempts++
				}
				atEntry = false
				continue
			}
			inject := false
			if targetSyscall && result.injected < postFailureCount {
				result.injected++
				inject = true
			} else if munmapSyscall && !targetSyscall && result.preInjected < preFailureCount {
				result.preInjected++
				inject = true
			}
			if inject {
				registers.Rax = ^uint64(syscall.EAGAIN - 1)
				if err := syscall.PtraceSetRegs(process.Pid, &registers); err != nil {
					t.Fatalf("combined post-root ptrace set registers: %v", err)
				}
			}
			atEntry = true
			continue
		}
		if stopSignal == syscall.SIGSTOP {
			result.sawEvidenceStop = true
			var authority [64]byte
			for offset := 0; offset < len(authority); offset += 8 {
				if count, err := syscall.PtracePeekData(
					process.Pid,
					uintptr(controlVAddr+176+uint64(offset)),
					authority[offset:offset+8],
				); err != nil || count != 8 {
					t.Fatalf("combined post-root authority read at %d = %d, %v", offset, count, err)
				}
			}
			result.externalCursor = binary.LittleEndian.Uint32(authority[0:4])
			result.externalState = binary.LittleEndian.Uint32(authority[4:8])
			result.externalLastErrno = binary.LittleEndian.Uint32(authority[8:12])
			result.externalUnmapCount = binary.LittleEndian.Uint32(authority[12:16])
			result.externalSequence = binary.LittleEndian.Uint64(authority[16:24])
			result.preRetryCount = binary.LittleEndian.Uint32(authority[24:28])
			result.preDeadline = binary.LittleEndian.Uint64(authority[32:40])
			result.postRetryCount = binary.LittleEndian.Uint32(authority[40:44])
			result.postDeadline = binary.LittleEndian.Uint64(authority[48:56])
			result.lastClock = binary.LittleEndian.Uint64(authority[56:64])
			continue
		}
		if stopSignal != syscall.SIGTRAP {
			signalToDeliver = int(stopSignal)
		}
	}
	if err := stderr.Close(); err != nil {
		t.Fatal(err)
	}
	stderrBytes, err := os.ReadFile(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	result.stderr = string(stderrBytes)
	return result
}

func TestRuntimeObjectManifestV1EntryRunsTrustedLifecycleAroundMainNative(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "trusted-lifecycle-entry-native",
		RequirementProfile: &profile,
		Code:               []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 1,
			Name: runtimeabi.MemoryRuntimeTrimV2Symbol,
		}},
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		[]*tobj.Object{mainObject, provider},
		"main",
		runtimeobjecttrust.ProfileStandalone,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/trusted-lifecycle-entry"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("trusted lifecycle entry timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("trusted lifecycle entry: %v, output %q", err, output)
	}
}
