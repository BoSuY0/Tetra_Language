package compiler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/lower"
)

// This result joins a genuine source/IR transaction to its in-memory source
// objects. It has no runtime-provider, final-link, or output-file authority.
// No caller supplies a completed plan, object, receipt, or output path.
type loopCurrentOwnerNativeSourceObjectsV1 struct {
	origin   *loopCurrentOwnerNativeSourceObjectsOriginV1
	permit   *loopCurrentOwnerNativeSourceIRPermitV1
	lowering *lower.ProgramResult
	plan     moduleBuildPlan
	stats    *BuildStats
	objects  []*Object
	receipt  *explicitIslandStaticCheckedSourceReceiptV2
	sources  []linkcore.ClosedIslandSourceObjectV1
}

type loopCurrentOwnerNativeSourceObjectsOriginV1 struct {
	result      *loopCurrentOwnerNativeSourceObjectsV1
	permit      *loopCurrentOwnerNativeSourceIRPermitV1
	lowering    *lower.ProgramResult
	stats       *BuildStats
	statsWire   []byte
	objects     []*Object
	receipt     *explicitIslandStaticCheckedSourceReceiptV2
	receiptCore *checkedSourceReceiptV1
	snapshot    *explicitIslandStaticSourceSnapshotV2
	sources     []linkcore.ClosedIslandSourceObjectV1
}

// prepareLoopCurrentOwnerNativeSourceObjectsV1 emits only source TOBJs in
// memory. The existing explicit receipt independently reparses the original
// source, checks, lowers, optimizes, and re-emits every source module before
// any object is retained here. Objectless modules remain in that receipt.
func prepareLoopCurrentOwnerNativeSourceObjectsV1(
	permit *loopCurrentOwnerNativeSourceIRPermitV1,
) (*loopCurrentOwnerNativeSourceObjectsV1, error) {
	if err := permit.verifySourceIRV1(); err != nil {
		return nil, err
	}
	plan, stats, err := planLoopCurrentOwnerNativeCandidateV1(permit)
	if err != nil {
		return nil, err
	}
	lowering, err := compileLoopCurrentOwnerNativeCandidateV1(permit, plan, stats)
	if err != nil {
		return nil, err
	}
	if lowering != permit.lowering {
		return nil, fmt.Errorf(
			"compiler: loop current owner source objects lost their committed lowering",
		)
	}
	objects, err := objectsFromModulePlan(plan)
	if err != nil {
		return nil, err
	}
	receipt, err := prepareExplicitIslandStaticCheckedSourceReceiptV2(
		permit.build.explicitIslandStaticSourceSnapshot, permit.build,
		lowering, permit.state, plan, permit.selection, permit.options, nil,
	)
	if err != nil {
		return nil, err
	}
	sources, err := receipt.sourcePrefixForLinkV2(objects, permit.options)
	if err != nil {
		return nil, err
	}
	statsWire, err := json.Marshal(stats)
	if err != nil {
		return nil, err
	}
	result := &loopCurrentOwnerNativeSourceObjectsV1{
		permit: permit, lowering: lowering, plan: plan, stats: stats,
		objects: slices.Clone(objects), receipt: receipt, sources: slices.Clone(sources),
	}
	result.origin = &loopCurrentOwnerNativeSourceObjectsOriginV1{
		result: result, permit: permit, lowering: lowering, stats: stats,
		statsWire: bytes.Clone(statsWire), objects: slices.Clone(objects),
		receipt: receipt, receiptCore: receipt.checkedSourceReceiptV1,
		snapshot: permit.build.explicitIslandStaticSourceSnapshot, sources: slices.Clone(sources),
	}
	// Source replay already succeeded above. Recheck its retained identity and
	// the live source/IR origin after emission without selecting any provider.
	if err := result.verifyRetainedSourceObjectsV1(); err != nil {
		return nil, err
	}
	return result, nil
}

func (result *loopCurrentOwnerNativeSourceObjectsV1) verifyRetainedSourceObjectsV1() error {
	if result == nil || result.origin == nil || result.origin.result != result ||
		result.permit == nil || result.permit != result.origin.permit ||
		result.lowering == nil || result.lowering != result.origin.lowering ||
		result.lowering != result.permit.lowering ||
		result.stats == nil || result.stats != result.origin.stats ||
		result.receipt == nil || result.receipt != result.origin.receipt ||
		result.receipt.checkedSourceReceiptV1 == nil ||
		result.receipt.checkedSourceReceiptV1 != result.origin.receiptCore ||
		result.receipt.snapshot != result.origin.snapshot ||
		result.origin.snapshot != result.permit.build.explicitIslandStaticSourceSnapshot ||
		len(result.objects) == 0 ||
		!slices.Equal(result.objects, result.origin.objects) ||
		!reflect.DeepEqual(result.sources, result.origin.sources) {
		return fmt.Errorf("compiler: loop current owner source-object origin changed")
	}
	if err := result.permit.verifySourceIRV1(); err != nil {
		return err
	}
	if !slices.Equal(result.plan.Modules, result.permit.modules) ||
		len(result.plan.ToCompile) != len(result.plan.Modules) ||
		len(result.stats.CacheHits) != 0 ||
		!slices.Equal(result.stats.LoweredModules, result.plan.Modules) {
		return fmt.Errorf("compiler: loop current owner source objects lost their cold module inventory")
	}
	for index, job := range result.plan.ToCompile {
		if job.Module != result.plan.Modules[index] {
			return fmt.Errorf("compiler: loop current owner source compile job order changed")
		}
	}
	statsWire, err := json.Marshal(result.stats)
	if err != nil || !bytes.Equal(statsWire, result.origin.statsWire) {
		return fmt.Errorf("compiler: loop current owner source-object statistics changed")
	}
	objects, err := objectsFromModulePlan(result.plan)
	if err != nil {
		return err
	}
	if !slices.Equal(objects, result.objects) || len(result.sources) != len(objects) ||
		len(result.stats.CompiledModules) != len(objects) {
		return fmt.Errorf("compiler: loop current owner source-object placement inventory changed")
	}
	for index, object := range objects {
		if object == nil || object.Module != result.stats.CompiledModules[index] ||
			result.sources[index].ObjectV1() != object {
			return fmt.Errorf("compiler: loop current owner source-object order changed")
		}
	}
	sources, err := result.receipt.sourcePrefixForLinkV2(objects, result.permit.options)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(sources, result.origin.sources) {
		return fmt.Errorf("compiler: loop current owner retained source prefix changed")
	}
	return validateAutoIslandClosedSourceObjectClosureV2(objects, result.permit.options.IslandsDebug)
}

// Verification repeats the original-source receipt derivation. The completed
// plan cannot be replayed as a cold compile plan, and its metadata alone is
// not source authority. No cache, provider, linker, or writer is used here.
func (result *loopCurrentOwnerNativeSourceObjectsV1) verifySourceObjectsV1() error {
	if err := result.verifyRetainedSourceObjectsV1(); err != nil {
		return err
	}
	permit := result.permit
	current, err := prepareExplicitIslandStaticCheckedSourceReceiptV2(
		permit.build.explicitIslandStaticSourceSnapshot, permit.build,
		result.lowering, permit.state, result.plan, permit.selection, permit.options, nil,
	)
	if err != nil {
		return err
	}
	if err := compareCheckedSourceReceiptsV1(
		result.receipt.checkedSourceReceiptV1, current.checkedSourceReceiptV1,
	); err != nil {
		return err
	}
	sources, err := current.sourcePrefixForLinkV2(result.objects, permit.options)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(sources, result.origin.sources) {
		return fmt.Errorf("compiler: loop current owner replayed source prefix changed")
	}
	return result.verifyRetainedSourceObjectsV1()
}
