package semantics

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/internal/frontend"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
	semanticsresources "tetra_language/compiler/internal/semantics/resources"
)

func initialReturnResourceParam(returnType string, types map[string]*TypeInfo) int {
	if typeContainsResourceHandle(returnType, types) {
		return regionUnknown
	}
	return regionNone
}

func cloneReturnRegionSummary(in ReturnRegionSummary) ReturnRegionSummary {
	return semanticsflow.CloneReturnRegionSummary(in)
}

func returnRegionSummariesEqual(a, b ReturnRegionSummary) bool {
	return semanticsflow.ReturnRegionSummariesEqual(a, b)
}

func cloneReturnResourceSummary(in ReturnResourceSummary) ReturnResourceSummary {
	return semanticsflow.CloneReturnResourceSummary(in)
}

func returnResourceSummariesEqual(a, b ReturnResourceSummary) bool {
	return semanticsflow.ReturnResourceSummariesEqual(a, b)
}

func inoutSliceOwnerSummaryForState(
	params []frontend.ParamDecl,
	types map[string]*TypeInfo,
	state *regionState,
) map[int]ReturnResourceSummary {
	out := map[int]ReturnResourceSummary{}
	if state == nil {
		return out
	}
	for paramIndex, param := range params {
		if param.Ownership != "inout" {
			continue
		}
		leaves := ownedRegionSliceLeafPaths(
			param.Type.Name,
			types,
			"",
			map[string]bool{},
		)
		if len(leaves) == 0 {
			continue
		}
		summary := ReturnResourceSummary{}
		for _, leaf := range leaves {
			owner, found := state.ownedRegionSliceOwner(
				joinResourcePath(param.Name, leaf),
			)
			provenance := ResourceProvenance{ParamIndex: regionNone}
			if found && owner != "" {
				if sourceIndex, sourcePath, ok :=
					state.ownedRegionSliceOwnerParamSource(owner); ok {
					provenance = ResourceProvenance{
						ParamIndex: sourceIndex,
						ParamPath:  sourcePath,
					}
				} else {
					provenance.ParamIndex = regionUnknown
				}
			}
			summary[leaf] = []ResourceProvenance{provenance}
		}
		out[paramIndex] = summary
	}
	return out
}

func cloneInoutSliceOwnerSummary(
	in map[int]ReturnResourceSummary,
) map[int]ReturnResourceSummary {
	if len(in) == 0 {
		return map[int]ReturnResourceSummary{}
	}
	out := make(map[int]ReturnResourceSummary, len(in))
	for paramIndex, summary := range in {
		out[paramIndex] = cloneReturnResourceSummary(summary)
	}
	return out
}

func bindConsentTokenMoveOwnershipV1(
	fn *frontend.FuncDecl,
	policy functionClausePolicy,
) error {
	if fn == nil || policy.consentParam == "" {
		return nil
	}
	for i := range fn.Params {
		param := &fn.Params[i]
		if param.Name != policy.consentParam {
			continue
		}
		if param.Type.Name != "consent.token" {
			return privacyDiagnosticf(
				param.At,
				"semantic clause 'consent' parameter '%s' must have type consent.token",
				param.Name,
			)
		}
		switch param.Ownership {
		case "", "consume":
			param.Ownership = "consume"
			return nil
		default:
			return privacyDiagnosticf(
				param.At,
				("consent token parameter '%s' is move-only and must use consume " +
					"ownership"),
				param.Name,
			)
		}
	}
	return privacyDiagnosticf(
		fn.Pos,
		"semantic clause 'consent' references unknown parameter '%s'",
		policy.consentParam,
	)
}

type flowSnapshot struct {
	reachable              bool
	consumedVars           map[string]frontend.Position
	maybeConsumedVars      map[string]ownershipJoinConflict
	ownershipAliases       map[string]string
	borrowedPtrAliases     map[string]string
	ownedRegionSliceOwners map[string]string
	ownedAllocationSlices  map[string]bool
	unknownVars            map[string]bool
	unknownConflicts       map[string]regionConflict
	awaitInvalidatedBorrow map[int]frontend.Position
	awaitInvalidatedPath   map[string]frontend.Position
	consumedResources      map[int]frontend.Position
	resourceVars           map[string]int
	unknownResources       map[int]bool
	finalizedResources     map[int]resourceFinalization
	deferCaptureFrames     []map[string]frontend.Position
}

type loopFlowExit struct {
	label string
	vars  map[string]int
	flow  flowSnapshot
	taint map[string]bool
}

type loopFlowFrame struct {
	breaks    []loopFlowExit
	continues []loopFlowExit
}

func snapshotFlow(state *regionState) flowSnapshot {
	return flowSnapshot{
		reachable:              state.reachable,
		consumedVars:           copyConsumedVars(state.consumedVars),
		maybeConsumedVars:      copyOwnershipJoinConflicts(state.maybeConsumedVars),
		ownershipAliases:       copyStringMap(state.ownershipAliases),
		borrowedPtrAliases:     copyStringMap(state.borrowedPtrAliases),
		ownedRegionSliceOwners: copyStringMap(state.ownedRegionSliceOwners),
		ownedAllocationSlices:  copyBoolMap(state.ownedAllocationSlices),
		unknownVars:            copyBoolMap(state.unknownVars),
		unknownConflicts:       copyRegionConflictMap(state.unknownConflicts),
		awaitInvalidatedBorrow: copyPositionByIntMap(state.awaitInvalidatedBorrow),
		awaitInvalidatedPath:   copyPositionByStringMap(state.awaitInvalidatedPath),
		consumedResources:      copyConsumedResources(state.consumedResources),
		resourceVars:           copyResourceVars(state.resourceVars),
		unknownResources:       copyUnknownResources(state.unknownResources),
		finalizedResources:     copyFinalizedResources(state.finalizedResources),
		deferCaptureFrames:     copyDeferCaptureFrames(state.deferCaptureFrames),
	}
}

func restoreFlow(state *regionState, snap flowSnapshot) {
	state.reachable = snap.reachable
	state.consumedVars = copyConsumedVars(snap.consumedVars)
	state.maybeConsumedVars = copyOwnershipJoinConflicts(snap.maybeConsumedVars)
	state.ownershipAliases = copyStringMap(snap.ownershipAliases)
	state.borrowedPtrAliases = copyStringMap(snap.borrowedPtrAliases)
	state.ownedRegionSliceOwners = copyStringMap(snap.ownedRegionSliceOwners)
	state.ownedAllocationSlices = copyBoolMap(snap.ownedAllocationSlices)
	state.unknownVars = copyBoolMap(snap.unknownVars)
	state.unknownConflicts = copyRegionConflictMap(snap.unknownConflicts)
	state.awaitInvalidatedBorrow = copyPositionByIntMap(snap.awaitInvalidatedBorrow)
	state.awaitInvalidatedPath = copyPositionByStringMap(snap.awaitInvalidatedPath)
	state.consumedResources = copyConsumedResources(snap.consumedResources)
	state.resourceVars = copyResourceVars(snap.resourceVars)
	state.unknownResources = copyUnknownResources(snap.unknownResources)
	state.finalizedResources = copyFinalizedResources(snap.finalizedResources)
	state.deferCaptureFrames = copyDeferCaptureFrames(snap.deferCaptureFrames)
}

func mergeFlow(state *regionState, a, b flowSnapshot) {
	mergeFlowWithLabels(state, a, b, "left", "right")
}

func mergeFlowWithLabels(
	state *regionState,
	a, b flowSnapshot,
	leftLabel, rightLabel string,
) {
	joined := semanticsflow.JoinWithLabels(
		canonicalFlowStateFromSnapshot(state, nil, a),
		canonicalFlowStateFromSnapshot(state, nil, b),
		leftLabel,
		rightLabel,
		flowJoinOptions(state),
	)
	restoreFlow(state, flowSnapshotFromCanonical(joined))
}

func canonicalFlowStateFromSnapshot(
	state *regionState,
	vars map[string]int,
	snap flowSnapshot,
) semanticsflow.FlowState {
	flow := semanticsflow.NewReachableState()
	flow.Reachable = snap.reachable
	flow.Availability = canonicalAvailabilityMap(snap)
	flow.OwnershipAliases = copyStringMap(snap.ownershipAliases)
	flow.BorrowedPointerOwners = copyStringMap(snap.borrowedPtrAliases)
	flow.RegionBindings = canonicalRegionBindings(vars)
	flow.RegionConflicts = canonicalRegionConflicts(snap.unknownConflicts)
	flow.ResourceIdentities = canonicalResourceIdentities(state, snap)
	flow.ResourceAvailability = canonicalResourceAvailability(snap.consumedResources)
	flow.ResourceFinalization = canonicalResourceFinalizations(snap.finalizedResources)
	flow.OwnedRegionSliceOwners = copyStringMap(snap.ownedRegionSliceOwners)
	flow.OwnedAllocationSlices = copyBoolMap(snap.ownedAllocationSlices)
	flow.AwaitInvalidatedBorrows = copyPositionByIntMap(snap.awaitInvalidatedBorrow)
	flow.AwaitInvalidatedPaths = copyPositionByStringMap(snap.awaitInvalidatedPath)
	flow.PendingDeferCaptures = copyDeferCaptureFrames(snap.deferCaptureFrames)
	return flow
}

func restoreCanonicalFlowState(state *regionState, flow semanticsflow.FlowState) {
	if state == nil {
		return
	}
	snap := flowSnapshotFromCanonical(flow)
	restoreFlow(state, snap)
	state.regionVars = regionVarsFromCanonical(flow.RegionBindings)
	state.unknownVars = unknownVarsFromCanonical(flow.RegionBindings)
	state.unknownConflicts = regionConflictsFromCanonical(flow.RegionConflicts)
	restoreResourceProvenanceFromCanonical(state, flow.ResourceIdentities)
}

func flowSnapshotFromCanonical(flow semanticsflow.FlowState) flowSnapshot {
	consumed, maybe := consumedVarsFromCanonical(flow.Availability)
	return flowSnapshot{
		reachable:              flow.Reachable,
		consumedVars:           consumed,
		maybeConsumedVars:      maybe,
		ownershipAliases:       copyStringMap(flow.OwnershipAliases),
		borrowedPtrAliases:     copyStringMap(flow.BorrowedPointerOwners),
		ownedRegionSliceOwners: copyStringMap(flow.OwnedRegionSliceOwners),
		ownedAllocationSlices:  copyBoolMap(flow.OwnedAllocationSlices),
		unknownVars:            unknownVarsFromCanonical(flow.RegionBindings),
		unknownConflicts:       regionConflictsFromCanonical(flow.RegionConflicts),
		awaitInvalidatedBorrow: copyPositionByIntMap(flow.AwaitInvalidatedBorrows),
		awaitInvalidatedPath:   copyPositionByStringMap(flow.AwaitInvalidatedPaths),
		consumedResources: consumedResourcesFromCanonical(
			flow.ResourceAvailability,
		),
		resourceVars:     resourceVarsFromCanonical(flow.ResourceIdentities),
		unknownResources: unknownResourcesFromCanonical(flow.ResourceIdentities),
		finalizedResources: resourceFinalizationsFromCanonical(
			flow.ResourceFinalization,
		),
		deferCaptureFrames: copyDeferCaptureFrames(flow.PendingDeferCaptures),
	}
}

func flowJoinOptions(state *regionState) semanticsflow.JoinOptions {
	return semanticsflow.JoinOptions{
		AllocateResourceID: func(merge semanticsflow.ResourceMerge) int {
			if state == nil {
				return 0
			}
			return state.allocateResourceID()
		},
	}
}

func canonicalAvailabilityMap(snap flowSnapshot) map[string]semanticsflow.Availability {
	out := map[string]semanticsflow.Availability{}
	names := make(map[string]struct{})
	for name := range snap.consumedVars {
		names[name] = struct{}{}
	}
	for name := range snap.maybeConsumedVars {
		names[name] = struct{}{}
	}
	for name := range names {
		if conflict, ok := snap.maybeConsumedVars[name]; ok {
			out[name] = semanticsflow.Availability{
				Kind:          semanticsflow.AvailabilityMaybeConsumed,
				Pos:           ownershipJoinConflictPosition(conflict),
				LeftLabel:     conflict.leftLabel,
				LeftConsumed:  conflict.leftConsumed,
				LeftPos:       conflict.leftPos,
				RightLabel:    conflict.rightLabel,
				RightConsumed: conflict.rightConsumed,
				RightPos:      conflict.rightPos,
			}
			continue
		}
		out[name] = semanticsflow.Availability{
			Kind: semanticsflow.AvailabilityConsumed,
			Pos:  snap.consumedVars[name],
		}
	}
	return out
}

func consumedVarsFromCanonical(
	availability map[string]semanticsflow.Availability,
) (map[string]frontend.Position, map[string]ownershipJoinConflict) {
	consumed := make(map[string]frontend.Position)
	maybe := make(map[string]ownershipJoinConflict)
	for name, state := range availability {
		switch state.Kind {
		case semanticsflow.AvailabilityConsumed:
			consumed[name] = state.Pos
		case semanticsflow.AvailabilityMaybeConsumed:
			pos := state.Pos
			if pos.Line == 0 {
				pos = earliestPosition(state.LeftPos, state.RightPos)
			}
			consumed[name] = pos
			maybe[name] = ownershipJoinConflict{
				leftLabel:     state.LeftLabel,
				leftConsumed:  state.LeftConsumed,
				leftPos:       state.LeftPos,
				rightLabel:    state.RightLabel,
				rightConsumed: state.RightConsumed,
				rightPos:      state.RightPos,
			}
		}
	}
	return consumed, maybe
}

func canonicalRegionBindings(
	vars map[string]int,
) map[string]semanticsflow.RegionBinding {
	out := map[string]semanticsflow.RegionBinding{}
	for name, regionID := range vars {
		switch regionID {
		case regionNone:
			continue
		case regionUnknown:
			out[name] = semanticsflow.RegionBinding{Kind: semanticsflow.RegionUnknown}
		default:
			out[name] = semanticsflow.RegionBinding{
				Kind:     semanticsflow.RegionExact,
				RegionID: regionID,
			}
		}
	}
	return out
}

func regionVarsFromCanonical(
	bindings map[string]semanticsflow.RegionBinding,
) map[string]int {
	out := make(map[string]int)
	for name, binding := range bindings {
		switch binding.Kind {
		case semanticsflow.RegionExact:
			out[name] = binding.RegionID
		case semanticsflow.RegionUnknown:
			out[name] = regionUnknown
		}
	}
	return out
}

func unknownVarsFromCanonical(
	bindings map[string]semanticsflow.RegionBinding,
) map[string]bool {
	out := make(map[string]bool)
	for name, binding := range bindings {
		if binding.Kind == semanticsflow.RegionUnknown {
			out[name] = true
		}
	}
	return out
}

func canonicalRegionConflicts(
	conflicts map[string]regionConflict,
) map[string]semanticsflow.RegionConflict {
	out := map[string]semanticsflow.RegionConflict{}
	for name, conflict := range conflicts {
		out[name] = semanticsflow.RegionConflict{
			LeftLabel:   conflict.leftLabel,
			LeftKind:    canonicalRegionKind(conflict.leftRegion),
			LeftRegion:  conflict.leftRegion,
			RightLabel:  conflict.rightLabel,
			RightKind:   canonicalRegionKind(conflict.rightRegion),
			RightRegion: conflict.rightRegion,
		}
	}
	return out
}

func regionConflictsFromCanonical(
	conflicts map[string]semanticsflow.RegionConflict,
) map[string]regionConflict {
	out := map[string]regionConflict{}
	for name, conflict := range conflicts {
		out[name] = regionConflict{
			leftLabel: conflict.LeftLabel,
			leftRegion: regionIDFromCanonicalConflict(
				conflict.LeftKind,
				conflict.LeftRegion,
			),
			rightLabel: conflict.RightLabel,
			rightRegion: regionIDFromCanonicalConflict(
				conflict.RightKind,
				conflict.RightRegion,
			),
		}
	}
	return out
}

func canonicalRegionKind(regionID int) semanticsflow.RegionBindingKind {
	switch regionID {
	case regionNone:
		return semanticsflow.RegionNone
	case regionUnknown:
		return semanticsflow.RegionUnknown
	default:
		return semanticsflow.RegionExact
	}
}

func regionIDFromCanonicalConflict(
	kind semanticsflow.RegionBindingKind,
	regionID int,
) int {
	switch kind {
	case semanticsflow.RegionExact:
		return regionID
	case semanticsflow.RegionUnknown:
		return regionUnknown
	default:
		return regionNone
	}
}

func canonicalResourceIdentities(
	state *regionState,
	snap flowSnapshot,
) map[string]semanticsflow.ResourceIdentity {
	out := map[string]semanticsflow.ResourceIdentity{}
	for name, id := range snap.resourceVars {
		identity := semanticsflow.ResourceIdentity{
			ID:      id,
			Unknown: snap.unknownResources[id],
		}
		if state != nil {
			if index, ok := state.resourceParamIndex[id]; ok {
				identity.HasParam = true
				identity.ParamIndex = index
				identity.ParamPath = state.resourceParamPath[id]
			}
		}
		out[name] = identity
	}
	return out
}

func resourceVarsFromCanonical(
	identities map[string]semanticsflow.ResourceIdentity,
) map[string]int {
	out := make(map[string]int)
	for name, identity := range identities {
		if identity.ID != 0 {
			out[name] = identity.ID
		}
	}
	return out
}

func unknownResourcesFromCanonical(
	identities map[string]semanticsflow.ResourceIdentity,
) map[int]bool {
	out := make(map[int]bool)
	for _, identity := range identities {
		if identity.ID != 0 && identity.Unknown {
			out[identity.ID] = true
		}
	}
	return out
}

func restoreResourceProvenanceFromCanonical(
	state *regionState,
	identities map[string]semanticsflow.ResourceIdentity,
) {
	if state == nil {
		return
	}
	for _, identity := range identities {
		if identity.ID == 0 || !identity.HasParam {
			continue
		}
		state.resourceParamIndex[identity.ID] = identity.ParamIndex
		state.resourceParamPath[identity.ID] = identity.ParamPath
	}
}

func canonicalResourceAvailability(
	consumed map[int]frontend.Position,
) map[int]semanticsflow.Availability {
	out := map[int]semanticsflow.Availability{}
	for id, pos := range consumed {
		out[id] = semanticsflow.Availability{
			Kind: semanticsflow.AvailabilityConsumed,
			Pos:  pos,
		}
	}
	return out
}

func consumedResourcesFromCanonical(
	availability map[int]semanticsflow.Availability,
) map[int]frontend.Position {
	out := make(map[int]frontend.Position)
	for id, state := range availability {
		switch state.Kind {
		case semanticsflow.AvailabilityConsumed:
			out[id] = state.Pos
		case semanticsflow.AvailabilityMaybeConsumed:
			out[id] = state.Pos
		}
	}
	return out
}

func canonicalResourceFinalizations(
	finalized map[int]resourceFinalization,
) map[int]semanticsflow.ResourceFinalization {
	out := map[int]semanticsflow.ResourceFinalization{}
	for id, final := range finalized {
		kind := semanticsflow.FinalizationExact
		if final.maybe {
			kind = semanticsflow.FinalizationMaybe
		}
		out[id] = semanticsflow.ResourceFinalization{
			Kind:           kind,
			State:          final.state,
			Pos:            final.pos,
			MayBeAvailable: final.mayBeAvailable,
			States:         copyPositionMap(final.states),
		}
	}
	return out
}

func resourceFinalizationsFromCanonical(
	finalized map[int]semanticsflow.ResourceFinalization,
) map[int]resourceFinalization {
	out := make(map[int]resourceFinalization)
	for id, final := range finalized {
		if final.Kind == semanticsflow.FinalizationLive {
			continue
		}
		out[id] = resourceFinalization{
			state:          final.State,
			pos:            final.Pos,
			maybe:          final.Kind == semanticsflow.FinalizationMaybe,
			mayBeAvailable: final.MayBeAvailable,
			states:         copyPositionMap(final.States),
		}
	}
	return out
}

func copyPositionMap(src map[string]frontend.Position) map[string]frontend.Position {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]frontend.Position, len(src))
	for key, pos := range src {
		dst[key] = pos
	}
	return dst
}

func copyDeferCaptureFrames(
	src []map[string]frontend.Position,
) []map[string]frontend.Position {
	if len(src) == 0 {
		return nil
	}
	dst := make([]map[string]frontend.Position, len(src))
	for i := range src {
		dst[i] = copyDeferCaptureFrame(src[i])
	}
	return dst
}

func copyDeferCaptureFrame(
	src map[string]frontend.Position,
) map[string]frontend.Position {
	dst := make(map[string]frontend.Position, len(src))
	for key, pos := range src {
		dst[key] = pos
	}
	return dst
}

func pushLoopFlowFrame(state *regionState) {
	if state == nil {
		return
	}
	state.loopFlowFrames = append(state.loopFlowFrames, loopFlowFrame{})
}

func popLoopFlowFrame(state *regionState) loopFlowFrame {
	if state == nil || len(state.loopFlowFrames) == 0 {
		return loopFlowFrame{}
	}
	frame := state.loopFlowFrames[len(state.loopFlowFrames)-1]
	state.loopFlowFrames = state.loopFlowFrames[:len(state.loopFlowFrames)-1]
	return frame
}

func recordLoopFlowExit(
	state *regionState,
	label string,
	analysis *functionAnalysisState,
) {
	if state == nil || len(state.loopFlowFrames) == 0 {
		return
	}
	exit := loopFlowExit{
		label: label,
		vars:  copyRegionVars(state.regionVars),
		flow:  snapshotFlow(state),
	}
	if analysis != nil {
		exit.taint = analysis.copySecretTaint()
	}
	frame := &state.loopFlowFrames[len(state.loopFlowFrames)-1]
	if label == "break" {
		frame.breaks = append(frame.breaks, exit)
		return
	}
	frame.continues = append(frame.continues, exit)
}

func clearInactiveLocalFlowExits(state *regionState, exits []loopFlowExit) {
	if state == nil {
		return
	}
	for i := range exits {
		clearInactiveLocalFlowExit(state, &exits[i])
	}
}

func clearInactiveLocalFlowExit(state *regionState, exit *loopFlowExit) {
	if state == nil || exit == nil {
		return
	}
	trimInactiveDeferCaptureFrames(state, &exit.flow)
	for name := range state.localScopes {
		if state.localNameActive(name) {
			continue
		}
		clearLocalFlowSnapshotTree(name, exit.vars, &exit.flow)
	}
}

func trimInactiveDeferCaptureFrames(state *regionState, flow *flowSnapshot) {
	if state == nil || flow == nil {
		return
	}
	active := len(state.deferCaptureFrames)
	if len(flow.deferCaptureFrames) <= active {
		return
	}
	flow.deferCaptureFrames = copyDeferCaptureFrames(flow.deferCaptureFrames[:active])
}

func clearLocalFlowSnapshotTree(name string, vars map[string]int, flow *flowSnapshot) {
	if name == "" || flow == nil {
		return
	}
	for path := range vars {
		if scopedLocalPath(name, path) {
			delete(vars, path)
		}
	}
	for path := range flow.consumedVars {
		if scopedLocalPath(name, path) {
			delete(flow.consumedVars, path)
		}
	}
	for path := range flow.maybeConsumedVars {
		if scopedLocalPath(name, path) {
			delete(flow.maybeConsumedVars, path)
		}
	}
	for path := range flow.unknownVars {
		if scopedLocalPath(name, path) {
			delete(flow.unknownVars, path)
		}
	}
	for path := range flow.unknownConflicts {
		if scopedLocalPath(name, path) {
			delete(flow.unknownConflicts, path)
		}
	}
	for path, source := range flow.ownershipAliases {
		if scopedLocalPath(name, path) || scopedLocalPath(name, source) {
			delete(flow.ownershipAliases, path)
		}
	}
	for path, owner := range flow.borrowedPtrAliases {
		if scopedLocalPath(name, path) || scopedLocalPath(name, owner) {
			delete(flow.borrowedPtrAliases, path)
		}
	}
	for path, owner := range flow.ownedRegionSliceOwners {
		if scopedLocalPath(name, path) || scopedLocalPath(name, owner) {
			delete(flow.ownedRegionSliceOwners, path)
		}
	}
	for path := range flow.ownedAllocationSlices {
		if scopedLocalPath(name, path) {
			delete(flow.ownedAllocationSlices, path)
		}
	}
	removedResourceIDs := map[int]struct{}{}
	for path, id := range flow.resourceVars {
		if scopedLocalPath(name, path) {
			if id != 0 {
				removedResourceIDs[id] = struct{}{}
			}
			delete(flow.resourceVars, path)
		}
	}
	pruneFlowSnapshotResourceIDs(flow, removedResourceIDs)
}

func pruneFlowSnapshotResourceIDs(flow *flowSnapshot, ids map[int]struct{}) {
	if flow == nil || len(ids) == 0 {
		return
	}
	for id := range ids {
		if flowSnapshotResourceIDReferenced(flow, id) {
			continue
		}
		delete(flow.consumedResources, id)
		delete(flow.unknownResources, id)
		delete(flow.finalizedResources, id)
	}
}

func flowSnapshotResourceIDReferenced(flow *flowSnapshot, id int) bool {
	if flow == nil || id == 0 {
		return false
	}
	for _, resourceID := range flow.resourceVars {
		if resourceID == id {
			return true
		}
	}
	for _, owner := range flow.ownedRegionSliceOwners {
		if ownerID, ok := ownedRegionSliceResourceID(owner); ok && ownerID == id {
			return true
		}
	}
	return false
}

func mergeLoopFlowExits(
	state *regionState,
	analysis *functionAnalysisState,
	exits []loopFlowExit,
) {
	if len(exits) == 0 {
		return
	}
	mergedVars := copyRegionVars(exits[0].vars)
	mergedFlow := exits[0].flow
	mergedTaint := cloneBoolMap(exits[0].taint)
	labels := []string{exits[0].label}
	for _, exit := range exits[1:] {
		leftLabel := strings.Join(labels, "/")
		mergeControlFlowWithLabels(
			state,
			analysis,
			mergedVars,
			mergedFlow,
			mergedTaint,
			exit.vars,
			exit.flow,
			exit.taint,
			leftLabel,
			exit.label,
		)
		mergedVars = copyRegionVars(state.regionVars)
		mergedFlow = snapshotFlow(state)
		if analysis != nil {
			mergedTaint = analysis.copySecretTaint()
		}
		labels = append(labels, exit.label)
	}
	state.regionVars = mergedVars
	restoreFlow(state, mergedFlow)
	if analysis != nil {
		analysis.restoreSecretTaint(mergedTaint)
	}
}

func canonicalLoopFlowExits(
	state *regionState,
	exits []loopFlowExit,
) semanticsflow.FlowState {
	if len(exits) == 0 {
		return semanticsflow.FlowState{Reachable: false}
	}
	merged := canonicalFlowStateFromSnapshot(state, exits[0].vars, exits[0].flow)
	merged.SecretTaint = cloneBoolMap(exits[0].taint)
	if len(exits) == 1 {
		return labelSingleLoopExitAvailability(merged, exits[0].label)
	}
	labels := []string{exits[0].label}
	for _, exit := range exits[1:] {
		right := canonicalFlowStateFromSnapshot(state, exit.vars, exit.flow)
		right.SecretTaint = cloneBoolMap(exit.taint)
		merged = semanticsflow.JoinWithLabels(
			merged,
			right,
			strings.Join(labels, "/"),
			exit.label,
			flowJoinOptions(state),
		)
		labels = append(labels, exit.label)
	}
	return merged
}

func labelSingleLoopExitAvailability(
	state semanticsflow.FlowState,
	label string,
) semanticsflow.FlowState {
	if label == "" {
		return state
	}
	for name, availability := range state.Availability {
		if availability.Kind != semanticsflow.AvailabilityConsumed {
			continue
		}
		state.Availability[name] = semanticsflow.Availability{
			Kind:          semanticsflow.AvailabilityMaybeConsumed,
			Pos:           availability.Pos,
			LeftLabel:     "",
			LeftConsumed:  false,
			RightLabel:    label,
			RightConsumed: true,
			RightPos:      availability.Pos,
		}
	}
	return state
}

func mergeControlFlowWithLabels(
	state *regionState,
	analysis *functionAnalysisState,
	leftVars map[string]int,
	leftFlow flowSnapshot,
	leftTaint map[string]bool,
	rightVars map[string]int,
	rightFlow flowSnapshot,
	rightTaint map[string]bool,
	leftLabel string,
	rightLabel string,
) {
	switch {
	case !leftFlow.reachable && !rightFlow.reachable:
		state.regionVars = copyRegionVars(leftVars)
		restoreFlow(state, leftFlow)
		state.reachable = false
		analysis.restoreSecretTaint(mergeSecretTaintMaps(leftTaint, rightTaint))
	case !leftFlow.reachable:
		state.regionVars = copyRegionVars(rightVars)
		restoreFlow(state, rightFlow)
		analysis.restoreSecretTaint(rightTaint)
	case !rightFlow.reachable:
		state.regionVars = copyRegionVars(leftVars)
		restoreFlow(state, leftFlow)
		analysis.restoreSecretTaint(leftTaint)
	default:
		joined := semanticsflow.JoinWithLabels(
			canonicalFlowStateFromSnapshot(state, leftVars, leftFlow),
			canonicalFlowStateFromSnapshot(state, rightVars, rightFlow),
			leftLabel,
			rightLabel,
			flowJoinOptions(state),
		)
		restoreCanonicalFlowState(state, joined)
		analysis.restoreSecretTaint(mergeSecretTaintMaps(leftTaint, rightTaint))
		recordMergeConflicts(state, leftVars, rightVars, leftLabel, rightLabel)
	}
}

func mergeExpressionFlowWithLabels(
	state *regionState,
	leftVars map[string]int,
	leftFlow flowSnapshot,
	rightVars map[string]int,
	rightFlow flowSnapshot,
	leftLabel string,
	rightLabel string,
) (map[string]int, flowSnapshot) {
	joined := semanticsflow.JoinWithLabels(
		canonicalFlowStateFromSnapshot(state, leftVars, leftFlow),
		canonicalFlowStateFromSnapshot(state, rightVars, rightFlow),
		leftLabel,
		rightLabel,
		flowJoinOptions(state),
	)
	restoreCanonicalFlowState(state, joined)
	recordMergeConflicts(state, leftVars, rightVars, leftLabel, rightLabel)
	return copyRegionVars(state.regionVars), snapshotFlow(state)
}

type resourceSourceResult struct {
	name      string
	known     bool
	ambiguous bool
	unknown   bool
}

func bindResourceFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if !isResourceHandleType(typeName) {
		state.bindResource(name, "", false)
		return nil
	}
	if typeName == surfaceSurfaceTypeName {
		if owner, ok := surfaceConstructedHandleOwnerPathExpr(expr); ok {
			if _, exists := state.resourceID(owner); exists {
				state.bindResource(name, owner, true)
				return nil
			}
		}
	}
	source, err := resourceSourceForExpr(expr, funcs, module, imports, state)
	if err != nil {
		return err
	}
	if source.ambiguous {
		return ownershipDiagnosticf(
			expr.Pos(),
			"resource expression mixes resource provenance",
		)
	}
	if source.unknown {
		state.bindUnknownResource(name)
		return nil
	}
	sourceName := ""
	if source.known {
		sourceName = source.name
		if _, consumed := state.consumedAt(sourceName); consumed {
			state.bindTransferredResource(name, sourceName)
			return nil
		}
	}
	state.bindResource(name, sourceName, true)
	return nil
}

func bindResourceTreeFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || name == "" {
		return nil
	}
	if handled, err := bindIslandCollectionTakeV12(name, expr, state); handled {
		return err
	}
	state.clearResourceTree(name)
	if !typeContainsResourceHandle(typeName, types) {
		state.bindResource(name, "", false)
		return nil
	}
	if isResourceHandleType(typeName) {
		return bindResourceFromExpr(name, typeName, expr, funcs, module, imports, state)
	}
	if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil) {
		if value, ok := expr.(*frontend.FieldAccessExpr); ok && value.EnumType == typeName {
			info := types[typeName]
			if info != nil && info.Kind == TypeEnum {
				variant, found := info.CaseMap[value.Field]
				if found && variant.Ordinal == value.EnumOrdinal && len(variant.PayloadTypes) == 0 {
					// A checked payloadless case creates no resource provenance.
					return nil
				}
			}
		}
	}
	if info, ok := types[typeName]; ok && info.Kind == TypeOptional {
		if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(info.ElemType, types, nil) {
			if _, none := expr.(*frontend.NoneLitExpr); none {
				return nil
			}
			inject := false
			switch value := expr.(type) {
			case *frontend.StructLitExpr:
				inject = true // The checked optional coercion proved the payload type.
			case *frontend.CallExpr:
				resolved, err := resolveCheckedCallName(value.Name, funcs, module, imports, value.At)
				if err != nil {
					return err
				}
				inject = funcs[resolved].ReturnType == info.ElemType
				if !inject {
					enumType, _, found, err := resolveEnumCaseConstructorCall(
						value, types, module, imports)
					if err != nil {
						return err
					}
					inject = found && enumType == info.ElemType
				}
			}
			if inject {
				return bindResourceTreeFromExpr(resourceElementPath(name), info.ElemType,
					expr, funcs, types, module, imports, state)
			}
		}
		if sourcePrefix, ok := resourcePathForExpr(expr); ok &&
			resourceTreeHasPath(sourcePrefix, info.ElemType, types, state) {
			copyResourceTreeFromPath(
				resourceElementPath(name),
				sourcePrefix,
				info.ElemType,
				types,
				state,
			)
			return nil
		}
	}
	if sourcePrefix, ok := resourcePathForExpr(expr); ok {
		copyResourceTreeFromPath(name, sourcePrefix, typeName, types, state)
		return nil
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return bindResourceTreeFromExpr(name, typeName, e.X, funcs, types, module, imports, state)
	case *frontend.AwaitExpr:
		return bindResourceTreeFromExpr(name, typeName, e.X, funcs, types, module, imports, state)
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			copyResourceTreeFromPath(name, e.ResultLocal, typeName, types, state)
			return nil
		}
	case *frontend.StructLitExpr:
		info, ok := types[typeName]
		if !ok || info.Kind != TypeStruct {
			markResourceTreeUnknown(name, typeName, types, state)
			return nil
		}
		byName := make(map[string]frontend.Expr, len(e.Fields))
		for _, field := range e.Fields {
			byName[field.Name] = field.Value
		}
		for _, field := range info.Fields {
			value := byName[field.Name]
			if value == nil {
				continue
			}
			if err := bindResourceTreeFromExpr(
				resourceFieldPath(name, field.Name),
				field.TypeName,
				value,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
		return nil
	case *frontend.CallExpr:
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct && e.Name == typeName {
			for i, field := range info.Fields {
				if i >= len(e.Args) {
					break
				}
				if err := bindResourceTreeFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					e.Args[i],
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return err
		}
		if resolved == "core.recv_typed" || isFreshSystemReceiveResourceReturn(resolved) ||
			resolved == "core.memrt_allocator" || resolved == "core.allocate_raw" {
			bindFreshResourceTree(name, typeName, types, state)
			return nil
		}
		enumType, caseInfo, ok, err := resolveEnumCaseConstructorCall(e, types, module, imports)
		if err != nil {
			return err
		}
		if ok && enumType == typeName {
			for i, arg := range e.Args {
				if i >= len(caseInfo.PayloadTypes) {
					break
				}
				if err := bindResourceTreeFromExpr(
					resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
					caseInfo.PayloadTypes[i],
					arg,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		sig, ok := funcs[resolved]
		if !ok {
			return nil
		}
		if handled, err := bindResourceTreeFromCallSummary(
			name,
			typeName,
			e,
			sig,
			funcs,
			types,
			module,
			imports,
			state,
		); handled || err != nil {
			return err
		}
	}
	markResourceTreeUnknown(name, typeName, types, state)
	return nil
}

func bindOwnedRegionSliceOwnerFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || name == "" {
		return nil
	}
	if index, ok := expr.(*frontend.IndexExpr); ok {
		if owner, _, elem, proved := borrowedManagedElement(index, locals, types, state); proved &&
			(typeName == elem || typeName == elem+"?") {
			state.clearOwnedRegionSliceOwnerTree(name)
			for _, leaf := range ownedRegionSliceLeafPaths(typeName, types, "", map[string]bool{}) {
				state.bindOwnedRegionSliceOwner(joinResourcePath(name, leaf), owner)
			}
			return nil
		}
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				e.ResultLocal,
				typeName,
				types,
				state,
			)
			return nil
		}
	case *frontend.CatchExpr:
		if e.ResultLocal != "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				e.ResultLocal,
				typeName,
				types,
				state,
			)
			return nil
		}
	case *frontend.TryExpr:
		return bindOwnedRegionSliceOwnerFromExpr(
			name,
			typeName,
			e.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	case *frontend.AwaitExpr:
		return bindOwnedRegionSliceOwnerFromExpr(
			name,
			typeName,
			e.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		handled, err := bindOwnedRegionSliceTreeFromCallSummary(
			name,
			typeName,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if handled || err != nil {
			return err
		}
		owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
			call,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if handled {
			if unknown || len(owners) > 1 {
				return ownershipDiagnosticf(
					call.At,
					("function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
				)
			}
			state.clearOwnedRegionSliceOwnerTree(name)
			if len(owners) == 1 {
				for _, leaf := range ownedRegionSliceLeafPaths(
					typeName,
					types,
					"",
					map[string]bool{},
				) {
					state.bindOwnedRegionSliceOwner(
						joinResourcePath(name, leaf),
						owners[0],
					)
				}
			}
			return nil
		}
	}
	info, ok := types[typeName]
	if !ok {
		state.clearOwnedRegionSliceOwnerTree(name)
		return nil
	}
	switch info.Kind {
	case TypeSlice:
		owner, err := ownedRegionSliceOwnerForBindingExpr(
			expr,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if owner == "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			return nil
		}
		state.bindOwnedRegionSliceOwner(name, owner)
		return nil
	case TypeStruct:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				sourcePrefix,
				typeName,
				types,
				state,
			)
			return nil
		}
		if lit, ok := expr.(*frontend.StructLitExpr); ok {
			byName := make(map[string]frontend.Expr, len(lit.Fields))
			for _, field := range lit.Fields {
				byName[field.Name] = field.Value
			}
			for _, field := range info.Fields {
				value := byName[field.Name]
				if value == nil {
					continue
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		if call, ok := expr.(*frontend.CallExpr); ok && call.Name == typeName {
			for i, field := range info.Fields {
				if i >= len(call.Args) {
					break
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					call.Args[i],
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
		}
	case TypeEnum:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				sourcePrefix,
				typeName,
				types,
				state,
			)
			return nil
		}
		call, ok := expr.(*frontend.CallExpr)
		if !ok {
			return nil
		}
		enumType, caseInfo, found, err := resolveEnumCaseConstructorCall(
			call,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if !found || enumType != typeName {
			return nil
		}
		for i, arg := range call.Args {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			if err := bindOwnedRegionSliceOwnerFromExpr(
				resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
	case TypeOptional:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			sourceElem := resourceElementPath(sourcePrefix)
			_, nested := state.ownedRegionSliceOwners[sourceElem]
			for _, leaf := range regionLeafPaths(typeName, types, "") {
				if _, found := state.ownedRegionSliceOwners[joinResourcePath(sourcePrefix, leaf)]; found {
					nested = true
					break
				}
			}
			if nested {
				copyOwnedRegionSliceOwnerTreeFromPath(
					name,
					sourcePrefix,
					typeName,
					types,
					state,
				)
				return nil
			}
		}
		return bindOwnedRegionSliceOwnerFromExpr(
			resourceElementPath(name),
			info.ElemType,
			expr,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	default:
		state.clearOwnedRegionSliceOwnerTree(name)
	}
	return nil
}

func bindOwnedRegionSliceTreeFromCallSummary(
	dst string,
	typeName string,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	if call == nil || state == nil {
		return false, nil
	}
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		return false, nil
	}
	if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		return false, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return false, nil
	}
	sig, ok := funcs[resolved]
	if !ok || sig.ReturnType != typeName || sig.ReturnOwnership != "borrow" {
		return false, nil
	}
	if len(sig.ReturnOwnerSummary) > 0 {
		state.clearOwnedRegionSliceOwnerTree(dst)
		leaves := make([]string, 0, len(sig.ReturnOwnerSummary))
		for leaf := range sig.ReturnOwnerSummary {
			leaves = append(leaves, leaf)
		}
		sort.Strings(leaves)
		for _, leaf := range leaves {
			owners := []string{}
			unknown := false
			for _, provenance := range sig.ReturnOwnerSummary[leaf] {
				switch provenance.ParamIndex {
				case SummaryParamNone:
					continue
				case SummaryParamUnknown:
					unknown = true
					continue
				}
				if provenance.ParamIndex < 0 ||
					provenance.ParamIndex >= len(call.Args) {
					unknown = true
					continue
				}
				arg := call.Args[provenance.ParamIndex]
				owner := ""
				if provenance.ParamPath != "" {
					if path, ok := resourcePathForExpr(arg); ok {
						owner, _ = state.ownedRegionSliceOwner(
							joinResourcePath(path, provenance.ParamPath),
						)
					}
				} else {
					owner = ownedRegionSliceOwnerForExprWithCalls(
						arg,
						state,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					)
				}
				if owner == "" &&
					provenance.ParamIndex < len(sig.ParamTypes) &&
					resourceSummaryPathNamesHandle(
						sig.ParamTypes[provenance.ParamIndex],
						provenance.ParamPath,
						types,
					) {
					if path, ok := resourcePathForExpr(arg); ok {
						owner = joinResourcePath(path, provenance.ParamPath)
					}
				}
				if owner == "" {
					continue
				}
				duplicate := false
				for _, existing := range owners {
					if state.resourcePathsAlias(existing, owner) {
						duplicate = true
						break
					}
				}
				if !duplicate {
					owners = append(owners, owner)
				}
			}
			owner := ""
			if unknown || len(owners) > 1 {
				owner = semanticsflow.AmbiguousOwnedRegionSliceOwner
			} else if len(owners) == 1 {
				owner = owners[0]
			}
			if owner != "" {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
			}
		}
		return true, nil
	}
	summary := make(ReturnRegionSummary, len(sig.ReturnRegionSummary)+1)
	for leaf, paramIndex := range sig.ReturnRegionSummary {
		summary[leaf] = paramIndex
	}
	if len(summary) == 0 && sig.ReturnRegionParam >= 0 {
		summary[""] = sig.ReturnRegionParam
	}
	if len(summary) == 0 {
		return false, nil
	}
	state.clearOwnedRegionSliceOwnerTree(dst)
	leaves := make([]string, 0, len(summary))
	for leaf := range summary {
		leaves = append(leaves, leaf)
	}
	sort.Strings(leaves)
	for _, leaf := range leaves {
		paramIndex := summary[leaf]
		if paramIndex < 0 || paramIndex >= len(call.Args) {
			continue
		}
		owner := ownedRegionSliceOwnerForExprWithCalls(
			call.Args[paramIndex],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if owner == "" && paramIndex < len(sig.ParamTypes) {
			owner = aggregateOwnedRegionSliceOwnerForExpr(
				call.Args[paramIndex],
				sig.ParamTypes[paramIndex],
				types,
				state,
			)
		}
		if owner != "" {
			dstLeaves := []string{leaf}
			if leaf == "" {
				dstLeaves = regionLeafPaths(typeName, types, "")
				if len(dstLeaves) == 0 {
					dstLeaves = []string{""}
				}
			}
			for _, dstLeaf := range dstLeaves {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, dstLeaf), owner)
			}
		}
	}
	return true, nil
}

func resourceSummaryPathNamesHandle(
	typeName string,
	path string,
	types map[string]*TypeInfo,
) bool {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		if leaf == path {
			return true
		}
	}
	return false
}

func aggregateOwnedRegionSliceOwnerForExpr(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) string {
	path, ok := resourcePathForExpr(expr)
	if !ok || state == nil {
		return ""
	}
	owners := []string{}
	for _, leaf := range regionLeafPaths(typeName, types, "") {
		owner, found := state.ownedRegionSliceOwner(joinResourcePath(path, leaf))
		if !found || owner == "" {
			continue
		}
		duplicate := false
		for _, existing := range owners {
			if state.resourcePathsAlias(existing, owner) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			owners = append(owners, owner)
		}
	}
	if len(owners) == 1 {
		return owners[0]
	}
	if len(owners) > 1 {
		return semanticsflow.AmbiguousOwnedRegionSliceOwner
	}
	return ""
}

func copyOwnedRegionSliceOwnerTreeFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil || dst == "" || src == "" {
		return
	}
	for _, leaf := range regionLeafPaths(typeName, types, "") {
		srcLeaf := joinResourcePath(src, leaf)
		if owner, ok := state.ownedRegionSliceOwner(srcLeaf); ok {
			state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
		}
	}
}

func ownedRegionSliceOwnerForExpr(expr frontend.Expr, state *regionState) string {
	return ownedRegionSliceOwnerForExprWithCalls(
		expr,
		state,
		nil,
		nil,
		nil,
		nil,
		"",
		nil,
	)
}

func ownedRegionSliceOwnerForBindingExpr(
	expr frontend.Expr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	call, ok := expr.(*frontend.CallExpr)
	if ok {
		owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
			call,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if handled {
			if unknown || len(owners) > 1 {
				return "", ownershipDiagnosticf(
					call.At,
					("function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
				)
			}
			if len(owners) == 1 {
				return owners[0], nil
			}
			return "", nil
		}
	}
	return ownedRegionSliceOwnerForExprWithCalls(
		expr,
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	), nil
}

func functionTypedBorrowedSliceOwnerCandidates(
	call *frontend.CallExpr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]string, bool, bool) {
	if call == nil {
		return nil, false, false
	}
	returnOwnership := ""
	paramOwnership := []string(nil)
	paramTypes := []string(nil)
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		returnOwnership = local.FunctionReturnOwnership
		paramOwnership = local.FunctionParamOwnership
		paramTypes = local.FunctionParamTypes
	} else if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		returnOwnership = global.FunctionReturnOwnership
		paramOwnership = global.FunctionParamOwnership
		paramTypes = global.FunctionParamTypes
	} else {
		return nil, false, false
	}
	if returnOwnership != "borrow" {
		return nil, true, false
	}
	owners := make([]string, 0, len(paramOwnership))
	unknown := false
	for index, ownership := range paramOwnership {
		if ownership != "borrow" || index >= len(call.Args) {
			continue
		}
		owner := ownedRegionSliceOwnerForExprWithCalls(
			call.Args[index],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if owner == "" && index < len(paramTypes) {
			owner = aggregateOwnedRegionSliceOwnerForExpr(
				call.Args[index],
				paramTypes[index],
				types,
				state,
			)
		}
		if owner == "" {
			continue
		}
		if owner == semanticsflow.AmbiguousOwnedRegionSliceOwner {
			unknown = true
			continue
		}
		duplicate := false
		for _, existing := range owners {
			if state.resourcePathsAlias(existing, owner) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			owners = append(owners, owner)
		}
	}
	sort.Strings(owners)
	return owners, true, unknown
}

func ownedRegionSliceOwnerForExprWithCalls(
	expr frontend.Expr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) string {
	if state == nil || expr == nil || isExplicitCopyExpr(expr) {
		return ""
	}
	if path, ok := resourcePathForExpr(expr); ok {
		if owner, found := state.ownedRegionSliceOwner(path); found {
			return owner
		}
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	name := call.Name
	if target, ok := ResolveBuiltinAlias(name); ok {
		name = target
	}
	if name == managedSlicePrefixBuiltin || strings.HasPrefix(name, "core.slice_window_") ||
		strings.HasPrefix(name, "core.slice_prefix_") ||
		strings.HasPrefix(name, "core.slice_suffix_") ||
		strings.HasPrefix(name, "core.slice_borrow_") {
		return ownedRegionSliceOwnerForExprWithCalls(
			call.Args[0],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
	}
	switch name {
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
		if owner, ok := resourcePathForExpr(call.Args[0]); ok {
			return owner
		}
	}
	if owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
		call,
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	); handled {
		if unknown || len(owners) > 1 {
			return semanticsflow.AmbiguousOwnedRegionSliceOwner
		}
		if len(owners) == 1 {
			return owners[0]
		}
		return ""
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		resolved = name
	}
	sig, ok := funcs[resolved]
	if !ok {
		sig, ok = funcs[name]
	}
	if !ok {
		return ""
	}
	paramIndex := sig.ReturnRegionParam
	if summaryIndex, found := sig.ReturnRegionSummary[""]; found {
		paramIndex = summaryIndex
	}
	if paramIndex < 0 || paramIndex >= len(call.Args) {
		return ""
	}
	return ownedRegionSliceOwnerForExprWithCalls(
		call.Args[paramIndex],
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
}

func bindResourceTreeFromCallSummary(
	name string,
	typeName string,
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	if len(sig.ReturnResourceSummary) == 0 {
		return freshIslandAggregateResultV2(name, typeName, sig, types, state), nil
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		dstLeaf := joinResourcePath(name, leaf)
		provenances := sig.ReturnResourceSummary[leaf]
		if len(provenances) == 0 {
			state.bindResource(dstLeaf, "", true)
			continue
		}
		if len(provenances) > 1 {
			state.bindUnknownResource(dstLeaf)
			continue
		}
		source, err := resourceSourceForCallProvenance(
			call.Args,
			sig,
			provenances[0],
			funcs,
			types,
			module,
			imports,
			state,
			call.At,
		)
		if err != nil {
			return true, err
		}
		if source.ambiguous || source.unknown || !source.known {
			state.bindUnknownResource(dstLeaf)
			continue
		}
		if _, consumed := state.consumedAt(source.name); consumed {
			state.bindTransferredResource(dstLeaf, source.name)
			continue
		}
		state.bindResource(dstLeaf, source.name, true)
	}
	return true, nil
}

func bindPatternResourceLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" ||
		!typeContainsResourceHandle(scrutType, types) {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		bindResourceTreeFromPathOrUnknown(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return nil
		}
		bindResourceTreeFromPathOrUnknown(
			p.Name,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			bindResourceTreeFromPathOrUnknown(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternOwnershipAliases(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		source := resourceElementPath(scrutineePath)
		state.bindOwnershipAlias(fallbackName, source)
		bindPatternOwnedAllocationAuthorityV1(
			fallbackName, info.ElemType, scrutineePath+".value", scrutineePath, types, state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			source := resourceElementPath(scrutineePath)
			state.bindOwnershipAlias(p.Name, source)
			bindPatternOwnedAllocationAuthorityV1(
				p.Name, info.ElemType, scrutineePath+".value", scrutineePath, types, state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			source := resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i)
			state.bindOwnershipAlias(binding, source)
			releaseSource := fmt.Sprintf("%s.%s.%d", scrutineePath, caseInfo.Name, i)
			bindPatternOwnedAllocationAuthorityV1(
				binding,
				caseInfo.PayloadTypes[i],
				releaseSource,
				scrutineePath,
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternOwnedAllocationAuthorityV1(
	binding string,
	typeName string,
	releaseSource string,
	scrutineePath string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if binding == "" || releaseSource == "" || state == nil ||
		!state.canonicalAggregateReleaseV1 {
		return
	}
	rootOwnsGuardedSum := state.ownedAllocationSlices[scrutineePath]
	if state.explicitMemoryRuntimeV2 {
		// A binder is a fresh scoped name: authority an earlier arm or match
		// gave the same spelling must not reach this one.
		delete(state.ownedAllocationSlices, binding)
		clearOwnedAllocationSliceFieldsV1(binding, state)
	}
	// On an explicit V2 build a sum local built with a statically known case
	// owns that case's leaves under their release paths. The binder names the
	// same allocation, so it takes the authority to move or drop it.
	leafOwned := func(path string) bool {
		return state.explicitMemoryRuntimeV2 && state.ownedAllocationSlices[path]
	}
	if ownedAllocationSliceType(typeName) {
		if rootOwnsGuardedSum || leafOwned(releaseSource) {
			state.ownedAllocationSlices[binding] = true
		}
		return
	}
	leaves, supported := OwnedAllocationLeavesV1(typeName, types)
	if !supported {
		return
	}
	for _, leaf := range leaves {
		if rootOwnsGuardedSum || leafOwned(joinResourcePath(releaseSource, leaf.Path)) {
			state.ownedAllocationSlices[joinResourcePath(binding, leaf.Path)] = true
		}
	}
}

// sumPayloadBinderOwnsV1 reports whether path is a match or if-let binder that
// holds owned allocation authority over an enum payload or an optional value
// on an explicit V2 build. Its ownership alias names the payload slot of the
// scrutinee, which has no storage spelling of its own.
func sumPayloadBinderOwnsV1(path string, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || !state.ownedAllocationSlices[path] {
		return false
	}
	source, ok := state.ownershipAliasSource(path)
	if !ok || source == "" {
		return false
	}
	parts := strings.Split(source, ".")
	last := parts[len(parts)-1]
	if last == "$elem" {
		return len(parts) > 1
	}
	return len(parts) > 2 && strings.HasPrefix(last, "payload") &&
		strings.HasPrefix(parts[len(parts)-2], "$case")
}

func bindPatternBorrowedPtrAliases(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyBorrowedPtrAliasesFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			copyBorrowedPtrAliasesFromPath(
				p.Name,
				resourceElementPath(scrutineePath),
				info.ElemType,
				types,
				state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			copyBorrowedPtrAliasesFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func copyBorrowedPtrAliasesFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil || dst == "" || src == "" || !typeMayContainPtr(typeName, types) {
		return
	}
	state.clearBorrowedPtrAliasTree(dst)
	for _, leaf := range ptrLeafPaths(typeName, types, "") {
		srcLeaf := joinResourcePath(src, leaf)
		if owner, borrowed := state.borrowedPtrAliasOwner(srcLeaf); borrowed {
			state.bindBorrowedPtrAlias(joinResourcePath(dst, leaf), owner)
		}
	}
}

func bindPatternOwnedRegionSliceLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyOwnedRegionSliceOwnerTreeFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			copyOwnedRegionSliceOwnerTreeFromPath(
				p.Name,
				resourceElementPath(scrutineePath),
				info.ElemType,
				types,
				state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(
			p,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for index, binding := range p.Bindings {
			if index >= len(caseInfo.PayloadTypes) {
				break
			}
			copyOwnedRegionSliceOwnerTreeFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, index),
				caseInfo.PayloadTypes[index],
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternRegionLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" || !typeMayContainRegion(scrutType, types) {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyRegionTreeFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return nil
		}
		copyRegionTreeFromPath(
			p.Name,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			copyRegionTreeFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func copyResourceTreeFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	knownSum := false
	if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil) {
		_, knownSum = OwnedReleaseSumLeavesV2(typeName, types)
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		dstLeaf := joinResourcePath(dst, leaf)
		srcLeaf := joinResourcePath(src, leaf)
		if id, ok := state.resourceID(srcLeaf); ok && !state.resourceUnknown(srcLeaf) {
			if _, consumed := state.consumedAt(srcLeaf); consumed {
				state.bindTransferredResource(dstLeaf, srcLeaf)
				continue
			}
			state.resourceVars[dstLeaf] = id
			continue
		}
		if _, exists := state.resourceID(srcLeaf); !exists && knownSum {
			// Checked local constructors omit inactive payloads. Preserve that
			// absence across a whole-sum copy; unknown payloads retain their IDs.
			continue
		}
		state.bindUnknownResource(dstLeaf)
	}
}

func resourceTreeHasPath(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || prefix == "" {
		return false
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		if _, ok := state.resourceID(joinResourcePath(prefix, leaf)); ok {
			return true
		}
	}
	return false
}

func markResourceTreeUnknown(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		state.bindUnknownResource(joinResourcePath(prefix, leaf))
	}
}

func bindFreshResourceTree(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		state.bindResource(joinResourcePath(prefix, leaf), "", true)
	}
}

func resourceLeafPaths(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
) []string {
	return resourceLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func ptrLeafPaths(typeName string, types map[string]*TypeInfo, prefix string) []string {
	return ptrLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func resourceLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == surfaceFrameTypeName {
		return nil
	}
	if isResourceHandleType(typeName) {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	var out []string
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			out = append(
				out,
				resourceLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...)
		}
	case TypeEnum:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					resourceLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			resourceLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...)
	}
	return out
}

func ptrLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == "ptr" {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	var out []string
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			out = append(
				out,
				ptrLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...)
		}
	case TypeEnum:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					ptrLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			ptrLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...)
	}
	return out
}

func resourcePathForExpr(expr frontend.Expr) (string, bool) {
	return semanticsresources.PathForExpr(expr)
}

func resourceFieldPath(prefix string, field string) string {
	return semanticsresources.FieldPath(prefix, field)
}

func resourceEnumPayloadPath(prefix string, ordinal int32, index int) string {
	return semanticsresources.EnumPayloadPath(prefix, ordinal, index)
}

func resourceElementPath(prefix string) string {
	return semanticsresources.Path(prefix).Element().String()
}

func joinResourcePath(prefix string, leaf string) string {
	return semanticsresources.JoinPath(
		semanticsresources.Path(prefix),
		semanticsresources.Path(leaf),
	).String()
}

func resourcePathContains(prefix string, path string) bool {
	prefixPath := semanticsresources.Path(prefix)
	pathPath := semanticsresources.Path(path)
	return prefixPath == pathPath || prefixPath.IsAncestorOf(pathPath)
}

func resourcePathRelativeTo(path string, prefix string) (string, bool) {
	relative, ok := semanticsresources.Path(path).
		RelativeTo(semanticsresources.Path(prefix))
	return relative.String(), ok
}

func resourceSourceForPath(path string, state *regionState) resourceSourceResult {
	if state == nil || path == "" {
		return resourceSourceResult{}
	}
	if _, ok := state.resourceID(path); !ok {
		return resourceSourceResult{}
	}
	if state.resourceUnknown(path) {
		return resourceSourceResult{unknown: true}
	}
	return resourceSourceResult{name: path, known: true}
}

func returnResourceSummaryForExpr(
	expr frontend.Expr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (ReturnResourceSummary, bool, error) {
	if state == nil || !typeContainsResourceHandle(typeName, types) {
		return nil, false, nil
	}
	summary := ReturnResourceSummary{}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		source, err := resourceSourceForExprLeaf(
			expr,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return nil, false, err
		}
		if source.ambiguous {
			return nil, false, ownershipDiagnosticf(
				expr.Pos(),
				"resource expression mixes resource provenance",
			)
		}
		if source.unknown {
			return nil, true, nil
		}
		if !source.known {
			continue
		}
		paramIndex, paramPath, ok := state.resourceParamOwner(source.name)
		if !ok {
			continue
		}
		summary[leaf] = appendResourceProvenance(summary[leaf], ResourceProvenance{
			ParamIndex: paramIndex,
			ParamPath:  paramPath,
		})
	}
	if len(summary) == 0 {
		return nil, false, nil
	}
	return summary, false, nil
}

func appendResourceProvenance(
	in []ResourceProvenance,
	provenance ResourceProvenance,
) []ResourceProvenance {
	for _, existing := range in {
		if existing == provenance {
			return in
		}
	}
	return append(in, provenance)
}

func bindCatchErrorResourceSummary(
	errorLocal string,
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || errorLocal == "" || call == nil ||
		len(sig.ThrowResourceSummary) == 0 {
		return nil
	}
	state.clearResourceTree(errorLocal)
	for leaf, provenances := range sig.ThrowResourceSummary {
		var merged resourceSourceResult
		set := false
		for _, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				call.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				call.At,
			)
			if err != nil {
				return err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		dst := joinResourcePath(errorLocal, leaf)
		if !set || merged.unknown {
			state.bindUnknownResource(dst)
			continue
		}
		if merged.ambiguous {
			return ownershipDiagnosticf(
				call.At,
				"resource expression mixes resource provenance",
			)
		}
		if !merged.known {
			continue
		}
		if _, consumed := state.consumedAt(merged.name); consumed {
			state.bindTransferredResource(dst, merged.name)
			continue
		}
		state.bindResource(dst, merged.name, true)
	}
	return nil
}

func recordTryCallThrowResourceSummary(
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || call == nil || len(sig.ThrowResourceSummary) == 0 ||
		!typeContainsResourceHandle(sig.ThrowsType, types) {
		return nil
	}
	summary := ReturnResourceSummary{}
	for leaf, provenances := range sig.ThrowResourceSummary {
		for _, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				call.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				call.At,
			)
			if err != nil {
				return err
			}
			if source.ambiguous {
				return ownershipDiagnosticf(
					call.At,
					"resource expression mixes resource provenance",
				)
			}
			if source.unknown || !source.known {
				continue
			}
			paramIndex, paramPath, ok := state.resourceParamOwner(source.name)
			if !ok {
				continue
			}
			summary[leaf] = appendResourceProvenance(summary[leaf], ResourceProvenance{
				ParamIndex: paramIndex,
				ParamPath:  paramPath,
			})
		}
	}
	if len(summary) == 0 {
		return nil
	}
	return state.recordThrowResourceSummary(summary, call.At)
}

func resourceSourceForExprLeaf(
	expr frontend.Expr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	if islandEmptyCaseV2(expr, typeName, types) {
		return resourceSourceResult{}, nil
	}
	if leaf == "" {
		return resourceSourceForExpr(expr, funcs, module, imports, state)
	}
	if sourcePrefix, ok := resourcePathForExpr(expr); ok {
		source := resourceSourceForPath(joinResourcePath(sourcePrefix, leaf), state)
		if !source.known && !source.unknown {
			if wrapped, handled, err := resourceSourceForOptionalWrappedLeaf(
				expr,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			); handled ||
				err != nil {
				return wrapped, err
			}
			if stateCanonicalReleaseV1(state) && islandSumResourceLeafV2(typeName, leaf, types) {
				return resourceSourceResult{}, nil
			}
			return resourceSourceResult{unknown: true}, nil
		}
		return source, nil
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return resourceSourceForExprLeaf(e.X, typeName, leaf, funcs, types, module, imports, state)
	case *frontend.AwaitExpr:
		return resourceSourceForExprLeaf(e.X, typeName, leaf, funcs, types, module, imports, state)
	case *frontend.StructLitExpr:
		return resourceSourceForStructFieldLeaf(
			e.Fields,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
	case *frontend.CallExpr:
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct && e.Name == typeName {
			fields := make([]frontend.StructFieldInit, 0, len(info.Fields))
			for i, field := range info.Fields {
				if i >= len(e.Args) {
					break
				}
				fields = append(fields, frontend.StructFieldInit{Name: field.Name, Value: e.Args[i]})
			}
			return resourceSourceForStructFieldLeaf(
				fields,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			)
		}
		if source, handled, err := resourceSourceForEnumConstructorLeaf(
			e,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		); handled || err != nil {
			return source, err
		}
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return resourceSourceResult{}, err
		}
		sig, ok := funcs[resolved]
		if !ok {
			return resourceSourceResult{}, nil
		}
		if sig.ReturnResourceParam == regionUnknown && len(sig.ReturnResourceSummary) == 0 {
			return resourceSourceResult{unknown: true}, nil
		}
		provenances := sig.ReturnResourceSummary[leaf]
		if len(provenances) == 0 {
			return resourceSourceResult{}, nil
		}
		var merged resourceSourceResult
		for i, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				e.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				e.At,
			)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if i == 0 {
				merged = source
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.MatchExpr:
		var merged resourceSourceResult
		set := false
		for _, c := range e.Cases {
			source, err := resourceSourceForExprLeaf(
				c.Value,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.CatchExpr:
		merged, err := resourceSourceForExprLeaf(
			e.Call,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return resourceSourceResult{}, err
		}
		caseScopes := state.catchExprScopes[e]
		for i, c := range e.Cases {
			caseScopeID := regionNone
			if i < len(caseScopes) {
				caseScopeID = caseScopes[i]
			}
			if caseScopeID == regionNone {
				caseScopeID = patternBindingScopeID(c.Pattern, state)
			}
			var source resourceSourceResult
			err := withActiveScope(state, caseScopeID, func() error {
				var err error
				source, err = resourceSourceForExprLeaf(
					c.Value,
					typeName,
					leaf,
					funcs,
					types,
					module,
					imports,
					state,
				)
				return err
			})
			if err != nil {
				return resourceSourceResult{}, err
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	default:
		return resourceSourceResult{}, nil
	}
}

func resourceSourceForOptionalWrappedLeaf(
	expr frontend.Expr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, bool, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeOptional {
		return resourceSourceResult{}, false, nil
	}
	tail, ok := resourceLeafTail(leaf, "$elem")
	if !ok {
		return resourceSourceResult{}, false, nil
	}
	source, err := resourceSourceForExprLeaf(
		expr,
		info.ElemType,
		tail,
		funcs,
		types,
		module,
		imports,
		state,
	)
	if err != nil {
		return resourceSourceResult{}, true, err
	}
	if source.known || source.unknown || source.ambiguous {
		return source, true, nil
	}
	return resourceSourceResult{}, false, nil
}

func resourceSourceForStructFieldLeaf(
	fields []frontend.StructFieldInit,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeStruct {
		return resourceSourceResult{}, nil
	}
	byName := make(map[string]frontend.Expr, len(fields))
	for _, field := range fields {
		byName[field.Name] = field.Value
	}
	for _, field := range info.Fields {
		tail, ok := resourceLeafTail(leaf, field.Name)
		if !ok {
			continue
		}
		value := byName[field.Name]
		if value == nil {
			return resourceSourceResult{}, nil
		}
		return resourceSourceForExprLeaf(
			value,
			field.TypeName,
			tail,
			funcs,
			types,
			module,
			imports,
			state,
		)
	}
	return resourceSourceResult{}, nil
}

func resourceSourceForEnumConstructorLeaf(
	call *frontend.CallExpr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, bool, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		return resourceSourceResult{}, false, nil
	}
	caseType, caseInfo, found, err := resolveEnumCaseConstructorCall(
		call,
		types,
		module,
		imports,
	)
	if err != nil {
		return resourceSourceResult{}, true, err
	}
	if !found || caseType != typeName {
		return resourceSourceResult{}, false, nil
	}
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(call.Args) {
			break
		}
		tail, ok := resourceLeafTail(
			leaf,
			resourceEnumPayloadPath("", caseInfo.Ordinal, i),
		)
		if !ok {
			continue
		}
		source, err := resourceSourceForExprLeaf(
			call.Args[i],
			payloadType,
			tail,
			funcs,
			types,
			module,
			imports,
			state,
		)
		return source, true, err
	}
	return resourceSourceResult{}, true, nil
}

func resourceLeafTail(leaf string, head string) (string, bool) {
	return semanticsresources.LeafTail(leaf, head)
}
