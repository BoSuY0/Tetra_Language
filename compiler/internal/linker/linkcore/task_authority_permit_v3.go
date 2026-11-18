package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/tasksourceabi"
)

// TaskSourceLeafTargetsV3 supplies comparison objects for the two external
// stage-1 edges. The objects are not authority. The final binding separately
// proves the injected provider and ordinary fatal placements.
type TaskSourceLeafTargetsV3 struct {
	FullMemory *tobj.Object
	Fatal      *tobj.Object
}

type taskSourceLeafFinalDigestsV3 struct {
	result     [32]byte
	linked     [32]byte
	source     [32]byte
	fullMemory [32]byte
	fatal      [32]byte
}

type taskSourceLeafPlacementV3 struct {
	sourcePlacement p68ObjectPlacementV3
	fatalPlacement  p68ObjectPlacementV3
	rowAt           int
	locatorAt       int
	allocateAt      int
	fatalAt         int
	fatalMessageAt  int
}

// TaskSourceLeafFinalV3 binds one compiler-replayed leaf to its retained
// ordinary placement, final RTM image, exact P61 row, injected allocate edge,
// ordinary fatal edge, and private startup-locator page. It is not a P68
// permit. The current single-row stage permits exactly one binding per image.
type TaskSourceLeafFinalV3 struct {
	origin     *TaskSourceLeafOriginV3
	result     *Result
	linked     *RuntimeTrustLinkOutputV1
	final      P68NOBITSFinalV3
	source     *tobj.Object
	fullMemory *tobj.Object
	fatal      *tobj.Object
	placement  taskSourceLeafPlacementV3
	digests    taskSourceLeafFinalDigestsV3
	seal       [32]byte
}

func (binding *TaskSourceLeafFinalV3) ObjectV3() *tobj.Object {
	if binding == nil {
		return nil
	}
	return binding.source
}

func (binding *TaskSourceLeafFinalV3) EntrySymbolV3() string {
	if binding == nil || binding.origin == nil {
		return ""
	}
	return binding.origin.entrySymbol
}

func (binding *TaskSourceLeafFinalV3) LocatorCodeOffsetV3() int {
	if binding == nil {
		return 0
	}
	return binding.placement.locatorAt
}

// PlaceTaskSourceLeavesFinalV3 validates the complete batch before it writes
// any byte. It runs after ordinary ELF-address relocation and the P68 NOBITS
// placement. It patches only each deferred locator disp32 and rolls all such
// fields back if final revalidation fails.
func PlaceTaskSourceLeavesFinalV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	final P68NOBITSFinalV3,
	origins []*TaskSourceLeafOriginV3,
	targets TaskSourceLeafTargetsV3,
) ([]*TaskSourceLeafFinalV3, error) {
	if result == nil || linked == nil || len(origins) != 1 || origins[0] == nil {
		return nil, fmt.Errorf(
			"Task source final: exact single-row source batch is absent",
		)
	}
	inspected, err := InspectP68NOBITSFinalV3(result, linked.Code)
	if err != nil {
		return nil, fmt.Errorf("Task source final: final NOBITS placement changed: %w", err)
	}
	if inspected != final {
		return nil, fmt.Errorf("Task source final: final NOBITS placement changed")
	}
	if _, err := p68NOBITSFinalOriginV3(result, linked); err != nil {
		return nil, err
	}
	origin := origins[0]
	placement, err := inspectTaskSourceLeafPlacementV3(
		result, linked, final, origin, targets, false,
	)
	if err != nil {
		return nil, err
	}
	if placement.locatorAt < 0 || placement.locatorAt > len(linked.Code)-4 {
		return nil, fmt.Errorf("Task source final: locator patch is outside final Code")
	}
	var original [4]byte
	copy(original[:], linked.Code[placement.locatorAt:placement.locatorAt+4])
	displacement, ok := p68RIPDisp32V3(
		final.codeVAddr,
		placement.locatorAt,
		final.locatorVAddr,
	)
	if !ok {
		return nil, fmt.Errorf("Task source final: locator page exceeds disp32")
	}
	binary.LittleEndian.PutUint32(
		linked.Code[placement.locatorAt:placement.locatorAt+4],
		uint32(displacement),
	)
	success := false
	defer func() {
		if !success {
			copy(linked.Code[placement.locatorAt:placement.locatorAt+4], original[:])
		}
	}()
	checked, err := inspectTaskSourceLeafPlacementV3(
		result, linked, final, origin, targets, true,
	)
	if err != nil {
		return nil, err
	}
	if checked != placement {
		return nil, fmt.Errorf("Task source final: placement changed during locator patch")
	}
	binding := &TaskSourceLeafFinalV3{
		origin: origin, result: result, linked: linked, final: final,
		source: origin.object, fullMemory: targets.FullMemory,
		fatal: targets.Fatal, placement: placement,
	}
	binding.digests, err = computeTaskSourceLeafFinalDigestsV3(binding)
	if err != nil {
		return nil, err
	}
	binding.seal, err = taskSourceLeafFinalSealV3(binding)
	if err != nil {
		return nil, err
	}
	if err := binding.VerifyFinalV3(); err != nil {
		return nil, err
	}
	success = true
	return []*TaskSourceLeafFinalV3{binding}, nil
}

// VerifyFinalV3 repeats source replay, retained placement, final edge and
// locator checks, then compares complete result, linked-image and object
// hashes. Mutation after placement cannot turn the binding into authority.
func (binding *TaskSourceLeafFinalV3) VerifyFinalV3() error {
	if binding == nil || binding.origin == nil || binding.result == nil ||
		binding.linked == nil || binding.source == nil || binding.fullMemory == nil ||
		binding.fatal == nil || binding.source != binding.origin.object ||
		binding.digests == (taskSourceLeafFinalDigestsV3{}) ||
		binding.seal == ([32]byte{}) {
		return fmt.Errorf("Task source final: retained binding is incomplete")
	}
	if err := binding.origin.VerifyReplayV3(
		binding.origin.leaf,
		binding.origin.checked,
	); err != nil {
		return err
	}
	inspected, err := InspectP68NOBITSFinalV3(binding.result, binding.linked.Code)
	if err != nil {
		return fmt.Errorf("Task source final: retained NOBITS placement changed: %w", err)
	}
	if inspected != binding.final {
		return fmt.Errorf("Task source final: retained NOBITS placement changed")
	}
	if _, err := p68NOBITSFinalOriginV3(binding.result, binding.linked); err != nil {
		return err
	}
	placement, err := inspectTaskSourceLeafPlacementV3(
		binding.result,
		binding.linked,
		binding.final,
		binding.origin,
		TaskSourceLeafTargetsV3{
			FullMemory: binding.fullMemory,
			Fatal:      binding.fatal,
		},
		true,
	)
	if err != nil {
		return err
	}
	if placement != binding.placement {
		return fmt.Errorf("Task source final: retained placement changed")
	}
	digests, err := computeTaskSourceLeafFinalDigestsV3(binding)
	if err != nil {
		return err
	}
	if digests != binding.digests {
		return fmt.Errorf("Task source final: retained image or object bytes changed")
	}
	seal, err := taskSourceLeafFinalSealV3(binding)
	if err != nil {
		return err
	}
	if seal != binding.seal {
		return fmt.Errorf("Task source final: retained binding identity changed")
	}
	return nil
}

func inspectTaskSourceLeafPlacementV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	final P68NOBITSFinalV3,
	origin *TaskSourceLeafOriginV3,
	targets TaskSourceLeafTargetsV3,
	locatorPatched bool,
) (taskSourceLeafPlacementV3, error) {
	var zero taskSourceLeafPlacementV3
	if result == nil || linked == nil || origin == nil || targets.FullMemory == nil ||
		targets.Fatal == nil || origin.object == targets.FullMemory ||
		origin.object == targets.Fatal || targets.FullMemory == targets.Fatal ||
		result.p68OriginLedgerV3 == nil || result.runtimeTrustOrdinary == nil {
		return zero, fmt.Errorf("Task source final: retained source targets are absent")
	}
	if err := origin.VerifyReplayV3(origin.leaf, origin.checked); err != nil {
		return zero, err
	}
	if !isExactMemoryRuntimeV2FullProviderV1(targets.FullMemory) {
		return zero, fmt.Errorf("Task source final: exact full Memory target is absent")
	}
	if err := result.p68OriginLedgerV3.validateCurrentV3(); err != nil {
		return zero, err
	}
	if len(result.p68OriginLedgerV3.nobitsFinal) != 1 {
		return zero, fmt.Errorf("Task source final: locator page placement is absent")
	}
	locatorRecord := result.p68OriginLedgerV3.nobitsFinal[0]
	if locatorRecord.locator == nil {
		return zero, fmt.Errorf("Task source final: locator page origin changed")
	}
	locatorWire, err := tobj.MarshalObject(locatorRecord.locator)
	if err != nil {
		return zero, fmt.Errorf("Task source final: locator page wire: %w", err)
	}
	if locatorRecord.locator.Module != origin.locator.Module ||
		sha256.Sum256(locatorWire) != origin.locator.ObjectDigest {
		return zero, fmt.Errorf("Task source final: locator page origin changed")
	}
	if result.runtimeTrustOrdinary.plan == nil ||
		linked.p68FinalRXOriginV3 == nil ||
		result.runtimeTrustOrdinary.plan != linked.p68FinalRXOriginV3.plan {
		return zero, fmt.Errorf("Task source final: ordinary and injected RTM origins differ")
	}
	sourcePlacement, err := result.p68OriginLedgerV3.placementForV3(origin.object)
	if err != nil {
		return zero, err
	}
	fatalSymbol, err := validateTaskSourceFatalObjectV3(origin, targets.Fatal)
	if err != nil {
		return zero, err
	}
	fatalPlacement, err := result.p68OriginLedgerV3.placementForV3(targets.Fatal)
	if err != nil {
		return zero, err
	}
	if err := validateTaskSourceComparisonTargetV3(origin, targets.FullMemory); err != nil {
		return zero, err
	}
	comparisonAllocate, err := p68UniqueCodeSymbolV2(
		targets.FullMemory,
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)
	if err != nil {
		return zero, err
	}
	var plannedAllocate tobj.Symbol
	plannedAllocateCount := 0
	for _, symbol := range result.runtimeTrustOrdinary.plan.provider.symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeAllocateV2Symbol {
			plannedAllocate = symbol
			plannedAllocateCount++
		}
	}
	providerSymbols := result.runtimeTrustOrdinary.providerSymbols
	selectedAllocate, ok := providerSymbols[runtimeabi.MemoryRuntimeAllocateV2Symbol]
	if !ok || plannedAllocateCount != 1 || selectedAllocate != plannedAllocate ||
		selectedAllocate.Section != tobj.SymbolSectionCodeV1 ||
		selectedAllocate.HasSignature != comparisonAllocate.HasSignature ||
		selectedAllocate.ParamSlots != comparisonAllocate.ParamSlots ||
		selectedAllocate.ReturnSlots != comparisonAllocate.ReturnSlots ||
		selectedAllocate.HasContractDigest != comparisonAllocate.HasContractDigest ||
		selectedAllocate.ContractDigest != comparisonAllocate.ContractDigest ||
		!selectedAllocate.HasCallABIDigest ||
		selectedAllocate.CallABIDigest !=
			taskSourceInjectedProviderCallABIDigestV3(selectedAllocate) {
		return zero, fmt.Errorf("Task source final: injected allocate ABI changed")
	}
	placement, err := inspectTaskSourceOrdinaryV3(
		result,
		origin,
		targets.Fatal,
		fatalSymbol,
		sourcePlacement,
		fatalPlacement,
	)
	if err != nil {
		return zero, err
	}
	if err := validateTaskSourceFinalBytesV3(
		result,
		linked,
		final,
		origin,
		targets.Fatal,
		fatalSymbol,
		placement,
		locatorPatched,
	); err != nil {
		return zero, err
	}
	return placement, nil
}

func validateTaskSourceComparisonTargetV3(
	origin *TaskSourceLeafOriginV3,
	fullMemory *tobj.Object,
) error {
	if origin == nil || fullMemory == nil {
		return fmt.Errorf("Task source final: allocate comparison target is absent")
	}
	var allocate *tasksourceabi.TaskSourceEdgeV3
	for index := range origin.edges {
		edge := &origin.edges[index]
		if edge.Target == runtimeabi.MemoryRuntimeAllocateV2Symbol {
			if allocate != nil {
				return fmt.Errorf("Task source final: allocate edge is duplicated")
			}
			allocate = edge
		}
	}
	if allocate == nil {
		return fmt.Errorf("Task source final: allocate edge is absent")
	}
	wire, err := tobj.MarshalObject(fullMemory)
	if err != nil || sha256.Sum256(wire) != allocate.ObjectDigest {
		return fmt.Errorf(
			"Task source final: allocate comparison object changed: %v",
			err,
		)
	}
	symbol, code, err := taskSourceTargetCodeV3(
		fullMemory,
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)
	if err != nil || !symbol.HasContractDigest ||
		symbol.ContractDigest != allocate.ContractDigest ||
		sha256.Sum256(code) != allocate.CodeDigest {
		return fmt.Errorf(
			"Task source final: allocate comparison Code changed: %v",
			err,
		)
	}
	return nil
}

func taskSourceInjectedProviderCallABIDigestV3(symbol tobj.Symbol) [32]byte {
	return sha256.Sum256([]byte(fmt.Sprintf(
		"schema=tetra.runtime-trusted.memrt-sysv-call-abi.v1\n"+
			"target=linux-x64\n"+
			"name=%s\n"+
			"param_slots=%d\n"+
			"return_slots=%d\n"+
			"calling_convention=sysv-amd64\n",
		symbol.Name,
		symbol.ParamSlots,
		symbol.ReturnSlots,
	)))
}

func validateTaskSourceFatalObjectV3(
	origin *TaskSourceLeafOriginV3,
	object *tobj.Object,
) (tobj.Symbol, error) {
	var zero tobj.Symbol
	if origin == nil || object == nil || object.Target != "linux-x64" ||
		object.Module == "" || len(object.Code) != actorprogramrt.FatalCodeBytesV2 ||
		!bytes.Equal(object.RData, []byte(actorprogramrt.FatalMessageV2)) ||
		len(object.Data) != 0 || object.BSSBytes != 0 || object.BSSAlign != 0 ||
		object.RDataAlign != 16 || len(object.Symbols) != 1 || len(object.Relocs) != 1 ||
		object.RequirementProfile == nil || object.EmittedISARequirement !=
		tobj.EmittedISARequirementPortable {
		return zero, fmt.Errorf("Task source final: fatal comparison object extent changed")
	}
	wantProfile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementActorEntryABIV1,
	)
	if err != nil {
		return zero, err
	}
	if !reflect.DeepEqual(*object.RequirementProfile, wantProfile) {
		return zero, fmt.Errorf("Task source final: fatal requirement profile changed")
	}
	wantABI, err := actorprogram.DispatchRoleCallABIDigestV3(
		actorprogram.DispatchRoleFatalV3,
	)
	if err != nil {
		return zero, err
	}
	symbol := object.Symbols[0]
	if symbol.Name != taskSourceFatalSymbolV3 ||
		symbol.Section != tobj.SymbolSectionCodeV1 || symbol.Offset != 0 ||
		!symbol.HasSignature || symbol.ParamSlots != 0 || symbol.ReturnSlots != 0 ||
		!symbol.HasContractDigest || symbol.ContractDigest != wantABI ||
		!symbol.HasCallABIDigest || symbol.CallABIDigest != wantABI {
		return zero, fmt.Errorf("Task source final: fatal symbol or ABI changed")
	}
	relocation := object.Relocs[0]
	if relocation != (tobj.Reloc{
		Kind: tobj.RelocRDataDisp32,
		At:   actorprogramrt.FatalMessageLEADisplacementOffsetV2,
	}) || !taskSourceZeroFieldV3(object.Code, int(relocation.At)) {
		return zero, fmt.Errorf("Task source final: fatal message relocation changed")
	}
	constructed, err := actorprogramrt.BuildFatalV2(0x400000, 0x500000)
	if err != nil {
		return zero, err
	}
	messageAt := actorprogramrt.FatalMessageLEADisplacementOffsetV2
	clear(constructed.Code[messageAt : messageAt+4])
	if !bytes.Equal(object.Code, constructed.Code) {
		return zero, fmt.Errorf("Task source final: fatal Code differs from constructor")
	}
	fatalEdge := 0
	for _, edge := range origin.edges {
		if edge.Target != taskSourceFatalSymbolV3 {
			continue
		}
		fatalEdge++
		if edge.ContractDigest != wantABI || edge.CallABIDigest != wantABI ||
			edge.CodeDigest != sha256.Sum256(constructed.Code) ||
			edge.ObjectDigest != ([32]byte{}) {
			return zero, fmt.Errorf("Task source final: fatal edge identity changed")
		}
	}
	if fatalEdge != 1 {
		return zero, fmt.Errorf("Task source final: fatal edge is not unique")
	}
	return symbol, nil
}

func inspectTaskSourceOrdinaryV3(
	result *Result,
	origin *TaskSourceLeafOriginV3,
	fatal *tobj.Object,
	fatalSymbol tobj.Symbol,
	sourcePlacement p68ObjectPlacementV3,
	fatalPlacement p68ObjectPlacementV3,
) (taskSourceLeafPlacementV3, error) {
	var zero taskSourceLeafPlacementV3
	source := origin.object
	if source == nil || fatal == nil ||
		!p68ExactSectionBytesV3(result.RData, sourcePlacement.rdataBase, source.RData) ||
		!p68ExactSectionBytesV3(result.RData, fatalPlacement.rdataBase, fatal.RData) {
		return zero, fmt.Errorf("Task source final: ordinary RData placement changed")
	}
	if err := p68MatchFinalCodeV2(result, source, uint64(sourcePlacement.codeBase)); err != nil {
		return zero, err
	}
	if err := p68MatchFinalCodeV2(result, fatal, uint64(fatalPlacement.codeBase)); err != nil {
		return zero, err
	}
	var rowReloc, allocateReloc, fatalReloc *tobj.Reloc
	for index := range source.Relocs {
		relocation := &source.Relocs[index]
		switch {
		case relocation.Kind == tobj.RelocRDataDisp32 && relocation.At == 3:
			rowReloc = relocation
		case relocation.Kind == tobj.RelocCallRel32 &&
			relocation.Name == runtimeabi.MemoryRuntimeAllocateV2Symbol:
			allocateReloc = relocation
		case relocation.Kind == tobj.RelocCallRel32 &&
			relocation.Name == taskSourceFatalSymbolV3:
			fatalReloc = relocation
		default:
			return zero, fmt.Errorf("Task source final: source relocation inventory changed")
		}
	}
	if len(source.Relocs) != 3 || rowReloc == nil || allocateReloc == nil ||
		fatalReloc == nil || rowReloc.Name != "" ||
		rowReloc.Addend != actorprogram.HeaderBytesV1 ||
		allocateReloc.Addend != 0 || fatalReloc.Addend != 0 ||
		origin.locator.At == 0 {
		return zero, fmt.Errorf("Task source final: source relocation set is incomplete")
	}
	placement := taskSourceLeafPlacementV3{
		sourcePlacement: sourcePlacement,
		fatalPlacement:  fatalPlacement,
		rowAt:           sourcePlacement.codeBase + int(rowReloc.At),
		locatorAt:       sourcePlacement.codeBase + int(origin.locator.At),
		allocateAt:      sourcePlacement.codeBase + int(allocateReloc.At),
		fatalAt:         sourcePlacement.codeBase + int(fatalReloc.At),
		fatalMessageAt: fatalPlacement.codeBase +
			actorprogramrt.FatalMessageLEADisplacementOffsetV2,
	}
	for _, field := range []int{
		placement.rowAt,
		placement.locatorAt,
		placement.allocateAt,
		placement.fatalMessageAt,
	} {
		if !taskSourceZeroFieldV3(result.Text, field) {
			return zero, fmt.Errorf("Task source final: ordinary relocation preimage changed")
		}
	}
	if err := validateTaskSourceOrdinaryRelocationsV3(
		result,
		source,
		fatal,
		placement,
	); err != nil {
		return zero, err
	}
	if placement.fatalAt < 1 || placement.fatalAt > len(result.Text)-4 ||
		result.Text[placement.fatalAt-1] != 0xe9 {
		return zero, fmt.Errorf("Task source final: ordinary fatal JMP opcode changed")
	}
	decoded := int64(placement.fatalAt) + 4 + int64(int32(binary.LittleEndian.Uint32(
		result.Text[placement.fatalAt:placement.fatalAt+4],
	)))
	wantFatal := int64(fatalPlacement.codeBase) + int64(fatalSymbol.Offset)
	if decoded != wantFatal || decoded < 0 || decoded >= int64(len(result.Text)) {
		return zero, fmt.Errorf("Task source final: ordinary fatal JMP target changed")
	}
	return placement, nil
}

func validateTaskSourceOrdinaryRelocationsV3(
	result *Result,
	source *tobj.Object,
	fatal *tobj.Object,
	placement taskSourceLeafPlacementV3,
) error {
	sourceBase, sourceBytes := placement.sourcePlacement.codeBase, len(source.Code)
	fatalBase, fatalBytes := placement.fatalPlacement.codeBase, len(fatal.Code)
	rowCount, fatalMessageCount := 0, 0
	for _, relocation := range result.RDataRelocs {
		switch {
		case taskSourceRelocationOverlapsV3(relocation.At, 4, sourceBase, sourceBytes):
			if relocation.At != placement.rowAt ||
				relocation.TargetOff != placement.sourcePlacement.rdataBase+
					actorprogram.HeaderBytesV1 {
				return fmt.Errorf("Task source final: final P61 row relocation changed")
			}
			rowCount++
		case taskSourceRelocationOverlapsV3(relocation.At, 4, fatalBase, fatalBytes):
			if relocation.At != placement.fatalMessageAt ||
				relocation.TargetOff != placement.fatalPlacement.rdataBase {
				return fmt.Errorf("Task source final: fatal message relocation changed")
			}
			fatalMessageCount++
		}
	}
	deferredCount := 0
	for _, deferred := range result.runtimeTrustOrdinary.deferredCalls {
		if !taskSourceRelocationOverlapsV3(deferred.At, 4, sourceBase, sourceBytes) {
			if taskSourceRelocationOverlapsV3(deferred.At, 4, fatalBase, fatalBytes) {
				return fmt.Errorf("Task source final: fatal object has a deferred provider edge")
			}
			continue
		}
		if deferred.At != placement.allocateAt ||
			deferred.Name != runtimeabi.MemoryRuntimeAllocateV2Symbol {
			return fmt.Errorf("Task source final: deferred allocate edge changed")
		}
		deferredCount++
	}
	if rowCount != 1 || fatalMessageCount != 1 || deferredCount != 1 {
		return fmt.Errorf("Task source final: excluded relocation inventory is incomplete")
	}
	for _, at := range result.runtimeTrustOrdinary.deferredPrivateRoots {
		if taskSourceRelocationOverlapsV3(at, 4, sourceBase, sourceBytes) ||
			taskSourceRelocationOverlapsV3(at, 4, fatalBase, fatalBytes) {
			return fmt.Errorf("Task source final: source has a private-root relocation")
		}
	}
	if taskSourceUnexpectedCodeRelocationV3(result, sourceBase, sourceBytes) ||
		taskSourceUnexpectedCodeRelocationV3(result, fatalBase, fatalBytes) {
		return fmt.Errorf("Task source final: source has an excluded relocation kind")
	}
	fatalReferences := 0
	for _, entry := range result.p68OriginLedgerV3.entries {
		for _, relocation := range entry.object.Relocs {
			if relocation.Name != taskSourceFatalSymbolV3 {
				continue
			}
			fatalReferences++
			if entry.object != source || relocation.At !=
				uint32(placement.fatalAt-sourceBase) ||
				relocation.Kind != tobj.RelocCallRel32 {
				return fmt.Errorf("Task source final: foreign fatal edge is present")
			}
		}
	}
	if fatalReferences != 1 {
		return fmt.Errorf("Task source final: fatal edge placement is not unique")
	}
	return nil
}

func taskSourceUnexpectedCodeRelocationV3(
	result *Result,
	base int,
	codeBytes int,
) bool {
	for _, relocation := range result.DataRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.DataAbsRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.FuncAbsRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.DataFuncDispRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.DataFuncAbsRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 8, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.DataDataAbsRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 8, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.IATRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.ImportCalls {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	for _, relocation := range result.BSSRelocs {
		if taskSourceRelocationOverlapsV3(relocation.At, 4, base, codeBytes) {
			return true
		}
	}
	return false
}

func taskSourceRelocationOverlapsV3(at, width, base, codeBytes int) bool {
	if width <= 0 || base < 0 || codeBytes <= 0 {
		return false
	}
	return at < base+codeBytes && at > base-width
}

func validateTaskSourceFinalBytesV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	final P68NOBITSFinalV3,
	origin *TaskSourceLeafOriginV3,
	fatal *tobj.Object,
	fatalSymbol tobj.Symbol,
	placement taskSourceLeafPlacementV3,
	locatorPatched bool,
) error {
	source := origin.object
	sourceBase := placement.sourcePlacement.codeBase
	fatalBase := placement.fatalPlacement.codeBase
	if sourceBase < 0 || sourceBase > len(linked.Code) ||
		len(source.Code) > len(linked.Code)-sourceBase ||
		fatalBase < 0 || fatalBase > len(linked.Code) ||
		len(fatal.Code) > len(linked.Code)-fatalBase ||
		!p68ExactSectionBytesV3(
			linked.RData,
			placement.sourcePlacement.rdataBase,
			source.RData,
		) ||
		!p68ExactSectionBytesV3(
			linked.RData,
			placement.fatalPlacement.rdataBase,
			fatal.RData,
		) {
		return fmt.Errorf("Task source final: final source extent changed")
	}
	codeVAddr := final.codeVAddr
	rdataVAddr := uint64(elf.LinuxX64BaseVaddr + final.layout.RDataOffset)
	if err := taskSourceRequireFinalTargetV3(
		linked.Code,
		codeVAddr,
		placement.rowAt,
		rdataVAddr+uint64(placement.sourcePlacement.rdataBase)+
			actorprogram.HeaderBytesV1,
		[]byte{0x4c, 0x8d, 0x1d},
	); err != nil {
		return fmt.Errorf("Task source final: P61 row target: %w", err)
	}
	providerSymbols := result.runtimeTrustOrdinary.providerSymbols
	providerSymbol, ok := providerSymbols[runtimeabi.MemoryRuntimeAllocateV2Symbol]
	providerTarget := linked.Layout.ProviderCodeOffset + int(providerSymbol.Offset)
	if !ok || providerSymbol.Section != tobj.SymbolSectionCodeV1 ||
		providerTarget < linked.Layout.ProviderCodeOffset ||
		providerTarget >= linked.Layout.CoordinatorCodeOffset {
		return fmt.Errorf("Task source final: injected allocate target is absent")
	}
	if err := taskSourceRequireFinalTargetV3(
		linked.Code,
		codeVAddr,
		placement.allocateAt,
		codeVAddr+uint64(providerTarget),
		[]byte{0xe8},
	); err != nil {
		return fmt.Errorf("Task source final: allocate edge: %w", err)
	}
	if err := taskSourceRequireFinalTargetV3(
		linked.Code,
		codeVAddr,
		placement.fatalAt,
		codeVAddr+uint64(fatalBase)+uint64(fatalSymbol.Offset),
		[]byte{0xe9},
	); err != nil {
		return fmt.Errorf("Task source final: fatal edge: %w", err)
	}
	if err := taskSourceRequireFinalTargetV3(
		linked.Code,
		codeVAddr,
		placement.fatalMessageAt,
		rdataVAddr+uint64(placement.fatalPlacement.rdataBase),
		[]byte{0x48, 0x8d, 0x35},
	); err != nil {
		return fmt.Errorf("Task source final: fatal message: %w", err)
	}
	if locatorPatched {
		if err := taskSourceRequireFinalTargetV3(
			linked.Code,
			codeVAddr,
			placement.locatorAt,
			final.locatorVAddr,
			[]byte{0x48, 0x8d, 0x3d},
		); err != nil {
			return fmt.Errorf("Task source final: locator target: %w", err)
		}
	} else if !taskSourceZeroFieldV3(linked.Code, placement.locatorAt) ||
		!p68ExactSectionBytesV3(
			linked.Code,
			placement.locatorAt-3,
			[]byte{0x48, 0x8d, 0x3d},
		) {
		return fmt.Errorf("Task source final: locator preimage changed")
	}
	expectedSource := bytes.Clone(source.Code)
	for _, at := range []int{
		placement.rowAt,
		placement.allocateAt,
		placement.fatalAt,
	} {
		local := at - sourceBase
		copy(expectedSource[local:local+4], linked.Code[at:at+4])
	}
	if locatorPatched {
		local := placement.locatorAt - sourceBase
		copy(expectedSource[local:local+4], linked.Code[placement.locatorAt:placement.locatorAt+4])
	}
	if !bytes.Equal(
		expectedSource,
		linked.Code[sourceBase:sourceBase+len(source.Code)],
	) {
		return fmt.Errorf("Task source final: source Code changed outside exact patches")
	}
	expectedFatal := bytes.Clone(fatal.Code)
	localMessage := placement.fatalMessageAt - fatalBase
	copy(expectedFatal[localMessage:localMessage+4],
		linked.Code[placement.fatalMessageAt:placement.fatalMessageAt+4])
	if !bytes.Equal(expectedFatal, linked.Code[fatalBase:fatalBase+len(fatal.Code)]) {
		return fmt.Errorf("Task source final: fatal Code changed outside exact patch")
	}
	return nil
}

func taskSourceRequireFinalTargetV3(
	code []byte,
	codeVAddr uint64,
	at int,
	want uint64,
	opcode []byte,
) error {
	if at < len(opcode) || at > len(code)-4 ||
		!bytes.Equal(code[at-len(opcode):at], opcode) {
		return fmt.Errorf("instruction field is absent")
	}
	target, ok := p68DecodeRIPDisp32V3(code, codeVAddr, at)
	if !ok || target != want {
		return fmt.Errorf("decoded target %#x, want %#x", target, want)
	}
	return nil
}

func computeTaskSourceLeafFinalDigestsV3(
	binding *TaskSourceLeafFinalV3,
) (taskSourceLeafFinalDigestsV3, error) {
	var result taskSourceLeafFinalDigestsV3
	if binding == nil || binding.result == nil || binding.linked == nil {
		return result, fmt.Errorf("Task source final: digest input is absent")
	}
	resultDigest, err := taskSourceResultDigestV3(binding.result)
	if err != nil {
		return result, err
	}
	result.result = resultDigest
	linkedWire, err := json.Marshal(binding.linked)
	if err != nil {
		return result, fmt.Errorf("Task source final: linked digest: %w", err)
	}
	result.linked = sha256.Sum256(linkedWire)
	for object, target := range map[*tobj.Object]*[32]byte{
		binding.source:     &result.source,
		binding.fullMemory: &result.fullMemory,
		binding.fatal:      &result.fatal,
	} {
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return taskSourceLeafFinalDigestsV3{}, fmt.Errorf(
				"Task source final: object digest: %w",
				err,
			)
		}
		*target = sha256.Sum256(wire)
	}
	return result, nil
}

func taskSourceResultDigestV3(result *Result) ([32]byte, error) {
	if result == nil || result.p68OriginLedgerV3 == nil ||
		result.runtimeTrustOrdinary == nil {
		return [32]byte{}, fmt.Errorf("Task source final: private result digest is absent")
	}
	publicWire, err := json.Marshal(result)
	if err != nil {
		return [32]byte{}, fmt.Errorf("Task source final: result digest: %w", err)
	}
	type objectRecord struct {
		Module    string
		Wire      [32]byte
		Placement [4]int
	}
	ledgerRecords := make([]objectRecord, 0, len(result.p68OriginLedgerV3.entries))
	for _, entry := range result.p68OriginLedgerV3.entries {
		if entry.object == nil {
			return [32]byte{}, fmt.Errorf("Task source final: result ledger object is absent")
		}
		ledgerRecords = append(ledgerRecords, objectRecord{
			Module: entry.object.Module,
			Wire:   entry.wireSHA,
			Placement: [4]int{
				entry.placement.codeBase,
				entry.placement.rdataBase,
				entry.placement.dataBase,
				entry.placement.bssBase,
			},
		})
	}
	type finalRecord struct {
		Locator, Ticket [32]byte
		Displacement    [4]byte
		Layout          elf.LinuxX64LayoutInfo
		Sizes           [4]int
		Addresses       [5]uint64
	}
	finalRecords := make([]finalRecord, 0, len(result.p68OriginLedgerV3.nobitsFinal))
	for _, record := range result.p68OriginLedgerV3.nobitsFinal {
		locatorWire, err := tobj.MarshalObject(record.locator)
		if err != nil {
			return [32]byte{}, err
		}
		ticketWire, err := tobj.MarshalObject(record.ticket)
		if err != nil {
			return [32]byte{}, err
		}
		final := record.placement
		finalRecords = append(finalRecords, finalRecord{
			Locator:      sha256.Sum256(locatorWire),
			Ticket:       sha256.Sum256(ticketWire),
			Displacement: record.displacement,
			Layout:       final.layout,
			Sizes: [4]int{
				final.codeBytes,
				final.rdataBytes,
				final.dataBytes,
				final.ticketBootstrapAt,
			},
			Addresses: [5]uint64{
				final.codeVAddr,
				final.dataVAddr,
				final.locatorVAddr,
				final.ticketVAddr,
				final.ticketGuardVAddr,
			},
		})
	}
	type bssRecord struct {
		Module string
		Wire   [32]byte
		Base   int
	}
	bssRecords := make([]bssRecord, 0, len(result.objectBSSBases))
	for object, base := range result.objectBSSBases {
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return [32]byte{}, err
		}
		bssRecords = append(bssRecords, bssRecord{
			Module: object.Module,
			Wire:   sha256.Sum256(wire),
			Base:   base,
		})
	}
	sort.Slice(bssRecords, func(i, j int) bool {
		if bssRecords[i].Module != bssRecords[j].Module {
			return bssRecords[i].Module < bssRecords[j].Module
		}
		if compared := bytes.Compare(bssRecords[i].Wire[:], bssRecords[j].Wire[:]); compared != 0 {
			return compared < 0
		}
		return bssRecords[i].Base < bssRecords[j].Base
	})
	binding := result.runtimeTrustOrdinary
	planManifest := [32]byte{}
	planProfile := uint32(0)
	if binding.plan != nil {
		planManifest = binding.plan.manifestDigest
		planProfile = uint32(binding.plan.profile)
	}
	wire, err := json.Marshal(struct {
		Public               []byte
		Ledger               []objectRecord
		NOBITS               []finalRecord
		BSS                  []bssRecord
		ProviderSymbols      map[string]tobj.Symbol
		DeferredCalls        []runtimeTrustDeferredCallV1
		DeferredPrivateRoots []int
		OrdinaryDigests      [3][32]byte
		PlanManifest         [32]byte
		PlanProfile          uint32
		IslandBootstrapAt    int
		HasIslandBootstrap   bool
		PrivateRootOffset    int
		HasPrivateRoot       bool
		HasNormalStackOrigin bool
	}{
		Public:               publicWire,
		Ledger:               ledgerRecords,
		NOBITS:               finalRecords,
		BSS:                  bssRecords,
		ProviderSymbols:      binding.providerSymbols,
		DeferredCalls:        binding.deferredCalls,
		DeferredPrivateRoots: binding.deferredPrivateRoots,
		OrdinaryDigests: [3][32]byte{
			binding.textDigest,
			binding.rdataDigest,
			binding.dataDigest,
		},
		PlanManifest:         planManifest,
		PlanProfile:          planProfile,
		IslandBootstrapAt:    binding.islandBootstrapAt,
		HasIslandBootstrap:   binding.hasIslandBootstrap,
		PrivateRootOffset:    result.privateMemrtRootDataOffset,
		HasPrivateRoot:       result.hasPrivateMemrtRoot,
		HasNormalStackOrigin: result.normalStackOriginLedgerV2 != nil,
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf("Task source final: private result digest: %w", err)
	}
	return sha256.Sum256(wire), nil
}

func taskSourceLeafFinalSealV3(binding *TaskSourceLeafFinalV3) ([32]byte, error) {
	if binding == nil || binding.origin == nil {
		return [32]byte{}, fmt.Errorf("Task source final: seal input is absent")
	}
	layoutWire, err := json.Marshal(binding.final.layout)
	if err != nil {
		return [32]byte{}, fmt.Errorf("Task source final: layout seal: %w", err)
	}
	wire, err := json.Marshal(struct {
		Origin     [32]byte
		Digests    [5][32]byte
		Placements [12]int
		FinalInts  [5]int
		Addresses  [5]uint64
		Layout     [32]byte
	}{
		Origin: binding.origin.seal,
		Digests: [5][32]byte{
			binding.digests.result,
			binding.digests.linked,
			binding.digests.source,
			binding.digests.fullMemory,
			binding.digests.fatal,
		},
		Placements: [12]int{
			binding.placement.sourcePlacement.codeBase,
			binding.placement.sourcePlacement.rdataBase,
			binding.placement.sourcePlacement.dataBase,
			binding.placement.sourcePlacement.bssBase,
			binding.placement.fatalPlacement.codeBase,
			binding.placement.fatalPlacement.rdataBase,
			binding.placement.rowAt,
			binding.placement.locatorAt,
			binding.placement.allocateAt,
			binding.placement.fatalAt,
			binding.placement.fatalMessageAt,
			binding.placement.fatalPlacement.dataBase,
		},
		FinalInts: [5]int{
			binding.final.codeBytes,
			binding.final.rdataBytes,
			binding.final.dataBytes,
			binding.final.ticketBootstrapAt,
			binding.final.layout.FileSize,
		},
		Addresses: [5]uint64{
			binding.final.codeVAddr,
			binding.final.dataVAddr,
			binding.final.locatorVAddr,
			binding.final.ticketVAddr,
			binding.final.ticketGuardVAddr,
		},
		Layout: sha256.Sum256(layoutWire),
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf("Task source final: seal: %w", err)
	}
	return sha256.Sum256(wire), nil
}

func validateTaskSourceLeafFinalSetV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	bindings []*TaskSourceLeafFinalV3,
) error {
	if result == nil || linked == nil || len(bindings) != 1 || bindings[0] == nil {
		return fmt.Errorf("Task source authority: exact source binding set is absent")
	}
	binding := bindings[0]
	if binding.result != result || binding.linked != linked {
		return fmt.Errorf("Task source authority: source binding image changed")
	}
	return binding.VerifyFinalV3()
}

// prepareTaskAuthorityPermitV3 is the reserved final creator join. Wave 12
// can authenticate the source image, but packages A and B do not yet expose
// their opaque production receipts. A complete source set therefore retains
// the same fail-closed diagnostic and never creates READY state.
func prepareTaskAuthorityPermitV3(input p68PermitInputV2) (*p68PermitV2, error) {
	const denied = "P68 permit: closed source, role Code, scheduler, startup, " +
		"leaf and edge origin is absent"
	if input.image == nil || input.finalImage == nil || len(input.taskSources) != 1 ||
		input.taskSources[0] == nil {
		return nil, fmt.Errorf("%s", denied)
	}
	if err := validateTaskSourceLeafFinalSetV3(
		input.image,
		input.finalImage,
		input.taskSources,
	); err != nil {
		return nil, err
	}
	binding := input.taskSources[0]
	if input.fullMemory != nil && binding.fullMemory != input.fullMemory {
		return nil, fmt.Errorf("Task source authority: full Memory identity changed")
	}
	if len(input.leaves) != 0 &&
		(len(input.leaves) != 1 || input.leaves[0] != binding.source) {
		return nil, fmt.Errorf("Task source authority: source object identity changed")
	}
	return nil, fmt.Errorf("%s", denied)
}
