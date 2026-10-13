package compiler

import (
	"fmt"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
)

// This policy admits a bounded static source product for an explicit V2 build.
// Other explicit Island forms retain their current behavior. Their missing
// source proof is not a language-level exclusion.
func explicitIslandStaticSourceEligibleV2(world *World, opt BuildOptions) bool {
	return opt.MemoryRuntimePolicy == MemoryRuntimeV2 && opt.MemoryRuntimeV2 &&
		closedIslandSourceProductEligibleV2(world, opt, true, "linux-x64")
}

// The distinct types prevent an explicit receipt from serving as an Auto
// receipt. Neither type authorizes a provider, final placement, or admission.
type explicitIslandStaticSourceSnapshotV2 struct {
	*closedIslandSourceSnapshotV2
}

type explicitIslandStaticCheckedSourceReceiptV2 struct {
	*checkedSourceReceiptV1
	snapshot *explicitIslandStaticSourceSnapshotV2
}

// Capture must run on the original parsed world before semantic AST mutation.
// This constructor has no production caller or selector.
func captureExplicitIslandStaticSourceSnapshotV2(
	world *World, normalizedOpt BuildOptions,
) (*explicitIslandStaticSourceSnapshotV2, error) {
	core, err := captureClosedIslandSourceSnapshotV2(
		checkedSourceExplicitIslandStaticV2, world, normalizedOpt,
	)
	if err != nil {
		return nil, err
	}
	return &explicitIslandStaticSourceSnapshotV2{core}, nil
}

// Prepare performs a fresh canonical V2 check, Memory build, lowering and
// complete source-module re-emission, including cache-only and objectless
// modules. It does not select the StandaloneStaticV2 root or write an image.
func prepareExplicitIslandStaticCheckedSourceReceiptV2(
	snapshot *explicitIslandStaticSourceSnapshotV2,
	build checkedBuildWorld,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	effectiveOpt BuildOptions,
	linkedObjects []linkedObject,
) (*explicitIslandStaticCheckedSourceReceiptV2, error) {
	if snapshot == nil {
		return nil, fmt.Errorf("explicit static Island source snapshot is absent")
	}
	receipt, err := prepareClosedIslandCheckedSourceReceiptV2(
		checkedSourceExplicitIslandStaticV2, snapshot.closedIslandSourceSnapshotV2,
		build, lowering, memoryState, plan, selection, effectiveOpt, linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	return &explicitIslandStaticCheckedSourceReceiptV2{receipt, snapshot}, nil
}

func (r *explicitIslandStaticCheckedSourceReceiptV2) sourcePrefixForLinkV2(
	objects []*Object, effectiveOpt BuildOptions,
) ([]linkcore.ClosedIslandSourceObjectV1, error) {
	if r == nil || r.snapshot == nil {
		return nil, fmt.Errorf("explicit static Island source receipt is absent")
	}
	return r.checkedSourceReceiptV1.closedIslandSourcePrefixForLinkV2(
		checkedSourceExplicitIslandStaticV2,
		r.snapshot.closedIslandSourceSnapshotV2,
		autoMemoryRuntimeNone, objects, effectiveOpt,
	)
}
