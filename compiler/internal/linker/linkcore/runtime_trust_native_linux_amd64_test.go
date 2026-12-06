package linkcore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1TrustedCoordinatorSealsLifecycleVMAsNative(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"plan", "evidence", "control"} {
		t.Run(target, func(t *testing.T) {
			stub, enterAt, shutdownAt, targetAddressAt := runtimeTrustCoordinatorSealProbeV1()
			plan, err := PrepareRuntimeTrustPlanV1(
				runtimeobjecttrust.ProfileStandalone,
				runtimeTrustProviderFixtureV1(t),
			)
			if err != nil {
				t.Fatal(err)
			}
			profile := make([]byte, elf.LifecycleProfileBytesV1)
			binary.LittleEndian.PutUint32(profile[0:4], 1)
			binary.LittleEndian.PutUint32(profile[4:8], elf.LifecycleProfileBytesV1)
			binary.LittleEndian.PutUint32(
				profile[8:12],
				uint32(runtimeobjecttrust.ProfileStandalone),
			)
			configuration, capabilityUnion := runtimeTrustStandaloneConfigurationV1(t)
			layout, err := plan.SectionLayoutV1(len(stub), 0, 0, profile, configuration)
			if err != nil {
				t.Fatal(err)
			}
			imageLayout := elf.LinuxX64LayoutV8(
				layout.CodeBytes,
				layout.RDataBytes,
				layout.DataBytes,
				true,
			)
			addresses := map[string]uint64{
				"control":  uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleControlOffset),
				"evidence": uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleEvidenceOffset),
				"plan":     uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecyclePlanOffset),
			}
			binary.LittleEndian.PutUint64(
				stub[targetAddressAt:targetAddressAt+8],
				addresses[target],
			)
			linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
				Code: stub, ProfileBytes: profile, ConfigurationBytes: configuration,
				CodeVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.CodeOffset),
				RDataVAddr:            uint64(elf.LinuxX64BaseVaddr + imageLayout.RDataOffset),
				DataVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.DataOffset),
				ControlVAddr:          addresses["control"],
				EvidenceVAddr:         addresses["evidence"],
				PlanVAddr:             addresses["plan"],
				CapabilityUnionDigest: capabilityUnion,
				EntryStubPatches: &RuntimeTrustEntryStubPatchesV1{
					EnterAt: enterAt, ShutdownAt: shutdownAt,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			path := t.TempDir() + "/trusted-coordinator-seal-" + target
			if err := elf.WriteELF64LinuxX64(path, &elf.Image{
				Code: linked.Code, RData: linked.RData, Data: linked.Data,
				LifecycleV1: true,
				Lifecycle: &elf.LifecycleMetadataV1{
					ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
					ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
					FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
					ManifestDigest:           linked.ManifestDigest,
					CapabilityUnionDigest:    linked.CapabilityUnionDigest,
				},
			}); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("native %s seal probe timed out: %v", target, ctx.Err())
			}
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) {
				t.Fatalf(
					"native %s seal write was not rejected: err=%v output=%q",
					target,
					err,
					output,
				)
			}
			status, ok := exitError.Sys().(syscall.WaitStatus)
			if !ok || !status.Signaled() ||
				(status.Signal() != syscall.SIGSEGV && status.Signal() != syscall.SIGBUS) {
				t.Fatalf("native %s seal write status = %v, output %q", target, status, output)
			}
		})
	}
}

func TestRuntimeObjectManifestV1TrustedCoordinatorBuildsSealedPlanReceiptNative(t *testing.T) {
	fixture := runtimeTrustCoordinatorPlanReceiptFixtureV1(t)
	path := fixture.path
	configuration := fixture.configuration
	planVAddr := fixture.planVAddr
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).Output()
	if ctx.Err() != nil {
		t.Fatalf("native plan receipt probe timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native plan receipt probe: %v (output bytes %d)", err, len(output))
	}
	if len(output) != runtimeabi.MemoryTeardownPlanBytesV5+elf.LifecycleEvidenceLogicalV1+256+192 {
		t.Fatalf("native plan receipt bytes = %d", len(output))
	}
	wire := output[:runtimeabi.MemoryTeardownPlanBytesV5]
	evidenceStart := runtimeabi.MemoryTeardownPlanBytesV5
	evidenceEnd := evidenceStart + elf.LifecycleEvidenceLogicalV1
	evidence := output[evidenceStart:evidenceEnd]
	receipt := evidence[:128]
	configurationDigest := sha256.Sum256(configuration)
	if binary.LittleEndian.Uint32(wire[0:4]) != 5 ||
		binary.LittleEndian.Uint32(wire[4:8]) != runtimeabi.MemoryTeardownPlanBytesV5 ||
		binary.LittleEndian.Uint64(wire[16:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 ||
		!bytes.Equal(wire[32:64], configurationDigest[:]) {
		t.Fatalf("native PlanV5 header is invalid: %x", wire[:64])
	}
	entryCount := binary.LittleEndian.Uint32(wire[8:12])
	serialized := binary.LittleEndian.Uint32(wire[12:16])
	if entryCount < 2 || entryCount > runtimeabi.MemoryTeardownPlanCapacityEntriesV5 ||
		serialized != runtimeabi.MemoryTeardownPlanHeaderBytesV5+
			entryCount*runtimeabi.MemoryTeardownPlanEntryBytesV5 {
		t.Fatalf("native PlanV5 count/serialized = %d/%d", entryCount, serialized)
	}
	presentStages := [9]bool{}
	for index := uint32(0); index < entryCount; index++ {
		offset := runtimeabi.MemoryTeardownPlanHeaderBytesV5 +
			int(index)*runtimeabi.MemoryTeardownPlanEntryBytesV5
		stage := binary.LittleEndian.Uint32(wire[offset+8 : offset+12])
		if stage > 8 {
			t.Fatalf("native PlanV5 stage = %d", stage)
		}
		presentStages[stage] = true
	}
	emptyStageCount := uint64(0)
	for _, present := range presentStages {
		if !present {
			emptyStageCount++
		}
	}
	expectedManifestGeneration := uint64(1) + 2*uint64(entryCount) + emptyStageCount
	if err := runtimeabi.ValidateMemoryTeardownPlanV5(wire, configurationDigest); err != nil {
		t.Fatalf("native PlanV5 validation: %v", err)
	}
	lastOffset := runtimeabi.MemoryTeardownPlanHeaderBytesV5 +
		int(entryCount-1)*runtimeabi.MemoryTeardownPlanEntryBytesV5
	if binary.LittleEndian.Uint32(wire[lastOffset+8:lastOffset+12]) !=
		uint32(runtimeabi.MemrtTeardownStageRootV1) {
		t.Fatal("native PlanV5 root is not last")
	}
	planDigest := sha256.Sum256(wire)
	if binary.LittleEndian.Uint32(receipt[0:4]) != 1 ||
		binary.LittleEndian.Uint32(receipt[4:8]) != 128 ||
		binary.LittleEndian.Uint64(receipt[8:16]) != 1 ||
		binary.LittleEndian.Uint64(receipt[16:24]) != 1 ||
		binary.LittleEndian.Uint32(receipt[24:28]) != entryCount ||
		binary.LittleEndian.Uint32(receipt[28:32]) != serialized ||
		!bytes.Equal(receipt[32:64], planDigest[:]) ||
		!bytes.Equal(receipt[64:96], configurationDigest[:]) ||
		binary.LittleEndian.Uint64(receipt[96:104]) != planVAddr ||
		binary.LittleEndian.Uint64(receipt[104:112]) != runtimeabi.MemoryTeardownPlanBytesV5 ||
		binary.LittleEndian.Uint64(
			receipt[112:120],
		) != runtimeabi.MemoryTeardownPlanPageExtentBytesV5 ||
		binary.LittleEndian.Uint32(receipt[120:124]) != 1 ||
		binary.LittleEndian.Uint32(receipt[124:128]) != 0 {
		t.Fatalf("native freeze receipt is invalid: %x", receipt)
	}

	freezeSet := evidence[128:960]
	if binary.LittleEndian.Uint32(freezeSet[0:4]) != 1 ||
		binary.LittleEndian.Uint32(freezeSet[4:8]) != 832 ||
		binary.LittleEndian.Uint32(freezeSet[8:12]) != 192 ||
		binary.LittleEndian.Uint32(freezeSet[12:16]) != 128 ||
		binary.LittleEndian.Uint64(freezeSet[16:24]) != 1 ||
		binary.LittleEndian.Uint64(freezeSet[24:32]) != 1 ||
		binary.LittleEndian.Uint64(freezeSet[32:40]) != 1 ||
		binary.LittleEndian.Uint64(freezeSet[40:48]) != 0 ||
		binary.LittleEndian.Uint64(freezeSet[48:56]) != 0 ||
		binary.LittleEndian.Uint32(freezeSet[56:60]) != 0 ||
		binary.LittleEndian.Uint32(freezeSet[60:64]) != 1 ||
		!bytes.Equal(freezeSet[64:96], configuration[400:432]) ||
		!bytes.Equal(freezeSet[96:128], configuration[208:240]) ||
		!bytes.Equal(freezeSet[128:160], configuration[368:400]) ||
		!bytes.Equal(freezeSet[160:192], planDigest[:]) ||
		!bytes.Equal(freezeSet[192:], make([]byte, 640)) {
		t.Fatalf("native standalone freeze set is invalid: %x", freezeSet[:192])
	}
	freezeSetDigest := sha256.Sum256(freezeSet)
	externalPlan := evidence[960:1344]
	if binary.LittleEndian.Uint32(externalPlan[0:4]) != 1 ||
		binary.LittleEndian.Uint32(externalPlan[4:8]) != 384 ||
		binary.LittleEndian.Uint32(externalPlan[8:12]) != 0 ||
		binary.LittleEndian.Uint32(externalPlan[12:16]) != 64 ||
		binary.LittleEndian.Uint64(externalPlan[16:24]) != 1 ||
		binary.LittleEndian.Uint64(externalPlan[24:32]) != 1 ||
		!bytes.Equal(externalPlan[32:64], freezeSetDigest[:]) ||
		!bytes.Equal(externalPlan[64:], make([]byte, 320)) {
		t.Fatalf("native standalone external plan is invalid: %x", externalPlan[:64])
	}
	externalPlanDigest := sha256.Sum256(externalPlan)
	authorityOffset := runtimeabi.MemoryTeardownPlanBytesV5 + elf.LifecycleEvidenceLogicalV1
	authority := output[authorityOffset : authorityOffset+256]
	if !bytes.Equal(authority[80:112], freezeSetDigest[:]) ||
		!bytes.Equal(authority[112:144], externalPlanDigest[:]) {
		t.Fatalf("native external evidence authority digests are invalid: %x", authority[80:144])
	}
	preDeadline := binary.LittleEndian.Uint64(authority[208:216])
	postDeadline := binary.LittleEndian.Uint64(authority[224:232])
	lastClock := binary.LittleEndian.Uint64(authority[232:240])
	if binary.LittleEndian.Uint32(authority[200:204]) != 0 ||
		binary.LittleEndian.Uint32(authority[204:208]) != 64 ||
		binary.LittleEndian.Uint32(authority[216:220]) != 0 ||
		binary.LittleEndian.Uint32(authority[220:224]) != 64 ||
		preDeadline == 0 || preDeadline != postDeadline ||
		lastClock == 0 || lastClock >= preDeadline ||
		preDeadline-lastClock > 30_000_000_000 {
		t.Fatalf("native teardown deadline authority is invalid: %x", authority[200:240])
	}
	mutable := output[authorityOffset+256:]
	manifest := mutable[:160]
	if binary.LittleEndian.Uint32(manifest[0:4]) != 5 ||
		binary.LittleEndian.Uint32(manifest[4:8]) != 160 ||
		binary.LittleEndian.Uint64(manifest[8:16]) != 1 ||
		binary.LittleEndian.Uint64(manifest[16:24]) != expectedManifestGeneration ||
		binary.LittleEndian.Uint32(manifest[24:28]) == 0 ||
		binary.LittleEndian.Uint32(
			manifest[24:28],
		) != binary.LittleEndian.Uint32(
			authority[28:32],
		) ||
		binary.LittleEndian.Uint32(manifest[28:32]) != 1 ||
		binary.LittleEndian.Uint64(manifest[32:40]) != 0 ||
		binary.LittleEndian.Uint64(manifest[40:48]) != 1 ||
		!bytes.Equal(manifest[48:80], planDigest[:]) ||
		binary.LittleEndian.Uint64(manifest[80:88]) != 0x1ff ||
		binary.LittleEndian.Uint64(manifest[88:96]) != 0 ||
		binary.LittleEndian.Uint64(manifest[96:104]) != uint64(entryCount) ||
		binary.LittleEndian.Uint32(manifest[104:108]) != 0 ||
		binary.LittleEndian.Uint32(manifest[108:112]) != 8 ||
		binary.LittleEndian.Uint32(manifest[112:116]) != 0 ||
		binary.LittleEndian.Uint32(manifest[116:120]) != entryCount ||
		!bytes.Equal(manifest[120:152], configuration[240:272]) ||
		!bytes.Equal(manifest[152:160], make([]byte, 8)) {
		t.Fatalf("native terminal ManifestV5 is invalid: %x", manifest)
	}
	manifestDigest := sha256.Sum256(manifest)
	if !bytes.Equal(mutable[160:192], manifestDigest[:]) ||
		!bytes.Equal(authority[48:80], manifestDigest[:]) {
		t.Fatalf("native ManifestV5 digest publication is invalid: mutable=%x authority=%x",
			mutable[160:192], authority[48:80])
	}
}

func TestRuntimeObjectManifestV1TrustedCoordinatorBuildsRetainedIslandPlanEntryNative(
	t *testing.T,
) {
	fixture := runtimeTrustCoordinatorRetainedIslandPlanReceiptFixtureV1(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, fixture.path).Output()
	if ctx.Err() != nil {
		t.Fatalf("native retained-Island plan probe timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native retained-Island plan probe: %v (output bytes %d)", err, len(output))
	}
	if len(output) < runtimeabi.MemoryTeardownPlanBytesV5 {
		t.Fatalf("native retained-Island plan output bytes = %d", len(output))
	}
	wire := output[:runtimeabi.MemoryTeardownPlanBytesV5]
	configurationDigest := sha256.Sum256(fixture.configuration)
	if err := runtimeabi.ValidateMemoryTeardownPlanV5(wire, configurationDigest); err != nil {
		t.Fatalf("native retained-Island PlanV5 validation: %v", err)
	}
	// The successor memrt creates the local domain arena lazily in domain_open,
	// so a probe that opens no domain publishes three rows: the retained Island,
	// the allocator authority arena and the root itself.
	if got := binary.LittleEndian.Uint32(wire[8:12]); got != 3 {
		t.Fatalf("native retained-Island PlanV5 entry count = %d, want 3", got)
	}
	entryStart := int(runtimeabi.MemoryTeardownPlanHeaderBytesV5)
	entryEnd := entryStart + runtimeabi.MemoryTeardownPlanEntryBytesV5
	entry := wire[entryStart:entryEnd]
	islandLayout := runtimeTrustDigestHexV1(
		t,
		"aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993",
	)
	if binary.LittleEndian.Uint32(entry[0:4]) != 1 ||
		binary.LittleEndian.Uint32(entry[4:8]) != runtimeabi.MemoryTeardownPlanEntryBytesV5 ||
		binary.LittleEndian.Uint32(entry[8:12]) !=
			uint32(runtimeabi.MemrtTeardownStageRetainedIslandV1) ||
		binary.LittleEndian.Uint32(entry[12:16]) != 0 ||
		binary.LittleEndian.Uint64(entry[16:24]) == 0 ||
		binary.LittleEndian.Uint64(entry[16:24])%4096 != 0 ||
		binary.LittleEndian.Uint64(entry[24:32]) != 8192 ||
		binary.LittleEndian.Uint64(entry[32:40]) != 1 ||
		binary.LittleEndian.Uint32(entry[40:44]) !=
			uint32(runtimeabi.MemrtTeardownSourceRetainedIslandV1) ||
		binary.LittleEndian.Uint32(entry[44:48]) != 0 ||
		!bytes.Equal(entry[48:80], configurationDigest[:]) ||
		!bytes.Equal(entry[80:112], islandLayout[:]) ||
		binary.LittleEndian.Uint64(entry[112:120]) != 1 ||
		binary.LittleEndian.Uint64(entry[120:128]) != 1<<16 {
		t.Fatalf("native retained-Island PlanV5 entry is invalid: %x", entry)
	}
}

func TestRuntimeObjectManifestV1TrustedCoordinatorRejectsRetainedIslandCounterMismatchNative(
	t *testing.T,
) {
	fixture := runtimeTrustCoordinatorRetainedIslandCounterMismatchFixtureV1(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, fixture.path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native retained-Island counter-mismatch probe timed out: %v", ctx.Err())
	}
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) {
		t.Fatalf(
			"native retained-Island counter mismatch was accepted: err=%v output=%q",
			err,
			output,
		)
	}
	status, ok := exitError.Sys().(syscall.WaitStatus)
	if !ok || !status.Exited() || status.ExitStatus() != 70 {
		t.Fatalf("native retained-Island counter-mismatch status = %v, output %q", status, output)
	}
	// memrt owns the freeze transaction now, so the rejection carries its own
	// hidden-freeze diagnostic instead of the retired coordinator's silence.
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage {
		t.Fatalf(
			"native retained-Island counter mismatch emitted %d bytes: %q",
			len(output),
			output,
		)
	}
}

func TestRuntimeObjectManifestV1TrustedCoordinatorRejectsPlanExtentOverlapNative(
	t *testing.T,
) {
	fixture := runtimeTrustCoordinatorRetainedIslandRootOverlapFixtureV1(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, fixture.path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native PlanV5 extent-overlap probe timed out: %v", ctx.Err())
	}
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) {
		t.Fatalf("native PlanV5 extent overlap was accepted: err=%v output=%q", err, output)
	}
	status, ok := exitError.Sys().(syscall.WaitStatus)
	if !ok || !status.Exited() || status.ExitStatus() != 70 {
		t.Fatalf("native PlanV5 extent-overlap status = %v, output %q", status, output)
	}
	// The overlap is caught while memrt populates PlanV5, so the hidden freeze
	// transaction reports it.
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage {
		t.Fatalf("native PlanV5 extent overlap emitted %d bytes: %q", len(output), output)
	}
}

func TestRuntimeObjectManifestV1TrustedCoordinatorTeardownRetryRawMunmapFailureNative(
	t *testing.T,
) {
	t.Run("one failure recovers", func(t *testing.T) {
		fixture := runtimeTrustCoordinatorPlanReceiptFixtureV1(t)
		result := runtimeTrustRunPtracedMunmapFailuresV1(t, fixture.path, 1)
		if result.exitCode != 0 || result.signal != 0 {
			t.Fatalf(
				"native retry probe status exit=%d signal=%v stderr=%q",
				result.exitCode,
				result.signal,
				result.stderr,
			)
		}
		if result.injected != 1 {
			t.Fatalf("native retry injected failures = %d", result.injected)
		}
		if len(result.output) != runtimeabi.MemoryTeardownPlanBytesV5+
			elf.LifecycleEvidenceLogicalV1+256+192 {
			t.Fatalf("native retry output bytes = %d", len(result.output))
		}
		entryCount := binary.LittleEndian.Uint32(result.output[8:12])
		if result.munmapAttempts != int(entryCount)+1 {
			t.Fatalf(
				"native retry munmap attempts = %d, want %d",
				result.munmapAttempts,
				entryCount+1,
			)
		}
		authorityOffset := runtimeabi.MemoryTeardownPlanBytesV5 + elf.LifecycleEvidenceLogicalV1
		authority := result.output[authorityOffset : authorityOffset+256]
		if binary.LittleEndian.Uint32(authority[200:204]) != 1 ||
			binary.LittleEndian.Uint32(authority[204:208]) != 64 ||
			binary.LittleEndian.Uint32(authority[216:220]) != 0 {
			t.Fatalf("native retry failure budgets are invalid: %x", authority[200:224])
		}
		manifest := result.output[authorityOffset+256 : authorityOffset+256+160]
		presentStages := [9]bool{}
		wire := result.output[:runtimeabi.MemoryTeardownPlanBytesV5]
		for index := uint32(0); index < entryCount; index++ {
			offset := runtimeabi.MemoryTeardownPlanHeaderBytesV5 +
				int(index)*runtimeabi.MemoryTeardownPlanEntryBytesV5
			presentStages[binary.LittleEndian.Uint32(wire[offset+8:offset+12])] = true
		}
		emptyStageCount := uint64(0)
		for _, present := range presentStages {
			if !present {
				emptyStageCount++
			}
		}
		expectedGeneration := uint64(1) + 2*uint64(entryCount) + emptyStageCount + 2
		if binary.LittleEndian.Uint64(manifest[16:24]) != expectedGeneration ||
			binary.LittleEndian.Uint32(manifest[104:108]) != 0 ||
			binary.LittleEndian.Uint64(manifest[96:104]) != uint64(entryCount) {
			t.Fatalf("native retry terminal manifest is invalid: %x", manifest)
		}
		manifestDigest := sha256.Sum256(manifest)
		mutableDigest := result.output[authorityOffset+256+160:]
		if !bytes.Equal(mutableDigest, manifestDigest[:]) ||
			!bytes.Equal(authority[48:80], manifestDigest[:]) {
			t.Fatal("native retry terminal manifest digest is invalid")
		}
	})

	t.Run("retained Island failure recovers", func(t *testing.T) {
		fixture := runtimeTrustCoordinatorRetainedIslandPlanReceiptFixtureV1(t)
		result := runtimeTrustRunPtracedMunmapFailuresV1(t, fixture.path, 1)
		if result.exitCode != 0 || result.signal != 0 {
			t.Fatalf(
				"native retained-Island retry status exit=%d signal=%v stderr=%q",
				result.exitCode,
				result.signal,
				result.stderr,
			)
		}
		if result.injected != 1 {
			t.Fatalf("native retained-Island retry injected failures = %d", result.injected)
		}
		if len(result.output) != runtimeabi.MemoryTeardownPlanBytesV5+
			elf.LifecycleEvidenceLogicalV1+256+192 {
			t.Fatalf("native retained-Island retry output bytes = %d", len(result.output))
		}
		wire := result.output[:runtimeabi.MemoryTeardownPlanBytesV5]
		entryCount := binary.LittleEndian.Uint32(wire[8:12])
		// Three rows: the retained Island, the allocator authority arena and the
		// root. The domain arena is opened lazily and this probe opens no domain.
		if entryCount != 3 || binary.LittleEndian.Uint32(
			wire[runtimeabi.MemoryTeardownPlanHeaderBytesV5+8:runtimeabi.MemoryTeardownPlanHeaderBytesV5+12],
		) != uint32(runtimeabi.MemrtTeardownStageRetainedIslandV1) {
			t.Fatalf("native retained-Island retry PlanV5 header/stage is invalid: %x", wire[:80])
		}
		if result.munmapAttempts != int(entryCount)+1 {
			t.Fatalf(
				"native retained-Island retry munmap attempts = %d, want %d",
				result.munmapAttempts,
				entryCount+1,
			)
		}
		authorityOffset := runtimeabi.MemoryTeardownPlanBytesV5 + elf.LifecycleEvidenceLogicalV1
		authority := result.output[authorityOffset : authorityOffset+256]
		if binary.LittleEndian.Uint32(authority[200:204]) != 1 ||
			binary.LittleEndian.Uint32(authority[204:208]) != 64 ||
			binary.LittleEndian.Uint32(authority[216:220]) != 0 {
			t.Fatalf(
				"native retained-Island retry failure budgets are invalid: %x",
				authority[200:224],
			)
		}
		manifest := result.output[authorityOffset+256 : authorityOffset+256+160]
		if binary.LittleEndian.Uint32(manifest[104:108]) != 0 ||
			binary.LittleEndian.Uint64(manifest[96:104]) != uint64(entryCount) {
			t.Fatalf("native retained-Island retry terminal manifest is invalid: %x", manifest)
		}
		manifestDigest := sha256.Sum256(manifest)
		if !bytes.Equal(result.output[authorityOffset+256+160:], manifestDigest[:]) ||
			!bytes.Equal(authority[48:80], manifestDigest[:]) {
			t.Fatal("native retained-Island retry terminal manifest digest is invalid")
		}
	})

	t.Run("sixty fifth failure is fatal", func(t *testing.T) {
		fixture := runtimeTrustCoordinatorPlanReceiptFixtureV1(t)
		result := runtimeTrustRunPtracedMunmapFailuresV1(t, fixture.path, 65)
		if result.exitCode != 70 || result.signal != 0 {
			t.Fatalf(
				"native retry exhaustion status exit=%d signal=%v stderr=%q",
				result.exitCode,
				result.signal,
				result.stderr,
			)
		}
		if result.injected != 65 || result.munmapAttempts != 65 {
			t.Fatalf(
				"native retry exhaustion injected/attempts = %d/%d",
				result.injected,
				result.munmapAttempts,
			)
		}
		// Exhausting the retry budget is a plan-driven shutdown violation, which
		// memrt reports directly.
		if result.stderr != runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalMessage {
			t.Fatalf("native retry exhaustion stderr = %q", result.stderr)
		}
	})
}

func TestRuntimeObjectManifestV1TeardownRetryRejectsPlanSourcePointerSubstitutionNative(
	t *testing.T,
) {
	fixture := runtimeTrustCoordinatorPlanReceiptFixtureV1(t)
	result := runtimeTrustRunPtracedMunmapFailuresV1(
		t,
		fixture.path,
		0,
		fixture.rootSlotVAddr,
	)
	if result.exitCode != 70 || result.signal != 0 {
		t.Fatalf(
			"native source substitution status exit=%d signal=%v stderr=%q",
			result.exitCode,
			result.signal,
			result.stderr,
		)
	}
	if result.munmapAttempts != 0 {
		t.Fatalf("native source substitution reached %d munmap calls", result.munmapAttempts)
	}
	if !result.sourceMutated {
		t.Fatal("native source substitution hook did not mutate the frozen source")
	}
	// The substituted source pointer fails memrt's per-row plan authentication.
	if result.stderr != runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalMessage {
		t.Fatalf("native source substitution stderr = %q", result.stderr)
	}
}

type runtimeTrustCoordinatorPlanReceiptFixtureDataV1 struct {
	path          string
	configuration []byte
	planVAddr     uint64
	rootSlotVAddr uint64
}

type runtimeTrustRetainedIslandMutationV1 uint8

const (
	runtimeTrustRetainedIslandMutationNoneV1 runtimeTrustRetainedIslandMutationV1 = iota
	runtimeTrustRetainedIslandMutationCounterMismatchV1
	runtimeTrustRetainedIslandMutationRootExtentOverlapV1
)

func runtimeTrustCoordinatorPlanReceiptFixtureV1(
	t *testing.T,
) runtimeTrustCoordinatorPlanReceiptFixtureDataV1 {
	return runtimeTrustCoordinatorPlanReceiptFixtureWithRetainedIslandV1(
		t,
		false,
		runtimeTrustRetainedIslandMutationNoneV1,
	)
}

func runtimeTrustCoordinatorRetainedIslandPlanReceiptFixtureV1(
	t *testing.T,
) runtimeTrustCoordinatorPlanReceiptFixtureDataV1 {
	return runtimeTrustCoordinatorPlanReceiptFixtureWithRetainedIslandV1(
		t,
		true,
		runtimeTrustRetainedIslandMutationNoneV1,
	)
}

func runtimeTrustCoordinatorRetainedIslandCounterMismatchFixtureV1(
	t *testing.T,
) runtimeTrustCoordinatorPlanReceiptFixtureDataV1 {
	return runtimeTrustCoordinatorPlanReceiptFixtureWithRetainedIslandV1(
		t,
		true,
		runtimeTrustRetainedIslandMutationCounterMismatchV1,
	)
}

func runtimeTrustCoordinatorRetainedIslandRootOverlapFixtureV1(
	t *testing.T,
) runtimeTrustCoordinatorPlanReceiptFixtureDataV1 {
	return runtimeTrustCoordinatorPlanReceiptFixtureWithRetainedIslandV1(
		t,
		true,
		runtimeTrustRetainedIslandMutationRootExtentOverlapV1,
	)
}

func runtimeTrustCoordinatorPlanReceiptFixtureWithRetainedIslandV1(
	t *testing.T,
	retainedIsland bool,
	mutation runtimeTrustRetainedIslandMutationV1,
) runtimeTrustCoordinatorPlanReceiptFixtureDataV1 {
	t.Helper()
	stub, enterAt, shutdownAt, planAddresses, evidenceAddressAt, authorityAddressAt,
		mutableAddressAt, rootSlotAddressAt := runtimeTrustCoordinatorPlanReceiptProbeV1(
		t,
		retainedIsland,
		mutation,
	)
	plan, err := PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileStandalone,
		runtimeTrustProviderFixtureV1(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	profile := make([]byte, elf.LifecycleProfileBytesV1)
	binary.LittleEndian.PutUint32(profile[0:4], 1)
	binary.LittleEndian.PutUint32(profile[4:8], elf.LifecycleProfileBytesV1)
	binary.LittleEndian.PutUint32(profile[8:12], uint32(runtimeobjecttrust.ProfileStandalone))
	configuration, err := runtimeabi.BuildStandaloneMemrtTeardownConfigurationV3()
	if err != nil {
		t.Fatal(err)
	}
	if retainedIsland {
		islandLayout := runtimeTrustDigestHexV1(
			t,
			"aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993",
		)
		islandProvider := runtimeTrustDigestHexV1(
			t,
			"560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641",
		)
		copy(configuration[272:304], islandLayout[:])
		copy(configuration[304:336], islandProvider[:])
		binary.LittleEndian.PutUint64(configuration[472:480], 1<<32)
	}
	layout, err := plan.SectionLayoutV1(len(stub), 0, 0, profile, configuration)
	if err != nil {
		t.Fatal(err)
	}
	imageLayout := elf.LinuxX64LayoutV8(layout.CodeBytes, layout.RDataBytes, layout.DataBytes, true)
	planVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecyclePlanOffset)
	evidenceVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleEvidenceOffset)
	controlVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleControlOffset)
	dataVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.DataOffset)
	rootSlotVAddr := dataVAddr + uint64(layout.ProviderDataOffset)
	if rootSlotAddressAt >= 0 {
		binary.LittleEndian.PutUint64(
			stub[rootSlotAddressAt:rootSlotAddressAt+8],
			rootSlotVAddr,
		)
	}
	for index, patchAt := range planAddresses {
		binary.LittleEndian.PutUint64(stub[patchAt:patchAt+8], planVAddr+uint64(index*4096))
	}
	binary.LittleEndian.PutUint64(stub[evidenceAddressAt:evidenceAddressAt+8], evidenceVAddr)
	binary.LittleEndian.PutUint64(stub[authorityAddressAt:authorityAddressAt+8], controlVAddr)
	binary.LittleEndian.PutUint64(stub[mutableAddressAt:mutableAddressAt+8], controlVAddr+256)
	var capabilityUnion [32]byte
	copy(capabilityUnion[:], configuration[400:432])
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: stub, ProfileBytes: profile, ConfigurationBytes: configuration,
		CodeVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.CodeOffset),
		RDataVAddr:            uint64(elf.LinuxX64BaseVaddr + imageLayout.RDataOffset),
		DataVAddr:             dataVAddr,
		ControlVAddr:          controlVAddr,
		EvidenceVAddr:         evidenceVAddr,
		PlanVAddr:             planVAddr,
		CapabilityUnionDigest: capabilityUnion,
		EntryStubPatches: &RuntimeTrustEntryStubPatchesV1{
			EnterAt: enterAt, ShutdownAt: shutdownAt,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/trusted-coordinator-plan-receipt"
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{
		Code: linked.Code, RData: linked.RData, Data: linked.Data,
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
			ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
			FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
			ManifestDigest:           linked.ManifestDigest,
			CapabilityUnionDigest:    linked.CapabilityUnionDigest,
		},
	}); err != nil {
		t.Fatal(err)
	}
	return runtimeTrustCoordinatorPlanReceiptFixtureDataV1{
		path:          path,
		configuration: append([]byte(nil), configuration...),
		planVAddr:     planVAddr,
		rootSlotVAddr: rootSlotVAddr,
	}
}

type runtimeTrustPtraceMunmapResultV1 struct {
	output         []byte
	stderr         string
	exitCode       int
	signal         syscall.Signal
	munmapAttempts int
	injected       int
	sourceMutated  bool
}

func runtimeTrustRunPtracedMunmapFailuresV1(
	t *testing.T,
	path string,
	failureCount int,
	rootSlotMutationVAddr ...uint64,
) runtimeTrustPtraceMunmapResultV1 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if len(rootSlotMutationVAddr) > 1 {
		t.Fatal("native retry probe received multiple source-mutation addresses")
	}
	stdoutPath := t.TempDir() + "/stdout"
	stderrPath := t.TempDir() + "/stderr"
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		_ = stdout.Close()
		t.Fatal(err)
	}
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, stdout, stderr},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		_ = stdout.Close()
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
		_ = stdout.Close()
		_ = stderr.Close()
	}()

	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatalf("native retry initial wait: %v", err)
	}
	if !status.Stopped() {
		t.Fatalf("native retry initial ptrace status = %v", status)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatalf("native retry ptrace options: %v", err)
	}
	result := runtimeTrustPtraceMunmapResultV1{exitCode: -1}
	atEntry := true
	currentSyscall := uint64(0)
	clockGettimeExits := 0
	signalToDeliver := 0
	for {
		if err := syscall.PtraceSyscall(process.Pid, signalToDeliver); err != nil {
			t.Fatalf("native retry ptrace resume after status %v: %v", status, err)
		}
		signalToDeliver = 0
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatalf("native retry ptrace wait: %v", err)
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
			t.Fatalf("native retry ptrace status = %v", status)
		}
		stopSignal := status.StopSignal()
		if int(stopSignal) == int(syscall.SIGTRAP)|0x80 {
			var registers syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
				t.Fatalf("native retry ptrace get registers: %v", err)
			}
			if atEntry {
				currentSyscall = registers.Orig_rax
				if currentSyscall == uint64(syscall.SYS_MUNMAP) {
					result.munmapAttempts++
				}
				atEntry = false
				continue
			}
			if currentSyscall == uint64(syscall.SYS_CLOCK_GETTIME) {
				clockGettimeExits++
			}
			// The successor memrt samples the freeze deadline once and then seals
			// the plan page, so the first mprotect after the first clock_gettime
			// is the moment the plan exists and no row has been torn down yet.
			if currentSyscall == uint64(syscall.SYS_MPROTECT) && clockGettimeExits >= 1 {
				if len(rootSlotMutationVAddr) == 1 && !result.sourceMutated {
					var word [8]byte
					if count, err := syscall.PtracePeekData(
						process.Pid,
						uintptr(rootSlotMutationVAddr[0]),
						word[:],
					); err != nil || count != len(word) {
						t.Fatalf("native source substitution root-slot read = %d, %v", count, err)
					}
					root := binary.LittleEndian.Uint64(word[:])
					if root == 0 {
						t.Fatal("native source substitution observed a zero root")
					}
					const authorityArenaPointerOffset = 11_736
					if count, err := syscall.PtracePeekData(
						process.Pid,
						uintptr(root+authorityArenaPointerOffset),
						word[:],
					); err != nil || count != len(word) {
						t.Fatalf("native source substitution source read = %d, %v", count, err)
					}
					binary.LittleEndian.PutUint64(
						word[:],
						binary.LittleEndian.Uint64(word[:])+4_096,
					)
					if count, err := syscall.PtracePokeData(
						process.Pid,
						uintptr(root+authorityArenaPointerOffset),
						word[:],
					); err != nil || count != len(word) {
						t.Fatalf("native source substitution source write = %d, %v", count, err)
					}
					result.sourceMutated = true
				}
			}
			if currentSyscall == uint64(syscall.SYS_MUNMAP) && result.injected < failureCount {
				registers.Rax = ^uint64(syscall.EAGAIN - 1)
				if err := syscall.PtraceSetRegs(process.Pid, &registers); err != nil {
					t.Fatalf("native retry ptrace set registers: %v", err)
				}
				result.injected++
			}
			atEntry = true
			continue
		}
		if stopSignal != syscall.SIGTRAP && stopSignal != syscall.SIGSTOP {
			signalToDeliver = int(stopSignal)
		}
	}
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if err := stderr.Close(); err != nil {
		t.Fatal(err)
	}
	result.output, err = os.ReadFile(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderrBytes, err := os.ReadFile(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	result.stderr = string(stderrBytes)
	return result
}

func TestRuntimeObjectManifestV1TrustedCoordinatorPublishesStandaloneIdentityNative(t *testing.T) {
	stub, enterAt, shutdownAt, controlAddressAt := runtimeTrustCoordinatorIdentityProbeV1(t)
	plan, err := PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileStandalone,
		runtimeTrustProviderFixtureV1(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	profile := make([]byte, elf.LifecycleProfileBytesV1)
	binary.LittleEndian.PutUint32(profile[0:4], 1)
	binary.LittleEndian.PutUint32(profile[4:8], elf.LifecycleProfileBytesV1)
	binary.LittleEndian.PutUint32(profile[8:12], uint32(runtimeobjecttrust.ProfileStandalone))
	configuration, capabilityUnion := runtimeTrustStandaloneConfigurationV1(t)
	layout, err := plan.SectionLayoutV1(len(stub), 0, 0, profile, configuration)
	if err != nil {
		t.Fatal(err)
	}
	imageLayout := elf.LinuxX64LayoutV8(layout.CodeBytes, layout.RDataBytes, layout.DataBytes, true)
	controlVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleControlOffset)
	binary.LittleEndian.PutUint64(stub[controlAddressAt:controlAddressAt+8], controlVAddr)
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: stub, ProfileBytes: profile, ConfigurationBytes: configuration,
		CodeVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.CodeOffset),
		RDataVAddr:            uint64(elf.LinuxX64BaseVaddr + imageLayout.RDataOffset),
		DataVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.DataOffset),
		ControlVAddr:          controlVAddr,
		EvidenceVAddr:         uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleEvidenceOffset),
		PlanVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecyclePlanOffset),
		CapabilityUnionDigest: capabilityUnion,
		EntryStubPatches: &RuntimeTrustEntryStubPatchesV1{
			EnterAt: enterAt, ShutdownAt: shutdownAt,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/trusted-coordinator-identity"
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{
		Code: linked.Code, RData: linked.RData, Data: linked.Data,
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
			ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
			FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
			ManifestDigest:           linked.ManifestDigest,
			CapabilityUnionDigest:    linked.CapabilityUnionDigest,
		},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native trusted coordinator identity timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native trusted coordinator identity: %v, output %q", err, output)
	}
}

func TestRuntimeObjectManifestV1TrustedStandaloneInitPublishesActiveNative(t *testing.T) {
	configuration, capabilityUnion := runtimeTrustStandaloneConfigurationV1(t)
	path := runtimeTrustStandaloneInitExecutableV1(t, configuration, capabilityUnion)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native trusted init timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native trusted init: %v, output %q", err, output)
	}
}

func TestRuntimeObjectManifestV1TrustedStandaloneInitRejectsInvalidOwnerMasksNative(
	t *testing.T,
) {
	for _, test := range []struct {
		name   string
		mutate func([]byte)
	}{
		{
			name: "unknown owner bit",
			mutate: func(configuration []byte) {
				binary.LittleEndian.PutUint64(configuration[488:496], 1)
			},
		},
		{
			name: "Island owner lacks backing",
			mutate: func(configuration []byte) {
				binary.LittleEndian.PutUint64(configuration[480:488], 1<<3)
				binary.LittleEndian.PutUint64(configuration[488:496], 1<<2)
			},
		},
		{
			name: "Island backing lacks digests",
			mutate: func(configuration []byte) {
				binary.LittleEndian.PutUint64(configuration[472:480], 1<<32)
			},
		},
		{
			name: "Island digests lack backing capacity",
			mutate: func(configuration []byte) {
				configuration[272] = 1
				configuration[304] = 1
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			configuration, capabilityUnion := runtimeTrustStandaloneConfigurationV1(t)
			test.mutate(configuration)
			path := runtimeTrustStandaloneInitExecutableV1(t, configuration, capabilityUnion)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			output, runErr := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("native trusted invalid owner configuration timed out: %v", ctx.Err())
			}
			var exitError *exec.ExitError
			if !errors.As(runErr, &exitError) || exitError.ExitCode() != 70 {
				t.Fatalf(
					"native trusted invalid owner configuration status = %v, output %q",
					runErr,
					output,
				)
			}
			if string(output) != "memrt_lifecycle_control_error\n" {
				t.Fatalf("native trusted invalid owner configuration output = %q", output)
			}
		})
	}
}

func runtimeTrustStandaloneInitExecutableV1(
	t *testing.T,
	configuration []byte,
	capabilityUnion [32]byte,
) string {
	t.Helper()
	stub, callPatchAt, controlAddressAt := runtimeTrustStandaloneInitProbeV1()
	plan, err := PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileStandalone,
		runtimeTrustProviderFixtureV1(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	profile := make([]byte, elf.LifecycleProfileBytesV1)
	layout, err := plan.SectionLayoutV1(len(stub), 0, 0, profile, configuration)
	if err != nil {
		t.Fatal(err)
	}
	imageLayout := elf.LinuxX64LayoutV8(layout.CodeBytes, layout.RDataBytes, layout.DataBytes, true)
	codeVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.CodeOffset)
	controlVAddr := uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleControlOffset)
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: stub, ProfileBytes: profile, ConfigurationBytes: configuration,
		CodeVAddr:             codeVAddr,
		RDataVAddr:            uint64(elf.LinuxX64BaseVaddr + imageLayout.RDataOffset),
		DataVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.DataOffset),
		ControlVAddr:          controlVAddr,
		EvidenceVAddr:         uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleEvidenceOffset),
		PlanVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecyclePlanOffset),
		CapabilityUnionDigest: capabilityUnion,
	})
	if err != nil {
		t.Fatal(err)
	}
	initOffset := -1
	for _, symbol := range plan.provider.symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeInitV2Symbol {
			initOffset = linked.Layout.ProviderCodeOffset + int(symbol.Offset)
			break
		}
	}
	if initOffset < 0 {
		t.Fatalf("trusted provider omits %q", runtimeabi.MemoryRuntimeInitV2Symbol)
	}
	displacement := int64(initOffset) - int64(callPatchAt+4)
	if displacement < -1<<31 || displacement > 1<<31-1 {
		t.Fatal("native init call displacement exceeds rel32")
	}
	binary.LittleEndian.PutUint32(
		linked.Code[callPatchAt:callPatchAt+4],
		uint32(int32(displacement)),
	)
	binary.LittleEndian.PutUint64(linked.Code[controlAddressAt:controlAddressAt+8], controlVAddr)

	path := t.TempDir() + "/trusted-standalone-init"
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{
		Code: linked.Code, RData: linked.RData, Data: linked.Data,
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
			ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
			FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
			ManifestDigest:           linked.ManifestDigest,
			CapabilityUnionDigest:    linked.CapabilityUnionDigest,
		},
	}); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRuntimeObjectManifestV1OrdinaryInitUsesAuthenticatedProviderNative(t *testing.T) {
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
	mainCode := []byte{
		0x48, 0x83, 0xec, 0x18, // sub rsp,24: align nested call and reserve out16
		0x48, 0x89, 0xe7, // mov rdi,rsp
		0xe8, 0, 0, 0, 0, // call ordinary Memory init relocation
		0x85, 0xc0, // test eax,eax
		0x75, 0x16, // jne fail
		0x48, 0x83, 0x3c, 0x24, 0, // cmp qword [rsp],0
		0x74, 0x0f, // je fail
		0x48, 0x83, 0x7c, 0x24, 0x08, 0, // cmp qword [rsp+8],0
		0x74, 0x07, // je fail
		0x31, 0xc0, // xor eax,eax
		0x48, 0x83, 0xc4, 0x18, 0xc3, // add rsp,24; ret
		0xb8, 0x71, 0, 0, 0, // fail: mov eax,113
		0x48, 0x83, 0xc4, 0x18, 0xc3,
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "native-ordinary-init",
		RequirementProfile: &profile,
		Code:               mainCode,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 8,
			Name: runtimeabi.MemoryRuntimeInitV2Symbol,
		}},
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, provider)
	if err != nil {
		t.Fatal(err)
	}
	entryStub := []byte{
		0xe8, 0, 0, 0, 0, // call main
		0x48, 0x89, 0xc7, // mov rdi,rax
		0xb8, 60, 0, 0, 0, 0x0f, 0x05, // exit(rax)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan,
		[]*tobj.Object{mainObject, provider},
		"main",
		entryStub,
		1,
		0,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	profileBytes := make([]byte, elf.LifecycleProfileBytesV1)
	binary.LittleEndian.PutUint32(profileBytes[0:4], 1)
	binary.LittleEndian.PutUint32(profileBytes[4:8], elf.LifecycleProfileBytesV1)
	binary.LittleEndian.PutUint32(
		profileBytes[8:12],
		uint32(runtimeobjecttrust.ProfileStandalone),
	)
	configuration, err := runtimeabi.BuildStandaloneMemrtTeardownConfigurationV3()
	if err != nil {
		t.Fatal(err)
	}
	copy(configuration[400:432], ordinary.CapabilityUnionDigest[:])
	layout, err := plan.SectionLayoutV1(
		len(ordinary.Text), len(ordinary.RData), len(ordinary.Data),
		profileBytes, configuration,
	)
	if err != nil {
		t.Fatal(err)
	}
	imageLayout := elf.LinuxX64LayoutV8(layout.CodeBytes, layout.RDataBytes, layout.DataBytes, true)
	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: profileBytes, ConfigurationBytes: configuration,
		CodeVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.CodeOffset),
		RDataVAddr:            uint64(elf.LinuxX64BaseVaddr + imageLayout.RDataOffset),
		DataVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.DataOffset),
		ControlVAddr:          uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleControlOffset),
		EvidenceVAddr:         uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecycleEvidenceOffset),
		PlanVAddr:             uint64(elf.LinuxX64BaseVaddr + imageLayout.LifecyclePlanOffset),
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/trusted-ordinary-init"
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{
		Code: linked.Code, RData: linked.RData, Data: linked.Data,
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
			ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
			FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
			ManifestDigest:           linked.ManifestDigest,
			CapabilityUnionDigest:    linked.CapabilityUnionDigest,
		},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native trusted ordinary init timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native trusted ordinary init: %v, output %q", err, output)
	}
}

func runtimeTrustStandaloneInitProbeV1() ([]byte, int, int) {
	code := []byte{
		0x48, 0x83, 0xec, 0x10, // sub rsp,16
		0x48, 0x89, 0xe7, // mov rdi,rsp
		0xe8, 0, 0, 0, 0, // call trusted init
		0x85, 0xc0, // test eax,eax
		0x75, 0x26, // jne fail
		0x48, 0x83, 0x3c, 0x24, 0, // cmp qword [rsp],0
		0x74, 0x1f, // je fail
		0x48, 0x83, 0x7c, 0x24, 0x08, 0, // cmp qword [rsp+8],0
		0x74, 0x17, // je fail
		0x48, 0xbb, 0, 0, 0, 0, 0, 0, 0, 0, // movabs rbx,control
		0x48, 0x81, 0x3b, 0x03, 0x00, 0x01, 0x00, // cmp qword [rbx],ACTIVE/NONE/1
		0x75, 0x04, // jne fail
		0x31, 0xff, // xor edi,edi
		0xeb, 0x05, // jmp exit
		0xbf, 0x71, 0, 0, 0, // fail: mov edi,113
		0xb8, 60, 0, 0, 0, // exit: mov eax,SYS_exit
		0x0f, 0x05,
	}
	return code, 8, 33
}

func runtimeTrustStandaloneConfigurationV1(t *testing.T) ([]byte, [32]byte) {
	t.Helper()
	configuration, err := runtimeabi.BuildStandaloneMemrtTeardownConfigurationV3()
	if err != nil {
		t.Fatal(err)
	}
	var capabilityUnion [32]byte
	copy(capabilityUnion[:], configuration[400:432])
	return configuration, capabilityUnion
}

func runtimeTrustCoordinatorIdentityProbeV1(t *testing.T) ([]byte, int, int, int) {
	t.Helper()
	e := &x64.Emitter{}
	e.SubRspImm32(32)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi,[rsp]
	enterAt := e.CallRel32()
	e.Emit(0x85, 0xc0) // test eax,eax
	failures := []int{e.JnzRel32()}
	e.Emit(0x48, 0xbb) // movabs rbx,control
	controlAddressAt := len(e.Buf)
	e.Emit(make([]byte, 8)...)
	e.Emit(0x48, 0x81, 0x3b, 0x03, 0x00, 0x01, 0x00) // ACTIVE/NONE/1
	failures = append(failures, e.JnzRel32())
	e.Emit(0x48, 0x8b, 0x43, 0x08)                   // mov rax,[rbx+8]
	e.Emit(0x48, 0x8d, 0x93, 0x00, 0x01, 0x00, 0x00) // lea rdx,[rbx+256]
	e.Emit(0x48, 0x39, 0xd0)                         // cmp rax,rdx
	failures = append(failures, e.JnzRel32())
	e.Emit(0x48, 0x81, 0x7b, 0x10, 0xc0, 0x00, 0x00, 0x00) // storage bytes 192
	failures = append(failures, e.JnzRel32())
	e.Emit(0x83, 0x7b, 0x18, 0x01) // profile standalone
	failures = append(failures, e.JnzRel32())
	e.Emit(0x83, 0x7b, 0x1c, 0x00) // main tid is nonzero
	failures = append(failures, e.JzRel32())
	e.Emit(0x48, 0x83, 0x7b, 0x20, 0x00) // standalone kernel handle zero
	failures = append(failures, e.JnzRel32())
	e.Emit(0x48, 0x83, 0x7b, 0x28, 0x01) // root generation one
	failures = append(failures, e.JnzRel32())
	e.MovEdiImm32(2)
	e.Emit(0x31, 0xf6)
	shutdownAt := e.CallRel32()
	e.Emit(0x85, 0xc0)
	failures = append(failures, e.JnzRel32())
	e.Emit(0x31, 0xff) // xor edi,edi
	e.Emit(0xeb, 0x05) // jmp exit
	failureAt := len(e.Buf)
	e.MovEdiImm32(113)
	exitAt := len(e.Buf)
	e.MovEaxImm32(60)
	e.Syscall()
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			t.Fatal(err)
		}
	}
	if exitAt != failureAt+5 {
		t.Fatal("identity probe exit layout changed")
	}
	return e.Buf, enterAt, shutdownAt, controlAddressAt
}

func runtimeTrustCoordinatorSealProbeV1() ([]byte, int, int, int) {
	e := &x64.Emitter{}
	e.SubRspImm32(32)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi,[rsp]
	enterAt := e.CallRel32()
	e.Emit(0x85, 0xc0) // test eax,eax
	enterFailedAt := e.JnzRel32()
	e.MovEdiImm32(2)
	e.Emit(0x31, 0xf6)
	shutdownAt := e.CallRel32()
	e.Emit(0x85, 0xc0)
	shutdownFailedAt := e.JnzRel32()
	e.Emit(0x48, 0xbb) // movabs rbx,target
	targetAddressAt := len(e.Buf)
	e.Emit(make([]byte, 8)...)
	e.Emit(0x48, 0xc7, 0x03, 0, 0, 0, 0) // forbidden write after seal
	e.MovEdiImm32(114)
	e.Emit(0xeb, 0x05)
	failureAt := len(e.Buf)
	e.MovEdiImm32(115)
	exitAt := len(e.Buf)
	e.MovEaxImm32(60)
	e.Syscall()
	for _, at := range []int{enterFailedAt, shutdownFailedAt} {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			panic(err)
		}
	}
	if exitAt != failureAt+5 {
		panic("seal probe exit layout changed")
	}
	return e.Buf, enterAt, shutdownAt, targetAddressAt
}

func runtimeTrustCoordinatorPlanReceiptProbeV1(
	t *testing.T,
	retainedIsland bool,
	mutation runtimeTrustRetainedIslandMutationV1,
) ([]byte, int, int, []int, int, int, int, int) {
	t.Helper()
	e := &x64.Emitter{}
	e.SubRspImm32(32)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi,[rsp]
	enterAt := e.CallRel32()
	e.TestEaxEax()
	failures := []int{e.JnzRel32()}
	rootSlotAddressAt := -1
	if retainedIsland {
		var setupFailures []int
		rootSlotAddressAt, setupFailures =
			appendRuntimeTrustRetainedIslandPlanSetupV1(t, e, mutation)
		failures = append(failures, setupFailures...)
	}
	e.MovEdiImm32(2)
	e.Emit(0x31, 0xf6) // xor esi,esi
	shutdownAt := e.CallRel32()
	e.TestEaxEax()
	failures = append(failures, e.JnzRel32())
	planAddresses := make([]int, 0, (runtimeabi.MemoryTeardownPlanBytesV5+4095)/4096)
	remaining := runtimeabi.MemoryTeardownPlanBytesV5
	for remaining > 0 {
		chunk := 4096
		if remaining < chunk {
			chunk = remaining
		}
		e.MovEaxImm32(1)
		e.MovEdiImm32(1)
		e.Emit(0x48, 0xbe) // movabs rsi,PlanV5 chunk
		planAddresses = append(planAddresses, len(e.Buf))
		e.Emit(make([]byte, 8)...)
		e.MovEdxImm32(uint32(chunk))
		e.Syscall()
		e.Emit(0x48, 0x3d)
		e.Emit(binary.LittleEndian.AppendUint32(nil, uint32(chunk))...)
		failures = append(failures, e.JnzRel32())
		remaining -= chunk
	}
	e.MovEaxImm32(1)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0xbe) // movabs rsi,evidence receipt
	evidenceAddressAt := len(e.Buf)
	e.Emit(make([]byte, 8)...)
	e.MovEdxImm32(elf.LifecycleEvidenceLogicalV1)
	e.Syscall()
	e.Emit(0x48, 0x3d) // cmp rax,evidence logical bytes
	e.Emit(binary.LittleEndian.AppendUint32(nil, elf.LifecycleEvidenceLogicalV1)...)
	failures = append(failures, e.JnzRel32())
	e.MovEaxImm32(1)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0xbe) // movabs rsi,lifecycle authority
	authorityAddressAt := len(e.Buf)
	e.Emit(make([]byte, 8)...)
	e.MovEdxImm32(256)
	e.Syscall()
	e.Emit(0x48, 0x3d) // cmp rax,256
	e.Emit(binary.LittleEndian.AppendUint32(nil, 256)...)
	failures = append(failures, e.JnzRel32())
	e.MovEaxImm32(1)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0xbe) // movabs rsi,lifecycle mutable
	mutableAddressAt := len(e.Buf)
	e.Emit(make([]byte, 8)...)
	e.MovEdxImm32(192)
	e.Syscall()
	e.Emit(0x48, 0x3d) // cmp rax,192
	e.Emit(binary.LittleEndian.AppendUint32(nil, 192)...)
	failures = append(failures, e.JnzRel32())
	e.Emit(0x31, 0xff) // xor edi,edi
	e.Emit(0xeb, 0x05)
	failureAt := len(e.Buf)
	e.MovEdiImm32(113)
	e.MovEaxImm32(60)
	e.Syscall()
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			t.Fatal(err)
		}
	}
	return e.Buf, enterAt, shutdownAt, planAddresses, evidenceAddressAt,
		authorityAddressAt, mutableAddressAt, rootSlotAddressAt
}

func appendRuntimeTrustRetainedIslandPlanSetupV1(
	t *testing.T,
	e *x64.Emitter,
	mutation runtimeTrustRetainedIslandMutationV1,
) (int, []int) {
	t.Helper()
	failures := make([]int, 0, 8)
	emitMmap := func(bytes uint32) {
		e.MovEaxImm32(uint32(syscall.SYS_MMAP))
		e.MovEdiImm32(0)
		e.MovEsiImm32(bytes)
		e.MovEdxImm32(syscall.PROT_READ | syscall.PROT_WRITE)
		e.MovR10dImm32(syscall.MAP_PRIVATE | syscall.MAP_ANON)
		e.MovR8dImm32(^uint32(0))
		e.MovR9dImm32(0)
		e.Syscall()
		e.CmpRaxImm32(-4095)
		failures = append(failures, e.JaeRel32())
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
		failures = append(failures, e.JnzRel32())
	}

	islandLayout := runtimeTrustDigestHexV1(
		t,
		"aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993",
	)
	islandProvider := runtimeTrustDigestHexV1(
		t,
		"560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641",
	)

	emitMmap(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	e.Emit(0x49, 0x89, 0xc4) // mov r12,rax: Island owner mapping
	emitMmap(8192)
	e.MovR13Rax() // retained backing mapping

	// Publish one canonical Island dynamic-owner header and one RETAINED row.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	for _, field := range []struct {
		offset int32
		value  int32
	}{
		{0, 1}, {4, 4096}, {8, 3}, {12, 128}, {16, 65_536},
		{20, 1}, {40, 1}, {64, 96},
	} {
		e.MovMem32RdiDispImm32(field.offset, field.value)
	}
	runtimeTrustStoreRdiQwordV1(e, 48, 1)
	runtimeTrustStoreRdiQwordV1(e, 56, 1)
	runtimeTrustStoreRdiDigestV1(e, 72, islandLayout)
	e.AddRdiImm32(4096)
	e.MovMem32RdiDispImm32(0, 5)
	runtimeTrustStoreRdiQwordV1(e, 8, 1)
	runtimeTrustStoreRdiQwordV1(e, 16, 1)
	runtimeTrustStoreRdiQwordV1(e, 24, 4096)
	e.Emit(0x4c, 0x89, 0xe8) // mov rax,r13
	e.MovMem64RdiDispRax(48)
	runtimeTrustStoreRdiQwordV1(e, 56, 8192)
	runtimeTrustStoreRdiQwordV1(e, 64, 1<<32|1)
	runtimeTrustStoreRdiQwordV1(e, 80, 1<<63)
	e.MovMem32RdiDispImm32(88, 4096)
	e.MovMem32RdiDispImm32(92, 3)
	runtimeTrustStoreRdiQwordV1(e, 104, 1)
	runtimeTrustStoreRdiQwordV1(e, 112, 8192)

	// A retained backing is unreadable before freeze, but remains an exact mmap
	// identity for PlanV5 and the teardown syscall.
	e.MovEaxImm32(uint32(syscall.SYS_MPROTECT))
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovEsiImm32(8192)
	e.MovEdxImm32(syscall.PROT_NONE)
	e.Syscall()
	e.TestEaxEax()
	failures = append(failures, e.JnzRel32())

	// The trusted provider owns the root pointer slot. The test patches this
	// immediate to the exact provider-data relocation selected by LinkV1.
	e.Emit(0x48, 0xbb) // movabs rbx,root-slot
	rootSlotAddressAt := len(e.Buf)
	e.Emit(make([]byte, 8)...)
	e.Emit(0x4c, 0x8b, 0x33) // mov r14,[rbx]
	e.Emit(0x4d, 0x85, 0xf6) // test r14,r14
	failures = append(failures, e.JzRel32())
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	if mutation == runtimeTrustRetainedIslandMutationRootExtentOverlapV1 {
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
		e.AddRdiImm32(4096)
		e.Emit(0x4c, 0x89, 0xf0) // mov rax,r14
		e.MovMem64RdiDispRax(48)
		e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	}

	retainedMappingCount := uint64(1)
	if mutation == runtimeTrustRetainedIslandMutationCounterMismatchV1 {
		retainedMappingCount = 2
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{12_312, 1 << 2},
		{13_056, 8192}, {13_064, 1}, {13_072, 8192}, {13_080, retainedMappingCount},
		{13_104, 1},
	} {
		runtimeTrustStoreRdiQwordV1(e, field.offset, field.value)
	}
	runtimeTrustStoreRdiDigestV1(e, 13_112, islandProvider)
	runtimeTrustStoreRdiDigestV1(e, 13_144, islandLayout)

	const islandEntry = int32(12_288 + 128 + 2*96)
	runtimeTrustStoreRdiQwordV1(e, islandEntry, 1<<32|2)
	e.MovMem32RdiDispImm32(islandEntry+8, 3)
	e.MovMem32RdiDispImm32(islandEntry+12, 0x10)
	e.Emit(0x4c, 0x89, 0xe0) // mov rax,r12
	e.AddRaxImm32(4096)
	e.MovMem64RdiDispRax(islandEntry + 16)
	runtimeTrustStoreRdiQwordV1(e, islandEntry+24, 1)
	for _, field := range []struct {
		offset int32
		value  int32
	}{
		{32, 8_388_608}, {36, 128}, {40, 65_536}, {44, 0},
		{48, 8}, {52, 32}, {56, 40}, {60, 3},
	} {
		e.MovMem32RdiDispImm32(islandEntry+field.offset, field.value)
	}
	runtimeTrustStoreRdiDigestV1(e, islandEntry+64, islandLayout)
	return rootSlotAddressAt, failures
}

func runtimeTrustStoreRdiQwordV1(e *x64.Emitter, offset int32, value uint64) {
	e.MovRaxImm64(value)
	e.MovMem64RdiDispRax(offset)
}

func runtimeTrustStoreRdiDigestV1(
	e *x64.Emitter,
	offset int32,
	digest [32]byte,
) {
	for word := 0; word < 4; word++ {
		runtimeTrustStoreRdiQwordV1(
			e,
			offset+int32(word*8),
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
	}
}

func runtimeTrustDigestHexV1(t *testing.T, value string) [32]byte {
	t.Helper()
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		t.Fatalf("invalid test digest %q: bytes=%d err=%v", value, len(raw), err)
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest
}
