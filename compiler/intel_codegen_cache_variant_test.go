package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/runtimeabi"
	ctarget "tetra_language/compiler/target"
)

func TestPipelineIntelCodegenCacheVariantSeparatesFromPortable(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"app/main.t4": "module app.main\nfun main(): i32 {\n  return 42\n}\n",
	})
	entry := filepath.Join(root, filepath.FromSlash("app/main.t4"))
	opt := BuildOptions{Jobs: 1}
	build, err := loadCheckedBuildWorld(entry, opt, true, "linux-x64")
	if err != nil {
		t.Fatalf("load checked world: %v", err)
	}
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatal("missing linux-x64 native backend")
	}
	native := nativeBuildTarget{target: tgt, triple: tgt.Triple, backend: backend}

	intelSelection := mustIntelAVX2CodegenSelection(t, tgt, opt)

	intelState := mustIntelCacheVariantMemoryState(t, build, tgt.Triple)
	intelPlan, intelStats, err := planNativeModuleBuildWithCodegenSelection(
		build.world,
		build.checked,
		tgt.Triple,
		opt,
		nil,
		intelState,
		nil,
		intelSelection,
	)
	if err != nil {
		t.Fatalf("plan Intel build: %v", err)
	}
	if len(intelPlan.ToCompile) != 1 || len(intelStats.CacheHits) != 0 {
		t.Fatalf(
			"first Intel plan ToCompile=%#v cacheHits=%#v",
			intelPlan.ToCompile,
			intelStats.CacheHits,
		)
	}
	if intelPlan.CodegenCacheVariant.Discriminator() !=
		intelSelection.CacheDiscriminator() {
		t.Fatalf(
			"Intel plan cache variant = %q, selection = %q",
			intelPlan.CodegenCacheVariant.Discriminator(),
			intelSelection.CacheDiscriminator(),
		)
	}
	if intelPlan.TargetTriple != intelSelection.TargetTriple() {
		t.Fatalf(
			"Intel plan target = %q, selection = %q",
			intelPlan.TargetTriple,
			intelSelection.TargetTriple(),
		)
	}
	targetDriftPlan := intelPlan
	targetDriftPlan.TargetTriple = "windows-x64"
	if _, err := compileNativeModulePlanWithCodegenSelection(
		build.world,
		build.checked,
		native,
		opt,
		targetDriftPlan,
		intelStats,
		nil,
		intelState,
		nil,
		intelSelection,
	); err == nil || !strings.Contains(err.Error(), "module plan target") {
		t.Fatalf("target-drifted plan/selection error = %v", err)
	}
	if _, err := compileNativeModulePlanWithCodegenSelection(
		build.world,
		build.checked,
		native,
		opt,
		intelPlan,
		intelStats,
		nil,
		intelState,
		nil,
		intelSelection,
	); err != nil {
		t.Fatalf("compile Intel plan: %v", err)
	}

	portableSelection, err := buildnative.CodegenSelectionForTarget(tgt, opt)
	if err != nil {
		t.Fatalf("CodegenSelectionForTarget: %v", err)
	}
	portableState := mustIntelCacheVariantMemoryState(t, build, tgt.Triple)
	portablePlan, portableStats, err := planNativeModuleBuildWithCodegenSelection(
		build.world,
		build.checked,
		tgt.Triple,
		opt,
		nil,
		portableState,
		nil,
		portableSelection,
	)
	if err != nil {
		t.Fatalf("plan portable build: %v", err)
	}
	if len(portablePlan.ToCompile) != 1 || len(portableStats.CacheHits) != 0 {
		t.Fatalf(
			"portable plan reused Intel cache: ToCompile=%#v cacheHits=%#v",
			portablePlan.ToCompile,
			portableStats.CacheHits,
		)
	}
	if _, err := compileNativeModulePlanWithCodegenSelection(
		build.world,
		build.checked,
		native,
		opt,
		portablePlan,
		portableStats,
		nil,
		portableState,
		nil,
		intelSelection,
	); err == nil || !strings.Contains(err.Error(), "does not match selection") {
		t.Fatalf("mismatched plan/selection error = %v", err)
	}

	intelCachedState := mustIntelCacheVariantMemoryState(t, build, tgt.Triple)
	intelCachedPlan, intelCachedStats, err := planNativeModuleBuildWithCodegenSelection(
		build.world,
		build.checked,
		tgt.Triple,
		opt,
		nil,
		intelCachedState,
		nil,
		intelSelection,
	)
	if err != nil {
		t.Fatalf("plan cached Intel build: %v", err)
	}
	if len(intelCachedPlan.ToCompile) != 0 || len(intelCachedStats.CacheHits) != 1 {
		t.Fatalf(
			"cached Intel plan ToCompile=%#v cacheHits=%#v",
			intelCachedPlan.ToCompile,
			intelCachedStats.CacheHits,
		)
	}
	cachedObject := intelCachedPlan.ObjectsByModule["app.main"]
	if cachedObject == nil ||
		cachedObject.CodegenCacheVariant != intelSelection.CacheDiscriminator() {
		t.Fatalf("cached Intel object attestation = %#v", cachedObject)
	}
}

func TestBuildFileWithExplicitIntelSelectionEndToEnd(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"main.tetra": ("func main() -> Int\n" +
			"uses runtime:\n" +
			"    return core.time_now_ms()\n"),
	})
	entry := filepath.Join(root, "main.tetra")
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	opt := BuildOptions{Jobs: 1}
	bound := mustIntelAVX2BoundCodegenSelection(t, tgt, opt)
	selection, err := bound.Selection()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.Selection: %v", err)
	}

	intelOutput := filepath.Join(root, "intel.out")
	intelStats, err := buildFileWithStatsOptAndBoundIntelSelection(
		entry,
		intelOutput,
		tgt.Triple,
		opt,
		bound,
	)
	if err != nil {
		t.Fatalf("explicit Intel build: %v", err)
	}
	if intelStats.CodegenCacheVariant != selection.CacheDiscriminator() {
		t.Fatalf(
			"Intel BuildStats variant = %q, selection = %q",
			intelStats.CodegenCacheVariant,
			selection.CacheDiscriminator(),
		)
	}
	if err := bound.ValidateArtifactVariant(intelStats.CodegenCacheVariant); err != nil {
		t.Fatalf("validate bound Intel artifact variant: %v", err)
	}
	wantHostFingerprint, err := bound.HostSnapshotSHA256()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.HostSnapshotSHA256: %v", err)
	}
	if intelStats.IntelHostCPUIDSnapshotSHA256 != wantHostFingerprint {
		t.Fatalf(
			"Intel BuildStats host receipt = %q, want %q",
			intelStats.IntelHostCPUIDSnapshotSHA256,
			wantHostFingerprint,
		)
	}
	artifact, err := os.ReadFile(intelOutput)
	if err != nil {
		t.Fatalf("read Intel artifact: %v", err)
	}
	if intelStats.NativeArtifactCodegenManifestPath !=
		buildnative.NativeArtifactCodegenManifestPath(intelOutput) {
		t.Fatalf(
			"Intel manifest path = %q",
			intelStats.NativeArtifactCodegenManifestPath,
		)
	}
	parsedManifest, err := buildnative.ReadNativeArtifactCodegenManifestFile(
		intelStats.NativeArtifactCodegenManifestPath,
	)
	if err != nil {
		t.Fatalf("ReadNativeArtifactCodegenManifestFile: %v", err)
	}
	if err := bound.ValidateNativeArtifactManifest(parsedManifest, artifact); err != nil {
		t.Fatalf("validate bound Intel artifact manifest: %v", err)
	}
	if intelStats.NativeArtifactISARequirement == "" ||
		intelStats.NativeArtifactISARequirement != parsedManifest.ArtifactISARequirement {
		t.Fatalf(
			"Intel BuildStats artifact ISA requirement = %q, manifest = %q",
			intelStats.NativeArtifactISARequirement,
			parsedManifest.ArtifactISARequirement,
		)
	}
	if intelStats.NativeArtifactSHA256 != parsedManifest.ArtifactSHA256 {
		t.Fatalf(
			"Intel BuildStats artifact digest = %q, manifest = %q",
			intelStats.NativeArtifactSHA256,
			parsedManifest.ArtifactSHA256,
		)
	}
	evidence, err := bound.HostEvidence()
	if err != nil {
		t.Fatalf("BoundIntelCodegenSelection.HostEvidence: %v", err)
	}
	resolved, err := buildnative.LoadAndResolveIntelNativeArtifactForCapturedHost(
		intelOutput,
		evidence,
	)
	if err != nil {
		t.Fatalf("LoadAndResolveIntelNativeArtifactForCapturedHost: %v", err)
	}
	wantReceiptPath := buildnative.IntelArtifactCompatibilityReceiptPath(intelOutput)
	if intelStats.IntelArtifactCompatibilityReceiptPath != wantReceiptPath {
		t.Fatalf(
			"Intel compatibility receipt path = %q, want %q",
			intelStats.IntelArtifactCompatibilityReceiptPath,
			wantReceiptPath,
		)
	}
	receipt, err := buildnative.ReadIntelArtifactCompatibilityReceiptFile(
		intelStats.IntelArtifactCompatibilityReceiptPath,
	)
	if err != nil {
		t.Fatalf("ReadIntelArtifactCompatibilityReceiptFile: %v", err)
	}
	if err := receipt.ValidateResolvedArtifact(resolved); err != nil {
		t.Fatalf("full-build compatibility receipt validation: %v", err)
	}
	wantReceiptDigest, err := receipt.CanonicalSHA256()
	if err != nil {
		t.Fatalf("IntelArtifactCompatibilityReceipt.CanonicalSHA256: %v", err)
	}
	if intelStats.IntelArtifactCompatibilityReceiptSHA256 != wantReceiptDigest {
		t.Fatalf(
			"Intel compatibility receipt digest = %q, want %q",
			intelStats.IntelArtifactCompatibilityReceiptSHA256,
			wantReceiptDigest,
		)
	}
	if len(intelStats.CompiledModules) == 0 || len(intelStats.CacheHits) != 0 {
		t.Fatalf("first Intel build stats = %#v", intelStats)
	}

	portableStats, err := BuildFileWithStatsOpt(
		entry,
		filepath.Join(root, "portable.out"),
		tgt.Triple,
		opt,
	)
	if err != nil {
		t.Fatalf("portable build: %v", err)
	}
	if portableStats.CodegenCacheVariant !=
		"x64-target-features-v1|portable_baseline|sse2" {
		t.Fatalf("portable BuildStats variant = %q", portableStats.CodegenCacheVariant)
	}
	if portableStats.NativeArtifactCodegenManifestPath != "" {
		t.Fatalf(
			"public portable build wrote explicit manifest %q",
			portableStats.NativeArtifactCodegenManifestPath,
		)
	}
	if portableStats.IntelHostCPUIDSnapshotSHA256 != "" {
		t.Fatalf(
			"public portable build reported Intel host receipt %q",
			portableStats.IntelHostCPUIDSnapshotSHA256,
		)
	}
	if portableStats.IntelArtifactCompatibilityReceiptPath != "" {
		t.Fatalf(
			"public portable build reported Intel compatibility receipt %q",
			portableStats.IntelArtifactCompatibilityReceiptPath,
		)
	}
	if portableStats.IntelArtifactCompatibilityReceiptSHA256 != "" {
		t.Fatalf(
			"public portable build reported Intel compatibility receipt digest %q",
			portableStats.IntelArtifactCompatibilityReceiptSHA256,
		)
	}
	if portableStats.NativeArtifactSHA256 != "" {
		t.Fatalf(
			"public portable build reported bound artifact digest %q",
			portableStats.NativeArtifactSHA256,
		)
	}
	if len(portableStats.CompiledModules) == 0 || len(portableStats.CacheHits) != 0 {
		t.Fatalf("portable build reused Intel cache: %#v", portableStats)
	}

	intelCachedStats, err := buildFileWithStatsOptAndBoundIntelSelection(
		entry,
		filepath.Join(root, "intel-cached.out"),
		tgt.Triple,
		opt,
		bound,
	)
	if err != nil {
		t.Fatalf("cached Intel build: %v", err)
	}
	if intelCachedStats.CodegenCacheVariant != selection.CacheDiscriminator() ||
		intelCachedStats.IntelArtifactCompatibilityReceiptPath == "" ||
		intelCachedStats.IntelArtifactCompatibilityReceiptSHA256 == "" ||
		intelCachedStats.IntelHostCPUIDSnapshotSHA256 != wantHostFingerprint ||
		intelCachedStats.NativeArtifactSHA256 == "" ||
		len(intelCachedStats.CacheHits) == 0 ||
		len(intelCachedStats.CompiledModules) != 0 {
		t.Fatalf("cached Intel build stats = %#v", intelCachedStats)
	}
}

func TestExplicitIntelSelectionBuildBoundaryRejectsUnsupportedModes(t *testing.T) {
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	selection := mustIntelAVX2CodegenSelection(t, tgt, BuildOptions{})
	for _, opt := range []BuildOptions{
		{Emit: EmitObject},
		{InterfaceOnly: true},
	} {
		_, err := buildFileWithStatsOptAndCodegenSelection(
			"missing.tetra",
			"out",
			tgt.Triple,
			opt,
			&selection,
		)
		if err == nil || !strings.Contains(
			err.Error(),
			"explicit codegen selection requires executable codegen",
		) {
			t.Fatalf("explicit selection mode error = %v", err)
		}
	}
}

func TestBoundIntelSelectionBuildBoundaryRejectsMissingOrTargetDrift(t *testing.T) {
	if _, err := buildFileWithStatsOptAndBoundIntelSelection(
		"missing.tetra",
		"out",
		"linux-x64",
		BuildOptions{},
		nil,
	); err == nil || !strings.Contains(err.Error(), "missing bound Intel") {
		t.Fatalf("missing bound selection error = %v", err)
	}
	windowsTarget, err := ctarget.Parse("windows-x64")
	if err != nil {
		t.Fatalf("parse windows target: %v", err)
	}
	windowsBound := mustIntelAVX2BoundCodegenSelection(
		t,
		windowsTarget,
		BuildOptions{},
	)
	if _, err := buildFileWithStatsOptAndBoundIntelSelection(
		"missing.tetra",
		"out",
		"linux-x64",
		BuildOptions{},
		windowsBound,
	); err == nil || !strings.Contains(err.Error(), "does not match selection target") {
		t.Fatalf("bound selection target drift error = %v", err)
	}
}

func TestIntelSelectionAttestsCompilerOwnedRuntimeButNotLinkedObject(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"main.tetra": ("func main() -> Int\n" +
			"uses runtime:\n" +
			"    return core.time_now_ms()\n"),
	})
	entry := filepath.Join(root, "main.tetra")
	opt := BuildOptions{Jobs: 1}
	build, err := loadCheckedBuildWorld(entry, opt, true, "linux-x64")
	if err != nil {
		t.Fatalf("load checked world: %v", err)
	}
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	selection := mustIntelAVX2CodegenSelection(t, tgt, opt)
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatal("missing linux-x64 native backend")
	}
	var linked []*Object
	backend.link = func(_ string, objects []*Object, _ string) error {
		linked = append([]*Object(nil), objects...)
		return nil
	}
	native := nativeBuildTarget{
		target:    tgt,
		triple:    tgt.Triple,
		backend:   backend,
		selection: selection,
		codegen:   backend.codegen(selection.Options()),
	}
	mainObject := &Object{
		Target:              tgt.Triple,
		Module:              "main",
		CodegenCacheVariant: selection.CacheDiscriminator(),
		Code:                []byte{0xC3},
		Symbols:             []Symbol{{Name: build.checked.MainName, Offset: 0}},
		Relocs: []Reloc{{
			Kind: RelocCallRel32,
			Name: runtimeabi.MemoryBackendReserveSymbol,
		}},
	}
	opaqueLinkedObject := &Object{
		Target: tgt.Triple,
		Module: "opaque.linked",
		Code:   []byte{0xC3},
	}
	if err := linkNativeExecutable(
		filepath.Join(root, "out"),
		native,
		opt,
		build.checked,
		[]*Object{mainObject},
		[]linkedObject{{path: "opaque.tobj", obj: opaqueLinkedObject}},
		nil,
	); err != nil {
		t.Fatalf("linkNativeExecutable: %v", err)
	}

	generatedRuntimeCount := 0
	memoryProviderFound := false
	for _, obj := range linked {
		if obj == nil || !strings.HasPrefix(obj.Module, "__") {
			continue
		}
		generatedRuntimeCount++
		if obj.CodegenCacheVariant != selection.CacheDiscriminator() {
			t.Fatalf(
				"runtime object %q codegen variant = %q, selection = %q",
				obj.Module,
				obj.CodegenCacheVariant,
				selection.CacheDiscriminator(),
			)
		}
		for _, symbol := range obj.Symbols {
			if symbol.Name == runtimeabi.MemoryBackendReserveSymbol {
				memoryProviderFound = true
			}
		}
	}
	if generatedRuntimeCount == 0 {
		modules := make([]string, 0, len(linked))
		for _, obj := range linked {
			if obj == nil {
				modules = append(modules, "<nil>")
				continue
			}
			modules = append(modules, obj.Module)
		}
		t.Fatalf("linked objects missing compiler-owned runtime: %q", modules)
	}
	if !memoryProviderFound {
		t.Fatal("linked objects missing compiler-owned memory runtime provider")
	}
	if opaqueLinkedObject.CodegenCacheVariant != "" {
		t.Fatalf(
			"opaque linked object was falsely attested as %q",
			opaqueLinkedObject.CodegenCacheVariant,
		)
	}
}

func TestCompilerGeneratedNativeObjectAttestationRejectsSelectionDrift(t *testing.T) {
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	selection := mustIntelAVX2CodegenSelection(t, tgt, BuildOptions{})
	native := nativeBuildTarget{
		target:    tgt,
		triple:    tgt.Triple,
		selection: selection,
	}

	for _, tc := range []struct {
		name string
		obj  *Object
		want string
	}{
		{
			name: "foreign variant",
			obj: &Object{
				Target: "linux-x64",
				CodegenCacheVariant: ("x64-target-features-v1|" +
					"portable_baseline|sse2"),
			},
			want: "does not match selection",
		},
		{
			name: "foreign target",
			obj:  &Object{Target: "windows-x64"},
			want: "does not match selection target",
		},
		{
			name: "emitted ISA above selection",
			obj: &Object{
				Target:                "linux-x64",
				EmittedISARequirement: tobj.EmittedISARequirementIntelAVX512F,
			},
			want: "emitted ISA requirement",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := attestCompilerGeneratedNativeObject(native, tc.obj)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("attestation error = %v", err)
			}
		})
	}
}

func TestConfigureNativeBuildTargetCodegenPreservesIntelSelection(t *testing.T) {
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatal("missing linux-x64 native backend")
	}
	selection := mustIntelAVX2CodegenSelection(t, tgt, BuildOptions{})
	native := nativeBuildTarget{
		target:    tgt,
		triple:    tgt.Triple,
		backend:   backend,
		selection: selection,
	}
	if err := configureNativeBuildTargetCodegen(&native, BuildOptions{
		DebugInfo:                        true,
		ReleaseOptimize:                  true,
		EmitRuntimeHeapTelemetry:         true,
		RuntimeHeapTelemetryDir:          "telemetry",
		RuntimeHeapTelemetryProgram:      "app",
		RuntimeHeapTelemetryMain:         "main",
		RuntimeHeapTelemetryActorDomains: true,
	}); err != nil {
		t.Fatalf("configureNativeBuildTargetCodegen: %v", err)
	}
	if native.selection.CacheDiscriminator() != selection.CacheDiscriminator() {
		t.Fatalf(
			"configured selection = %q, want %q",
			native.selection.CacheDiscriminator(),
			selection.CacheDiscriminator(),
		)
	}
	configured := native.selection.Options()
	if !configured.DebugInfo || !configured.ReleaseOptimize ||
		configured.RuntimeHeapTelemetryProgram != "app" ||
		!configured.RuntimeHeapTelemetryActorDomains || native.codegen == nil {
		t.Fatalf("configured native target = %#v", native)
	}
}

func mustIntelAVX2CodegenSelection(
	t *testing.T,
	tgt ctarget.Target,
	opt BuildOptions,
) buildnative.CodegenSelection {
	t.Helper()
	profile := mustIntelAVX2TargetProfile(t)
	selection, err := buildnative.IntelCodegenSelectionForProfile(
		tgt,
		opt,
		profile,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForProfile: %v", err)
	}
	return selection
}

func mustIntelAVX2BoundCodegenSelection(
	t *testing.T,
	tgt ctarget.Target,
	opt BuildOptions,
) buildnative.BoundIntelCodegenSelection {
	t.Helper()
	evidence := mustIntelAVX2HostEvidence(t)
	bound, err := buildnative.IntelCodegenSelectionForCapturedHost(
		tgt,
		opt,
		evidence,
		x64.IntelISATierAVX2,
	)
	if err != nil {
		t.Fatalf("IntelCodegenSelectionForCapturedHost: %v", err)
	}
	return bound
}

func mustIntelAVX2TargetProfile(t *testing.T) x64.IntelTargetProfile {
	t.Helper()
	profile, err := mustIntelAVX2HostEvidence(t).Profile()
	if err != nil {
		t.Fatalf("CapturedIntelHostEvidence.Profile: %v", err)
	}
	return profile
}

func mustIntelAVX2HostEvidence(t *testing.T) x64.CapturedIntelHostEvidence {
	t.Helper()
	evidence, err := x64.ResolveIntelHostEvidence(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	})
	if err != nil {
		t.Fatalf("ResolveIntelHostEvidence: %v", err)
	}
	return evidence
}

func mustIntelCacheVariantMemoryState(
	t *testing.T,
	build checkedBuildWorld,
	target string,
) *memorypipeline.State {
	t.Helper()
	state, err := buildMemoryStateForTarget(build.checked, target)
	if err != nil {
		t.Fatalf("build memory state: %v", err)
	}
	return state
}
