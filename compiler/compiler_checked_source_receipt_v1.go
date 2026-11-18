package compiler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/internal/strictjson"
)

// A checked-source receipt is a compiler-local snapshot, not a serialized
// credential. Only the closed route constructors below can create one. Its
// verifier re-emits every source module, including cache hits, from the
// checked and lowered state before it compares retained TOBJ wires.
type checkedSourceRouteV1 uint8

const (
	checkedSourceP68V1 checkedSourceRouteV1 = iota + 1
	checkedSourceAutoIslandV1
	checkedSourceAutoIslandClosedV2
	checkedSourceExplicitIslandStaticV2
)

type checkedSourceModuleIdentityV1 struct {
	name           string
	objectless     bool
	compiled       bool
	sourceHash     [32]byte
	dependencyHash [32]byte
	apiHash        string
	planDigest     string
	loweringDigest string
	profileWire    []byte
	object         *tobj.Object
	wire           []byte
}

type checkedSourceModuleV1 struct {
	object      *tobj.Object
	wire        []byte
	wireHash    [32]byte
	emission    *x64obj.P68CodeWitnessV3
	instruction x64obj.P68InstructionInventoryV3
}

type checkedSourceReceiptV1 struct {
	route         checkedSourceRouteV1
	optionsWire   []byte
	worldWire     []byte
	sourceModules []checkedSourceModuleIdentityV1
	modules       map[string]checkedSourceModuleV1
}

// The wrappers are deliberately different types. An Island receipt cannot be
// passed to a P68 consumer, and none grants final-image placement or admission.
type p68CheckedSourceWitnessV3 struct{ *checkedSourceReceiptV1 }
type autoIslandCheckedSourceReceiptV1 struct{ *checkedSourceReceiptV1 }

// The closed-product receipt is private consistency evidence. It is made
// from a copy of original source bytes taken before semantic AST mutation,
// then from a separate canonical check and re-emission of those bytes.
type autoIslandClosedSourceSnapshotV2 struct {
	*closedIslandSourceSnapshotV2
}

type closedIslandSourceSnapshotV2 struct {
	route      checkedSourceRouteV1
	world      *World
	worldWire  []byte
	optionWire []byte
	preOptions BuildOptions
	files      []autoIslandClosedSourceFileV2
}

type autoIslandClosedSourceFileV2 struct {
	module        string
	path          string
	interfaceHash string
	src           []byte
	object        *FileAST
}

type autoIslandClosedCheckedSourceReceiptV2 struct {
	*checkedSourceReceiptV1
	snapshot *autoIslandClosedSourceSnapshotV2
}

// captureAutoIslandClosedSourceSnapshotV2 must run on the parsed world before
// semantic checking. It copies source bytes and world identity; it does not
// accept a caller's route flag as proof of classification.
func captureAutoIslandClosedSourceSnapshotV2(
	world *World, preOpt BuildOptions,
) (*autoIslandClosedSourceSnapshotV2, error) {
	s, err := captureClosedIslandSourceSnapshotV2(
		checkedSourceAutoIslandClosedV2, world, preOpt,
	)
	if err != nil {
		return nil, err
	}
	return &autoIslandClosedSourceSnapshotV2{s}, nil
}

func closedIslandSourceRouteEligibleV2(
	route checkedSourceRouteV1, world *World, opt BuildOptions,
) bool {
	switch route {
	case checkedSourceAutoIslandClosedV2:
		return autoIslandClosedSourceProductEligibleV2(world, opt, true, "linux-x64")
	case checkedSourceExplicitIslandStaticV2:
		return explicitIslandStaticSourceEligibleV2(world, opt)
	default:
		return false
	}
}

func captureClosedIslandSourceSnapshotV2(
	route checkedSourceRouteV1, world *World, preOpt BuildOptions,
) (*closedIslandSourceSnapshotV2, error) {
	if !closedIslandSourceRouteEligibleV2(route, world, preOpt) {
		return nil, fmt.Errorf("closed Island source classifier rejected route %d", route)
	}
	wire, err := p68WorldMetadataWireV3(world)
	if err != nil {
		return nil, err
	}
	optionWire, err := json.Marshal(preOpt)
	if err != nil {
		return nil, err
	}
	s := &closedIslandSourceSnapshotV2{
		route: route,
		world: world, worldWire: bytes.Clone(wire),
		optionWire: bytes.Clone(optionWire), preOptions: preOpt,
		files: make([]autoIslandClosedSourceFileV2, 0, len(world.Files)),
	}
	for _, file := range world.Files {
		if file == nil || world.ByModule[file.Module] != file {
			return nil, fmt.Errorf("closed AutoIsland source module identity changed")
		}
		s.files = append(s.files, autoIslandClosedSourceFileV2{
			module: file.Module, path: file.Path,
			interfaceHash: file.InterfaceHash,
			src:           bytes.Clone(file.Src), object: file,
		})
	}
	return s, nil
}

func (s *closedIslandSourceSnapshotV2) freshWorldV2() (*World, error) {
	if s == nil || s.world == nil || len(s.files) == 0 ||
		len(s.world.Files) != len(s.files) {
		return nil, fmt.Errorf("closed AutoIsland source snapshot is incomplete")
	}
	currentWire, err := p68WorldMetadataWireV3(s.world)
	if err != nil || !bytes.Equal(currentWire, s.worldWire) {
		return nil, fmt.Errorf("closed AutoIsland source world changed: %v", err)
	}
	actual := s.world
	fresh := &World{
		EntryPath: actual.EntryPath, EntryModule: actual.EntryModule,
		Root:             actual.Root,
		SourceRoots:      append([]string(nil), actual.SourceRoots...),
		DependencyRoots:  append([]ModuleRoot(nil), actual.DependencyRoots...),
		InterfaceModules: make(map[string]bool, len(actual.InterfaceModules)),
		InterfaceHashes:  make(map[string]string, len(actual.InterfaceHashes)),
		Files:            make([]*FileAST, 0, len(s.files)),
		ByModule:         make(map[string]*FileAST, len(s.files)),
	}
	for i := range fresh.DependencyRoots {
		fresh.DependencyRoots[i].SourceRoots = append(
			[]string(nil), actual.DependencyRoots[i].SourceRoots...,
		)
	}
	for k, v := range actual.InterfaceModules {
		fresh.InterfaceModules[k] = v
	}
	for k, v := range actual.InterfaceHashes {
		fresh.InterfaceHashes[k] = v
	}
	for i, retained := range s.files {
		if actual.Files[i] != retained.object ||
			actual.ByModule[retained.module] != retained.object ||
			retained.object.Module != retained.module ||
			retained.object.Path != retained.path ||
			retained.object.InterfaceHash != retained.interfaceHash ||
			!bytes.Equal(retained.object.Src, retained.src) {
			return nil, fmt.Errorf("closed AutoIsland source object changed for %q", retained.module)
		}
		file, err := frontend.ParseFile(bytes.Clone(retained.src), retained.path)
		if err != nil || file.Module != retained.module ||
			file.InterfaceHash != retained.interfaceHash ||
			fresh.ByModule[file.Module] != nil {
			return nil, fmt.Errorf(
				"closed AutoIsland source %q cannot be reparsed: %v",
				retained.module,
				err,
			)
		}
		fresh.Files = append(fresh.Files, file)
		fresh.ByModule[file.Module] = file
	}
	if !closedIslandSourceRouteEligibleV2(s.route, fresh, s.preOptions) {
		return nil, fmt.Errorf("closed Island fresh source classifier rejected route %d", s.route)
	}
	return fresh, nil
}

// prepareAutoIslandClosedCheckedSourceReceiptV2 rechecks original bytes through
// the canonical V2 semantic, Memory, lowering and Code paths. The caller's
// checked/lowered state must independently reproduce the same retained wires.
func prepareAutoIslandClosedCheckedSourceReceiptV2(
	snapshot *autoIslandClosedSourceSnapshotV2,
	build checkedBuildWorld,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	effectiveOpt BuildOptions,
	linkedObjects []linkedObject,
) (*autoIslandClosedCheckedSourceReceiptV2, error) {
	if snapshot == nil {
		return nil, fmt.Errorf("closed AutoIsland source snapshot is absent")
	}
	receipt, err := prepareClosedIslandCheckedSourceReceiptV2(
		checkedSourceAutoIslandClosedV2, snapshot.closedIslandSourceSnapshotV2,
		build, lowering, memoryState, plan, selection, effectiveOpt, linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	return &autoIslandClosedCheckedSourceReceiptV2{receipt, snapshot}, nil
}

func closedIslandPreOptionsV2(
	route checkedSourceRouteV1, buildRoute autoMemoryRuntimeRoute,
	effectiveOpt BuildOptions,
) (BuildOptions, error) {
	if !effectiveOpt.MemoryRuntimeV2 {
		return BuildOptions{}, fmt.Errorf("closed Island V2 option is absent")
	}
	switch route {
	case checkedSourceAutoIslandClosedV2:
		if buildRoute != autoMemoryRuntimeIslandClosedV2 ||
			effectiveOpt.MemoryRuntimePolicy != MemoryRuntimeAuto {
			return BuildOptions{}, fmt.Errorf("closed AutoIsland route changed")
		}
		preOpt := effectiveOpt
		preOpt.MemoryRuntimeV2 = false
		return preOpt, nil
	case checkedSourceExplicitIslandStaticV2:
		if buildRoute != autoMemoryRuntimeNone ||
			effectiveOpt.MemoryRuntimePolicy != MemoryRuntimeV2 {
			return BuildOptions{}, fmt.Errorf("explicit static Island route changed")
		}
		return effectiveOpt, nil
	default:
		return BuildOptions{}, fmt.Errorf("closed Island source route is unknown")
	}
}

// The original-source path is shared only after a closed route and exact
// option transition have been proved. No receipt produced here is a permit.
func prepareClosedIslandCheckedSourceReceiptV2(
	route checkedSourceRouteV1,
	snapshot *closedIslandSourceSnapshotV2,
	build checkedBuildWorld,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	effectiveOpt BuildOptions,
	linkedObjects []linkedObject,
) (*checkedSourceReceiptV1, error) {
	if snapshot == nil || snapshot.route != route || build.world != snapshot.world {
		return nil, fmt.Errorf("closed Island route or original source is absent")
	}
	preOpt, err := closedIslandPreOptionsV2(route, build.autoMemoryRuntimeRoute, effectiveOpt)
	if err != nil {
		return nil, err
	}
	optionWire, err := json.Marshal(preOpt)
	if err != nil || !bytes.Equal(optionWire, snapshot.optionWire) {
		return nil, fmt.Errorf("closed Island build options changed: %v", err)
	}
	fresh, err := snapshot.freshWorldV2()
	if err != nil {
		return nil, err
	}
	if err := validateTargetExportedFFIAST(fresh, "linux-x64"); err != nil {
		return nil, err
	}
	checkOpt := semanticsCheckOptionsForTarget(true, "linux-x64")
	checkOpt.CanonicalAggregateReleaseV1 = true
	// preOpt is the option set the build checked with, so the replay admits
	// the conditional consume join exactly where the build did.
	checkOpt.ExplicitMemoryRuntimeV2 = preOpt.MemoryRuntimeV2
	checked, err := semantics.CheckWorldOpt(fresh, checkOpt)
	if err != nil {
		return nil, err
	}
	for i := range fresh.Files {
		originalAST, err := checkedSourceASTWithoutPositionsV2(build.world.Files[i])
		if err != nil {
			return nil, err
		}
		freshAST, err := checkedSourceASTWithoutPositionsV2(fresh.Files[i])
		if err != nil || !bytes.Equal(originalAST, freshAST) {
			return nil, fmt.Errorf("closed AutoIsland checked AST differs from original source for %q: %v",
				fresh.Files[i].Module, err)
		}
	}
	if err := validateTargetExportedFFIABI(checked, "linux-x64"); err != nil {
		return nil, err
	}
	if err := validateNativeRuntimeBeforeCodegen(checked, "linux-x64"); err != nil {
		return nil, err
	}
	state, err := buildMemoryStateForTarget(checked, "linux-x64", effectiveOpt)
	if err != nil {
		return nil, err
	}
	freshLowering, err := lowerMemoryStateForBuild(checked, state, "linux-x64", effectiveOpt, nil)
	if err != nil {
		return nil, err
	}
	derived, err := prepareCheckedSourceCoreV1(
		route, fresh, checked,
		freshLowering, state, plan, selection, effectiveOpt, linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	actual, err := prepareCheckedSourceCoreV1(
		route, build.world, build.checked,
		lowering, memoryState, plan, selection, effectiveOpt, linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	if err := compareCheckedSourceReceiptsV1(derived, actual); err != nil {
		return nil, err
	}
	return derived, nil
}

// Fragment loading can retain original file positions while its source bytes
// are a canonical merged module. Compare all parsed/checker AST content except
// location triples; complete object and metadata checks still bind locations
// if they affect emission. UseNumber prevents large literals collapsing while
// projecting the AST through JSON.
func checkedSourceASTWithoutPositionsV2(file *FileAST) ([]byte, error) {
	if file == nil {
		return nil, fmt.Errorf("closed AutoIsland AST is missing")
	}
	wire, err := json.Marshal(file)
	if err != nil {
		return nil, err
	}
	var parsed any
	if err := strictjson.DecodeUseNumber(wire, &parsed, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	var strip func(any) any
	strip = func(value any) any {
		switch typed := value.(type) {
		case map[string]any:
			if len(typed) == 3 {
				_, file := typed["File"]
				_, line := typed["Line"]
				_, col := typed["Col"]
				if file && line && col {
					return nil
				}
			}
			for key, item := range typed {
				typed[key] = strip(item)
			}
		case []any:
			for i, item := range typed {
				typed[i] = strip(item)
			}
		}
		return value
	}
	return json.Marshal(strip(parsed))
}

// sourcePrefixForLinkV2 binds every placed source object in module order.
// Objectless modules remain in the compiler receipt and have no placement.
func (r *autoIslandClosedCheckedSourceReceiptV2) sourcePrefixForLinkV2(
	objects []*Object, effectiveOpt BuildOptions,
) ([]linkcore.ClosedIslandSourceObjectV1, error) {
	if r == nil || r.snapshot == nil {
		return nil, fmt.Errorf("closed AutoIsland source receipt is absent")
	}
	return r.checkedSourceReceiptV1.closedIslandSourcePrefixForLinkV2(
		checkedSourceAutoIslandClosedV2, r.snapshot.closedIslandSourceSnapshotV2,
		autoMemoryRuntimeIslandClosedV2, objects, effectiveOpt,
	)
}

func (r *checkedSourceReceiptV1) closedIslandSourcePrefixForLinkV2(
	route checkedSourceRouteV1,
	snapshot *closedIslandSourceSnapshotV2,
	buildRoute autoMemoryRuntimeRoute,
	objects []*Object,
	effectiveOpt BuildOptions,
) ([]linkcore.ClosedIslandSourceObjectV1, error) {
	if r == nil || snapshot == nil || r.route != route || snapshot.route != route {
		return nil, fmt.Errorf("closed Island source receipt route changed")
	}
	preOpt, err := closedIslandPreOptionsV2(route, buildRoute, effectiveOpt)
	if err != nil {
		return nil, err
	}
	optionWire, err := json.Marshal(preOpt)
	if err != nil || !bytes.Equal(optionWire, snapshot.optionWire) {
		return nil, fmt.Errorf("closed Island source options changed: %v", err)
	}
	if _, err := snapshot.freshWorldV2(); err != nil {
		return nil, err
	}
	result := make([]linkcore.ClosedIslandSourceObjectV1, 0, len(r.modules))
	for _, source := range r.sourceModules {
		if source.objectless {
			continue
		}
		if len(result) >= len(objects) || objects[len(result)] != source.object {
			return nil, fmt.Errorf("closed AutoIsland source object order changed for %q", source.name)
		}
		module, ok := r.modules[source.name]
		if !ok || module.object != source.object {
			return nil, fmt.Errorf("closed AutoIsland source module is absent")
		}
		origin, err := linkcore.CaptureClosedIslandSourceObjectV1(
			source.name, source.object, source.wire, module.instruction,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, origin)
	}
	if len(result) != len(objects) {
		return nil, fmt.Errorf("closed AutoIsland source object count changed")
	}
	return result, nil
}

func prepareP68CheckedSourceWitnessV3(
	world *World,
	checked *semantics.CheckedProgram,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	opt BuildOptions,
	linkedObjects []linkedObject,
) (*p68CheckedSourceWitnessV3, error) {
	receipt, err := prepareCheckedSourceCoreV1(
		checkedSourceP68V1, world, checked, lowering, memoryState,
		plan, selection, opt, linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	return &p68CheckedSourceWitnessV3{receipt}, nil
}

// prepareAutoIslandCheckedSourceReceiptV1 has no production call site yet.
// The route must have come from the parsed-world Auto classifier before the
// canonical V2 semantic check. Rechecking that classifier below prevents a
// caller from using a forged route field as source authority.
func prepareAutoIslandCheckedSourceReceiptV1(
	build checkedBuildWorld,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	opt BuildOptions,
	linkedObjects []linkedObject,
) (*autoIslandCheckedSourceReceiptV1, error) {
	if build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandStandalone {
		return nil, fmt.Errorf("AutoIsland checked source route is absent")
	}
	receipt, err := prepareCheckedSourceCoreV1(
		checkedSourceAutoIslandV1, build.world, build.checked,
		lowering, memoryState, plan, selection, opt, linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	return &autoIslandCheckedSourceReceiptV1{receipt}, nil
}

// Semantic checking can annotate or transform the in-memory AST. Reparse the
// retained source bytes before rerunning the source-only Auto classifier.
// This copy is not used as checked IR; the caller must still supply the exact
// checked/lowered product and pass complete object re-emission below.
func checkedSourceParsedWorldV1(world *World) (*World, error) {
	if world == nil || len(world.Files) == 0 || len(world.ByModule) != len(world.Files) {
		return nil, fmt.Errorf("checked source world is incomplete")
	}
	parsed := *world
	parsed.Files = make([]*FileAST, 0, len(world.Files))
	parsed.ByModule = make(map[string]*FileAST, len(world.ByModule))
	for _, file := range world.Files {
		if file == nil || world.ByModule[file.Module] != file {
			return nil, fmt.Errorf("checked source module identity changed")
		}
		fresh, err := frontend.ParseFile(file.Src, file.Path)
		if err != nil || fresh.Module != file.Module ||
			fresh.InterfaceHash != file.InterfaceHash {
			return nil, fmt.Errorf("checked source module %q cannot be reparsed: %v", file.Module, err)
		}
		if parsed.ByModule[fresh.Module] != nil {
			return nil, fmt.Errorf("duplicate checked source module %q", fresh.Module)
		}
		parsed.Files = append(parsed.Files, fresh)
		parsed.ByModule[fresh.Module] = fresh
	}
	return &parsed, nil
}

func (w *p68CheckedSourceWitnessV3) verifyRetainedV3(
	world *World,
	checked *semantics.CheckedProgram,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	opt BuildOptions,
	linkedObjects []linkedObject,
) error {
	if w == nil {
		return fmt.Errorf("P68 checked source witness is absent")
	}
	return w.checkedSourceReceiptV1.verifyRetainedV1(
		checkedSourceP68V1, world, checked, lowering, memoryState,
		plan, selection, opt, linkedObjects,
	)
}

func (w *autoIslandCheckedSourceReceiptV1) verifyRetainedV1(
	build checkedBuildWorld,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	opt BuildOptions,
	linkedObjects []linkedObject,
) error {
	if w == nil || build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandStandalone {
		return fmt.Errorf("AutoIsland checked source receipt or route is absent")
	}
	return w.checkedSourceReceiptV1.verifyRetainedV1(
		checkedSourceAutoIslandV1, build.world, build.checked,
		lowering, memoryState, plan, selection, opt, linkedObjects,
	)
}

func (r *checkedSourceReceiptV1) verifyRetainedV1(
	route checkedSourceRouteV1,
	world *World,
	checked *semantics.CheckedProgram,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	opt BuildOptions,
	linkedObjects []linkedObject,
) error {
	if r == nil || r.route != route {
		return fmt.Errorf("checked source receipt route changed")
	}
	current, err := prepareCheckedSourceCoreV1(
		route, world, checked, lowering, memoryState,
		plan, selection, opt, linkedObjects,
	)
	if err != nil {
		return err
	}
	return compareCheckedSourceReceiptsV1(r, current)
}

func compareCheckedSourceReceiptsV1(
	r *checkedSourceReceiptV1, current *checkedSourceReceiptV1,
) error {
	if r == nil || current == nil || r.route != current.route ||
		!bytes.Equal(current.optionsWire, r.optionsWire) ||
		!bytes.Equal(current.worldWire, r.worldWire) ||
		len(current.sourceModules) != len(r.sourceModules) ||
		len(current.modules) != len(r.modules) {
		return fmt.Errorf("checked source receipt identity changed")
	}
	for i, original := range r.sourceModules {
		now := current.sourceModules[i]
		if original.name != now.name || original.objectless != now.objectless ||
			original.compiled != now.compiled ||
			original.sourceHash != now.sourceHash ||
			original.dependencyHash != now.dependencyHash ||
			original.apiHash != now.apiHash ||
			original.planDigest != now.planDigest ||
			original.loweringDigest != now.loweringDigest ||
			!bytes.Equal(original.profileWire, now.profileWire) ||
			original.object != now.object || !bytes.Equal(original.wire, now.wire) {
			return fmt.Errorf("checked source module identity changed for %q", original.name)
		}
	}
	for name, original := range r.modules {
		now, ok := current.modules[name]
		if !ok || original.object != now.object ||
			original.wireHash != now.wireHash ||
			!bytes.Equal(original.wire, now.wire) ||
			original.emission == nil || now.emission == nil ||
			!reflect.DeepEqual(original.emission.FunctionExtentsV3(),
				now.emission.FunctionExtentsV3()) ||
			!reflect.DeepEqual(original.emission.CallPatchesV3(),
				now.emission.CallPatchesV3()) ||
			!reflect.DeepEqual(original.emission.ImportPatchesV3(),
				now.emission.ImportPatchesV3()) ||
			!reflect.DeepEqual(original.emission.DataLEAPatchesV3(),
				now.emission.DataLEAPatchesV3()) ||
			!reflect.DeepEqual(original.instruction.DirectSitesV3(),
				now.instruction.DirectSitesV3()) ||
			!reflect.DeepEqual(original.instruction.IndirectSitesV3(),
				now.instruction.IndirectSitesV3()) ||
			!reflect.DeepEqual(original.instruction.CodeAddressSitesV3(),
				now.instruction.CodeAddressSitesV3()) {
			return fmt.Errorf("checked source Code emission changed for %q", name)
		}
	}
	return nil
}
