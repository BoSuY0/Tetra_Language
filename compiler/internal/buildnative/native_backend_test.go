package buildnative

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	ctarget "tetra_language/compiler/target"
)

func mustTarget(t *testing.T, name string) ctarget.Target {
	t.Helper()
	tgt, err := ctarget.Parse(name)
	if err != nil {
		t.Fatalf("Parse(%q): %v", name, err)
	}
	return tgt
}

func TestExecutableBackendForTarget(t *testing.T) {
	linuxX64 := mustTarget(t, "linux-x64")
	backend, ok := ExecutableBackendForTarget(linuxX64)
	if !ok {
		t.Fatalf("ExecutableBackendForTarget(linux-x64) ok = false")
	}
	if backend.Name != "linux-x64" || backend.OS != ctarget.OSLinux ||
		backend.Format != ctarget.FormatELF {
		t.Fatalf(
			"linux-x64 backend = (%s, %s, %s), want linux-x64/linux/elf",
			backend.Name,
			backend.OS,
			backend.Format,
		)
	}
	if backend.Codegen == nil || backend.Link == nil || backend.ActorRuntime == nil {
		t.Fatalf("linux-x64 backend missing codegen/link/actor runtime")
	}

	linuxX86 := mustTarget(t, "linux-x86")
	backend, ok = ExecutableBackendForTarget(linuxX86)
	if !ok {
		t.Fatalf("ExecutableBackendForTarget(linux-x86) ok = false")
	}
	if backend.Name != "linux-x86" || backend.Codegen == nil || backend.Link == nil {
		t.Fatalf("linux-x86 backend is incomplete: %#v", backend)
	}

	wasm := mustTarget(t, "wasm32-wasi")
	if _, ok := ExecutableBackendForTarget(wasm); ok {
		t.Fatalf("ExecutableBackendForTarget(wasm32-wasi) ok = true, want false")
	}
}

func TestEveryExecutableBackendHasNativeLinkISARequirement(t *testing.T) {
	for _, tgt := range ctarget.AllBuildable() {
		if _, ok := ExecutableBackendForTarget(tgt); !ok {
			continue
		}
		contract, err := linker.NativeLinkISARequirementForTarget(tgt.Triple)
		if err != nil {
			t.Fatalf("target %q native link ISA requirement: %v", tgt.Triple, err)
		}
		if contract.TargetTriple() != tgt.Triple {
			t.Fatalf(
				"target %q native link ISA contract target = %q",
				tgt.Triple,
				contract.TargetTriple(),
			)
		}
	}
}

func TestCodegenOptionsForTarget(t *testing.T) {
	tgt := mustTarget(t, "linux-x32")
	got := CodegenOptionsForTarget(tgt, buildapi.BuildOptions{
		IslandsDebug:                true,
		DebugInfo:                   true,
		ReleaseOptimize:             true,
		EmitRuntimeHeapTelemetry:    true,
		RuntimeHeapTelemetryDir:     "telemetry",
		RuntimeHeapTelemetryProgram: "prog",
		RuntimeHeapTelemetryMain:    "main",
	})

	if !got.IslandsDebug || !got.DebugInfo || !got.ReleaseOptimize ||
		!got.EmitRuntimeHeapTelemetry {
		t.Fatalf("CodegenOptionsForTarget did not preserve build flags: %#v", got)
	}
	if got.PointerWidthBits != tgt.PointerWidthBits ||
		got.NativeIntWidthBits != tgt.NativeIntWidthBits ||
		got.RegisterWidthBits != tgt.RegisterWidthBits {
		t.Fatalf("CodegenOptionsForTarget widths = (%d,%d,%d), want (%d,%d,%d)",
			got.PointerWidthBits, got.NativeIntWidthBits, got.RegisterWidthBits,
			tgt.PointerWidthBits, tgt.NativeIntWidthBits, tgt.RegisterWidthBits)
	}
	if got.RuntimeHeapTelemetryDir != "telemetry" ||
		got.RuntimeHeapTelemetryProgram != "prog" ||
		got.RuntimeHeapTelemetryMain != "main" {
		t.Fatalf("CodegenOptionsForTarget telemetry fields = %#v", got)
	}

	owned := CodegenOptionsForTarget(tgt, buildapi.BuildOptions{
		OwnedAllocDropLowering: true,
	})
	if !owned.RuntimeHeapTelemetryV2 {
		t.Fatalf(
			"CodegenOptionsForTarget did not enable runtime heap telemetry v2 for owned drop lowering",
		)
	}
}

func TestCodegenSelectionForTargetBindsPortableCacheVariant(t *testing.T) {
	selection, err := CodegenSelectionForTarget(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{ReleaseOptimize: true},
	)
	if err != nil {
		t.Fatalf("CodegenSelectionForTarget: %v", err)
	}
	if !selection.Options().ReleaseOptimize {
		t.Fatal("CodegenSelectionForTarget discarded normal build options")
	}
	if selection.CacheDiscriminator() !=
		"x64-target-features-v1|portable_baseline|sse2" {
		t.Fatalf("portable codegen cache variant = %q", selection.CacheDiscriminator())
	}
	if selection.TargetTriple() != "linux-x64" {
		t.Fatalf("portable codegen selection target = %q", selection.TargetTriple())
	}
	if err := selection.ValidateForTarget(mustTarget(t, "windows-x64")); err == nil {
		t.Fatal("linux codegen selection validated for windows-x64")
	}
	if _, err := CodegenSelectionForTarget(
		mustTarget(t, "wasm32-wasi"),
		buildapi.BuildOptions{},
	); err == nil {
		t.Fatal("CodegenSelectionForTarget accepted a non-native target")
	}
}

func TestIntelCodegenSelectionForProfileIsExplicitTargetAndCacheBound(t *testing.T) {
	profile, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}

	selection, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{ReleaseOptimize: true},
		profile,
		x64.IntelISATierSSE41,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}
	configured := selection.Options()
	if !configured.ReleaseOptimize {
		t.Fatalf("Intel profile integration discarded normal build options")
	}
	if selection.CacheDiscriminator() !=
		"x64-target-features-v1|intel_cpuid|sse2,sse4.1" {
		t.Fatalf("Intel codegen cache discriminator = %q", selection.CacheDiscriminator())
	}
	if selection.CacheVariant().Discriminator() != selection.CacheDiscriminator() {
		t.Fatalf("cache variant = %q", selection.CacheVariant().Discriminator())
	}
	if err := selection.Validate(); err != nil {
		t.Fatalf("Intel codegen selection validation: %v", err)
	}
	if supported, err := selection.SupportsIntelHost(profile); err != nil || !supported {
		t.Fatalf("Intel codegen host compatibility = %v, %v", supported, err)
	}
	if err := selection.ValidateArtifactForIntelHost(
		selection.CacheDiscriminator(),
		profile,
	); err != nil {
		t.Fatalf("ValidateArtifactForIntelHost: %v", err)
	}
	mutatedHost := profile
	mutatedHost.Model++
	if err := selection.ValidateArtifactForIntelHost(
		selection.CacheDiscriminator(),
		mutatedHost,
	); err == nil || !strings.Contains(err.Error(), "full-profile proof") {
		t.Fatalf("mutated host profile validation error = %v", err)
	}
	if err := selection.ValidateArtifactForIntelHost(
		"x64-target-features-v1|portable_baseline|sse2",
		profile,
	); err == nil || !strings.Contains(err.Error(), "does not match selection") {
		t.Fatalf("mismatched artifact validation error = %v", err)
	}
	baselineHost, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 1,
		Leaf1EAX:     0x000306a9,
		Leaf1EDX:     1 << 26,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(baseline): %v", err)
	}
	if err := selection.ValidateArtifactForIntelHost(
		selection.CacheDiscriminator(),
		baselineHost,
	); err == nil || !strings.Contains(err.Error(), "does not support") {
		t.Fatalf("under-tier artifact validation error = %v", err)
	}
	refreshed, err := selection.WithBuildOptions(buildapi.BuildOptions{
		EmitRuntimeHeapTelemetry:    true,
		RuntimeHeapTelemetryDir:     "telemetry",
		RuntimeHeapTelemetryProgram: "app",
		RuntimeHeapTelemetryMain:    "main",
	})
	if err != nil {
		t.Fatalf("WithBuildOptions: %v", err)
	}
	if refreshed.CacheDiscriminator() != selection.CacheDiscriminator() {
		t.Fatalf(
			"refreshed cache discriminator = %q, want %q",
			refreshed.CacheDiscriminator(),
			selection.CacheDiscriminator(),
		)
	}
	refreshedOptions := refreshed.Options()
	if !refreshedOptions.EmitRuntimeHeapTelemetry ||
		refreshedOptions.RuntimeHeapTelemetryProgram != "app" ||
		refreshedOptions.RuntimeHeapTelemetryMain != "main" {
		t.Fatalf("refreshed codegen options = %#v", refreshedOptions)
	}
	refreshedFeatures, err := refreshedOptions.EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("refreshed EffectiveTargetFeatures: %v", err)
	}
	if refreshedFeatures.Source != x64.TargetFeatureSourceIntelCPUID ||
		!refreshedFeatures.Has(x64.TargetFeatureSSE41) {
		t.Fatalf("refreshed Intel feature proof = %#v", refreshedFeatures)
	}
	mutated := selection.Options()
	mutated.TargetFeatures.Features = append(
		mutated.TargetFeatures.Features,
		x64.TargetFeatureAVX2,
	)
	if selection.Options().TargetFeatures.Has(x64.TargetFeatureAVX2) {
		t.Fatal("CodegenSelection.Options returned an aliased feature slice")
	}
	portable, err := CodegenSelectionForTarget(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
	)
	if err != nil {
		t.Fatalf("CodegenSelectionForTarget: %v", err)
	}
	if err := portable.ValidateArtifactForIntelHost(
		portable.CacheDiscriminator(),
		profile,
	); err == nil || !strings.Contains(err.Error(), "require validated Intel CPUID policy") {
		t.Fatalf("portable Intel artifact validation error = %v", err)
	}
	mismatched := selection
	mismatched.cacheVariant = portable.cacheVariant
	if err := mismatched.Validate(); err == nil {
		t.Fatal("CodegenSelection.Validate accepted mismatched options and cache variant")
	}
	features, err := configured.EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("EffectiveTargetFeatures: %v", err)
	}
	if !features.Has(x64.TargetFeatureSSE41) || features.Has(x64.TargetFeatureAVX2) {
		t.Fatalf("SSE4.1 tier features = %#v", features)
	}

	if _, err := IntelCodegenSelectionForProfile(
		mustTarget(t, "linux-x86"),
		buildapi.BuildOptions{},
		profile,
		x64.IntelISATierX64Baseline,
	); err == nil {
		t.Fatalf("IntelCodegenSelectionForProfile accepted a non-x64 target")
	}
	if _, err := IntelCodegenSelectionForProfile(
		ctarget.Target{
			Triple:            "future-x64",
			Arch:              ctarget.ArchX64,
			RegisterWidthBits: 64,
		},
		buildapi.BuildOptions{},
		profile,
		x64.IntelISATierX64Baseline,
	); err == nil {
		t.Fatal("IntelCodegenSelectionForProfile accepted an unsupported x64 target")
	}
}

func TestIntelCodegenSelectionForCapturedHostKeepsReceiptAndExplicitTier(t *testing.T) {
	snapshot := x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	}
	evidence, err := x64.ResolveIntelHostEvidence(snapshot)
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence: %v", err)
	}
	bound, err := IntelCodegenSelectionForCapturedHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{ReleaseOptimize: true},
		evidence,
		x64.IntelISATierX64Baseline,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForCapturedHost: %v", err)
	}
	selection, err := bound.Selection()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.Selection: %v", err)
	}
	if selection.CacheDiscriminator() !=
		"x64-target-features-v1|intel_cpuid|sse2" {
		t.Fatalf("captured-host selection = %q", selection.CacheDiscriminator())
	}
	boundEvidence, err := bound.HostEvidence()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.HostEvidence: %v", err)
	}
	if err := bound.ValidateArtifactVariant(
		selection.CacheDiscriminator(),
	); err != nil {
		t.Fatalf("BoundIntelCodegenSelection.ValidateArtifactVariant: %v", err)
	}
	canonical, err := boundEvidence.CanonicalSnapshot()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshot: %v", err)
	}
	parsed, err := x64.ParseIntelCPUIDSnapshot(canonical)
	if err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot: %v", err)
	}
	if parsed != snapshot {
		t.Fatalf("captured selection snapshot = %#v, want %#v", parsed, snapshot)
	}
	fingerprint, err := bound.HostSnapshotSHA256()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.HostSnapshotSHA256: %v", err)
	}
	wantFingerprint, err := evidence.CanonicalSnapshotSHA256()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.CanonicalSnapshotSHA256: %v", err)
	}
	if fingerprint != wantFingerprint {
		t.Fatalf("bound receipt fingerprint = %q, want %q", fingerprint, wantFingerprint)
	}
	selection.options.TargetFeatures.Features[0] = x64.TargetFeature("mutated")
	if err := bound.Validate(); err != nil {
		t.Fatalf("caller-owned selection copy changed bound value: %v", err)
	}
	if _, err := IntelCodegenSelectionForCapturedHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		x64.CapturedIntelHostEvidence{},
		x64.IntelISATierX64Baseline,
	); err == nil {
		t.Fatal("IntelCodegenSelectionForCapturedHost accepted a zero receipt")
	}
}

func TestIntelCodegenSelectionForCurrentHostRequiresExplicitTierAndReturnsReceipt(t *testing.T) {
	bound, err := IntelCodegenSelectionForCurrentHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		x64.IntelISATierX64Baseline,
	)
	if err != nil {
		t.Skipf("current host has no validated Intel receipt: %v", err)
	}
	selection, err := bound.Selection()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.Selection: %v", err)
	}
	if selection.CacheDiscriminator() !=
		"x64-target-features-v1|intel_cpuid|sse2" {
		t.Fatalf("current-host explicit baseline = %q", selection.CacheDiscriminator())
	}
	evidence, err := bound.HostEvidence()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.HostEvidence: %v", err)
	}
	if _, err := evidence.CanonicalSnapshot(); err != nil {
		t.Fatalf("current-host receipt canonical snapshot: %v", err)
	}
}

func TestBoundIntelCodegenSelectionRejectsReceiptOrSelectionMixing(t *testing.T) {
	firstSnapshot := x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	}
	firstEvidence, err := x64.ResolveIntelHostEvidence(firstSnapshot)
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence(first): %v", err)
	}
	avx2Bound, err := IntelCodegenSelectionForCapturedHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		firstEvidence,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForCapturedHost(AVX2): %v", err)
	}
	baselineBound, err := IntelCodegenSelectionForCapturedHost(
		mustTarget(t, "linux-x64"),
		buildapi.BuildOptions{},
		firstEvidence,
		x64.IntelISATierX64Baseline,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForCapturedHost(baseline): %v", err)
	}

	selectionMixed := *avx2Bound.(*boundIntelCodegenSelection)
	selectionMixed.selection = baselineBound.(*boundIntelCodegenSelection).selection
	if err := selectionMixed.Validate(); err == nil ||
		!strings.Contains(err.Error(), "does not match sealed proof") {
		t.Fatalf("mixed selection validation error = %v", err)
	}

	secondSnapshot := firstSnapshot
	secondSnapshot.Leaf1EAX++
	secondEvidence, err := x64.ResolveIntelHostEvidence(secondSnapshot)
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence(second): %v", err)
	}
	receiptMixed := *avx2Bound.(*boundIntelCodegenSelection)
	receiptMixed.hostEvidence = secondEvidence
	if err := receiptMixed.Validate(); err == nil ||
		!strings.Contains(err.Error(), "does not match sealed proof") {
		t.Fatalf("mixed receipt validation error = %v", err)
	}

	var nilBound *boundIntelCodegenSelection
	if err := nilBound.Validate(); err == nil {
		t.Fatal("nil bound Intel codegen selection validated")
	}
}

func TestValidateRuntimeHeapTelemetryBuildOptions(t *testing.T) {
	linuxX64 := mustTarget(t, "linux-x64")
	err := ValidateRuntimeHeapTelemetryBuildOptions(
		linuxX64,
		buildapi.BuildOptions{RuntimeHeapTelemetryDir: "telemetry"},
	)
	if err == nil ||
		!strings.Contains(err.Error(), "requires EmitRuntimeHeapTelemetry") {
		t.Fatalf("telemetry dir without flag error = %v, want flag diagnostic", err)
	}

	err = ValidateRuntimeHeapTelemetryBuildOptions(linuxX64, buildapi.BuildOptions{
		EmitRuntimeHeapTelemetry: true,
		RuntimeHeapTelemetryDir:  "telemetry",
	})
	if err != nil {
		t.Fatalf("ValidateRuntimeHeapTelemetryBuildOptions(linux-x64) error = %v", err)
	}

	linuxX86 := mustTarget(t, "linux-x86")
	err = ValidateRuntimeHeapTelemetryBuildOptions(linuxX86, buildapi.BuildOptions{
		EmitRuntimeHeapTelemetry: true,
		RuntimeHeapTelemetryDir:  "telemetry",
	})
	if err == nil || !strings.Contains(err.Error(), "only supported for linux-x64") {
		t.Fatalf("telemetry on linux-x86 error = %v, want target diagnostic", err)
	}
}

func TestAppendLinkedObjectsPreservesOrder(t *testing.T) {
	base := []*tobj.Object{{Module: "main"}}
	linked := []*tobj.Object{{Module: "iface-a"}, {Module: "iface-b"}}

	got := AppendLinkedObjects(base, linked)
	if len(got) != 3 {
		t.Fatalf("AppendLinkedObjects len = %d, want 3", len(got))
	}
	wantModules := []string{"main", "iface-a", "iface-b"}
	for i, want := range wantModules {
		if got[i].Module != want {
			t.Fatalf(
				"AppendLinkedObjects[%d].Module = %q, want %q",
				i,
				got[i].Module,
				want,
			)
		}
	}
}

func TestLinkExecutableDispatchesBackend(t *testing.T) {
	objects := []*tobj.Object{{Module: "main"}}
	var gotPath, gotMain string
	var gotObjects []*tobj.Object
	backend := ExecutableBackend{
		Link: func(outputPath string, objects []*tobj.Object, mainName string) error {
			gotPath = outputPath
			gotObjects = objects
			gotMain = mainName
			return nil
		},
	}

	if err := LinkExecutable("out.bin", "linux-x64", backend, objects, "main"); err != nil {
		t.Fatalf("LinkExecutable error = %v", err)
	}
	if gotPath != "out.bin" || gotMain != "main" || len(gotObjects) != 1 ||
		gotObjects[0] != objects[0] {
		t.Fatalf(
			"LinkExecutable dispatch = path=%q main=%q objects=%v",
			gotPath,
			gotMain,
			gotObjects,
		)
	}

	err := LinkExecutable("out.bin", "linux-x64", ExecutableBackend{}, objects, "main")
	if err == nil ||
		!strings.Contains(err.Error(), "target backend has no linker: linux-x64") {
		t.Fatalf("missing linker error = %v, want target diagnostic", err)
	}
}
