package compiler

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeabi"
	ctarget "tetra_language/compiler/target"
)

// Provider origin is distinct from checked source authority and from a strict
// link result. No caller supplies objects, origins, options, or output paths.
// This private route does not assert that the embedded pair or host is fresh.
type loopCurrentOwnerNativeProvidersV1 struct {
	origin      *loopCurrentOwnerNativeProvidersOriginV1
	source      *loopCurrentOwnerNativeSourceObjectsV1
	objects     []*Object
	linkOrigin  linkcore.ClosedIslandLinkOriginV1
	selection   buildnative.CodegenSelection
	target      string
	mainName    string
	scalarCount int
	artifactISA string
}

type loopCurrentOwnerNativeProvidersOriginV1 struct {
	result       *loopCurrentOwnerNativeProvidersV1
	source       *loopCurrentOwnerNativeSourceObjectsV1
	sourceOrigin *loopCurrentOwnerNativeSourceObjectsOriginV1
	objects      []*Object
	wires        [][]byte
	linkOrigin   linkcore.ClosedIslandLinkOriginV1
	selection    buildnative.CodegenSelection
	target       string
	mainName     string
	scalarCount  int
	artifactISA  string
}

// This factory emits and retains only in-memory provider objects. Selection
// cannot turn a source receipt into runtime-root, link, or output authority.
func prepareLoopCurrentOwnerNativeProvidersV1(
	source *loopCurrentOwnerNativeSourceObjectsV1,
) (*loopCurrentOwnerNativeProvidersV1, error) {
	if err := source.verifySourceObjectsV1(); err != nil {
		return nil, err
	}
	permit := source.permit
	target, err := ctarget.Parse(permit.target)
	if err != nil {
		return nil, err
	}
	native := nativeBuildTarget{target: target, triple: permit.target, selection: permit.selection}
	scalarCount, err := loopCurrentOwnerNativeScalarCountV1(source.objects)
	if err != nil {
		return nil, err
	}
	objects := slices.Clone(source.objects)
	linkOrigin := linkcore.ClosedIslandLinkOriginV1{Sources: slices.Clone(source.sources)}
	retainSelected := func(selected []*Object, appended int) error {
		before := len(objects)
		if len(selected) != before+appended || !slices.Equal(selected[:before], objects) {
			return fmt.Errorf(
				"compiler: loop current owner provider selector changed its exact suffix or prefix",
			)
		}
		if err := validateClosedIslandOriginPrefixV2(objects, &linkOrigin); err != nil {
			return err
		}
		if err := finalizeCompilerGeneratedObjectsV9(selected[before:], native.triple, 0); err != nil {
			return err
		}
		for _, object := range selected[before:] {
			if err := attestCompilerGeneratedNativeObject(native, object); err != nil {
				return err
			}
			// Capture the actual selector-return object after only the same
			// metadata attachment used by the ordinary production link path.
			generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(object)
			if err != nil {
				return err
			}
			linkOrigin.Generated = append(linkOrigin.Generated, generated)
		}
		objects = selected
		return nil
	}
	selected, err := scalarrt.SelectProvider(native.triple, objects)
	if err != nil {
		return nil, err
	}
	if err := retainSelected(selected, scalarCount); err != nil {
		return nil, err
	}
	if err := validateAutoIslandClosedSelectedProductV2(
		objects, len(source.objects), permit.options.IslandsDebug,
	); err != nil {
		return nil, err
	}
	selected, err = buildruntime.SelectKernelMemrtBindingV1(native.triple, objects, nil)
	if err != nil {
		return nil, err
	}
	if err := retainSelected(selected, 4); err != nil {
		return nil, err
	}
	artifactISA, err := buildnative.NativeArtifactISARequirementForExecutable(
		objects, native.triple, native.selection.CacheDiscriminator(),
	)
	if err != nil {
		return nil, err
	}
	wires := make([][]byte, len(objects))
	for index, object := range objects {
		wires[index], err = tobj.MarshalObject(object)
		if err != nil {
			return nil, err
		}
	}
	result := &loopCurrentOwnerNativeProvidersV1{
		source: source, objects: slices.Clone(objects), linkOrigin: linkOrigin,
		selection: permit.selection, target: permit.target, mainName: permit.mainName,
		scalarCount: scalarCount, artifactISA: artifactISA,
	}
	result.origin = &loopCurrentOwnerNativeProvidersOriginV1{
		result: result, source: source, sourceOrigin: source.origin,
		objects: slices.Clone(objects), wires: wires,
		linkOrigin: linkcore.ClosedIslandLinkOriginV1{
			Sources: slices.Clone(linkOrigin.Sources), Generated: slices.Clone(linkOrigin.Generated),
		},
		selection: permit.selection, target: permit.target, mainName: permit.mainName,
		scalarCount: scalarCount, artifactISA: artifactISA,
	}
	if err := result.verifyProvidersV1(); err != nil {
		return nil, err
	}
	return result, nil
}

func loopCurrentOwnerNativeScalarCountV1(objects []*Object) (int, error) {
	count := 0
	for _, object := range objects {
		if object == nil {
			return 0, fmt.Errorf("compiler: loop current owner source object is absent")
		}
		switch object.Module {
		case runtimeabi.ScalarTrapRuntimeModuleV1, runtimeabi.MemoryRuntimeV2Module,
			runtimeabi.MemoryRuntimeIslandConsumerModuleV2,
			runtimeabi.MemoryRuntimeIslandBackingModuleV1,
			runtimeabi.MemoryRuntimeIslandBootstrapModuleV1:
			return 0, fmt.Errorf("compiler: loop current owner source supplies a provider module")
		}
		for _, symbol := range object.Symbols {
			if symbol.Name == runtimeabi.ScalarTrapSymbolV1 ||
				autoIslandStandalonePrivateMemorySymbol(symbol.Name) {
				return 0, fmt.Errorf("compiler: loop current owner source supplies a provider entry")
			}
		}
		for _, relocation := range object.Relocs {
			if relocation.Name != runtimeabi.ScalarTrapSymbolV1 {
				continue
			}
			if relocation.Kind != tobj.RelocCallRel32 || relocation.Addend != 0 {
				return 0, fmt.Errorf("compiler: loop current owner scalar trap is not a canonical direct call")
			}
			count = 1
		}
	}
	return count, nil
}

// Verification compares fresh canonical constructor bytes but never replaces
// the captured selector-return origins. It replays the genuine source receipt
// before provider checks, and checks live source again after those checks.
func (result *loopCurrentOwnerNativeProvidersV1) verifyProvidersV1() error {
	if result == nil || result.origin == nil || result.origin.result != result ||
		result.source == nil || result.source != result.origin.source ||
		result.source.origin != result.origin.sourceOrigin ||
		!slices.Equal(result.objects, result.origin.objects) ||
		!reflect.DeepEqual(result.linkOrigin, result.origin.linkOrigin) ||
		!reflect.DeepEqual(result.selection, result.origin.selection) ||
		result.target != result.origin.target || result.mainName != result.origin.mainName ||
		result.scalarCount != result.origin.scalarCount ||
		result.artifactISA != result.origin.artifactISA {
		return fmt.Errorf("compiler: loop current owner provider origin changed")
	}
	if err := result.source.verifySourceObjectsV1(); err != nil {
		return err
	}
	permit := result.source.permit
	sourceCount := len(result.source.objects)
	if sourceCount == 0 || result.scalarCount < 0 || result.scalarCount > 1 ||
		len(result.objects) != sourceCount+result.scalarCount+4 ||
		len(result.origin.wires) != len(result.objects) ||
		!slices.Equal(result.objects[:sourceCount], result.source.objects) ||
		!reflect.DeepEqual(result.linkOrigin.Sources, result.source.sources) ||
		result.target != "linux-x64" || result.target != permit.target ||
		result.mainName == "" || result.mainName != permit.mainName ||
		!reflect.DeepEqual(result.selection, permit.selection) {
		return fmt.Errorf("compiler: loop current owner selected inventory or source identity changed")
	}
	if err := result.selection.Validate(); err != nil {
		return err
	}
	if result.selection.TargetTriple() != result.target {
		return fmt.Errorf("compiler: loop current owner selected target changed")
	}
	scalarCount, err := loopCurrentOwnerNativeScalarCountV1(result.source.objects)
	if err != nil || scalarCount != result.scalarCount {
		return fmt.Errorf("compiler: loop current owner scalar selection changed: %v", err)
	}
	for index, object := range result.objects {
		if object == nil || object.Target != result.target ||
			object.CodegenCacheVariant != result.selection.CacheDiscriminator() {
			return fmt.Errorf(
				"compiler: loop current owner selected object target or variant changed at %d",
				index,
			)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil || !bytes.Equal(wire, result.origin.wires[index]) {
			return fmt.Errorf(
				"compiler: loop current owner selected object wire changed at %d: %v",
				index,
				err,
			)
		}
	}
	if err := validateClosedIslandOriginPrefixV2(result.objects, &result.linkOrigin); err != nil {
		return err
	}
	if err := validateAutoIslandClosedSelectedProductV2(
		result.objects, sourceCount, permit.options.IslandsDebug,
	); err != nil {
		return err
	}
	if err := result.verifyCanonicalProvidersV1(); err != nil {
		return err
	}
	if err := linkcore.ValidateClosedIslandInputV1(result.objects, result.linkOrigin); err != nil {
		return err
	}
	artifactISA, err := buildnative.NativeArtifactISARequirementForExecutable(
		result.objects, result.target, result.selection.CacheDiscriminator(),
	)
	if err != nil || artifactISA != result.artifactISA {
		return fmt.Errorf("compiler: loop current owner artifact ISA requirement changed: %v", err)
	}
	return result.source.verifyRetainedSourceObjectsV1()
}

func (result *loopCurrentOwnerNativeProvidersV1) verifyCanonicalProvidersV1() error {
	target, err := ctarget.Parse(result.target)
	if err != nil {
		return err
	}
	native := nativeBuildTarget{target: target, triple: result.target, selection: result.selection}
	constructors := []func() (*Object, error){
		memrt.BuildLinuxX64IslandConsumerObject,
		memrt.BuildLinuxX64IslandBackingObject,
		memrt.BuildLinuxX64IslandBootstrapObject,
	}
	if result.scalarCount == 1 {
		constructors = append([]func() (*Object, error){scalarrt.BuildLinuxX64Object}, constructors...)
	}
	first := len(result.source.objects)
	for index, constructor := range constructors {
		canonical, err := constructor()
		if err != nil {
			return err
		}
		if err := finalizeCompilerGeneratedObjectsV9([]*Object{canonical}, result.target, 0); err != nil {
			return err
		}
		if err := attestCompilerGeneratedNativeObject(native, canonical); err != nil {
			return err
		}
		if err := compareLoopCurrentOwnerNativeProviderWireV1(
			result.objects[first+index],
			canonical,
		); err != nil {
			return err
		}
	}
	full := result.objects[len(result.objects)-1]
	profile, err := memrt.ValidateProviderObject(full)
	if err != nil || profile != memrt.MemoryRuntimeProviderProfileV2Full {
		return fmt.Errorf("compiler: loop current owner selected provider is not V2Full: %v", err)
	}
	canonicalFull, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject(result.target)
	if err != nil {
		return err
	}
	// Preserve the buildnative selected-full-provider guard exactly: only the
	// effective variant may differ from the canonical constructor result.
	canonicalFull.CodegenCacheVariant = result.selection.CacheDiscriminator()
	return compareLoopCurrentOwnerNativeProviderWireV1(full, canonicalFull)
}

func compareLoopCurrentOwnerNativeProviderWireV1(selected, canonical *Object) error {
	want, err := tobj.MarshalObject(canonical)
	if err != nil {
		return err
	}
	got, err := tobj.MarshalObject(selected)
	if err != nil || !bytes.Equal(got, want) {
		return fmt.Errorf(
			"compiler: loop current owner selected provider differs from its canonical constructor: %v",
			err,
		)
	}
	return nil
}

// The image is issued only by the strict StaticV2 linker transaction. It is
// never reconstructed from diagnostic bytes or a caller's generic frozen ELF.
type loopCurrentOwnerNativeExecutableV1 struct {
	origin    *loopCurrentOwnerNativeExecutableOriginV1
	providers *loopCurrentOwnerNativeProvidersV1
	image     *elf.FrozenLinuxX64V3
	digest    [sha256.Size]byte
}

type loopCurrentOwnerNativeExecutableOriginV1 struct {
	mu             sync.Mutex
	written        bool
	result         *loopCurrentOwnerNativeExecutableV1
	providers      *loopCurrentOwnerNativeProvidersV1
	providerOrigin *loopCurrentOwnerNativeProvidersOriginV1
	image          *elf.FrozenLinuxX64V3
	digest         [sha256.Size]byte
	target         string
	mainName       string
	selection      buildnative.CodegenSelection
}

func freezeLoopCurrentOwnerNativeExecutableV1(
	providers *loopCurrentOwnerNativeProvidersV1,
) (*loopCurrentOwnerNativeExecutableV1, error) {
	if err := providers.verifyProvidersV1(); err != nil {
		return nil, err
	}
	// The current closed-source final observer does not admit scalar-trap
	// calls. Do not turn canonical scalar construction into that permission.
	if providers.scalarCount != 0 {
		return nil, fmt.Errorf(
			"compiler: loop current owner StaticV2 source contract does not admit scalar trap calls",
		)
	}
	image, err := linker.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		providers.objects, providers.mainName, providers.linkOrigin,
	)
	if err != nil {
		return nil, err
	}
	// This repeats the full selected-provider and source checks after link,
	// before any output argument exists or an executable authority is issued.
	if err := providers.verifyProvidersV1(); err != nil {
		return nil, err
	}
	if image == nil || len(image.BytesCopyV3()) == 0 {
		return nil, fmt.Errorf("compiler: loop current owner strict linker returned no image")
	}
	digest := sha256.Sum256(image.BytesCopyV3())
	result := &loopCurrentOwnerNativeExecutableV1{providers: providers, image: image, digest: digest}
	result.origin = &loopCurrentOwnerNativeExecutableOriginV1{
		result: result, providers: providers, providerOrigin: providers.origin,
		image: image, digest: digest, target: providers.target, mainName: providers.mainName,
		selection: providers.selection,
	}
	return result, nil
}

func (result *loopCurrentOwnerNativeExecutableV1) verifyExecutableV1() error {
	if result == nil || result.origin == nil {
		return fmt.Errorf("compiler: loop current owner executable origin is absent")
	}
	origin := result.origin
	origin.mu.Lock()
	defer origin.mu.Unlock()
	return result.verifyExecutableLockedV1(origin)
}

func (result *loopCurrentOwnerNativeExecutableV1) verifyExecutableLockedV1(
	origin *loopCurrentOwnerNativeExecutableOriginV1,
) error {
	if result.origin != origin || origin.result != result || origin.written ||
		result.providers == nil || result.providers != origin.providers ||
		result.providers.origin != origin.providerOrigin ||
		result.image == nil || result.image != origin.image || result.digest != origin.digest ||
		result.providers.target != origin.target || result.providers.mainName != origin.mainName ||
		!reflect.DeepEqual(result.providers.selection, origin.selection) {
		return fmt.Errorf("compiler: loop current owner executable origin changed or was consumed")
	}
	if err := result.providers.verifyProvidersV1(); err != nil {
		return err
	}
	raw := result.image.BytesCopyV3()
	if len(raw) == 0 || sha256.Sum256(raw) != origin.digest {
		return fmt.Errorf("compiler: loop current owner frozen executable bytes changed")
	}
	return nil
}

// All validation precedes the existing atomic frozen-image writer. A failed
// validation cannot create or replace output. The issuing origin serializes
// successful consumption; copied results cannot share its output authority.
func writeLoopCurrentOwnerNativeExecutableV1(
	result *loopCurrentOwnerNativeExecutableV1, outputPath string,
) error {
	if result == nil || result.origin == nil {
		return fmt.Errorf("compiler: loop current owner executable origin is absent")
	}
	origin := result.origin
	origin.mu.Lock()
	defer origin.mu.Unlock()
	if err := result.verifyExecutableLockedV1(origin); err != nil {
		return err
	}
	if err := result.image.WriteV3(outputPath); err != nil {
		return err
	}
	origin.written = true
	return nil
}
